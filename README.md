# Keel V2 — Phase 0

Go 模块化单体、PostgreSQL、S3/MinIO、React/TypeScript/Vite。此阶段只包含工程基础，不包含登录、租户授权或业务 CRUD。开发栈仅管理 `keel-v2-dev-*` 容器及其专属网络/数据卷。

## 启动

需要 Docker Compose、Git；本地检查需要 Node 22.14+、npm、Go 1.24.10+、Python 3。

```sh
./scripts/init-dev-env.py          # 生成随机凭证；已有 .env 保持不变
./scripts/dev-up.sh                # 自动迁移、启动后端与前端
./scripts/dev-status.sh
```

打开 http://localhost:5174 。健康与就绪为 `http://localhost:8082/api/v1/health`、`/api/v1/readiness`，兼容容器探针 `/healthz`、`/readyz`。初次启动需要下载依赖；已有开发数据库和卷不会被删除。新机器若缺少 MinIO 镜像，会从固定上游 commit 构建，首次耗时较长。

```sh
./scripts/dev-logs.sh backend
./scripts/dev-down.sh              # 停止，保留卷；禁止为日常启动使用 down -v
```

## 检查

```sh
npm ci
./scripts/check.sh                # 格式、lint、OpenAPI、TS/Go/sqlc 生成漂移、Go race test、build
./scripts/test-integration.sh     # 当前项目 PostgreSQL 中创建临时空库并迁移；MinIO put/get/head/delete
npx playwright install chromium
npm run test:ui                   # 1440/1280/1024、双语持久化、失败/重试
python3 scripts/check-logs.py     # request_id 实证 API -> Collector -> Loki
```

CI 执行相同检查，使用随机环境凭证。`.github/workflows/ci.yml` 配置完成；远端执行需要仓库托管服务。详细验收结果见 `HANDOFF.md`。

## 目录与边界

- `services/api`：Go 服务；`internal/platform` 持有基础适配器；`internal/kickoff/jobs` 只允许 import/projection。
- `apps/web`：路由、双语资源、真实健康状态；Tenant/Project/Deployment 当前均无已验证上下文。
- `packages/ui`：官方 shadcn sidebar-07 的共享 primitives、tokens、AppShell。
- `contracts/openapi`：OpenAPI 3.1 根与五个模块；只有 platform 探针有实现。
- `packages/api-client`、`packages/contracts`：生成的 TS 类型、客户端入口与 bundled contract。
- `db`：goose 迁移、sqlc 查询；没有业务演示种子。
- `infra/dev`：复用准备好的基础服务配置；`scripts`：启动与验收工具。

开发容器内自动运行迁移；本地手动执行：

```sh
cd services/api
../../scripts/with-dev-env.py go run ./cmd/migrate
```

本地 Vite `npm run dev` 默认代理至 8082；容器通过 `API_PROXY_TARGET=http://backend:8080`。不用旧 `backend/`、`frontend/` 脚手架，这两个目录保留于本机且不纳入新工程版本控制。

## 配置与安全边界

凭证只保存在忽略的 `infra/dev/.env` 或部署注入中。`KEEL_SECRET_MASTER_KEY` 必须为 64 个 hex 字符（32 bytes），`KEEL_SECRET_KEY_VERSION` 默认 `v1`；历史密钥通过 `KEEL_SECRET_PREVIOUS_KEYS` JSON map 注入。密钥缺失时 secret 写入禁用，服务与数据库健康仍可用；格式错误的密钥拒绝启动。

开发环境首次启动把 MinIO 凭证加密存入 SecretStore，后续从记录读取；不会因环境变量变化静默轮换。生产通过 `S3_ACCESS_KEY_REF`、`S3_SECRET_KEY_REF` 引用同一 SecretStore，不能使用开发 bootstrap。轮换通过服务端 `Rotate` 显式重加密，支持旧/新 key version；无 secret 读取 HTTP API，Admin 授权和运维操作入口留到 Phase 1。

S3 使用 AWS SDK v2、SHA-256 校验、TLS 默认校验、大小上限与短时 presign；适配器无公开路由，调用模块必须先完成租户/项目授权。Phase 0 只验收单对象流式读写，multipart 业务上传在文件导入阶段扩展。

日志通过 JSON stdout 与 OTLP 双写；只记录受控字段，不采集请求正文/头或 URL 查询参数。request/trace ID 为查询字段，不作为 Loki 索引标签。数据库失败返回 503；S3、SecretStore、日志依赖失败分别显示 unavailable，不伪装成功。日志就绪检查同时探测 Collector 与 Loki。

worker 默认没有业务 handler，不会吞掉任务或假报成功。支持租约、checkpoint、幂等、有限重试、取消和最多 8 个本进程并发 handler。handler 必须短时分段、检查 context、幂等处理；过期 token 不能更新 checkpoint/结果。基础设施执行留给后续 Kestra。

## 已知边界

- 当前公开探针不提供租户业务数据。登录、权限、服务端上下文切换、审计业务事件均在 Phase 1/2 实施。
- oapi-codegen v2.4.1 对 OpenAPI 3.1 发出兼容性提示；本阶段使用的 schema 已通过实际生成、编译与 HTTP 测试，源契约保持 3.1。后续引入 3.1 特有 schema 时须增加生成验证。
- 生产 S3 端点/最小权限账号、TLS、主密钥托管与轮换流程、日志保留策略和远端 CI 尚需部署阶段配置；不提交或假定生产值。
