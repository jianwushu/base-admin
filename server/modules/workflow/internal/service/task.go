package service

import (
	"context"
	"errors"
	"strings"
	"time"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TaskQuery 待办 / 已办任务查询。
type TaskQuery struct {
	httpx.PageQuery
	Keyword string
	DefKey  string
	Status  string
}

// TaskItem 任务列表项（附带实例信息）。
type TaskItem struct {
	model.WfTask
	InstNo         string    `json:"instNo"`
	DefKey         string    `json:"defKey"`
	DefName        string    `json:"defName"`
	Title          string    `json:"title"`
	Summary        string    `json:"summary"`
	BizType        string    `json:"bizType"`
	InitiatorID    uuid.UUID `json:"initiatorId"`
	InitiatorName  string    `json:"initiatorName"`
	InstanceStatus string    `json:"instanceStatus"`
}

// ApproveReq 审批通过请求。
type ApproveReq struct {
	Comment       string              `json:"comment" binding:"max=1000"`
	FormData      map[string]any      `json:"formData"`
	NextAssignees map[string][]string `json:"nextAssignees"`
}

// RejectReq 审批驳回请求。
type RejectReq struct {
	Comment       string `json:"comment" binding:"required,max=1000"`
	TargetNodeKey string `json:"targetNodeKey"`
}

// TransferReq 转办请求。
type TransferReq struct {
	TargetUserID uuid.UUID `json:"targetUserId" binding:"required"`
	Comment      string    `json:"comment" binding:"max=1000"`
}

// AddSignReq 加签请求。
type AddSignReq struct {
	Mode    string      `json:"mode" binding:"required,oneof=before after"`
	UserIDs []uuid.UUID `json:"userIds" binding:"required,min=1"`
	Comment string      `json:"comment" binding:"max=1000"`
}

// ListMyTasks 查询当前用户的待办（pendingOnly=true）或已办任务。
func (s *Service) ListMyTasks(ctx context.Context, uid uuid.UUID, q TaskQuery, pendingOnly bool) (httpx.PageResult[TaskItem], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.WfTask{}).Where("assignee_id = ?", uid)
	if pendingOnly {
		db = db.Where("status = ?", wfapi.TaskPending)
	} else {
		db = db.Where("status IN ?", []string{wfapi.TaskApproved, wfapi.TaskRejected, wfapi.TaskTransferred})
		if st := strings.TrimSpace(q.Status); st != "" {
			db = db.Where("status = ?", st)
		}
	}
	if dk := strings.TrimSpace(q.DefKey); dk != "" {
		ids, err := s.instanceIDsByDefKey(ctx, dk)
		if err != nil {
			return httpx.PageResult[TaskItem]{}, err
		}
		if len(ids) == 0 {
			return httpx.PageResult[TaskItem]{List: []TaskItem{}, Total: 0}, nil
		}
		db = db.Where("instance_id IN ?", ids)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		ids, err := s.instanceIDsByKeyword(ctx, kw)
		if err != nil {
			return httpx.PageResult[TaskItem]{}, err
		}
		if len(ids) == 0 {
			return httpx.PageResult[TaskItem]{List: []TaskItem{}, Total: 0}, nil
		}
		db = db.Where("instance_id IN ?", ids)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[TaskItem]{}, err
	}
	var tasks []model.WfTask
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&tasks).Error; err != nil {
		return httpx.PageResult[TaskItem]{}, err
	}
	instMap, err := s.loadInstanceMap(ctx, tasks)
	if err != nil {
		return httpx.PageResult[TaskItem]{}, err
	}
	list := make([]TaskItem, 0, len(tasks))
	for _, t := range tasks {
		item := TaskItem{WfTask: t}
		if inst, ok := instMap[t.InstanceID]; ok {
			item.InstNo = inst.InstNo
			item.DefKey = inst.DefKey
			item.DefName = inst.DefName
			item.Title = inst.Title
			item.Summary = inst.Summary
			item.BizType = inst.BizType
			item.InitiatorID = inst.InitiatorID
			item.InitiatorName = inst.InitiatorName
			item.InstanceStatus = inst.Status
		}
		list = append(list, item)
	}
	return httpx.PageResult[TaskItem]{List: list, Total: total}, nil
}

func (s *Service) instanceIDsByDefKey(ctx context.Context, defKey string) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := pgdb.DB(ctx).Model(&model.WfInstance{}).Where("def_key = ?", defKey).Pluck("id", &ids).Error
	return ids, err
}

func (s *Service) instanceIDsByKeyword(ctx context.Context, kw string) ([]uuid.UUID, error) {
	like := "%" + kw + "%"
	var ids []uuid.UUID
	err := pgdb.DB(ctx).Model(&model.WfInstance{}).
		Where("title ILIKE ? OR def_name ILIKE ? OR initiator_name ILIKE ? OR inst_no ILIKE ?", like, like, like, like).
		Pluck("id", &ids).Error
	return ids, err
}

func (s *Service) loadInstanceMap(ctx context.Context, tasks []model.WfTask) (map[uuid.UUID]model.WfInstance, error) {
	out := make(map[uuid.UUID]model.WfInstance)
	if len(tasks) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, 0, len(tasks))
	seen := map[uuid.UUID]bool{}
	for _, t := range tasks {
		if !seen[t.InstanceID] {
			seen[t.InstanceID] = true
			ids = append(ids, t.InstanceID)
		}
	}
	var insts []model.WfInstance
	if err := pgdb.DB(ctx).Where("id IN ?", ids).Find(&insts).Error; err != nil {
		return nil, err
	}
	for _, inst := range insts {
		out[inst.ID] = inst
	}
	return out, nil
}

// loadPendingTaskForUpdate 校验任务归属与实例状态，并对实例加行锁。
func (s *Service) loadPendingTaskForUpdate(txCtx context.Context, taskID, userID uuid.UUID) (*model.WfTask, *model.WfInstance, error) {
	var task model.WfTask
	if err := pgdb.DB(txCtx).Where("id = ?", taskID).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, httpx.NotFoundKey("workflow.task_not_found")
		}
		return nil, nil, err
	}
	inst, err := lockInstance(txCtx, task.InstanceID)
	if err != nil {
		return nil, nil, err
	}
	// 加锁后重读任务，避免并发状态竞争
	if err := pgdb.DB(txCtx).Where("id = ?", taskID).First(&task).Error; err != nil {
		return nil, nil, err
	}
	if inst.Status != wfapi.StatusRunning {
		return nil, nil, httpx.BadRequestKey("workflow.instance_not_running")
	}
	if task.Status != wfapi.TaskPending {
		return nil, nil, httpx.ConflictKey("workflow.task_already_handled")
	}
	if task.AssigneeID != userID {
		return nil, nil, httpx.ForbiddenKey("workflow.not_assignee")
	}
	return &task, inst, nil
}

// ApproveTask 审批通过（支持前/后加签、或签/会签/比例会签/依次审批与 Token 推进）。
func (s *Service) ApproveTask(ctx context.Context, ident *auth.Identity, taskID uuid.UUID, req ApproveReq) error {
	operatorName := displayNameOf(ident)
	comment := strings.TrimSpace(req.Comment)
	return s.inTxWithNotify(ctx, func(txCtx context.Context) error {
		task, inst, err := s.loadPendingTaskForUpdate(txCtx, taskID, ident.UserID)
		if err != nil {
			return err
		}
		ver, err := s.loadVersion(txCtx, inst.VersionID)
		if err != nil {
			return err
		}
		g := ver.Graph
		node, ok := engine.FindNode(g, task.NodeKey)
		if !ok {
			return httpx.BadRequestKey("workflow.node_not_found", task.NodeKey)
		}
		now := time.Now()
		duration := int64(now.Sub(task.CreatedAt).Seconds())
		if duration < 0 {
			duration = 0
		}
		res := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("id = ? AND status = ?", task.ID, wfapi.TaskPending).
			Updates(map[string]any{"status": wfapi.TaskApproved, "comment": comment, "handled_at": now})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return httpx.ConflictKey("workflow.task_already_handled")
		}
		task.Status = wfapi.TaskApproved
		task.Comment = comment
		task.HandledAt = &now
		uid := ident.UserID
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID:   inst.ID,
			TaskID:       &task.ID,
			NodeKey:      task.NodeKey,
			NodeName:     task.NodeName,
			Action:       wfapi.ActionApprove,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      comment,
			DurationSec:  duration,
		}); err != nil {
			return err
		}

		// 审批时补充 / 修改可编辑字段（仅放行节点 FieldPerms 标记为 edit 的字段）
		if inst.FormData == nil {
			inst.FormData = model.JSONMap{}
		}
		if inst.SelfAssignees == nil {
			inst.SelfAssignees = model.JSONMap{}
		}
		mergedVars := false
		if len(req.FormData) > 0 && len(node.FieldPerms) > 0 {
			for k, v := range req.FormData {
				if node.FieldPerms[k] == "edit" {
					inst.FormData[k] = v
					mergedVars = true
				}
			}
		}
		// 审批人指定后续节点审批人
		if len(req.NextAssignees) > 0 {
			for k, v := range toJSONMap(req.NextAssignees) {
				inst.SelfAssignees[k] = v
				mergedVars = true
			}
		}
		if mergedVars {
			if err := pgdb.DB(txCtx).Model(&model.WfInstance{}).Where("id = ?", inst.ID).Updates(map[string]any{
				"form_data":      inst.FormData,
				"self_assignees": inst.SelfAssignees,
			}).Error; err != nil {
				return err
			}
		}

		// 1. 前加签子任务：全部前加签通过后恢复父任务
		if task.AddSignType == wfapi.AddSignBefore && task.ParentTaskID != nil {
			var remaining int64
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("parent_task_id = ? AND add_sign_type = ? AND status = ?", *task.ParentTaskID, wfapi.AddSignBefore, wfapi.TaskPending).
				Count(&remaining).Error; err != nil {
				return err
			}
			if remaining > 0 {
				return nil
			}
			var parent model.WfTask
			if err := pgdb.DB(txCtx).Where("id = ?", *task.ParentTaskID).First(&parent).Error; err != nil {
				return err
			}
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("id = ? AND status = ?", parent.ID, wfapi.TaskWaiting).
				Update("status", wfapi.TaskPending).Error; err != nil {
				return err
			}
			parent.Status = wfapi.TaskPending
			s.notifyTaskAssigned(txCtx, inst, &parent, "【待审批】", "wf:todo:"+parent.ID.String()+":resume")
			return nil
		}

		// 2. 后加签子任务：仍有未完成的后加签任务则等待
		if task.AddSignType == wfapi.AddSignAfter && task.ParentTaskID != nil {
			var remaining int64
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("parent_task_id = ? AND add_sign_type = ? AND status IN ?", *task.ParentTaskID, wfapi.AddSignAfter, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
				Count(&remaining).Error; err != nil {
				return err
			}
			if remaining > 0 {
				return nil
			}
		}

		// 3. 普通任务：处理挂载的后加签子任务
		if task.AddSignType == "" {
			var waitingAfter []model.WfTask
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("parent_task_id = ? AND add_sign_type = ? AND status = ?", task.ID, wfapi.AddSignAfter, wfapi.TaskWaiting).
				Find(&waitingAfter).Error; err != nil {
				return err
			}
			if len(waitingAfter) > 0 {
				for i := range waitingAfter {
					if err := s.activateTask(txCtx, &waitingAfter[i], node, now); err != nil {
						return err
					}
					s.notifyTaskAssigned(txCtx, inst, &waitingAfter[i], "【待审批】", "wf:todo:"+waitingAfter[i].ID.String())
				}
				return nil
			}
			var pendingAfter int64
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("parent_task_id = ? AND add_sign_type = ? AND status = ?", task.ID, wfapi.AddSignAfter, wfapi.TaskPending).
				Count(&pendingAfter).Error; err != nil {
				return err
			}
			if pendingAfter > 0 {
				return nil
			}
		}

		// 4. 依次审批：激活下一位等待审批人
		if node.MultiMode == engine.ModeSequential && task.AddSignType == "" {
			var next model.WfTask
			err := pgdb.DB(txCtx).
				Where("instance_id = ? AND execution_id = ? AND node_key = ? AND task_type = ? AND add_sign_type = '' AND status = ?",
					inst.ID, task.ExecutionID, task.NodeKey, wfapi.TaskTypeApprove, wfapi.TaskWaiting).
				Order("seq_order ASC").First(&next).Error
			if err == nil {
				if err := s.activateTask(txCtx, &next, node, now); err != nil {
					return err
				}
				s.notifyTaskAssigned(txCtx, inst, &next, "【待审批】", "wf:todo:"+next.ID.String())
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		// 5. 评估当前审批节点多人收敛
		completed, err := s.evaluateNodeCompletion(txCtx, inst, task, node, now)
		if err != nil {
			return err
		}
		if !completed {
			return nil
		}

		// 6. 节点完成：推进执行流
		var exec model.WfExecution
		if err := pgdb.DB(txCtx).Where("id = ?", task.ExecutionID).First(&exec).Error; err != nil {
			return err
		}
		if err := s.advanceExecution(txCtx, inst, &exec, g, ident.UserID, operatorName, comment, 0); err != nil {
			return err
		}
		return s.refreshCurrentNodeNames(txCtx, inst.ID, g)
	})
}

func (s *Service) activateTask(txCtx context.Context, task *model.WfTask, node *model.GraphNode, now time.Time) error {
	upd := map[string]any{"status": wfapi.TaskPending, "created_at": now}
	if node != nil && node.TimeoutHours > 0 {
		due := now.Add(time.Duration(node.TimeoutHours) * time.Hour)
		upd["due_at"] = due
		task.DueAt = &due
	}
	if err := pgdb.DB(txCtx).Model(&model.WfTask{}).Where("id = ?", task.ID).Updates(upd).Error; err != nil {
		return err
	}
	task.Status = wfapi.TaskPending
	task.CreatedAt = now
	return nil
}

// evaluateNodeCompletion 评估当前节点是否完成（不含加签子任务；转办/取消任务不参与统计）。
func (s *Service) evaluateNodeCompletion(txCtx context.Context, inst *model.WfInstance, task *model.WfTask, node *model.GraphNode, now time.Time) (bool, error) {
	var nodeTasks []model.WfTask
	if err := pgdb.DB(txCtx).
		Where("instance_id = ? AND execution_id = ? AND node_key = ? AND task_type = ? AND add_sign_type = '' AND status NOT IN ?",
			inst.ID, task.ExecutionID, task.NodeKey, wfapi.TaskTypeApprove, []string{wfapi.TaskTransferred, wfapi.TaskCancelled}).
		Find(&nodeTasks).Error; err != nil {
		return false, err
	}
	var total, approved, rejected, pending int
	for _, nt := range nodeTasks {
		total++
		switch nt.Status {
		case wfapi.TaskApproved:
			approved++
		case wfapi.TaskRejected:
			rejected++
		case wfapi.TaskPending, wfapi.TaskWaiting:
			pending++
		}
	}
	mode := node.MultiMode
	if mode == "" {
		mode = engine.ModeAny
	}
	outcome := engine.EvaluateConvergence(mode, node.PassThreshold, total, approved, rejected, pending)
	if outcome != engine.ConvergencePassed {
		return false, nil
	}
	// 节点通过：取消该节点剩余未完成普通任务
	if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
		Where("instance_id = ? AND execution_id = ? AND node_key = ? AND task_type = ? AND add_sign_type = '' AND id <> ? AND status IN ?",
			inst.ID, task.ExecutionID, task.NodeKey, wfapi.TaskTypeApprove, task.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
		Updates(map[string]any{"status": wfapi.TaskCancelled, "handled_at": now}).Error; err != nil {
		return false, err
	}
	return true, nil
}

// RejectTask 审批驳回（按节点驳回策略决定终结或退回到历史审批节点）。
func (s *Service) RejectTask(ctx context.Context, ident *auth.Identity, taskID uuid.UUID, req RejectReq) error {
	operatorName := displayNameOf(ident)
	comment := strings.TrimSpace(req.Comment)
	targetKey := strings.TrimSpace(req.TargetNodeKey)
	return s.inTxWithNotify(ctx, func(txCtx context.Context) error {
		task, inst, err := s.loadPendingTaskForUpdate(txCtx, taskID, ident.UserID)
		if err != nil {
			return err
		}
		ver, err := s.loadVersion(txCtx, inst.VersionID)
		if err != nil {
			return err
		}
		g := ver.Graph
		node, ok := engine.FindNode(g, task.NodeKey)
		if !ok {
			return httpx.BadRequestKey("workflow.node_not_found", task.NodeKey)
		}
		now := time.Now()
		duration := int64(now.Sub(task.CreatedAt).Seconds())
		if duration < 0 {
			duration = 0
		}
		res := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("id = ? AND status = ?", task.ID, wfapi.TaskPending).
			Updates(map[string]any{"status": wfapi.TaskRejected, "comment": comment, "handled_at": now})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return httpx.ConflictKey("workflow.task_already_handled")
		}
		task.Status = wfapi.TaskRejected
		task.Comment = comment
		task.HandledAt = &now

		// 历史轨迹（先于本轮统计读取）
		var history []model.WfHistory
		if err := pgdb.DB(txCtx).Where("instance_id = ?", inst.ID).Order("created_at ASC").Find(&history).Error; err != nil {
			return err
		}

		// 比例会签允许部分驳回：节点整体尚未驳回时仅记录本次驳回
		var nodeTasks []model.WfTask
		if err := pgdb.DB(txCtx).
			Where("instance_id = ? AND execution_id = ? AND node_key = ? AND task_type = ? AND add_sign_type = '' AND status NOT IN ?",
				inst.ID, task.ExecutionID, task.NodeKey, wfapi.TaskTypeApprove, []string{wfapi.TaskTransferred, wfapi.TaskCancelled}).
			Find(&nodeTasks).Error; err != nil {
			return err
		}
		var total, approved, rejected, pending int
		for _, nt := range nodeTasks {
			total++
			switch nt.Status {
			case wfapi.TaskApproved:
				approved++
			case wfapi.TaskRejected:
				rejected++
			case wfapi.TaskPending, wfapi.TaskWaiting:
				pending++
			}
		}
		mode := node.MultiMode
		if mode == "" {
			mode = engine.ModeAny
		}
		outcome := engine.EvaluateConvergence(mode, node.PassThreshold, total, approved, rejected, pending)
		if outcome == engine.ConvergencePending {
			uid := ident.UserID
			return s.appendHistory(txCtx, model.WfHistory{
				InstanceID:   inst.ID,
				TaskID:       &task.ID,
				NodeKey:      task.NodeKey,
				NodeName:     task.NodeName,
				Action:       wfapi.ActionReject,
				OperatorID:   &uid,
				OperatorName: operatorName,
				Comment:      comment,
				TargetInfo:   "单人驳回（等待其余会签人表决）",
				DurationSec:  duration,
			})
		}

		// 确定退回目标节点
		var targetNode *model.GraphNode
		strategy := node.RejectStrategy
		if strategy == "" {
			strategy = engine.RejectToStart
		}
		passedKeys := collectCurrentRoundPassedNodes(history, task.NodeKey)
		passedSet := make(map[string]bool, len(passedKeys))
		for _, k := range passedKeys {
			passedSet[k] = true
		}
		switch strategy {
		case engine.RejectToAny:
			if targetKey != "" {
				n, ok := engine.FindNode(g, targetKey)
				if !ok || n.Type != engine.NodeApprove {
					return httpx.BadRequestKey("workflow.reject_target_invalid")
				}
				if !passedSet[n.ID] {
					return httpx.BadRequestKey("workflow.reject_target_invalid")
				}
				if engine.IsInParallelBranch(g, n.ID) {
					return httpx.BadRequestKey("workflow.reject_target_in_parallel")
				}
				targetNode = n
			}
		case engine.RejectToPrev:
			for i := len(passedKeys) - 1; i >= 0; i-- {
				if n, ok := engine.FindNode(g, passedKeys[i]); ok && n.Type == engine.NodeApprove && !engine.IsInParallelBranch(g, n.ID) {
					targetNode = n
					break
				}
			}
		}

		targetInfo := "驳回终结"
		if targetNode != nil {
			targetInfo = "退回至：" + targetNode.Name
		}
		uid := ident.UserID
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID:   inst.ID,
			TaskID:       &task.ID,
			NodeKey:      task.NodeKey,
			NodeName:     task.NodeName,
			Action:       wfapi.ActionReject,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      comment,
			TargetInfo:   targetInfo,
			DurationSec:  duration,
		}); err != nil {
			return err
		}

		// 取消其余待办任务与活跃执行流
		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("instance_id = ? AND id <> ? AND status IN ?", inst.ID, task.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Updates(map[string]any{"status": wfapi.TaskCancelled, "handled_at": now}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&model.WfExecution{}).
			Where("instance_id = ? AND status IN ?", inst.ID, []string{"active", "waiting_join"}).
			Updates(map[string]any{"status": "cancelled"}).Error; err != nil {
			return err
		}

		// 退回至指定审批节点：新建根执行流并进入目标节点
		if targetNode != nil {
			newExec := &model.WfExecution{
				InstanceID:     inst.ID,
				CurrentNodeKey: targetNode.ID,
				Status:         "active",
			}
			if err := pgdb.DB(txCtx).Create(newExec).Error; err != nil {
				return err
			}
			if err := s.enterNode(txCtx, inst, newExec, *targetNode, g, ident.UserID, operatorName, comment, 0); err != nil {
				return err
			}
			return s.refreshCurrentNodeNames(txCtx, inst.ID, g)
		}

		// 驳回终结
		durationTotal := durationSince(inst.StartedAt, now)
		if err := pgdb.DB(txCtx).Model(&model.WfInstance{}).Where("id = ?", inst.ID).Updates(map[string]any{
			"status":             wfapi.StatusRejected,
			"current_node_names": "",
			"finished_at":        now,
			"duration_sec":       durationTotal,
			"lock_version":       inst.VersionNo + 1,
		}).Error; err != nil {
			return err
		}
		inst.Status = wfapi.StatusRejected
		inst.CurrentNodeNames = ""
		inst.FinishedAt = &now
		inst.DurationSec = durationTotal
		if err := s.invokeBizHandler(txCtx, inst, wfapi.StatusRejected, comment, uid, operatorName); err != nil {
			return err
		}
		s.notifyResult(txCtx, inst, wfapi.StatusRejected, operatorName, comment)
		return nil
	})
}

// TransferTask 转办任务给其他用户（原任务标记 transferred，生成新任务）。
func (s *Service) TransferTask(ctx context.Context, ident *auth.Identity, taskID uuid.UUID, req TransferReq) error {
	if req.TargetUserID == uuid.Nil {
		return httpx.BadRequestKey("workflow.transfer_target_required")
	}
	if req.TargetUserID == ident.UserID {
		return httpx.BadRequestKey("workflow.transfer_self_forbidden")
	}
	if s.org == nil {
		return httpx.InternalKey("appkit.internal_error", nil)
	}
	target, err := s.org.UserBriefByID(ctx, req.TargetUserID)
	if err != nil {
		return err
	}
	if target == nil {
		return httpx.NotFoundKey("workflow.transfer_target_not_found")
	}
	targetName := displayName(*target)
	operatorName := displayNameOf(ident)
	comment := strings.TrimSpace(req.Comment)
	return s.inTxWithNotify(ctx, func(txCtx context.Context) error {
		task, inst, err := s.loadPendingTaskForUpdate(txCtx, taskID, ident.UserID)
		if err != nil {
			return err
		}
		var dup int64
		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("instance_id = ? AND execution_id = ? AND node_key = ? AND assignee_id = ? AND status = ? AND task_type = ?",
				inst.ID, task.ExecutionID, task.NodeKey, target.ID, wfapi.TaskPending, wfapi.TaskTypeApprove).
			Count(&dup).Error; err != nil {
			return err
		}
		if dup > 0 {
			return httpx.ConflictKey("workflow.transfer_target_duplicate")
		}
		now := time.Now()
		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).Where("id = ? AND status = ?", task.ID, wfapi.TaskPending).
			Updates(map[string]any{"status": wfapi.TaskTransferred, "comment": comment, "handled_at": now}).Error; err != nil {
			return err
		}
		uid := ident.UserID
		newTask := model.WfTask{
			InstanceID:           task.InstanceID,
			ExecutionID:          task.ExecutionID,
			NodeKey:              task.NodeKey,
			NodeName:             task.NodeName,
			TaskType:             task.TaskType,
			ApproveMode:          task.ApproveMode,
			ApprovePercent:       task.ApprovePercent,
			SeqOrder:             task.SeqOrder,
			AssigneeID:           target.ID,
			AssigneeName:         targetName,
			OriginalAssigneeID:   &uid,
			OriginalAssigneeName: operatorName,
			Status:               wfapi.TaskPending,
			DueAt:                task.DueAt,
			CreatedAt:            now,
		}
		if err := pgdb.DB(txCtx).Create(&newTask).Error; err != nil {
			return err
		}
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID:   inst.ID,
			TaskID:       &task.ID,
			NodeKey:      task.NodeKey,
			NodeName:     task.NodeName,
			Action:       wfapi.ActionTransfer,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      comment,
			TargetInfo:   "转办给：" + targetName,
		}); err != nil {
			return err
		}
		s.notifyTaskAssigned(txCtx, inst, &newTask, "【待审批】", "wf:todo:"+newTask.ID.String())
		return nil
	})
}

// AddSignTask 加签：before=前加签（加签人先审，全部通过后恢复原审批人）；after=后加签（原审批人通过后由加签人继续审批）。
func (s *Service) AddSignTask(ctx context.Context, ident *auth.Identity, taskID uuid.UUID, req AddSignReq) error {
	if req.Mode != wfapi.AddSignBefore && req.Mode != wfapi.AddSignAfter {
		return httpx.BadRequestKey("workflow.invalid_add_sign_mode")
	}
	targetIDs := dedupeUUIDs(req.UserIDs)
	// 排除自己
	filtered := make([]uuid.UUID, 0, len(targetIDs))
	for _, id := range targetIDs {
		if id != ident.UserID {
			filtered = append(filtered, id)
		}
	}
	targetIDs = filtered
	if len(targetIDs) == 0 {
		return httpx.BadRequestKey("workflow.add_sign_users_required")
	}
	if s.org == nil {
		return httpx.InternalKey("appkit.internal_error", nil)
	}
	users, err := s.org.ActiveUsersByIDs(ctx, targetIDs)
	if err != nil {
		return err
	}
	if len(users) == 0 {
		return httpx.BadRequestKey("workflow.add_sign_users_required")
	}
	operatorName := displayNameOf(ident)
	comment := strings.TrimSpace(req.Comment)
	return s.inTxWithNotify(ctx, func(txCtx context.Context) error {
		task, inst, err := s.loadPendingTaskForUpdate(txCtx, taskID, ident.UserID)
		if err != nil {
			return err
		}
		if task.TaskType != wfapi.TaskTypeApprove || task.AddSignType != "" {
			return httpx.BadRequestKey("workflow.add_sign_not_allowed")
		}
		var pendingTasks []model.WfTask
		if err := pgdb.DB(txCtx).
			Where("instance_id = ? AND execution_id = ? AND node_key = ? AND status = ?", inst.ID, task.ExecutionID, task.NodeKey, wfapi.TaskPending).
			Find(&pendingTasks).Error; err != nil {
			return err
		}
		pendingSet := map[uuid.UUID]bool{ident.UserID: true}
		for _, pt := range pendingTasks {
			pendingSet[pt.AssigneeID] = true
		}
		candidates := make([]string, 0, len(users))
		candidateBriefs := make([]int, 0, len(users))
		for i, u := range users {
			if pendingSet[u.ID] {
				continue
			}
			candidateBriefs = append(candidateBriefs, i)
			candidates = append(candidates, displayName(u))
		}
		if len(candidateBriefs) == 0 {
			return httpx.ConflictKey("workflow.add_sign_target_duplicate")
		}
		now := time.Now()
		uid := ident.UserID
		if req.Mode == wfapi.AddSignBefore {
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).Where("id = ? AND status = ?", task.ID, wfapi.TaskPending).
				Update("status", wfapi.TaskWaiting).Error; err != nil {
				return err
			}
		}
		children := make([]model.WfTask, 0, len(candidateBriefs))
		for _, idx := range candidateBriefs {
			u := users[idx]
			status := wfapi.TaskPending
			if req.Mode == wfapi.AddSignAfter {
				status = wfapi.TaskWaiting
			}
			children = append(children, model.WfTask{
				InstanceID:   inst.ID,
				ExecutionID:  task.ExecutionID,
				NodeKey:      task.NodeKey,
				NodeName:     task.NodeName,
				TaskType:     wfapi.TaskTypeAddSign,
				ApproveMode:  engine.ModeAny,
				ParentTaskID: &task.ID,
				AddSignType:  req.Mode,
				AssigneeID:   u.ID,
				AssigneeName: displayName(u),
				Status:       status,
				Comment:      comment,
				CreatedAt:    now,
			})
		}
		if err := pgdb.DB(txCtx).Create(&children).Error; err != nil {
			return err
		}
		label := "前加签："
		if req.Mode == wfapi.AddSignAfter {
			label = "后加签："
		}
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID:   inst.ID,
			TaskID:       &task.ID,
			NodeKey:      task.NodeKey,
			NodeName:     task.NodeName,
			Action:       wfapi.ActionAddSign,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      comment,
			TargetInfo:   label + strings.Join(candidates, "、"),
		}); err != nil {
			return err
		}
		if req.Mode == wfapi.AddSignBefore {
			for i := range children {
				s.notifyTaskAssigned(txCtx, inst, &children[i], "【待审批】", "wf:todo:"+children[i].ID.String())
			}
		}
		return nil
	})
}
