# base-admin

前后端一体化系统底座，开箱即用提供最小 RBAC 权限管理、平台能力（附件 / 消息 / 导入导出）、多租户、定时任务与 MCP AI 接入，支持通过编译期模块注册按需拼接工作流、监控与业务模块。

## 文档导航

- AI 二开必读：[AGENTS.md](./AGENTS.md)
- 架构总览：[docs/01-架构总览.md](./docs/01-架构总览.md)
- 模块集成规范：[docs/02-模块集成规范.md](./docs/02-模块集成规范.md)
- 租户隔离设计：[docs/03-租户隔离设计.md](./docs/03-租户隔离设计.md)
- 基础技术规范：[docs/04-基础技术规范.md](./docs/04-基础技术规范.md)
- AI 与 MCP 接入设计：[docs/05-AI与MCP接入设计.md](./docs/05-AI与MCP接入设计.md)

## 已装配模块

- `core`：用户 / 角色 / 菜单 / 部门 / 字典 / 参数 / 日志 / 在线用户 / 认证 / 通知公告
- `platform`：通用附件（file）、站内消息与外部推送（message）、导入导出引擎（impexp）
- `mcp`：Streamable HTTP MCP 接入与 PAT 令牌管理
- `tenant`：租户管理、租户套餐、GORM 回调式 `tenant_id` 自动隔离
- `scheduler`：定时任务管理与执行日志（PG advisory lock 防重复执行）

## 快速启动

### 1. 人工执行数据库初始化 SQL（PostgreSQL 16+）

```bash
# 建表与种子
psql "$BA_DATABASE_DSN" -f server/modules/core/sql/schema.sql
psql "$BA_DATABASE_DSN" -f server/modules/core/sql/seed.sql
psql "$BA_DATABASE_DSN" -f server/modules/platform/sql/schema.sql
psql "$BA_DATABASE_DSN" -f server/modules/platform/sql/seed.sql
psql "$BA_DATABASE_DSN" -f server/modules/mcp/sql/schema.sql
psql "$BA_DATABASE_DSN" -f server/modules/mcp/sql/seed.sql
psql "$BA_DATABASE_DSN" -f server/modules/scheduler/sql/schema.sql
psql "$BA_DATABASE_DSN" -f server/modules/scheduler/sql/seed.sql

# 多租户（已注册 tenant 模块时必须执行）
psql "$BA_DATABASE_DSN" -f server/modules/tenant/sql/schema.sql
psql "$BA_DATABASE_DSN" -f server/modules/tenant/sql/seed.sql
psql "$BA_DATABASE_DSN" -f server/modules/core/sql/tenant.sql
psql "$BA_DATABASE_DSN" -f server/modules/platform/sql/tenant.sql
psql "$BA_DATABASE_DSN" -f server/modules/mcp/sql/tenant.sql
```

### 2. 启动后端

```powershell
cd server
copy config\config.example.yaml config\config.yaml
# 按需修改 config\config.yaml 中的数据库连接与 auth.secret
go run ./cmd/server --check   # 先做只读自检
go run ./cmd/server           # 启动服务（默认 :8080）
```

### 3. 启动前端

```powershell
cd web
pnpm install
pnpm dev                      # 默认 http://localhost:8200
pnpm build                    # 构建产物输出到 web/dist
```

部署到子路径（如 `/admin/`）时构建前设置环境变量 `VITE_BASE=/admin/`（可选 `VITE_API_TARGET` 指定开发代理后端地址）；生产环境由反向代理将 `/admin/api/` 剥离 `/admin` 前缀后转发到后端。单请求体上限通过 `server.maxBodyMB` 配置（默认 32MB，需不小于附件/导入允许的最大文件大小）。

MCP 端点不经过前端代理，外部 Agent 直连后端：开发环境默认 `http://127.0.0.1:9010/mcp`（可用 `VITE_MCP_ENDPOINT` 覆盖），生产环境在后端 `config.yaml` 配置 `mcp.publicEndpoint`（如 `https://api.example.com/mcp`）供前端「接入配置」展示；反向代理直接将 `/mcp` 转发到后端即可。

默认超级管理员账号：`admin` / `Admin@123`（请首次登录后修改密码）。
多租户登录：登录页选择或输入租户编码，默认内置平台租户编码 `platform`。
