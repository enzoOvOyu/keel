# Kickoff Product Summary — Navigation Only

This file is a concise overview, not an independent implementation contract. Use:
- `02-ingestion/INGESTION-PIPELINE.md`
- `03-scenarios/SCENARIO-SPECIFICATIONS.md`
- `03-scenarios/PROVISIONING-CONSUMPTION-SCENARIO.md`
- `04-agent-skill/SKILL.md`
- `04-agent-skill/SKILL-INVOCATION-MATRIX.md`
- `05-api/API-AND-EVENT-CONTRACTS.md`
- `06-ux/INTERACTION-FLOWS-DETAILED.md`
- `06-ux/UX-INTERACTION-STANDARDS.md`
- `09-performance/PERFORMANCE-ENGINEERING.md`

Kickoff is low-interaction and backend-heavy. It uses CMDB's single asset rule authority and does not duplicate Fabric or Provision execution. All UI follows the global Design System and selected component stack.

## Vera Rubin NVL72 生成器架构

当前基线为 Kickoff OpenAPI 1.78.0、`network-architecture-v5` 和物理规划算法 `planning-2026-12-09.6`。以下记录连接现有实现与验收结果。字段及下游读取以 [网络消费契约](../../contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1712-本期工程方案) 和 [规划入库契约](../../contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md) 为准。

**工程输入 → 网络推荐 → 确认本期架构 → 生成规划 → 集中核查与入库。**

| 环节 | 数据与实现 |
| --- | --- |
| 工程输入 | 机房资源提供柜位、可用 U 位、功率、桥架、机柜进出线及预留。BOM 或手动选型提供设备组、数量、用途、网络组、已发布型号修订和光模块／线缆需求。设备需求选中 SN6800-LD 的准确订货型号后，可打开对应组的网络方案。[设备输入](../../apps/web/src/features/kickoff/InteractiveInputs.tsx) |
| 文档与推荐 | 按计算平台、参考体系、传输、规模、型号修订匹配固定知识包。RAGFlow 找适用章节，Skill 汇总原文证据并比较候选。Go 装载经发布的结构化规则，核对同组库存、交换机角色、接口能力、Plane／Rail 与端口定容。画布随当前候选刷新。项目只有一套适用方案时显示一套。[预览服务](../../services/api/internal/kickoff/network_preview.go) · [Skill](../../services/api/internal/kickoff/skill/network_architecture/SKILL.md) · [规则装载](../../services/api/internal/kickoff/document_program.go) |
| 确认与回放 | 每个计算网络组保存 `compute_architecture_id` 和 `confirmed_design`，包括知识包、来源修订、证据位置、设计摘要和适用的融合网预算。生成器加载同一知识包，用当期设备和端口重算校验。设备或端口预算变化需要重新确认。桥架和容量变化触发物理重算。生成结果在 `effective_network_requirements` 保留确认内容。[确认契约](../../contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#推荐确认落位与线缆kickoff-1780) · [生成入口](../../services/api/internal/kickoff/planning_workspace.go) |
| 端接与设备定容 | 展开同组的计算托盘、Leaf、Spine、SU、Plane、Rail 和两端稳定端口。融合网按实际 BF4、CPU、存储前端及控制角色分别核算，保留共享层逐级占用。DDN／VAST 根据本期产品与登记端口规划，存储后端和整柜 OOB 分别处理。未用且符合条件的库存设备列规划备件。[计算端接](../../services/api/internal/kickoff/planning/rubin_wiring.go) · [融合网端口预算](../../services/api/internal/kickoff/planning/project_fabric.go) · [融合网物理展开](../../services/api/internal/kickoff/planning/confirmed_fabric.go) |
| 落位与线缆 | 用户给定的位置、OEM 装配、可用 U 位和供电容量参与落位。第 38 页立面提供适用机型的参考 U 位，按 `reference_sample_p38` 标识来源。Leaf 选位计算已落位托盘到候选柜的距离。线长取本期桥架、机柜进出线、端点高度和预留量，保存估算范围并按双端、速率、介质匹配目录标称长度。容量不足给出待落位数量，缺物料时保留原连接及原因。[落位](../../services/api/internal/kickoff/planning/engine.go) · [空间走线](../../services/api/internal/kickoff/planning/spatial.go) |
| 集中核查与交接 | 当前结果按 `generation_id + solution_key` 读取设备、柜位、端接、物料和 Excel。参考 Lane、连接器对及有实物依据的端接分别计数。用户确认后沿原流程入库，Topology 和 Fabric 从固定 Planning Revision 消费工程事实。[集中核查](../../apps/web/src/features/kickoff/PlanningReview.tsx) · [规划入库契约](../../contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md) |

### 接线规则与来源

| 参考 | 已实现的判断 |
| --- | --- |
| NVIDIA NCP #1151654，第 12–17 页 | 每柜 72 个 GPU package、18 个计算托盘、9 个 NVLink 交换托盘。柜内 NVLink 6 为 L1 域。柜间计算网取其对应接线参考的运行速率。柜内 Host／BF4 BMC、交换托盘管理、电源架 BMC、ToR 与行尾上联按已发布装配与第 16 页分工展开。 |
| NCP 第 9 页 | 小规模双平面参考，最多 14 柜。逐端口施工需要该双平面配置的托盘、Leaf、Spine 对应表。 |
| NCP 第 23、29–37 页 | 八平面参考每 SU 14 柜，每平面 4 Rail，每 Lane 200 Gb/s。SN6600-LD／SN6810-LD 接入经外置 Shuffle，上联按规模采用直连或外置 Shuffle。标准每 Leaf ASIC 252 条上联 Lane，16 SU 有 256 Lane 的参考变体，单 ASIC 实现在 33 SU 起有外置上联 Shuffle。SN6800-LD 每机箱承载 4 个逻辑平面，按第 31、37 页接入和上联均光纤直连，托盘侧有可插拔光模块，交换机侧为 CPO。 |
| NCP 第 19–20、38–51 页 | Spectrum 平台聚合端口口径与正式硬件模板分别保留，采购和 breakout 以精确 SKU 能力为准。第 38–39 页支持参考立面及容量规划。第 41–51 页提供带内、HPS、控制面、适用 CMX 及共享层定容规则，两层至 4 SU，参考至 32 SU。 |

保留 NCP Spectrum-X、NCP XDR、Enterprise 和 DGX 各自的证据与型号绑定。新增平台或修订时更新文档规则和精确型号映射，继续沿现有候选选择、确认与生成链路。原件在本地知识库，仓库保存获准使用的规则和索引。[规则索引](../../docs/knowledge/RUBIN-NCP-SPX-RULES.md) · [结构化参考](../../docs/knowledge/reference-tables/1151654-spx.json) · [Spectrum 型号资料](../04-cmdb/catalog-seed/spectrum-switch-platforms.json)

### 已验证的范围

- 本地验收固定知识包 `01a258ec-6d4d-7c91-94e7-5b7627258dc6`、架构规则修订 `ffc54518-fabf-471e-8926-ea60a6ca498a` 和整柜型号修订 `a1ab7abc-e598-458a-81d3-bf2e2febab1e`。这些是验收记录的固定身份。新草稿按项目当前发布的知识包和所选型号修订执行。
- 项目 `9f44d7c7-59d1-4986-b798-f3884023d765` 的 14 柜草稿已验证手动选定正式型号修订、预览切换与确认回放。Shuffle 方案为 32 Leaf／16 Spine，SN6800-LD 直连为 8 Leaf／4 Spine，两者均有 16,128 条参考 Lane。直连验收生成 ID 为 `01a259b9-d0c6-76e8-961c-52d7b4fdc08c`。[浏览器与数据验收](../../docs/qa/kickoff-network-recommendation/README.md)
- 同项目另一个 14 柜混合生成记录有 1,863 条物理连接，1,799 条已匹配目录物料。模拟桥架加长后，同一条回路目录线缆由 15 m 变为 30 m。模拟降低四个网络柜功率后有 13 台待落位，恢复容量即恢复落位。[容量及落位回归入口](../../services/api/internal/kickoff/planning/document_placement_test.go)
- 7 柜 DDN 历史实跑生成双平面结构及 976 条配套端接，缺双平面托盘映射，计算端接为 0。28 柜 VAST 历史实跑 `01a25901-9053-7b68-b19e-54ac4baaf67b` 有两 SU、32,256 条计算参考 Lane，以及 524 条带内、526 条存储、2,218 条带外端接。现有最新验收到推荐和规划生成。施工核验仍需项目光纤 SKU、端口对应，以及经 Shuffle 方案的实物通道表。正式入库与下游交付需另有该项目的发布记录。

## HGX B300 NVL8 NCP 推荐

按已发布 HGX 整机型号和变体命中文档。NVIS138-NCPRA-B300 v2 属于 HGX NVL8 NCP Spectrum-X，DGX B300、B300 GPU 组件、HGX 底板与 GB300 NVL72 使用各自的身份和参考。Go 用证据支持的具体方案定容，效果通过 `hgx_ncp_sizing` 进入原推荐页和画布。双平面光纤直连，四平面的 Shuffle 条件由接入、上联和层数分别决定。融合网按主机数量核算，BF3 双口作为共有的南北向物理接入，HPS 前端独立计数。确认后的草稿保存方案摘要；生成器按该摘要展开 GPU／NIC、Rail、Plane、SU、Leaf 和上联端口。参考 Lane、MPO 出口与具备产品依据的施工物料分别计数。[规则索引](../../docs/knowledge/HGX-B300-NCP-SPX-RULES.md) · [推荐页验收](../../docs/qa/kickoff-hgx-b300-ncp/README.md)

## HGX H100、H200、B200 的 Spectrum-X 参考

三款 HGX NVL8 参考整机共用 RA-11859-001 V3，各自绑定已发布的整机变体。工程输入从 BOM 取得型号修订；推荐 Skill 在工程知识包中读取原件与规则，Go 根据本期数量和端口能力展开方案。用户确认的方案身份和摘要随草稿保存，集中核查按架构、Rail 和 Plane 查回生成的端接。

每节点 8 个独立的 B3140H 400G 出口。每 SU 32 台，每节点按两条 Rail 一组接四台 Leaf。每 Pod 最多四个 SU，Spine 再连四组 SuperSpine。前端区分表 1 的四个规模点与按同一规则推算的项目数量。融合网的计算及管理节点分别使用两条 200G 链路接入不同交换机；OOB 分别消费主机、DPU 和交换机管理口。设备位置、可采购线缆长度和实际型号仍取本期工程资料。[文档规则](../../docs/knowledge/HGX-RA11859-SPX-RULES.md)
