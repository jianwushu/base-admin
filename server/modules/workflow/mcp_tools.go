package workflow

import (
	"context"
	"time"

	"base-admin/modules/workflow/internal/service"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"

	"github.com/google/uuid"
)

func pageQuery(page, size int) httpx.PageQuery {
	return httpx.PageQuery{Page: page, PageSize: size}
}

func authIdentity(ctx context.Context) (*auth.Identity, bool) {
	return auth.FromCtx(ctx)
}

func currentUserID(ctx context.Context) uuid.UUID {
	if ident, ok := auth.FromCtx(ctx); ok {
		return ident.UserID
	}
	return uuid.Nil
}

func clampWorkflowPage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	return page, pageSize
}

func (m *Module) registerTimeoutJob(k *boot.Kernel) {
	k.Ext.JobRegistry.Add(m.Name(), ext.Job{
		Key:         "workflow.timeout_scan",
		Name:        "审批超时扫描",
		Description: "扫描超时未处理的审批任务，按节点超时策略执行提醒 / 自动通过 / 自动驳回",
		DefaultCron: "*/5 * * * *",
		Timeout:     5 * time.Minute,
		Scope:       ext.JobScopeTenant,
		Run: func(ctx context.Context, _ map[string]any) error {
			return m.svc.RunTimeoutScan(ctx)
		},
	})
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	type listTodoIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"审批标题、流程名称或发起人关键字"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_todo_list",
		"分页查询当前用户的待办审批任务（每页最多 50 条）",
		PermTodoList,
		ext.RiskRead,
		func(ctx context.Context, in listTodoIn) (any, error) {
			page, size := clampWorkflowPage(in.Page, in.PageSize)
			return m.svc.ListMyTasks(ctx, currentUserID(ctx), service.TaskQuery{
				PageQuery: pageQuery(page, size),
				Keyword:   in.Keyword,
			}, true)
		},
	))

	type listDoneIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"审批标题、流程名称或发起人关键字"`
		Status   string `json:"status,omitempty" desc:"任务状态：approved / rejected / transferred"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_done_list",
		"分页查询当前用户的已办审批任务（每页最多 50 条）",
		PermDoneList,
		ext.RiskRead,
		func(ctx context.Context, in listDoneIn) (any, error) {
			page, size := clampWorkflowPage(in.Page, in.PageSize)
			return m.svc.ListMyTasks(ctx, currentUserID(ctx), service.TaskQuery{
				PageQuery: pageQuery(page, size),
				Keyword:   in.Keyword,
				Status:    in.Status,
			}, false)
		},
	))

	type listMyInstancesIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"流程标题或单号关键字"`
		Status   string `json:"status,omitempty" desc:"实例状态：draft/running/approved/rejected/withdrawn/terminated"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_my_instances",
		"分页查询当前用户发起的流程实例（每页最多 50 条）",
		PermInstanceMine,
		ext.RiskRead,
		func(ctx context.Context, in listMyInstancesIn) (any, error) {
			page, size := clampWorkflowPage(in.Page, in.PageSize)
			return m.svc.ListMyInstances(ctx, currentUserID(ctx), service.InstanceQuery{
				PageQuery: pageQuery(page, size),
				Keyword:   in.Keyword,
				Status:    in.Status,
			})
		},
	))

	type listInstancesIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"流程标题、单号或发起人关键字"`
		DefKey   string `json:"defKey,omitempty" desc:"流程定义编码"`
		Status   string `json:"status,omitempty" desc:"实例状态"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_instance_list",
		"按数据权限分页查询流程实例（每页最多 50 条）",
		PermInstanceList,
		ext.RiskRead,
		func(ctx context.Context, in listInstancesIn) (any, error) {
			page, size := clampWorkflowPage(in.Page, in.PageSize)
			ident, _ := authIdentity(ctx)
			return m.svc.ListInstances(ctx, ident, service.InstanceQuery{
				PageQuery: pageQuery(page, size),
				Keyword:   in.Keyword,
				DefKey:    in.DefKey,
				Status:    in.Status,
			})
		},
	))

	type instanceGetIn struct {
		ID string `json:"id" binding:"required" desc:"流程实例 ID"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_instance_get",
		"查询流程实例详情（含当前节点、任务与审批轨迹）",
		PermInstanceList,
		ext.RiskRead,
		func(ctx context.Context, in instanceGetIn) (any, error) {
			id, err := uuid.Parse(in.ID)
			if err != nil {
				return nil, httpx.BadRequestKey("appkit.invalid_id")
			}
			ident, _ := authIdentity(ctx)
			return m.svc.GetInstanceDetail(ctx, ident, id)
		},
	))

	type listDefsIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"流程编码或名称关键字"`
		Status   *int16 `json:"status,omitempty" desc:"状态：1启用 0停用"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_definition_list",
		"分页查询流程定义列表（每页最多 50 条）",
		PermDefList,
		ext.RiskRead,
		func(ctx context.Context, in listDefsIn) (any, error) {
			page, size := clampWorkflowPage(in.Page, in.PageSize)
			return m.svc.ListDefinitions(ctx, service.DefinitionQuery{
				PageQuery: pageQuery(page, size),
				Keyword:   in.Keyword,
				Status:    in.Status,
			})
		},
	))

	type listCCIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"流程标题或单号关键字"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_cc_list",
		"分页查询抄送当前用户的流程记录（每页最多 50 条）",
		PermCCList,
		ext.RiskRead,
		func(ctx context.Context, in listCCIn) (any, error) {
			page, size := clampWorkflowPage(in.Page, in.PageSize)
			return m.svc.ListMyCC(ctx, currentUserID(ctx), service.CCQuery{
				PageQuery: pageQuery(page, size),
				Keyword:   in.Keyword,
			})
		},
	))
}
