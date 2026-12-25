package workflow

import (
	coreapi "base-admin/modules/core/api"
	msgapi "base-admin/modules/platform/api"
	"base-admin/modules/workflow/internal/handler"
	"base-admin/modules/workflow/internal/service"
	"base-admin/modules/workflow/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

type Module struct {
	org coreapi.OrgDirectory
	msg msgapi.Sender
	svc *service.Service
	h   *handler.Handler
}

// New 创建 workflow 模块实例：org 为组织目录契约（core 提供），sender 可选（platform 消息中心）。
func New(org coreapi.OrgDirectory, senders ...msgapi.Sender) *Module {
	var sender msgapi.Sender
	if len(senders) > 0 {
		sender = senders[0]
	}
	return &Module{org: org, msg: sender}
}

func (m *Module) Name() string        { return "workflow" }
func (m *Module) DependsOn() []string { return []string{"core"} }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc = service.New(k, m.org, m.msg)
	m.h = handler.New(m.svc)

	// 替换内核默认直审网关：业务模块通过 k.Ext.ApprovalGateway.Get().Submit(...) 自动接入审批流
	if err := k.Ext.ApprovalGateway.Replace(m.Name(), m.svc); err != nil {
		return err
	}

	// 注册审批超时扫描定时任务（在调度中心创建后生效）
	m.registerTimeoutJob(k)
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "workflow",
		SchemaFile: "server/modules/workflow/sql/schema.sql",
		SeedFile:   "server/modules/workflow/sql/seed.sql",
		TenantFile: "server/modules/workflow/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{Name: "wf_definition", Columns: []string{"id", "code", "name", "biz_type", "category", "status", "start_scope", "settings", "active_version_id", "active_version", "version"}, Tenant: true},
			{Name: "wf_definition_version", Columns: []string{"id", "def_id", "version", "status", "graph", "form_schema", "publish_note", "published_at"}, Tenant: true},
			{Name: "wf_definition_scope", Columns: []string{"id", "def_id", "scope_type", "target_type", "target_id", "include_sub"}, Tenant: true},
			{Name: "wf_instance", Columns: []string{"id", "inst_no", "def_id", "def_key", "def_name", "version_id", "version", "biz_type", "biz_id", "title", "summary", "form_data", "self_assignees", "initiator_id", "initiator_name", "initiator_dept_id", "initiator_dept_name", "status", "current_node_names", "initiator_deleted", "started_at", "finished_at", "duration_sec", "lock_version"}, Tenant: true},
			{Name: "wf_execution", Columns: []string{"id", "instance_id", "parent_exec_id", "fork_node_key", "current_node_key", "status"}, Tenant: true},
			{Name: "wf_task", Columns: []string{"id", "instance_id", "execution_id", "node_key", "node_name", "task_type", "approve_mode", "approve_percent", "seq_order", "parent_task_id", "add_sign_type", "assignee_id", "assignee_name", "original_assignee_id", "original_assignee_name", "status", "comment", "due_at", "remind_count", "handled_at"}, Tenant: true},
			{Name: "wf_history", Columns: []string{"id", "instance_id", "task_id", "node_key", "node_name", "action", "operator_id", "operator_name", "comment", "target_info", "attachments", "duration_sec", "created_at"}, Tenant: true},
			{Name: "wf_cc", Columns: []string{"id", "instance_id", "node_key", "node_name", "user_id", "user_name", "is_read", "read_at", "created_at"}, Tenant: true},
			{Name: "wf_delegate", Columns: []string{"id", "delegator_id", "delegator_name", "delegatee_id", "delegatee_name", "def_key", "start_at", "end_at", "status", "remark"}, Tenant: true},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/workflow")

	// 组织与业务对象选项（本模块聚合，前端不跨模块拉列表）
	opts := g.Group("/options")
	opts.GET("/users", m.h.ListUserOptions)
	opts.GET("/roles", m.h.ListRoleOptions)
	opts.GET("/depts", m.h.ListDeptOptions)
	opts.GET("/biz-objects", m.h.ListBizObjectOptions)
	opts.GET("/definitions", m.h.ListDefinitionOptions)

	// 流程定义与版本
	defs := g.Group("/definitions")
	defs.GET("", r.Perm(PermDefList), m.h.ListDefinitions)
	defs.POST("", r.Perm(PermDefAdd), r.OperLog("流程定义", httpx.OpCreate), m.h.CreateDefinition)
	defs.POST("/import", r.Perm(PermDefImport), r.OperLog("流程定义导入", httpx.OpCreate), m.h.ImportDefinition)
	defs.GET("/:id", r.Perm(PermDefList), m.h.GetDefinition)
	defs.PUT("/:id", r.Perm(PermDefEdit), r.OperLog("流程定义", httpx.OpUpdate), m.h.UpdateDefinition)
	defs.PUT("/:id/status", r.Perm(PermDefEdit), r.OperLog("流程定义启停", httpx.OpUpdate), m.h.SetDefinitionStatus)
	defs.DELETE("/:id", r.Perm(PermDefRemove), r.OperLog("流程定义", httpx.OpDelete), m.h.DeleteDefinition)
	defs.GET("/:id/export", r.Perm(PermDefExport), m.h.ExportDefinition)
	defs.GET("/:id/versions", r.Perm(PermDefList), m.h.ListVersions)
	defs.POST("/:id/versions", r.Perm(PermDefEdit), r.OperLog("派生流程草稿", httpx.OpCreate), m.h.CreateDraftVersion)
	defs.GET("/:id/scopes", r.Perm(PermDefScope), m.h.GetScopes)
	defs.PUT("/:id/scopes", r.Perm(PermDefScope), r.OperLog("流程权限范围", httpx.OpUpdate), m.h.SaveScopes)

	versions := g.Group("/versions")
	versions.GET("/:versionId", r.Perm(PermDefList), m.h.GetVersionGraph)
	versions.PUT("/:versionId", r.Perm(PermDefEdit), r.OperLog("流程画布", httpx.OpUpdate), m.h.SaveVersionGraph)
	versions.POST("/:versionId/validate", r.Perm(PermDefEdit), m.h.ValidateVersion)
	versions.POST("/:versionId/simulate", r.Perm(PermDefEdit), m.h.SimulateVersion)
	versions.POST("/:versionId/publish", r.Perm(PermDefPublish), r.OperLog("流程版本发布", httpx.OpUpdate), m.h.PublishVersion)
	versions.POST("/:versionId/rollback", r.Perm(PermDefPublish), r.OperLog("流程版本回退", httpx.OpUpdate), m.h.RollbackVersion)

	// 流程申请（目录 / 草稿 / 发起 / 原地重提）
	apply := g.Group("/apply")
	apply.GET("/catalog", r.Perm(PermInstanceStart), m.h.ListApplyCatalog)
	apply.POST("/draft", r.Perm(PermInstanceStart), m.h.SaveDraft)
	apply.DELETE("/draft/:id", r.Perm(PermInstanceStart), m.h.DeleteDraft)
	apply.POST("/start", r.Perm(PermInstanceStart), r.OperLog("发起审批", httpx.OpCreate), m.h.StartApply)

	// 待办 / 已办任务
	tasks := g.Group("/tasks")
	tasks.GET("/todo", r.Perm(PermTodoList), m.h.ListTodoTasks)
	tasks.GET("/done", r.Perm(PermDoneList), m.h.ListDoneTasks)
	tasks.POST("/:id/approve", r.Perm(PermTaskHandle), r.OperLog("审批同意", httpx.OpUpdate), m.h.ApproveTask)
	tasks.POST("/:id/reject", r.Perm(PermTaskHandle), r.OperLog("审批驳回", httpx.OpUpdate), m.h.RejectTask)
	tasks.POST("/:id/transfer", r.Perm(PermTaskHandle), r.OperLog("审批转办", httpx.OpUpdate), m.h.TransferTask)
	tasks.POST("/:id/add-sign", r.Perm(PermTaskHandle), r.OperLog("审批加签", httpx.OpUpdate), m.h.AddSignTask)

	// 流程实例
	inst := g.Group("/instances")
	inst.GET("", r.Perm(PermInstanceList), m.h.ListInstances)
	inst.GET("/export", r.Perm(PermInstanceExport), m.h.ExportInstances)
	inst.GET("/mine", r.Perm(PermInstanceMine), m.h.ListMyInstances)
	inst.GET("/mine/stats", r.Perm(PermInstanceMine), m.h.GetMyStats)
	inst.POST("/batch-remove", r.Perm(PermInstanceRemove), r.OperLog("流程实例批量清理", httpx.OpDelete), m.h.AdminBatchRemoveInstances)
	inst.POST("/purge", r.Perm(PermInstanceRemove), r.OperLog("流程实例条件清理", httpx.OpDelete), m.h.AdminPurgeInstances)
	inst.GET("/:id", m.h.GetInstanceDetail)
	inst.POST("/:id/withdraw", r.Perm(PermInstanceWithdraw), r.OperLog("撤回审批", httpx.OpUpdate), m.h.WithdrawInstance)
	inst.POST("/:id/remind", r.Perm(PermInstanceRemind), r.OperLog("催办审批", httpx.OpOther), m.h.RemindInstance)
	inst.POST("/:id/terminate", r.Perm(PermInstanceTerminate), r.OperLog("终止审批", httpx.OpUpdate), m.h.TerminateInstance)
	inst.DELETE("/:id/my", r.Perm(PermInstanceMine), r.OperLog("删除我的申请", httpx.OpDelete), m.h.DeleteMyInstance)
	inst.DELETE("/:id", r.Perm(PermInstanceRemove), r.OperLog("清理流程实例", httpx.OpDelete), m.h.AdminRemoveInstance)

	// 抄送我的
	cc := g.Group("/cc")
	cc.GET("", r.Perm(PermCCList), m.h.ListMyCC)
	cc.POST("/read-all", r.Perm(PermCCRead), m.h.MarkAllCCRead)
	cc.POST("/:id/read", r.Perm(PermCCRead), m.h.MarkCCRead)

	// 审批代理
	delegates := g.Group("/delegates")
	delegates.GET("", r.Perm(PermDelegateManage), m.h.ListDelegates)
	delegates.POST("", r.Perm(PermDelegateManage), r.OperLog("审批代理", httpx.OpCreate), m.h.CreateDelegate)
	delegates.PUT("/:id", r.Perm(PermDelegateManage), r.OperLog("审批代理", httpx.OpUpdate), m.h.UpdateDelegate)
	delegates.DELETE("/:id", r.Perm(PermDelegateManage), r.OperLog("审批代理", httpx.OpDelete), m.h.DeleteDelegate)
}
