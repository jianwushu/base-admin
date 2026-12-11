# base-admin

前后端一体化系统底座，开箱即用提供最小 RBAC 权限管理与字典，支持通过编译期模块注册按需拼接租户、定时任务、工作流、监控与业务模块。

## 文档导航

- AI 二开必读：[AGENTS.md](./AGENTS.md)
- 架构总览：[docs/01-架构总览.md](./docs/01-架构总览.md)
- 模块集成规范：[docs/02-模块集成规范.md](./docs/02-模块集成规范.md)
- 租户隔离设计：[docs/03-租户隔离设计.md](./docs/03-租户隔离设计.md)
- 基础技术规范：[docs/04-基础技术规范.md](./docs/04-基础技术规范.md)

## 快速启动

### 1. 人工执行数据库初始化 SQL（PostgreSQL 16+）

```bash
psql "$BA_DATABASE_DSN" -f server/modules/core/sql/schema.sql
psql "$BA_DATABASE_DSN" -f server/modules/core/sql/seed.sql
psql "$BA_DATABASE_DSN" -f server/modules/notice/sql/schema.sql
psql "$BA_DATABASE_DSN" -f server/modules/notice/sql/seed.sql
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
pnpm dev                      # 默认 http://localhost:5173
```

默认超级管理员账号：`admin` / `Admin@123`（请首次登录后修改密码）。
