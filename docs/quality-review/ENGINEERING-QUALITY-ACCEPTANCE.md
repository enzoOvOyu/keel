# 工程质量验收

基线为 Phase A `ffffd3f` 和 Phase B `dd2600c`。本轮关闭 Validation 会话引用错误，完成 Phase C 入口收口，并对受影响路径做 Phase D 验收。现场硬件与生产容量仍按各模块验收范围记录。

## 正式契约与文档位置

| 内容 | 正式入口 |
| --- | --- |
| Validation HTTP 会话引用 | [validation.yaml](../../contracts/openapi/validation.yaml) 引用 [identity.yaml](../../contracts/openapi/identity.yaml) 的现有会话定义。模块仍为 `0.4.0`，实际 Cookie、请求、权限与签收接口沿原行为 |
| 正式 API、Schema 与数据约束 | [contracts/README.md](../../contracts/README.md) 定位源。Go、TypeScript、打包契约及 sqlc 使用原生成位置 |
| 当前开发与运行 | [AGENTS.md](../../AGENTS.md)、[README.md](../../README.md)、[HANDOFF.md](../../HANDOFF.md) |
| 产品与领域权威 | [按任务接手](../../keel-v2-master-spec/CODEX-START-HERE.md) 和 [唯一文档权威索引](../../keel-v2-master-spec/00-master/DOCUMENT-INDEX-AND-AUTHORITY.md)。早期阶段与旧实现入口按历史用途保留 |
| 质量治理记录 | [Phase A 工程总览](ENGINEERING-OVERVIEW.md)、[Phase B 实施与证据](CLEANUP-CHANGELOG.md) 和本页。模块验收原记录沿 `docs/qa/` |

Phase C 核对了导航、权威入口、内部链接与锚点。原有未提交文档和代码仍保留。当前工作区中设计包旧 AGENTS 的正文保留，并标注为历史约束；该本地文件未纳入提交。

## Phase D 实测

| 检查 | 结果 | 范围 |
| --- | --- | --- |
| OpenAPI lint | 通过 | `npm run api:lint` 退出 0，剩余 132 条既有 warning。修复前的两个错误消失 |
| 生成与漂移 | 通过 | `./scripts/generate.sh` 与 `./scripts/check-generated.sh` 均通过。已生成的 Go、TS、Schema 和打包产物无差异。可执行服务无需因引用换址改动 |
| 契约与 Topology Schema | 通过 | 正文与路径迁移校验 22 项，Topology 正反例 23 项。设计包未增加平行契约 |
| 引导、权限与精确签收 | 通过 | Playwright Chromium，1440×900，现有 B300 模拟。无会话对列表与精确报告均为 401；登录和工程上下文 200。驾驶舱打开 `01a212cc-db1d-7020-8397-616e83a3dedf`，报告显示装机签收和 32/32、64/64 对账。 [浏览器记录](phase-d-evidence/browser-summary.json) · [签收截图](phase-d-evidence/validation-acceptance-1440.png) |
| 固定版本与实施模块 | 通过 | Topology 66 个规划资产 → 精确装机回执及 32 台装机设备 → 返回原规划。Fabric 原变更集命令结果与 Provision 原批次 32 台模拟安装结果可读。实际 HTTP 读取为 200，无 JS 错误及业务写入。 [浏览器记录](phase-d-evidence/browser-summary.json) |
| Web 类型与生产构建 | 通过 | 在当前前端容器执行 `npm run build`，TypeScript 与 Vite 构建成功。保留包体积和 Flows Library 重复加载路径的既有构建提示 |
| Go 源格式 | 通过 | `gofmt -l services/api` 无输出 |
| Go vet 与隔离库迁移 | 通过 | `go vet ./...` 退出 0。新建测试数据库迁移到 99，测试结束清理 |
| Go 集成与 race | 基线失败 | CMDB、Fabric、Flows、Provision、Validation 等包通过。Kickoff 4 组失败用 Phase A 原提交与独立数据库全部复现。 [运行及复现摘要](phase-d-evidence/go-regression-summary.txt) |
| 日志链路 | 通过 | `python3 scripts/check-logs.py` 在本地证实同一个 request ID 从 API 经 OpenTelemetry Collector 到 Loki |
| Phase B 专项回归 | 复用 | B300/NVL72 数据对账、Worker 独立库、4 项平台及项目交互用例、10 项 Topology 用例、CMDB 资产和 Kickoff 资料来源实屏有现存证据。 [Phase B](CLEANUP-CHANGELOG.md) |
| 全仓 Web ESLint | 基线失败 | 两个既有错误，分别是 [Fabric ZTP](../../apps/web/src/features/fabric/ZTP.tsx#L30) 的未用导入和 [Provision HardwareBatch](../../apps/web/src/features/provision/HardwareBatch.tsx#L201) 的冗余布尔转换。对照 Phase A，这两个文件未改动。生产构建的类型检查通过 |
| 仓库全量格式检查 | 基线失败 | 既有格式债务。对照 Phase A 版本与开工前工作区，警告均有既有来源。治理范围未批量格式化 |
| 真机与生产规模 | 未执行 | 本轮使用模拟及隔离环境。现场设备、物理链路、生产并发与容量沿 [HANDOFF 边界](../../HANDOFF.md#当前缺口与验收边界) |

## 保留的基线问题

- Kickoff 交互测试的旧机柜输入缺少可用功率，服务按现行要求返回 `RACK_POWER_REQUIRED`。 [夹具](../../services/api/internal/kickoff/interactive_test.go#L274) · [输入约束](../../services/api/internal/kickoff/planning_workspace.go#L119)
- Knowledge Pack 回包含 `semantic_probe_covered`，现行 Kickoff Schema 拒绝该附加字段。两组知识引用测试另缺同一隔离库中适用的已获批资料。均在 Phase A 原提交复现。 [响应构造](../../services/api/internal/kickoff/knowledge/pack.go#L227) · [引用测试](../../services/api/internal/kickoff/skill/planning_knowledge_test.go#L71)

Phase D 已完成本轮验收与差异归因。全仓质量流水线仍有上述基线欠项。保留原契约、有效测试断言和格式检查规则。
