# 测试体系与 Phase A 基线

## 本轮实测

| 检查 | 状态 | 实际范围 |
| --- | --- | --- |
| Web 与 API readiness | 通过 | 本地 8999 页面及 8082 API readiness HTTP 200 |
| 浏览器真实工作区 | 通过所测读取，复现 UX 缺陷 | 单一 Chromium、双入口 B300 模拟工程、29 次代表访问。首轮 25 次中 232 个浏览器 API 响应，无失败或页面异常，补查涵盖 Fleet、精确 Installed 与精确网络验收。见 [前端评审](FRONTEND-UX-REVIEW.md) |
| 契约目录与版本入口 | 通过 | `python3 scripts/check-contract-layout.py` 的 22 个迁移映射与链接，`node scripts/sync-openapi-entries.mjs --check` 共 10 模块 |
| Topology 契约 Schema | 通过 | `python3 scripts/check-topology-contract.py` 23 个正反例 |
| 模块 OpenAPI lint | **基线失败** | `npm run api:lint` 退出 1，2 error 均与 Validation 未解析会话方案有关，132 warning。Fabric 单文件 Redocly lint 通过，6 warning。详见 ENG-01 |
| Go 服务装配 | 通过编译 | `(cd services/api && GOMAXPROCS=2 go test -p 1 ./cmd/server -run '^$' -count=1)`，未提交后端源码仍在原位 |
| Lifecycle 确切交付 | 通过所选用例 | `(cd services/api && GOMAXPROCS=2 go test -p 1 ./internal/lifecycle -run 'Test(DeliveryScopeKeepsItsPublishedPlanningRevision\|Page)' -count=1)` |
| Kickoff 规划主要不变量 | 通过所选用例 | `(cd services/api && GOMAXPROCS=2 go test -p 1 ./internal/kickoff/planning -run 'Test(SpacePowerAndDeterminism\|LargeNetworkExpansion\|CableSkuConsolidationAndPinnedRecalculation\|CableSpatialEnvelopeAndCatalogQuantity)' -count=1)` |
| 工作区 diff | 既有差异 | `git diff --check` 报于 5 个既有设计文件 EOF 空行。保留原改动 |
| Web 全量 Lint 与 TypeScript | 未完成 | 宿主 `npm run lint` 在全仓 ESLint 阶段运行约 2 分钟并占约 3 GiB，主动停止，未进入 TypeScript。用锁定 npm 的隔离环境或现有 Compose 工具链按变更范围复验 |
| 全量 CI、race、构建、迁移端到端、写入/硬件 | 未执行 | 既有证据按下节复用。现行 `check-generated.sh` 调生成器会写工作区，故本轮没有运行它。真实设备能力仍有现场边界 |

## 有效保护与缺口

| 测试面 | 实际证据与用途 | 建议 |
| --- | --- | --- |
| Go 领域、权限和版本 | [CMDB 双时态与 CI 测试](../../services/api/internal/cmdb/service_test.go)、[Validation delivery](../../services/api/internal/lifecycle/delivery_baselines_test.go)、[Fabric 集成](../../services/api/internal/fabric/integration_test.go) 等包含真实领域断言，不以代码量作为质量 | 保留。等价重构沿受影响包跑 targeted case，加同版数据或消费者验证 |
| 数据库、迁移、对象存储 | [test-integration.sh](../../scripts/test-integration.sh#L4) 建随机临时数据库，迁移和 Go race 后清理。正式开发 Compose 存在固定容器或卷 | 下一阶段用隔离环境复验受影响路径。禁止直接把迁移验证指向用户数据库或复制已运行的沙箱数据 |
| 浏览器回归入口 | [CI](../../.github/workflows/ci.yml#L24) 等旧端口，[Phase 1](../../tests/phase1-workflows.spec.ts#L80) 和 [Phase 2](../../tests/phase2.spec.ts#L34) 有旧租户与项目入口。多个具体测试有独立 UI 上下文与数据 env，CI 当前只配通用测试账号 | 修复真实工作流和配置后重跑已有测试。不要把跳过的页算通过。缺 fixture 的模块沿现有带快照验收记录执行 |
| TypeScript 行为测试 | 根 `test:ui` 仅 Playwright。 [Fabric 命令](../../tests/fabric-command-modules.test.ts)、[Flows 文档](../../tests/flows-document.test.ts) 等用 Node 测试框架，有内容级而非截图断言 | 保留测试，文档注明独立入口。按选中变化运行，避免重复运行同一个覆盖项 |
| Provision 采集 | [Python baseline collector](../../tests/provision/test_baseline_collector.py) 验证实际解析等语义。未在当前 CI 统一调用 | 保留已有脚本。字段映射修改时运行；不将单元模拟证据作为真机验收 |
| 设备执行与交付 | [双入口 SIM](../qa/b300-dual-entry-sim/README.md) 对账 52 台交换机、96 台装机与 768 张模拟登记 GPU。原生 Kestra、ZTP/PXE、现场设备证据为独立层 | 复用明确项目、版本、回执的结果。实物链路、生产 ASIC、NCCL/网络长稳、NVL72 全链路现场与部分角色/复验路径仍待安排 |
| 一次性证据 | [Flows E2E 脚本](../../tests/flows/) 与 [历史 QA](../qa/) 中混有可重跑业务测试与其本地生成物 | 仅按可证明重建、无生产或验收引用的缓存输出加入清理。没有满足删除条件的业务测试 |

受影响的实施回归顺序为模块单测、正式输入输出、实际消费、必要的浏览器动作。汇总 lint、生成和构建按批只跑一次。当前部署的 exact SHA 无可用运行标记，浏览器证据以本地服务与固定数据回执标识，不能把所有 UI 结果精确归因于某个构建产物。
