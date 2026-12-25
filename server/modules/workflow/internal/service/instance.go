package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StartApplyReq 发起 / 草稿转正 / 原地重提请求。
type StartApplyReq struct {
	DraftID            *uuid.UUID          `json:"draftId"`
	ResubmitInstanceID *uuid.UUID          `json:"resubmitInstanceId"`
	DefKey             string              `json:"defKey" binding:"required,max=64"`
	Title              string              `json:"title" binding:"required,max=200"`
	Summary            string              `json:"summary" binding:"max=500"`
	FormData           map[string]any      `json:"formData"`
	SelfAssignees      map[string][]string `json:"selfAssignees"`
}

// SaveDraftReq 暂存草稿请求。
type SaveDraftReq struct {
	ID            *uuid.UUID          `json:"id"`
	DefKey        string              `json:"defKey" binding:"required,max=64"`
	Title         string              `json:"title" binding:"required,max=200"`
	FormData      map[string]any      `json:"formData"`
	SelfAssignees map[string][]string `json:"selfAssignees"`
}

// InstanceQuery 流程实例列表查询。
type InstanceQuery struct {
	httpx.PageQuery
	Keyword       string
	DefKey        string
	Category      string
	Status        string
	InitiatorName string
	StartDate     string
	EndDate       string
}

// ReturnableNode 可退回的历史审批节点。
type ReturnableNode struct {
	NodeKey  string `json:"nodeKey"`
	NodeName string `json:"nodeName"`
}

// InstanceDetail 流程实例详情（含流程图、表单、任务、轨迹、抄送与业务数据）。
type InstanceDetail struct {
	Instance        model.WfInstance    `json:"instance"`
	Graph           model.WorkflowGraph `json:"graph"`
	FormSchema      model.FormFieldList `json:"formSchema"`
	Tasks           []model.WfTask      `json:"tasks"`
	History         []model.WfHistory   `json:"history"`
	CCs             []model.WfCC        `json:"ccs"`
	BizData         any                 `json:"bizData,omitempty"`
	ReturnableNodes []ReturnableNode    `json:"returnableNodes"`
}

// MyStats 我的申请状态统计。
type MyStats struct {
	Draft     int64 `json:"draft"`
	Running   int64 `json:"running"`
	Approved  int64 `json:"approved"`
	Rejected  int64 `json:"rejected"`
	Withdrawn int64 `json:"withdrawn"`
}

// PurgeReq 管理员按条件清理终态实例请求。
type PurgeReq struct {
	DefKey               string   `json:"defKey"`
	Statuses             []string `json:"statuses"`
	FinishedBefore       string   `json:"finishedBefore"`
	OnlyInitiatorDeleted bool     `json:"onlyInitiatorDeleted"`
	DryRun               bool     `json:"dryRun"`
}

// PurgeResult 清理结果。
type PurgeResult struct {
	Matched int64 `json:"matched"`
	Removed int64 `json:"removed"`
	DryRun  bool  `json:"dryRun"`
}

// Submit 实现内核 ext.ApprovalGateway：按 biz_type 查找启用流程并创建实例；
// 未绑定启用流程时按不启用审批流处理，直接返回通过。
func (s *Service) Submit(ctx context.Context, req ext.ApprovalRequest) (ext.ApprovalResult, error) {
	bizType := strings.TrimSpace(req.BizType)
	if bizType == "" {
		return ext.ApprovalResult{Status: wfapi.StatusApproved}, nil
	}
	var def model.WfDefinition
	err := pgdb.DB(ctx).Where("biz_type = ? AND status = 1", bizType).Order("updated_at DESC").First(&def).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ext.ApprovalResult{Status: wfapi.StatusApproved}, nil
		}
		return ext.ApprovalResult{}, err
	}
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return ext.ApprovalResult{}, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	ver, err := s.activeVersion(ctx, &def)
	if err != nil {
		return ext.ApprovalResult{}, err
	}
	var bizID *uuid.UUID
	if req.BizID != uuid.Nil {
		id := req.BizID
		bizID = &id
	}
	inst, err := s.startWithDefinition(ctx, ident, &def, ver, startParams{
		BizType:  bizType,
		BizID:    bizID,
		Title:    req.Title,
		Summary:  req.Summary,
		FormData: req.FormData,
	})
	if err != nil {
		return ext.ApprovalResult{}, err
	}
	return ext.ApprovalResult{InstanceID: inst.ID, Status: inst.Status}, nil
}

type startParams struct {
	BizType       string
	BizID         *uuid.UUID
	Title         string
	Summary       string
	FormData      map[string]any
	SelfAssignees map[string][]string
}

func (s *Service) activeVersion(ctx context.Context, def *model.WfDefinition) (*model.WfDefinitionVersion, error) {
	if def.ActiveVersionID == nil {
		return nil, httpx.BadRequestKey("workflow.publish_required")
	}
	return s.loadVersion(ctx, *def.ActiveVersionID)
}

func toJSONMap(selfAssignees map[string][]string) model.JSONMap {
	out := model.JSONMap{}
	for k, v := range selfAssignees {
		if strings.TrimSpace(k) == "" || len(v) == 0 {
			continue
		}
		arr := make([]any, 0, len(v))
		for _, s := range v {
			if strings.TrimSpace(s) != "" {
				arr = append(arr, s)
			}
		}
		if len(arr) > 0 {
			out[k] = arr
		}
	}
	return out
}

// startWithDefinition 创建流程实例并推进到首个待办节点（事务内完成）。
func (s *Service) startWithDefinition(ctx context.Context, ident *auth.Identity, def *model.WfDefinition, ver *model.WfDefinitionVersion, p startParams) (*model.WfInstance, error) {
	formData := p.FormData
	if formData == nil {
		formData = map[string]any{}
	}
	g := ver.Graph
	start, ok := engine.FindStartNode(g)
	if !ok {
		return nil, httpx.BadRequestKey("workflow.graph_start_invalid")
	}
	now := time.Now()
	initiatorName := displayNameOf(ident)
	inst := &model.WfInstance{
		InstNo:          generateInstNo(now),
		DefID:           def.ID,
		DefKey:          def.Code,
		DefName:         def.Name,
		VersionID:       ver.ID,
		Version:         ver.Version,
		BizType:         strings.TrimSpace(p.BizType),
		BizID:           p.BizID,
		Title:           strings.TrimSpace(p.Title),
		Summary:         strings.TrimSpace(p.Summary),
		FormData:        model.JSONMap(formData),
		SelfAssignees:   toJSONMap(p.SelfAssignees),
		InitiatorID:     ident.UserID,
		InitiatorName:   initiatorName,
		InitiatorDeptID: ident.DeptID,
		Status:          wfapi.StatusRunning,
		StartedAt:       &now,
		VersionNo:       1,
	}
	if ident.DeptID != nil && s.org != nil {
		if brief, err := s.org.UserBriefByID(ctx, ident.UserID); err == nil && brief != nil && brief.DeptID != nil {
			if chain, err := s.org.DeptChain(ctx, *brief.DeptID); err == nil && len(chain) > 0 {
				inst.InitiatorDeptName = chain[0].Name
			}
		}
	}
	err := s.inTxWithNotify(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Create(inst).Error; err != nil {
			return err
		}
		rootExec := &model.WfExecution{
			InstanceID:     inst.ID,
			CurrentNodeKey: start.ID,
			Status:         "active",
		}
		if err := pgdb.DB(txCtx).Create(rootExec).Error; err != nil {
			return err
		}
		uid := ident.UserID
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID:   inst.ID,
			NodeKey:      start.ID,
			NodeName:     start.Name,
			Action:       wfapi.ActionSubmit,
			OperatorID:   &uid,
			OperatorName: initiatorName,
			Comment:      inst.Summary,
		}); err != nil {
			return err
		}
		if err := s.advanceExecution(txCtx, inst, rootExec, g, uid, initiatorName, "", 0); err != nil {
			return err
		}
		return s.refreshCurrentNodeNames(txCtx, inst.ID, g)
	})
	if err != nil {
		return nil, err
	}
	if err := pgdb.DB(ctx).Where("id = ?", inst.ID).First(inst).Error; err != nil {
		return nil, err
	}
	return inst, nil
}

// SaveDraft 暂存草稿（新建或更新本人草稿）。
func (s *Service) SaveDraft(ctx context.Context, ident *auth.Identity, req SaveDraftReq) (*model.WfInstance, error) {
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("code = ? AND status = 1 AND biz_type = ''", strings.TrimSpace(req.DefKey)).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.definition_not_found")
		}
		return nil, err
	}
	ok, err := s.canUserStartDefinition(ctx, ident, &def)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, httpx.ForbiddenKey("workflow.start_not_allowed")
	}
	ver, err := s.activeVersion(ctx, &def)
	if err != nil {
		return nil, err
	}
	formData := req.FormData
	if formData == nil {
		formData = map[string]any{}
	}
	if req.ID != nil && *req.ID != uuid.Nil {
		var draft model.WfInstance
		if err := pgdb.DB(ctx).Where("id = ? AND initiator_id = ? AND status = ?", *req.ID, ident.UserID, wfapi.StatusDraft).First(&draft).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, httpx.NotFoundKey("workflow.instance_not_found")
			}
			return nil, err
		}
		if err := pgdb.DB(ctx).Model(&model.WfInstance{}).Where("id = ?", draft.ID).Updates(map[string]any{
			"def_id":         def.ID,
			"def_key":        def.Code,
			"def_name":       def.Name,
			"version_id":     ver.ID,
			"version":        ver.Version,
			"title":          strings.TrimSpace(req.Title),
			"form_data":      model.JSONMap(formData),
			"self_assignees": toJSONMap(req.SelfAssignees),
		}).Error; err != nil {
			return nil, err
		}
		if err := pgdb.DB(ctx).Where("id = ?", draft.ID).First(&draft).Error; err != nil {
			return nil, err
		}
		return &draft, nil
	}
	inst := &model.WfInstance{
		InstNo:        generateInstNo(time.Now()),
		DefID:         def.ID,
		DefKey:        def.Code,
		DefName:       def.Name,
		VersionID:     ver.ID,
		Version:       ver.Version,
		Title:         strings.TrimSpace(req.Title),
		FormData:      model.JSONMap(formData),
		SelfAssignees: toJSONMap(req.SelfAssignees),
		InitiatorID:   ident.UserID,
		InitiatorName: displayNameOf(ident),
		Status:        wfapi.StatusDraft,
		VersionNo:     1,
	}
	if ident.DeptID != nil {
		d := *ident.DeptID
		inst.InitiatorDeptID = &d
	}
	if err := pgdb.DB(ctx).Create(inst).Error; err != nil {
		return nil, err
	}
	return inst, nil
}

// DeleteDraft 删除本人草稿。
func (s *Service) DeleteDraft(ctx context.Context, ident *auth.Identity, id uuid.UUID) error {
	var draft model.WfInstance
	if err := pgdb.DB(ctx).Where("id = ? AND initiator_id = ? AND status = ?", id, ident.UserID, wfapi.StatusDraft).First(&draft).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.instance_not_found")
		}
		return err
	}
	return pgdb.DB(ctx).Unscoped().Where("id = ?", id).Delete(&model.WfInstance{}).Error
}

// StartApply 发起申请：支持直接发起、草稿转正、已驳回/已撤回实例原地重提（复用单号与历史轨迹）。
func (s *Service) StartApply(ctx context.Context, ident *auth.Identity, req StartApplyReq) (*model.WfInstance, error) {
	// 原地重提
	if req.ResubmitInstanceID != nil && *req.ResubmitInstanceID != uuid.Nil {
		return s.resubmitInstance(ctx, ident, *req.ResubmitInstanceID, req)
	}
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("code = ? AND status = 1 AND biz_type = ''", strings.TrimSpace(req.DefKey)).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.definition_not_found")
		}
		return nil, err
	}
	ok, err := s.canUserStartDefinition(ctx, ident, &def)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, httpx.ForbiddenKey("workflow.start_not_allowed")
	}
	ver, err := s.activeVersion(ctx, &def)
	if err != nil {
		return nil, err
	}
	formData := req.FormData
	if formData == nil {
		formData = map[string]any{}
	}
	if err := model.ValidateFormData(ver.FormSchema, formData); err != nil {
		return nil, httpx.BadRequestKey("workflow.invalid_form_data", err.Error())
	}
	// 草稿转正：更新草稿实例并继续流转
	if req.DraftID != nil && *req.DraftID != uuid.Nil {
		var draft model.WfInstance
		if err := pgdb.DB(ctx).Where("id = ? AND initiator_id = ? AND status = ?", *req.DraftID, ident.UserID, wfapi.StatusDraft).First(&draft).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, httpx.NotFoundKey("workflow.instance_not_found")
			}
			return nil, err
		}
		if draft.DefKey != def.Code {
			return nil, httpx.BadRequestKey("workflow.draft_def_mismatch")
		}
		now := time.Now()
		g := ver.Graph
		start, ok := engine.FindStartNode(g)
		if !ok {
			return nil, httpx.BadRequestKey("workflow.graph_start_invalid")
		}
		initiatorName := displayNameOf(ident)
		err := s.inTxWithNotify(ctx, func(txCtx context.Context) error {
			if err := pgdb.DB(txCtx).Model(&model.WfInstance{}).Where("id = ?", draft.ID).Updates(map[string]any{
				"version_id":     ver.ID,
				"version":        ver.Version,
				"def_name":       def.Name,
				"title":          strings.TrimSpace(req.Title),
				"summary":        strings.TrimSpace(req.Summary),
				"form_data":      model.JSONMap(formData),
				"self_assignees": toJSONMap(req.SelfAssignees),
				"status":         wfapi.StatusRunning,
				"started_at":     now,
				"finished_at":    nil,
				"duration_sec":   0,
				"lock_version":   2,
			}).Error; err != nil {
				return err
			}
			draft.VersionID = ver.ID
			draft.Version = ver.Version
			draft.DefName = def.Name
			draft.Title = strings.TrimSpace(req.Title)
			draft.Summary = strings.TrimSpace(req.Summary)
			draft.FormData = model.JSONMap(formData)
			draft.SelfAssignees = toJSONMap(req.SelfAssignees)
			draft.Status = wfapi.StatusRunning
			draft.StartedAt = &now
			draft.FinishedAt = nil
			draft.DurationSec = 0
			draft.VersionNo = 2
			rootExec := &model.WfExecution{InstanceID: draft.ID, CurrentNodeKey: start.ID, Status: "active"}
			if err := pgdb.DB(txCtx).Create(rootExec).Error; err != nil {
				return err
			}
			uid := ident.UserID
			if err := s.appendHistory(txCtx, model.WfHistory{
				InstanceID:   draft.ID,
				NodeKey:      start.ID,
				NodeName:     start.Name,
				Action:       wfapi.ActionSubmit,
				OperatorID:   &uid,
				OperatorName: initiatorName,
				Comment:      draft.Summary,
			}); err != nil {
				return err
			}
			if err := s.advanceExecution(txCtx, &draft, rootExec, g, uid, initiatorName, "", 0); err != nil {
				return err
			}
			return s.refreshCurrentNodeNames(txCtx, draft.ID, g)
		})
		if err != nil {
			return nil, err
		}
		if err := pgdb.DB(ctx).Where("id = ?", draft.ID).First(&draft).Error; err != nil {
			return nil, err
		}
		return &draft, nil
	}
	return s.startWithDefinition(ctx, ident, &def, ver, startParams{
		Title:         req.Title,
		Summary:       req.Summary,
		FormData:      formData,
		SelfAssignees: req.SelfAssignees,
	})
}

func (s *Service) resubmitInstance(ctx context.Context, ident *auth.Identity, instanceID uuid.UUID, req StartApplyReq) (*model.WfInstance, error) {
	var inst model.WfInstance
	if err := pgdb.DB(ctx).Where("id = ?", instanceID).First(&inst).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.instance_not_found")
		}
		return nil, err
	}
	if inst.InitiatorID != ident.UserID {
		return nil, httpx.ForbiddenKey("workflow.not_initiator")
	}
	if inst.Status != wfapi.StatusRejected && inst.Status != wfapi.StatusWithdrawn {
		return nil, httpx.BadRequestKey("workflow.resubmit_status_invalid")
	}
	if strings.TrimSpace(req.DefKey) != "" && strings.TrimSpace(req.DefKey) != inst.DefKey {
		return nil, httpx.BadRequestKey("workflow.draft_def_mismatch")
	}
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("code = ? AND status = 1 AND biz_type = ''", inst.DefKey).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.definition_not_found")
		}
		return nil, err
	}
	ok, err := s.canUserStartDefinition(ctx, ident, &def)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, httpx.ForbiddenKey("workflow.start_not_allowed")
	}
	ver, err := s.activeVersion(ctx, &def)
	if err != nil {
		return nil, err
	}
	formData := req.FormData
	if formData == nil {
		formData = map[string]any(inst.FormData)
	}
	if err := model.ValidateFormData(ver.FormSchema, formData); err != nil {
		return nil, httpx.BadRequestKey("workflow.invalid_form_data", err.Error())
	}
	g := ver.Graph
	start, ok := engine.FindStartNode(g)
	if !ok {
		return nil, httpx.BadRequestKey("workflow.graph_start_invalid")
	}
	now := time.Now()
	initiatorName := displayNameOf(ident)
	err = s.inTxWithNotify(ctx, func(txCtx context.Context) error {
		// 防御性清理可能残留的活跃执行流与待办任务
		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("instance_id = ? AND status IN ?", inst.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Updates(map[string]any{"status": wfapi.TaskCancelled, "handled_at": now}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&model.WfExecution{}).
			Where("instance_id = ? AND status IN ?", inst.ID, []string{"active", "waiting_join"}).
			Updates(map[string]any{"status": "cancelled"}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&model.WfInstance{}).Where("id = ?", inst.ID).Updates(map[string]any{
			"version_id":         ver.ID,
			"version":            ver.Version,
			"def_name":           def.Name,
			"title":              strings.TrimSpace(req.Title),
			"summary":            strings.TrimSpace(req.Summary),
			"form_data":          model.JSONMap(formData),
			"self_assignees":     toJSONMap(req.SelfAssignees),
			"status":             wfapi.StatusRunning,
			"current_node_names": "",
			"finished_at":        nil,
			"duration_sec":       0,
			"initiator_deleted":  false,
			"started_at":         now,
			"lock_version":       inst.VersionNo + 1,
		}).Error; err != nil {
			return err
		}
		inst.VersionID = ver.ID
		inst.Version = ver.Version
		inst.DefName = def.Name
		inst.Title = strings.TrimSpace(req.Title)
		inst.Summary = strings.TrimSpace(req.Summary)
		inst.FormData = model.JSONMap(formData)
		inst.SelfAssignees = toJSONMap(req.SelfAssignees)
		inst.Status = wfapi.StatusRunning
		inst.CurrentNodeNames = ""
		inst.FinishedAt = nil
		inst.DurationSec = 0
		inst.StartedAt = &now
		inst.VersionNo++

		rootExec := &model.WfExecution{InstanceID: inst.ID, CurrentNodeKey: start.ID, Status: "active"}
		if err := pgdb.DB(txCtx).Create(rootExec).Error; err != nil {
			return err
		}
		uid := ident.UserID
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID:   inst.ID,
			NodeKey:      start.ID,
			NodeName:     start.Name,
			Action:       wfapi.ActionResubmit,
			OperatorID:   &uid,
			OperatorName: initiatorName,
			Comment:      "申请人修改后重新提交",
		}); err != nil {
			return err
		}
		if err := s.advanceExecution(txCtx, &inst, rootExec, g, uid, initiatorName, "", 0); err != nil {
			return err
		}
		return s.refreshCurrentNodeNames(txCtx, inst.ID, g)
	})
	if err != nil {
		return nil, err
	}
	if err := pgdb.DB(ctx).Where("id = ?", inst.ID).First(&inst).Error; err != nil {
		return nil, err
	}
	return &inst, nil
}

// Withdraw 发起人撤回审批。
func (s *Service) Withdraw(ctx context.Context, ident *auth.Identity, id uuid.UUID, comment string) error {
	var inst model.WfInstance
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&inst).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.instance_not_found")
		}
		return err
	}
	if inst.InitiatorID != ident.UserID {
		return httpx.ForbiddenKey("workflow.not_initiator")
	}
	if inst.Status != wfapi.StatusRunning {
		return httpx.BadRequestKey("workflow.withdraw_status_invalid")
	}
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", inst.DefID).First(&def).Error; err != nil {
		return err
	}
	var approvedCount int64
	if err := pgdb.DB(ctx).Model(&model.WfHistory{}).
		Where("instance_id = ? AND action = ?", inst.ID, wfapi.ActionApprove).
		Count(&approvedCount).Error; err != nil {
		return err
	}
	if approvedCount > 0 && !def.Settings.AllowWithdrawAfterFirstApprove {
		return httpx.BadRequestKey("workflow.withdraw_after_approve_forbidden")
	}
	operatorName := displayNameOf(ident)
	comment = strings.TrimSpace(comment)
	now := time.Now()
	return s.inTxWithNotify(ctx, func(txCtx context.Context) error {
		var tasks []model.WfTask
		if err := pgdb.DB(txCtx).Where("instance_id = ? AND status IN ?", inst.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Find(&tasks).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("instance_id = ? AND status IN ?", inst.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Updates(map[string]any{"status": wfapi.TaskCancelled, "handled_at": now}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&model.WfExecution{}).
			Where("instance_id = ? AND status IN ?", inst.ID, []string{"active", "waiting_join"}).
			Updates(map[string]any{"status": "cancelled"}).Error; err != nil {
			return err
		}
		duration := durationSince(inst.StartedAt, now)
		if err := pgdb.DB(txCtx).Model(&model.WfInstance{}).Where("id = ?", inst.ID).Updates(map[string]any{
			"status":             wfapi.StatusWithdrawn,
			"current_node_names": "",
			"finished_at":        now,
			"duration_sec":       duration,
			"lock_version":       inst.VersionNo + 1,
		}).Error; err != nil {
			return err
		}
		inst.Status = wfapi.StatusWithdrawn
		inst.FinishedAt = &now
		inst.DurationSec = duration
		inst.CurrentNodeNames = ""
		uid := ident.UserID
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID:   inst.ID,
			Action:       wfapi.ActionWithdraw,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      comment,
		}); err != nil {
			return err
		}
		if err := s.invokeBizHandler(txCtx, &inst, wfapi.StatusWithdrawn, comment, uid, operatorName); err != nil {
			return err
		}
		s.notifyWithdraw(txCtx, &inst, tasks)
		s.notifyResult(txCtx, &inst, wfapi.StatusWithdrawn, operatorName, comment)
		return nil
	})
}

// Remind 发起人催办当前待办任务。
func (s *Service) Remind(ctx context.Context, ident *auth.Identity, id uuid.UUID, comment string) error {
	var inst model.WfInstance
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&inst).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.instance_not_found")
		}
		return err
	}
	if inst.InitiatorID != ident.UserID {
		return httpx.ForbiddenKey("workflow.not_initiator")
	}
	if inst.Status != wfapi.StatusRunning {
		return httpx.BadRequestKey("workflow.remind_status_invalid")
	}
	var tasks []model.WfTask
	if err := pgdb.DB(ctx).Where("instance_id = ? AND status = ?", inst.ID, wfapi.TaskPending).Find(&tasks).Error; err != nil {
		return err
	}
	if len(tasks) == 0 {
		return httpx.BadRequestKey("workflow.no_pending_task")
	}
	comment = strings.TrimSpace(comment)
	operatorName := displayNameOf(ident)
	uid := ident.UserID
	return s.inTxWithNotify(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("instance_id = ? AND status = ?", inst.ID, wfapi.TaskPending).
			UpdateColumn("remind_count", gorm.Expr("remind_count + 1")).Error; err != nil {
			return err
		}
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID:   inst.ID,
			Action:       wfapi.ActionRemind,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      comment,
		}); err != nil {
			return err
		}
		for i := range tasks {
			tasks[i].RemindCount++
			s.notifyRemind(txCtx, &inst, &tasks[i], comment)
		}
		return nil
	})
}

// Terminate 管理员强制终止运行中的实例。
func (s *Service) Terminate(ctx context.Context, ident *auth.Identity, id uuid.UUID, comment string) error {
	var inst model.WfInstance
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&inst).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.instance_not_found")
		}
		return err
	}
	if inst.Status != wfapi.StatusRunning {
		return httpx.BadRequestKey("workflow.terminate_status_invalid")
	}
	operatorName := displayNameOf(ident)
	comment = strings.TrimSpace(comment)
	now := time.Now()
	return s.inTxWithNotify(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("instance_id = ? AND status IN ?", inst.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Updates(map[string]any{"status": wfapi.TaskCancelled, "handled_at": now}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&model.WfExecution{}).
			Where("instance_id = ? AND status IN ?", inst.ID, []string{"active", "waiting_join"}).
			Updates(map[string]any{"status": "cancelled"}).Error; err != nil {
			return err
		}
		duration := durationSince(inst.StartedAt, now)
		if err := pgdb.DB(txCtx).Model(&model.WfInstance{}).Where("id = ?", inst.ID).Updates(map[string]any{
			"status":             wfapi.StatusTerminated,
			"current_node_names": "",
			"finished_at":        now,
			"duration_sec":       duration,
			"lock_version":       inst.VersionNo + 1,
		}).Error; err != nil {
			return err
		}
		inst.Status = wfapi.StatusTerminated
		inst.FinishedAt = &now
		inst.DurationSec = duration
		inst.CurrentNodeNames = ""
		uid := ident.UserID
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID:   inst.ID,
			Action:       wfapi.ActionTerminate,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      comment,
		}); err != nil {
			return err
		}
		if err := s.invokeBizHandler(txCtx, &inst, wfapi.StatusTerminated, comment, uid, operatorName); err != nil {
			return err
		}
		s.notifyResult(txCtx, &inst, wfapi.StatusTerminated, operatorName, comment)
		return nil
	})
}

// DeleteMyInstance 发起人删除：草稿或无审批痕迹的已撤回实例物理删除，其余有痕迹的仅对发起人隐藏。
func (s *Service) DeleteMyInstance(ctx context.Context, ident *auth.Identity, id uuid.UUID) (bool, error) {
	var inst model.WfInstance
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&inst).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, httpx.NotFoundKey("workflow.instance_not_found")
		}
		return false, err
	}
	if inst.InitiatorID != ident.UserID {
		return false, httpx.ForbiddenKey("workflow.not_initiator")
	}
	switch inst.Status {
	case wfapi.StatusDraft:
		if err := pgdb.DB(ctx).Unscoped().Where("id = ?", id).Delete(&model.WfInstance{}).Error; err != nil {
			return false, err
		}
		return true, nil
	case wfapi.StatusRejected, wfapi.StatusWithdrawn:
		var humanRecords int64
		if err := pgdb.DB(ctx).Model(&model.WfHistory{}).
			Where("instance_id = ? AND action IN ?", id, []string{wfapi.ActionApprove, wfapi.ActionReject, wfapi.ActionTransfer, wfapi.ActionAddSign}).
			Count(&humanRecords).Error; err != nil {
			return false, err
		}
		if humanRecords == 0 {
			if err := s.physicalDeleteInstances(ctx, []uuid.UUID{id}); err != nil {
				return false, err
			}
			return true, nil
		}
		if err := pgdb.DB(ctx).Model(&model.WfInstance{}).Where("id = ?", id).Update("initiator_deleted", true).Error; err != nil {
			return false, err
		}
		return false, nil
	default:
		return false, httpx.BadRequestKey("workflow.delete_my_status_invalid")
	}
}

// AdminRemove 管理员物理清理单个终态实例。
func (s *Service) AdminRemove(ctx context.Context, id uuid.UUID) error {
	var inst model.WfInstance
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&inst).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.instance_not_found")
		}
		return err
	}
	if !isTerminalStatus(inst.Status) {
		return httpx.BadRequestKey("workflow.purge_terminal_only")
	}
	return s.physicalDeleteInstances(ctx, []uuid.UUID{id})
}

// AdminBatchRemove 管理员批量物理清理终态实例（单次上限 500）。
func (s *Service) AdminBatchRemove(ctx context.Context, ids []uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	if len(ids) > 500 {
		return 0, httpx.BadRequestKey("workflow.batch_too_many", 500)
	}
	var insts []model.WfInstance
	if err := pgdb.DB(ctx).Where("id IN ?", ids).Find(&insts).Error; err != nil {
		return 0, err
	}
	valid := make([]uuid.UUID, 0, len(insts))
	for _, inst := range insts {
		if isTerminalStatus(inst.Status) {
			valid = append(valid, inst.ID)
		}
	}
	if len(valid) == 0 {
		return 0, nil
	}
	if err := s.physicalDeleteInstances(ctx, valid); err != nil {
		return 0, err
	}
	return int64(len(valid)), nil
}

// AdminPurge 按条件清理终态实例（支持 dryRun 预览）。
func (s *Service) AdminPurge(ctx context.Context, req PurgeReq) (*PurgeResult, error) {
	statuses := req.Statuses
	if len(statuses) == 0 {
		statuses = []string{wfapi.StatusApproved, wfapi.StatusRejected, wfapi.StatusWithdrawn, wfapi.StatusTerminated}
	}
	for _, st := range statuses {
		if !isTerminalStatus(st) {
			return nil, httpx.BadRequestKey("workflow.purge_terminal_only")
		}
	}
	db := pgdb.DB(ctx).Model(&model.WfInstance{}).Where("status IN ?", statuses)
	if dk := strings.TrimSpace(req.DefKey); dk != "" {
		db = db.Where("def_key = ?", dk)
	}
	if fb := strings.TrimSpace(req.FinishedBefore); fb != "" {
		t, err := time.ParseInLocation("2006-01-02", fb, time.Local)
		if err != nil {
			return nil, httpx.BadRequestKey("workflow.invalid_date")
		}
		end := t.AddDate(0, 0, 1)
		db = db.Where("finished_at IS NOT NULL AND finished_at < ?", end)
	}
	if req.OnlyInitiatorDeleted {
		db = db.Where("initiator_deleted = true")
	}
	var ids []uuid.UUID
	if err := db.Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	res := &PurgeResult{Matched: int64(len(ids)), DryRun: req.DryRun}
	if req.DryRun || len(ids) == 0 {
		return res, nil
	}
	for start := 0; start < len(ids); start += 200 {
		end := start + 200
		if end > len(ids) {
			end = len(ids)
		}
		if err := s.physicalDeleteInstances(ctx, ids[start:end]); err != nil {
			return nil, err
		}
	}
	res.Removed = int64(len(ids))
	return res, nil
}

// physicalDeleteInstances 在单事务内级联物理删除实例全部运行时数据并触发业务解绑钩子。
func (s *Service) physicalDeleteInstances(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.inTxWithNotify(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Where("instance_id IN ?", ids).Delete(&model.WfTask{}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("instance_id IN ?", ids).Delete(&model.WfExecution{}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("instance_id IN ?", ids).Delete(&model.WfHistory{}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("instance_id IN ?", ids).Delete(&model.WfCC{}).Error; err != nil {
			return err
		}
		if err := s.runPurgeHooks(txCtx, ids); err != nil {
			return err
		}
		return pgdb.DB(txCtx).Unscoped().Where("id IN ?", ids).Delete(&model.WfInstance{}).Error
	})
}

// ListInstances 统一实例查询：按数据权限过滤（管理员看全部；普通用户按参与人 ∪ 部门数据权限 ∪ 查询共享授权）。
func (s *Service) ListInstances(ctx context.Context, ident *auth.Identity, q InstanceQuery) (httpx.PageResult[model.WfInstance], error) {
	offset, limit := q.Normalize()
	db, err := s.buildInstanceQuery(ctx, ident, q)
	if err != nil {
		return httpx.PageResult[model.WfInstance]{}, err
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[model.WfInstance]{}, err
	}
	var list []model.WfInstance
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[model.WfInstance]{}, err
	}
	return httpx.PageResult[model.WfInstance]{List: list, Total: total}, nil
}

// ExportInstances 导出符合查询条件的实例（最多 5000 条）。
func (s *Service) ExportInstances(ctx context.Context, ident *auth.Identity, q InstanceQuery) ([]model.WfInstance, error) {
	db, err := s.buildInstanceQuery(ctx, ident, q)
	if err != nil {
		return nil, err
	}
	var list []model.WfInstance
	if err := db.Order("created_at DESC").Limit(5000).Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) buildInstanceQuery(ctx context.Context, ident *auth.Identity, q InstanceQuery) (*gorm.DB, error) {
	db := pgdb.DB(ctx).Model(&model.WfInstance{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("title ILIKE ? OR def_name ILIKE ? OR initiator_name ILIKE ? OR inst_no ILIKE ?", like, like, like, like)
	}
	if dk := strings.TrimSpace(q.DefKey); dk != "" {
		db = db.Where("def_key = ?", dk)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		db = db.Where("status = ?", st)
	}
	if in := strings.TrimSpace(q.InitiatorName); in != "" {
		db = db.Where("initiator_name ILIKE ?", "%"+in+"%")
	}
	if sd := strings.TrimSpace(q.StartDate); sd != "" {
		if t, err := time.ParseInLocation("2006-01-02", sd, time.Local); err == nil {
			db = db.Where("created_at >= ?", t)
		}
	}
	if ed := strings.TrimSpace(q.EndDate); ed != "" {
		if t, err := time.ParseInLocation("2006-01-02", ed, time.Local); err == nil {
			db = db.Where("created_at < ?", t.AddDate(0, 0, 1))
		}
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		var defIDs []uuid.UUID
		if err := pgdb.DB(ctx).Model(&model.WfDefinition{}).Where("category = ?", cat).Pluck("id", &defIDs).Error; err != nil {
			return nil, err
		}
		if len(defIDs) == 0 {
			db = db.Where("1 = 0")
			return db, nil
		}
		db = db.Where("def_id IN ?", defIDs)
	}
	scope, _ := authz.FromCtx(ctx)
	if ident == nil {
		db = db.Where("1 = 0")
		return db, nil
	}
	if scope == nil {
		// 无数据权限上下文时仅允许查看本人发起的实例，避免越权
		return db.Where("initiator_id = ?", ident.UserID), nil
	}
	if scope.IsAdmin || scope.AllData {
		return db, nil
	}

	// 参与人（待办/已办任务、抄送）∪ 部门数据权限 ∪ 查询共享授权
	var taskInstIDs []uuid.UUID
	if err := pgdb.DB(ctx).Model(&model.WfTask{}).Where("assignee_id = ?", ident.UserID).
		Distinct("instance_id").Pluck("instance_id", &taskInstIDs).Error; err != nil {
		return nil, err
	}
	var ccInstIDs []uuid.UUID
	if err := pgdb.DB(ctx).Model(&model.WfCC{}).Where("user_id = ?", ident.UserID).
		Distinct("instance_id").Pluck("instance_id", &ccInstIDs).Error; err != nil {
		return nil, err
	}
	sharedDefIDs, err := s.querySharedDefIDs(ctx, ident, scope)
	if err != nil {
		return nil, err
	}

	var conds []string
	var args []any
	conds = append(conds, "initiator_id = ?")
	args = append(args, ident.UserID)
	partIDs := append(append([]uuid.UUID{}, taskInstIDs...), ccInstIDs...)
	if len(partIDs) > 0 {
		conds = append(conds, "id IN ?")
		args = append(args, dedupeUUIDs(partIDs))
	}
	if len(sharedDefIDs) > 0 {
		conds = append(conds, "def_id IN ?")
		args = append(args, sharedDefIDs)
	}
	// 部门数据权限
	var deptIDs []uuid.UUID
	if scope.OwnDeptAndSub && scope.DeptID != nil {
		deptIDs = append(deptIDs, s.deptSubtreeIDs(ctx, *scope.DeptID)...)
	}
	if scope.OwnDeptOnly && scope.DeptID != nil {
		deptIDs = append(deptIDs, *scope.DeptID)
	}
	deptIDs = append(deptIDs, scope.CustomDeptIDs...)
	if len(deptIDs) > 0 {
		conds = append(conds, "initiator_dept_id IN ?")
		args = append(args, dedupeUUIDs(deptIDs))
	}
	db = db.Where("("+strings.Join(conds, " OR ")+")", args...)
	return db, nil
}

func (s *Service) deptSubtreeIDs(ctx context.Context, deptID uuid.UUID) []uuid.UUID {
	if s.org == nil {
		return []uuid.UUID{deptID}
	}
	all, err := s.org.ListDeptOptions(ctx)
	if err != nil {
		return []uuid.UUID{deptID}
	}
	out := []uuid.UUID{deptID}
	children := map[uuid.UUID][]uuid.UUID{}
	for _, d := range all {
		if d.ParentID != nil {
			children[*d.ParentID] = append(children[*d.ParentID], d.ID)
		}
	}
	queue := []uuid.UUID{deptID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, ch := range children[cur] {
			out = append(out, ch)
			queue = append(queue, ch)
		}
	}
	return out
}

// querySharedDefIDs 返回通过「查询共享授权」对当前用户开放的流程定义 ID。
func (s *Service) querySharedDefIDs(ctx context.Context, ident *auth.Identity, scope *authz.Scope) ([]uuid.UUID, error) {
	if ident == nil {
		return nil, nil
	}
	var rules []model.WfDefinitionScope
	if err := pgdb.DB(ctx).Where("scope_type = ?", model.ScopeQuery).Find(&rules).Error; err != nil {
		return nil, err
	}
	if len(rules) == 0 {
		return nil, nil
	}
	roleSet, deptSet, myDeptID, err := s.userScopeContext(ctx, ident)
	if err != nil {
		return nil, err
	}
	var defIDs []uuid.UUID
	for _, r := range rules {
		matched := false
		switch r.TargetType {
		case model.TargetUser:
			matched = r.TargetID == ident.UserID
		case model.TargetRole:
			matched = roleSet[r.TargetID]
		case model.TargetDept:
			if r.IncludeSub {
				matched = deptSet[r.TargetID]
			} else {
				matched = myDeptID != uuid.Nil && r.TargetID == myDeptID
			}
		}
		if matched {
			defIDs = append(defIDs, r.DefID)
		}
	}
	_ = scope
	return dedupeUUIDs(defIDs), nil
}

// ListMyInstances 我发起的实例（不含已隐藏）。
func (s *Service) ListMyInstances(ctx context.Context, uid uuid.UUID, q InstanceQuery) (httpx.PageResult[model.WfInstance], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.WfInstance{}).Where("initiator_id = ? AND initiator_deleted = false", uid)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("title ILIKE ? OR def_name ILIKE ? OR inst_no ILIKE ?", like, like, like)
	}
	if dk := strings.TrimSpace(q.DefKey); dk != "" {
		db = db.Where("def_key = ?", dk)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		db = db.Where("status = ?", st)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[model.WfInstance]{}, err
	}
	var list []model.WfInstance
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[model.WfInstance]{}, err
	}
	return httpx.PageResult[model.WfInstance]{List: list, Total: total}, nil
}

// GetMyStats 我发起的申请状态统计。
func (s *Service) GetMyStats(ctx context.Context, uid uuid.UUID) (*MyStats, error) {
	var rows []struct {
		Status string
		Cnt    int64
	}
	if err := pgdb.DB(ctx).Model(&model.WfInstance{}).
		Select("status, COUNT(*) AS cnt").
		Where("initiator_id = ? AND initiator_deleted = false", uid).
		Group("status").Scan(&rows).Error; err != nil {
		return nil, err
	}
	stats := &MyStats{}
	for _, r := range rows {
		switch r.Status {
		case wfapi.StatusDraft:
			stats.Draft = r.Cnt
		case wfapi.StatusRunning:
			stats.Running = r.Cnt
		case wfapi.StatusApproved:
			stats.Approved = r.Cnt
		case wfapi.StatusRejected:
			stats.Rejected = r.Cnt
		case wfapi.StatusWithdrawn:
			stats.Withdrawn = r.Cnt
		}
	}
	return stats, nil
}

// GetInstanceDetail 查询实例详情（校验可见性后返回流程图、表单、任务、轨迹、抄送与业务数据）。
func (s *Service) GetInstanceDetail(ctx context.Context, ident *auth.Identity, id uuid.UUID) (*InstanceDetail, error) {
	var inst model.WfInstance
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&inst).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.instance_not_found")
		}
		return nil, err
	}
	var ver model.WfDefinitionVersion
	if err := pgdb.DB(ctx).Where("id = ?", inst.VersionID).First(&ver).Error; err != nil {
		return nil, err
	}
	var tasks []model.WfTask
	if err := pgdb.DB(ctx).Where("instance_id = ?", id).Order("created_at ASC").Find(&tasks).Error; err != nil {
		return nil, err
	}
	var history []model.WfHistory
	if err := pgdb.DB(ctx).Where("instance_id = ?", id).Order("created_at ASC").Find(&history).Error; err != nil {
		return nil, err
	}
	var ccs []model.WfCC
	if err := pgdb.DB(ctx).Where("instance_id = ?", id).Order("created_at ASC").Find(&ccs).Error; err != nil {
		return nil, err
	}
	if ident != nil && inst.InitiatorID != ident.UserID {
		visible, err := s.canViewInstance(ctx, ident, &inst, tasks, ccs)
		if err != nil {
			return nil, err
		}
		if !visible {
			return nil, httpx.ForbiddenKey("workflow.detail_forbidden")
		}
	}
	detail := &InstanceDetail{
		Instance:        inst,
		Graph:           ver.Graph,
		FormSchema:      ver.FormSchema,
		Tasks:           tasks,
		History:         history,
		CCs:             ccs,
		BizData:         s.loadBizData(ctx, &inst),
		ReturnableNodes: []ReturnableNode{},
	}
	if ident != nil {
		detail.ReturnableNodes = s.returnableNodesFor(ident, &inst, ver.Graph, tasks, history)
	}
	return detail, nil
}

func (s *Service) canViewInstance(ctx context.Context, ident *auth.Identity, inst *model.WfInstance, tasks []model.WfTask, ccs []model.WfCC) (bool, error) {
	scope, _ := authz.FromCtx(ctx)
	if scope != nil && (scope.IsAdmin || scope.AllData) {
		return true, nil
	}
	for i := range tasks {
		if tasks[i].AssigneeID == ident.UserID {
			return true, nil
		}
	}
	for i := range ccs {
		if ccs[i].UserID == ident.UserID {
			return true, nil
		}
	}
	shared, err := s.querySharedDefIDs(ctx, ident, scope)
	if err != nil {
		return false, err
	}
	for _, defID := range shared {
		if defID == inst.DefID {
			return true, nil
		}
	}
	if scope != nil {
		deptIDs := []uuid.UUID{}
		if scope.OwnDeptAndSub && scope.DeptID != nil {
			deptIDs = append(deptIDs, s.deptSubtreeIDs(ctx, *scope.DeptID)...)
		}
		if scope.OwnDeptOnly && scope.DeptID != nil {
			deptIDs = append(deptIDs, *scope.DeptID)
		}
		deptIDs = append(deptIDs, scope.CustomDeptIDs...)
		if inst.InitiatorDeptID != nil {
			for _, d := range deptIDs {
				if d == *inst.InitiatorDeptID {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// returnableNodesFor 计算当前用户待办任务可退回的审批节点（本轮已通过且不在并行分支内）。
func (s *Service) returnableNodesFor(ident *auth.Identity, inst *model.WfInstance, g model.WorkflowGraph, tasks []model.WfTask, history []model.WfHistory) []ReturnableNode {
	if inst.Status != wfapi.StatusRunning || ident == nil {
		return []ReturnableNode{}
	}
	var myTask *model.WfTask
	for i := range tasks {
		if tasks[i].AssigneeID == ident.UserID && tasks[i].Status == wfapi.TaskPending && tasks[i].TaskType == wfapi.TaskTypeApprove {
			myTask = &tasks[i]
		}
	}
	if myTask == nil {
		return []ReturnableNode{}
	}
	passed := collectCurrentRoundPassedNodes(history, myTask.NodeKey)
	out := make([]ReturnableNode, 0, len(passed))
	for _, key := range passed {
		n, ok := engine.FindNode(g, key)
		if !ok || n.Type != engine.NodeApprove {
			continue
		}
		if engine.IsInParallelBranch(g, key) {
			continue
		}
		out = append(out, ReturnableNode{NodeKey: n.ID, NodeName: n.Name})
	}
	return out
}

// collectCurrentRoundPassedNodes 返回本轮（最后一次重提/驳回之后）已通过的审批节点键列表（按通过顺序）。
func collectCurrentRoundPassedNodes(history []model.WfHistory, excludeNodeKey string) []string {
	startIdx := 0
	for i := len(history) - 1; i >= 0; i-- {
		switch history[i].Action {
		case wfapi.ActionResubmit, wfapi.ActionReject:
			startIdx = i + 1
		}
		if startIdx > 0 {
			break
		}
	}
	seen := map[string]bool{}
	var out []string
	for i := startIdx; i < len(history); i++ {
		h := history[i]
		if h.Action != wfapi.ActionApprove {
			continue
		}
		if h.NodeKey == excludeNodeKey || seen[h.NodeKey] {
			continue
		}
		seen[h.NodeKey] = true
		out = append(out, h.NodeKey)
	}
	return out
}

func isTerminalStatus(status string) bool {
	switch status {
	case wfapi.StatusApproved, wfapi.StatusRejected, wfapi.StatusWithdrawn, wfapi.StatusTerminated:
		return true
	}
	return false
}

func durationSince(start *time.Time, end time.Time) int64 {
	if start == nil {
		return 0
	}
	if d := int64(end.Sub(*start).Seconds()); d > 0 {
		return d
	}
	return 0
}

func generateInstNo(now time.Time) string {
	return fmt.Sprintf("WF%s%s", now.Format("20060102150405"), strings.ToUpper(pgdb.NewID().String()[:6]))
}

// lockInstance 事务内对实例行加排他锁并返回最新数据。
func lockInstance(txCtx context.Context, id uuid.UUID) (*model.WfInstance, error) {
	var inst model.WfInstance
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&inst).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.instance_not_found")
		}
		return nil, err
	}
	return &inst, nil
}
