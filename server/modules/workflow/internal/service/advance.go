package service

import (
	"context"
	"strings"
	"time"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

const maxAdvanceDepth = 200

// advanceExecution 从执行流当前节点出发继续推进（当前节点视为已完成，沿出边进入下一节点）。
func (s *Service) advanceExecution(
	txCtx context.Context,
	inst *model.WfInstance,
	exec *model.WfExecution,
	g model.WorkflowGraph,
	operatorID uuid.UUID,
	operatorName, comment string,
	depth int,
) error {
	if depth > maxAdvanceDepth {
		return httpx.BadRequestKey("workflow.advance_too_deep")
	}
	curNode, ok := engine.FindNode(g, exec.CurrentNodeKey)
	if !ok {
		return httpx.BadRequestKey("workflow.node_not_found", exec.CurrentNodeKey)
	}
	outs := engine.OutgoingEdges(g, curNode.ID)
	if len(outs) == 0 {
		return s.completeExecutionAtEnd(txCtx, inst, exec, *curNode, operatorID, operatorName, comment)
	}

	switch curNode.Type {
	case engine.NodeExclusiveGW:
		edge, ok := engine.MatchExclusiveEdge(g, curNode.ID, map[string]any(inst.FormData))
		if !ok {
			return httpx.BadRequestKey("workflow.no_matching_branch", curNode.Name)
		}
		target, ok := engine.FindNode(g, edge.To)
		if !ok {
			return httpx.BadRequestKey("workflow.node_not_found", edge.To)
		}
		return s.enterNode(txCtx, inst, exec, *target, g, operatorID, operatorName, comment, depth+1)

	case engine.NodeParallelFork:
		if err := s.updateExecution(txCtx, exec.ID, map[string]any{"status": "waiting_join"}); err != nil {
			return err
		}
		exec.Status = "waiting_join"
		children := make([]*model.WfExecution, 0, len(outs))
		for _, edge := range outs {
			child := &model.WfExecution{
				InstanceID:     inst.ID,
				ParentExecID:   &exec.ID,
				ForkNodeKey:    curNode.ID,
				CurrentNodeKey: edge.To,
				Status:         "active",
			}
			if err := pgdb.DB(txCtx).Create(child).Error; err != nil {
				return err
			}
			children = append(children, child)
		}
		for i, edge := range outs {
			target, ok := engine.FindNode(g, edge.To)
			if !ok {
				return httpx.BadRequestKey("workflow.node_not_found", edge.To)
			}
			if err := s.enterNode(txCtx, inst, children[i], *target, g, operatorID, operatorName, comment, depth+1); err != nil {
				return err
			}
		}
		return nil

	default:
		target, ok := engine.FindNode(g, outs[0].To)
		if !ok {
			return httpx.BadRequestKey("workflow.node_not_found", outs[0].To)
		}
		return s.enterNode(txCtx, inst, exec, *target, g, operatorID, operatorName, comment, depth+1)
	}
}

// enterNode 进入节点：审批节点生成任务、抄送节点生成抄送、网关继续推进、结束节点完成实例。
func (s *Service) enterNode(
	txCtx context.Context,
	inst *model.WfInstance,
	exec *model.WfExecution,
	node model.GraphNode,
	g model.WorkflowGraph,
	operatorID uuid.UUID,
	operatorName, comment string,
	depth int,
) error {
	if depth > maxAdvanceDepth {
		return httpx.BadRequestKey("workflow.advance_too_deep")
	}
	if exec.CurrentNodeKey != node.ID {
		if err := s.updateExecution(txCtx, exec.ID, map[string]any{"current_node_key": node.ID}); err != nil {
			return err
		}
		exec.CurrentNodeKey = node.ID
	}

	switch node.Type {
	case engine.NodeStart:
		return s.advanceExecution(txCtx, inst, exec, g, operatorID, operatorName, comment, depth+1)

	case engine.NodeExclusiveGW, engine.NodeParallelFork:
		return s.advanceExecution(txCtx, inst, exec, g, operatorID, operatorName, comment, depth+1)

	case engine.NodeApprove:
		return s.enterApproveNode(txCtx, inst, exec, node, g, operatorID, operatorName, comment, depth)

	case engine.NodeCC:
		recipients, err := s.resolveNodeAssignees(txCtx, node, map[string]any(inst.FormData), inst.InitiatorID, inst.InitiatorDeptID, parseSelfAssignees(inst.SelfAssignees), inst.DefKey, false)
		if err != nil {
			return err
		}
		if len(recipients) > 0 {
			ccs := make([]model.WfCC, 0, len(recipients))
			names := make([]string, 0, len(recipients))
			for _, a := range recipients {
				names = append(names, a.DisplayName())
				ccs = append(ccs, model.WfCC{
					InstanceID: inst.ID,
					NodeKey:    node.ID,
					NodeName:   node.Name,
					UserID:     a.ID,
					UserName:   a.DisplayName(),
				})
			}
			if err := pgdb.DB(txCtx).Create(&ccs).Error; err != nil {
				return err
			}
			for i := range ccs {
				s.notifyCC(txCtx, inst, &ccs[i])
			}
			if err := s.appendHistory(txCtx, model.WfHistory{
				InstanceID:   inst.ID,
				NodeKey:      node.ID,
				NodeName:     node.Name,
				Action:       wfapi.ActionCC,
				OperatorName: "system",
				Comment:      strings.Join(names, ", "),
			}); err != nil {
				return err
			}
		}
		return s.advanceExecution(txCtx, inst, exec, g, operatorID, operatorName, comment, depth+1)

	case engine.NodeParallelJoin:
		if err := s.updateExecution(txCtx, exec.ID, map[string]any{
			"status":           "waiting_join",
			"current_node_key": node.ID,
		}); err != nil {
			return err
		}
		exec.Status = "waiting_join"
		if exec.ParentExecID == nil {
			return s.advanceExecution(txCtx, inst, exec, g, operatorID, operatorName, comment, depth+1)
		}
		var siblings []model.WfExecution
		if err := pgdb.DB(txCtx).
			Where("instance_id = ? AND parent_exec_id = ? AND fork_node_key = ?", inst.ID, *exec.ParentExecID, exec.ForkNodeKey).
			Find(&siblings).Error; err != nil {
			return err
		}
		for i := range siblings {
			sib := &siblings[i]
			if sib.ID == exec.ID {
				continue
			}
			if sib.Status != "waiting_join" && sib.Status != "completed" {
				return nil
			}
		}
		for i := range siblings {
			if err := s.updateExecution(txCtx, siblings[i].ID, map[string]any{"status": "completed"}); err != nil {
				return err
			}
		}
		var parentExec model.WfExecution
		if err := pgdb.DB(txCtx).Where("id = ?", *exec.ParentExecID).First(&parentExec).Error; err != nil {
			return err
		}
		if err := s.updateExecution(txCtx, parentExec.ID, map[string]any{
			"status":           "active",
			"current_node_key": node.ID,
		}); err != nil {
			return err
		}
		parentExec.Status = "active"
		parentExec.CurrentNodeKey = node.ID
		return s.advanceExecution(txCtx, inst, &parentExec, g, operatorID, operatorName, comment, depth+1)

	case engine.NodeEnd:
		return s.completeExecutionAtEnd(txCtx, inst, exec, node, operatorID, operatorName, comment)

	default:
		return httpx.BadRequestKey("workflow.invalid_node_type", node.ID)
	}
}

func (s *Service) enterApproveNode(
	txCtx context.Context,
	inst *model.WfInstance,
	exec *model.WfExecution,
	node model.GraphNode,
	g model.WorkflowGraph,
	operatorID uuid.UUID,
	operatorName, comment string,
	depth int,
) error {
	assignees, err := s.resolveNodeAssignees(txCtx, node, map[string]any(inst.FormData), inst.InitiatorID, inst.InitiatorDeptID, parseSelfAssignees(inst.SelfAssignees), inst.DefKey, true)
	if err != nil {
		return err
	}

	// 去重：审批人与发起人相同
	if node.DedupeInitiator && len(assignees) > 0 {
		filtered := filterOutAssignee(assignees, inst.InitiatorID)
		if len(filtered) == 0 {
			if err := s.appendHistory(txCtx, model.WfHistory{
				InstanceID:   inst.ID,
				NodeKey:      node.ID,
				NodeName:     node.Name,
				Action:       wfapi.ActionAutoPass,
				OperatorName: "system",
				Comment:      "dedupe_initiator_skipped",
			}); err != nil {
				return err
			}
			return s.advanceExecution(txCtx, inst, exec, g, operatorID, operatorName, comment, depth+1)
		}
		assignees = filtered
	}

	// 去重：与上一审批节点审批人相同
	if node.DedupeAdjacent && len(assignees) > 0 {
		var lastApprove model.WfHistory
		err := pgdb.DB(txCtx).
			Where("instance_id = ? AND action = ? AND operator_id IS NOT NULL", inst.ID, wfapi.ActionApprove).
			Order("created_at DESC").First(&lastApprove).Error
		if err == nil && lastApprove.OperatorID != nil {
			filtered := filterOutAssignee(assignees, *lastApprove.OperatorID)
			if len(filtered) == 0 {
				if err := s.appendHistory(txCtx, model.WfHistory{
					InstanceID:   inst.ID,
					NodeKey:      node.ID,
					NodeName:     node.Name,
					Action:       wfapi.ActionAutoPass,
					OperatorName: "system",
					Comment:      "dedupe_adjacent_skipped",
				}); err != nil {
					return err
				}
				return s.advanceExecution(txCtx, inst, exec, g, operatorID, operatorName, comment, depth+1)
			}
			assignees = filtered
		}
	}

	// 空审批人策略
	if len(assignees) == 0 {
		switch node.EmptyAction {
		case engine.EmptyReject:
			return httpx.BadRequestKey("workflow.no_approver", node.Name)
		case engine.EmptyAssignAdmin:
			adminIDs, err := s.org.AdminUserIDs(txCtx)
			if err != nil {
				return err
			}
			admins, err := s.org.ActiveUsersByIDs(txCtx, adminIDs)
			if err != nil {
				return err
			}
			if len(admins) == 0 {
				return httpx.BadRequestKey("workflow.no_approver", node.Name)
			}
			for _, b := range admins {
				assignees = append(assignees, Assignee{ID: b.ID, Username: b.Username, Nickname: b.Nickname})
			}
		default: // auto_pass
			if err := s.appendHistory(txCtx, model.WfHistory{
				InstanceID:   inst.ID,
				NodeKey:      node.ID,
				NodeName:     node.Name,
				Action:       wfapi.ActionAutoPass,
				OperatorName: "system",
				Comment:      "empty_approver_skipped",
			}); err != nil {
				return err
			}
			return s.advanceExecution(txCtx, inst, exec, g, operatorID, operatorName, comment, depth+1)
		}
	}

	mode := node.MultiMode
	if mode == "" {
		mode = engine.ModeAny
	}
	now := time.Now()
	var dueAt *time.Time
	if node.TimeoutHours > 0 {
		d := now.Add(time.Duration(node.TimeoutHours) * time.Hour)
		dueAt = &d
	}

	tasks := make([]model.WfTask, 0, len(assignees))
	for i, a := range assignees {
		status := wfapi.TaskPending
		taskDue := dueAt
		if mode == engine.ModeSequential && i > 0 {
			status = wfapi.TaskWaiting
			taskDue = nil
		}
		tasks = append(tasks, model.WfTask{
			InstanceID:           inst.ID,
			ExecutionID:          exec.ID,
			NodeKey:              node.ID,
			NodeName:             node.Name,
			TaskType:             wfapi.TaskTypeApprove,
			ApproveMode:          mode,
			ApprovePercent:       node.PassThreshold,
			SeqOrder:             i + 1,
			AssigneeID:           a.ID,
			AssigneeName:         a.DisplayName(),
			OriginalAssigneeID:   a.OriginalID,
			OriginalAssigneeName: a.OriginalName,
			Status:               status,
			DueAt:                taskDue,
		})
	}
	if err := pgdb.DB(txCtx).Create(&tasks).Error; err != nil {
		return err
	}
	for i := range tasks {
		if tasks[i].Status == wfapi.TaskPending {
			s.notifyTaskAssigned(txCtx, inst, &tasks[i], "【待审批】", "wf:todo:"+tasks[i].ID.String())
		}
	}
	return nil
}

func (s *Service) completeExecutionAtEnd(
	txCtx context.Context,
	inst *model.WfInstance,
	exec *model.WfExecution,
	endNode model.GraphNode,
	operatorID uuid.UUID,
	operatorName, comment string,
) error {
	if err := s.updateExecution(txCtx, exec.ID, map[string]any{
		"status":           "completed",
		"current_node_key": endNode.ID,
	}); err != nil {
		return err
	}
	var others []model.WfExecution
	if err := pgdb.DB(txCtx).
		Where("instance_id = ? AND id <> ? AND status IN ?", inst.ID, exec.ID, []string{"active", "waiting_join"}).
		Find(&others).Error; err != nil {
		return err
	}
	if len(others) > 0 {
		return nil
	}

	now := time.Now()
	duration := int64(0)
	if inst.StartedAt != nil {
		if d := int64(now.Sub(*inst.StartedAt).Seconds()); d > 0 {
			duration = d
		}
	}
	if err := pgdb.DB(txCtx).Model(&model.WfInstance{}).
		Where("id = ?", inst.ID).
		Updates(map[string]any{
			"status":             wfapi.StatusApproved,
			"current_node_names": "",
			"finished_at":        now,
			"duration_sec":       duration,
			"lock_version":       inst.VersionNo + 1,
		}).Error; err != nil {
		return err
	}
	inst.Status = wfapi.StatusApproved
	inst.CurrentNodeNames = ""
	inst.FinishedAt = &now
	inst.DurationSec = duration
	inst.VersionNo++

	if err := s.invokeBizHandler(txCtx, inst, wfapi.StatusApproved, comment, operatorID, operatorName); err != nil {
		return err
	}
	s.notifyResult(txCtx, inst, wfapi.StatusApproved, operatorName, comment)
	return nil
}

func (s *Service) updateExecution(txCtx context.Context, execID uuid.UUID, fields map[string]any) error {
	return pgdb.DB(txCtx).Model(&model.WfExecution{}).Where("id = ?", execID).Updates(fields).Error
}

// refreshCurrentNodeNames 根据活跃执行流刷新实例当前节点名称展示。
func (s *Service) refreshCurrentNodeNames(txCtx context.Context, instanceID uuid.UUID, g model.WorkflowGraph) error {
	var inst model.WfInstance
	if err := pgdb.DB(txCtx).Where("id = ?", instanceID).First(&inst).Error; err != nil {
		return err
	}
	if inst.Status != wfapi.StatusRunning {
		return nil
	}
	var execs []model.WfExecution
	if err := pgdb.DB(txCtx).Where("instance_id = ? AND status = ?", instanceID, "active").Find(&execs).Error; err != nil {
		return err
	}
	names := make([]string, 0, len(execs))
	seen := make(map[string]bool)
	for _, ex := range execs {
		if n, ok := engine.FindNode(g, ex.CurrentNodeKey); ok {
			if !seen[n.Name] {
				seen[n.Name] = true
				names = append(names, n.Name)
			}
		}
	}
	joined := strings.Join(names, "、")
	if len([]rune(joined)) > 128 {
		joined = string([]rune(joined)[:128])
	}
	return pgdb.DB(txCtx).Model(&model.WfInstance{}).Where("id = ?", instanceID).
		Update("current_node_names", joined).Error
}

func (s *Service) appendHistory(ctx context.Context, h model.WfHistory) error {
	if h.ID == uuid.Nil {
		h.ID = pgdb.NewID()
	}
	return pgdb.DB(ctx).Create(&h).Error
}

func filterOutAssignee(list []Assignee, excludeID uuid.UUID) []Assignee {
	out := make([]Assignee, 0, len(list))
	for _, a := range list {
		if a.ID != excludeID {
			out = append(out, a)
		}
	}
	return out
}
