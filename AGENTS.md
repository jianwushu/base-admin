# AGENTS.md — base-admin 二开规范（AI 必读）

本项目是前后端一体化系统底座，二次开发主要由 AI 完成。动手前必须先读本文件，涉及具体领域时再读对应文档。

## 必读文档

| 场景 | 文档 |
|---|---|
| 整体架构、模块清单、目录 | `docs/01-架构总览.md` |
| 新增/修改模块、扩展点、前端模块 | `docs/02-模块集成规范.md` |
| 租户相关 | `docs/03-租户隔离设计.md` |
| 认证、缓存、权限、数据、接口、日志、前端约定 | `docs/04-基础技术规范.md` |
| AI Agent / MCP 接入 | `docs/05-AI与MCP接入设计.md` |
| 新增业务模块的完整步骤 | `.agents/skills/module-dev/SKILL.md`（模块结构可参考 `server/modules/platform/message`，单实体小模块可参考 `server/modules/core/internal/notice`） |

## 核心规则（违反即视为错误）

1. **模块化**：新功能一律做成模块（`server/modules/<name>` + `web/src/modules/<name>`），在 `server/modules/registry.go` 注册即启用；不存在 enabled 开关配置。**通用附件/消息通知/导入导出已合并为平台能力模块 `platform`**（`server/modules/platform/{file,message,impexp}` + `web/src/modules/platform/`），附件与消息契约走 `server/modules/platform/api`，导入导出纯引擎与 Provider 契约在 `server/pkg/appkit/impexp`；**通知公告已并入 `core`**（`server/modules/core/internal/notice` + `web/src/modules/system/views/notice`）。聚合模块（如 `platform`）实现 `boot.SubModules()`，其 `DependsOn()` 须等于子域外部依赖并集。
2. **不改底座**：禁止修改 `server/pkg/appkit/`、`server/modules/core/`、`web/src/kernel/`、`web/src/layout/`。需要增强时使用扩展点（docs/02 §5）、插槽或 `web/src/overrides/`；确需改底座时先说明原因并征得用户同意。
3. **依赖方向**：内核不得 import 模块；模块之间只能 import 对方的 `api` 子包，不得访问对方的表。
4. **数据库**：只支持 PostgreSQL。**禁止自动建表/自动迁移**（不得调用 `AutoMigrate`）；表结构写在模块 `sql/schema.sql`，菜单/权限/字典写在 `sql/seed.sql`（可重复执行），由用户人工执行。**建表脚本必须为每个字段写 `COMMENT ON COLUMN` 备注**（含审计字段；枚举列注明取值；旧库 `ALTER TABLE ADD COLUMN` 后同步补备注）。
5. **租户无感**：模型、SQL、业务代码中不得出现 `tenant_id`；需要隔离的表只在模块 `sql/tenant.sql` 中调用 `tenant_enable(...)`。tenant 模块通过 GORM 全局回调自动注入/过滤 `tenant_id`（不依赖 RLS）；非 HTTP 场景使用 `tenant.Each / With / AsPlatform`，手写 `Raw` SQL 需自行处理租户条件。
6. **数据库访问**：一律通过 `pgdb.DB(ctx)`（多数据源显式用 `pgdb.DBOf(ctx, name)` 或 `pgdb.Use(ctx, name)`），事务使用 `Tx.InTx(ctx, fn)` / `Tx.InTxOf(ctx, name, fn)`（不支持跨库分布式事务）；禁止持有全局 `*gorm.DB`，禁止包级全局变量。
7. **权限码**：在模块 `perms.go` 中声明，路由通过 `r.Perm(变量)` 引用，禁止手写权限字符串；`seed.sql` 中的 `sys_menu.perms` 必须与声明一致。
8. **数据权限**：需要按部门/本人过滤的查询，显式调用 `authz.DataScope(...)`。
9. **数据规范**：主键为应用侧生成的 UUIDv7；金额/数量用 decimal，禁止 float；软删除表的唯一索引必须带 `WHERE deleted_at IS NULL`。
10. **工程纪律**：先读真实代码再修改；不堆砌未要求的抽象、假数据和过度兜底；声称完成前必须给出真实的编译/测试结果，未验证项如实说明。
11. **跨模块选项聚合**：前端业务页面的下拉/引用选项不得直接调用其他模块受权限码保护的列表接口（如某角色缺少 `mdm:supplier:list`，页面初始化调用即触发全局 403 提示、选项为空）。由数据归属模块在 `api` 子包提供启用状态的**精简只读选项方法**（仅 id/编码/名称/必要业务字段，禁止返回联系人、银行、税号等敏感列），使用方模块聚合到本模块的只读 options 接口供前端一次拉取；前端只调用本模块 options 接口，不跨模块拉列表。

## 常用命令

```powershell
# 后端（在 server/ 下）
go build ./...
go vet ./...
go test ./...
go run ./cmd/server --check      # 只做启动自检（表/权限码/租户一致性）
go run ./cmd/server --dump       # 只读输出模块/扩展点/配置段 JSON 快照
go run ./cmd/server              # 启动

# 前端（在 web/ 下）
pnpm install
pnpm dev
pnpm typecheck
pnpm build
```

## 新增业务模块检查清单

- [ ] `server/modules/<name>/`：module.go、perms.go、handler/service/model、sql/schema.sql、sql/seed.sql、README.md
- [ ] `sql/schema.sql` 每个字段均有 `COMMENT ON COLUMN` 备注（枚举列注明取值，含审计字段）
- [ ] 租户表需要隔离时补充 `sql/tenant.sql`
- [ ] 在 `registry.go` 注册
- [ ] `web/src/modules/<name>/index.ts` 使用 `defineModule`，`views` 的 key 与 `seed.sql` 中菜单的 `component` 一致
- [ ] 按钮使用 `v-perm`，枚举展示使用字典，列表页优先复用 `web/src/kit` 的 `ListPageLayout` / `useColumnConfig`
- [ ] `go build ./... && go vet ./...`、`pnpm typecheck` 通过
- [ ] README 写明需要人工执行的 SQL 与配置参数
