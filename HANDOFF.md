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
