# Keel V2 — Phase 1

Go 模块化单体、PostgreSQL、S3/MinIO、React/TypeScript/Vite。已实现工程基础及 Login/Admin/RBAC、共享 AI Provider/Gateway；项目业务从 Phase 2 开始。开发栈仅管理 `keel-v2-dev-*` 容器及其专属网络/数据卷。

## 启动

需要 Docker Compose、Git；本地检查需要 Node 22.14+、npm、Go 1.24.10+、Python 3。

```sh
./scripts/init-dev-env.py          # 生成随机凭证；已有 .env 保持不变
./scripts/dev-up.sh                # 自动迁移、启动后端与前端
./scripts/bootstrap-admin.py      # 一次性创建本地管理员，凭证写入忽略文件
./scripts/dev-status.sh
```

打开 http://localhost:5174 。管理员凭证位于 `infra/dev/.env.bootstrap`（权限 600）；首次登录必须改密。没有 SMTP 时使用 Admin 生成的限时一次性邀请链接。健康与就绪为 `http://localhost:8082/api/v1/health`、`/api/v1/readiness`，兼容容器探针 `/healthz`、`/readyz`。初次启动需要下载依赖；已有开发数据库和卷不会被删除。新机器若缺少 MinIO 镜像，会从固定上游 commit 构建，首次耗时较长。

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
- `apps/web`：登录、密码轮换、真实租户切换、Admin、双语和服务状态；Project/Deployment 业务仍属后续阶段。
- `packages/ui`：官方 shadcn sidebar-07 的共享 primitives、tokens、AppShell。
- `contracts/openapi`：OpenAPI 3.1 根、平台/身份管理契约及后续模块边界；前端客户端和 Go DTO 由契约生成。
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

开发环境首次启动把 MinIO 凭证加密存入 SecretStore，后续从记录读取；不会因环境变量变化静默轮换。生产通过 `S3_ACCESS_KEY_REF`、`S3_SECRET_KEY_REF` 引用同一 SecretStore，不能使用开发 bootstrap。轮换通过服务端 `Rotate` 显式重加密，支持旧/新 key version；无 secret 读取 HTTP API，Admin 凭证字段只写，GET 仅返回配置状态；变更通过服务端权限校验和审计。

S3 使用 AWS SDK v2、SHA-256 校验、TLS 默认校验、大小上限与短时 presign；适配器无公开路由，调用模块必须先完成租户/项目授权。Phase 0 只验收单对象流式读写，multipart 业务上传在文件导入阶段扩展。

日志通过 JSON stdout 与 OTLP 双写；只记录受控字段，不采集请求正文/头或 URL 查询参数。request/trace ID 为查询字段，不作为 Loki 索引标签。数据库失败返回 503；S3、SecretStore、日志依赖失败分别显示 unavailable，不伪装成功。日志就绪检查同时探测 Collector 与 Loki。

worker 默认没有业务 handler，不会吞掉任务或假报成功。支持租约、checkpoint、幂等、有限重试、取消和最多 8 个本进程并发 handler。handler 必须短时分段、检查 context、幂等处理；过期 token 不能更新 checkpoint/结果。基础设施执行留给后续 Kestra。

## 已知边界

- 公开探针不提供租户业务数据。身份和 Admin API 使用 HttpOnly session、Origin/CSRF、服务端权限与作用域校验。项目授权接口默认拒绝，等待 Phase 2 注入真实项目归属服务。
- 生成使用 oapi-codegen v2.8.2（工具自身需要 Go 1.25+，允许自动 toolchain 下载），应用仍兼容 Go 1.24.10。OIDC 302-only 接口保留合法重定向语义，会产生生成器缺少 2XX 的提示。
- 生产 S3 端点/最小权限账号、TLS、主密钥托管与轮换流程、日志保留策略和远端 CI 尚需部署阶段配置；不提交或假定生产值。


## Phase 1 开发与验收

```sh
./scripts/check.sh                # 格式、静态检查、契约漂移、Go race、前端构建
./scripts/test-integration.sh     # 随机临时空库，迁移与关键协议/授权测试后删除
npx playwright install chromium
npm run test:ui                   # 实际开发栈：登录、Admin CRUD、租户角色授予/撤销、布局
python3 scripts/check-logs.py     # API -> Collector -> Loki 关联验证
```

UI 测试首次运行会完成开发管理员的强制改密，并同步更新忽略的 `.env.bootstrap`；会在开发库留下带 `UI` 名称的测试租户/角色。认证状态仅写入忽略的 `.keys/ui-session.json`，不进入 CI 截图附件。

外部 AI 默认关闭，开发验收仅使用临时数据库和本地 HTTP 协议模拟服务。真实 Provider/Model 必须分别测试，通过策略审查并启用；租户还需主动授权。配置变更会使测试结果失效。Gateway 不开放公共推理接口，不允许工具调用，不接受文件直传，失败保留确定性/人工流程。知识来源与 Knowledge Pack 属于 Phase 4。

OIDC 使用发现、Authorization Code + PKCE、签名/issuer/audience/nonce/state 校验及显式 subject 绑定；不根据同名邮箱自动关联。没有配置真实 IdP/SMTP，不声称完成其部署联调。邮件重置依赖 SMTP，当前使用本地登录、主动改密和受控邀请。密码策略固定至少 12 字符、Argon2id，session 默认 8 小时（可配置 1–24 小时）、空闲 30 分钟。保留本地恢复入口。

登录不限制固定 IP/域名；同源校验比较浏览器 Origin 与实际请求 Host，反向代理须保留原 Host。`KEEL_PUBLIC_URL` 用于 OIDC 回调及邀请链接的规范地址，不作为登录地址白名单。生产启用 HTTPS/安全 Cookie。出站仅允许 HTTPS，禁用重定向和代理，DNS 解析后检查地址；私有 Provider/IdP 必须由部署显式设置 `KEEL_TRUSTED_EGRESS_HOSTS`。MinIO 的 HTTP 仅限开发栈内受信主机。
