# Phase 0 交接

日期：2026-11-09。范围：`CODEX-PHASE-0-TASK.md`，没有实现 Phase 1 登录/Admin 或后续业务。

## 已完成里程碑

- 在 `/home/ubuntu/work/keel` 初始化独立 Git 仓库，避免继承 `/home/ubuntu` 的仓库范围。采用规范 `apps/services/packages/db/contracts` 结构；旧本地 `backend/`、`frontend/` 脚手架未读取业务实现，保留但不使用。
- OpenAPI 3.1 根与 platform/project/cmdb/kickoff/topology 模块，TS 类型/openapi-fetch 与 Go 接口生成、sqlc 生成、漂移校验。
- Goose 空库迁移启用 btree_gist/pg_trgm，创建 `platform.secret_record`、`kickoff.job`，无业务种子。
- SecretStore AES-256-GCM、身份 AAD、版本元数据、轮换与缺 key 行为；开发 S3 凭证 bootstrap 后由密文库读取；无 secret read-back API。
- AWS SDK v2 S3 适配器，单对象流式读写、SHA-256、大小限制、短时 presign。
- Kickoff 专用 worker：import/projection allowlist、SKIP LOCKED、租约 token、checkpoint、幂等冲突、有限重试和取消；默认无业务 handler。
- JSON/OTLP 双写日志、请求/trace ID、脱敏、健康/就绪；API -> Collector -> Loki 实际关联验证。
- 官方 shadcn sidebar-07 + Radix、共享 tokens/AppShell、真实服务状态、未选择 Tenant/Project/Deployment 状态、双语与错误重试。1440/1280/1024 UI 验收。
- 仅更新 `keel-v2-dev-*` 前后端和 Collector，保留所有开发数据卷；其他项目容器未操作。
- 固定 MinIO commit 的 Docker 源码构建成功，独立临时容器 `--version` 启动检查成功；未替换已运行的 MinIO。
- 本地 CI 同项检查通过；GitHub Actions 已配置，未配置 remote，未执行远端托管 CI。

## 契约与 Schema

新增 `GET /api/v1/health`、`GET /api/v1/readiness`，公共探针不含租户数据；兼容容器探针 `/healthz`、`/readyz`。错误为 code/message/details/request_id。其余模块 specs 暂无业务路径。

`00001_foundation.sql` 创建基础 schema/表与扩展；`00002_secret_identity.sql` 增加 secret purpose/scope/owner 唯一约束。sqlc 仓库来自 `db/queries/secrets.sql`。

## 实际执行与结果

```sh
npm ci
npm run api:generate
npm run api:lint
./scripts/generate.sh
./scripts/check.sh
./scripts/test-integration.sh
./scripts/dev-up.sh backend frontend
npx playwright install chromium
npm run test:ui
python3 scripts/check-logs.py
curl -fsS http://127.0.0.1:8082/api/v1/readiness
docker build -t keel-v2-dev-minio-buildcheck:phase0 -f infra/dev/docker/minio.Dockerfile .
docker run --rm --network none --name keel-v2-dev-minio-buildcheck keel-v2-dev-minio-buildcheck:phase0 --version
```

- `check.sh`：Prettier、ESLint、TypeScript、Redocly、生成漂移、gofmt、go vet、Go race tests、Vite production build 通过。
- 空库运行两条 migration 成功；临时测试库由脚本自动删除。SecretStore roundtrip/轮换/身份隔离/防篡改/缺 key；MinIO put/get/head/delete；worker 同时抢占/重复投递/失效租约/checkpoint/取消/有限重试；探针错误及日志脱敏通过。
- Playwright 4 条通过：3 种宽度各自验证双语、刷新持久化、侧栏操作和无水平溢出；额外验证 503/重试恢复。截图在忽略的 `test-results/`；已人工查看 1440 中文与其他布局截图。
- 就绪返回 database/storage/secrets/logs 全 available；Loki 按 request_id 查询能关联本次 API 请求。

## 限制与下一步

- Phase 0 没有登录/角色/上下文切换接口；后续调用 SecretStore、存储或 jobs 的业务服务必须先完成授权。worker 没有实际文件解析或投影 handler，不假报任务成功。
- multipart 上传、审计业务事件、Admin 管理入口属于后续消费阶段。
- 固定 oapi-codegen v2.4.1 对 3.1 发出兼容性 warning；当前 schema 生成、编译及契约 DTO 测试正常，不降级 OpenAPI 源文件。后续 3.1 特有 schema 需验证支持度。
- 生产端点、最小权限凭证、TLS、主密钥托管/轮换作业、日志保留策略尚未提供；本地值来自已有忽略环境文件，未写入 Git。
- 下一步在获得 Phase 1 授权后实施 Login/Admin/RBAC，并按依赖矩阵接入 SecretStore 与 AI Provider/Gateway。此任务到 Phase 0 停止。

提交前发现用户新增阶段文档路径索引，保留为工作区改动，不混入 Phase 0 工程提交。原始规范文件作为新仓库的输入基线纳入版本控制。

## Phase 1 进行中 — 2026-11-09

已获得 Phase 1 开发授权；用户明确要求暂不启用外部 AI，仅完成实现与本地协议测试。继续使用 `keel-v2-dev` 环境，不涉及旧实现。

- 已新增身份/RBAC、Admin 配置和 AI Gateway 的主体实现，以及迁移 `00003`–`00005`。这些工作仍待整体验收，不能标记 Phase 1 完成。
- 空库迁移、Go race 集成测试通过：bootstrap/密码轮换、CSRF/Origin、租户隔离、最后管理员保护、审计不可修改、会话撤销；AI 默认禁用、策略撤销、回退、超时、输出 Schema 与预算拦截。
- OIDC 本地模拟服务验证 PKCE、签名、nonce、受众、浏览器绑定、单次 state、显式身份映射及 Provider 禁用。测试使用合成凭证和临时数据库，没有访问真实 IdP 或模型服务。
- 修正模型测试 Schema 的 Go typed slice 问题；Gateway 预算包含 Schema、系统提示词和消息开销，保留 Provider 上报的实际使用量。新增成员返回真实成功确认，不再返回虚构角色绑定 ID。
- OpenAPI 生成工具升级至 oapi-codegen v2.8.2，以支持 3.1 nullable schema；生成成功。OIDC 的合法 302-only 响应仍触发生成器“缺少 2XX”提示。
- 待完成：角色绑定查询/撤销和租户角色管理 UI 闭环、页面操作权限对齐、Admin 集成验收、登录后的浏览器验收、最终文档与可独立验收阶段提交。当前估算约 60%，以验收项为准。
- 用户修改的 `AGENTS.md` 与阶段规范保留在工作区，不混入工程提交；`.env.bootstrap`、密钥和临时日志不纳入 Git。
- 本轮补充验证：前端 lint/TypeScript 无错误（两个库兼容提示），production build 通过；Playwright 登录入口 3 条通过（两种宽度、未登录重定向、错误凭证）。原 Phase 0 shell 用例仍需迁移到认证后执行，尚未跑全套 UI。
- 前端 workspace 的 `node_modules` 加入 `keel-v2-dev-web-node-modules` 独立卷，解决容器 root 写入宿主 Vite 缓存导致本机构建 EACCES。重新启动后 backend/frontend 及依赖健康。

## Phase 1 实现与协议验收 — 2026-11-09

本节取代上方进行中的百分比记录。按用户授权完成 Login/Admin/RBAC 和 AI Provider/Gateway 的实现与本地协议验收；外部 AI 保持关闭，不把真实外部服务联调计为已完成。

### 交付范围

- 身份：Argon2id 本地登录、一次性 bootstrap/强制改密、HttpOnly Cookie/CSRF/Origin、限流、退出和会话撤销、受控邀请接受/防重放、租户切换与查询缓存清理。
- 权限：内置权限目录/保护角色、平台/租户角色 CRUD、作用域绑定查询/授予/撤销、最后管理员并发保护。Project/Deployment 仅提供授权边界和测试端口，真实业务实现留至 Phase 2，默认拒绝访问。
- Admin：租户、用户、身份绑定、会话及成员关系、租户角色管理、审计筛选与安全差异、平台日志、分组设置、S3 配置/测试、OIDC 配置/测试/启停；所有集合接口使用游标分页，远程选项支持检索/翻页。
- OIDC：发现、Code + PKCE、签名/issuer/audience/nonce/browser-state 校验、显式 subject 绑定；拒绝未绑定身份、回放和禁用 Provider。失败记录不包含回调凭证。
- AI：Provider/Model 配置与加密凭证、能力测试、任务路由、租户默认关闭与主动授权、调用前策略/版本重查、保守预算预留、超时/单次协议降级/主备回退、严格 Schema 输出验证、使用追踪；无工具调用、文件直传或公共推理 API。

### 文件与契约

- `services/api/internal/iam`、`internal/auth/password.go`、`cmd/bootstrap`：身份/RBAC/OIDC/审计。
- `services/api/internal/platform/admin`、`aigateway`、`egress`：配置、协议、策略及安全出站。
- `apps/web/src/features/auth`、`features/admin` 和共享官方 shadcn primitives：真实管理流程与双语 UI。
- `contracts/openapi/identity.yaml` 与根契约新增 Phase 1 API；TS client/Go DTO/sqlc 产物同步生成。
- `00003_identity.sql`、`00004_permission_seed.sql`、`00005_admin_configuration.sql`；不修改已落地的 Phase 0 schema。
- `scripts`、CI、Playwright、README：bootstrap、空库测试、认证后的页面验收、部署边界。开发依赖卷仍全部限定 `keel-v2-dev-*`。

### 验证记录

- `scripts/check.sh`：Prettier、ESLint/TypeScript、OpenAPI lint、生成漂移、gofmt、go vet、Go race、生产构建通过。
- `scripts/test-integration.sh`：从随机空库运行全部 5 个迁移；身份、邀请防重放、跨租户/项目/部署授权、角色越权、并发最后管理员、会话撤销、审计不可变、OIDC 本地签名协议、Admin AI 测试/启用/失效、Gateway 超时/回退/预算/默认关闭等通过。
- `npm run test:ui`：9 条通过，包括无登录重定向、错误凭证、双语和三种宽度、依赖故障恢复、全部 Admin 页面与用户安全信息、租户创建及租户角色授予/撤销。人工查看租户管理截图，未见溢出或不可用布局。
- `scripts/check-logs.py`：API -> Collector -> Loki request_id 关联通过。
- 非阻塞提示：TanStack Table 8 的 React Compiler 静态兼容提示（本项目未启用 Compiler）；OIDC 302-only 响应的 2XX 提示；前端 bundle 大小提示。

### 限制与下一步

- 真实模型服务、真实 IdP、SMTP 未配置/未联调；模型和 OIDC 验收使用本地合成协议服务。SMTP 邮件重置尚不可用，受控邀请替代邮件邀请。当前保留本地管理员恢复入口。
- 密码最小长度/空闲会话时长固定；会话绝对时长可配置。保留策略字段仅记录部署策略引用，不假装执行 Loki/数据库历史清理。
- Knowledge Pack/Skill、项目业务、基础设施执行不在本阶段。下一阶段为 Project/Deployment；开始前按阶段规范读取其文档。
- UI 验收在开发库留下带 `UI` 前缀的测试租户/角色；会话文件仅保存在忽略的 `.keys/`。真实凭证、主密钥、环境文件不提交。
- 用户自行修改的 `AGENTS.md` 和阶段规范保留在工作区，不纳入本次工程提交。未执行远端 CI 或推送。

## 登录访问地址修复 — 2026-11-09

用户要求不配置访问地址限制。原先 0.0.0.0 监听与固定 localhost Origin 校验不一致，导致通过其他地址登录时返回 403；Vite 字符串代理配置还会默认改写 Host。

- 登录同源校验改为匹配实际请求 Host，不使用 `KEEL_PUBLIC_URL` 白名单；保留 CSRF、Cookie 和跨站请求拒绝。
- Vite 允许任意访问 Host，并显式 `changeOrigin: false` 保留原 Host。
- 登录页面分别提示安全策略拒绝、频率限制和凭证失败。API/数据库契约无变化。
- 空库集成/race、静态检查通过；通过代理模拟 IP/域名 Host 的真实登录与退出均为 200；127.0.0.1 地址下 4 条浏览器登录测试通过。容器已更新，密码未修改。
- `KEEL_PUBLIC_URL` 仍用于可选 OIDC 回调和邀请链接的规范地址，不再限制登录访问地址。

## 退出与登录限流修复 — 2026-11-09

- 账号限流原本累计所有成功登录，开发验收与人工操作共享 admin 的 15 分钟 10 次额度，导致真实用户被 429 拦截。本轮仅清除开发库登录限流记录，恢复访问；成功登录现在清除账号失败计数，保留账号失败保护，代理共享 IP 的总量阈值调整为 15 分钟 120 次，429 返回 Retry-After。
- 退出原本清空整个 QueryCache，导致 SessionProvider 的活动订阅无法及时收到退出状态。现在保留 session 查询并更新为 null，同时移除其他上下文缓存；过期会话收到 401 时也清理前端登录状态。
- 空库集成/race 通过，覆盖连续 12 次成功登录；浏览器真实点击退出、重定向登录页、刷新仍未登录通过；静态检查无错误。退出用例使用独立会话，避免影响并行页面测试。服务端已部署至 keel-v2-dev，密码未修改。无 API/数据库 schema 变化。

## 全局 UI/UX 重建与部署 — 2026-11-09

- 按用户最新要求直接部署到 `keel-v2-dev` 的现有 5174；截图只用于内部视觉检查，不作为最终交付。前端容器健康，监听 `0.0.0.0:5174`，沿用现有访问方式。
- 原有 `KEEL-GLOBAL-DESIGN-SYSTEM.md` 原位升级至 2.0.0；记录公开参考、视觉质量标准、实际 tokens、自托管中英文字体、布局、全部基础组件约束、状态、双语/响应式和验收标准。根 AGENTS.md 增加强制继承，不创建第二份规范。
- 首轮视觉反馈不通过后，重新调整构图、导航密度、字体字重、主次动作、卡片边界与空态。Login 采用 45/55 双栏、等轴工程分层品牌图形、400px 表单和移动单栏；AppShell 使用 248px Sidebar / 64px Topbar；Overview 保持真实 readiness 和工程阶段状态。
- 字体通过实际浏览器定位到系统 fallback 后，改为随工程自托管 Inter / Noto Sans SC 可变 WOFF2、Unicode 按需分片，OFL 许可证随附；无运行时外部字体请求，登录页实测字体传输约 0.4 MiB。
- 共享 primitives 继续基于官方 shadcn/Radix；补齐 DropdownMenu / Alert / Sonner。页面导航搜索、未接入通知源说明、用户改密/退出菜单均可用。租户切换使用既有 API，并从已有查询缓存保留分页中的租户名称。
- 变更范围：`apps/web/src` 的 Login/AppShell/Overview、`packages/ui` 的 tokens/组件/字体、相关依赖锁、UI 回归、全局规范、AGENTS 与本记录。没有 API、OpenAPI、数据库 schema、RBAC 或后端业务架构变更；外部 AI 继续关闭。
- 验收：Prettier、ESLint/TypeScript、production build；21 项真实浏览器回归覆盖登录、退出、Admin 页面、租户/角色操作、4 种宽度、中英切换、移动侧栏、密码显隐、页面搜索、通知/用户菜单、服务 loading/error/ready。内部截图检查桌面与手机布局。保留既有 TanStack Compiler 提示和 bundle 大小提示，不将其当作本轮业务改造理由。
- 限制：通知源、项目/部署仍按既有阶段未接入，未伪造功能、指标或业务实体；既有管理业务页面只继承共享组件，本轮没有扩展其业务。用户先前修改的阶段规范和 AGENTS 其他段落保留为未提交工作区内容。
- 下一步：在当前部署进行产品使用反馈，后续模块继续继承此唯一设计规范与运行基准。

## Phase 1 删除重建：旧实现移除 — 2026-11-09

用户明确要求删除 Phase 1 前后端后按新规范重写。已删除原有 auth/admin/workspace 页面、IAM/RBAC/OIDC、平台 Admin、AI Gateway/出站策略、bootstrap 及其实现绑定测试；移除服务器和前端接入。保留共享 UI、Phase 0 服务、正式 OpenAPI、生成契约、已执行迁移及开发数据库，不删除凭证或业务数据。

本次仅为删除里程碑，**不代表 Phase 1 重写完成**。前端明确显示重建状态；后端回到基础服务入口，旧管理/登录接口应为 404。原有 Phase 1 完成/21 项回归记录属于已移除版本，不能作为新版验收依据。下一步从登录/会话/租户上下文垂直切片重建，再完成租户/用户、角色定义/权限目录/成员授权、SSO、审计/日志、配置及 Provider/Model/Task Routing。外部 AI 仍不启用。新规范与用户其他文档修改保持原样。

删除里程碑验证：ESLint/TypeScript、前端 build、Go test ./... 通过；keel-v2-dev 前后端已重建且健康；基础接口/旧接口移除测试 1 项通过（readiness 200、原 session/users/AI providers 路由 404）。没有执行数据库重置或迁移回滚。新版 Phase 1 的功能与协议验收尚未开始，不能沿用旧版完成状态。


## P1 重建完成与部署 — 2026-11-09

本节描述 `4c6dba7` 删除里程碑之后的新实现；前面的旧版完成记录不作为本次证据。新代码未从旧提交恢复。

### 已实现与契约
- `services/api/internal/iam`：本地登录/会话/改密/退出、租户与成员、用户邀请、角色定义与显式授权、最后管理员保护、OIDC 配置及官方库协议校验、不可变审计。租户边界在服务端校验；平台身份不自动获得项目数据权限。
- `services/api/internal/platform/admin`：系统设置、S3 配置/读写测试、Loki 日志适配、AI Provider 必要连接字段；凭证通过既有 SecretStore 加密存储。后台只读健康检查不产生测试对象，显式连接测试才执行 Put/Head/Delete。
- `apps/web/src/features`：Login/AppShell/Overview 与租户、用户、角色、SSO、Provider、设置、存储、审计/日志页面；共享官方 shadcn Command/Popover、TanStack、RHF/Zod，统一 tokens。修复租户创建时条件读取 RHF dirty 状态导致保存按钮不能启用的问题。
- OpenAPI 仍是唯一接口源；同步生成 TS/Go DTO/sqlc。补充租户角色详情、用户/成员授权列表；租户修改不再要求初始管理员；Role/Binding/User/Tenant 补齐可读名称、说明、数量与实际时间；Audit 增加可读名称、时间倒序及既有筛选参数；ProviderWrite 收敛为名称/地址/key/协议。
- 增量迁移 `00006_phase1_interaction.sql` 增加角色说明、授权时间、配置测试时间及模型未知限制表达。历史授权时间保留 NULL，不伪造。既有数据、凭证和前五份迁移保留，未做重置/回滚。

### 已通过验证
- ESLint/TypeScript、Prettier、OpenAPI lint、生成产物一致性；Go vet、Go race tests；前端 production build。现有 RHF/TanStack React Compiler 提示与 bundle 大小提示为非阻塞警告；OIDC 302 响应导致生成工具的 2XX 提示不应改成虚假 200。
- 随机一次性数据库从零迁移到 version 6，并通过全套 Go 集成测试：登录退出/CSRF/强制改密、失败计数清除、跨租户拒绝、平台不隐式继承项目权限、最后管理员保护、角色版本冲突、审计不可变；本地签名 OIDC/PKCE/nonce/回调重放测试，无外部身份或 AI 调用。
- 审计专项验证 actor 筛选、可读名称、最新优先游标和无效日期；Loki 适配验证原始文本消息及结构化 metadata，不再丢弃非 JSON body。
- 独立验收库 `keel_p1_acceptance_20261109` + 独立 API 18082/Vite 15174：真实浏览器验证登录/首次改密/退出、现有管理路由、四档宽度、英文登录与移动布局；验证 Provider 创建/编辑空 key 保留/禁止启用、角色创建、租户创建初始管理员、邀请接受及重复 token 拒绝。测试数据未写入开发库。

### 用户确认的简化与待补充项
- **AI**：当前 P1 只要求客户填写显示名称、API 地址、API key、协议。V1 固定 OpenAI-compatible Chat Completions；创建后不启用，不发送外部 AI 请求。模型能力、Task Routing、租户 AI 策略与实际 Gateway/Skill 调用，按用户明确指示留到 Kickoff Skill 阶段。本次范围调整已写入 Phase 执行文档及唯一全局设计规范。
- **租户**：扁平数据隔离边界＋成员关系＋显式角色授权；不做租户嵌套、跨租户继承、共享工程上下文或自动项目授权。Project/Deployment 在 P2 实现。
- Tenant Admin 管理本租户已有成员及授权。当前新增成员选择依赖平台用户目录权限，避免向租户暴露全平台用户；后续由用户补充租户自主邀请/用户发现规则，不能绕过边界临时开放目录。
- 邀请采用一次性链接，24 小时有效；不假装发送邮件。邮件投递、邀请重发/撤销界面没有新增契约，后续明确需求后补充。真实企业 OIDC 需客户配置并完成联调；本轮仅完成本地协议验证。
- 仅修改当前 P1 与共享设计系统；用户其他模块设计文件修改保持原样。上传的实施标准保留作为输入，唯一持续维护的规范仍是 `KEEL-GLOBAL-DESIGN-SYSTEM.md`。

部署状态：现有 `keel-v2-dev` backend/frontend 已更新且均 healthy，前端继续监听 `0.0.0.0:5174`，没有增加访问地址白名单。原有管理员凭证登录 200；退出后 session 401。readiness 的 database/storage/secrets/logs 均 available；现有管理只读接口均 200。部署版本已核对 1920×1080、1440×900、1280×800、390×844 及英文 Overview。独立验收 API/Vite 已停止，验收库已删除；没有清理或改写开发业务数据。当前用户约定的 P1 范围完成，后续进入 P2 需按用户安排，不自动开展。


## P2 Project/Deployment 完成并部署 — 2026-11-09

用户已授权一次完成 P2。本轮继承已认可的 P1 共享视觉和交互，没有扩展 CMDB/Kickoff/AI 业务。

- 新增 `contracts/openapi/project.yaml` 正式接口、生成 TS/Go 契约，以及 `00007_project.sql`：项目、部署、项目成员、会话工程上下文、审计工程范围。项目编码在租户内唯一且创建后不可变；归档保留数据并禁止修改。
- `services/api/internal/project` 实现项目/部署 CRUD（删除采用归档）、成员角色与状态、负责人初始化/转移/保护、作用域候选列表、服务端分页排序筛选、上下文和只读交付概览。
- 身份模块扩展项目权限校验：有效租户成员＋有效项目成员＋用户状态＋显式角色。平台/租户身份不自动获得项目数据。项目授权只能从项目成员接口修改，不能绕过负责人保护使用平台角色撤权接口。移出租户成员前由 Project 模块检查是否仍负责未归档项目。
- ADR-KEEL-V2-005 解决原 `project.create` 项目级授权造成的首项目创建循环：迁移为租户级权限，授予内置 Tenant Admin/Platform Admin，但仍要求当前租户成员资格。canonical permission catalog 与角色基线同步；没有重写历史迁移。
- 前端新增项目列表、创建对话框、交付概览/部署/成员/设置工作区。复用既有控件、远程选择器和查询库。顶部上下文联动，移动端工程选择器进入项目工作区。上下文改变只淘汰旧工程查询，保留全局 Admin 和当前项目有效数据，避免整页闪回加载态。
- 概览来源未接入时返回 UNKNOWN、null revision/time；不伪造 CMDB 数量、发布、阻塞或模块完成状态。源路由携带真实 project/deployment 上下文。真实模块接入在后续阶段按来源模块协议补充。

验证：空库迁移 1–7；完整 Go race 集成测试；项目专项覆盖重复编码、创建者/负责人初始化、非成员与跨租户拒绝、Observer 只读、无效部署上下文、租户切换清空上下文、只读概览不写入、负责人转移与项目/租户成员删除保护、乐观并发、撤权、归档只读。真实浏览器通过项目创建、部署创建/选择、成员角色分配（待邀请用户状态真实展示）和归档；1440/1920/1280/390 宽度与中英文核对。测试在独立库/端口进行，不向开发库添加测试项目。

约束与后续：P2 不新增 DeploymentWave、不另建物理站点目录、不开放部署独立角色编辑、不新增批量成员接口；现有 API 是明确的单成员操作。site_id 保留可空契约，UI 站点选择待 P3 CMDB；目标架构只是标签。账号停用仍可由平台执行，不增加阻止安全处置的额外规则。AI 外部调用继续关闭。下一阶段为 P3 CMDB，需用户安排，不自动开始。

部署：当前 `keel-v2-dev` backend/frontend 已更新，迁移到 version 7，均 healthy；5174 原管理员凭证登录成功，项目列表/上下文 API 返回 200，创建项目表单可用且无预填数据，readiness 四项均 available。开发库未加入测试项目。独立 API 18083/Vite 15175 已停止，验收数据库已删除。当前约定 P2 范围完成，下一步为 P3 CMDB，等待用户安排。

## 2026-11-09 — CMDB shared-fact API contract delivery

User explicitly authorized fixing the supplied contract after a read-only review. CMDB acceptance is shared facts for Topology/Fabric/Provision, not five UI pages. The design-package OpenAPI is the only editable CMDB source; repository entry is $ref-only and integrated into the platform root. Generated Go CMDB HTTP client and TypeScript types now compile.

Frozen: canonical typed consumer section pages; Release/revision/scope/cursor pinning; immutable CMDB manifest/member versions; source-authorized typed observations and policy discovery; large IP draft bounded upserts with whole-draft atomic commit and exact revision/publication recovery; GPU scoped/epoch identity and PostgreSQL constraint definitions. Shared Release Schema and normalized import aliases use the same contracts. New platform.cmdb.models.manage is contract-only until CMDB permission migrations. No deployed business routes, database or IAM grants were changed.

Validation: 49 positive/negative JSON Schema cases plus cross-consumer identity/schema and recovery checks; CMDB OpenAPI lint and Go/TS generation; generated Go compile and TypeScript check; reproducible generation. Details and limitations: docs/CMDB-V2.1.8-IMPLEMENTATION-READINESS-REVIEW.md. Next: implement the first CMDB identity/revision vertical slice using these contracts; execute actual DB scope/exclusion/idempotency invariants, then consumer integration in its phase. Preserve unrelated user spec changes, especially the P2 ADR/project-create edits; do not infer they were part of this contract change.

## 2026-11-09 — CMDB-00 Implementation Bootstrap：READY

- 已确认开始检查时 HEAD 为 `6323d06`。冻结的 CMDB 源契约、平台入口、bundle、Go/TypeScript 生成文件及生成脚本与该提交逐字节一致；本次没有重新审查或生成 OpenAPI，没有修改业务代码、API 或数据库 schema。
- 当前环境为 `keel-v2-dev`：PostgreSQL 17.6，开发库 goose version 7，`btree_gist`/`pg_trgm` 可用；未发现 CMDB 历史表。随机独立数据库从空库执行 goose 迁移 1–7 成功，完成后删除；确认没有遗留 `keel_cmdb00_*` 数据库，没有向开发库写入测试业务数据。
- pgx/v5、goose、sqlc 配置与共享数据库包可复用。sqlc v1.29.0 在临时目录生成成功，输出与现有数据库代码一致；临时验证首次使用绝对 schema 路径触发工具路径解析错误，改用临时目录内相对路径后通过，无需修改工程配置。
- 现有 Go CMDB client/HTTP 契约编译、Go server build、前端 TypeScript 编译通过。冻结基线的客户端生成验收沿用原记录，本次只校验文件一致性与编译，不重复运行生成器或 49 个契约样例。
- 在独立数据库通过 `TestIdentityLifecycleAndTenantBoundary` 和 `TestProjectLifecycleIsolationAndContext`：身份生命周期、Tenant/Project 隔离与工程上下文可复用。CMDB 接入时仍需在服务端验证资源归属，并向 `IAM.Allowed` 传入经验证的 project/deployment；通用 Route 鉴权不替代项目作用域校验。
- 真实浏览器打开现有 5174 Login，渲染正常、无页面运行异常；直接调用实际共享 API Client：health/readiness 为 200，database/storage/secrets/logs 均 available；匿名 session 为 401，`unwrap` 正确产生 APIError。共享 UI/tokens、API Client、CSRF 与错误处理基础可复用，未重建 Login/RBAC 或重启部署。
- CMDB 当前只有领域包边界预留，业务 Service/Repository、CMDB 表与权限种子属于后续正式实现，不伪称已完成，也不是 CMDB-00 基础设施阻塞。GPU 专项路线文件实际位于 `04-cmdb/12-implementation/GPU-CMDB-IMPLEMENTATION-ROADMAP.md`。
- 真正启动阻塞：无。本次仅追加本 HANDOFF 记录；保留全部用户已有未提交文件（包括设计规范修改和 ADR 删除）。CMDB-00 完成，停止并等待用户下达 CMDB-01，不自动开发业务功能。

## 2026-11-09 — Phase 3 CMDB 实施中（不是完成声明）

用户授权按 Phase 3 继续开发。复用 `6323d06` 冻结契约和 CMDB-00，不重复 P0 审计。以下为现有规范的实施追踪，不是新架构；所有条目需以实现/验收证据关闭：

| 设计来源（04-cmdb 内） | 实施归属与必须验证的要求 |
| --- | --- |
| 00-overview；01-domain-model；GPU-DATACENTER-COVERAGE | 全切片：统一身份、完整设备类别、角色/用途/技术分离，不推测 GPU BOM |
| 02-backend；13-database | 全切片：pgx/sqlc/goose、强类型表、租户 FK、事务、批量 COPY、索引和恢复 |
| 03-frontend | 各切片同步 UI；最终五页、类型感知 360、分页/渐进展开、状态与双语验收 |
| 04-api；冻结 cmdb.yaml；共享消费者契约 | 各切片按现有 operation/schema 落地；固定 Revision、三消费者共用事实、无旧 API 双写 |
| 05-migration；references/legacy-field-mapping.csv | 用户明确排除旧系统迁移、兼容双读双写、灰度回切和旧 API 恢复；仅使用 Canonical 字段语义，不实施历史迁移方案。goose 仅用于新工程建表版本 |
| 06-implementation（含 ADR-CMDB-001） | 平台 Phase 3 控制范围；内部 P0–P6 不等于目录编号，已冻结步骤不重做；该 ADR 为 Proposed，不覆盖已接受全局决策 |
| 07-model-catalog-governance；catalog-seed；references/STANDARDS-AND-SOURCES | 型号切片：Global/Tenant 权限、来源证据、不可变版本、公开种子只导入 draft，不推断未知规格 |
| 08-gpu-identity | 身份/实体切片：GPU UUID、DCGM/BDF 作用域与 epoch、MIG 父级及代际、冲突不误合并 |
| 09-temporal-graph；10-authority | 事实/时态切片：来源权威、缺失与清除分离、乱序历史、双时态、append-only ledger、Outbox |
| 11-query-model；12-implementation | 查询/验收切片：GPU/host/model、历史关系、边界明确的投影；GPU P0/P1 先行，后续运行时适配和运维依赖按平台阶段启用 |
| README；CMDB-DOMAIN-AND-BACKEND-SUMMARY；MANIFEST | 导航/索引，不覆盖权威；全局基线、工程上下文、traceability、依赖登记、API 治理、Design System 与组件规范始终适用 |

2026-11-09 用户确认的创建授权补充：允许当前项目具备 cmdb.assets.create 的用户创建租户所有的待关联资产；仅创建者在原授权上下文仍有效时可临时访问/关联；关联目标必须有显式权限，成功后清除临时访问能力，之后按时态项目关联授权。撤权、租户切换、并发与幂等必须验证。不得为此把 project_id 加入 CI 作为所有权，也不扩大平台管理员的隐式访问权。

### CMDB-01 身份/规划资产首个可运行切片

- 新工程建表版本 8：CI、Asset、不可变 AssetVersion、统一 external_ref 的 scope/epoch/双时态排他约束、ProjectAssignment、一次性 PendingAccess、幂等回执、变更事件及事务 Outbox。没有旧数据迁移、兼容 API 或回切实现。
- 实现创建/列表/读取/基础编辑、CI 读取、外部标识分页、项目关联/关闭、权威策略读取。使用现有 Go/TS DTO；sqlc 从新增 SQL 生成。新增 IAM/Project 公开授权查询，CMDB 不自行访问其私有业务表。已落实用户确认的创建者待关联规则。
- `/cmdb/assets` 与基础详情使用真实 API：服务端游标/过滤/排序、URL 查询、预览 Sheet、手工规划证据、创建与项目关联重试、基础编辑/版本冲突、双语及响应式。仅展示已接入的身份/来源，不冒充完整 Asset 360 或 Phase 3 已完成；导航仍保留阶段标识。
- 已验证：空库建立版本 1–8；CMDB 单元及独立数据库集成；Go vet；TypeScript；针对新增文件 ESLint（仅现有选型的 RHF/TanStack React Compiler 提示）；真实浏览器创建→关联→预览→编辑→搜索及 1440/390 宽度、中英文。独立测试数据不写开发库。
- 关键用例：重放不重复创建；同 key 不同请求冲突；待关联资产仅创建者可见；撤权后禁止重放读取；关联目标需授权；关闭不恢复临时权限；改名身份稳定；版本不可改写；GPU UUID 跨来源归属冲突、DCGM 重启/双 Host、PCI Host scope、MIG 缺 GI 拒绝。
- 尚未完成：型号/序列号绑定、类型扩展 schema、受控生命周期转换、GPU→Host/Model 查询、Observation 调解、完整时态关系/Revision 消费者读取、IPAM、其余 UI 与性能基线。首切片明确拒绝尚未实现的型号写入/扩展/筛选，不忽略参数或伪造成功；这些限制随对应切片实现解除。权威策略版本当前保留候选审核语义；Observation 接入时按字段矩阵实现解析和新的不可变策略版本，不修改历史策略。

### 型号目录切片进行中（未完成阶段验收）

- 新工程 schema 9 建立 Manufacturer/Family/Model/Variant/Revision、强类型组件/槽位/接口/端口模板及来源证据；公开种子只保留有来源的草稿身份，不自动发布或推断规格。
- 已实现既有契约的厂商/型号列表、型号读取/创建、草稿 Revision 创建，模板使用 COPY；全局目录写入使用独立平台权限，租户目录复用现有作用域授权。数据库保护已发布规格、模板和来源证据，模板变更锁定 Revision，避免与发布并发穿透。
- 独立空库 schema 1–9、CMDB 集成通过：目录租户隔离、禁止越权全局写入、幂等、真实 Revision POST/COPY、同槽位多个模板的合计容量校验、发布后的不可变约束。没有重新生成冻结 OpenAPI 或写入开发库测试数据。
- 必要契约补充已获用户授权（2026-11-09）：Variant 创建/列表与 DTO、Revision 分页列表和精确详情读取、确认发布及状态转换、发布前/资产绑定前 Expected 结构与影响预览。此前“仍待确认”已失效，不再重复请求授权。先补现有 cmdb.yaml 及必要说明，再生成/编译 Go、TypeScript 契约代码，贯通后端与 UI；保留既有操作和三消费者契约，不新增第二套契约或审批系统。以上补充尚未实现，不能将本切片视为目录完整交付。身份查询也仍缺 GPU→Host/Model 结果，GPU 专项 P0 尚未验收。
- 当前运行环境仍是已部署的首切片 `9f381e1` / schema 8；以上为后续开发中的工作区改动，不代表已部署。
- 进度口径：Phase 3 整体约 12%，按可验收业务闭环估算。冻结基线的客户端生成/编译通过不等于目录业务流程完整；此前“契约完全可交付”的判断过满，以此处明确列出的剩余工作为准。下一步先闭合型号目录，再推进硬件、Observation、时态 Revision、IPAM 及消费者端到端验证；不重复审查整个设计包。

### 2026-11-09 — 型号目录草稿创建 API 闭环

- 本条更新上文“契约尚未补充”的工作状态：已新增 `GET/POST /cmdb/models/{modelId}/variants` 与 Variant DTO。其余 Revision 列表/详情、状态转换及 Expected 预览仍未完成，授权继续有效。
- 服务端从父型号继承目录作用域，提供显式授权、游标分页、幂等创建及数据库唯一约束；创建 Revision 的集成用例已改为通过 Variant API 获得 variant_id，不再直接插入 Variant 测试夹具。型号草稿 API 是独立可验证子闭环，不等于完整目录 UI/发布/绑定验收。
- 用户授权后已实际重新生成 Go 客户端、Go 服务类型、TypeScript 类型及 bundles；OpenAPI lint、Go 契约/生成包测试与编译、TypeScript 编译、独立空库 1–9 和 CMDB 集成通过。按结构对比确认原有 CMDB operations/schemas（含三个消费者）未改变，仅增补 Variant 契约。生成时仅出现既有 OIDC 跳转接口没有 2XX 的提示。
- 本轮没有新增前端页面或部署 schema 9。下步继续 Revision 精确读取/历史列表、发布与预览，然后完成目录前端和资产绑定闭环。

### 2026-11-09 — 目录剩余契约补齐，继续业务实现

- 用户明确要求补齐契约后继续原 CMDB 开发，不等待第二次授权。已在单一源 cmdb.yaml 增补 Revision 分页列表、精确详情、确认状态转换和 Expected/可选资产影响预览；Variant 补充已在 `047c2d9`。旧 operation/schema 逐项结构比较保持不变，包含三个消费者；不重设已有跨模块事实契约。
- 已实现上述目录读取/转换/预览服务。发布要求精确 ETag、人为确认及字段/模板来源覆盖；记录 actor/time/reason。新工程 schema 10 保存不可变转换记录，允许 published→deprecated 仅改变可用状态，禁止改动已发布工程内容。预览使用共享纯函数计算 expected 数量、父组件接口倍数和 create/update/retain/remove，不创建物理 CI。
- 验证通过：空库 1–10、CMDB 集成（读取完整模板、越权隔离、旧 ETag、来源缺失、发布幂等、不可逆退回草稿、停用、预览分页和过期游标）、展开/差异单测；新增 6 个契约载荷案例；OpenAPI lint、Go 契约/生成包、Go vet、TypeScript 编译；实际生成及 check-generated 漂移检查。测试修复了 BEFORE trigger 中生成列尚未计算导致合法停用被拒绝的问题。
- 明确剩余：资产绑定写入与 Expected 持久化尚未接入，当前资产尚无型号绑定，预览有资产参数时只涉及当前未绑定资产。虽然差异算法已验证，升级已有绑定的端到端验收必须在绑定实现后补做。目录前端、完整硬件/Observation/时态消费者/IPAM 等仍未完成。运行环境仍为 `9f381e1` / schema 8，本轮尚未部署。
- 收尾修正：首次严格 YAML 结构对比因分段生成的重名锚点失败（Redocly 校验/生成此前通过），已将锚点全局唯一化。随后严格解析及相对 `047c2d9` 的逐 operation/schema 比较通过；再次生成的文件与修正前逐字节相同。此修正单独提交，不改写已有提交。

### 2026-11-09 — 恢复资产型号绑定与 Expected 持久化

- 契约补齐后已继续原业务开发：实现既有 `POST /cmdb/assets/{assetId}/model-binding`，只绑定有权读取的已发布精确 Revision，复用资产写入作用域、If-Match、幂等及事务事件/Outbox。没有新增消费者 API 或旧系统迁移。
- 新工程 schema 11：绑定身份、双时态绑定区间、四类独立 Expected 表（component/slot/interface/port），直接 FK 到强类型来源模板；批量 COPY，Expected ID 不进入 CI 表。改绑关闭旧 recorded 区间并保留有效时间左段，旧 known_at 可还原历史；旧 Expected 保留。数据库校验目录租户边界及历史不可变性。
- 资产详情/列表读取当前精确型号与厂商，型号/厂商列表筛选已接入；AssetVersion 保存当时型号引用。预览复用实际展开逻辑，游标绑定源型号、资产 revision 和现有 Expected 结构。
- 已通过独立空库 1–11 和 CMDB 集成：首次绑定、旧版本拒绝、幂等不重复、跨租户拒绝、Expected 不伪造物理 CI、型号筛选、停用后已有绑定仍有效/新绑定拒绝、R1→R2 数量差异预览、升级写入、旧 known_at 读取与历史 Expected 保留。已生成新增 SQL 类型。
- 此项替代上条“绑定尚未接入”的状态；目录前端仍待开发，端到端浏览器验收、完整硬件与消费者等仍未完成。开发环境尚未部署 schema 9–11，不能将 API 集成验收当作整阶段 UI/消费者验收。

### 2026-11-09 — 基础型号目录与绑定前端已部署

- 页面契约：目录面向工程人员查找 Global/Tenant 型号；精确 Revision 详情区分规格、Expected 模板、来源；只对有目录写权限者提供新建/发布/停用。资产绑定沿用项目授权，通过型号→带 Variant 名称的已发布版本→差异预览→确认流程，不改写 Observed。路由为 `/cmdb/models`、`/cmdb/models/:modelId`，资产详情新增绑定 Sheet，原路由保留。
- 复用现有 PageHeader、TanStack/shadcn 表格、Radix Select/Sheet/Dialog、RHF/Zod、共享 API Client 和 CSS tokens。新增手工型号/变体创建；草稿录入 U/功耗及组件模板；可从原版本复制并保留槽位/接口/端口模板。未知字段不填默认数值，来源待确认，发布需显式确认与精确 ETag。写入保留幂等 key；错误与冲突支持双语提示及重新读取。
- 浏览器真实验收通过：手工新建型号→变体→带来源草稿→核对模板/来源→发布→规划资产绑定；原资产创建/关联/编辑/查询未回归；390px 详情和复制表单、1440px 页面、实际切换中英文、无页面异常。合成 BOM 明确标记测试用途，测试数据通过真实 API/UI 创建，只放独立数据库，结束后测试服务和数据库已清理。
- TypeScript、生产构建、目标 ESLint 通过；仍有 RHF/TanStack React Compiler 兼容性提示和既有 bundle 体积提示，没有新增依赖或第二套基础控件。实际桌面页面做了视觉检查，未把截图当成交付目标。
- 已部署到 `keel-v2-dev`：后端健康，开发数据库 goose version 11；前端源码由现有开发服务加载。本条替代上文“尚未部署 schema 9–11”。未向开发库导入合成测试业务数据。
- 仍非完整目录/Phase 3 验收：目录列表尚缺批量可读厂商/Variant/Revision/实例数聚合；草稿编辑目前只有 U/功耗/组件，完整规格及槽位/接口/端口编辑待补；资产详情尚非完整 360。后续继续补齐目录表达与编辑，再做实际硬件、Observation、全局固定 Revision、IPAM、三个消费者及性能验收，不能将此基础闭环宣称为整体完成。

### 2026-11-09 — 型号目录工程展示、完整契约字段编辑与版本升级闭环

- 本条替代上一条目录列表/完整模板编辑待补状态。本步骤完成型号目录切片，不代表 Phase 3、完整 Asset 360 或 GPU 专项 P0 验收。执行映射：主实施计划的型号服务/目录 UI 工作；GPU 路线编号独立，实际硬件身份和关系验收仍待后续。
- 列表使用新增 `GET /api/v1/cmdb/catalog` 一次读取投影：厂商、Family、Variant/FormFactor、精确最新 Revision、来源/状态、授权范围内当前绑定资产数；型号没有 Variant 也可见。分页、搜索、状态/目录筛选来自真实 API。资产数明确租户/项目授权范围，无租户上下文返回 null，不泄露全局统计；型号详情中的资产列表按型号查询，不能把它解释为仅绑定所选 Revision 的资产。
- 编辑器覆盖当前强类型契约全部规格字段、Component/Slot/Interface/Port 四类模板、父组件/槽位引用、可选组件精确型号版本、来源逐字段录入和复制。组件型号可选择历史已发布 Revision，不受最新草稿遮挡。复制必须显式选择 Variant 并确认来源适用性；未知保持未知。发布前缺失/拒绝证据阻塞，待人工确认的证据是审核提示，确认发布才转为有效来源。
- 详情采用全局 Tokens、共享 shadcn/Radix/TanStack/RHF 组件：完整规格、四类模板、能力摘要、兼容性证据引用、来源与版本、授权绑定资产渐进查询。能力摘要仅展示已定义规格/预期模板数量；不推断 PCIe/NVLink 实测能力、兼容性结论或尚无规则的完整度百分比。兼容性/目标配置权威仍属 Provision，CMDB 仅保存来源引用。组件引用为精确 Revision，Expected 不创建物理 CI。
- 契约变更：仅新增 catalog operation 和对应读投影 schemas、3 个正反载荷例；逐项结构比较确认既有 paths/schemas（包含三个消费者）不变。实际 Go/TS 生成、编译、check-generated 漂移检查通过。没有数据库结构变化，开发库保持 goose 11；没有新依赖或旧系统迁移工作。
- 验证：独立空库 1–11 与 CMDB 集成通过，覆盖目录厂商/版本/资产计数、他人待关联资产计数为零、跨租户隔离、分页/过滤游标；既有发布、Expected、双时态绑定及历史保留断言通过。Go 契约/HTTP 编译测试及 vet 通过；TypeScript/生产构建通过；目标 ESLint 无错误，保留 4 条 RHF/TanStack 编译器兼容性提示及已有 bundle 体积提示。
- 实际浏览器：完整规格及 GPU/HCA、槽位、IB 接口/200–400Gbps 端口编辑→来源审核→发布→规划资产绑定→目录计数及绑定资产查询→复制 R2（改 GPU 数量并更新对应来源）→发布→预览差异/升级→确认 R2 绑定且 R1 内容不变。原资产创建/关联/编辑回归通过；390px 无横向溢出、桌面视觉检查、中英文切换、无页面异常。数据为明确标识的合成夹具，只存在独立测试库，不导入开发库。
- 已部署当前实现至 `keel-v2-dev`，后端 readiness 各依赖 available，前端由现有 5174 开发服务加载。测试进程/临时数据库在本步骤结束清理。保留用户已有设计文档修改，不将其纳入实现提交。
- 下一切片：实际硬件 CI 与 GPU/Host/Model 身份及关系查询，继续遵循 08/09/10/11/13 的作用域、代际、时态和权威要求。随后 Observation、固定全局 Revision、IPAM、其余页面和三消费者端到端验证；不提前实现消费者业务。本次完整目录字段闭环不等同于这些后续能力已完成。

### 2026-11-09 — GPU 身份与实际组件读侧子切片

- 主实施计划映射：P3 的 Component/身份查询基础、P4 的类型感知详情局部；GPU 专项映射：P0 的 UUID→物理 GPU CI→Host/精确 Model Revision 读取，以及 P1 双时态归属读取基础。两套编号独立；本次不宣称 GPU P0/P1 或整个实际硬件切片完成。
- 新工程 schema 12：独立 `hardware_component` 身份和 `hardware_component_period` 双时态父级/Host/精确型号/槽位/事实状态/来源。Expected 不进入物理 CI；同组件的 valid+recorded 区间排他，租户 FK、根资产检查、嵌套父级 Host 一致性、目录租户/版本状态约束。历史内容不可改，只能关闭 recorded 区间；已有物理数据禁止降级删除。仅新工程 schema 演进，无旧系统迁移/回切。
- 实现既有 `GET /cmdb/assets/{assetId}/components`、`GET /cmdb/ci/{ciId}/relationships` 的物理组件及 component_of 投影，增强 `GET /cmdb/identity/lookup` 的 gpu 对象。按精确 valid_at/known_at 读取组件型号和归属；关系游标固定时间对，分页不随“现在”滑动。该关系端点目前仅有已实施的 component_of 事实，不代表 NVLink/PCIe/IB/MIG/位置/线缆服务已经实现。
- 组件权限从当前有效 Host 的已有项目授权派生，不复制项目归属或恢复已消费的待关联权限。历史 Host/父级也必须当前有权读取；外部标识按其 scope CI/parent reference 再过滤，避免显示无权访问的旧主机。原资产、型号权限路径保留。
- 页面实施契约：工程人员在当前租户授权范围内从资产清单打开 GPU 查询 Sheet，输入 UUID，可指定有效/获知时间；展示真实结果、稳定 CI、Host 导航、精确组件型号引用和有权读取的别名/代际/来源。查无结果或歧义不推测绑定。服务器/Compute Tray/Rack Scale 详情新增按需加载的实际硬件 Tab，URL 保存页签；其他资产类型不增加 GPU 空页签。共享 tokens、Radix/shadcn、TanStack Query/Table、RHF、双语错误/加载/空状态，无新组件库。
- 验证：独立空库 1–12；CMDB 集成测试（GPU Host 查询、组件权限继承、他人待关联/跨租户不可见、Expected 不伪造物理组件、历史不可变/区间排他、更正后旧 known_at 仍读旧型号）；Go vet；sqlc 实际生成且无漂移；TypeScript/生产构建；新文件及修改详情 ESLint 无错误。OpenAPI 未改变，未重复生成冻结 Go/TS 客户端。
- 真实浏览器验收：UUID 精确匹配、历史时间未解析、恢复当前时间、Host 跳转、实际硬件 Tab、390px 查询 Sheet、桌面视觉及无页面异常；原规划资产创建/关联/编辑/查询/移动端回归通过。回归定位器改成唯一测试名称和目标行，避免与新硬件夹具混淆。夹具通过既有资产 API 建立 Host，并在独立数据库准备“已调解物理观察”的测试前置；这只证明读侧，绝不等同 Observation 业务入口已通过。
- 已部署至 `keel-v2-dev`，开发数据库 goose 12，后端 readiness available，前端沿用 5174。未导入合成硬件至开发库；临时测试库/服务在收尾清理。用户已有未提交规范修改不纳入本次提交。
- 明确未完成/紧接下一任务：`hardware.inventory` Observation 入库、authenticated producer/collector 校验、版本化权威策略与候选/冲突调解、事实变更事件/Outbox、实际槽位安装/替换和 Expected realization；随后 MIG epoch/父级、PCIe/NVLink/HCA/IB 关系与来源顺序。现阶段没有 UI/API 命令创建真实组件，开发库无已调解记录时应显示真实空状态。不得绕过上述入口，用型号模板/浏览器假数据填充，也不得将本次读侧子切片记为完整实际硬件写入闭环。

### 2026-11-09 — 项目驱动型号候选与基础设施模板闭环

- 将能力纳入当前 CMDB 交付：Global 预置路线保留，Tenant 型号支持项目来源、候选验证、提交人工审核、精确 Revision 发布、已有型号复用与资产绑定。未开发 Kickoff/Agent；项目来源不改变目录所有权或租户内复用边界。
- 新工程 schema 13：强类型基础设施规格、端口 Breakout 能力、不可变扩展 Schema 注册及精确引用，候选审核要求和来源版本引用。交换机/机柜/PDU/UPS 规格按类别校验；扩展采用版本化 JSON Schema 验证与受控 JSONB，支持后续富化而非只允许固定字段。已发布工程内容不可变，来源和人审记录沿用现有流程。
- OpenAPI 增加 extension-schema 列表/注册及类型化规格/Breakout/候选元数据；原 operation 保留，消费者引用同一精确 Model Revision 类型。后端、生成 Go/TS、共享前端与规范同步。消费端运行时仍待后续实现，不能将类型可生成等同消费场景已经交付。
- SN5610 示例依据 NVIDIA 硬件/软件文档提供 64 OSFP + 2 SFP28 预期物理端口及 2×400/4×200 能力；不将所有 Breakout 模式同时实例化。需要邻端口禁用映射的 8×模式没有凭空录入。52U 示例仅确定 rack_height_u=52，不猜宽深/承重。两者仅供显式加载候选并人工审核，不自动作为全局正式种子。型号模板不保存设备实测状态或项目网络配置。
- 共享 UI 提供分组规格、渐进端口/来源编辑、Schema 选择/登记、项目来源、人审说明和生命周期动作；复用现有组件和权限，双语、移动端保留。Variant 可选交换机、机柜、PDU、UPS 类别。
- 验证通过：空库 goose 1–13；CMDB 集成（候选不得直接发布、审核发布、66 个预期端口、52U 未知字段、扩展类型拒绝/接受、跨租户拒绝、发布不可变）；Go 契约/HTTP 编译及 vet；实际生成/漂移检查；TS/生产构建；浏览器新模板→审核→发布→绑定及既有型号复制/升级回归各通过，390px 无溢出。ESLint 无错误，保留既有 RHF/TanStack 提示。
- 已部署 keel-v2-dev/schema 13，后端 readiness available，前端沿用 5174。用户预先存在的规范改动不纳入提交。后续继续 Observation 入口、生产者鉴权与身份协调；当前实际硬件仍只有已实现的读侧，不能宣称 GPU 专项全部完成。

### 2026-11-09 — 已继续 Observation 批量接收与留痕子切片

- 型号补充提交 `96c29df` 后继续原开发，接入既有 `POST /cmdb/observations/bulk`。OpenAPI operation/业务契约没有修改，也未重复生成 Go/TS 客户端。运行时校验从现有 OpenAPI 提取引用闭包，覆盖类型/条件字段/来源限制；生成脚本与漂移检查纳入该产物。
- 新工程 schema 14：有身份/租户/项目/Deployment/来源/collector/字段边界的 producer 注册、不可变 batch/assertion、来源版本冲突记录；注册仅可启停，不可改写身份与授权历史。保留调用方 source payload hash，同时以服务端 request hash 校验请求一致性。批量 COPY 与幂等 receipt 同事务。
- 命令复用 IAM/Project 与 CI 授权，引用必须属于生产者的工程范围，不能借用户拥有其他项目权限跨界。未注册来源拒绝；manual 需显式批准的 evidence；自报 verified 不获得验证资格；重复请求回原回执，重放先于策略版本检查且重新鉴权；来源版本内容冲突留存 conflict_id，旧观察保留 historical。
- 验证通过：空库 1–14、既有 CMDB 集成，以及未注册/伪造来源、Schema 条件校验、重复 key/跨 key 源重放、政策变化后原回执、来源内容冲突、乱序、伪造 verified、错误 policy、越界 CI、immutable ledger、撤销注册后拒绝重放。GPU inventory 候选可留存，但不会创建真实 GPU CI；原 planned 资产 revision/fact_state 不变。运行时 Schema 与源契约逐 schema 比较和观察载荷正反例通过，新增产物无漂移；sqlc 已生成；Go vet/契约及 HTTP 包验证通过。
- 准确边界：当前策略仍 candidate-only；本切片不等于 IRE、实际组件写入或三消费者已经完成。开发环境没有自动登记任何 producer，也没有启用外部 AI/采集适配器。生产者登记/验证记录的实际接入、人审调解、候选转物理身份/时态关系、canonical change + Outbox 是接下来的工作；不要用数据库手工插入替代将来的业务命令。本次测试注册仅存在隔离测试库。
- 已部署至 `keel-v2-dev` / goose 14，readiness 各依赖 available；5174 保持现有前端。本步骤只新增后端接收能力，无新的前端任务，沿用型号闭环已通过的实际浏览器验收；隔离浏览器进程和测试数据库已清理。

### 2026-11-09 — 型号类型、配置编辑与官方预置补全整改

- 修正上次型号闭环的交互缺口：型号创建先选 `model_type`，厂商保留为独立属性；配置继承类型，服务器/交换机/机柜等不能交叉选择规格。新建型号后直接进入新增配置，配置成功后立即进入规格编辑；不再通过空回调静默关闭。统一用户用语“配置”，领域 Variant/Revision 仍保留。
- Schema 15：型号类型持久化、已有种子按显式 entity_scope 分类、数据库限制配置/Profile 类型不一致及改变既有型号类型。API/绑定/预览均检查类型；单 GPU 显存/形态/MIG 字段不再套用到服务器规格。类型化扩展保留，系统总显存、CPU、内存、冗余等通过受控 Schema 表达。
- OpenAPI：Model/ModelCreate 新增必填 model_type；InfrastructureProfile 增加 baseboard/rack_scale_system；既有 revision 资源增加 PUT。草稿/candidate 原位修改，精确 If-Match、幂等、租户权限；pending review 先退回，已发布/停用版本保持不可变。保存不会变更已有绑定。Go/TS 生成、编译及漂移检查已通过，未绕过契约手写客户端类型。
- Global 只读目录说明权限；有 Tenant 目录权限的用户可以复制所选官方配置及来源到租户后完善。重复复用会定位已有基于同一源 Revision 的租户配置；中断重试可复用已创建的 Model/Variant，不覆盖已有配置。配置创建/规格编辑失败在原表单反馈。
- Schema 16 + `catalog-seed/official-model-configurations.json`：按 NVIDIA 官方产品页/User Guide/Reference Architecture 补录 12 个配置，覆盖 H200 SXM/NVL、HGX H200/B200/B300、DGX H200/B200/B300、B300 GPU、GB200/GB300 NVL72、SN5610。每个已录字段/预期模板带来源，新建 candidate Revision，不覆盖旧 seed/已发布内容、不自动发布。B300 GPU、HGX 基板、DGX 整机分别建模；DGX B300 示例为 AC PSU 配置，不混用 DC busbar 重量。52U 通用机柜仍只确认容量。
- 官方资料只提供的推荐值或未确认物理槽位/PCIe/NUMA 连接不录成确定事实；GB→bytes 明确按十进制名义规格换算。HGX 不套用 DGX 的 CPU/机箱/电源数据。source_revision 的 hash 标识整理的事实载荷，不冒充网页文件校验值。
- UI 详情按类型显示规格，扩展规格用字段展示并将系统容量显示为 GB；来源核对改为真实数量/阻塞数摘要和按需展开，避免长警告列表淹没规格。SN5610/52U/B300 示例按类型启用，B300 一键分别载入 GPU/HGX/DGX 对应配置。
- 验证：空库 1–16 和 CMDB 集成通过；覆盖类别错配、数据库约束、草稿原位编辑/旧 ETag/幂等、跨租户、发布不可变；Go 契约实跑/编译、vet、生成漂移、TS/生产构建通过。真实浏览器通过类型优先创建→配置自动编辑→B300 填充→保存→原位编辑→Global-to-Tenant 复用/重复复用；SN5610/52U 审核发布与绑定、原资产流程、目录 R1→R2 预览升级均通过。390px 无溢出，桌面视觉检查通过。ESLint 无错误，保留已有 RHF 编译器兼容性提示及 bundle 体积提示。
- 设计约束同步到既有 Canonical Model、Model Catalog Governance、API Contracts 和数据库实施契约。用户预先修改的全局/UIUX 规范保持原样，不混入提交。本轮没有推进新的 CMDB/消费者模块。
- 已部署 `keel-v2-dev`，开发库 schema 16，12 个官方配置已实际入库；readiness 的数据库、日志、密钥和存储均 available，前端继续 5174。OpenAPI lint 无错误（保留既有告警）。隔离浏览器服务和测试数据库已清理。

### 2026-11-09 — Observation → 人工身份调解 → 真实组件前后端闭环

- 本步骤位于主实施计划的后端核心/资产 360 垂直切片，同时落实 GPU 专项身份调解与时态基础；不把主计划 P0–P6 与 GPU P0–P3 编号混用，不宣称整个 CMDB 或 GPU P0/P1 已完成。
- Schema 17：独立项目权限 `cmdb.sources.manage`（默认 protected DL），人工来源登记绑定当前认证用户、精确 Project/Deployment、hardware.inventory 和明确批准的证据。普通 assets.update 不自动获得来源登记权限；接口不能冒充 DCGM/Provision 或登记外部适配器。来源列表只返回当前用户获授权范围内的登记。
- 新增 typed `identity_candidate`、immutable `identity_decision`，以租户复合 FK/校验触发器连接原始观察、物理父级与裁决目标；已有 schema-14 合格回执只建立候选索引，不改原文、不产生物理 CI。候选的 proposed CI 不是已存在物理身份。原始观察/原始接收回执始终不变，审核状态单独派生。
- OpenAPI-first：新增来源 GET/POST 与资产观察 GET；落实既有身份冲突列表/裁决 POST。列表显式 asset_id 与游标，裁决要求 If-Match、reason、evidence_refs、Idempotency-Key。Go/TS 客户端及 SQL 类型已实际生成，漂移检查通过；没有手写并行客户端契约。
- 人审命令原子提交 CI、hardware_component、双时态父级 period、scoped external_ref、审核记录、变更事件、Outbox、幂等回执。GPU UUID 优先，板卡序列号 + 物理 Host 上下文可作为人工确认的次级证据。BDF/DCGM 索引单独不能建立物理身份；相同索引跨 Host 隔离，新的 Hostengine 代际复用同一 GPU CI、关闭旧运行时别名有效期并保留历史获知时间。矛盾 UUID、过期观察、重复身份不能强制覆盖/合并。
- 审核确认的是身份关联：physical inventory 仍是 observed；不会伪造 verified 硬件验收。已有 verified period 不被普通观察覆盖；缺失 model 不清空已知 model（保留原来源）；UNKNOWN/未观测不删除组件。冻结 authority policy revision 未改。
- Asset 360 实际硬件页内加入“观察与身份审核”，含人工来源/证据批准、真实观察表单、渐进展开运行时标识、匹配现有 CI/创建新组件/拒绝候选、来源时间/证据/原始状态/审核状态和错误恢复。共享 shadcn、表格、Sheet、Select、RHF、Token；中英双语、权限禁用、游标、loading/empty/error/submitting。表单保留同一次尝试的幂等 key/身份，网络丢失回执可安全重试。
- 视觉验收修复了长硬件标识撑宽工作区的问题：AppShell flex 子项 min-w-0；专业表格限制名称宽度并保留移动端内部横向滚动，避免逐字窄列。没有修改路由、Login/RBAC 业务逻辑或另建 UI 系统。
- 验证：空库 goose 1–17、CMDB 集成通过；实际 API 覆盖来源登记/幂等/跨租户/待关联创建者权限、候选→物理组件、UUID/Host 查询、两主机同 BDF/DCGM 0、Hostengine 重启同 CI、双时态别名/组成、旧观察、矛盾 UUID拒绝、UNKNOWN 不删除、板卡序列号次级路径、Outbox 与审核数量。Go 契约校验/编译、vet、OpenAPI lint（0 errors，14 既有 warnings）、生成漂移、TS/生产构建、目标 ESLint 通过。保留已有 bundle 体积提示。
- 真实浏览器在隔离库通过：登记来源→录入观察→模拟服务端提交后丢失响应→表单重试且仅一个观察→人工确认→实际 GPU/Host 查询；另走板卡序列号路径。测试没有 SQL 插入物理组件。1440px 桌面及 390px 手机检查通过，页面无整体横向溢出。
- 已部署 `keel-v2-dev`，开发数据库 schema 17，readiness database/logs/secrets/storage 全部 available；前端继续现有 5174。测试来源/观察仅在隔离库，未向开发业务库塞入测试硬件或启用外部 AI/采集器。
- 后续边界：Expected→实际 Component 的显式 realization、物理 Slot/installation 与 Host 迁移、嵌套组件、MIG/GI/CI 动态资源、其余字段调解、可信外部适配器登记及消费者固定 Revision/Release 事实投影仍待后续步骤。当前命令明确拒绝用物理 inventory 绕过这些领域边界；不会把模板当实物。当前观察列表覆盖直接 Host inventory 及其已知物理组件的 UNKNOWN 等证据。
- 规范同步至已有 Backend/API/DB/Asset360 UX/API Inventory/permission catalog；对用户已有改动的三个文件只提交本次新增段落/权限行，其余用户改动保留。
- 隔离浏览器 API/Vite 进程与测试数据库已清理，未影响现有 5174/8082 开发服务。

### 2026-11-10 — CMDB 二级导航与真实查询工作区

- 阅读用户指定的 `CMDB-DOMAIN-AND-BACKEND-SUMMARY.md`：文件明确是 Navigation Only；资产规则落实到其指向的 ASSET-AND-MODEL-RULES、Canonical Model、数据库/身份/时态/权威/API/Query/UX 规范，不在 Summary 复制规则。
- Sidebar 增加 CMDB 二级菜单：资产总览、资产清单、型号目录、关系与位置；`/cmdb` 转到 `/cmdb/overview`。既有 `/cmdb/assets`、`/cmdb/assets/:assetId`、型号路由保留，详情选择父级菜单。使用共享 Radix Collapsible/Sidebar/DropdownMenu，支持图标折叠、键盘、移动端选中关闭。
- 总览读取当前项目已授权资产，按 updated_at desc 展示最多 8 条；无虚构总数/GPU/健康指标。关系工作区目前只呈现真实 component_of，含当前项目设备搜索、服务端事实状态过滤、valid/known-time、URL 恢复、游标、授权 CI 名称、来源证据、加载/空/错误/重试。端口连接和机柜位置明确尚未开放，不冒充完整关系模块。
- 既有 `GET /cmdb/ci/{ciId}/relationships` 增加可选 fact_state，过滤先于分页并绑定游标；仍检查当前组件/父级/Host 权限。无数据库 schema 变更；开发库保持 17。生成 Go/TS 客户端与漂移、契约编译/校验、vet、目标 ESLint、TS/生产构建通过（保留既有 bundle 提示）。
- 空库 CMDB 集成通过，新增事实状态过滤、非法状态和跨租户断言。真实浏览器通过总览→设备关系→事实过滤→历史获知时间→刷新恢复→资产 360→折叠菜单型号目录→移动导航，总览 390px 无页面溢出，桌面视觉核对通过；原资产/型号绑定浏览器用例两项回归通过。测试数据通过真实 CMDB API 建立。
- 已部署 keel-v2-dev，前端继续 5174，后端 readiness 检查通过。用户已有文档改动保留；仅提交本次 UX 规范追加段落。此切片是主计划 P4 的增量，不代表主计划 P3/P4 或 GPU 路线全部完成。
- 下一领域切片为 Expected→实际 Component 的显式 realization；当前契约已有读取对象，但缺少独立关联/解除命令与资产级 Expected 对账入口，需先补齐既有 OpenAPI，再实现数量/型号/父级/时态约束及 UI。槽位安装、MIG、IPAM、固定 Revision/消费者仍按既定后续顺序，不列为本次完成项。

### 2026-11-10 — 收敛交付粒度与硬件型号审核修复

- 根据用户反馈，后续以四个较大业务验收包推进：①硬件组成（Expected 对账/realization、槽位安装替换历史、嵌套组件及 GPU/MIG 身份）；②连接与位置（接口端口、线缆、机柜/供电、IPAM 提交与恢复）；③共享事实（固定 Revision、三消费者投影、Observation/Outbox 一致性）；④整体交付（五页面完整交互、搜索/批量/历史、代表性工程链与性能）。这只是执行组织，不替换主实施计划 P0–P6 或 GPU 专项 P0–P3，不取消任何设计要求。
- 不再将导航/展示/单个接口分别作为业务完成口径；每包联合实现后端、契约、前端，再做关键路径验收。当前继续硬件组成；下列修复不表示该包已完成。
- 修复 inventory reconciliation 非空 model_revision_id 校验引用不存在的 cmdb.model，改为真实 product_model。无 API/schema 变更。集成测试通过正式 API 创建并发布 GPU 型号 Revision，再完成 Observation→人工审核→物理 GPU 查询，确认精确型号保留；后续型号未知的观察不会清空已确认型号。
- 独立临时数据库 goose 1–17 与 CMDB 集成测试通过，测试数据库自动清理。Expected realization、安装/MIG 等仍未完成，不能从本修复推断完成。

### 2026-11-10 — 硬件组成联合交付：Expected 对账、物理槽位、安装替换

- 复用 Asset 360 硬件 Tab，一起实现预期对账、关联/解除、实际父级/槽位、记录物理槽位、安装/替换/移除、valid_at/known_at 历史查询；没有拆分新的业务管理页面。中英双语，共享 Sheet/Select/Table/Token，权限与错误恢复。
- OpenAPI 增加资产级 Expected/Realization、物理 slots 和 installation 查询/关闭；补齐既有 installation POST 的资产 If-Match 和必需来源证据。实际生成 Go/TS 客户端及 sqlc models，不手写并行 DTO。
- Schema 18：realization identity/period、physical slot、installation period，tenant composite FK、双时态排他、预期数量约束、Host/type/exact-model 检查。型号重绑关闭旧 Expected 关联并保留获知历史；不创建/删除物理组件。物理槽位为独立位置，不能从 Expected 聚合模板自动变为实物。
- 安装/替换更新组件父级/槽位双时态、组件及根资产版本、审计/Outbox/幂等回执，同事务。嵌套槽位父级可为实际组件，禁止自环/祖先环。拆除不自动退役，物理身份仍可查询。观察富化保留已确认 parent/slot；精确型号变化结束不再匹配的关联。
- 关键 API 集成覆盖：真实型号发布及绑定→数量对账→实物关联→重复提交/过期版本/越权→解除/历史→回溯重绑；物理槽位→安装→占用冲突→显式替换→历史→移除；嵌套及循环拒绝。浏览器新增 `tests/cmdb-composition.spec.ts` 完整走通同一操作链，390px 无页面溢出；保留已有硬件浏览器测试，未覆盖它们。
- 准确边界：本次是硬件能力包的联合增量，仍不表示完整 CMDB 或 GPU 专项完成。MIG/GI/CI 代际实体调解、PCIe/NVLink/HCA/IB 专业关系、跨 Host 转移、消费者固定 Revision 等仍待后续；不虚构采集器或外部硬件行为。当前安装命令只记录有来源的 observed 事实，不绕过 verified 权威流程。
- 验证结果：空库 goose 1–18 与集中 CMDB 集成通过；Go 客户端/HTTP 契约编译测试、vet、前端 TS/生产构建、目标 ESLint、生成漂移检查通过。浏览器完整链路通过；视觉检查后修正长组件名称/证据列的换行。保留既有 bundle 体积提示，不为此引入新框架或无关重构。
- 已部署至 keel-v2-dev：开发库 goose 18、后端 healthy，readiness database/logs/secrets/storage 均 available，前端继续 0.0.0.0:5174。未将浏览器夹具写入开发业务库，未修改用户原有文档变更。

### 2026-11-10 — MIG 代际身份、观察审核与历史前后端闭环

- 主计划 P3/P4、GPU 专项 P0/P1 的联合增量；两套编号仍分别使用，不表示 GPU 路线全部完成。复用 `gpu.mig_hierarchy` Observation、现有字段权威和人工来源登记；可显式批准 MIG field_paths，原有注册保持原权限，未启用外部 AI/DCGM/NVML 采集器。
- Schema 19：typed MIG generation/configuration period/resource/resource period/review。物理 GPU 与 GI/CI 动态 CI 分离；同一 GPU/代际/GI 内 CI 编号唯一，两个 GI 的 CI=0 不冲突；数据库约束 parent family/GPU/epoch、配置/父 GI 的时态覆盖、不可变身份/Profile，禁止重新打开旧代际。动态实例不计入物理组件数量。
- 首次/新代际必须完整快照；同代际部分快照不删除未出现的实例；完整切换关闭旧资源/别名，复制历史时同步重映射 CI→GI alias。较旧/同时间快照不能回退当前事实；UNKNOWN 留证据、不清空层级。人工审核确认层级事实仍为 observed，不伪造硬件 verified。
- 复用根资产→GPU 锁序、项目授权、幂等；资源/GI/CI/别名分批 COPY，历史关闭、事件及 Outbox 集合写入。审核理由/证据/回执同事务。MIG lookup 保持动态 matched_ci，并返回其物理 GPU、Host 和型号上下文。
- 前端在实际 GPU 行展开 MIG 详情，提供 GI/CI 当前与双时态历史、采集来源批准、结构化 GI/CI 快照录入、候选预览及采纳/拒绝。无需手填内部 UUID；按同代际真实身份复用，Profile/UUID 未采集则不推断。中英双语、分页、错误恢复、禁用权限、加载/未知/显式空状态；复用共享组件，没有独立审批产品。
- 关键集成覆盖两个 GI 下 CI=0、父级 lookup、部分快照保留、完整换代新 CI、旧代际拒绝、历史/历史别名父引用还原、跨租户、幂等重放、空层级与物理计数隔离。真实浏览器走通登记来源→两 GI/CI 录入→审核→新代际→当前/历史切换；桌面与 390px 视觉检查、无页面横向溢出通过。
- 剩余：PCIe/NVLink/NVSwitch/HCA/IB 专业关系、跨 Host 转移、实际 DCGM/NVML/调度器适配与 allocation 投影、固定 Revision/三消费者闭环仍未完成；本次不虚构硬件行为或运行时分配，也不宣称硬件包/整个 CMDB 已完成。下一步按既定硬件包补齐专业关系，再进入连接/位置/IPAM。
- 验证：空库 goose 1–19 + 集中 CMDB 集成通过；Go 客户端/HTTP 契约编译测试、vet、生成漂移检查、前端 TS/生产构建和目标 ESLint 通过。仅针对新链路开展浏览器验收，保留已有 bundle 体积提示，没有重跑登录等无关流程。后续契约说明同步后重新生成产物。
- 已部署 keel-v2-dev / schema 19；后端 healthy，readiness database/logs/secrets/storage 全部 available；前端继续 0.0.0.0:5174。隔离浏览器 API/Vite、测试库和测试会话文件已清理，未向开发业务库写入示例 GPU/MIG 数据。用户已有未提交文件与文档变更保持原样，仅提交本次新增规范段落。

### 2026-11-10 — PCIe / NVLink 物理互连事实闭环

- 主计划 P3/P4 与 GPU 专项 P1 增量，不混淆编号、不宣称硬件包/CMDB 全部完成。遵循 CMDB-DOMAIN-AND-BACKEND-SUMMARY 导航指向的领域标准。按用户新增参考读取 `/home/ubuntu/keel-dev/docs/modules/topology.md` 及其 visualization API 字段说明，只作消费者证据，未查看/移植旧代码。旧 snapshot_id 修订指纹不替代 V2 不可变 CMDB Revision。
- Schema 20：typed hardware_relation/period/review；稳定关系身份、租户端点 FK、observed 层、来源带宽可未知、双时态历史。数据库负责 PCIe 单父级、同 Host、无环/有界递归、NVLink GPU/NVSwitch 类型及方向/技术约束。NVLink 双向端点规范化、允许多个对端和有证据的跨 Host 连接，不伪造 NVL72 结构。HCA 可作为物理 PCIe 端点；HCA→IB Port/声明 fabric/domain 成员关系等待真实端口/域实体，未用占位 CI 实现。
- 复用 topology.relationship Observation 和来源批准；新增候选列表/审核 API。审核重查双方权限、原生产者工程范围、证据、策略、If-Match；事实、双方 CI revision/事件/Outbox、审核及幂等回执同事务。修正关系来源顺序按具体端点/关系比较，避免不同连接相互误判历史；时间精度与 PostgreSQL 微秒一致。明确结束保留历史；未知/缺失不删除关系。
- Asset 360 硬件行内互连详情支持选择真实组件、记录/审核、当前和双时态查询；关系与位置页显示明确关系类型，Host 查询含其硬件互连。中英双语、共享表格/Sheet/Select、来源分页、错误恢复、权限禁用、移动端内部滚动。未重做拓扑页面或启用外部采集器。
- 本次验收聚焦新关系不变量及真实业务链，不重审整个 GPU 模型。后续靠本次自动化测试保持规则，真正跨模块消费验证留在固定 Revision/三消费者集成阶段，不能以本次页面/API 成功替代。
- 验证通过：空库 goose 1–20、集中 CMDB 领域集成（PCIe 第二父级/环路/自环/跨 Host 拒绝，NVLink 多对端/反向重复/GPU→NVSwitch/跨 Host、HCA 错作 NVLink 端点拒绝，明确结束/重建/属性保护/双时态/稳定 ID/重放/越权/不可变身份）。GPU UUID 查询同步读取同一互连事实，已断言与关系查询一致；这不是三消费者集成验收。Go 契约编译、vet、生成漂移、TS、目标 ESLint 和生产构建通过，保留已有 bundle 体积提示。真实浏览器 1 条完整操作链通过；桌面/390px 视觉检查通过。后续修改仅增加同一读侧投影及关闭属性保护，相应 Go 集成已通过。
- 剩余：真实 HCA/IB Port、NVLink domain/IB fabric 实体及成员关系、接口/连接/位置/IPAM、跨 Host 物理转移、真实适配器、固定 Revision 与三消费者实际集成及整体性能验收。下一步结合端口/接口领域实现 HCA/IB 连接与身份，不能把这次 PCIe/NVLink 完成等同于 GPU 专项 P1 完成。
- 已部署到 `keel-v2-dev-backend`（Compose 项目 `keel-v2-dev`），开发库 schema 20，8082 readiness 的 database/logs/secrets/storage 全部 available；前端仍为现有 0.0.0.0:5174。隔离浏览器 API/Vite、测试数据库和测试会话文件已清理。未写入开发库示例硬件，未改用户既有文档内容；共享 UX/API Inventory 只提交本次追加段落。

### 2026-11-10 — HCA/网络端点与点到点物理连接闭环

- 主计划 P3/P4、GPU 专项 HCA/IB 身份的联合增量；两套路线编号不混用，未宣称硬件包/连接位置包/整个 CMDB 完成。
- Schema 21–22：typed termination_point、Port/Interface 双时态 period、physical_connection、connection period 与数据库自动维护的 occupancy。物理父级为资产或实际组件，HCA 端口身份不永久绑定某个 Host；权限沿当前物理归属计算。HCA→Port 和 connected_to 与业务查询使用同一事实投影。
- IB Port GUID 可从未知补录到同一 CI，已知 GUID 不可覆盖；历史 period 保留当时的未知。MAC 是接口的 scoped alias。接口映射必须指向相同物理归属/事实层的真实端口；能力、配置、运行速度分离，后两者当前保持未知。手工证据命令不冒充外部 Observation 生产者，不伪造 verified。
- 物理点到点连接解析实际端口，按双方授权根锁序与项目范围校验；同一事实层/时间不可重复占用，planned/observed 独立。连接期间禁止静默改绑接口/改变端口技术；明确结束释放占用并保留双时态历史。可引用已授权 cable 资产，未知线缆保持 null；该排他规则不套用于 NVLink 多对端或 IB 逻辑关系。
- OpenAPI 新增端点登记/更正与连接结束；实现既有端点/连接查询、物理连接创建。端点使用根资产 If-Match，连接结束使用连接版本；证据/时间/幂等/事件/Outbox 同事务。生成 Go/TypeScript 客户端与 SQL 类型，未手写另一套 API 模型。
- Asset 360 增加接口端口/连接关系，关系与位置工作区复用连接组件；共享组件、双语、来源/未知状态、权限、游标、历史、错误恢复。查询时间按浏览器本地时区转 UTC，真实组件/端口选择不要求填写内部 ID。桌面与 390px 检查无页面横向溢出。
- 验证通过：独立空库 goose 1–22、集中 CMDB 集成（GUID 唯一/未知富化/旧时间未知、错误物理父级、MAC/映射更正、HCA 关系、占用冲突、planned 并存、连接期间改绑拒绝、结束/重放/旧版本/历史/释放后复用、跨租户）；Go vet/契约编译测试、生成漂移、目标 ESLint、TS/生产构建通过。真实浏览器完成 HCA 端口→接口映射→更正→物理连接→结束→历史查询；测试硬件通过真实 API 建立。保留已有 bundle 体积提示，不反复重审 GPU 关系模型。
- 已部署 keel-v2-dev-backend，开发库 schema 22，8082 readiness database/logs/secrets/storage 全部 available；前端继续现有 0.0.0.0:5174。测试仅使用隔离数据库，未向开发库灌入测试硬件。规范更新至既有 Backend/API/DB/UX/API Inventory；用户原有未提交文档保持不变。
- 后续继续连接与位置能力包：实际线缆专业属性/机柜与供电/IPAM 提交恢复；IB fabric/NVLink domain 成员、跨 Host 转移、breakout/LAG、真实适配器、固定 Revision 与三个消费者实际集成仍待完成。本次不以页面可调用替代共享工程事实交付。

### 2026-11-10 — 机柜上架、更正、下架与历史查询闭环

- 遵循主计划 P3/P4 的 RackPlacement 与关系/位置工作区要求；GPU 专项 P0–P3 编号继续独立，未重复审查已建立的 GPU 关系。CMDB-DOMAIN-AND-BACKEND-SUMMARY 作为权威导航，落实其指向的 Canonical/Asset Rules、Backend、Authority、Temporal、API、DB、Query 与 UX 规范。
- Schema 23：typed rack_placement identity/period、半 U 范围、front/rear/both、精确 rack/device ModelRevision、容量、可选型号高度例外、来源和双时态。数据库排他约束防止同事实层/时间的 U+Face 占用及同设备多位置；both 与 front/rear 均冲突，planned/observed 独立。稳定关系身份不能改 rack/asset/fact layer；换柜明确结束旧关系后创建新关系。
- 容量来自生效时间精确绑定的已发布机柜型号，不使用设备 u_height 代替 rack_height_u。未知容量不能假装校验通过；未知设备高度不默认 1U，安装面不默认 front。已知型号高度不匹配需明确例外证据；普通更换型号不能缩小已占用机柜容量或静默违背设备高度。历史截断副本保留原型号知识，不用后来的绑定重写历史。
- 新增资产位置/机柜几何查询与明确下架 API，落实既有位置列表/创建/PATCH；补齐证据、有效时间、幂等与 known_at。PATCH/下架使用 Placement If-Match。双方授权根按固定顺序锁定，位置事实、双方资产版本/Change/Outbox/回执同事务；历史查询仍检查当前权限。mounted_at 与 rack_id 资产过滤直接读取相同 period，不复制页面关系事实。
- Asset 360 与关系与位置复用 Placements UI；实际型号容量、设备/机柜名称、U/面、事实层、来源、历史和例外分层展示。冲突在同一 Sheet 显示真实授权占用，保留输入供修正；中英双语、共享控件、分页、错误恢复、禁用、提交、URL 恢复及移动端内部滚动。关系工作区 Tab/rack 查询可刷新恢复；没有新增拓扑画布或另建视觉体系。
- 验证通过：空库 goose 1–23 和集中 CMDB 集成，覆盖容量上界、半 U、双面冲突、前后面独立、规划/观测并存、位置更正身份/历史、过期版本、下架/重放/释放复用、跨租户、型号高度例外及清除拒绝、直接 DB 越界拒绝、rack_id 过滤、mounted_at 一致、缩小机柜型号绑定拒绝并完整回滚。Go vet/契约编译、生成漂移、目标 ESLint、TS/生产构建通过；保留既有 bundle 体积提示。
- 真实浏览器使用独立测试库和 API 建立/审核/发布 52U 型号与资产，走通上架→冲突→原表单查看占用并修正→更正→下架→双时态历史→关系工作区 URL 恢复。1440px/390px 验收通过，页面无整体横向溢出；未 SQL 注入业务位置事实，未向开发业务库写入测试设备。
- 已部署 keel-v2-dev-backend，开发库 schema 23，8082 readiness database/logs/secrets/storage 全部 available；现有前端保持 0.0.0.0:5174。测试 API/Vite、独立测试数据库和会话文件已清理。规范同步至原 Backend/API/DB/UX/API Inventory；用户既有文档改动保留，公共脏文件只提交本次追加段落。
- 边界/后续：U 校验不等于物理适配或 verified 验收；实测机柜几何、导轨/坐标、深度/门体/承重完整评估仍显示 not_evaluable，供电关系/实际线缆属性/IPAM 提交恢复继续连接与位置能力包。跨 Host 转移、IB fabric/NVLink domain、真实适配器、固定 Revision/三消费者实际集成与整体性能仍未完成；本次不宣称完整位置与电力或整个 CMDB 交付。

### 2026-11-10 — IPAM 地址空间基础前后端闭环

- 按平台 Phase 3 的 IPAM Domain Service 路线推进主计划 P3/P4；与 GPU 专项 P0–P3 分开计量，没有重新检查已验证的 GPU 关系模型。当前先落实已明确的地址域/前缀契约，不伪造尚未实现的 IP Plan/CMDB Revision 或供电端口规则。
- Schema 24：cmdb.ip_address_domain / ip_prefix。项目/部署/租户范围形状与复合 FK、稳定身份、native cidr/inet、同地址域规范化前缀唯一、同地址族/网段内网关约束。父子前缀允许共存，相同 CIDR 可以存在于不同地址域；名称不是身份主键。网关未知保持 null，不猜测 network+1，不把 VRF 引用变成网络配置。
- 既有 cmdb.ipam.read/manage 权限入库，按角色基线仅给 protected NE 默认项目授权；DL/DE/其他角色须显式授权，资产编辑权限不会自动扩大。后端复用 IAM EngineeringGrants/Project CheckEngineeringScope，过滤先于分页；跨租户/项目/部署伪造被拒绝。登记通过既有事务、审计与幂等回执，同 key 重试返回同一身份并重新检查写权限。
- 实现已有地址域/前缀 GET/POST，新增地址域单项 GET 供真实名称与 URL 恢复；读取补齐 scope_type/description/created_at 与 gateway_ip/valid_from。实际生成 Go/TS 客户端和 sqlc 类型，生成漂移通过。
- “关系与位置 → 地址空间”复用全局组件/Token/RHF/TanStack，未添加一级产品模块。域/前缀分页、选择和刷新恢复、项目上下文切换、只读/无权限、空/错误/加载/提交状态、中英双语。CIDR/IP 真实文本+复制，IPv6 前缀长度不拆行；移动端表格内部滚动。越界网关和重复 CIDR 在原表单恢复，不抹掉输入。
- 验证：空库 goose 1–24 与集中 CMDB 集成通过，覆盖项目/部署范围、错误部署、租户范围默认拒绝、跨租户、单项读取、幂等、IPv4/IPv6 归一、同域重复/跨域复用、父子前缀、未知网关、错误地址族/越界网关、游标换过滤器拒绝、DB 越界/跨租户引用/身份修改拒绝。Go vet/契约编译、生成漂移、TS/生产构建与目标 ESLint 通过。真实浏览器使用独立库走通地址域→IPv4 错误修复→重复前缀修复为 IPv6→URL 刷新→390px；桌面/手机验收通过。没有向开发库注入测试业务数据，保留已有 bundle 体积提示。
- 已部署 keel-v2-dev-backend，开发库 schema 24，8082 readiness database/logs/secrets/storage 全部 available；前端仍 0.0.0.0:5174。隔离浏览器 API/Vite、测试库及会话文件已清理。用户既有未提交文档改动保留；共享 UX/API Inventory 仅提交本次新增段落。
- 明确依赖：租户级地址域要求显式 tenant-scope IPAM grant，但当前公开角色编辑只接受与角色相同 scope 的 permission，而 IPAM permissions 是 project scope。因此当前可用 UI 是项目/部署地址域，租户级授权创建/共享机制仍待明确；未为此重构 RBAC，也未绕过权限。供电当前只有 powered_by 关系及通用观测定义，端口级电气角色/规则不应靠猜测落库。
- 未完成（后续用户指令已明确：等待 Fabric 定制设计，不作为当前自动启动任务）：Interface IP Assignment、分配冲突/时态、all-or-nothing 批量、Draft/Validate/Commit、IP Plan Revision 和分配/发布失败恢复。Kickoff 发布仍作为后续模块依赖，Fabric 不能消费未发布计划。当前地址空间记录不是地址分配，不证明三消费者已经共享事实。供电、线缆专业属性、完整机柜物理适配、跨 Host/IB domain、外部适配器及最终性能/消费者验收仍在总计划中。


### 2026-11-10 — 用户明确 Fabric 依赖边界与前置验收口径

- IP 分配相关业务等待 Fabric 定制设计确认后开发；当前只允许按既定数据规范完成独立于 Fabric 策略的 CMDB 准备与验证，不自行决定地址池、保留地址、网关策略、VRF/VLAN 配置或批量分配/发布流程。覆盖上一节原先“下一步联合完成 IP 分配”的错误排期。
- CMDB-DOMAIN-AND-BACKEND-SUMMARY.md 是参考导航（文件自身声明 Navigation Only），不是另一套资产规则权威；实现仍遵循其指向的 Canonical、Asset Rules、Backend、API、Authority、Temporal、Query、DB 与全局/模块 UX。
- 已完成的地址空间前置：AddressDomain/Prefix 真实 API 与强类型数据、原生 IPv4/IPv6、同域前缀去重/跨域复用、网关基本合法性、作用域与权限、幂等、生成客户端、前后端及浏览器验收。上述验证已有记录，不为本次边界确认重跑测试。
- 尚不能声明“全部可前置工作完成”：通用固定 CMDB Revision 与历史事实一致读取、对现有三消费者数据契约的 CMDB 侧准备及验证、其余未完成 CMDB 专业事实仍在实施计划内。只做现有契约明确、无需猜测 Fabric 业务的部分；真实跨模块消费验收等待对应模块可用，不用模拟成功替代。
- 本次仅更正交接记录，不修改代码/API/schema，不启动 IP 分配，也不重开已冻结契约审查。租户级共享地址域授权缺口保持待明确状态。

### 2026-11-10 — 收敛本阶段范围；固定事实版本、线缆规格与身份检索联合交付

- 用户新增 CMDB-DOMAIN-AND-BACKEND-SUMMARY 的资产规则/本阶段数据类型要求已阅读。按具体消费者需求逐步富化，重点完成必需数据类型和可执行规则，不把完整 Redfish/DCIM/电力仿真、所有厂商目录、无消费者的图关系变成当前交付条件。此前聊天中将跨 Host/IB 域/全部外部适配器等一概列为本轮必做，范围口径过宽；是否当期实现依据实际阶段消费者要求。IP 分配仍等待 Fabric 定制，Provision 配置继承和发布/真实消费留在所属模块。现有 GPU 关系规则由既有自动化保证，不逐页重审。
- Schema 25：revision/revision_member 保存不可变 manifest 与强类型精确版本 FK；repeatable-read 捕获授权范围内时态关联资产，COPY 写成员。包括 AssetVersion、归属、型号/Expected、组件/安装/realization、MIG、端口/接口、连接、机柜、互连、别名、观测和线缆事实。成员封存、历史引用、稳定哈希、当前权限复查、幂等回执同事务。不存在版本返回 REVISION_NOT_FOUND，不回退 latest。额外并发捕获冲突返回可用同 key 恢复的 409。
- 落实既有 POST /cmdb/revisions、GET /cmdb/revisions/{revisionId}。总览增加轻量保存/读取版本清单，URL 可恢复，显示真实分区数量与 valid/known cut，checksum 渐进展开；实时资产列表明确仍为当前数据。此处是 CMDB 版本清单/成员基础，不等于已实现 Release-bound 三消费者投影或实际集成。
- Cable 作为稳定 cable Asset，增加 typed cable_period 的介质、连接器、长度、额定速率、部件号、事实层、证据和双时态；规划/观测并存，修改保留历史，未知保持显式未知/NULL。落实已有 GET cable 并补齐 PUT 命令与历史参数、生成 Go/TS 客户端。Asset360 复用身份 Tab/Sheet，支持分层登记、更正、来源和历史。线缆规格登记不冒充连接器/光模块兼容性验证或物理连通性验收。
- 实现既有 GET /cmdb/search；资产清单 q 支持型号名称、接口 MAC/组件别名反查当前所属资产。MAC 规范化只用于查找，不改变身份；跨租户过滤先于分页。补齐前端 cable/bmc_or_manager 类型入口及 router/storage_appliance/switch_tray 等已有端点功能展示。
- 针对新增链路验证：空库 goose 1–25 和 CMDB 领域集成通过（版本重放/变更后原清单及精确版本不变/成员封存/当前权限撤销/跨租户；线缆未知、事实分层、有效与获知历史；MAC→Interface→Host 检索）。Go vet/契约编译、生成漂移、TS/目标 ESLint/构建通过；既有 TanStack React Compiler 与 bundle 体积提示未另行重构。新增浏览器 Revision 保存→刷新/移动端、Cable 规划→观测分层→刷新/移动端通过。
- 浏览器实际发现并修复 URL 导航过渡时旧规划数据可能进入观测表单：事实层立即同步，查询就绪后才允许编辑，且只采用对应事实层数据。没有用规划值冒充观测富化。测试业务只在独立库，不向开发业务库导入演示硬件。
- 仍未完成：消费者投影的 CMDB 读侧与真实 Release 集成、当前要求中剩余批量/历史交互及必要规则收口、最终有针对性的性能/交付验收。不能把新增清单入口说成 CMDB 整体完成，也不继续使用缺乏逐条验收依据的总体百分比。
- 本轮已部署 `keel-v2-dev-backend`，开发库 schema 25；8082 readiness 的 database/logs/secrets/storage 全部 available，前端保持现有 0.0.0.0:5174。生成漂移与最终前端构建已通过。

### 2026-11-10 — 同型号资产批量绑定与例外恢复

- 落实本阶段“64 台同型号服务器复用一次模板、单独处理例外”的要求：资产清单增加跨页选择、同类型批量绑定、选择项 CSV 导出，复用原型号目录、预览与共享 Sheet，不增加独立管理页面。选择按租户/项目/部署隔离；批量结果逐台显示，刷新失败项后只重试失败项。
- 新增 POST /api/v1/cmdb/assets/model-bindings/bulk，输入明确 model_revision_id 与每台 asset_id/revision，1–200 项；返回既有 CmdbBulkResult。全量授权检查、稳定顺序锁定、单项 savepoint、原 applyModelBinding 领域规则与预期结构生成、成功项和批次幂等回执同事务。版本冲突不吞掉其他设备的成功结果；意外数据库错误整批回滚。不新增表或修改 schema，仍为 25。
- 验证：64 台实际 API 集成中 63 成功/1 过期冲突；重放不重复绑定，失败项无残留，刷新后单项成功，越权拒绝。只运行新增 BulkModelBinding 子测试及必要共享准备，没有重跑整个 GPU 关系测试。Go/TS 契约实际生成与漂移、前端构建和目标 ESLint 通过（保留已有 TanStack/bundle 提示）。独立库真实浏览器走通选择→CSV→模板→部分成功→刷新失败项→重试成功，桌面与移动端通过。
- 本项不代表型号以外全部批量操作、到货身份登记、消费者 Release 读侧或 CMDB 总体验收完成。型号规则仍由原服务验证；不引入 Fabric IP 分配与 Kickoff 工作流。
- 已部署 keel-v2-dev-backend；8082 readiness 四项 available，前端沿用 0.0.0.0:5174。用户原有设计文件改动保留，共享 UX/Inventory 只提交本次追加内容。

### 2026-11-10 — 身份别名双时态读取与历史展示

- 检查到货身份链路时确认：当前人工候选决策仅处理 hardware.inventory 组件，尚未完成设备级到货 SN 候选/确认写入。不能把直接修改 Asset.serial_number 或任意写 external_ref 当作到货闭环。后续必须按制造商/设备类别/适用范围识别，复用候选证据与人工确认，保持规划 CI 身份及事实历史；本次没有实现该写入流程。
- 先补齐真实读取缺口：GET /cmdb/ci/{ciId}/external-refs 增加 valid_at/known_at，任一提供即按两个时间过滤，另一时间默认当前；游标固定时间对并绑定过滤条件。不提供时间仍返回全部历史，保留既有消费者与历史调用语义。授权过滤沿用原实现。无需 schema 变更。
- Asset360 默认展示当前时间切片，显式显示查询时间，提供全部历史与有效/获知时间查询，URL 刷新可恢复。每条显示有效区间、知识区间与核实状态，不将历史记录或候选当作当前已验证身份。共享控件、中英双语、移动端保持现有视觉体系。
- 针对性集成 ExternalRefTimeCuts 通过：过期过滤、历史保持、未来知识不可见、固定分页、换过滤器拒绝、非法时间、跨租户拒绝。实际 Go/TS 生成与漂移、前端构建通过；真实浏览器当前→全部历史→刷新→历史切片→当前和 390px 检查通过。未重跑整个 GPU 关系模型。
- 已部署 keel-v2-dev-backend；8082 readiness 四项 available，前端仍为现有 0.0.0.0:5174。隔离测试服务、数据库及会话文件已清理。用户未提交文档改动保留。

### 2026-11-10 — 面向 Kickoff 接入的资产工作区与固定版本读取

- 用户明确优先完成当前 CMDB 领域服务/契约/五页必要交互，数据富化工作流留给 Kickoff；不再独立扩建 SN 产品流程，不以未来真实消费者未开发阻塞当前实现。此前“下一步单独做 SN 登记”的排期撤销；身份专属校验仍是通用富化中的规则，不意味着可以绕过身份/权威约束直接写事实。
- 落实已有 POST /cmdb/assets/bulk-update：复用单资产 applyAssetPatch，逐项版本检查和失败结果；先授权全部目标、稳定顺序锁定、savepoint 保留成功项，变更历史/Outbox/幂等回执同事务。缺少 revision 返回该项 REVISION_REQUIRED；模型、事实层、身份、生命周期不能通过普通 patch 越权改写。资产清单批量编辑名称/设备子类；冲突后重读失败项再编辑，不重发成功项。
- 落实已有 GET /cmdb/assets/{assetId}/overview：单 SQL 当前一致读汇总已登记物理组件、绑定型号预期数量、接口和授权可见连接。Asset360 显示真实摘要，未绑定型号显示未知；已登记为零不冒充完整发现或验收通过。完整 /360 多分区聚合接口不在本次完成清单中。
- 新增 GET /cmdb/revisions/{revisionId}/assets 与 CmdbRevisionAssetPage，读取 revision_member 精确引用的 AssetVersion、绑定及归属；响应携带原 CMDB snapshot reference，分页绑定 Revision/hash，始终重新检查当前授权。不使用 latest，不把当前名称混进历史。总览版本清单增加按需分页资产列表，明确“打开当前资产”会进入实时详情。此为 Kickoff 编制/共享事实读取基础，不绕过后续执行消费者的 published Release 要求。
- 无 schema 变更，仍为 25。专项 AssetWorkbench 与 PinnedCMDBRevision 集成通过（部分成功/过期版本/非法生命周期/缺版本/幂等/越权、真实预期数量、改名后固定读取与分页/权限撤销）。只跑这两条新增相关子测试，未重跑 GPU 全模型。Go/TS 实际生成与漂移、前端生产构建、目标 ESLint 通过；保留已有 bundle 提示。
- 真实浏览器通过批量选择→连续键入→部分成功→失败项重读编辑→成功、Asset360 未知/数量展示、固定版本资产与当前改名区分、URL 刷新、桌面/390px。测试使用独立库，不向开发业务库灌入数据。
- 范围仍需诚实区分：本次不是 CMDB 全部验收。完整 /360 分区聚合、通用富化中的设备身份确认写入、完整固定版本消费者投影尚未完成；Kickoff 的 Agent/导入审核/发布与 Fabric 的 IP 分配按所属模块开发，不在 CMDB 内重复建设。
- 已部署 keel-v2-dev-backend，8082 readiness database/logs/secrets/storage 全部 available；前端仍为 0.0.0.0:5174。Go vet 通过；隔离测试服务、数据库与会话文件已清理。用户已有未提交设计改动保留。


### 2026-11-10 — Asset 360 与共用身份富化闭环

- 实现既有 /360 与 /ci/{ciId}/history；360 在单个 repeatable-read 只读事务复用领域查询，返回类型化分区、截断状态和继续分页链接。未来配置/运行时分配/软件基线明确 unavailable。历史忠实显示变更记录；未记录的有效时间和来源保持 null，双时态事实通过原领域查询读取。
- 历史与来源 Tab 支持真实变更、各类来源回执、证据渐进展开和分页；候选受理不冒充正式事实。复用原 ReviewIdentity Sheet 完成设备 identity.external_ref 审核，不建立单独 SN 产品。审核后原规划 CI 保持不变，身份立即刷新；planned 状态不自动改为 verified。
- Schema 26：manufacturer-aware external_ref 排他规则与候选决策约束。同制造商/设备类别 SN 跨 provider 不得归属两个 CI；不同制造商允许相同 SN。更正保留有效/获知历史，直接数据库写入不能绕过约束。固定 Revision 的旧 NULL manufacturer 行哈希保持兼容。生成 Go/TS 契约及 SQL 类型。
- 定向 Asset360、AssetIdentityEnrichment 集成及两条真实浏览器业务链通过；空库迁移 1–26、前端构建、生成漂移通过。没有重跑整个 GPU 模型。用户未提交设计改动保留。
- 本阶段继续处理既有退役操作和 CMDB 固定版本读取缺口；不把未来 Kickoff Release/Fabric IP 策略/Provision 配置与真实消费者未开发等同于当前 CMDB 新增任务，也不宣称 CMDB 已整体完成。


### 2026-11-10 — 退役操作与固定型号/身份读取

- 已实现既有 POST /cmdb/assets/{assetId}/retire：权限、If-Match、幂等、原因、实际有效时间、变更事件/Outbox/AssetVersion 同事务。Schema 27 的 asset_retirement 保留不可改写的决策；不删除 CI、不修改事实层、不自动结束组件/连接/位置。未来时间不调度；有效时间不能早于资产创建。历史显示真实原因和有效时间。
- Asset360 共享 Sheet 提供原因输入、确认、版本冲突恢复；真实浏览器完成退役→历史→刷新→移动端。AssetRetirement 定向集成验证越权/幂等/过期版本/原因与时间/事件及证据不可改写，空库迁移 1–27 通过。
- 新增固定 Revision 的 /model-revisions 和 /external-refs 编制读取。型号返回原修订规格、预期模板与来源，排除可变目录生命周期 state；别名读取原成员引用，后续更正不影响原返回内容。沿用当前范围授权和游标、原 snapshot hash；不是 published Release 执行消费者入口。PinnedCatalog 定向集成通过。
- Go/TypeScript 实际生成、漂移检查、Go vet、前端构建和目标 ESLint 已通过。部署 keel-v2-dev-backend/schema 27，readiness 四项 available，5174 保持原访问方式。上轮被对话打断时仅剩文档/提交收尾；后台构建与测试已完成，没有等待中的开发任务。
- 尚未整体完成：完整消费者分区投影、必要批量交互与最终性能验收仍需推进；真实 published Release/三消费者集成依赖后续模块。Fabric 的 IP 分配策略按用户要求等待 Fabric，不在本轮扩建。


### 2026-11-10 — 资产清单批量操作闭环

- 完成设计要求的批量退役与设置项目归属，复用现有 AssetBatchEdit Sheet/逐项结果/失败项重读；选中资产只读展示，不把生命周期与项目归属当作普通字段编辑。支持项目/部署真实名称选择、权限禁用、原因/说明、确认、部分失败、保留输入、只重试失败项和移动端布局。
- 新增 POST /cmdb/assets/retire/bulk 与 /project-assignments/bulk（1–200 项，逐项资产 revision）。复用单项 applyRetirement/applyAssignment 与批量事务管线：全量授权、固定顺序锁、单项 savepoint、事件/Outbox/幂等回执。目的项目/部署在重放前也检查；只有成功关联消耗创建者待关联权限。保留既有身份、事实层和历史，不自动转移或覆盖关联。无新 schema，仍为 27。
- 定向 BulkRetirement/AssetWorkbench/BulkAssignment 集成通过；两条浏览器链分别覆盖部分成功→版本冲突→重读失败项→重试成功，原因保留、真实归属/退役状态及 390px 布局。Go/TS 生成与漂移、TS/生产构建、目标 ESLint/Go vet 通过；保留原 TanStack Compiler/bundle 提示。
- 已部署 keel-v2-dev-backend，readiness available。用户将重点收口到“支持 Kickoff 开发”的五页必要交互与性能验收；后续不继续扩建消费者业务或提前做 Fabric IP 策略。当前正在隔离测试库建立合成规模数据，性能尚未验收，不能宣称完成。


### 2026-11-10 — Kickoff 开发准备：五页交互与性能收口

- 总览、资产清单、资产 360、型号目录、关系与位置真实浏览器验收通过：导航、URL 刷新恢复、空结果、失败重试、390px 布局。批量编辑/型号绑定/归属/退役及冲突重试见此前验收记录。
- 修复实测连接池饥饿：事务内权限查询复用 DBTX，360/批量请求内复用权限集合，目标资产及目的范围仍逐项校验，不跨请求缓存。MaxConns=1 下 360、批量更新、租户型号创建通过。
- 资产列表使用资产根授权；搜索一次解析匹配资产，时间排序使用原生时间索引，保留游标协议。Schema 28 增加名称 trigram/组件身份索引；根资产非组件身份时跳过必为空的祖先递归，真实组件循环和时态规则保持。无 API 字段变更。
- 性能结果：docs/CMDB-PERFORMANCE-BASELINE.json；复现脚本 scripts/performance/cmdb.py、cmdb-write.py。共享 4 CPU/约 16 GB 开发机，1 万/5 万服务器，每台 8 GPU、2 端口、2 接口，5/20/50 并发六类读取无错误。5 万/50 并发 P95：清单 3.52s、总览近期列表 1.63s、搜索 0.61s、完整 360 0.63s、关系 2.92s、型号 0.15s。不同规模缓存/负载差异明显，不能推断规模越大越快。
- 真实批量更新 9600 项全部成功，版本/审计/Outbox 保留；5/20/50 并发约 263/318/281 项每秒，50 并发每批 64 项 P95 12.08s。高并发仍有排队延迟；这是测量基线，不宣称满足尚未定义的生产 SLO。大规模布线/位置/历史变更及同资产竞争写入未覆盖。
- 最终空库 goose 1–28、QueryHotPaths/Asset360BoundedPool/BulkAssignment/BulkRetirement/AssetWorkbench/PinnedCatalog 定向集成、Go vet、目标 ESLint、Python 编译、diff 检查通过；未重复生成不变的 OpenAPI，未重跑全 GPU 模型。已部署 keel-v2-dev-backend/schema 28；8082 readiness 四项 available，前端仍为 5174。
- 当前范围可转入 Kickoff 接入开发，不等于 P0–P6 全部验收。完整 published Release 消费投影及真实 Topology/Fabric/Provision 联调留在消费者实施；Fabric IP 分配继续等待 Fabric 设计。

### 2026-11-10 — 04-cmdb 设计差距审查

- 应用户要求按当前工作区设计与 ea2ecfc 实现做静态 review，结果：`docs/CMDB-DESIGN-IMPLEMENTATION-GAPS.md`。记录 11 项实现 gap、5 项延期/依赖、2 项证据不足和2项文档范围问题；逐项含来源、代码证据、影响、最小动作和阻塞边界。
- 修正交付表述：具备开始 Kickoff 接入开发的基础，不等于 Phase 3/主 P0–P6 全退出。三消费者 CMDB 投影仍是 CMDB 自身待实现职责，不能全推给后续模块；IPAM 策略依用户要求延期。
- OpenAPI 102 operation 对照 CMDB 注册匹配86、未注册16（资产关系1、消费者投影3、延期 IPAM12），不是完成百分比。五页工程摘要列/高级筛选/类型适用区、批量规划创建与规则结果仍有缺口。
- 本轮只新增审查记录和此交接条目，无业务/API/schema 修改，无重复生成或测试；既有用户未提交设计变更保留。


### 2026-11-10 — Kickoff 接入前置：批量规划、规则结果、工程快照与资产工作台

- 新增 POST /cmdb/assets/validate、/bulk-create：显式授权 Project/Deployment，Tenant 取会话；1–200 项，稳定 item_id/planned_asset_key，复用单资产规划规则；预检与持锁提交共用判断。COPY staging + 集合插入 CI/Asset/创建者待关联/AssetVersion/事件/Outbox，回执同事务；合法项保留、非法项逐项返回，重放重新授权；同项目规划键跨批次不重复建 CI。不自动关联项目，不接受 AI 自报已核实身份或伪装 source。当前仍接受经授权人工规划来源；可信 Kickoff producer enrollment 待所属模块接入。
- 返回版本化规划创建规则结果（item/rule/field/status/severity/evidence/blocks_scenario）；这是规划创建校验，不是完整场景 readiness/所有 CMDB 规则引擎。已有型号/位置等领域规则仍保持原专用结果。
- 实现既有 GET /cmdb/assets/{assetId}/relationships，复用 CI 关系领域查询并检查 Asset 身份。新增 GET /cmdb/revisions/{revisionId}/engineering，支持 components/realizations/slots/interfaces/ports/placements/cables/connections/relationships/expected_components；配合已有 assets/model-revisions/external-refs 固定读取供工程编制。只查 manifest 引用的 typed history；分页固定 revision/hash/section/limit，后续更正不混入。relationships 当前聚合已捕获的 component_of、PCIe/NVLink、connected_to、mounted_at，不冒称覆盖所有未来关系。
- Schema 29：revision_member 保存组件快照展示名并纳入新捕获的内容哈希；历史无展示名的组件分区返回 SNAPSHOT_SECTION_UNAVAILABLE，不用当前名称伪造历史，也不改写旧快照。原有快照入口不受影响。
- 资产清单新增型号/配置、SN 与独立核实状态、登记/预期组件数、带事实层的 Rack/U；摘要只补当前页一次集合查询。型号/生命周期/事实/机柜筛选与 URL 恢复、固定身份列；非服务器类型硬件区开放。型号选择复用现有目录组件，unknown 不冒充零或已验收。
- 定向 PlanningBatch/PinnedEngineering/PinnedCMDBRevision 通过：部分成功、200 项 COPY、幂等、跨批次去重、越权、事务 Outbox、组件改名/端口更正后固定读取、分页绑定。真实浏览器通过新增列、空结果、筛选刷新、Switch 硬件、390px。Go vet、实际 Go/TS 生成与漂移、生产构建、目标 ESLint 通过（既有 TanStack/compiler 与 bundle 提示保留）。空库迁移 1–29 通过。
- 当前页摘要变更后的定向 1k/5、20、50 并发列表实测无错误，P95 0.27/0.54/1.37s；详见 docs/CMDB-KICKOFF-PREPARATION-PERFORMANCE.json。不把前一版本 10k/50k 指标当本次新查询已重新测过，不重复全量压力测试。
- **尚未全部关闭 review gap**：G01 的三正式 Release 绑定消费者投影仍未实现；当前工程编制 endpoint 不是它的替代品。Release 权威查询服务尚未开发，不允许绕过发布验证或静默 latest。G08 仅关闭规划创建规则结果部分，未做全领域规则结果统一；G04/G05 部分补齐；IPAM 按用户要求延期。此状态必须继续保留，不宣称全部影响 Kickoff 发布的缺口已完成。

### 2026-11-10 — Kickoff 实施顺序与闭环依赖计划

- 按用户要求阅读当前 05-kickoff 设计、Schema、全局 Phase 4/运行依赖/设计体系及共享消费契约，保存 `docs/KICKOFF-DEVELOPMENT-IMPLEMENTATION-PLAN.md`。本轮仅计划，无业务/API/schema 修改，无部署及重复测试。
- 八步：可执行契约 → 文件与确定性候选 → Knowledge Sources/Pack/可选 Skill → 聚合审核与 CMDB commit → Topology 与公共 Release → Fabric 输入（待策略确认）→ Provisioning 目标继承 → 集中验收部署。每步记录前置、后端/前端、恢复及退出条件，附设计文档覆盖与跨模块关联表。
- 确认 kickoff.yaml 仍为空 paths，既有 worker 仅为基础；规划首步补齐可生成契约，不把 Markdown 当已实现 API。CMDB 三个正式消费者投影与对应 Release 同步完成，固定工程编制读取不能替代正式消费查询。
- 保留用户边界：不启用外部 AI；IP 分配等 Fabric 定制确认后开发；Greenfield 不做旧迁移回切；不提前做 Topology 五视图/执行产品。确定性可用、当前代码交付、完整 Phase 4 外部依赖验收分开记录。
- 下一步如获开发指令，从计划步骤 1 接步骤 2 开始，不重审整个 CMDB。

### 2026-11-10 — Kickoff 第 1 步可执行契约基线

- 用户“phase1”按刚确认的 Kickoff 八步计划解释为步骤 1，不重做平台 Login/Admin Phase 1。本轮完成契约与服务边界，未进入步骤 2 业务实现。
- `contracts/openapi/kickoff.yaml` 从空 paths 补齐为 49 个操作、73 个 authored Schema，并接入根 OpenAPI。覆盖多文件/ImportJob/chunk/candidate/evidence、聚合审核、Mapping Revision、三个场景 draft/readiness、不可变 Release/freshness/Receipt 查询、Admin Knowledge Sources/Pack。全部操作明确认证、既有权限和写入 CSRF/幂等；分页及条件输入结构可执行校验。
- 审核决定与正式 chunk commit 分开；202 仅代表受理。发布请求固定 readiness/scenario/CMDB/IPAM 引用，由服务端生成 hash 和封存；直接引用既有共享 Release Schema，没有重写 CMDB 契约。资产/型号/接口写入继续归 CMDB；Fabric 分配策略保持延期。
- `internal/kickoff/ports` 定义事务参与型规划接口、发布前 CMDB Revision 接口、发布后 Release 核查接口、可信消费者 Receipt/重试接口；这些接口在后续步骤实现，没有假成功实现。Receipt 不提供普通浏览器写入口，消费模块身份由服务端装配绑定。CMDB 三个正式投影仍按步骤 5–7 接入，不能宣称已实现。
- Skill persisted/model output 继续共用设计 Schema；补充按 source_kind 要求对应证据 ID，禁止模型权威 UUID/locator。Knowledge Pack 可为空的说明对齐无需知识包任务；厂商事实仍必须引用已批准包。实际 evidence 归属/存在性和动态领域子 Schema 校验在步骤 3 Runner 实现，协议测试不冒充运行时校验。
- 新增 Go Kickoff 生成客户端、bundle，扩展生成与漂移脚本；根 TS 类型/Go HTTP 类型真实生成。新枚举显式命名避免污染其他模块，readiness 服务仅适配生成器的 ReadinessStatusReady 常量名，HTTP wire 行为不变。
- 验证：40 个载荷正反例、全部 bundled Schema 编译、操作/权限/root 引用/分页/CSRF/幂等检查、真实生成 Go 客户端 HTTP 编解码通过；现有 readiness 定向测试、全 Go 包编译（不重复业务测试）、目标 Go vet、前端 tsc 通过。生成漂移及 OpenAPI lint 检查通过，既有共享契约/根 OIDC lint 提示保留。数据库无修改，不运行无关迁移/压力/浏览器测试，不部署未实现业务端点。
- 更新原 API 规范 §12、实施计划状态与本记录。所有 operation 标注 contract_only，未注册业务路由；知识来源服务未上线、外部 AI 未启用。下一步：步骤 2 的上传→扫描→确定性解析→证据/候选→任务恢复及真实前端。

### 2026-11-10 — Kickoff 第 2 步：资料导入与确定性候选

- 当前阶段为 Kickoff 八步计划的步骤 2。新增 `/kickoff` 总览任务摘要和 `/kickoff/imports` 工作台：共享 AppShell/tokens/shadcn、响应式双语、多文件上传、近期任务、后台轮询、例外优先候选、原始证据 Sheet、项目映射复用、取消/失败恢复。权限来自服务端 engineering-context，而非仅租户 Session 权限。
- 新增迁移 `00030_kickoff_ingestion.sql`：SourceDocument、ImportJob、ImportFile、StageRun、Section、ChunkRun、Mapping Profile/Revision、Evidence、Candidate、CommandReceipt。范围由后端校验；文件 S3 key 不接受浏览器任意指定。阶段/候选不是正式 CMDB 事实。
- 复用既有 MinIO、加密凭证、pgx/COPY、有限 PostgreSQL worker；真实 ClamAV INSTREAM 在解析前阻断感染/不可用文件。解析器 Excelize 2.10.1、Go CSV/JSON、yaml.v3 3.0.1、开发镜像固定 Poppler 25.04.0-r0。CSV UTF-8、JSON/YAML 对象数组、文本 PDF；没有 OCR 或外部 AI。
- 每 200 行事务保存候选/证据，最多 10 个 chunk 后让出 worker，从文件/行检查点恢复。文件 hash、项目 revision、Mapping/Schema/规则版本固定；取消和租约失效受锁保护，终止 worker 回写真实失败。重复文件复用原任务；显式 reprocess 创建新任务；重新映射保留历史候选和证据。
- 契约新增 sections GET、mapping POST，Import 增补真实 StageRun 与 project_revision；Go/TS/sqlc 生成文件同步。其他 review/Skill/scenario/release 操作仍 contract_only。正式身份匹配、CMDB 写入/审核、Knowledge Pack、SkillRunner、场景和 Release 未冒充完成。
- 定向验证：隔离空库迁移至 30；真实 PostgreSQL/MinIO/ClamAV 上传→解析→映射复用→重处理→取消恢复；2,001 行/11 chunks 的让出恢复且无重复；EICAR 测试文件隔离且零候选；既有 worker 租约/抢占/重试测试；XLSX/CSV/JSON/YAML 原值与定位、容器内真实 Poppler 文本/空 PDF；OpenAPI 响应 Schema 校验。Playwright 1440px/390px 真实 API 上传、证据、映射、刷新恢复与中英切换通过。
- 工程检查：前端 lint/TS/build 和全 Go 编译；已有 CMDB TanStack 编译器警告与前端包体提示保留，不在本步骤重构。仅清理本轮隔离测试库与临时对象，未动开发业务数据。
- 已部署到 `keel-v2-dev-backend` / 现有前端 5174，增加 `keel-v2-dev-clamav`。保留用户原有未提交设计文档。
- 当前边界：重试以未完成文件解析为单位，内部复用成功 chunk；`failed_chunk_ids` 的正式提交选择属于步骤 4。未识别/复杂 PDF 结构保留原始证据等待人工或步骤 3，不声称自动理解完成。
- 下一步：步骤 3——官方知识来源上传/扫描/人工批准、不可变 Knowledge Pack 与受约束 Go SkillRunner；继续保持外部 AI 关闭，先做协议与降级路径。

### 2026-11-10 — Kickoff 第 3 步：知识来源与受约束语义增强（外部 AI 关闭）

- 新增 Admin AI 现有路由的知识来源 Tab：双语/响应式共享组件，上传、扫描、真实原文分页、审核/拒绝/撤回、新修订、Pack 构建/回归结果/激活。浏览器实际验证 1440px 与 390px 上传→扫描→预览→审核；修复后台扫描完成后的原文缓存刷新。导入页明确显示 AI 禁用/不可用，不阻断人工映射。
- `00031_kickoff_knowledge.sql` 增加平台来源/文本块/不可变 Pack/激活指针/幂等命令、Skill 调用版本记录，以及模型结构化输出能力模式。复用有限 PostgreSQL worker，真实全局任务使用 null tenant/project；无伪造项目。原文存 MinIO，扫描先于解析，批量 COPY，失败/租约/权限撤回正确落状态。来源替代保留旧 Pack 可读；撤回停止检索并清除受影响的激活版本。
- API 的 Knowledge 操作改为 implemented；补充原文元数据、前置修订和回归结果。预览严格绑定 source_id/source_revision_id。Go/TS/sqlc 已生成并检查漂移。新导入固定 active Pack，旧任务不漂移。其他正式审核/场景/发布仍 contract_only。
- Go SkillRunner：代码拥有的版本化 prompt、动态封闭字段 Schema、最多 32 个/24KB 证据切片、凭据脱敏、最多一次 Schema 修复、项目/知识证据归属验证、服务端 ID/版本/locator 注入。初始适配器处理不确定资产文档 section，错误或不可用保留确定性结果；型号适用范围不明确时保持人工处理，不混入不相关代际知识。仅 staging/needs_input，正式 Resolver/Validator/CMDB 提交属于步骤 4。
- 补齐此前缺少的 OpenAI-compatible text Gateway：真实 SecretStore/授权/当前能力版本/允许租户/数据政策/上下文与输出限制、按 tenant/provider 并发及 import token 预算预留、有限 fallback、JSON Schema 校验、纯元数据 usage；拒绝模型工具调用/截断输出，禁用时零请求。能力测试只用合成文本，支持 JSON mode 或本地校验的 JSON text。**当前 server composition 仍明确关闭外部 AI**，未读取生产模型密钥或调用任何外部模型。
- NVIDIA 下载：`docs/knowledge/nvidia-source-manifest.json` + `var/knowledge-sources/nvidia/`（原文不进 Git）。11 份有效 PDF，共 166,513,024 bytes，含 B300/B200、H100/H200、GB200/GB300、SN5000/SN5610、ConnectX-7、Quantum-2/3、MIG、H100 机房设计、H200 SXM/NVL。另 1 份 LinkX PDF 实际为废弃通知，明确排除。全部下载原文经过 ClamAV；保留官方 URL/解析 URL/hash/版本证据/适用范围/许可。没有把网页链接清单冒充已批准知识。
- 资料状态必须准确：原文已在工作目录下载、扫描，**尚未上传开发环境 Admin 库、尚未批准/激活**。提供显式下载校验与经过正常认证的批量上传/扫描脚本；不伪造管理员会话或人工审批。未知版本保持未确认；旧版/预发布资料保持真实适用范围。当前 DCGM HTML 未冒充 PDF 或已覆盖来源。
- 验证：隔离空库迁移到 31；现有导入关键路径含禁用 Skill，知识来源/实际扫描/检索/替代版本/错误 revision/撤回及未知回归集失败通过；Runner 非法 JSON/字段/关系/跨项目或伪造证据/凭据脱敏/超时/一次修复测试通过；Gateway 本地 HTTP 协议、实际数据库授权/政策/旧能力版本/预算/使用量及 synthetic capability fallback 通过。前端 TS/build、目标 lint（保留原有 React Hook Form/TanStack 警告）、全 Go 编译、生成漂移检查通过。协议测试用本地模拟 Provider，绝不代表真实模型质量通过。
- 保留用户全部原有未提交设计改动。剩余门禁：真实 Provider/模型/Task Routing 配置及对应管理入口、实际 capability acceptance、官方资料上传人工审核及代表性文档质量评估。当前 Provider 页面仍是原有连接配置，不宣称模型/路由管理已开放。下一项可继续步骤 4 确定性聚合核查→CMDB；外部 AI 和 Fabric 分配边界保持关闭。
- 收尾修复：Markdown 批量分块时复制每块的章节定位值，避免复用可变指针导致所有块显示最后一章。新增两章节真实扫描/提取/游标分页断言通过；不改变契约或数据库。后端最终部署包含此修复。

### 2026-11-11 — Kickoff 第 4 步：审核、依赖提交与 CMDB 正式事实

- 交付范围是 `docs/KICKOFF-DEVELOPMENT-IMPLEMENTATION-PLAN.md` 步骤 4，不是整个平台 Phase 4。外部 AI 仍关闭；不进入场景 readiness/Release、Fabric 分配和 Provision 执行。
- 导入页复用共享组件实现问题分组、证据/旧新值抽屉、明确身份选择、带证据字段修正、共同型号批量选择、确认/驳回、依赖组入库预览、失败组重试和 CMDB 结果链接。批量选择型号是一次候选修正，不等同批准或发布型号。新增型号仍进入既有 CMDB Catalog Candidate → Validation → Review → Publication，不另造型号产品。
- 领域接口复用 CMDB 原有身份、项目关联、型号绑定、预期结构、规划端口/接口、P2P 和落位规则；抽出原事务内实现，HTTP 行为和授权保留。Kickoff 由服务端注入可信来源及 source revision/decision/evidence，不能通过 HTTP 自报 manual 或跳过权限。SN 仅提出 manufacturer/category 范围内 candidate 身份，不升级 verified，不允许覆盖/合并不同身份。
- 首次正式提交在同一受理事务捕获不可变 CMDB baseline，后续提交/重试固定该 ID；每个对象仍复核已审核 revision。模型绑定生成 expected component/slot/port；BOM 不产生 observed physical component，实际组件登记保留 CMDB Observation/Reconciliation 权威路径。未经审核的模板、未知型号、歧义、同一导入重复规划身份明确阻断，不以默认值补齐。
- 规划落位支持新增、移动、关闭；连接支持新增、精确旧端点对关闭，改线需明确审核旧关系移除和新关系新增。相同端口规格可复用；不同规格不能静默覆盖。observed 关系不能被 Kickoff 计划移除。IP/配置/供电等后续场景资料保留证据，不假装已形成正式事实。
- 新迁移 `00032_kickoff_review.sql`：候选解析/差异/选择/结果、review_revision、不可改写 review_decision/ChangeSet、chunk commit 状态、回执响应；worker 终止正确回写可恢复状态。资产/项目关联/型号/关系、来源、审核消费、ChangeSet、Outbox/checkpoint 共用事务；成功组保留，失败组回滚，重新映射不得覆盖已提交记录，defer 不被后台自动批准。
- 新增 OpenAPI `POST /kickoff/reviews/bulk-resolve-model`，实现原定 bulk-confirm/reject、resolve、commit、failed_chunk_ids 重试；新增候选 diff/choices、review_revision、chunk commit read models。Go/TS/sqlc 生成、编译与漂移检查通过。CMDB API 路由/消费者 DTO 未变。
- 验证：空库从 0 到 32；真实 PostgreSQL 域测试覆盖回滚、来源/关联、SN candidate 与冲突、过期 revision、端口/P2P/落位重叠、移动/关闭；审核集成测试在 ChangeSet 处注入故障验证事实/事件/审核消费原子回滚，然后重试/幂等回放；混合来源分为资产 → 两端口 → P2P 三个依赖组闭环；baseline 可读取、审核记录与 ChangeSet 不可改写。Playwright 1440/390 真实 API 完成证据查看→批量确认→入库→CMDB，非截图代替验收。
- 本步骤不声称完成全规模容量基准：10k/100k 级性能、完整多场景 Release 消费和真实外部 AI 评估仍按原计划步骤 8/对应场景门禁验收。保留已有 TanStack React Compiler 提示和前端大 chunk 构建提示，不借此重构全站。
- 部署：现有 `keel-v2-dev-backend` 启动迁移至 32；前端继续 5174。用户原有未提交设计文件保持原样。本次只提交 P4 相关代码、契约、迁移、定向测试和交接记录，不 push。
- 下一步：步骤 5，Topology 准备 + 公共 readiness/不可变 Release/固定 Revision 消费及 receipt；不提前实现 Fabric 分配策略。

### 2026-11-11 — AI Provider 最小 Responses 协议补充

- Provider 新增 `openai_responses`（保留 Chat Completions 默认），共享 Select 可选择、编辑回显；修复保存逻辑遗漏 protocol 的问题。OpenAPI 和 Go/TS 生成文件同步，无数据库 schema 变更。
- Gateway/合成能力测试按所选协议调用 `/responses`，使用 instructions/input、text.format、max_output_tokens 和 store=false；读取 message/output_text 和 usage，拒绝 incomplete/refusal/tool output，继续复用本地 JSON Schema 校验。协议参考 OpenAI 官方 Responses create 文档：https://developers.openai.com/api/reference/resources/responses/methods/create 。
- 已有 models/test 契约入口接入 TestModel，仅发送合成 JSON；核查 model/provider 归属及管理权限。provider 的 enable/test 和模型/路由管理仍是原有未开放范围，未伪称已完成。Kickoff 总开关从硬编码 false 改为 `KEEL_AI_ENABLED=true` 显式开启，Compose 默认 false，现有租户授权和 Provider policy 门禁保留。
- 当前开发库检查：0 个 Provider、0 个模型、0 条租户 AI Policy，5 个 Kickoff task profile 均未绑定模型。因此不能声称真实厂商 API 或实际 Kickoff 文档测试已通过；需提供实际 endpoint/key/model，再配置模型路由/租户授权并明确启用测试。未自动创建凭据或对外发送项目资料。
- 验证：两协议单元测试、真实隔离 PostgreSQL + SecretStore + 合成 HTTP Gateway 的路由/用量/权限/能力降级测试通过；前端 TS、定向 lint、OpenAPI lint 通过（既有 React Compiler/OIDC redirect 提示保留）。修改部署现有 keel-v2-dev。隔离测试数据库和临时 UI 测试身份清理，不改用户已有设计/上传资料。

### 2026-11-11 — AI Provider 创建页保存前测试连接

- 新增创建页“测试连接”按钮，使用当前地址/Key/协议，无须先保存；显示 pending、成功和具体认证/连接错误，编辑输入后清除旧结果。删除 AI 表单的“连接信息”标题、协议说明及推迟开发说明，OIDC 表单保持原样。
- OpenAPI 新增 `POST /api/v1/admin/ai/providers/test`，复用管理权限/CSRF/出站客户端，通过 `/models` 验证连接和认证；不写数据库、不保存 Key、不发送工程资料、不触发推理。Models 不可用明确报错，不宣称模型能力测试通过。Go/TS 契约生成，无数据库 schema 变更。
- 定向服务测试覆盖两种协议、正常/认证失败/端点错误；前端 TS、lint 和生成漂移检查通过。部署现有 keel-v2-dev，保留所有用户未提交文件。

### 2026-11-11 — Provider 连接错误详情展示修复

- 共享 API Client 保留后端 message；Admin 对没有已知翻译映射的错误展示实际 message，避免统一替换为“操作未完成，请重试”。已有已知错误翻译保持使用。
- 连接测试返回上游 HTTP 状态与 JSON error.message/message，网络失败返回实际 DNS/超时/连接原因；无 JSON 详情用 HTTP 状态文本，不展示任意 HTML；完整 API Key 脱敏，限制错误长度。新增无效地址专属错误。
- 定向 Go 测试验证上游错误详情与 Key 脱敏；前端 TS 检查及浏览器合成 HTTP 401 错误展示验证。无 API/schema 变更，部署现有环境。

### 2026-11-11 — Provider 模型配置缺口闭环

- 创建页增加模型 API 标识、请求上下文预算和输出上限；ProviderWrite 增补可选 initial_model，仅创建时使用，在现有事务中写 Provider + 首个 Model，避免保存两步造成半成品。编辑旧 Provider 不重建模型。
- 同一详情页提供模型列表/新增/编辑、真实合成 JSON 能力测试、测试后启用/停用，以及按既定 Kickoff task profile 绑定主模型；复用既有 Model/TaskProfile API 与 RBAC，不新建模型实体/路由产品。请求预算是配置值，不声称探测出模型实际最大容量。
- 实现原定 GET/POST/PATCH ai/models、GET/PUT ai/task-profiles；游标分页、If-Match、审计、模型归属约束。模型名/预算变更作废旧测试；启用和任务绑定核查当前 Provider revision 的测试结果。模型测试按已配置输出上限预算（最多 2048 tokens）及 Provider timeout（最多 30 秒），不再固定 64 tokens；HTTP 失败保留脱敏上游错误。
- Go/TS/OpenAPI 生成与漂移、定向 lint/TS 通过。隔离 PostgreSQL + 真实 SecretStore + 合成 Responses HTTP 测试覆盖原子创建→能力测试→启用→任务绑定、配置失效和过期写入；两协议 Gateway 隔离测试通过。实际浏览器验证创建 Provider+模型、详情回显、编辑、模型测试入口及 390px 无溢出。浏览器只配置合成地址/Key，未向外部服务发送资料；临时配置/身份已清理，审计保持不可改写。
- 无数据库 schema 变更；部署现有 keel-v2-dev，保留用户原有设计和上传资料。外部 AI 总开关仍默认 false，Provider 数据政策/租户授权门禁保持：模型测试及任务配置完成不等同于项目资料已获外发授权，也未宣称真实厂商模型/真实工程文档效果验收完成。

### 2026-11-11 — Provider 创建表单对齐

- 删除“模型配置”分栏标题，模型字段使用与连接字段相同的无标题容器，消除 240px 左侧偏移；协议选择框改为全宽，与输入框对齐。仅两处 JSX 调整，未改业务/API，未重复运行测试。

### 2026-11-11 — AI 任务解绑与地址规范化

- “当前主模型”旁增加“取消使用”，使用既有 TaskProfileWrite 将 primary_model_id 设为 null，保留 fallback/预算/数据类别；服务端仍核查权限与 If-Match。该动作只解除当前任务主模型绑定，不删除或停用模型。
- 基础地址和完整 /chat/completions、/responses、/models 地址统一提取 base 后按所选协议生成请求路径；保存、连接测试和实际推理共用处理，历史完整地址也能直接使用。不改变用户所选协议，不改已有数据/Key。
- 定向测试覆盖基础地址、完整地址与尾斜杠，以及两种协议和 /models 实际请求路径；前端 TS 检查。无 API/schema 变更，部署现有环境。

### 2026-11-11 — Topology 五工作区 Mock 展示与补录数据框架

- 用户调整顺序：先将 Topology 五工作区的专业表现与数据需求做实，再回接 Kickoff 通用识别、型号复用与差额补录；明确允许 Mock。当前交付是隔离展示预览，不宣称正式后端/Release/时态消费已实现。
- 路由 `/topology` 及 `/topology/{global,fabric,cabling,trace,racks}` 已接入现有 5174、Sidebar 分组、共享 Shell/tokens/shadcn/TanStack/i18next。XYFlow 12.12.1 按既定选型启用并 lazy-load，未引入其他图引擎或组件库。
- 一份明确标为 synthetic 的 8 柜/42 设备/81 连接样例（含一条缺端）支撑全部视图：Pod Cluster + Rack×Leaf 矩阵、角色 Flow + 精确束成员/双端对照、Connection Matrix/BioFabric/编号端口/清单、端口→线缆→端口物理追踪、Rack Gallery/空间示意/双面/剖面。来源和 Mock 标识持续可见；使用 illustrative 型号，不伪造 B300/SN5610 厂商参数。
- 操作包括 URL 范围/选择恢复、搜索、分页、精确对象证据/端口映射、跨视图追踪与机柜定位、Mock JSON 导出，以及独立 localStorage 的半 U 展示草稿/撤销/恢复。全部呈现操作不写 CMDB；缺端保留；无 FIB 明确 UNSUPPORTED；未知深度不伪造尺寸；无监控不显示健康/功耗。
- **重要用户纠正**：三个生命周期是工程交付驱动，不是 UI 任意切换。Kickoff 发布形成 Planning；Fabric 实施观测形成 Network Implementation；Provision 发现结果形成 Installed。五视图随交付富化，保留 planned/expected 与 observed/verified 及双时态；当前只显示规划样例及等待模块交付，不提供任意 stage 切换。规划/实装对照提供证据，不替代独立 Acceptance。
- 数据记录 `docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md` 包含五视图字段/Canonical DTO/查询/补录对应、生命周期版本和双时态约束、现有 Geometry/Placement/TP 复用、明确契约缺口、当前交付与待办。Mock 的端口引用不是正式 typed TP wire DTO。后续先补五类 OpenAPI/固定版本生产 Adapter、授权/Receipt/阶段快照，再接 Kickoff；不得将本轮前端 model.ts 当正式 API 已冻结。
- 验证：两项领域不变量测试通过（精确成员/缺端/稳定引用；U 并集/半 U/越界）；TS + production build 通过。定向 lint 无错误，既有 TanStack React Compiler 类提示保留。真实浏览器验证五页、成员/双端对照、Escape、端口映射、GPU 预期覆盖、无效 ID、缺端停止、机柜草稿、英文、1920/1440/1280/390 布线无整页溢出；最后检查无 pageerror。截图在 `/tmp/keel-topology/`。早次检查与依赖安装/HMR 并行出现瞬态导入错误，安装稳定后复核通过，不把失败轮次算通过。
- 性能只记录小规模本地导航观察和 lazy chunk（约234kB/gzip73kB）；未完成生产大规模查询/渲染 SLO。正式查询、真实 Release 消费、来源链接、完整 patch-through、精确素材/高级机柜分解/可选3D、实装比较与规模验收仍待后续。未改变 API/schema、已有业务逻辑或用户工程数据，未对外发送 test.xlsx。

### 2026-11-11 — 机柜视图细化与型号供电参数展示

- 按用户更新的 rack-visualization.md 定向优化机柜，不广泛 review。抽出原 Elevation 渲染，增加柜体/导轨层次、正/背视、背面可点击登记端口、聚焦/分解/隐藏侧板；未知深度保留示意，所有展示操作不写事实。
- 用户要求补充机柜电力配置：新增型号与供电区域，使用既有 ModelSpecification/InfrastructureProfile 字段展示柜高/安装宽度/承重/型号功率及预期 PDU 相数、电压、插座、VA/W额定参数；不将缺实时监控误当作应隐藏静态配置。当前是 Mock 配置示例，未读取/改写用户 CMDB 型号，实际供电连接/负载/项目预算未知，A/B 命名不证明冗余。
- 数据要求与后续 CMDB 型号/供电关系消费映射补充至 docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md。生产 PowerConnection 消费 DTO 缺口明确保留。
- TypeScript/目标 lint、定向浏览器交互通过；修复新增六视图工具栏在390px横向溢出，改为局部滚动。截图 /tmp/keel-topology/rack-refined-*.png。未修改 API/schema、生命周期或实际工程事实。现有5174热更新生效，保留用户设计文件改动。

## 2026-11-11 — Topology GPU 实施信息展示收口，进入固定 Revision 读取

- 用户强调 RoCE/万级端接只是举例。本轮按五种工程任务优化，不增加样例数量、不把 Topology 做成 Fabric 配置或 Acceptance。
- Global：设备目录 12 项/页可完整翻页；精确名称/身份定位，模糊多结果不自动选第一条。Fabric：显式过滤，A/B 存储顺序不影响聚合，零连接不造边，跨 Fabric/事实层/介质不混束；网络/追踪页区分物理端接与未接入的 QoS/队列、Rail/故障域、Provision 硬件证据。
- Cabling：默认 Rack×Leaf，可切 Server×Leaf/Leaf×Spine；矩阵成员索引+24行/16列窗口独立翻页，选格→精确成员；各页可进入缺端清单。分开 Connection/Cable/被引用 Port 计数。端接表同时保留事实/验证状态和双端机柜/U。
- Trace：明确同设备独立端接不是后续路径/备路，显示实际介质字段，支路区域局部滚动。Rack：补本柜端接清单和远端位置，预期 GPU 未知不当零；保留原型号额定配电/实际观测分离与本地草稿边界。
- 下一步已开始：新增 RevisionEvidence，在“数据依据”中使用既有生成客户端读取当前工程范围的固定 Revision manifest、资产、端口、端接（25条/页）。缓存绑定用户/租户/项目/部署/上下文版本/Revision/hash/section/cursor，支持取消；显示 valid_at/known_at/hash，不 fallback latest/Mock。**这是工程准备读取，不是 published Release 消费，也未把真实数据混入样例画布。**
- 无 API、schema、数据库或业务规则变更；`contracts/openapi/topology.yaml` 仍 paths:{}。尚需正式五类服务端聚合/查询 DTO、真实画布 Adapter、Release/Receipt、现场观测对照和规模 SLO。不要将当前演示或小范围读取标为生产 Topology 完成。
- 定向验证：3项领域测试通过（身份/缺端、U区间、A/B反转和机柜聚合精确成员）；TS+Vite build 通过（Topology chunk ~251.54kB/gzip77.76kB）；目标 lint 无错误，既有 TanStack Compiler warning/main chunk size warning仍在。
- 真实浏览器五视图：默认机柜矩阵下钻、缺端清单、证据边界、目录翻页、追踪独立连接语义、机柜远端和390px无整页溢出通过。新增真实读取另用临时空库+当前 Go 服务验证 manifest hash、assets/ports/connections 空页、版本404无latest/Mock回退；隔离服务/库/临时状态文件已清理。只验证了当前入口，未宣称非空大规模分页/后端投影性能通过。两次临时脚本断言使用了错误文案，纠正为现有中文标签后通过，并非产品回归。
- 数据框架与后续缺口继续记录 `docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md`，包括 NVIDIA 官方 QoS资料依据、端口/队列/观测权威边界。不修改用户原有未提交 spec/上传文件。

## 2026-11-11 — Topology 消费数据依据 v1.0（当前任务收口，文档-only）

- 用户要求先夯实完整展示数据契约，产出可迭代开发材料，不影响CMDB已冻结关键模型。本轮只修改本记录与 `docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md`，不继续实现接口、生成代码或执行SQL/数据库/业务回归。
- 在原数据需求文件中建立v1.0主文，原展示记录保留为历史附录。包括55组带稳定编号的字段需求；准确canonical schema/字段映射；必需/条件/可选等级；E已有字段/P待投影/G契约缺口/F未来生产者与项目数据状态分开；五类查询；最小Release/固定Revision同步前置；三个交付阶段；补录格式；12项GAP和14项后续验收条件。
- 明确复用机柜/交换机/GPU型号Revision、额定配电、模板、typed TP、时态、GPU/MIG作用域与Realization。未知/0U/full-depth/半端记录等呈现需求不得放宽正式Placement、Connection、身份或字段权威。QoS/MTU等已有CmdbSourceBackedNetworkFact类别应复用，不误判为完全缺字段；详细结构/来源/投影缺口单独登记。
- 此前未提交 topology.yaml、根OpenAPI引用和生成文件仅为未完成草稿，本轮不改、不提交、不视为冻结成果。后续继续开发以用户指令及本文v1.0为依据，不能直接把草稿当完成契约。
- 本轮只核对文档中canonical schema名称、稳定需求编号、来源链接及diff whitespace；未查询项目数据，未报告虚构覆盖率，也未重新验证CMDB。后续先按GAP落实消费者及最小发布读取链，再集中验证Topology；之后才处理test.xlsx和Kickoff通用识别/差额补录。


## 2026-11-11 — Topology 固定 Revision 查询基础（非五视图完整交付）

- 按用户“按现在规划推进”实施 Topology 真实消费查询，未扩展 Kickoff 通用识别/补录页面，未改冻结 CMDB 模型、约束或迁移。
- 新增五个 `/api/v1/topology` operation 与 CMDB 所有者内的只读实现：固定资产/绑定型号节点，非零连接矩阵，精确成员，物理邻接追踪，机柜型号/落位/U占用。复用现有权限/游标/Revision 成员；模型模板仅在分页后展开，避免全项目型号 JSON 先展开再分页。
- 支持项目/部署范围、planned/observed事实读取、历史名称和provenance；可空Cable不造线缆。未知角色不猜，无法分类的矩阵连接有排除计数。逻辑追踪明确422，缺正式Release读取服务明确503。生成Go/TS/root bundle已更新，原健康检查枚举保持兼容。
- **没有完成最小 Release 链**：只建立所有者回调校验边界（未装配）及可复用的固定Revision读取入口；正式发布/readiness/ReadPublished/ConsumerReceipt仍待实现。不得把此接口基础当作正式Planning可用。
- **没有完成全部 Q1–Q5 或五视图真实接入**：Q1当前只有节点页、Q2没有独立轴窗口/无连接轴，完整层级/聚合、角色来源、供电依赖、画布Adapter及性能验收仍开放。前端仍为原明确标识Mock及独立RevisionEvidence。数据依据§12已按operation记录实现/限制，GAP01/02未关闭。
- 定向集成验证只运行 `TestCMDBPendingAssignmentAndIdentityConstraints/(PinnedEngineering|RackPlacementLifecycle)`，随机隔离库迁移/清理；矩阵精确成员/反向追踪/历史不变/权限/过滤绑定/分页/52U型号与全柜U占用通过。Go命令入口和httpapi编译、前端TypeScript检查通过；OpenAPI lint零错误（引用原CMDB条件schema的14个warning未修改）。未运行全库一致性验证，也未宣称浏览器或大规模SLO通过。
- 下一步：按数据依据完成最小正式Release读取与查询剩余投影，再贯通五工作区；P5只处理消费者实际缺数和经过登记的最小领域补充，不重做识别。


## 2026-11-11 — Topology 五工作区真实API接入与P5补录输出

- 用户要求快速完成展示消费，不再反复一致性验证。`/topology`五工作区默认切换到`LiveWorkspace`；通过既有生成客户端查询固定Revision，复用原Graphs/Cabling/Trace/Racks及共享组件，不回退Mock。新增`LiveMatrix`与`live-data`适配器，未改CMDB冻结模型/API/schema/迁移。
- 全局按真实落位分组，未知层级/角色保留；矩阵使用服务端总量/排除/精确成员，支持局部行列窗口与继续载入；登记端口独立分页；追踪明确选择真实连接；机柜读取型号几何/占用并集与额定配置，未知几何不默认52U。渲染key与Cable CI分离，Connection没有Cable也能下钻。局部机柜草稿按Revision隔离。
- 版本入口支持明确Revision/Release及有权限用户显式捕获当前CMDB版本；未发布状态始终显示“工程准备”。正式Release所有者读取/发布与Receipt尚未完成，不能宣称正式Planning交付；仍需在P5发布闭环落实。
- 增加“导出补录需求”：固定版本、项目、partial覆盖、资产/连接稳定身份、型号/落位/角色/几何缺数和来源；供Kickoff P5按真实消费者需要补齐。数据库只读确认：当前开发库资产实例0，项目123关联0；不要拿型号目录或样例冒充项目资产，不擅自导入测试资料。
- TypeScript、Vite build、目标lint通过（既有TanStack警告与主包size提示保留）。一次集中实际浏览器验收五视图/矩阵成员/物理追踪/未知几何/需求导出/390px；隔离测试库+实际Go API，三QA资产两端口一连接，无Mock响应；库/临时服务已清理。初次夹具过期If-Match 412经修正夹具后通过，未放宽领域规则。不再重复全库/GPU模型验证。
- 当前5174热更新已生效，`keel-v2-dev-backend`已重启加载此前查询实现，readyz200。截图仅在/tmp/keel-live-*.png；不要求用户审核截图。用户原有spec未提交变更和test.xlsx未覆盖。
- 仍有边界：完整位置层级及独立矩阵轴服务端投影、完整供电关系、正式Release/Receipt、真实规模SLO和未来Fabric/Provision交付未宣称完成；详见数据依据§12.1。下一步围绕真实test.xlsx开展Kickoff识别→型号复用→P5差额补录→固定事实/正式发布，而非继续扩张通用识别架构。

## 2026-11-11 — Kickoff Skill v2：对象存储切片与候选映射（当前只做 Skill）

- 用户再次明确本轮集中重写 Skill，不开发 P5/Release/Topology、不做聊天 Agent、不逐行调用模型。共同依据为本轮指定的 ingestion、Engineering Skill/Definition/Invocation/Knowledge、Canonical、Scenario、API、extraction schema、performance/acceptance、AI Gateway、全局设计与平台上下文文件，已阅读。
- 替换 `skill_pipeline.go` 的随机 UUID 排序取24个单元格、设备专用提取。解析分块保存到 S3/MinIO；`kickoff.parsed_artifact` 只存 chunk/object key/hash/size/parser revision。Runner读取首/中/尾分块中的完整代表行，保留列、公式、隐藏状态、locator和已有server-issued evidence ID，不把抽样结果冒充全量实体提取。
- Skill Definition 改为代码内嵌 `skill/definition.md`，版本 engineering-skill-v2/engineering-evidence-v2。Go `EngineeringSkillRunner` 组织闭合Schema、来源/任务上下文、敏感值处理、Gateway调用和候选校验；厂商任务仍要求固定批准Knowledge Pack，复用现有Search，不引入框架/工具调用/网络抓取。项目列映射本身不强制厂商知识。
- `SuggestMapping` 返回现有extraction envelope中的field_mapping候选，再转换为typed `KickoffMappingSuggestion`；只持久化section.mapping_suggestion及invocation，不插入可提交的资产候选。前端必要接入尚未做，生成API已能读取建议；现有映射确认API可保存并应用对应fields。未把这一点宣称完整UI闭环。
- 正式工程事实仍走已有 Mapping → deterministic normalize → bulk identity/relation resolver → validator/review → CMDB Domain Service。新增明确 `_ignore`（只忽略事实提取，原证据保留）、成对设备/端口列合成endpoint引用；缺一端保持待处理。字段/单位不确定不得补猜。重映射清除旧建议，保留历史候选/证据。
- 合同只增加KickoffMappingSuggestion与section可空建议，未改变冻结CMDB/extraction envelope。Go/TS/root+Kickoff bundle已生成。迁移为 `00033_kickoff_skill_documents.sql`。先前未应用的P5迁移草稿保留为 `00033_kickoff_topology_delivery.sql.pending`，不提交、不执行；未来恢复P5时必须重新编号。ports/Topology readiness草稿保持未提交，未新增P5操作。
- 验证：Runner schema/evidence/secret/disabled/repair边界、映射候选及paired-endpoint测试通过；XLSX/CSV source locator测试通过；隔离PostgreSQL+实际MinIO+ClamAV的TestIngestionLifecycle通过（测试替身只替代模型，包含对象切片→映射建议→人工确认API→重解析、历史、2001行checkpoint恢复）；测试对象和隔离库已清理。Go server build、前端TypeScript通过。没有外部模型调用，没有上传test.xlsx，没有全CMDB一致性回归。
- 限制必须保留：XLSX解析器当前仍以每Sheet首个非空行作为初始表头；任意多区域/多层表头结构识别和跨文件歧义任务的专用调用适配尚未闭环，不能称为所有复杂工程资料已可自动识别。这里交付的是重写后的文档映射核心，不是完整Kickoff P1–P5或全部Skill任务验收。后续继续在Skill内补结构识别/任务适配，再用获授权的真实模型做识别验证；不要跳回P5或扩张消费者。
- 外部AI运行开关和Tenant AI Policy未擅自打开。用户此前“开发完Skill再验证”的要求仍适用：未实现能力不以更多测试代替；真实Provider识别准确率没有验收结论。

## 2026-11-11 — Skill v2.1：区域解释与歧义审核接入

- 按用户“直接完成Skill”继续，未推进P5/Release/Topology。补齐上一记录所列的结构解释执行路径：source_region冻结源文件、Sheet、表头行区间、数据行区间和列区间；支持多层表头、上下分区与横向并列表。模型提出区域候选，用户可在原映射Sheet确认/修正；Go按坐标重解析，表头不产生资产，区域外资料仍保留后续解释。没有把首个非空行继续当作唯一不可修改的表头。
- 原映射页直接带出模型建议、normalizer/unit/enum、区域和警告；保留人工路径与明确忽略列。仍是原导入流程，不增加Agent聊天页。模型只产生候选，确认映射不等于确认资产或提交CMDB。
- 在确定性Resolver之后按16条有歧义候选组成受限上下文，跨源证据必须来自当前Import且经过服务端授权；推荐只允许既有授权候选ID。型号变体任务要求固定批准Knowledge Pack并做适用范围检索；缺包/无证据继续人工审核。明确规则失败不自动调用模型。建议单独存储并在原审核详情展示，不修改target/model绑定、规则结果、审核状态或CMDB；人工修正后清除过期建议。
- 已完成代际检查，等待下一组AI解释时不反复重跑全量身份/关系Resolver。区域按连续批次输出，避免横向表交错造成逐行数据库事务；继续200行COPY/checkpoint。源产物、证据、候选、正式事实保持分层。
- 契约：新增KickoffSourceRegion及mapping create/revision/read/suggestion中的可选source_region；Candidate可空semantic_suggestion；生成Go/TS/root+Kickoff契约。迁移00034增加mapping_revision.source_region、candidate.semantic_suggestion、import_job.resolved_generation；未修改CMDB冻结模型。
- 验证完成：区域多表头/横向双表/重复范围、Runner来源边界、映射候选与端接测试；隔离PostgreSQL/真实MinIO/ClamAV导入测试；Go编译与TS检查；实际浏览器经原页面确认CSV区域→保存映射→重解析，两设备正确、表头排除。临时测试库、S3对象、临时服务和测试工具清理。截图/tmp/keel-skill2-region.png。浏览器夹具曾缺本机对象存储信任配置与正确代理Host，修正夹具后通过，没有放宽产品规则。
- 当前完成的是XLSX/CSV领域Skill执行与人工确认闭环，不宣称“任何未知文件100%自动识别”。歧义/未知单位/缺知识仍按设计留待人工；现场能力与兼容性不靠模型常识补齐。真实Provider识别准确率尚未验收，没有向外部Provider发送test.xlsx，没有擅自打开Tenant AI Policy。下一步为获授权后的真实文件识别效果验收，不重新设计Skill或提前扩展P5。

## 2026-11-11 — Engineering Skill v3：整表语义、批量提取与候选连接图（已实测）

- 用户明确纠正：不能把识别能力限制成固定字段白名单；不得新增 XLSX 解析器。新流程：已有结构/区域产物 → 整体工程语义计划 → 完整字段/关系候选 → Go 批量提取 → 跨表别名、连接邻域和型号匹配 → 真正的歧义/缺口。继续复用 Excelize/CSV、MinIO 解析产物、Go Runner、AI Gateway、现有 Resolver/CMDB Domain Service；没有 Agent 框架、模型工具调用或新消费者模块。
- `skill/engineering.go`、新版 `definition.md` 与 `skill_pipeline.go` 按区域解释完整表格，模型输出仍使用 extraction-candidate envelope。语义路径不是 CMDB 写入字段白名单；模块/线缆/芯数/标签/施工/位置等信息保存在候选 attributes.engineering 与逐单元格 evidence。未知单位不删除原值，源分组行不创建空连接，左右并列表分别提取；物料数量不生成设备实例。
- `engineering_extract.go` 从现有对象存储 JSON 产物按批执行计划；`engineering_graph.go` 关联显式别名、构建候选连接邻域、合并同类分析组并提出角色/用途候选。模型可理解 Leaf/Spine/OOB/管理/存储交换及 GPU/管理/存储服务器，不把管理口连到 OOB 等同于服务器主用途。角色为带证据的推断，不能当作 installed/verified、无损配置或兼容性结论。缺失设备类别可由角色建议补为候选，再经过原领域规则。
- API：新增可选 `KickoffSection.metadata.engineering_plan`（类型 KickoffEngineeringPlan）、`KickoffImport.engineering_summary`，生成 Go/TS/主契约与 Kickoff bundle。候选公开 envelope 保持不变，扩展属性/角色含义回填现有 API/Skill 规范。没有修改冻结 CMDB 模型/API。迁移 00035 保留显式重试历史，00036 保存分阶段工程 checkpoint；派生连接图放对象存储。Gateway 不再把原始 UTF-8 字节数当 token 数，预算为估算并由实际 usage 对账。
- 前端只补现有审核流程：连接/物料记录有可读标题；工程字段渐进展开；两端角色与用途、理由明确标为候选；识别完成与正式入库待关联分开显示；原文证据不再因 normalized_value 为 null 而错误显示 null。没有新建聊天页/复杂管理产品。
- **真实验收**：项目 123（74645092-d80c-4715-9f3b-43f10a237019），用户配置的 Provider test，原 docs/test.xlsx。导入 `01a1c997-c15a-7511-9b59-6806bc0b4b6f`，继续保留全部文件/旧失败/映射/候选/证据/模型用量；未新建重复测试导入。V3 共 19 次实际模型调用（8 次整表理解、11 次角色分组），8 个 Sheet、44 个角色组全部成功，Skill 失败项 0。142,684 个工程字段值；7,154 条端接候选、967 条设备候选、32 条物料汇总；34 条分组上下文正确排除；候选图 971 节点/7,154 连接。数据量是本文件验收结果，不是硬编码产品规模/表头/Sheet 流程。
- 已看到实际角色结果包括 GPU compute server、CPU management/control server、PA/PB spine、CPU/GPU/storage leaf、SSD/HDD/power OOB 管理等。44 组均有结果。**没有正式 CMDB 写入/Release 发布；committed=0。** 当前型号匹配数 0：例如 NVIDIA SN5610 目录 revision 仍为 candidate，不能冒充 published；其他型号/Revision 尚需发布或选择。967 条型号关联、7,154 条正式端点关联、32 条汇总消费者承接属于后续工程准备，不应再解释为表头未识别。
- 检查：针对性 Go 单元/编译（区域/缺身份仍保留型号/模块标签及未知长度/并列物料、Runner、Gateway）、Go 契约生成编译、TypeScript、目标 ESLint。真实浏览器实际 API 打开导入→候选→工程字段与角色→原始证据（示例 Sheet3!B738 MMS1X00-NS400），无页面错误。未反复全库检查/GPU 关系验证；未模拟数万条数据。当前 5174 热更新，后端 keel-v2-dev 已加载。
- 测试使用的临时 Provider/路由/租户策略/项目启用状态按原快照恢复；测试记录保留。后续外部调用仍需启用原有 Provider、任务路由与租户策略，不能把一次项目文件授权扩大为全平台永久外发。临时凭证未提交。
- 下一步：围绕已识别工程候选完成型号发布/复用、对象与端点关联及 Topology 差额补录。不要再把第一步退回四列白名单映射，不要把物料汇总与分组行当资产实例，不要把角色推断自动写为正式事实。用户已有 spec 改动与原 P5 草稿仍独立保留。

### 2026-11-11 — Kickoff 例外优先的导入体验

- 用户任务：优化已完成 Kickoff 前端，解决全部资料混在导入页、映射/消歧难理解、8,000 多条正常来源被误呈现为逐行核查的问题。
- 实现文件：Workspace.tsx 拆为摘要/结果/处理来源/入库四个任务 Tab；新增 ImportOutcome.tsx 聚合问题与型号组；Review.tsx 区分依赖、参考、真实例外，保留批量操作，来源改写和逐字段证据按需展开。默认不请求完整候选列表，进入结果再分页读取。映射与全量重新处理移到来源页。
- 后端 review_triage.go 为当前候选提供统一读取分类，queries.go 与 service.go 返回分类、实时统计、按来源型号归组与服务端筛选。检查全部 rule_results，避免后一个依赖覆盖之前冲突；material_summary 未解释的额外列保留为参考，不要求当资产审核。没有修改 approval/commit 门禁，也没有自动接受或写入候选。
- 实际根因修正：engineering_extract.go 的并排区域共享已解释列集合，避免邻表字段误报 unmapped；import_relations.go 把身份多义/同端口与正式端点缺失区分为 CONNECTION_ENDPOINT_AMBIGUOUS。冻结 CMDB 模型/数据库结构未修改，无迁移。
- API：kickoff.yaml 增加可选 review_summary、review_lane、subject_label 和候选 review_lane 查询参数。重新生成并编译 Go、TS 与两个 bundle；旧 issue_type 分组筛选继续兼容。review_summary 实时，engineering_summary 为历史识别快照，不以读取分类宣称 Release ready。
- 项目 123 原导入 `01a1c997-c15a-7511-9b59-6806bc0b4b6f` 实际呈现：967 设备/13 型号组、7,154 端接关联依赖、32 物料参考；不再全部显示人工工程核查。此结果没有证明尚未建立的正式端点唯一性，也没有宣称已发布型号匹配成功。原候选、证据、review_state 均保留，没有重跑 AI/重新上传/正式提交。
- 验证：Kickoff/CMDB Go 测试；专门 PostgreSQL 只读样例验证完整端接/缺端/自连/身份冲突/前置来源告警/物料参考与真实来源冲突分类；并排物料区域回归；TypeScript、前端构建、目标 ESLint（仅已有 TanStack 编译器 warning）。实际浏览器访问现有 API：摘要、分组下钻、Sheet3!B738 原文证据、来源映射默认折叠、入库入口、390px 移动端，无页面异常或横向溢出。没有重复全库/GPU 模型验证。
- 部署：keel-v2-dev-backend 已重启加载，5174 前端热更新。临时只读浏览器会话在验收后删除；Provider、租户 AI 策略、项目归档状态未变动。
- 边界与下一步：本次完成展示与读取分类闭环，不等于完成型号发布/正式设备端口建立/P5 补录入库。依赖解除后的确定性解析与正式提交应沿已有领域服务推进，不能重新要求逐条抄表、不能用“无单列例外”代替工程 Ready。用户已有设计修改与 P5 草稿继续保留。

### 2026-11-11 — 型号复用与工程关联刷新

- 接续前一 UX 闭环，补齐“型号/设备/端口在 CMDB 更新后如何继续”的真实操作，未扩展 AI 识别或 Release 工作流。
- 新增 `POST /kickoff/imports/{importId}/reconcile`，OpenAPI-first、生成 Go/TS/root/Kickoff bundle。`reconcile.go` 按 200 条刷新未决定候选，通过原 CMDB Imports 领域端口重算型号、身份和关系；检查项目权限、review_revision、幂等回执及游标范围。保留已批准/驳回/延期/提交记录，不解析源文件、不调用模型、不正式写 CMDB。没有 schema/migration 改动。
- `RefreshAssociations.tsx` 提供一次发起、实际进度、逐批继续与失败恢复入口，接入摘要；原正式提交后的 `finishCommit → resolveImport` 已经重算下游关系，本次直接复用。
- `ModelConfigurationPicker.tsx` 复用 CMDB Models/Variants/Published Revisions 接口，按当前设备类型显示目录与可选配置。`Review.tsx` 批量与单条关联不再被旧 choices 为空卡住；用户明确选择已发布 exact revision，显示配置名称/版本，空结果引导目录审核发布。没有擅自发布目录型号、猜测规格、生成端口或改变正式写入门禁。
- 验证：隔离 PostgreSQL 的 TestReviewCommitTransaction（实际 CMDB 服务）增加刷新/同键重放/陈旧版本/已批准不变验证，并继续完成提交故障回滚→重试→固定基线→实际资产。真实浏览器连接同一隔离 Go API，点击刷新、进入结果、选择设备、打开批量型号目录，确认只显示服务器型号（DGX B200/B300/H200），无页面异常；随后继续提交测试通过，隔离库已删除。无外部 AI 调用，项目123原候选与归档状态未改动。
- Go Kickoff/client/httpapi、TypeScript、前端构建；仅已有 TanStack 编译器 warning。部署继续使用 keel-v2-dev-backend/5174。相关约束补回既有 Kickoff API/UX 文档。
- 下一步仍是按真实来源完成型号审核发布/复用、资产与正式端点建立及 P5 差额补录；本次提供可用的继续入口，没有宣称967设备/7154连接已经正式入库，未变更冻结 CMDB 模型或用户原 P5 草稿。

### 2026-11-11 — 按用户收窄范围完成型号组关联

- 用户明确收窄：只处理识别型号与现有目录关联、目录缺失时核验入库，随后直接进入 P5 补录；此前列出的端口/机柜候选派生等不再作为新增前置任务。
- ModelGroupBinding 读取同来源型号整组候选，预览实际数量与样例，一次选择已发布配置，复用原 bulk-resolve-model 按200条应用，保留分批成功进度与同键重试。324台组无需逐页选择。权限和型号类型仍由现有服务检查。
- ModelConfigurationPicker 按来源型号搜索；缺失时携带名称/类型打开现有 Tenant Catalog 创建页面。Catalog/CatalogForms 仅增加预填，复用原配置、核验和发布流程，不猜规格、不自动发布。CMDB LookupImports 增加已知制造商前缀的等价匹配（SN5610 / NVIDIA SN5610），仍仅返回授权范围已发布配置，多结果保持原选择流程。
- 验证：TypeScript、目标lint（既有表单编译器warning）、CMDB Go测试。真实项目123页面整组加载324设备，缺失型号跳转后正确预填mm-GPU及服务器类型，无浏览器异常；未向正式项目提交型号或设备，未调用AI。临时会话清理；5174热更新/当前容器后端加载。
- 无API/数据库schema变化。下一项直接实施P5 Topology差额补录，按已有消费者数据依据计算缺项，不再增加新的“前置工程”。用户原未提交设计和P5草稿保持独立。

### 2026-11-11 — Kickoff 菜单与路由分层（仅前端）

- 按用户要求保留各页面功能和详情展现：开局页为引导与下一步；资料导入只负责上传；识别工作区独立展示唯一任务列表及完整识别详情。消除开局/上传重复的最近导入清单。
- App.tsx 增加 `/kickoff/results` 与 `/kickoff/results/:importId`；Workspace.tsx 复用全部原上传、任务列表和详情组件。旧查询链接replace兼容，上传/重处理转新详情，返回到工作区列表。详情view存URL，刷新与前后退恢复原标签，原证据、关联、型号、映射、审核和提交均保留。
- 不改后端、API契约、数据库、权限或其他模块。用户原设计改动保持独立；导航说明补回现有Kickoff UX规范。
- 验证：TypeScript、目标ESLint；真实浏览器检查开局/上传无重复列表、工作区任务列表、旧链接跳转、原记录证据操作、详情刷新/后退恢复、390px无横向溢出。临时只读验证会话验收后清理。

### 2026-11-11 — P5 Topology 场景准备启动

- 新增 /kickoff/scenarios：实际场景草稿、视图范围、固定版本准备检查、分组缺口及复用CMDB批量型号关联/资产/落位入口。既有导入与识别页面保留。
- topology_scenario.go 接入6个既有operation；00037仅存Kickoff场景版本/检查/结果，不修改CMDB冻结模型。topology_preparation_rules.go 在CMDB领域内检查精确Revision中的型号、落位、机柜几何、端口与角色未知。SN/MAC不作为规划门槛。
- 隔离数据库+真实CMDB服务验证：已审核资产提交→场景草稿→固定Revision→型号/落位/端口缺口；过期版本409、幂等重放、准备分页通过。浏览器实际点击计算并展示3组缺口，390px无溢出、无页面异常。测试库清理。Go针对性测试、TypeScript、目标lint通过。5174热更新，后端重启加载00037。
- P5尚未完成：当前是准备检查，不能当完整发布门禁。导入暂存/型号继承与五视图需求全面差额归并、内嵌批量补录、不可变Release/stale/Receipt及test.xlsx最终消费仍待完成。无缺项不代表全Topology已就绪。继续同一P5主线，不增加前置阶段。
- 用户原ports、旧readiness和00033 pending草稿保持独立，未覆盖或提交。

### 2026-11-11 — P5 差额计算与内嵌补录工作台

- 固定版本缺项对照当前项目已明确绑定CI的识别资料和型号模板，保存source/template/missing/conflict/contract_unavailable状态、需求条目/影响视图、来源候选版本及证据。Scenario显示待采用设备与端接数量，不把识别候选当正式事实。
- 新增TopologyPreparationContexts、topology_gap_context/source_ports：只从唯一显式名称/别名保留端口名，不猜类型、支持速率、组件和分拆模式。规则v2，不重新解析文件或调用AI。
- TopologyGapTask内嵌复用型号、落位和端口组件，带入来源U位及型号高度。整组采用已知落位，仅补未明确的安装面；整组端口采用名称，精确根模板复用规格，未知类型显式选择、支持速率缺失保持未知。复用现有CMDB命令，逐项幂等，保留成功与失败，不宣称跨HTTP整体原子。
- 共享组件仅新增可选props，原CMDB页面默认行为保留。冲突值不自动采用，规划端口不升级observed，型号按同来源/类型处理。修正固定版本进入Topology的URL参数。
- 只扩展Kickoff可选上下文/统计契约，Go/TS/bundle生成，无新迁移或冻结CMDB模型变化；用户原ports/readiness/pending草稿保留。
- 验证：Go；隔离PostgreSQL+真实CMDB的提交至P5检查，确认已有落位/端口不被列为重填、eth0证据、幂等与过期版本；浏览器验证U12/2U/source-rack-01预填、eth0采用清单，390px无溢出或页面错误。测试库清理。TypeScript/lint/build通过。未在用户项目执行整组写入，未宣称test.xlsx全部正式入库。
- Release/Receipt与正式全项目五视图交付另行收口；角色写入等未开放能力明确显示，不通过自由JSON绕过契约。准备规则不能当完整发布门禁。

### 2026-11-11 — 识别结果全选与筛选澄清

- 结果表增加全选已加载、全选当前筛选结果、取消选择。全筛选按同一分类/分组/审核状态游标读取，跨页选择不增加表格DOM；排除已入库、已忽略和被替代记录。筛选改变通过组件key清空选择，防止带到其他分组。
- 修正全部记录与待判断同时高亮、可批量审阅高亮不正确、分组与旧审核状态隐式叠加的问题。空筛选结果不再写成尚无解析记录。
- 沿用现有批量接口，按200条分批，显示完整选择数量和处理进度，确认框只展开30条样例。失败保留进度；关闭部分完成操作时从选择中移除已成功项。仅前端修改，无后端/API/schema变化。
- 验证：TypeScript、目标lint（原TanStack warning）；真实项目123只读浏览器，当前加载50条→按mm-GPU型号组全选324条→取消→改变筛选清空选择；390px无溢出/页面异常。未对用户数据执行批量确认或驳回。临时验证会话删除。

### 2026-11-11 — 修复识别结果全选/确认链路与批量性能

- 根因：旧全选下载完整候选（实测200条约6.18MB，包含证据/语义产物）；混选任一needs_input会禁用整个预览；后端批量确认对每条单独执行整套关联解析。上一轮仅324条选择验证未覆盖完整8153条及实际确认，此次补齐。
- 新增只读 `/kickoff/imports/{importId}/candidate-selection` OpenAPI：轻量身份/版本/状态/显示字段，复用候选相同AND筛选和服务端权限；游标每页至多1000，正式写入仍每批200、expected_revision及幂等键。Go/TS契约代码已生成。无数据库迁移，无CMDB冻结模型变更。
- Review与ModelGroupBinding使用轻量选择；全选显示进度、允许取消，切换范围卸载会终止读取。审核操作冻结选择快照，混合状态可预览，仅提交suggested；其余保留并提供型号/关联处理入口。已批准不再重复选入。后端批量读取锁定候选、整批解析一次，保留预览变化/版本/原子事务门禁。
- 验证：真实项目123完整8153条仅约3.06MB；最终浏览器9次轻量请求，约5.14秒，全选过程0次完整候选请求。已加载预览、全量预览、mm-GPU筛选324、切换清空、依赖入口及390px检查通过。项目123仍有8153条needs_input，本次未批准/写入其候选，不将缺少正式关联伪装成就绪。
- 独立测试库真实浏览器完成选择→确认→正式入库。完整TestReviewCommitTransaction通过（分页/筛选一致、批量审核、幂等重放、过期版本、提交回滚与后续依赖等原测试）；Go编译/针对性测试、TS及目标lint通过（原TanStack compiler warning）。开发后端已重启，5174前端已更新。测试库及临时会话清理。新增tests/kickoff-selection.spec.ts保留可复跑验收。
- 后续仍按P5既有主线推进；需要在识别摘要处理真实型号/端点关联，不以放宽确认状态替代领域准备。

### 2026-11-11 — 型号非阻断富化与持久采用任务

- 用户明确纠正：型号匹配是增强能力，不是设备采用门禁。resolver自动关联唯一可读已发布Revision；未匹配/多配置只保留来源型号及MODEL_CATALOG_NOTICE，不再把普通设备置needs_input。显式错误配置与真实身份/关系异常仍不能伪造事实。Topology准备中的型号缺失改为提示，不把型号作为独立阻断项。
- 增加CMDB领域内ImportModelTemplates，按不同Revision批量读取已有强类型配置。candidate.model_enrichment保存规格、组件/槽位/接口/端口模板及来源，Expected状态，保留原始资料不覆盖。候选详情复用现有Catalog展示；正式入库复用已有型号绑定/预期结构生成。无型号的设备仍可正式入库。
- 00038增加持久review_task/item与候选富化快照。OpenAPI增加创建/列表/执行任务，Go/TS生成同步。全选在PostgreSQL冻结ID/版本，现有import Worker按200条事务准备/采用，保存进度并可重启继续；不新增调度器/Agent、不调用AI、不依赖页面存活。
- ReviewTasks在识别详情各标签上持续显示任务。全选/所选预览创建后台准备任务，准备完成后一次确认采用；页面离开不取消任务，返回可见进度和结果。其余关系依赖和参考记录保留。正式提交仍使用原commit命令。高级手工型号/驳回入口保留。
- 修正上一轮误改的CommitPanel chunks查询limit=1000：该接口上限仍为200，错误参数会造成可提交组取不到、按钮禁用。本轮恢复200。
- 已部署开发后端迁移38，5174前端热更新。Go构建、TS/目标lint通过（原TanStack warning）；只做一次集中浏览器闭环：未知型号设备后台全选准备→切页返回→后台采用→切页返回→正式CMDB入库。定位并修复上述分页参数后从已有采用结果继续完成提交，未重跑全面测试。独立测试库清理，真实项目候选未被自动采用。
- 真实123项目当前仍是archived，既有项目层规则拒绝正式写入（PROJECT_ARCHIVED）；未擅自改动项目生命周期。使用该项目实际采用前需恢复项目状态。原有用户未提交设计/代码及pending草稿保留。
- 下一步继续P5真实来源关联与场景差额补录，不再把型号库覆盖率列为采用前置条件。

### 2026-11-11 — 项目归档恢复

- 修复project.save将归档状态恢复一律拦截的问题。复用既有PATCH /projects/{project_id}、project.update权限和If-Match版本；恢复到正常状态时清空archived_at，项目内工程操作恢复可写。
- 项目详情增加“恢复项目”按钮及中英文文案，复用缓存刷新；API行为说明和生成契约同步，无新接口或数据库迁移。
- 聚焦项目生命周期测试通过，包含归档只读→恢复active→旧版本冲突→恢复后创建部署；TS通过。真实浏览器点击恢复，项目123已恢复active、archived_at为空、正常控件恢复。临时会话清理。后端及5174已更新。

### 2026-11-11 — 账号/项目工作空间路由

- 按用户指令，登录默认/projects，项目概览保留/projects/:projectId；CMDB/Kickoff/Topology工程路由加项目前缀。routing.tsx复用React Router，把现有功能链接/导航接到项目URL；多数页面仅替换导航import，未重写业务组件。旧无项目工程入口进入项目列表。
- 删除前台租户选择与租户导航；内部tenant表、ID、权限和历史数据保留。项目列表按账号的授权项目成员关系查询，工程请求由项目解析内部tenant。
- API客户端从URL发送X-Project-ID及可选X-Deployment-ID；IAM验证项目访问后只绑定请求Principal，SessionEngineering优先使用此上下文，不写共享session。工程项目不匹配拒绝，CMDB工程授权与事实可见性收窄到当前项目；共享型号目录仍沿用目录权限。后台任务原project保持固定。OpenAPI根契约记录共享请求上下文语义。
- React Query缓存和页面状态按项目隔离；工程导航与查询参数保留部署范围。工作空间切换改为跳转项目URL，取消前台/auth/engineering-context和tenant/switch调用。
- 验证：Go构建、TS、目标lint；项目生命周期针对性测试通过，含URL项目覆盖旧会话、无权项目拒绝、跨内部tenant解析、请求不修改原会话。真实浏览器检查项目内Kickoff详情直达/刷新、工程链接带项目前缀、CMDB路径和登录后项目入口。未运行全库一致性或GPU关系检查。
- 无数据库迁移。新增接受的请求上下文ADR并写入AGENTS约束。用户原未提交设计文件与pending实现保持独立。新部署后后续工程页面继续使用项目导航适配器，不恢复隐式会话切换。

### 2026-11-11 — Kickoff三场景入口与统一布局

- /projects/:projectId/kickoff/scenarios恢复为Topology/Fabric/Provision统一入口，Topology原工作台迁到其/topology子路径，功能/API不变。Fabric/Provision按真实阶段显示尚未开放，不新增业务或伪造状态。
- 新增KickoffLayout复用原Workspace的页头、1440px内容宽度、导航与标记。场景入口、Topology工作台及原开局/上传/识别页面共用，场景导航在子路径保持选中；Topology用轻量面包屑回入口。复用共享Card/Button/Badge，不增加侧栏层级。
- TS、目标ESLint通过；真实浏览器检查三场景入口、Topology子页点击/刷新/返回、原资料导入页和390px无溢出。仅前端路由/布局调整，无API/schema/数据库变更。现有UX权威规范同步，用户未提交内容保持独立。

### 2026-11-12 — 采用互斥、内联进度与统一任务记录

- 根因：同一导入可创建多个改写候选版本的选择快照，后续任务因版本被另一任务推进而跳过记录。创建/执行采用在原import行锁内检查互斥，范围包括preparing/ready/running/committing；相关手工审核/型号/关联刷新及旧手工提交同时受互斥保护。取消使用原run operation的cancel动作，采用一致的worker→import加锁顺序，避免取消与执行互等。
- 00039扩展committing/cancelled状态，保留历史并取消既有重叠旧选择。只有未失败/未取消的有效任务占用流程；不删除来源、候选、决定或已写入事实。
- 确认采用后复用从原commitWithInput提取的queueCommit事务，后台连续提交所选候选中满足既有组条件的分组，每次至多200组并续接。保留版本、CMDB授权、证据、原子组规则。committed由实际候选committed_at计算，区别于accepted；未满足真实依赖的分组保留，不声称全部入库。
- 前端三个标签：识别概览/工程数据/来源与修正。采用位置内联显示唯一当前流程、预览数量、确认/取消和进度；删除顶部任务堆叠及采用Dialog，入库不再强制切到来源标签。型号/忽略/重新匹配降为次要操作，摘要重复浏览/来源按钮移除。
- 新增项目内/kickoff/tasks统一查看处理阶段、采用历史、入库分组和真实失败信息，集合有游标加载更多；旧可提交或失败分组在日志页保留继续/重试入口。共用KickoffLayout与导航，无新全局视觉体系。
- OpenAPI更新原run动作、任务状态和真实committed计数，Go/TS生成同步。目标lint无错误（既有TanStack warning），TS与Go构建通过。一次集中浏览器闭环验证：重复请求409→取消→重新选择→一次确认→自动CMDB入库、无Dialog/顶部任务卡、任务记录保留取消历史、390px无溢出。隔离测试库已清理；未在用户真实123项目自动采用数据。初次空库迁移发现排序字段歧义已修正，迁移39随后通过。
- 真实项目既有重叠任务会在迁移时保留一个有效尝试，其余标记取消；如保留的是旧待确认选择，可在采用位置取消后重新选择。后续继续P5补录，不增加型号门禁。

### 2026-11-12 — 移除项目开局的租户选择前置

- 根因：原登录仅在恰好一个membership时设置tenant_id，admin关联6个内部归属时得到null；项目页的enabled与整页早退仍要求tenant_id，导致已隐藏的租户切换成为必经步骤。
- accountWorkspace统一解析已有内部默认归属，优先项目创建权限、已有负责项目，再稳定排序；新登录自动解析，旧null会话按请求恢复。请求中显式项目仍决定实际内部tenant，未新增成员/权限或改动项目归属。
- 项目列表改为账号登录即可加载，删除“先选租户”拦截及文案，项目选择器不再依赖tenant_id。已有空会话SessionEngineering读取兼容null，创建/开局不要求手选租户。无新API、Schema或数据库迁移。
- Go构建与针对性生命周期测试通过，覆盖多membership+null会话直接取得项目；TS通过。真实浏览器用admin六membership、临时null tenant/project会话验证项目列表→项目开局→资料导入，无租户选择提示。临时会话清理；后端及5174已更新。原用户设计变更保持独立。

### 2026-11-12 — 候选确认/采用冻结/CMDB入库三阶段

- 按用户纠正拆为三个明确动作：prepare只按范围确认候选并匹配；accept仅确认采用并保存快照，最终state=frozen；commit才明确发起CMDB写入。原“确认采用并入库”合并按钮撤除。概览与工程数据共用流程条和唯一当前主操作、原位进度；来源页/日志页不提供另一套采用提交按钮。
- 00040新增冻结时间/操作者、task_item.snapshot及不可覆写触发器；快照含候选版本、原确认决定、内容/解析/差异/目标版本、型号配置、源文件ID/校验和与证据关联。提交前检查冻结版本；frozen加入互斥范围。冻结只涉及Kickoff草稿数据，不伪造CMDB事实或Release。
- 已确认未入库记录不再被新选择直接排除，匹配时复用原结果/决定；新冻结批次保留原确认不重复批准。迁移把真实123项目967条旧accepted记录恢复为一个frozen批次并保存967份快照，失效旧选择保留取消历史；没有自动创建CMDB事实，真实committed仍为0，等待用户第三步提交。
- commit复用原分组服务，显式重试可选择pending/failed分组，自动续批只处理pending；尚未入库的已确认记录不再被标记整批成功。冻结人和实际提交人分别记录；每次显式提交尝试独立幂等键，避免重试永久重放旧尝试。已成功分组不会重复写入。
- OpenAPI原run新增commit动作、任务新增frozen状态及时间/操作者，Go/TS生成同步。DB迁移40在空库与开发库均已应用。
- 一次集中浏览器验证：确认候选/匹配→取消/重选→确认采用→GET验证frozen、accepted且committed_at=null→第三步提交→实际入库；无弹窗/顶部任务卡，任务历史及手机宽度通过。Go构建、TS/目标lint通过（原TanStack warning）；隔离测试库清理。没有重复GPU/全库一致性检查。
- 后续按用户在123项目点击“入库CMDB”推进，完成后现有解析服务刷新端接关联；真实缺少的端口/位置等继续P5补录。未擅自将7154条端接或32条参考资料伪造为正式事实。用户原未提交设计与pending代码保留。

### 2026-11-12 — 恢复独立型号匹配入口

- 根因：ImportOutcome把型号入口限定为dependency下的MODEL错误组；型号变为可选、候选已确认后，该错误组消失，导致入口被隐藏。
- 恢复“型号匹配与配置”及原目录/整组查看关联功能。review-queues新增可选group_by=source_model，仅做按设备类型/厂商/来源型号的独立只读分组，包含已确认设备；group_id可直接筛选已有轻量candidate-selection接口，不全量下载文件详情。无数据库迁移或业务写入规则变化。
- ModelGroupBinding继续复用原目录选择与批量关联命令，只关联未入库且未忽略的设备，数量显示与实际范围一致；冻结状态明确提示先取消冻结，已入库对象回CMDB修改。
- OpenAPI、Go/TS生成同步；TS/目标lint、Go构建通过。真实123项目独立分组返回13组967台，浏览器展开入口、打开mm-GPU组及已冻结提示/目录选择加载通过。仅只读验收，未取消冻结或修改型号数据。临时会话清理，5174和后端已更新。用户原设计/代码变更保持独立。

## 2026-11-12 — Kickoff adoption / Topology preparation repair

- Adoption now freezes complete evidenced source connection intent independently of existing CMDB endpoints. Explicit commit batch-resolves confirmed aliases to stable CI IDs, materializes planned ports, reuses known endpoints, and invokes canonical connection services. Missing external owners are separated into retained failed groups, preserving unrelated valid groups. Device model enrichment remains optional; unknown port capability is never fabricated.
- Schema 43 repairs old ready-task counters only; polling uses stored preparation counters rather than re-evaluating every historical batch.
- Schema 41 stores durable Topology preparation jobs; existing scoped worker performs membership, exact revision capture and calculation, with current/failure state in task history. Topology automatically opens the project preparation Revision. UI changes are functional wiring only; user explicitly postponed visual optimization.
- Schema 42 permits unknown technology only for incomplete planned connections; known compatibility, observed evidence, temporal occupancy, immutable CI/endpoints and provenance remain enforced. Unknown specifications appear as preparation warnings. See database contract addendum.
- Project 123: previous 967 devices remain committed. Existing 7,154 connections can now be adopted; source-only ISP-1/2/3/4 owners remain genuine scope gaps. No new AI recognition or provider calls. Actual 967-device background calculation completed after page navigation and saved fixed Revision. Production connection adoption/commit remains an explicit operator action.
- Focused integration verifies source freeze does not write CMDB, explicit commit creates planned endpoints/connection, idempotent replay, rejection of observed unknown connections, and durable preparation; Go/TS compilation and browser wiring checked.


## 2026-11-12 — Kickoff UI information hierarchy

- Replaced static overview entrances with a real latest-batch briefing, recognized device/connection statistics, next-action routing, recent sources and scenario handoff. Counts are explicitly batch-scoped; unavailable counts show unknown.
- Four primary navigation destinations; task history is a separate utility. Recognition outcome now separates result/exception content from a responsive adoption action rail. Existing three explicit operations, matching, filters, selection, evidence and background processing remain available.
- Scenario landing emphasizes implemented Topology and retains unavailable Fabric/Provision; Topology view-scope controls expose selection clearly. Advanced source mapping remains progressive disclosure. No backend/API/schema changes, new product functionality or prototype data.
- Focused TypeScript and ESLint passed. Real project 123 browser navigation covered overview, source upload, recognition outcome/data/source tabs, scenario hub, Topology preparation and task history; no page errors or horizontal overflow. Mobile overview/detail/preparation and English overview checked. No adoption/commit or AI actions executed. User changes to existing specifications preserved separately in index.


## 2026-11-12 — Restore and organize Kickoff task history

- Corrects the previous navigation change: Task history is restored as a primary Kickoff menu. Three URL-persisted categories separate source recognition, adoption/commit and scenario preparation. Contextual links open the relevant category directly.
- Replaced stacked cards and per-row navigation buttons with aligned expandable task rows and a source-batch selector. Retained live progress, failure details, stage attempts, adoption counters, processing/commit groups, cursor loading and exact-revision topology links inside task details. Existing import deep links remain valid.
- Frontend only; no API/schema or backend changes. Shared Radix tabs/select, existing tokens and project routing retained. Real-browser checks: all three categories, expanded records, reload persistence, active primary navigation, mobile overflow and English labels; no page errors. TypeScript/targeted ESLint checked. No data adoption, commit or AI action executed.

## 2026-11-12 — Fix transient missing project on tab changes

- Root cause: `useEngineering` keyed project context by the entire URL search string. Changing `view`, `type` or selected import discarded available context during the new query, and consumers mistook pending data for an unselected project. It was not a requirement to select a recognition batch first.
- Minimal fix: key context by tenant/project/`deployment_id` only. Real workspace/deployment changes remain isolated; UI-only query parameters no longer reset authorization context. No API/backend/schema changes.
- Focused real-browser reproduction with a delayed context response: before fix, changing the engineering-data tab issued one new context request and showed “先选择一个项目”; after fix, zero new context requests and no missing-project message, with the target tab selected. Targeted ESLint passed. No business mutations executed.

## 2026-11-12 — Topology calculation timeout repaired; import completeness audit takes priority

- Fixed repeated correlated scans of the full JSON port projection in CMDB preparation rules: aggregate typed port counts once by owner within the same immutable revision. Real 967-device SQL execution: 230.703 ms. No domain-rule/model changes. Preparation timeouts now persist a reason using a bounded logging context guarded by the current worker token.
- Existing stale pre-fix task exhausted its lease; a new project 123 task `01a1cdca-a856-7c0f-b13d-2a5e0477279c` succeeded in ~34 seconds, readiness `63d3d05b-ffd5-4e75-8063-8883f977dec9`, fixed revision `f7398440-8ec8-49f6-ba7d-9635f1beb25a`. Browser opened a real gap panel and navigated to fixed-revision Topology; subgraph returned 200. Full consumer completeness is NOT claimed.
- Corrected gap action selection to open the clicked object; unknown existing port specifications now expose the existing endpoint editor. No supplemental engineering facts were written. Go build, isolated TestReviewCommitTransaction, TS and targeted lint passed.
- USER PRIORITY: stop improving supplementation UI and investigate recognized information not fully committed. Confirmed on the real import `01a1c997-c15a-7511-9b59-6806bc0b4b6f`: 967 device candidates marked committed, all 967 CMDB asset attributes empty, zero active rack placements and zero model bindings. Candidate fields include rack_name/u_start/model_name/engineering/engineering_roles for all 967. Device commit only forwards name/type/planned identity; resolver only creates placement plans for standalone rack_placement candidates, not embedded device placement information.
- 7,150 physical-connection candidates marked committed, all carrying cable.model/cable.length/cable.speed/endpoint_a.module.model; none of their CMDB connections has a cable_id. Resolver relation query and source-connection plan carry endpoint identity only and omit these source fields. This is field loss in the commit mapping, not missing source evidence.
- Whole-candidate committed_at is set once the partial command succeeds; review selection/resolve/commit then exclude these candidates. Reclicking commit cannot recover omitted fields. Repair needs field-complete domain mappings and idempotent enrichment of existing CI/connection identities, not resetting candidates or duplicate CI creation. Original evidence remains retained in Kickoff.
- Four accepted but uncommitted connections reference ISP-1/2/3/4 and remain genuine unresolved owners; 32 material summaries remain reference data. Do not conflate these with the bulk field omissions.
- Model check: all device candidate model_revision_id values are null. Current NVIDIA SN5610 catalog revision is candidate, not published; B300 examples are also candidate/draft. Automatic binding searches published revisions. Therefore no claim that published matching configurations were dropped; model publication/reuse is a separate actual prerequisite and must not be bypassed or used to block unrelated fields.
- Audit complete; mapping/backfill correction NOT implemented yet. Do not claim all known information has reached CMDB or ask operators to retype already recognized values into P5.

## 2026-11-12 — Complete reviewed source materialization and remove blanket gates

- Removed whole-candidate blockers caused solely by optional unmapped columns, general extraction warnings and unavailable model configurations. Unique exact authorized identity/category matches bind automatically; identity ambiguity, domain relationship conflicts and tenant/project scope remain enforced. Review → freeze → explicit commit remains distinct.
- Commit now invokes transaction-participating `ApplyImportDetails` before marking materialization complete. Source model/manufacturer, engineering scalars/units, inferred single role and rack/U source information survive into immutable asset versions and the additive `CmdbAsset.source_details` contract. Explicit rack names resolve/create planned rack identities. Missing device height/face remains partial source location, never invented occupancy. Source-only transceiver model text remains source specification, not a fabricated observed component.
- Source connections now materialize cable assets/profiles and preserve endpoint module/label specifications. Length/speed convert only with explicit units; bare values remain source data. Existing connections with missing cable references are temporally closed/replaced through domain commands, preserving old frozen Revision reads. Reusing an existing connection returns its connection CI rather than an endpoint owner's CI. Remove-relation commands skip enrichment.
- Topology keeps cable assets/profiles in the fixed revision and connection edges, but excludes them from device nodes and device placement/model completeness rules.
- Migration 44 allows known planned placements without a published rack geometry, returning `u_validation=not_evaluable` with nullable model/capacity. Existing known-capacity, overlap, temporal history and observed-geometry rules remain. Candidate `materialization_version` tracks actual source write completion independently of the old committed marker.
- `repair_commit` reuses the bounded PostgreSQL worker, existing approved decisions and scoped evidence; no AI/parsing, approval resets or CMDB direct-table maintenance scripts. Live project 123 repair job: `b6cc1ab3-336d-4cd0-aa7c-5c41670b41ee`, import `01a1c997-c15a-7511-9b59-6806bc0b4b6f`. Recovery succeeded: 8,117 materialized candidates (967 devices and 7,150 connections). Four unresolved ISP-owner connections remain uncommitted; 32 material summaries remain reference data.
- Focused CMDB integration covers source retention, repeated enrichment, typed cable/provenance, historical connections and planned placement without rack model. Kickoff review/freeze/commit integration passes. Go build, TypeScript compilation and generated Go/TS contracts pass. Actual asset API reads confirm source model/rack/U/role fields. No UI redesign or unrelated user changes included.


## 2026-11-12 — Naming inference, published model reuse and consumer correction

- Document Skill now returns optional per-region RE2 naming conventions with named rack/U captures. Explicit columns win; name-only values retain server-issued evidence as inference proposals. Review cohorts can confirm inferred fields in one persistent task, then separately freeze and commit; clear source endpoints do not require naming confirmation. Migration 45 adds the existing task action/counter, with regenerated Go/TS API contracts. No new parser, worker or Agent framework.
- Durable confirmation → ready → adoption → frozen → CMDB commit passed the focused integration path. Confirmation does not create a frozen snapshot; phase progress resets correctly. Backend deployment includes migration 45. Actual project 123 recognition page renders the current/later dependency explanation without browser errors.
- Topology presentation normalizes unambiguous leaf/spine role labels without changing CMDB facts. Cable assets remain connection evidence but are excluded from device placement/model rules. Supplementation prefers stable source rack IDs and fixed-Revision source values over old candidate hints; formal rack membership still requires Placement per G02/R02.
- GPT-6.1 Sol researched and published all 13 reviewed presets through normal candidate/review/publication APIs. Catalog JSON and publication script are updated. Generic 52U has only user-specified rack height, with unknown vendor dimensions/power kept unknown. 168 project-123 devices with explicit SN5610 source model were bound to published revision fc9ebf87-5b45-5f57-a9c0-6dafa378a8e7 through bulk model binding; 168 succeeded, zero failed. Do not infer B300 from generic GPU labels or assign 52U to every rack automatically.
- User requested a fresh-project end-to-end test by GPT-6.1 Sol after development. Assigned to official_catalog agent: create independent test project, import docs/test.xlsx using configured Provider, confirm actual inference/ambiguity cohorts, freeze and commit, compare CMDB facts/evidence. Main agent handles code defects. This full workflow is IN PROGRESS, not yet claimed passed; preserve test artifacts.

## 2026-11-12 — Separate recognition failures from human decisions

- User explicitly removed tenant AI enrollment: user/project permissions authorize Skill/Gateway; internal ownership stays isolated. Model selection activates its tested provider. Removed inaccessible tenant-policy/provider-allowlist gates; document semantics does not require global vendor knowledge. Updated existing ADR/AI routing authority. Development AI switch enabled locally; credentials unchanged/uncommitted.
- Independent test project df564b47-b18d-4890-98f4-4c70a1d7dc99. Second import 01a1ce1b-f745-7480-a08e-df7193001681: 5,586 uninterpreted records from the old 8,192-token per-import budget, not human ambiguity; 2,592 connections retain all endpoint fields but dependency resolution is incomplete. Dot-path mapping hypothesis was disproven by actual content; do not duplicate that mapping.
- Added processing review lane/count. Existing failed results now display system work, not attention. Overview/detail prioritize usable data, affected scope, readable cause and existing rerun action. Uninterpreted record detail explains retained source instead of an irrelevant decision form. Top-level status no longer claims completion. No facts/decisions changed by this projection.
- Focused PostgreSQL triage test passed; generated Go/TS compile; real browser confirmed 5,586 processing / 0 attention without JS errors. Actual task profiles configured via API: per-import budget 500,000, output 2,048, timeout 120; model context remains 8,192.
- Sol reviewed 15 official sources and activated pack 01a1ce28-d5ef-744e-b004-4467510f2ec0: 8 labeled retrieval probes passed; 7 approved extracted sources honestly lack semantic probe coverage. Unknown titles no longer block publication; probes filter exact source revisions. Third import 01a1ce29-28b2-753e-b9b6-d6320af2676c pins that pack and is running. Full recognition-to-CMDB acceptance is NOT yet claimed.

## 2026-11-12 — 64-server B300 connectivity workbook

- Created docs/B300-64台-GPU集群端接关系表.xlsx using docs/test.xlsx column order and naming conventions. Synthetic planned topology: 64 DGX B300 servers (512 GPUs), 16 SN5610 Leaf, 8 SN5610 Spine, 4 SN2201 OOB Leaf, 2 SN2201 OOB Spine; 20 planned 52U racks; 1,120 unique cables/2,240 unique endpoint uses.
- Device names include rack and starting U (dc01-a01-01u-gpu01); inventory and rack sheets match. Four 10U servers per compute rack; network placements do not overlap. Included assumptions, official hardware links, cable estimates, source-compatible summaries, and explicit exclusions (storage network, power connections, Fabric configuration). No project/API facts were written for this generated fixture.
- Artifact checks passed: workbook reopens; all connection owners exist; no duplicate endpoint allocations; no rack overlap/overflow; connection and inventory totals agree.

## 2026-11-12 — GPU-guided recognition and exception-focused review

- Kickoff overview/import now has an optional multi-select for H100/H200/B200/B300/GB200/GB300. Project-isolated drafts become immutable import `equipment_profiles`; reprocessing retains that run's hints. Migration 46 and optional OpenAPI fields are deployed/generated for Go and TypeScript. This is reference context, never a substitute for actual source model or an OEM-system identity.
- SkillRunner supplies those hints to document understanding, graph-role interpretation and ambiguity resolution. It retrieves bounded excerpts from the import's pinned approved Knowledge Pack using source hardware names before selected families. Source evidence and server-issued reference provenance remain separate. Explicit project fields win; published templates remain expected structures, never observed facts.
- Group headings/notes are reference candidates, not defective physical connections. Existing heading-only connection rows are classified read-only as reference. Partial real endpoints remain actionable. `review-tasks` accepts explicit `action=reject` for persistent, scoped reference cleanup; evidence/audit records remain and CMDB facts are untouched. Task history distinguishes ignore progress from adoption/commit.
- Batch model Sheet reuses existing source-model queues and cursor reconciliation, showing source samples and published expected structures. Exact matches fill missing bindings; existing bindings require explicit replacement. Missing catalog entries do not block basic adoption. This reconciliation runs while the window remains open; it is not represented as a durable background job.
- Overview/result lanes prioritize devices, connections, placement, genuine human decisions, processing failures, model enrichment and supporting material. Actual Chromium checked multi-profile handoff, SN5610 model/template detail, desktop/mobile layout and zero page errors. Full frontend TypeScript passed; targeted lint passed (existing TanStack warning retained).
- Commit execution now prioritizes device chunks before ports/connections and permits approved members of mixed chunks without approving unrelated reference rows. Focused PostgreSQL adoption/freeze/commit and reference-ignore tests passed; source-title vs partial-endpoint test and real published-pack retrieval passed. No repeated whole-workbook recognition was used for these changes.
- Sol is extending official sources and catalog publication separately. Existing third E2E import/task are preserved for retry after the concrete commit-order/chunk fixes; final counts/publication IDs will be recorded after completion, not assumed here.

### Deployment and preserved E2E result

- Core commit `a556034`; reference-cleanup live progress/cache refresh `3f9c0fa`. Production frontend build passed. Final backend restart loaded the narrowed hardware-manual retrieval probes and heading-only reference projection; `/readyz` returned 200.
- The same frozen third test batch `01a1ce30-6bce-7eeb-adaf-bda268f499a5` / import `01a1ce29-28b2-753e-b9b6-d6320af2676c` now has **8,117 committed**: **967 devices + 7,150 physical connections**. Only four explicit ISP external endpoints lack corresponding source devices. The task remains frozen for those four; do not mark the full source workflow complete or invent external equipment. No new AI recognition was run for this recovery.

### Official publication completed

- Active Knowledge Pack: `01a1ce65-be97-7748-bcfb-a6db61f86195`, 32 scanned/extracted/reviewed approved official sources (17 added). Build results: 10 labeled retrieval probes and 22 approved-content readiness checks; the latter do not claim semantic probe coverage. New imports pin this version.
- Sol published 25 catalog configurations/revisions through candidate → review → publication APIs: 21 new configurations (2 GPU, 1 HGX baseboard, 1 DGX server, 5 switches, 12 optical/cable/adapter configurations), 3 updated DGX H200/B200/B300 revisions, and 1 explicitly scoped DGX GB300 NVL72 configuration. Publication includes 335 port templates, 54 component templates and 975 approved field-evidence entries. Existing published revisions/bindings are preserved.
- Unknown exact SKU suffixes and conflicting official optic reach remain unknown; MFP7E30 bare-family/25m labels are not fabricated into nonexistent N025 products. Existing closed `other` extension schemas carry verified interconnect facts; this does not add actual optic/cable discovery or a new nested NVL72 component domain.
- Final small triage correction covers textual section captions placed in `source.sequence` as well as `source.group`, without hiding numeric missing-endpoint rows. It is a read projection/resolver change, not a source rewrite or re-recognition. Targeted PostgreSQL triage and source-context tests passed; backend redeployed healthy.
- Final read-only result projection: **46 reference records** (32 material summaries + all 14 section captions), **0 attention records**. Those sources remain reviewable/ignorable, not fabricated devices or connections. Four unresolved ISP dependencies remain in the frozen batch as described above.

## 2026-11-12 — Recognition task presentation and expanded model window

- Sol added RecognitionHistory and integrated it into TaskHistory: real batch metrics, source/stage timeline, grouped retry history, expandable raw errors and source/chunk details. Existing adoption/preparation workflows, pagination and a single project-scoped result entry remain. Browser checks include test-b300's actual partial recognition (1,024 processing, 20 attention, two Skill failures), mobile layout and zero mutations/errors. Timing explicitly represents recorded stage span, not unrecorded AI duration.
- Diagnosed test-b300 import 01a1ce95-ec3e-71e6-853a-86382018bbb5: two source sections stopped in local preflight under the configured 8,192 context window; eight successful model calls used only 33,834 tokens against 500,000 cumulative budget. Historical AI_BUDGET_EXCEEDED conflated context, budget and concurrency; it was not an upstream balance error.
- At the user's request, changed the configured model through Admin API to context_limit=65,536 and output_limit=8,192, ran the existing configuration protocol test once, re-enabled it, and set both Kickoff routing max_tokens=8,192. Cumulative budget remains 500,000. This is the configured local window, not certification of the Provider's maximum capacity. No import was started or history rewritten.
- Gateway now reports AI_CONTEXT_LIMIT, AI_PROVIDER_BUSY and AI_BUDGET_EXCEEDED separately. Removed fixed 32KiB request-context/64KB evidence gates; the full prompt/schema/context plus reserved output is evaluated against the configured token window without truncating source evidence. Existing schema validation, authorization and candidate boundaries remain.
- Focused configured-window/error-classification and Runner tests passed; TypeScript, scoped lint/format and actual browser checks passed. Backend redeployed when no worker was running. New parameters apply to subsequent calls; failed historical sections require an explicit recovery action.

## 2026-11-12 — Exact model matching and persistent matching history

- Root cause in test-b300: 64 DGX B300 devices matched two published revisions of the **same variant**, which were incorrectly treated as competing configurations. Import lookup now selects the newest visible published revision per variant for automatic unaccepted/uncommitted matching. Explicit selected revisions, existing bindings and frozen snapshots remain pinned; distinct variants still require a real choice. Governance clarification added to the existing catalog authority.
- The prior browser reconciliation loop counted traversed records as “matching complete”; each group displayed only its five sampled rows. Source-model groups now return whole-group model_matched/model_unmatched counts. Bulk exact matching creates durable `match_models` tasks in the existing PostgreSQL import worker, processes only eligible device candidates, records actual matching counts and succeeds without adoption/freezing/CMDB writes. Migration 47 adds the action; OpenAPI/Go/TS generated contracts include task category filters and group counters.
- Task history now has a model-matching category; adoption history excludes those tasks. Matching progress survives closing the window or navigating away. The adoption control distinguishes matching completion from adoption/commit. Existing source/template inspection and other task categories remain.
- Twenty rack rows containing multi-device U-position summaries were incorrectly treated as incomplete individual placements. Strongly identified aggregate schedules are now reference information while source fields remain intact. Complete connections remain pending canonical endpoint materialization at explicit CMDB commit; model matching does not invent those facts.
- One real normal-API matching task on latest test-b300 import `01a1ceaf-5d58-7819-b89a-83401320ae88`: task `01a1cebd-e483-7cc1-8c04-9a07502cdcba` succeeded, processed/matched **94**, unmatched **0** (DGX B30064, SN5610 24, SN2201 6), accepted/committed **0**. Whole-group API counts agree. Source content checksum before/after is identical (`251f064fe8d1c41c08047c79b4294ea9`); all 94 carry expected model enrichment. No parsing or AI rerun.
- Focused domain test covers latest revision per variant, explicit historical pin and true multiple-variant choices; source-summary/triage checks and TypeScript compile passed. User explicitly requested no further repetitive checks; stop additional validation and deliver. Unrelated user changes remain untouched.

## 2026-11-12 — Clarify recognized connection status

- At the user's request, Sol updated ImportOutcome, Review and Workspace wording for complete evidenced connection dependencies to “端接已识别 · 待入库建立关联”. Details explain candidate confirmation → adoption → explicit commit, when canonical endpoint associations are materialized; source corrections remain optional for these records.
- The overview uses that connection-specific title only when all dependency groups are loaded and their counts match the entire dependency count. Mixed/incomplete group views retain neutral wording; real missing/ambiguous endpoints and model/placement dependencies are not relabeled as complete connections.
- Frontend presentation only. No API/schema/domain changes, recognition rerun or new jobs. Targeted formatting/lint passed (existing TanStack warning unchanged); no repetitive browser/backend tests.

## 2026-11-12 — Topology supplementation as engineering task groups

- Replaced raw rule-by-rule task presentation with engineering groups: rack model/capacity gaps deduplicate by stable CI; port specification tasks group by exact model Revision; object scope is selectable. Known inputs, purpose and affected views precede technical evidence. Merely closing a preview does not mark facts changed.
- Rack workflow loads published rack configurations and opens the existing batch binding preview directly; selected objects are freshly read before binding. GPT-6.1 Sol published generic 48U capacity Revision `3303f437-ae4b-4fb4-96d2-844f4656d6d7` and reused unchanged 52U Revision `914c6915-72f1-421c-9d45-5d633ba14c29`. Source/publication records: `04-cmdb/catalog-seed/generic-rack-capacity-{configurations,publication}.json`. Only user-specified U capacity is asserted; depth/width/load/power remain unknown. No project racks were automatically bound.
- Port completion shows source names against pinned model templates; exact names preselect, differing names support a user-confirmed numbered correspondence (including offset) and per-name exceptions. Preview shows affected port counts and supported capabilities. Save fills only unknown planned kind/supported speeds using existing temporal endpoint commands and per-asset revisions; it preserves stable endpoint identity, connections and known specifications. Six assets maximum in flight; within each asset writes are sequential. Model-supported speeds are not operating/configured speeds. Existing endpoint correction was fixed to carry configured/operating speeds forward instead of dropping them. This UI batch uses existing endpoint commands, not a new persistent worker task.
- Real OOB root cause: six committed assets retained explicit `device.role=oob-leaf/oob-spine` in reviewed engineering details, but the typed role projection ignored it. Import propagation and CMDB asset/Topology fixed-revision projections now use that explicit source only when direct role is absent; confirmed direct roles retain priority. No device-name role guessing and no old candidate overwrite.
- Minimal additive contract: `CmdbAssetPatch.device_role` supports a human-confirmed planned engineering role via existing single/bulk update APIs. Observed role changes remain in Observation. Go/TypeScript clients and OpenAPI bundles regenerated. No migration or frozen identity model change. Role groups can select affected objects; existing roles are not overwritten by completion.
- Verification: Go CMDB/Kickoff unit packages and focused source-role regression passed; TypeScript/build and changed-file ESLint passed. Real browser on test-b300 verified merged rack scope (20), 48U batch binding preview, and SN5610 `swpN → Port N` preview (1536 planned ports), without committing those user choices. No browser errors. One real preparation recalculation completed: readiness `f424ead3-c1ec-41a6-b381-c2c16b7c8c1c`, missing40 (20 rack objects, two rules), template_available94, contract_unavailable0; NETWORK_ROLE_UNKNOWN disappeared. Four UI task groups remain. No repeat recognition/model calls.
- Limits/next action: choose applicable rack capacity and port naming correspondences, save, then recalculate to capture a new immutable Revision. Actual rack power/dimensions and template-unspecified speeds remain unknown until supplied. Bulk port writes and manual role writes were compiled but not submitted against the user's project during this preview-focused browser acceptance.

## 2026-11-12 — Correct planning port boundary and rack completion UX (supersedes c15be96 port mapping)

- User correction accepted: source endpoint names do not establish actual NIC/cage/breakout mappings. GPT-6.1 Sol removed the entire template-mapping/number-offset/bulk-port-PUT workflow. Model capability remains expected/read-only; Fabric/Provision provide actual implementation evidence. Source-backed planned endpoints and declared facts remain; genuine missing endpoint checks remain. `AdoptPortGroup` no longer derives port facts by matching template names.
- Preparation rule v3 no longer emits `PORT_SPECIFICATIONS_UNKNOWN` as a manual gap. Legacy results exclude that obsolete task and project effective task counts without rewriting stored checks or CMDB history. Both old/new pages explain stage boundaries and link to the exact Revision for inspecting planning data. No OpenAPI, migration, trigger or connection integrity rule was changed.
- Actual correction audit: only six BMC ports (gpu04/17/32/33/41/60) had successful template-derived writes during 09:15:48–09:16:03 UTC. Reviewed exact rev2/template provenance, then used existing API to record rev3 restoring original unknown technology/empty speed arrays. Stable identities, connections, original/erroneous history and source evidence retained. Exact affected IDs and correction receipts: `docs/TOPOLOGY-PORT-TEMPLATE-CORRECTION-2026-11-12.json`. Failed attempts created no port versions; no invented failure count.
- Rack persistence was already correct: all 20 racks A01–A16/N01–N04 bound to published 52U Revision `914c6915-72f1-421c-9d45-5d633ba14c29` at 09:14:47 UTC. No rebinding performed during repair. Shared ModelBinding now has opt-in completion handling for Kickoff: immediate receipt feedback independent of cache refresh, all-success closes both sheets and triggers one background preparation calculation; partial failures retain only failed-object retry. If an earlier calculation is active, one recalculation is queued for after completion. Ordinary CMDB callers retain their existing result view.
- Root acceptance: reviewed phase boundary and exact correction scope; Sol tsc/targeted Go/ESLint passed. Real-browser network-fixture tests covered all-success (20 requests items) and partial retry (20 then only 2 failed items), both closed sheets and issued exactly one preparation request, zero endpoint writes/page errors. Those binding receipts were browser test fixtures, not additional project mutations.
- Real browser then submitted exactly one actual preparation task and opened the pinned Topology link. Result: readiness `50fbac59-7dcc-4b5d-905a-f0a0bbb08b48`, CMDB Revision `275c9e44-b611-4640-95f0-8347b63e1a98`, state ready, blocking/warning/unknown counts all 0 at 09:33:28 UTC. No new recognition or model calls; no Release published. Ready means implemented planning checks pass, not actual port mapping/hardware discovery or Fabric/Provision completion.

## 2026-11-12 — Topology performance and complete Planning rendering

- Root cause: SQL built large evidence JSON before pagination; frontend separately loaded only the first 50 assets/connections, synthesized missing placements, and hid intra-group connections. Fast first-page responses did not constitute full graph acceptance.
- Read-side SQL now filters/pages narrow revision references before evidence assembly; model JSON is built per distinct page model. Matrix uses scalar integrity. Exact pinned history and authorization remain. Summary projection and lazy full object evidence are additive OpenAPI changes; generated Go/TS contracts updated. No migration or CMDB fact writes.
- Frontend automatically drains pinned summary cursors (200 per request), plus matrix/rack/port streams; nodes finish before presenting location groups. Same-group connections remain selectable bundles, graph fit includes full extent, and port lookup is indexed in graph assembly. Planning label no longer describes the whole view as merely preparation.
- Real fixed Revision 275c9e44-b611-4640-95f0-8347b63e1a98: 64 servers, 30 switches, 20 racks; all 94 devices have placements referencing present racks; all racks have height; all 1120 connections complete, no missing endpoint assets or cable specification records. These planning fundamentals are sufficient; missing-location labels were a consumption bug.
- Focused verification: isolated DB CMDB PinnedEngineering integration passed (database cleaned); full evidence restoration, cursor non-overlap, matrix drilldown, trace and rack reads passed. Build passed. Real browser loaded all five workspaces without page errors; global and fabric each represented all 1120 connections; global false missing-location labels zero. No recognition rerun, model calls, project data modifications or Release publication.
- Earlier first-page measurements: nodes 2648ms/4.3MB -> summary177ms/154KB; connections previously pending after17s -> summary256ms/287KB. These are first-page measurements, NOT full five-workspace rendering times. Summary scope currently assembles client-side; no large-project aggregate-query/50K benchmark claim. Existing broad frontend chunk-size warning remains.

## 2026-11-12 — Restore user-selected Topology baseline 11f90df

- User explicitly requested restoring this version. Restored the entire tracked `apps/web/src/features/topology` tree to 11f90df; the only deviations from that tree are Navigation/Workspace imports of the current shared project routing adapter.
- Restored original five-workspace layouts, graph grouping, interactions, fixture model and styling. Later live frontend adapters are removed by this restoration; default display is the original explicitly labelled Mock preview, not current CMDB data. Pinned revision evidence functionality present in 11f90df is retained as-is. Backend/API optimizations, project records and all CMDB facts were untouched.
- Build passed; real browser opened all five project-scoped workspace routes with their expected titles and no page errors. Diff against 11f90df confirms only the two routing import adaptations. No new visualization changes or recognition/data writes.
- Next work, only on instruction: adapt real consumption to this approved presentation baseline without replacing its visual grammar. Previous complete-live rendering claims do not describe the restored preview now served.

## 2026-11-12 — Topology preparation fact gaps, rule v4

- Preparation now checks applicable Planning inputs only: missing catalog models no longer create cross-view device tasks. Rack model/height gaps affect exact elevation/capacity and remain warnings; missing rack placement remains explicit Unplaced, independent of Pod ancestry. Missing physical ports still require real source-backed input; unknown roles remain unclassified.
- Gap contexts carry selected affected views and G/N/C/L/R requirement references. Confirmed/source instance dimensions take precedence; catalog height is a fallback expectation. Model templates do not satisfy recorded physical-port requirements.
- Existing grouped UX remains: selected rows govern placement adoption, model bulk preparation rereads assets and excludes existing bindings. Already-bound rack geometry gaps lead to normal CMDB review. Consumer/write capability gaps and Fabric/Provision, forwarding, optional geometry/power dependencies are separate from manual project-input groups.
- Immutable historical checks retain their contents. The UI identifies pre-v4 checks, withholds obsolete task groups/success conclusions and offers the existing background recalculation action; successful tasks refresh latest scenario/readiness. Opening the page does not create a project task automatically.
- Focused CMDB rule tests (10 cases plus reviewed role precedence) passed; TypeScript and targeted ESLint passed. A later Go compile was temporarily blocked by concurrent shared httpapi changes (undefined Available/Unavailable); root must rerun after those land and perform consolidated real-browser acceptance. No project data, frozen CMDB schema, migration or OpenAPI changes in this slice.

## 2026-11-12 — CMDB rack placement applicability and planning input

- Confirmed asset creation already accepts planned assets without a model, serial, MAC or rack; cable specifications also have no rack dependency. The misleading cable rack requirement came from the unconditional Asset Detail placement tab and generic placement picker, while the placement API did not reject cables as U-consuming devices.
- Cable details now expose their identity/specifications without the rack-placement tab, including recovery from stale `tab=placements` links. Rack detail continues managing its contained devices; its picker excludes racks and cables. The API rejects creating/correcting rack or cable U occupancy after the existing authorization and project-scope checks; closing historical records remains possible.
- Planned positions with unknown rack geometry can now be entered, matching existing migration 00044/server behavior. Their capacity remains explicitly unevaluable; observed placement still requires known rack capacity. Unknown device height and installation face are not defaulted, and existing overlap, identity, evidence and permissions remain enforced.
- Focused verification passed: isolated DB migrations and RackPlacementLifecycle integration (including rack/cable 422 with no persisted occupancy), scoped-identity/planning Go tests, TypeScript and targeted ESLint. Real-browser check used an existing cable read-only, then intercepted unknown rack geometry for a server form: planned save enabled, observed save disabled, zero write requests and zero page errors.
- No OpenAPI, schema or migration changes; no project data modified. Other custom asset categories are unchanged. Restart the API with this commit to activate the new command validation.


## 2026-11-12 — Topology complete-capability acceptance boundary

- User clarified: implement all five workspace capabilities from the active design; the current CMDB project's completeness or distribution must not reduce product scope. Current data is an integration sample, not a graph template or acceptance ceiling. Do not perform unrelated CMDB data audits.
- Root owns existing Topology contract/consumer documentation; GPT-6.1 Sol medium owns backend/frontend implementation. Contract commit `1e84eef` adds Q5 asset-scoped, cursor-paginated components/expected-components/slots/realizations using existing canonical schemas and pinned parent relationships. No frozen CMDB model/schema change. Generated Go package compilation and 23 positive/negative wire examples passed; implementation/browser acceptance remains separately required.
- Existing `docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md` section 13 now separates code gaps from customer supplementation. G01 lacks canonical fixed-Revision upper-hierarchy capture despite an existing hierarchy DTO; R07 lacks a PowerConnection consumption source/DTO. Neither is a customer manual-entry task. R06 model geometry/rated power and R05 existing component mapping must be implemented regardless of whether the sample has values.
- Frontend work remains active: compact stable Global/Fabric grouping, exact members, rack geometry/port/connection/model panels and local draft dragging. Root corrected trace candidate choice, B-end reading order, separate device connections, pagination and source summaries. Do not claim all design phases/three producer lifecycles complete before actual implementation evidence is recorded.

- Backend follow-through committed `9675d68`: Q5 mapping scopes to a placed owner and its captured recursive component descendants, with section-bound cursors and component/expectation/slot/realization counts. Isolated nonempty tests cover all four sections, descendant and other-owner filtering, pagination, historical labels and unchanged placement reads. API restarted with the implementation. No production CMDB data writes or fixed-core migration.
- OpenAPI lint passed with 31 warnings (including conditional-required-schema lint limitations); actual JSON Schema examples, generated Go package compilation and generated TS integration remain separate checks. Do not describe this as warning-free or as completion of unimplemented producer contracts.

- Frontend acceptance for this increment: fixed-source five-view adapters retain distinct Global/Fabric/Matrix/Trace/Rack grammars; current project is not hardcoded. Matrix exact members → Trace → Rack preserves Connection/asset/Revision, B-end trace begins at the chosen B port, independent device connections are separate. Rack now exposes devices, cabling/remote endpoints, four typed mapping sections, model geometry/rated power and local SVG dragging with undo/save/restore; selected objects scroll into the bounded canvas without changing U geometry.
- Real-browser results: four mapping sections returned 200 through the deployed Q5 API; nonempty mapping behavior is covered by the isolated backend tests, not inferred from a sample empty page. Desktop 1440×960 compact evidence and mobile 390×844 official Sheet show both endpoints; no horizontal overflow or page errors. Stage controls use server availability and keep Revision/Release in navigation. Final build/TypeScript and focused ESLint passed. Root visually inspected the resulting Global, Fabric, rack and mobile evidence screenshots.
- Remaining source boundaries are explicitly G01 fixed-Revision upper location hierarchy, R07 actual power-connection source/DTO, L02 validated patch-through source, plus future Fabric/Provision producer deliveries. Full scale-tier performance/SLO and future producer end-to-end acceptance are not claimed. Existing working Planning functionality remains available; customer supplementation records must not conceal these implementation/source responsibilities. No user data was modified in this increment.

- Frontend implementation and interaction changes committed `5db11e7`; backend `9675d68`, contract/document/client baseline `1e84eef`. Existing Vite large-chunk advisory remains; no new competing rendering/component library was added.


## 2026-11-12 — User rejection of generic graphs; five-workspace correction

- User rejected the previous visual acceptance: shrinking rack cards and adding lines did not implement topology.md §4.1. That earlier visual sign-off is superseded. Root reread all four files in 10-topology (981 lines); active work is all five workspaces, not only Global. User explicitly stopped mobile validation; focus is actual desktop engineering functionality.
- Remove the invented top-level “来源与精度说明”, raw Revision UUID strip, bulk provenance text and repeated generic evidence panels. Keep useful object/endpoint details on selection and underlying provenance in the API. Layout documentation belongs in the spec, not paragraphs in the product.
- Backend commits: `67d1c0d` pinned hostname/SN aliases and strict Server×Leaf matrix; `69df2a9` role grouping and exact relationship-member selectors; `ee785a8` exact matrix-exclusion complement, plus correction that hosts remain grouped by real rack. Q1 role groups have no physical CI. Leaf/Spine predicates operate before aggregation; incomplete records remain queryable. Q2 excluded count resolves to the exact Q3 complement, not all Inventory. Tests cover nonempty members, alias history, duplicate aliases, reversed endpoints, incompatible roles, group expansion and included/excluded complement pagination. No canonical hierarchy/model migrations or production data writes.
- Existing contract/client/consumer document changes committed `62b5bb5`; regenerated Go/TypeScript. Canonical location-level names reused; no invented Pod from rack name. Future source gaps remain recorded, not replacement UI explanations.
- Rack commit `5a93419` implements the actual three-column spatial workbench, front/rear/section task synchronization, current-device ports and remote endpoints, model power/geometry, four mapping collections, local draft operations and SVG export. Desktop interactions passed with zero writes; no additional mobile validation.
- Root Trace is now compact Metro stations with an independent related-port tree and endpoint-detail table, including B-end starts and exact-ID return to cabling. Root Workspace is compact and suppresses duplicate outer inspector for the dedicated rack workbench. Global/Fabric/Cabling correction landed in `f33622e`: persistent Rack×Leaf matrices and server markers in location containers, role aggregates with real rack host groups and progressive Fabric expansion, and exact Cabling exclusion/member navigation. Unknown Pod membership stays ungrouped; no location is inferred from network roles.

- Backend `98ff97f` preserves scoped local zero-connection axes and real cross-boundary matrix endpoints; member queries retain their originating scope. Deployed API container is healthy. Desktop critical-path checks cover five workspace navigation, exact members, B-end physical trace and rack operations, with no browser errors or production CMDB writes. No mobile verification was performed for this correction.
- Remaining source boundaries stay in the existing consumption document: pinned upper location hierarchy (G01), actual power connections (R07), validated patch-through (L02), and future Fabric/Provision deliveries. These are not reasons to block existing Planning rendering or require users to fill implementation gaps. Full-scale SLO and future lifecycle integration are not claimed.
- Final root `npm run build` (TypeScript + Vite) and scoped diff whitespace checks passed. Existing bundle-size advisory remains. Root changes are Workspace, QueryTrace, QueryShared, this handoff and the existing consumption document; unrelated user modifications remain untouched.

## 2026-11-12 — Global topology focused follow-up

- Compact location-cluster matrix; search selects and scrolls to the known cluster and opens its device, matrix/bundle selections retain exact member references, and incomplete links have a direct Cabling inventory entry. Unplaced devices contribute to the ungrouped count. Five view routes and lifecycle controls are unchanged.
- G01 remains an implementation gap: fixed-revision upper location hierarchy and Pod-scoped projection are not present. The UI cannot yet produce true Pod-to-Pod membership/uplink placement from these sources. In a mixed future hierarchy, it avoids presenting the whole-project matrix as an ungrouped-only matrix. Do not claim complete Pod rendering or infer locations from names. Existing data requirements document owns this gap.
- Focused desktop browser check on the existing pinned revision exercised the matrix member drilldown and server expansion with no page errors or failed HTTP responses. No mobile verification or CMDB writes. Frontend production build passed before the final presentation-only adjustment; scoped lint and diff checks passed.

## 2026-11-12 — Global engineering map: real rack fallback

- User clarified that a Pod is not a prerequisite for Cluster Map / Hybrid Graph. The global overview now uses a real rack as its own location cluster when no parent Pod is available; only assets lacking a rack are unplaced. Cluster matrices query their actual rack scope. Search can navigate into a rack outside the current page without inventing location. Fixed Revision and lifecycle navigation remain unchanged.
- Hierarchy projection now accepts the existing relation filter, enabling location-to-location Leaf–Spine bundles with exact member selectors and explicit paging. The map draws only bundles whose actual endpoint groups are both visible; per-group links identify the remote location and retain exact members. Cross-page endpoints are named but do not become fabricated on-canvas nodes. Contract description and generated clients updated; no CMDB schema or migration changes.
- Upper-location capture G01 and full Pod-scoped projection are still outstanding; existing racks render without them. Future Network Implementation and Installed stages still require their producer deliveries. Unknown location remains ungrouped.
- Focused desktop check against the existing Planning revision loaded 12 rack groups, opened an exact matrix member set and expanded its device directory without failed requests or page errors. The isolated PostgreSQL integration test verified hierarchy relation filtering and exact bundle members; generated clients were refreshed.

## 2026-11-12 — Topology-01 shared query and state foundation

- Added generated-client query adapters for matrix and trace alongside subgraph/connections; current Cabling/Global matrix and Trace callers reuse them. Per-view filters cannot override project/deployment/stage/Release/Revision. Query keys include principal, project/deployment, received permissions/context revision, source and operation filters. Scope changes cancel old requests; received authorization changes evict old authorization caches. Server authorization remains authoritative; this is not push-based RBAC invalidation.
- Added read-only actual-data ViewModels preserving CI/Port/Cable/endpoint IDs, fact layer, provenance, all returned evidence/observed timestamps, exact Revision and coverage. Summary/deferred data remains partial. Freshness stays unknown where the wire contract supplies no evaluated freshness; no inferred relations. Existing mock Snapshot is not the production adapter.
- Shared navigation/selection hook backs the current Workspace, Escape closure and original-trigger focus restoration. Sidebar retains stable object and source URL state. Added same-project return-target validator; no new return button or workflow. APIError now retains HTTP status; QueryState distinguishes 403/404/409/422/504 with bilingual text and preserves server errors.
- Actual test-b300 read-only browser/API check: 12 location groups; exact member drilldown; device expansion; URL reload restored detail; pinned Revision 275c9e44-b611-4640-95f0-8347b63e1a98; mismatched project 404 and cross-filter cursor 409; zero page errors/unexpected failed requests. Two focused pure tests cover immutable request scope and URL/return target identity. No new data writes.
- Contract boundaries remain: Subgraph currently defines assets/hierarchy/fabric/racks, not physical; physical records use Connections/Matrix/Trace. Snapshot identity uses cmdb_revision_id and snapshot_hash rather than an invented snapshot lookup. Rack Mapping is asset-scoped, not port-scoped. Formal Release callback/source gaps from Topology-00 are unchanged. No new API, schema, database table or full workspace implementation. Multi-account permission revocation, explicit timeout/expired-snapshot injection and request-cancellation browser scenarios were not newly exercised in this slice.

## 2026-11-12 — Global / Network presentation slice; full redesign still open

- Read actual current Topology product/design documents and relevant CMDB/shared/global contracts. No topology(1).md exists in this package; actual V3 source is 10-topology/topology.md. Existing consumption reference docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md §14 now records source versions, concrete page/API mapping and minimum contract/implementation differences. User explicitly requested missing capabilities stay documented for subsequent development, rather than blocking supported presentation work.
- Global separates default deterministic real-location overview from optional physical network association overlay; actual registered device markers/resource summaries and on-demand local matrix preserve stable IDs. Complete inter-location bundles use the existing all-relationship query and exact member references. Matrix cells show Connection counts, not interchangeable Cable counts. No Pod/name/coordinate inference or CMDB writes.
- Network columns derive from returned explicit roles, rather than always forcing four fixed role columns. Existing compatible server bundles retain members, bounded count widths and exact pair semantics. Selected bundles switch between structure, endpoint pairs and paginated members within the main canvas. Search leaves the structural query intact and highlights matching returned groups. Logical/operational layers honestly show missing projection states. Source metadata remains pinned; selection/viewport/layer state use URL/shared navigation. No new Drawer, visual tokens, dependencies or business API.
- TypeScript and targeted ESLint passed; focused tests 3 passed. Desktop real API checks at 1440×900 and 1920×1080 on existing test-b300 Revision 275c9e44-b611-4640-95f0-8347b63e1a98 covered stable group order on overlay, local exact members, bundle/pair drilldown and unavailable-layer URL reload; zero page errors/failed Topology requests. Temporary test session expired during a repeat check and was renewed; no project facts changed. Measured development samples and explicit unmeasured performance dimensions are in §14; no production SLO claimed.
- IMPORTANT: user correctly rejected calling the earlier small changes a completed redesign. This commit is a supported-data presentation slice, NOT acceptance of the entire requested redesign. Full upper location capture/navigation G01, explicit Fabric/Plane membership/types N02, logical/operational projections N09/N10, GPU-domain projection, formal Release callback assembly D03 and qualified Fabric/Provision lifecycle sources remain open. Current unknown verification/freshness and stale/conflict capability limits remain documented. Do not replace these with guessed groups, fake actual data or customer entry gates. Preserve existing Cabling/Trace/Rack and frozen CMDB core.

## 2026-11-12 — Topology redesign Stage A only; explicit approval required before implementation

- User stopped Global/Network feature expansion and required a two-stage correction: A = complete source reading, design understanding and implementation gap review; B = reimplementation only after explicit user confirmation. Do not treat earlier general development authorization as approval for B. No frontend/backend/API/schema change in this turn.
- Read all four actual 10-topology documents in full, both global UI authorities in full, relevant complete CMDB identity/query/temporal/authority and API/model chapters, shared Topology contract/governance and actual generated/query definitions. Actual source names/versions/authority and historical prototype limitations are recorded in existing docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md §15.1. topology(1).md is absent from /home/ubuntu/work; topology.md V3 is available and read, but equivalence is not assumed. Confirm source identity or reconcile the original before B.
- §15 contains the concrete requirement-to-source/current-code/remedy/acceptance matrix, distinct Global compound-location/matrix/external-bundle and Network type-aware skeleton/bundle/Bipartite structures, canonical field-to-glyph mappings, action/ID/version behavior, retain/refactor/remove boundaries and Planning acceptance. It is a proposal awaiting user review, not a second authoritative design system or a declaration of delivery.
- Concrete findings include: global cards replacing compound structure; rack_leaf branch disabled whenever not expanded; expanded Network defaults to aggregate role bundles rather than synchronized device-level relations; all role sets still share one role-column grammar; sidebar loses row/col/bundle/member scope. Existing matrix/member/Bipartite code and fixed queries are real and must be retained, but existence is not visual/workflow acceptance. Formal Fabric identity, upper hierarchy and evidence projection gaps remain recorded separately from missing customer data.
- Prior percentages and any implication that a5e115f completed the redesign are not acceptance evidence. Scope remains Planning; future Fabric/Provision producer development is recorded only. No business tests, migration, data writes or contract regeneration performed for this documentation review. Next action: obtain explicit confirmation of §15 and the original-source correspondence, then implement B within that approved scope.

## 2026-11-12 — Planning Global Hybrid / Network Flow reimplementation

- User explicitly directed implementation after the Stage A review. Global is now its own compound XYFlow location canvas with actual ancestor frames, rack/asset marks, inline Rack×Leaf and focused Server×Leaf matrices. Unknown upper location is a presentation lane, not a guessed Pod. Original per-rack KPI cards and duplicate unnamed pagination areas removed; original member, directory and endpoint capabilities retained. `global-structure.ts` separates canonical grouping/geometry from renderer. No room coordinates or CMDB writes.
- GPT-6.1 Sol medium implemented Network; root reviewed/corrected scope, URL and viewport behavior. New QueryNetwork.tsx + network-view-model.ts replace the generic QueryGraphs role-box renderer. Actual device/role skeleton, compatible server bundle routing, synchronized group expansion and in-canvas structure/local-member/12-row Bipartite/inventory modes all share exact selectors. No full-project ports/cables download, no Cartesian pairs, no bandwidth/health claims.
- Sidebar carries stable selections and member context; Global focus maps to a real Network root and an authorized project-local return URL restores Global. Fixed actual bugs: non-selectable compound node pointer events blocking child buttons; stale camera callback overwriting selection query parameters. Shared URL setter now merges live URL and programmatic camera updates do not overwrite user state. Source IDs, fact state, verification and full evidence are available in the existing single inspector with shared copy/date primitives. New Revision refresh clears old window cursors.
- Focused tsc/ESLint passed; four domain/state tests passed. Real test-b300 desktop workflow at 1440×900/1920×1080 passed matrix members, local scope, reload, Global→Network→return and Network endpoint pairs; zero page errors/ReactFlow warnings/failed Topology requests. Actual sample request/bytes/object/heap figures and unmeasured performance dimensions in docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md §16. These are development samples, not production SLO. All project data left intact.
- G01 upper-location capture, N02 actual Fabric/Plane identity and typed IB/NVLink projections, logical/operational query evidence, formal Release assembly and future producer cycles remain documented input/implementation boundaries. They are not asserted delivered and are not new gates on Planning physical records. Current source missing topology(1).md remains recorded; actual archived topology.md and user's explicit design prompt governed this implementation. No API/schema/migration or frozen CMDB model change; no other workspace redesign.

## 2026-11-12 — Global homepage follows existing DC/Rack levels; matrix becomes drilldown

- User rejected Pod/unknown-parent matrix as the default overview and authorized immediate DC → Rack → Device correction. QueryGlobal now uses RackMap domain nodes with actual device names/U placements, no Pod placeholder, no per-rack repeated GPU KPIs. Only actual datacenter ancestors receive a DC boundary; absent middle levels are skipped. Current snapshot upper-location projection gap remains recorded, never a Planning blocker or guessed location.
- Selecting a rack runs a scoped Q1 neighborhood instead of reusing the project's limited bundle page; genuine boundary racks, exact counterpart labels/counts and member refs remain usable. Members bind the neighborhood's rack root and pinned Revision. Original rack ordering preserved; lines route through schematic gutters. Network overlay can be toggled after rack selection. Matrix moved behind “核查连接”; Q2/Q3, directory, evidence, missing-end and other workspace functionality retained. No backend, contract or CMDB writes.
- New RackMap.tsx; QueryGlobal, global-i18n, Navigation updated. docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md §16.1 supersedes the earlier default-inline-matrix presentation. Browser checks on test-b300 covered both desktop sizes, rack selection, local matrix/members, return; no page errors. TypeScript and focused ESLint checked. Fresh rackmap camera URL avoids reusing the rejected matrix's viewport. User's other uncommitted files untouched.

## 2026-11-12 — Network Fabric Flow routing and progressive semantic bundles

- User rejected fan-out, crossing labels and routes through nodes; also requested modern public references. Consulted official Cisco Nexus Dashboard Insights, yWorks hierarchical demo and React Flow handles examples; no new library installed.
- QueryNetwork removes auto role expansion and inline edge labels. network-view-model uses single-column role tiers with clear gutters; adjacent/same-column/skipped-tier routes use separate empty corridors. Overview renders one compatible semantic class at a time; focused bundle/expanded role shows exact selected bundle while retaining structure. Independent shared Select shows endpoint names, true record counts/fact/media; “核查双端” uses existing Q3/Bipartite. Fixed camera namespace avoids stale previous layout positions. Other workspaces preserved.
- Fixed-width relationship encoding avoids bandwidth implications; planned/expected/observed/verified line styles and text remain distinct. MemberLinks now uses aligned per-Connection endpoint rows, no crossing fan-out caused by deduplicated endpoint positions; actual CI/Port IDs remain unchanged. All raw members remain server paginated, no full graph download or new facts.
- docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md §16.2 records mappings, reference links and limits. TypeScript/target ESLint checked; one focused orthogonal-route invariant test passed. Real test-b300 browser overview→Bipartite had 17 overview bundles, no page errors or failed Topology responses. No contract/backend/schema changes; explicit Fabric identity and typed logical/operational producer gaps remain existing recorded boundaries.

## 2026-11-12 — Network data loss fixes; prior completion claim withdrawn

- User correctly rejected partial GPU-server display, opaque host groups and missing OOB. Previous 0b049af is NOT full Network Architecture acceptance. User's §4.1–4.6 type-driven Fabric/Plane design remains authoritative; no generic Spine–Leaf renderer may claim to implement IB/NVLink/OOB/Storage without source-backed types/membership.
- Fixed actual projection defects: group_by=device now emits every server/switch CI; source_role preserves explicit oob-leaf/oob-spine and other original CMDB roles, while normalized role remains internal to existing matrix predicates. Raw roles also preserved in Connection endpoint assets. Scoped graph queries retain real boundary endpoints rather than discarding them before JOIN; main/boundary groups and primary counts remain separate under the same authorized Revision.
- Network no longer replaces 64 servers with host-group labels or filters out non-selected semantic classes. It reads the generated-client Q1 device summaries and selected-device incident bundles, renders all loaded individual CIs with native scrolling/role index, and keeps all actual incident bundles separately selectable. Existing Q3/Bipartite, evidence, search, count windows, stable IDs and fixed-version/root-bound member selectors retained. Network device/tier URL state and scope-change clearing updated. No CMDB writes or core/schema/API changes.
- Real test-b300 browser asserts 64 server + 30 switch nodes, including 6 OOB CIs; selected OOB has 24 real incident bundles and successful endpoint-pair consumption, no pageerror/Topology HTTP failure. API returns 94 device groups. TypeScript/target ESLint and one focused source-role/routing test passed; expanded existing Go integration assertions are not represented as a rerun of the full CMDB suite.
- Existing docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md §16.3 supersedes the data-hiding choices in §16.2. Formal Fabric/Plane identity/type/member projection is still missing from current TopologyNetworkScope contract (N02); role evidence is not a Fabric identity. Current output is confirmed Planning physical endpoint/role data, not complete type-specific Network Architecture. Record this boundary rather than inventing named networks or blocking physical records. Other workspaces and user dirty files preserved.

## 2026-11-12 — Planning Network Architecture v1.2 implementation

- User required sustained implementation, preserving typed Fabric Flow + Semantic Bundling + Bipartite rather than a generic three-box graph. Default is now NetworkOverview: actual role skeleton and rack containers with all 64 server CI markers and 30 switch markers (6 OOB) in test-b300. Device Connections remains a local drilldown, not the default project topology. Scoped role aggregation is server-side; exact counts and full Q3 selectors remain authoritative. Preview labels are canonical asset summaries, not guessed devices or another asset store.
- Existing Topology OpenAPI advanced to v1.2: network scope type/basis/support/Fabric-null/source/missing fields, actual parent rack CI, canonical per-group member previews and has_more. Groups+previews share a fair 200-object budget; max16 per group. Existing endpoints reused; generated TS client and Go HTTP models updated, standalone Go client generation/compile verified. Frozen CMDB schema/models/clients were not regenerated or redesigned.
- topology_network_scope.go classifies only stored interface purpose, connection technology, reviewed OOB roles and canonical NVLink relations. Role contexts stay partial with null Fabric ID. Unresolved multi-purpose contexts are isolated without declaring a valid physical Cable erroneous. Authorized asset/search/rack membership uses captured endpoints, interface purpose and original roles consistently. No name-based membership, data writes or new authorization gates. Context/cache/cursor versioning and scope changes preserve pinned-read semantics.
- Pure network-view-model functions own deterministic tier layout and orthogonal routes; NetworkOverview/NetworkMembers/NetworkHardware own presentation, while query hooks use generated clients. Numeric bundle badges use stable anchors outside node bodies; same-tier routes use empty row/column gaps. No curve fans, fake junctions or bandwidth/health claims. IB/management/storage use their own role semantics; NVLink reads existing fixed-revision components/relationships, not Ethernet adjacency. Existing single evidence inspector extended for those canonical IDs. Search highlights API IDs without hiding context. Global/Cabling/Trace/Rack functionality preserved.
- Current live test-b300: 20 groups + 94 previews under budget; real payload schema/format validation passed; 64 unique server IDs, 30 switches including 6 OOB; 1120 exact connection records through 36 bundles. Browser overview→members→OOB→device→pairs and 1440/1920 desktops had zero page errors/failed Topology requests. Geometry check: 36 orthogonal paths, no node-interior crossings, no clipped server labels. Six focused UI-domain tests, one Go descriptor test and 23 contract cases passed. Temporary auth session renewed when expired; no project facts/provider settings changed. No production SLO claimed.
- Read docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md §16.4 and shared TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md §11 next time; do not reopen all CMDB/GPU docs. Formal Fabric membership, purpose/technology enrichment, logical/operational sources and GPU-domain/source data are precisely recorded for supplementation/future producers. Current output is Planning physical engineering consumption, not a declaration that future Fabric/Provision/Acceptance or publication assembly is complete. D03 remains separate producer wiring, not a fake published release. Preserve user dirty files and do not push.


## 2026-11-13 — Five-workspace query execution baseline fixed before performance changes

- User requested the five view query conditions be settled first. Added §12 to existing shared TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md: common project/Revision/authorization/Planning boundary, actual Q1/Q2/Q3/Trace/Rack mappings, selection vs filtering, exact counts/member selectors, on-demand detail, cache keys and SQL optimization acceptance. No competing spec or new API parameter.
- Current default test-b300 Revision ae6d29df-5f7b-4470-a940-fc9ed708c818 showed Global ~17s, Network ~11s and Cabling ~13s request-settled development samples. API dominates; isolated context EXPLAIN exposed assets/ports CTE scans repeated for1120connections with rows1 estimates versus actual1234assets/2240ports. This is current-query evidence, not production SLO or proof of a specific statistics cause. Older pinned Revision timings cannot substitute for current project acceptance.
- Recorded repeated context computation, missing cheap hierarchy path and known Cabling search/member/filter defects as implementation differences, not new input gates. No SQL/frontend/schema/OpenAPI changes or test-suite reruns in this documentation task. Next: optimize the existing SQL against these fixed collections; retain exact current Revision membership/counts and validate one before/after critical path.


## 2026-11-13 — Rack-first canonical consumption contract for user review

- User changed the task to contract-only: use highest-density Rack consumption as the baseline shared by five workspaces. Added `10-topology/RACK-CONSUMPTION-CONTRACT.md` and companion CSV (559 field rows: 531 existing schema/nested/Release fields plus28 explicitly missing requirements). Status `0.1.0-review`; await user confirmation, do not implement API/schema/UI yet. Linked from existing shared input contract §13.
- Checked requested current domain/backend/API/catalog/GPU/temporal/authority/query/database and Kickoff scenario/Release/shared/global-design sources; documented actual files and hashes. `topology(1).md` is absent; actual archive `topology.md` read, equivalence awaits confirmation. Canonical target fields are not automatically existing runtime fields. No DB connection/data mutation or client generation in this task.
- Added object/relationship model, field owners/types/units/precision/null/required/revision/applicability/loading, Model vs Planning vs Actual separation, exact typed Mapping and cross-view subsets. Classified missing measured geometry/full-depth/0U/Room frame/breakout/TP/export/installation/power/freshness/confidence/changeset capabilities and the hardcoded placement u_validation=passed discrepancy; no fix authorized by this documentation task. Formal Release reader remains separate, not a new Planning gate.
- User supplied localhost8080/#topology demo; actually browsed its rack workspace, panels, Dual, Section and Gallery. §10.1 records useful progressive consumption and stable selection; synthetic counts/geometry/ports are not customer facts or implementation proof. Main canvas should present readable objects, not provenance text. Static dictionary/schema/path checks only; no broad tests, migrations, fabricated data or business code changes.


## 2026-11-13 — Rack-first Planning implementation and query execution rewrite

- User authorized implementation against localhost8080 demo interaction and approved Rack-first contract. Replaced QueryRacks with Gallery/Spatial/Front/Rear/Dual/Section/Room, stable U-sorted device tree and contextual Asset/Ports/Parts/Fit/Space/Power/Data tabs. New RackCanvas/RackInformation/RackRoom and rack-i18n reuse shared tokens/components and formal generated-client APIs. Optional selected Three.js0.187 is lazy/demand-rendered; no second renderer. Local placement draft(.5U),undo/save/export never write CMDB. Source facts are not synthetic, inferred panel coordinates or measured room geometry.
- Topology OpenAPI1.3: new lightweight authorized `/topology/context` for once-per-scope lifecycle/network catalog; data responses no longer rerun that catalog SQL. Added same-version Rack registered-GPU/port summaries, Node exact port/physical-component counts, paged Port summaries plus explicit Interface mappings. Exact port deep links supported. Root bundle/Go HTTP/TS client regenerated, standalone Topology Go client generated and compiled. Frozen CMDB OpenAPI hash/core models unchanged.
- SQL execution now uses applicable NOT MATERIALIZED narrow captured-member CTEs, page-scoped counts and selected-device root; Cable assets remain Cable facts rather than positioned equipment. Misestimated Revision/section correlation caused millions of repeated join comparisons: migration00048 adds extended statistics+ANALYZE; relevant existing period/version tables ANALYZEd in dev. Migration48 confirmed applied. No domain columns/tables added. Placement capacity missing now yields not_evaluable instead of unconditional passed.
- Real pinned test-b300 `ae6d29df-5f7b-4470-a940-fc9ed708c818`:20racks/64servers/30switches/2240ports/1120Connections preserved. Eight real response kinds passed current JSON Schema/format validation; Gallery/detail and exact port/member counts agree; Network bundle sum1120 and Matrix server axis64. This was targeted consumption verification, not a repeated full-CMDB/GPU-model audit. Extended existing integration helper assertions compile but the giant integration suite was not rerun. Go descriptor test, TS checks,targeted ESLint,OpenAPI lint and frontend build passed; build retains large-chunk warnings, including lazy Room engine.
- Real browser Spatial/Rear/Dual/Section/Gallery/Room inspected;1920workflow exercised local move/save/undo,SVG export,port URL reload and Expected components,with zero page errors/failed Topology API responses. A further real endpoint jump selected the exact remote rack/device, then switched to English with no page errors. Container node dependencies installed and frontend restarted; API running with migration48. Initial idle request samples0.13–0.78s; batch during dependency restart/compile0.12–2.82s; initial workspace3–6s. Not a production percentile/SLO or10000-connection benchmark.
- Existing Rack Contract now0.2 implementation baseline and571-row dictionary(543existing/nested/Release +28explicit missing). Shared input contract§14 and docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md§17 describe query scope,accuracy/performance and boundaries. Missing measured geometry/full_depth/0U/breakout/power/complete MIG-installation projection and formal Release reader stay documented for relevant producers, not new gates on known Planning facts. No future Fabric/Provision development,other workspace redesign,user dirty-file overwrite or push.


## 2026-11-13 — User-directed 8080 rack canvas replica and Cable drawing

- User explicitly required the demo's Spatial/Dual/Front/Rear/Section visual style and interactions. Earlier774df48 canvas was incomplete: white blocks and no Connection drawing were not the approved reference. Inspected live8080 prototype, captured five modes and reviewed its SVG/material grammar. Replaced RackCanvas with the actual reference cabinet rails/grid/parallel rear frame,blue-grey server/teal switch/violet selection/connection palette,open Section and paired Front/Rear. New `rack-canvas.css` is scoped to SVG materials,not a second app component/theme system. Current52U/10U model and real IDs/counts remain authoritative; no synthetic demo store/constants imported.
- Added background pan,fit/zoom,focus,selected-plane explosion,side reference,keyboard selection and .5U draft drag. Scope navigation moved to object column and shared zoom controls into canvas per demo. Existing shared controls/AppShell/business tabs/Planning Revision retained. Export now embeds computed font sizes/weights,material/stroke styles and explicit SVG dimensions.
- QueryRacks now passes exact existing Q3 Port/Connection/Cable data to canvas: selected Port's exact Cable members or explicit selected Connection; no arbitrary cached first-member line when Port is absent. Orthogonal association guide and device-range anchors link both endpoints; Front/Rear/Dual/Spatial preserve the same stable member. Clicking/Enter on guide selects Connection; remote card follows actual Rack/Asset/Port IDs or existing Cabling when position absent. Focus/explode offsets track rendered endpoints. Rear indexes selected-device port window,precise off-page selected Port and exact totals; right panel retains full paging. No full-project port/cable download,new API,CMDB writes,schema/migration or fact-state changes.
- Applied rack-visualization.md§4.2/4.3/5.2,existing Rack Consumption Contract and global shared component foundation; user's explicit demo-copy instruction controls drawing material appearance. Recorded mapping in existing Rack Contract§14.1 and delivery§17.1. Unknown actual panel anchors/depth/full-depth/site coordinates remain honest schematic boundaries,not display gates.
- Frontend build(TypeScript+Vite),target ESLint and scoped diff checks passed; existing large-chunk build warnings remain. Real test-b300 browser checked all five modes at1440,pan/fit/focus/explode/side toggles,Port→real Connection guide across Front/Rear/Dual,Spatial Cable selection,computed-style SVG export,remote rack/port jump and1920desktop. Successful endpoint workflow had zero page errors/failed Topology responses. Separate changed-interaction check verified pointer draft31→32.5U,half-U snapping,undo,keyboard+.5U and zero CMDB writes. Temporary UI session renewed on expiry; no project/provider settings/facts changed. Prototype synthetic data is not deployed. No broad backend/contract generation rerun for this frontend-only follow-up.


## 2026-11-13 — Rack readable U height without aspect distortion

- User reported overlapping labels and immediately rejected increasing only vertical geometry. Kept the demo's original12.8 logical-U/cabinet-width proportions and enlarged BOTH SVG dimensions at default1.25 drawing scale: actual default U height16px. Canvas scrolls rather than silently shrinking the entire rack; Fit explicitly restores an overview and Zoom restores readable scale. Shared zoom controls stay outside scrolling content; selected U/device is revealed after selection/view change.
- Shortened in-cabinet hostname text to keep the U badge separate(full identity remains in title/details). Small rear devices use a compact name and omit a second summary line when it cannot fit; actual counts remain in the panel. Colors,Cable behavior,CMDB facts/API untouched.
- TypeScript and targeted ESLint passed. Real1440px browser measured16px/U,checked name/U-badge bounds for network devices,Fit/Zoom switching and a server width/height ratio1.872(rectangular,unchanged diagram proportions). No backend/schema changes or broad test rerun.


## 2026-11-13 — Topology baseline pinned in root AGENTS.md

- User requested persistent agent guidance. Added current v1.3 OpenAPI/generated-client paths,Rack v0.2 field dictionary/shared query baseline,actual implementation locations,scope/revision/count/paging semantics,five-view/three-lifecycle boundaries,Demo rack interaction/proportion baseline and explicit remaining source gaps. Clearly states stable Planning baseline is not a declaration of complete formal freeze.
- Documentation only; no API/schema/business/UI changes or repeated runtime tests. Checked referenced files and versions. Existing user edits to AGENTS.md preserved; only the new baseline block is staged/committed with this handoff.


## 2026-11-13 — Rack module bug audit completed

- User requested comprehensive Rack bug check/fix while preserving approved demo style and contracts. Fixed9 documented categories in delivery§17.2: stale search/Back;implicit Rack key remount losing draft and device-filter carryover;save→undo→clear persistence/phantom undo/malformed local state;Dual rear draft-click wrong tab;stale owner overriding selected Asset;endpoint navigation selectors/trace starting at wrong side;empty project permanent loading/stacked placeholders;DPR2 Room canvas size;Room selection URL/scene lifetime.
- Main files:QueryRacks,RackCanvas,RackInformation,RackRoom,Workspace,endpoint jump inQueryShared,and bilingual copy. Root component now lasts project+Revision; actual canvas/draft stay Rack-scoped. No CMDB API/schema/generation/migration or backend changes; no new write command or scope gate. Existing visual material palette and16px/U rectangular proportions unchanged.
- Added opt-in read-only `tests/topology-rack.spec.ts`:real representative project for business interactions;explicit intercepted empty/403 cases;DPR2 Room selection/reload. Three scenarios passed in relevant runs; main workflow includes actual65-port switch pagination,exact Cable cross-rack navigation and current-Port physical Trace; asserts zero CMDB writes/page errors/failed Topology requests. Screenshot inspection performed. Current sample still1120Connections; not a productionSLO or future Fabric/Provision assertion. Temporary UI session/fixture stayed outside git; project/provider settings/facts unchanged.
- Reuse this regression for future Rack state fixes. Do not rerun full CMDB identity/relationship validation for page-only work. Contract baseline remains Topology OpenAPI1.3 and Rack consumption0.2,with existing source gaps retained rather than recast as new display gates. User dirty files preserved; no push.


## 2026-11-13 — Demo-based Physical Cabling and Link Tracing completed

- Rebuilt the two Planning workspaces against8080 interaction and topology.md§4.3–4.4/five-workspace§3.3–3.4,using real generated-client reads. Cabling:explicit Server×Switch/default and other approved axes,global server ordering before independent axis windows,exact-cell→BioFabric→Inventory,registered Port panel/counts/capabilities,excluded/incomplete entries,view preferences and explicit paginated/cancellable CSV. Trace:searchable shared device/registered Port picker,compact Metro physical segment,explicit candidate selection,independent device branch tree and engineering fact table;full evidence only on inspection. No demo store,device-name/quantity assumptions or inferred forwarding.
- Topology OpenAPI1.4 compatible additions:Q2order_by/axis metadata,Q3exact cable_id,Q4documented root boundary and typed origin(supports registered no-record Port). Generated root GoHTTP/TS and compiled standalone Go Client. CMDB frozen yaml hash unchanged;no domain/schema/migration changes. Shared contract§15 and delivery§18 record exact semantics,gaps,acceptance and screenshots. AGENTS baseline version/path references updated only for this increment;pre-existing user edits preserved.
- Fixed major repeated endpoint revision_member scans by materializing narrow captured asset/placement/Port indexes once. Typed Interface/Port purpose index avoids future per-connection full interface scans. Exact Connection/Cable/asset/Port restrictions precede evidence enrichment. No statistical truncation or hidden matrix requests. Same1120-Connection sample association query~1847→54ms;matrix pages~142–206ms;9-Port read~107ms. Not10k/productionSLO evidence.
- Central navigation now updates actual project workspace paths,retains stable IDs/fixed Revision,clears incompatible cursors and supports safe non-nested return_to. Shared endpoint links start from the real available endpoint and restore exact rack/owner/Port. Rack drawing/style/geometry/drafts retained.
- Passed new read-only browser workflow and API-window/filter/origin/scope tests;existing Rack main regression passed. Go cmdb/httpapi tests,23Schema cases,GoClient compile,TypeScript,targeted ESLint,productionbuild passed. Existing31conditionalSchema lint warnings and large-chunk warnings remain. Final evidence/QA links are in delivery§18;no repeated full-CMDB/GPU audit. Later producer/FIB/patch-through/freshness/panel-geometry gaps are documented,not Planning gates. User data/provider settings unchanged;test session and generation scratch files remain outside git. No push.


## 2026-11-13 — BioFabric corrected to original design

- User correctly rejected prior implementation. Re-read topology.md§4.3 and five-workspace§3.3:onePhysicalPort/row,oneCable/column,sticky readable labels,numbered columns/exact members,independently selectable endpoints. Removed old Connection-column renderer. New BioFabric/biofabric-model preserve canonical identities;distinct pairs/partial previews never imply a continuous Cable. Endpoint selection no longer mutates dataset owner/Port filters. Device/matrix/rack scope precedes port indexing;no guessedPod or random all-project drawing.
- Q3view=cables(OpenAPI1.4.1) selects uniqueCable windows≤24 and≤4typed member previews/column. column_total vs fullConnection coverage are distinct;full members use existing exactQ3with independent bio_member_cursor. Shared eligibilitySQL extracted for ordinary,Cable and bundle reads;no parallelstore/API/coremodel/migration. Scope/revision/auth and exactselector semantics retained.
- Focused model/browser checks and Cabling/Trace API/UI regression passed;Go cmdb/httpapi,TS,ESLint,Schema and generation/build verified. Same1120-Cable example windows~221–318ms/~155KB;not10kSLO. Sharedcontract§16/delivery§18.1 correct prior interpretation and insufficient acceptance. Updated real screenshot;preserved user dirty changes. No push.

## 2026-11-13 — Global / Network dedicated Planning projections and visualization

- Rebuilt Global as location-first actual Rack composition, explicit local Server×Leaf matrix/directory and opt-in location relationships. Current captured source has no canonical upper DC/Region/Pod projection; no fabricated parent grouping. Global default reads neither Ports nor Connections. Network uses actual type/role frames, compatible semantic bundles and orthogonal group-boundary routing, Rack expansion, full paginated device directory and exact Bipartite members; no all-device fan curves, mandatory three-role schema, name-based plane inference or fake Fabric identities. OOB stays separate and discoverable; registered64 servers are counted before windows, not truncated to a preview.
- Topology OpenAPI1.5 adds dedicated GET `/topology/global` and `/topology/network`, preserving original typed response/canonical entities and `/connections` member expansion. Lightweight context skips duplicated network catalogue work. New `topology_overview*.go`/`topology_network_overview.go` implement narrow captured indexes and page-first evidence enrichment; existing Rack/Cabling/Trace routes preserved. No migration, CMDB model change or independent store. Sharedcontract§17/delivery§19 and rootAGENTS baseline record execution, missing producers/projections and future entrypoints.
- Fixed during implementation: invalid aggregate SQL on Rack expansion; excessive placement evidence in directory; member network scope overwritten by a newly selected default plane during cross-view navigation; network translation registration; async map ResizeObserver mounting; device roster/footer overlap. Role-boundary brackets are presentation geometry and avoid implying that a listed Leaf row is individually paired to a Rack row. Media/technology categories remain separate; line width is constant and counts are exact Connection records.
- Representative read-only SQL plans:Global~16ms without Port/Connection relation scans,Network~138ms,Rack expansion~92ms; actual sections materialized once rather than rescanned per rendered node. Actual test-b300 source:20Rack,64Server,30Switch,1120Connection;unclassified1024 and OOB96. No production/10k/concurrencySLO claim. Go plan test is opt-in and never creates/changes project facts.
- Focused real API/browser workflow covers independent cursors, exact bundle counts/members, matrix/local relationships, refresh/URL restoration, OOB and Rack expansion at1440/1920; Cabling/Trace two regressions passed. Source/API/client generation and final verification details/screenshots reside in delivery§19 and docs/qa/topology-overviews. User changes preserved; no push. Future Fabric/Provision deliveries, canonical upper-location/Fabric identity and qualified logical/operational read projections remain recorded gaps, not Planning gates.
