# workflow 模块（版本化 DAG + Token 审批流引擎）

提供可视化流程设计、版本发布、动态表单、Token 并行执行、多人审批收敛、加签 / 转办 / 驳回退回、抄送、审批代理、草稿与原地重提、超时扫描、通知与实例清理能力，并通过 `ApprovalGateway` 与同事务业务回调与业务模块零耦合集成。

## 1. 功能概览

- **流程定义与版本**：`wf_definition` + `wf_definition_version`（draft / published / archived）。草稿版本可编辑；已发布（生效）版本允许原地编辑保存（要求该版本下无审批中的实例，且保存前通过完整校验）；归档版本只读，可「设为生效」回退为生效版本（不产生新版本，原生效版本转为归档）。也支持从任意版本派生新草稿版本；发布时自动归档旧发布版本并更新定义生效版本。支持导入 / 导出 JSON、启停切换（同业务对象启用互斥）。
- **DAG 校验**：唯一开始节点、至少一个结束节点、无环、可达性 / 无死胡同、条件网关默认分支、并行分叉汇聚配对、审批人配置与比例会签阈值校验，返回可定位到节点 / 连线的结构化问题列表。
- **Token 执行流**：`wf_execution` 承载并行分支，显式 `parallel_fork` / `parallel_join` 配对；汇聚时等待全部兄弟执行流到齐后唤醒父执行流继续推进。
- **节点类型（7 类）**：`start` / `approve` / `cc` / `exclusive_gw` / `parallel_fork` / `parallel_join` / `end`。
- **审批人解析（7 类）**：`user` 指定用户、`role` 指定角色、`dept_leader` 部门主管（可指定层级，未设置时向上追溯）、`multi_dept_leader` 多级主管（从指定层级逐级向上收集）、`form_field` 表单字段指定用户、`custom_resolver` 自定义解析器、`initiator_self` 发起人自选 / 发起人本人。支持空审批人策略 `auto_pass` / `reject` / `assign_admin`（内置 `super_admin` 角色）、发起人与相邻节点审批人去重。
- **多人审批模式**：`any` 或签、`all` 会签、`percent` 比例会签（可提前判否）、`sequential` 依次审批。
- **任务动作**：同意（支持按节点 `fieldPerms` 修改可编辑字段、指定后续节点审批人）、驳回（按节点 `rejectStrategy` 终结或退回本轮已通过节点）、转办、前加签 / 后加签。
- **流程申请**：申请目录（按发起范围过滤）、草稿暂存、发起、已驳回 / 已撤回实例原地重提（复用单号与历史轨迹）。
- **实例运维**：撤回、催办、强制终止、发起人删除（草稿或无审批痕迹物理删除，有痕迹仅隐藏）、管理员清理（单条 / 批量 / 条件 dryRun），清理时触发业务解绑钩子。
- **查询与导出**：统一实例查询自动叠加数据权限（管理员看全部；普通用户为参与人 ∪ 部门数据权限 ∪ 流程查询共享授权），支持 CSV 导出。
- **通知**：事务提交后通过 `platform` 消息中心 `Sender` 发送待办、抄送、结果、催办、撤回通知（`Category = approval`，站内信 + 渠道外推）。
- **超时任务**：向 `scheduler` 的 `JobRegistry` 注册 `workflow.timeout_scan`，按节点 `timeoutAction` 执行提醒 / 自动通过 / 自动驳回。
- **AI 工具**：内置 7 个只读 MCP 工具（待办 / 已办 / 我的申请 / 实例列表 / 实例详情 / 流程定义 / 抄送）。

## 2. 集成与升级步骤

1. 确保 `server/modules/workflow/` 与 `web/src/modules/workflow/` 存在；
2. `server/modules/registry.go` 已注册：`workflow.New(coreMod.OrgAPI(), platformMod.Sender())`；
3. 人工执行 SQL（禁止自动迁移，脚本幂等）：
   - `server/modules/workflow/sql/schema.sql`（建表与字段备注）
   - `server/modules/workflow/sql/seed.sql`（菜单、权限与业务字典，可重复执行；包含「填写申请」隐藏菜单 `workflow/apply-form`，升级后需重新执行以注册 `/workflow/apply/create` 路由）
   - 注册了 `tenant` 模块时再执行 `server/modules/workflow/sql/tenant.sql`
4. 执行 `go run ./cmd/server --check` 自检通过后启动服务；
5. 如需超时自动处理，在「定时任务」中创建任务 `workflow.timeout_scan`（默认每 5 分钟）。

## 3. 业务模块对接方式

### 3.1 提交审批（审批网关）

```go
res, err := k.Ext.ApprovalGateway.Get().Submit(ctx, ext.ApprovalRequest{
    BizType:  "purchase_order", // 对应流程定义 biz_type
    BizID:    order.ID,
    Title:    "采购单审批 - PO2026040001",
    Summary:  "金额 ¥120,000.00",
    FormData: map[string]any{"amount": 120000, "dept": "supply"},
})
```

- 未注册 workflow 模块、或 `biz_type` 未绑定启用流程时，网关按“不启用审批流”直接返回 `approved`；
- 同一 `biz_type` 同一时刻最多一条启用定义（数据库唯一索引保证）。

### 3.2 业务对象注册

```go
wfapi.RegisterBizObject(k.Ext.ApprovalGateway.Get(), wfapi.BizObjectOption{
    Code:   "purchase_order",
    Name:   "采购订单",
    Module: "pur",
    FormSchema: []wfapi.FormField{{Key: "billNo", Label: "单据编号", Type: "text", Readonly: true}},
})
```

### 3.3 同事务终态回调

```go
wfapi.RegisterBizHandler(k.Ext.ApprovalGateway.Get(), "purchase_order", wfapi.BizHandlerFunc{
    Approved: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
        return svc.OnOrderApproved(txCtx, *ev.BizID)
    },
    Rejected: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
        return svc.OnOrderRejected(txCtx, *ev.BizID, ev.Comment)
    },
})
```

回调在审批到达终态的同一数据库事务内同步执行，返回错误将回滚整个审批事务。

### 3.4 其他扩展

```go
// 自定义审批人解析器
wfapi.RegisterApproverResolver(gw, "warehouse_owner", func(ctx context.Context, formData map[string]any, initiatorID uuid.UUID) ([]uuid.UUID, error) { ... })

// 实例详情业务数据加载器
wfapi.RegisterBizDataLoader(gw, "purchase_order", func(ctx context.Context, bizID uuid.UUID) (any, error) { ... })

// 终态实例物理清理时的业务解绑钩子
wfapi.RegisterPurgeHook(gw, func(ctx context.Context, instanceIDs []uuid.UUID) error { ... })
```

## 4. 配置参数

本模块无独立配置项；通知依赖 `platform` 模块注入的 `Sender`（未注册时安全跳过，不影响审批主流程）。

## 5. 移除方式

1. 从 `server/modules/registry.go` 中移除 `workflow.New(...)` 并重新编译；
2. 菜单因模块未注册不再下发，历史数据保留；
3. 如需彻底清理，人工执行：

```sql
DROP TABLE IF EXISTS wf_delegate, wf_cc, wf_history, wf_task, wf_execution, wf_instance, wf_definition_scope, wf_definition_version, wf_definition;
DELETE FROM sys_menu WHERE module = 'workflow';
DELETE FROM sys_dict_data WHERE dict_code IN ('wf_instance_status', 'wf_task_status', 'wf_category');
DELETE FROM sys_dict_type WHERE code IN ('wf_instance_status', 'wf_task_status', 'wf_category');
```
