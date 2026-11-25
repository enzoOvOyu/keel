# Keel V2

Keel 服务于 GPU 数据中心的工程开局、网络与装机实施、交付核验。Kickoff 将确认的项目数据写入 CMDB 并固定交接版本。Fabric 和 Provision 把已核验的现场结果写回 CMDB。Topology 与交付核验据此读取精确的规划或实际证据。

- [开发约定](AGENTS.md) · [接手指引](keel-v2-master-spec/CODEX-START-HERE.md) · [当前交接与验收边界](HANDOFF.md)
- [文档权威索引](keel-v2-master-spec/00-master/DOCUMENT-INDEX-AND-AUTHORITY.md) · [契约总表](contracts/README.md) · [模块实现地图](docs/quality-review/MODULE-IMPLEMENTATION-MAP.md)

## 本地启动

需要 Git 和 Docker Compose。宿主机运行检查需要 Node 22.14+、npm、Go 1.24.10+ 与 Python 3。

```sh
./scripts/init-dev-env.py          # 首次生成开发凭证，保留已有 .env
./scripts/dev-up.sh                # 启动核心环境，后端自动运行迁移
./scripts/bootstrap-admin.py      # 首次创建本地管理员
./scripts/dev-status.sh
```

打开 [本地应用](http://localhost:8999)。本地管理员的首次登录凭据保存在 Git 忽略的 `infra/dev/.env.bootstrap`。登录后从工程驾驶舱进入授权项目。通过 [后端健康](http://localhost:8082/api/v1/health) 和 [后端就绪](http://localhost:8082/api/v1/readiness) 检查服务。

```sh
./scripts/dev-up.sh --all          # 同时恢复本地已配置的辅助服务
./scripts/dev-logs.sh backend
./scripts/dev-down.sh              # 停止核心环境，保留数据卷
```

首次构建可能需要下载依赖。端口、代理、辅助服务与 Provision PXE 工件配置见 [开发环境](infra/dev/README.md)。

## 常用检查

```sh
npm ci
./scripts/check.sh                # 格式、lint、OpenAPI、生成漂移、Go vet/race 与前端构建
./scripts/test-integration.sh      # 迁移隔离数据库并执行 Go 集成测试
npx playwright install chromium
npm run test:ui                   # 按测试提供 UI_TEST_* 及所需 QA 数据
python3 scripts/check-logs.py      # 验证 API 到 Collector 和 Loki 的请求追踪
```

Playwright 默认使用 `http://localhost:8999`，可用 `UI_BASE_URL` 指定已启动的独立验收环境。涉及创建、授权或修改数据的用例使用独立测试账号与项目。生成检查会重新生成并比对产物，在含其他改动的工作区执行前先核对生成范围。模块专项检查和实测记录见 [当前交接](HANDOFF.md)。流水线入口见 [CI](.github/workflows/ci.yml)。

## 仓库入口

| 位置 | 内容 |
| --- | --- |
| [services/api](services/api/) | Go 模块化单体、领域服务与平台集成 |
| [apps/web](apps/web/) · [packages/ui](packages/ui/) | React 工程工作区与共享 UI |
| [contracts](contracts/) | 正式 OpenAPI、消费契约、Schema 与数据约束 |
| [packages/api-client](packages/api-client/) · [packages/contracts](packages/contracts/) | 共享请求客户端、生成类型与打包契约 |
| [db](db/) | PostgreSQL goose 迁移、sqlc 查询 |
| [infra/dev](infra/dev/) · [scripts](scripts/) | 本地运行配置、启动与验收工具 |
| [keel-v2-master-spec](keel-v2-master-spec/) | 架构决策、产品及领域设计与历史参考 |
| [docs/qa](docs/qa/) · [docs/quality-review](docs/quality-review/) | 模块验收、质量审查及回归证据 |

## 常见排查

- 页面无法打开时，先用 `./scripts/dev-status.sh` 与 `./scripts/dev-logs.sh backend` 确认容器及 API 就绪，再核对 Web 宿主端口与代理。手动运行 `npm run dev` 时，Vite 默认将 API 请求代理到宿主机 `8082`。 [开发环境](infra/dev/README.md)
- 首次登录使用本地 bootstrap 凭据。通过反向代理使用 OIDC 或邀请链接时，配置实际访问地址 `KEEL_PUBLIC_URL`，并保留原始请求 Host。 [开发环境](infra/dev/README.md) · [账号与登录](keel-v2-master-spec/02-login-admin-rbac/LOGIN-ADMIN-RBAC.md)
- 数据库迁移与集成测试走本仓库脚本。升级现有开发环境前用 `./scripts/dev-status.sh` 核对实际实例。部署权限、秘密管理和现场验收见 [技术基础](keel-v2-master-spec/01-platform-foundation/TECHNICAL-FOUNDATION.md) 与 [当前交接](HANDOFF.md#当前缺口与验收边界)。
