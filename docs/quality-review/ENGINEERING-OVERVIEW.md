# Keel 工程架构与 Phase A 评审

审计基线为本地 `master`，HEAD `6dcc734`。GitHub `main` 上一次成功推送到该提交。开工时已有 52 条工作区状态记录，涉及契约说明、设计包、Kickoff 代码、样本和本地生成物。这些内容按用户工作区保留。对版本差异分别注明来自提交、工作区、运行环境或已有 QA。当前轮只交付审计文档，代码、契约、配置与项目数据供后续阶段使用。

## 架构图

```mermaid
flowchart LR
  Web["React 工作台<br/>账号、授权项目、部署上下文"]
  HTTP["生成类型与统一 API 客户端<br/>Go 路由、IAM、项目服务"]
  K["Kickoff<br/>资料识别 / 交互规划"]
  C["CMDB<br/>CI、型号、IPAM、Revision"]
  T["Topology / Fleet<br/>固定版本工程投影 / 授权设备读取"]
  F["Fabric<br/>网络实施与交付"]
  P["Provision<br/>装机、回采与交付"]
  X["Flows<br/>工程任务及逐目标结果"]
  V["Validation<br/>比较、测试、固定证据与签收"]
  G["AI Gateway / Knowledge / RAGFlow"]
  E["Kestra / Kea / Redfish 及设备"]
  D[("PostgreSQL<br/>模块所有的数据和后台任务")]
  S[("S3 / MinIO<br/>资料、镜像引用和执行工件")]
  Web --> HTTP
  HTTP --> K & C & F & P & X & V
  K -->|"已采用方案与源证据"| C
  K -->|"固定 Release、消费回执"| F & P & T
  C -->|"工程投影"| T
  C -->|"授权固定输入"| F & P
  F & P -->|"已审核实际事实"| C
  F & P & V -->|"固定脚本版本、独立目标参数"| X
  X -->|"执行与逐目标回执"| E
  F & P -->|"交付版本与证据"| V
  C -->|"按范围读取事实"| V
  K & F & X -->|"辅助分析"| G
  K & X & P --> S
  HTTP & K & C & F & P & X & V --> D
```

- 前端以 React、Vite、React Router 和 TanStack Query 组织。实际路由入口是 [App.tsx](../../apps/web/src/App.tsx)，共享工作台和 Topbar 由 [Workspace](../../apps/web/src/features/admin/Workspace.tsx#L491) 组合 [共享 UI](../../packages/ui/src/)。[main.tsx](../../apps/web/src/main.tsx#L14) 按项目隔离 QueryClient，项目导航适配器和生成 API 客户端分别处理 URL 与作用域请求头。Fleet 的查询和导航分别取范围。
- Go 模块化单体。 [main.go](../../services/api/cmd/server/main.go#L166) 形成应用服务依赖，[HTTP 注册](../../services/api/cmd/server/main.go#L343) 经 IAM 统一。PostgreSQL 用 pgx/v5、goose 和 sqlc。CMDB 使用 SQLC 与手写查询，其他模块保留各自的业务表和事务。
- 通用后台任务由 Go Worker 持有状态、租约和项目范围。设备和脚本执行由 Flows 映射到 Kestra，Fabric 原生 Kea 纳管和 Provision PXE／Redfish 有各自界面与适配。工件存储和审计沿已存在的平台服务。AI 返回建议或候选，工程确认与写入留在确定性服务。

## 关键链路与边界

| 场景 | 工程约束 | 运行证据 |
| --- | --- | --- |
| 开局到消费 | 同一项目仅一种开局，按稳定 CI 确认入库。Release 与 CMDB Revision、准备结果、回执绑定 | [双入口 B300](../qa/b300-dual-entry-sim/README.md)、[识别六表](../qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md) |
| 网络与装机 | Fabric 消费网络输入，多设备各有命令与结果。Provision 从固定清单按批次建机、回采。实际写入保持规划和预期，回执指向实际 Revision | [Fabric 首族](../qa/fabric-completion/)、[装机和硬件](../qa/nextstage/README.md) |
| 工程态浏览 | Topology 五视图按独立专用查询消费固定版本。Fleet 的可见 CI 由授权范围决定，包含类型差异 | [Topology 快照](../qa/topology-snapshots/)、[Fleet 验收](../qa/nextstage/README.md#fleet-入口导航回归) |
| 交付验收 | Validation 的比较、测量、签收精确绑定对象成员、规划、实际 Revision 与证据，保存历史 | [B300 交付复测](../qa/b300-dual-entry-sim/README.md#交付验收续测) |

同一链路已在本地模拟闭环的部分可复用。已通过的软件路径、尚待现场的硬件能力和运行覆盖见 [测试健康](TEST-HEALTH-REVIEW.md)。

## 文档权威与接手路径

| 资料 | 当前角色 | Phase C 拟处理 |
| --- | --- | --- |
| [AGENTS.md](../../AGENTS.md) | 仓库长期开发约束，当前任务从此和对应交接进入 | 保持短入口，兼容用户已编辑内容 |
| [HANDOFF.md](../../HANDOFF.md) | 当前交付、证据、缺口 | 第 5 行迁移 `00095` 与同文 Validation 段及真实 `00099` 冲突，改为可验证摘要 |
| [CODEX-START-HERE.md](../../keel-v2-master-spec/CODEX-START-HERE.md#L26) | 设计包入口，当前含 Greenfield 与仅 Phase 0 旧说明 | 改为按任务最小导航，Phase 0 保留历史 |
| [README.md](../../README.md) | 本地环境与操作命令 | 顶部 Phase 1、底部旧流程与当前范围核对。复用当前 dev 文档 |
| [文档权威索引](../../keel-v2-master-spec/00-master/DOCUMENT-INDEX-AND-AUTHORITY.md)、[包清单](../../keel-v2-master-spec/MANIFEST.json) | ADR、专业设计与历史依据的归类 | 以实际模块入口重新标注 Active / Historical，修复失效链接及兼容入口 |
| [正式契约总表](../../contracts/README.md)、[治理](../../contracts/governance/API-CONTRACT-GOVERNANCE.md) | HTTP、Schema、消费与数据规则定位。[现有操作清单](../../contracts/governance/ACTIVE-MODULE-API-INVENTORY.md)说明覆盖 | 正式正文各归原目录。旧引用和草案注明，操作覆盖与实测结果独立 |
| [Design System](../../keel-v2-master-spec/01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md)、[Component Stack](../../keel-v2-master-spec/01-platform-foundation/COMPONENT-STACK-AND-REUSE.md) | 全局视觉与组件基础，领域设计细化任务与图形 | 与已接受项目 ADR 对齐术语。当前根目录未跟踪 UI/UX 实施标准作为待确认输入 |

日常路径为 AGENTS → HANDOFF 相关模块 → 正式契约与当前领域规范。Phase A 通过索引和清单盘点设计体系，按发现的冲突、有效消费者及本次设计页面读取相关原文。完整入口见 [模块实现地图](MODULE-IMPLEMENTATION-MAP.md)，逐操作见 [API 与数据契约](API-AND-DATA-CONTRACT-INVENTORY.md)。

### 按设计族定位

| 设计族 | 使用顺序与冲突处置 |
| --- | --- |
| 00 总纲、ADR | 已接受 ADR 定产品和架构语义。全局产品、平台工程和阶段验收提供产品边界。旧 Greenfield 入口和早期状态不推翻已批准后续实现 |
| 01 平台与 02 账号 | 平台基础与 UI 三层权威，身份和 Guard 以已批准项目隔离 ADR、权限字典及当前 OpenAPI 为准。文档提到的用户可见租户选择和旧 AI 门禁有新决定覆盖 |
| 03 项目 | 项目领域文件说明归属和部署。URL 与请求约束按 ADR。当前驾驶舱实际由根路由解析项目再进入项目总览，优先复用已确认入口 |
| 04 CMDB | [模块清单](../../keel-v2-master-spec/04-cmdb/MANIFEST.json) 定位 Canonical、GPU Identity、关系、时态、权限、查询与数据库。各自定义不同层。CMDB Summary 可用作导航，新增工作区条目不能替代冻结契约 |
| 05 Kickoff | [开局实施计划](../KICKOFF-DEVELOPMENT-IMPLEMENTATION-PLAN.md)、领域、Ingestion、Skill、三场景和 UX 分工。实际发布语义、候选 Schema 和请求来自 contracts。RAGFlow 任务书补充已交付实现，历史迁移计划保留去向 |
| 06 共享契约与兼容目录 | 每个旧文件按契约迁移总表与入口判断。正式文档与机器 Schema 在根 contracts，旧路径仅指向现行正文；避免增补第二套模板 |
| 07 引用、09 早期模块设计 | 行业资料、历史样品是参考。Fabric、Provision、Flows 的路径与验收已发展，按当前正式 OpenAPI、已确认 Taskbook 和 HANDOFF 判断。权威索引 §4 对三模块的「Next」标记已过时 |
| 10 Topology | [五视图](../../keel-v2-master-spec/10-topology/TOPOLOGY-FIVE-WORKSPACES.md) 与 [当前路线](../../keel-v2-master-spec/10-topology/IMPLEMENTATION-PLAN.md) 负责产品交互，消费和字段由根 contracts 管理，历史原型仅用于呈现参考 |
| 后续 Taskbook 与 Validation | 当前任务书定义受授权实施范围。专业验收工作台沿 [现有设计](../../contracts/design/validation/DELIVERY-WORKBENCH-UX-PROPOSAL.md) 及当前验证契约。运行证据从 QA 找实际项目、范围及快照 |

## 实施范围提请确认

| 建议范围 | 接受标准 |
| --- | --- |
| 优先修检验链与实屏错误 | CI 与浏览器共用启动地址，测试走真实账号和项目 UI。驾驶舱和 Installed 入口由已有固定交付证据驱动，保留历史和无权限场景 |
| 代码优化 | 先做线缆端口重复索引等有固定输入输出的变更。Flows 终态列表先量调用量再决定优化。后台错误诊断沿已有日志 |
| 前端产品统一 | 共享壳、驾驶舱、CMDB 资源清单、Fabric 实施工作台和 Topology 画布为第一批。确认后逐组应用，保留冻结业务和专业画布 |
| 文档与清理 | 修正权威入口和过时状态。按清理清单先处理可重建且无消费者的产物，保留仍在用的兼容路由、测试与数据 |
| 另待确认 | Validation OpenAPI 的同义引用修正、Fabric YAML 锚改名、未注册契约的处置、IPAM 无固定对应的证据判定。容量和现场硬件能力单独验收 |

实施项见 [代码审查](CODE-QUALITY-REVIEW.md)、[前端产品方案](FRONTEND-UX-REVIEW.md) 和 [清理候选](CLEANUP-CANDIDATES.md)。
