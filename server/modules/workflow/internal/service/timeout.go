package service

import (
	"context"
	"time"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/log"
	"base-admin/pkg/appkit/pgdb"

	"go.uber.org/zap"
)

// RunTimeoutScan 扫描超时未处理的任务并按节点 timeoutAction 执行（remind / auto_pass / auto_reject）。
// 由调度中心任务 workflow.timeout_scan 调用；单次最多处理 200 条。
func (s *Service) RunTimeoutScan(ctx context.Context) error {
	now := time.Now()
	var tasks []model.WfTask
	if err := pgdb.DB(ctx).
		Where("status = ? AND due_at IS NOT NULL AND due_at <= ?", wfapi.TaskPending, now).
		Order("due_at ASC").Limit(200).Find(&tasks).Error; err != nil {
		return err
	}
	logger := log.FromCtx(ctx)
	for i := range tasks {
		t := &tasks[i]
		var inst model.WfInstance
		if err := pgdb.DB(ctx).Where("id = ?", t.InstanceID).First(&inst).Error; err != nil {
			continue
		}
		if inst.Status != wfapi.StatusRunning {
			continue
		}
		ver, err := s.loadVersion(ctx, inst.VersionID)
		if err != nil {
			continue
		}
		node, ok := engine.FindNode(ver.Graph, t.NodeKey)
		if !ok {
			continue
		}
		action := node.TimeoutAction
		if action == "" {
			action = "remind"
		}
		ident := &auth.Identity{UserID: t.AssigneeID, Username: t.AssigneeName, Nickname: t.AssigneeName}
		switch action {
		case "auto_pass":
			if err := s.ApproveTask(ctx, ident, t.ID, ApproveReq{Comment: "审批超时自动通过"}); err != nil {
				logger.Warn("workflow: timeout auto_pass failed", zap.String("taskId", t.ID.String()), zap.Error(err))
			}
		case "auto_reject":
			if err := s.RejectTask(ctx, ident, t.ID, RejectReq{Comment: "审批超时自动驳回"}); err != nil {
				logger.Warn("workflow: timeout auto_reject failed", zap.String("taskId", t.ID.String()), zap.Error(err))
			}
		default: // remind
			hours := node.TimeoutHours
			if hours <= 0 {
				hours = 24
			}
			next := now.Add(time.Duration(hours) * time.Hour)
			if err := pgdb.DB(ctx).Model(&model.WfTask{}).Where("id = ? AND status = ?", t.ID, wfapi.TaskPending).
				Updates(map[string]any{
					"remind_count": t.RemindCount + 1,
					"due_at":       next,
				}).Error; err != nil {
				logger.Warn("workflow: timeout remind update failed", zap.String("taskId", t.ID.String()), zap.Error(err))
				continue
			}
			t.RemindCount++
			s.notifyRemind(ctx, &inst, t, "审批任务已超时，请尽快处理")
		}
	}
	return nil
}
