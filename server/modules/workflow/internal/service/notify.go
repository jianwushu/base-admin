package service

import (
	"context"
	"fmt"
	"strings"

	msgapi "base-admin/modules/platform/api"
	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/log"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// 审批通知跳转的前端路由。
const (
	notifyURLTodo = "/workflow/todo"
	notifyURLCC   = "/workflow/cc"
	notifyURLMine = "/workflow/mine"
)

type notifyEvent struct {
	UserIDs   []uuid.UUID
	Title     string
	Content   string
	ActionURL string
	DedupKey  string
	Level     string
	BizID     *uuid.UUID
}

type notifyCollectorKey struct{}

// withNotifyCollector 在事务上下文中挂载通知事件收集器：事务提交成功后才统一发送，
// 事务回滚则丢弃，避免误通知。
func withNotifyCollector(ctx context.Context) (context.Context, *[]notifyEvent) {
	events := &[]notifyEvent{}
	return context.WithValue(ctx, notifyCollectorKey{}, events), events
}

// inTxWithNotify 开启事务并在提交成功后派发事务内收集的通知事件。
func (s *Service) inTxWithNotify(ctx context.Context, fn func(txCtx context.Context) error) error {
	txCtx, events := withNotifyCollector(ctx)
	if err := s.k.Tx.InTx(txCtx, fn); err != nil {
		return err
	}
	s.flushNotifyEvents(ctx, *events)
	return nil
}

func (s *Service) enqueueNotify(ctx context.Context, ev notifyEvent) {
	if s == nil || len(ev.UserIDs) == 0 || strings.TrimSpace(ev.Title) == "" {
		return
	}
	if ev.Level == "" {
		ev.Level = msgapi.LevelWarn
	}
	ev.Title = truncateRunes(strings.TrimSpace(ev.Title), 190)
	if c, ok := ctx.Value(notifyCollectorKey{}).(*[]notifyEvent); ok && c != nil {
		*c = append(*c, ev)
		return
	}
	s.sendNotifyEvent(ctx, ev)
}

func (s *Service) flushNotifyEvents(ctx context.Context, events []notifyEvent) {
	for _, ev := range events {
		s.sendNotifyEvent(ctx, ev)
	}
}

func (s *Service) sendNotifyEvent(ctx context.Context, ev notifyEvent) {
	if s.msg == nil {
		return
	}
	if err := s.msg.Send(ctx, msgapi.SendReq{
		UserIDs:   ev.UserIDs,
		Category:  msgapi.CategoryApproval,
		Level:     ev.Level,
		Title:     ev.Title,
		Content:   ev.Content,
		BizType:   "workflow",
		BizID:     ev.BizID,
		ActionURL: ev.ActionURL,
		DedupKey:  ev.DedupKey,
	}); err != nil {
		log.FromCtx(ctx).Warn("workflow: send approval notification failed",
			zap.String("dedupKey", ev.DedupKey),
			zap.Error(err),
		)
	}
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func approvalContent(inst *model.WfInstance, nodeName, extra string) string {
	parts := make([]string, 0, 4)
	if strings.TrimSpace(inst.Title) != "" {
		parts = append(parts, "标题："+inst.Title)
	}
	if strings.TrimSpace(inst.InitiatorName) != "" {
		parts = append(parts, "发起人："+inst.InitiatorName)
	}
	if strings.TrimSpace(nodeName) != "" {
		parts = append(parts, "节点："+nodeName)
	}
	if strings.TrimSpace(extra) != "" {
		parts = append(parts, extra)
	}
	return truncateRunes(strings.Join(parts, "；"), 500)
}

func (s *Service) notifyTaskAssigned(ctx context.Context, inst *model.WfInstance, task *model.WfTask, prefix, dedupKey string) {
	if task == nil {
		return
	}
	title := fmt.Sprintf("%s%s", prefix, inst.DefName)
	if strings.TrimSpace(inst.Title) != "" {
		title = fmt.Sprintf("%s%s - %s", prefix, inst.DefName, inst.Title)
	}
	s.enqueueNotify(ctx, notifyEvent{
		UserIDs:   []uuid.UUID{task.AssigneeID},
		Title:     title,
		Content:   approvalContent(inst, task.NodeName, ""),
		ActionURL: notifyURLTodo,
		DedupKey:  dedupKey,
		BizID:     &inst.ID,
	})
}

func (s *Service) notifyCC(ctx context.Context, inst *model.WfInstance, cc *model.WfCC) {
	if cc == nil {
		return
	}
	s.enqueueNotify(ctx, notifyEvent{
		UserIDs:   []uuid.UUID{cc.UserID},
		Title:     fmt.Sprintf("【抄送】%s", inst.DefName),
		Content:   approvalContent(inst, cc.NodeName, ""),
		ActionURL: notifyURLCC,
		DedupKey:  "wf:cc:" + cc.ID.String(),
		BizID:     &inst.ID,
	})
}

func (s *Service) notifyResult(ctx context.Context, inst *model.WfInstance, status, operatorName, comment string) {
	prefix := "【审批通过】"
	label := "已通过"
	switch status {
	case wfapi.StatusRejected:
		prefix = "【审批驳回】"
		label = "已被驳回"
	case wfapi.StatusWithdrawn:
		prefix = "【审批撤回】"
		label = "已撤回"
	case wfapi.StatusTerminated:
		prefix = "【审批终止】"
		label = "已被终止"
	}
	extra := "结果：" + label
	if strings.TrimSpace(operatorName) != "" {
		extra += "（" + operatorName + "）"
	}
	if strings.TrimSpace(comment) != "" {
		extra += "；意见：" + comment
	}
	s.enqueueNotify(ctx, notifyEvent{
		UserIDs:   []uuid.UUID{inst.InitiatorID},
		Title:     fmt.Sprintf("%s%s", prefix, inst.DefName),
		Content:   approvalContent(inst, "", extra),
		ActionURL: notifyURLMine,
		DedupKey:  fmt.Sprintf("wf:result:%s:%s", inst.ID, status),
		BizID:     &inst.ID,
	})
}

func (s *Service) notifyWithdraw(ctx context.Context, inst *model.WfInstance, tasks []model.WfTask) {
	for i := range tasks {
		t := &tasks[i]
		s.enqueueNotify(ctx, notifyEvent{
			UserIDs:   []uuid.UUID{t.AssigneeID},
			Title:     fmt.Sprintf("【审批撤回】%s", inst.DefName),
			Content:   approvalContent(inst, t.NodeName, "发起人已撤回该审批"),
			ActionURL: notifyURLTodo,
			DedupKey:  fmt.Sprintf("wf:withdraw:%s:%s", inst.ID, t.ID),
			BizID:     &inst.ID,
		})
	}
}

func (s *Service) notifyRemind(ctx context.Context, inst *model.WfInstance, task *model.WfTask, comment string) {
	if task == nil {
		return
	}
	s.enqueueNotify(ctx, notifyEvent{
		UserIDs:   []uuid.UUID{task.AssigneeID},
		Title:     fmt.Sprintf("【审批催办】%s", inst.DefName),
		Content:   approvalContent(inst, task.NodeName, "发起人已催办："+comment),
		ActionURL: notifyURLTodo,
		DedupKey:  fmt.Sprintf("wf:remind:%s:%d", task.ID, task.RemindCount),
		BizID:     &inst.ID,
	})
}
