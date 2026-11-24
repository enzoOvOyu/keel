# Keel V2.1.8 当前开发交接

## 2026-11-20 机柜落位批量补录

- 拓扑补录读取固定差额的完整分页。机柜落位抽屉按设备、柜、起始 U、高度、安装面及逐台结果展示。批量操作只填空缺安装面，保留已确认值。成功项退出选择，失败项可按原提交重试。单台编辑和原始来源在设备详情。
- Kickoff HTTP 1.18.0 的准备任务接受当前 refresh_readiness_id。刷新沿用该检查的固定成员集合，捕获当前工程事实并生成新 Planning 快照。入库回执仍指向原快照。验收使用 GB300 NVL72 项目的真实 301 条差额，浏览器提交在测试中拦截。 [批量选择](docs/qa/kickoff-placement-batch/selection-1440.png) · [部分成功](docs/qa/kickoff-placement-batch/partial-1920.png)

- 「选择机柜配置与 U 容量」共用完整缺口分页。表格按机柜展示当前型号、U 容量、状态和保存结果。未绑定机柜批量关联用户选定的有 U 容量的已发布型号版本，CMDB 按对象版本校验并返回逐台回执。已有绑定在详情核对精确柜高。成功项退出选择，失败项可重试，刷新沿用当前检查范围。 [机柜配置批量选择](docs/qa/kickoff-rack-configuration-batch/selection-1440.png) · [部分成功](docs/qa/kickoff-rack-configuration-batch/partial-1920.png)

基线日期 2026-11-18，含 Provision 0.3.0 已交付设备批量命令。后续从当前实现和用户的新任务继续。历次实施过程通过 Git 查阅。

## 环境与权威入口

- 主开发环境使用 `keel-v2-dev-frontend`（8999）、`keel-v2-dev-backend`（8082）、主开发库 `keel_dev` 和 Kestra OSS 2.0.7。当前迁移至 `00087`。环境入口见 [infra/dev/README.md](infra/dev/README.md)。功能验收中的隔离库、设备容器和预览端口仅供对应验证。
- 开发前端热更新跟随浏览器主机名及对外端口。反向代理使用不同端口时按环境说明配置 `KEEL_VITE_CLIENT_PORT` 并转发 WebSocket。
- 开发遵循 [AGENTS.md](AGENTS.md)、[文档权威索引](keel-v2-master-spec/00-master/DOCUMENT-INDEX-AND-AUTHORITY.md) 和 [阶段验收](keel-v2-master-spec/00-master/PHASE-EXECUTION-AND-ACCEPTANCE.md)。专业页面使用模块设计、全局 Design System 和 Component Stack。
- 正式契约从 [contracts/README.md](contracts/README.md) 定位，HTTP 版本以各 [OpenAPI 源文件](contracts/openapi/) 的 `info.version` 为准，由 [聚合入口](contracts/openapi/openapi.yaml) 生成 Go 和 TypeScript。CMDB `cmdb.yaml` 是兼容入口，正文为 `cmdb-facts.yaml`。契约示例、候选接口与既往验收报告各自按其版本适用。

| 平台 | 身份 / AI Provider | 项目 | CMDB | Kickoff | Topology | Flows | Fabric | Provision |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 0.1.0 | 0.2.0 | 0.3.0 | 1.8.0 | 1.27.0 | 1.10.1 | 2.11.0 | 0.21.0 | 0.3.0 |

## 平台、账号与项目

- 登录后进入工程驾驶舱 `/`，随后进入授权项目的 `/projects/:projectId/overview`。阶段轨道以开局批次或方案、Fabric 发布与设备实施事实决定当前行动。AI 状态来自开局记录；成果区展示资产构成和精确快照，工程任务读取 Flows 脚本批次，待处理区限近期有对应入口的事项。项目切换统一使用顶栏下拉菜单，页头新建项目直接打开表单。装机和运维预留阶段位置。
- 工程路由统一为 `/projects/:projectId/<module>`。顶栏只切换项目，默认进入项目全范围；已有部署级链接仍可通过 `deployment_id` 请求可选部署范围，服务端独立校验权限。租户所有权保留在内部，切换项目沿用登录会话；后台任务使用保存时的项目范围。
- 平台身份入口为「用户」与「用户权限」。创建用户复用一次性激活流程；平台角色和项目授权在同一权限页按用户管理，角色模板为次级操作。首次给无内部归属账号授予项目权限时，具备用户管理与该项目授权权限的管理员可由项目自动建立归属；旧租户管理前端路由已退出。
- 项目设置在现有 Admin「连接与配置」中，路由 `/admin/projects`。项目 0.3.0 的永久删除使用明确选择的项目、平台删除权限与该项目授权，清理专属工程数据、文件和运行记录；共享资产、目录和平台审计保留。
- AI Provider 支持 OpenAI Chat Completions 和 Responses，配置地址、模型、密钥和连接测试；由任务路由经共享 AI Gateway 调用，受适用项目策略约束。业务核查、确认和正式写入由模块服务处理。界面证据见 [工程驾驶舱](docs/qa/engineering-dashboard/) 与 [登录](docs/qa/login-brand/)。

## CMDB 与跨模块工程事实

- 项目 CMDB 提供资产总览、资产清单、Asset 360 和型号库。总览按当前项目实际资产分布展示；清单和 360 可查看工程快照、身份、型号、组件、位置、端口和连接。资产清单使用交付进度作为工程状态，资产生命周期在次级筛选及详情中。关系与位置独立页面已撤下。
- CMDB 是共享工程事实的权威源。规划、型号预期、实际观测、已核验分别保存；保留稳定 CI、有效时间、历史 Revision。Planning 可消费已确认固定版本。Fabric 关联原 CI 后显示网络实施中，适用目标核查及正式完成后显示网络实施完成。资产运维生命周期与交付进度独立，任务成功不触发工程验收。
- 型号库按唯一 `model_type` 枚举区分设备、线缆、光模块及其他类型，支持全局与租户目录、候选审核和不可变配置版本。消费精确已发布 Model Revision，模板补缺时保留已确认实例值。资产型号和项目配置、实际组件分别记录。
- 型号目录、资产绑定、开局与 Fabric 配置选择显示「配置名 · 第 N 版」。CMDB HTTP 1.8.0 的 `publication_number` 是目录展示用的配置内发布顺序，原 Revision ID、技术标签和历史绑定可继续精确查询。新版选型仅列有已发布配置的型号。实际库中有四个可选机柜，分别为通用 48U/52U 容量模板和 Eaton 两个精确型号，六个已停用的机柜测试型号留在历史范围。 [覆盖核查及浏览器证据](docs/qa/cmdb-catalog/catalog-audit-2026-11-24.md)
- 权威正文见 [API 治理 §14](contracts/governance/API-CONTRACT-GOVERNANCE.md)、[CMDB API](contracts/design/cmdb/API-CONTRACTS.md) 和 [数据库契约](contracts/data/cmdb/CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md)。既有证据见 [CMDB 前端](docs/qa/cmdb-frontend-closure/)、[状态展示](docs/qa/cmdb-state-presentation/) 和 [型号库](docs/qa/cmdb-catalog/)。
- 已发布型号的功耗核查与新增 Revision 见 [2026-11-18 功耗证据](docs/qa/cmdb-catalog/power-evidence-2026-11-18.md)。SN5610、SN2201 记录官方功耗条件，整机最大功耗仍待准确资料。
- 主开发库通过型号生命周期 API 退役 37 个被同 Variant 新版覆盖的旧版本。保留已入库资产的精确绑定。另有 11 个旧版本仍可用，分别涉及 NVL72 模板路径差异、H100 已发布模板引用、SN2201/SN5610 未完成开局引用。新开局选 DGX B300 `rack-scale-2026-11-16.1`，SN5610/SN2201 选 `official-2026-11-18-power-evidence`。

## Kickoff 两种开局

- 项目在智能资料开局与交互式工程开局中二选一。识别任务按项目保存并恢复。

### 智能资料开局识别器当前基线（2026-11-23）

- **版本与权威入口**。识别器为 `engineering-skill-v9`，文档理解 Prompt 为 `engineering-document-v16`，通用证据 Prompt 为 `engineering-evidence-v7`，XLSX 解析分片版本为 `excelize/2.10.1+keel-sheet.5`，CSV stream 版本为 `keel-stream.2`。正式写入与识别工作区的实现锚点分别为 `cfdd3e7`、`eb6d2a4`。Kickoff HTTP 以 OpenAPI **1.23.0** 为准。历史复跑与变更见验收记录和 Git。 [Skill 设计](keel-v2-master-spec/05-kickoff/04-agent-skill/ENGINEERING-AGENT-SKILL.md) · [调用矩阵](keel-v2-master-spec/05-kickoff/04-agent-skill/SKILL-INVOCATION-MATRIX.md) · [OpenAPI](contracts/openapi/kickoff.yaml) · [候选 Schema](contracts/schemas/kickoff/extraction-candidate.schema.json)
- **识别链路**。XLSX／CSV 原件与解析产物进入项目对象存储。Go 直接处理明确表头，经 AI Gateway 识别复杂区域和次表的工程语义。Go 校验坐标和证据，批量提取并归并跨表资料，建立端点索引后分析待定角色，再运行身份、型号及正式端接核对。合并格的设备、型号和位置追溯原格。公式优先采用缓存，支持同工作簿直接引用和有原值可核对的精确查找，取不到可靠结果时保留原式和空值。重试复用同项目、同源和兼容版本的成功分片及区域检查点。 [解析设计](keel-v2-master-spec/05-kickoff/02-ingestion/INGESTION-PIPELINE.md) · [执行顺序](services/api/internal/kickoff/pipeline.go)
- **工程结果**。识别按 GPU 工程、管理／存储／CPU 工程及其他工程资料组织。端接按明确设备身份、原表范围、物理端口、槽位和 Breakout 校验，合并重复与互补证据，保留实际冲突。已归一的线缆长度在接口用毫米、页面用米，路径估算单独保留。NVL72 按来源装配证据区分整柜、柜内成员和柜外设备，保留立面、空间、线缆、物料和电力资料。已发布的精确型号版本用于补齐预期规格，明确来源值优先。换型后可选择重新识别，重跑继承有效的人工绑定。
- **柜号别名**。同一原表记录明确给出仅大小写或末尾单个连字符有差异的柜号时，跨表归并可统一同文件且地点信息无冲突的待识别设备与落位柜号。优先采用直接登记的柜名，已有 NVL72 装配引用继续使用其柜名。保留原始列值及证据。 [柜号合并](services/api/internal/kickoff/workbook_rack_aliases.go)
- **合并列与计划设备**。单列纵向合并的分组字段按 Sheet 和原始行范围引用左上角单元格，端口保持逐行取值。横向及跨列矩形的范围保留为布局证据。公式在起点解析并记录原有坐标。清单有明确设备类型和柜／U 时，型号为空也保留计划设备候选，端接可关联唯一柜／U 上的候选。CA4 原表离线提取和关联保留 118 条端接的设备类型，恢复 4 台管理服务器候选及其 16 条端接引用。正式设备名称、缺失端口及互斥端接仍由原有核对流程处理。 [XLSX 解析](services/api/internal/kickoff/ingestion/parser.go) · [来源提取](services/api/internal/kickoff/engineering_source_layout.go) · [跨表关联](services/api/internal/kickoff/engineering_workbook_merge.go)
- **知识与模型**。识别使用工程规则、已批准 Knowledge Pack 和项目原表。RAGFlow 独立运行，本地版本 `v1.0.0`，固定知识版本 `keel-kickoff-pilot-20261121.1`。检索使用设备系列和工程术语，核对文档审批、版本及适用型号，再供 Skill 局部复判。修正需有原表及知识证据。项目原件保存在 Keel。管理员通过 AI Provider 的配置入口验证 RAGFlow Embedding，推理沿 AI Gateway 路由。知识或模型不可用时继续确定性识别，记录未完成范围。 [知识治理](keel-v2-master-spec/05-kickoff/04-agent-skill/SKILL-KNOWLEDGE-SOURCES-AND-GOVERNANCE.md) · [部署与配置](infra/ragflow/README.md)
- **审核与正式写入**。模型提交候选，Go 校验及关联，用户处理确有歧义的事项。识别时的双端和规则统计与当前审核、采用、入库各自读取。审核投影为可采用、系统待关联、需要判断、原文待映射、工程参考和已处理。资料来源按需查看或恢复已过滤的辅助信息，工程记录可下钻到原表位置及公式证据。依次确认候选、确认采用并冻结、用户发起 CMDB 入库。正式写入集中读取证据和源文档版本，按依赖分组，序列号冲突隔离到单台设备，失败后可重试未写入的冻结项。 [交互规范](keel-v2-master-spec/05-kickoff/06-ux/UX-INTERACTION-STANDARDS.md)
- **验收范围**。CA1–CA4、`test.xlsx` 和 GB300 NVL72 六份原表中，24,696 条明文双端逐行核对一致。实际提取完整双端 36,683 条，25,811 条通过端接规则。冻结 29,215 项，正式写入 28,827 项，25,427 条已写端接在固定 Planning 快照逐条读回。CA2 剩余 4 台序列号冲突设备及其 384 条依赖端接。RAGFlow 命中 21 次、送入模型 13 次，原表支持的生效修正为 0 次。六批均为部分入库，Fabric 准备返回 `SCENARIO_PLANNING_COMMIT_REQUIRED`。CA2 与 NVL72 的识别工作区已在 8999 做只读浏览器核对。 [六份原表与正式写入验收](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md#skill-v9-六份原表与正式写入验收2026-11-22)

### 交互式工程开局

- **施工图录入**。机房资源卡片内的「施工图识别」默认读取当前项目最新任务。任务记录可打开指定历史任务。默认直接显示机柜画布，需核对柜号或供电标注时可定位原图，缺少比例时才可选点确认距离。未识别出供电上限时，在应用柜位前即可录入区域或单柜可用功率，应用后仍可编辑。手动填写与施工图只选一种资源进入草稿，查看另一种方式时保留当前输入。图纸成果保存在各识别任务中。
- **空间与 AI 权威**。Kickoff HTTP 1.26.0 兼容扩展施工图专业、排朝向、冷热通道和隔断几何。Poppler、Tesseract 与 Go 保留原图坐标及标注证据，`kickoff.room_drawing` 经现有 AI Gateway 补充图纸语义。图签确认 MVAC、HVAC 后直接走空间识别，提取柜位、通道和围护。其他专业图纸只有明确绑定柜位或适用机房的有功供电上限才进入识别结果和草稿。规划记录保存局部坐标与 `location.planning_facing`，沿当前 CMDB 固定快照提供给 Topology Room 3D。
- **空间与线缆**。规划算法 `planning-2026-11-23.1` 读取保存的通道与围护坐标。机柜正面和净距参与正交估算，设备安装面仍按现有定义。画布不重复排布单柜尺寸，选择柜位、通道或围护时查看详情。估算路径遇到隔断而没有已确认通路时保持长度未知，仍优先使用已登记的路径图。
- **DZ 验收（2026-11-23）**。项目 `82e203f0-b0ec-4db1-a995-d22b9ae3971f` 任务 `6391a15d-b329-4727-a58a-20cfb1a6b150` 确认图号 `0480B-AC-302` 为暖通图。实际 AI 执行成功，4 片区域的 36 排都有朝向，识别 18 条热通道围护、推导 14 条冷通道。实测 1440 与 1920 画布、围护原图定位、正面提示和 230 个柜位连同空间特征应用到草稿。障碍绕行与无已知路径的分支通过定向规划测试。保留原项目任务和版本。
- **施工图确认交互验收**。Chromium 1440×900 下，DZ 区域 1 的 127 个已识别柜号全部显示。首屏原图请求 0 次，点选未读柜号后按需加载。区域内 230 个柜位应用前可填写供电，填入的 75 kW/柜测试值在应用后仍可读取。暖通图供电识别仍为空。规划记录的朝向字段及同一字段的 CMDB 投影通过定向 Go 测试。
- **DZ 规划生成复验**。隔离草稿 `e4540b04-1a55-444f-ad64-fbe23a65fe19` 与生成 `01a208f0-073d-70fa-943e-e5363852d408` 保存 230 柜测试功率，AI 规划生成两案，各 15 台设备与 142 条端接，230 个柜位均有规划朝向。计算网仍提示 64 条端点容量缺口并建议增加 4 台 Leaf，实际故障域缺少依据。验收到集中核查，草稿和任务保留供复查。

### 2026-11-23 交互式工程规划升级

- 当前算法 `planning-2026-11-23.2`。精确 DGX B300 与 HGX B300 各用自己的参考规则。规划 AI 使用固定批准知识包，RAGFlow 片段按来源版本核准后进入提案。记录检索、参与、实际引用。设备需求和生成共用真实端口能力、二级网络角色、平面和 Rail 的容量计算。型号模板继续提供 NVL72 整柜与部件结构。
- 施工图柜位沿稳定资源键补充工程资料。机柜功率、回路、PSU、PDU、排和故障域按已输入数据计算；精确和估算分开。选型按介质、走线路径、安装余量和目录标准长度匹配。成套分支使用采购数量和规划通道明细，正式端接保留 CMDB 双端约束。集中核查和导出展示固定输入版本、设备和带目标的缺项。
- Kickoff HTTP 1.27.0 兼容增加输入规格、缺项明细、回路负载及方案比较字段。Go 和 TypeScript 产物已重新生成。CMDB、Topology、Fabric 消费沿原契约。本次验收工程参数、阶段计时、两档桌面截图与历史演示对照见 [64 台 DGX B300 实测](docs/qa/kickoff-planning-upgrade/README.md)。
- 独立 QA 计划 `865f2930-ff4c-4fe5-98b3-19ddfca70698` 完成 11,054 项入库，固定 Revision `f29fb32e-7f17-455e-b380-8a5fea2474c8` 的 2,160 条双端及目录长度全部对账一致。Topology 准备 `ready`，同版本读取 139 个机柜与设备、2,160 条物理端接，单柜落位已核对。Fabric 缺项为 51 管理地址、48 Loopback。使用 QA 场地供电和布线输入，写入 60 个分块约 10 分钟，现场供电及运行事实待后续生产者提供。

- B300 工程输入隐藏 InfiniBand，旧 B300 IB 草稿在保存时清除 IB 参数。 [B300 网络选项](docs/qa/kickoff-review/b300-network-options-1440.png)
- 交互式规划生成器 `planning-2026-11-19.6` 按逐设备固定 U 位落位。设备需求的带外检查复用正式配线逻辑。独立带外接入直接分配管理口，明确录入汇聚设备后才使用适用的交换机间上联规则。冲突的计算网模式或同组参考规则提示确认，其他平面继续计算。无角色交换机保留资产，增购建议放在规划提示中，由用户在设备需求录入后重新生成。自动配对要求两端有共同速率。
- 交互式生成按逐组型号及端口模式计算同角色交换机容量，RoCE 用途随采用的架构写入规划接口和连接。线缆按各介质路径加安装余量匹配 SKU，支持明确选择光模块配纤。邻近交换机排序使用设备 U 位与安装面；碎片修复仅试排受影响机柜。线缆重算同步更新方案比较值及本轮建议。既有 generation 保留原历史结果，重新生成应用新算法。
- 规划按精确型号模板区分 GPU 计算口、主机管理口、BMC/交换机带外管理口及存储候选。设备需求选择「主机管理网络」交换机后，对同网络组已声明主机管理口生成独立端接，沿已存在的 role/purpose 和 CMDB 规划接口消费；不隐式增加交换机或推导 VLAN。AI 选择有证据的架构和端口模式，容量与缺口由 Go 计算。已批准并启用含 NVIDIA DGX B300 SuperPOD Network Fabrics 的知识包 `01a1f1fb-6a21-7269-a8e2-45520d8d80d6`（53 个来源），旧导入和方案继续按固定版本读取。
- 交互式草稿验收（2026-11-19）：AI 提案平面由架构模式和项目设备角色统一生成；管理网 RJ45 接入先匹配端口介质，再按落位选择。Leaf 上联预算按剩余端口容量增量核算。64 台 DGX B300、48 台 SN5610、5 台 SN2201 的三个方案各生成 2,226 条端接，计算 2,048、主机管理 64、带外 114，目录规格全部匹配；仅两台 SN2201 带外时保留 96 条有效配对并报告缺 16 个接入口。H100/H200/B200 已跑 RoCE、InfiniBand 与 OOB，H200 33 台验证跨 SU，光学组合的固件/安装资格仍保留条件状态。QM9700 与 SN2201 新发精确 MGT 版本，原版本保持历史引用。GB200/GB300 NVL72 已验证整柜与外部配线；GB200 InfiniBand 分支组件仍有待选，GB300 原生 800GbE 缺精确可用组合，原型号未登记的柜内管理 TOR 上联不靠目录猜测。此次测试止于生成、核查及导出。
- 浏览器验收项目 `1b916667-da05-42a7-9505-aa588fae2328`，8 台 DGX B300、24 台 SN5610、1 台 SN2201。确认后 1514 条规划记录全部入库。固定 CMDB Revision `ac7e9994-fb45-47ac-9daa-c11aa09f87bf` 中，Topology 读取 288 条端接，32 条 OOB 接入占用 64 个唯一端口；Fabric 发布同版本输入并读取 25 台交换机，含单独的 OOB 角色。[集中检查](docs/qa/kickoff-interactive/generator-review-1440.png) · [Fabric 设备](docs/qa/kickoff-interactive/generator-fabric-1440.png)
- 交互式开局依次进行工程输入、规划生成、集中检查、场景准备。工程输入复用型号库，记录空间尺寸、网络输入及电力约束。规划以机房空间与布线余量计算所需长度，再匹配型号库线缆规格；正式线缆事实使用选定规格长度。用户可导出计划核对并确认入库；规划与核查任务有独立记录。
- 交互式「集中核查」以当前生成结果、待核对项和明确入库为主。原输入版本与生成版本对应时，设备页可核对交换机组的 Leaf、Spine 和未配线余量，并按生成组分页看设备。参考功耗、故障域说明回到对应结果，采购及工程缺项可从顶部进入对应明细。底部统一返回调整、导出和确认入库；新页面沿用原有入库条件和后台任务。
- 集中核查「机房与落位」复用工程输入的尺寸预览画布，使用固定规划记录展示排号、机柜朝向与通道；完整空间按比例绘制，缺尺寸时标为示意。选柜后按需显示柜内设备、U 位与功耗。真实验收见 [NVL72 1440](docs/qa/kickoff-review/room-placement-nvl72-1440.png) 和 [B300 1920](docs/qa/kickoff-review/room-placement-b300-1920.png)。
- 集中核查用与生成版本相同的已保存工程输入比较明确填写的项目计算服务器总数，显示目标值和实际生成使用的设备清单数量，并定位回「设备需求」。画布可按已生效落位约束的设备组查询实际机柜与 U 位。参考功耗在机柜负载摘要查看，故障域和逐端口参考说明归入端接规划。本次沿用现有查询、生成与入库规则。[机房核查截图](docs/qa/kickoff-interactive/review-context-1920.png) · [端接核查截图](docs/qa/kickoff-interactive/review-reference-1440.png)
- 集中核查以生成器问题码映射原因、影响和可修改的工程输入；有唯一目标时定位到机柜、设备组或落位抽屉。参考说明单独展示，无法通过工程输入解决的问题明确交由平台核对。线缆缺项定位到第一步「网络连接要求 → 线缆方案」；保存 AOC 或光模块＋APC 光纤后，由生成器按端口、路径与目录长度匹配。带外和主机管理网维持各自规则。设备需求、网络架构与目标调整后重新计算，目标变更不复用旧架构提案。 [落位修正截图](docs/qa/kickoff-interactive/review-remediation-1440.png)
- 规划 `planning-2026-11-19.9` 修正功率预留边界与 AOC 目录写法。指定柜有 U 位但真实超出预留后功率时，集中核查报告设备组和超额并定位电力预留。型号浏览保留原绑定，明确选择发布版本才更新。导出随当前方案选择，历史版本说明入库禁用原因，Fabric 首次确认未入库即停用缺项计算。真实回归覆盖 60% 预留和 64 台 B300 的 2,160 条端接，入库确认止于对话框。
- 交互式落位可指定柜、排、连续起始 U 或同柜逐台 U、安装面及同柜/分柜。保存草稿请求沿输入更新契约。客户已知限制由规划 AI 返回带保存行和设备组的候选条件，Go 校验并应用到当前草稿，显式字段优先。布局约束变更时重新计算端接和线缆，原生成版本保留。[落位约束验收](docs/qa/kickoff-interactive/placement-constraints.md)
- 交互式开局在外部 HTTP 地址下使用浏览器随机字节生成 UUID v4，兼容机房布局初始化和请求幂等键。
- 设备需求中的带外管理交换机通过 CMDB 的交换机目录选型。型号选择器将 OOB、带外设备等用途词解析为浏览交换机目录，仍按精确型号和已发布配置选择。
- 交互式工程输入的「设备需求」卡片新增「AI 核查」。Kickoff HTTP 1.12.0 的 `POST /kickoff/interactive/device-demand/check` 读取当前草稿，复用已发布型号和规划容量规则；专用 Skill 沿用现有交互式规划 AI 路由，只补一句建议。提示留在卡片底部，核查不保存、不自动增补设备、不改变现有生成流程。设备需求同时核算所选型号功耗与扣除预留后的机柜可用容量，区分总量不足、单柜不足和数据缺项。
- 交互式开局功耗由设备需求核查与生成共用。整机最大功耗优先；缺少最大值时，服务器、交换机、整柜系统可用固定型号版本中已有的典型或参考场景功耗估算，参与容量和落位核算并明确标注。整柜功耗只计一次。SN5610 当前引用 2,080 W（64 光模块典型），SN2201 当前引用 98 W（无源线缆典型）；参考设计中的 135 W 峰值在型号说明中供核对。既有入库方案固定，模型规格和消费契约保持原语义。算法 `planning-2026-11-19.1` 在真实浏览器和 API 中用 8 台 DGX B300、24 台 SN5610、1 台 SN2201 复测，设备需求与三份方案均计 170.018 kW，30% 预留后容量 420 kW；[集中检查验收截图](docs/qa/kickoff-interactive/power-review-1440.png)。
- 规划 `planning-2026-11-19.7` 将已计入容量的型号参考功耗归入核算依据。生成和线缆重算的待处理项只保留缺功耗、容量不足等实际缺口；设备需求核查在容量摘要合并估算数量。机柜仍读原 `planning_power_w` 和 `power_basis`，旧方案原始记录保留。SN5610 的 2,080 W 沿用厂商满光模块典型值。
- 交互式设备需求支持显式指定计算交换机 Leaf/Spine，沿用既有角色字段；集中核查按型号和数量展示功耗缺项。Fabric 接收输入时仅列出包含资产的工程快照。
- 交互式规划算法 `planning-2026-11-18.3` 读取已审核 B300 及 H100/H200/B200 参考规则。B300 维持每笼口 2×400G 跨 A/B，其他三类 DGX 以官方笼口通道到 GPU 的映射展开 4 笼口的 8 条 400G。RoCE 按 Rail 对，显式双平面按 4+4 做项目适配。InfiniBand 按 32 节点 SU 分配 Leaf 和预留上联，使用已登记的 IB 端口/ASIC 能力，UFM 单列待确认。集中检查和导出保留平面、SU、Rail。OOB 接入及显式汇聚沿原规则。真实目录在「DGX 8 卡机端接验收」完成三型号×RoCE/IB 六组生成，H200 33 台验证跨 SU 扩展；早期 64 台 B300 已验收 A/B 各 512 条下联和上联。其他参考规则缺口仍按方案提示，历史固定版本保持精确读取。
- 计算交换机选择「由规划分配角色」时，未分配数量保留在工程输入，并在设备需求核查和集中检查列出。生成方案只实例化已分配角色的交换机。已有方案重新生成后才使用新规则，已入库事实保留原版本。
- 交互式设计与验收见 [交互式任务书](Keel-Kickoff-Interactive-Engineering-Taskbook.md) 和 [规划知识](docs/qa/kickoff-planning-knowledge/)。

### 交互式开局 NVL72 独立建模整改

- GB200、GB300 NVL72 按每个计算组的精确型号版本建模。整柜系统独占位置并按装配模板生成子资产，依据明确端口和用途规划外联；内部工厂连接不计入现场线缆采购。官方目录数据和装配边界见 [NVL72 型号证据](docs/qa/cmdb-nvl72-official/) 与 [开局验收](docs/qa/kickoff-rack-scale/)。

- `planning-2026-11-19.10` 修复交互式入库截止时间漏收同批后写端接、Fabric 实施设备误计柜内 TOR、整柜供电不足误报缺位置。真实入库后的固定快照已逐条对齐 GB200 的 300 条和 GB300 的 298 条端接，完成机柜消费及 GB200 Fabric 规划交接。普通 64 台 B300 回归保持 2,160 条端接。采购缺项和浏览器回执见上方验收记录。

### 入库后场景交接

- 完成入库的批次收口时固定 CMDB Revision，工程时间取最后一次成功写入。历史批次复用已固定版本，无版本时在首次取用时固定。Topology、Fabric 与 Provision 沿各自契约核算。Topology 读固定版本并按回执显示覆盖范围。全范围差额任务一次读取授权成员，并原子保存场景版本与任务进度。Fabric 读固定 Network Input Release，地址缺项指引到实施设备，正式 IPAM 沿发布依赖。Provision 使用固定装机输入创建批次，合格的实际回采可发布正式交付。 [Kickoff 契约](contracts/design/kickoff/API-AND-EVENT-CONTRACTS.md) · [Fabric 输入契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md) · [Topology 补录](docs/qa/kickoff-topology-preparation/)
- Fabric 以固定快照的显式接口、端口和端接生成配置目标，独立 OOB 与 RoCE 和计算网路由分开。32／64 台 B300 资料样例分别对账 568／1,120 条端接，22／30 台交换机生成 848／1,664 个端口目标。 [Fabric 对账](docs/qa/kickoff-review/source-import-b300-64-fabric-1440.png) · [缺项检查](docs/qa/fabric-implementation/source-preparation-gaps-1440.png)

## Topology 模块最终冻结交接

### 2026-11-23 资料开局固定快照消费与补录分界

- Kickoff 拓扑差额规则 `topology-preparation-v6` 按已知机柜直接判定全局拓扑位置。机柜详情需要正式占用时，已识别柜号和 U 位进入「确认已识别落位」，设备高度沿用资料或锁定型号。缺项可在原落位抽屉补填或从制表符表格粘贴，匹配项目内唯一机柜并保留已知值，确认后沿原 CMDB Placement 命令逐项写入。通用 48U、52U 及精确机柜配置继续通过既有批量绑定处理。
- 识别的 NVL72 装配和需人工确认的端接对端各有原批次入口。装配候选关联的设备避免重复进入普通落位任务，精确整柜型号和已记录规划刻度可供机柜视图使用。机房规划补充沿资料导入或交互式工程输入的机房资源入口。保存后可刷新固定范围的补录清单，保留原检查与入库回执。
- 验收快照 `b554ee05-cee9-4ece-a146-129c562f3489` 捕获了 301 条正式落位。v6 核算剩余 41 个普通机柜的型号绑定、684 条已识别装配和 4 条待确认端接，阻断项为零。8999 浏览器核对 48U/52U 模板与原装配记录跳转。

- 当前 NVL72 Planning `e0ca0884-c007-4c2c-9e55-5b7b76492aa1` 中，A10 已登记机柜和原表 U 位的 10 台设备进入全局概览与设备目录。机柜归属优先采用正式落位，再沿已登记装配关系查询，最后消费同一快照中的已审核机柜 ID。原表 U 位作为规划参考。没有正式落位时，柜内占用仍按原契约处理。
- 网络概览、范围目录、端接、矩阵和物理追踪共享 `reviewed:nvl72:*` 分类。PA、PB 各 2,592 条完整端接可按相同范围查询。这些分类属于规划展示；正式 Fabric、技术类型和实际观测沿各自的事实来源查询。默认矩阵按端接数量排序，空窗口可进入当前范围的完整端接清单。
- 8999 浏览器在 1440×900 验证默认布线矩阵首窗显示 52 条端接，在 1920×1080 验证 B03 读取 52U 源刻度、38 个同柜对象及其中 37 个原表 U 位，可跳转至该柜的 192 条端接。机柜摘要按查询范围一次统计端口和实物 GPU，端接清单继续分页。
- 差额补录按具体展示能力计算。尚无精确柜体版本的 59 个 Rack 提供批量型号绑定入口，其中 18 柜已有来源规划刻度。正式落位只补缺失的机柜、起始 U、设备高度、安装面等必需字段，沿用已记录的柜号和 U 位。真实比例 3D 需要明确柜体尺寸与房间坐标，缺失时保留示意视图。功率只有具备明确单位与来源时才能纳入定量展示。
- NVL72 机柜画布分别读取固定快照的柜高、同柜对象 U 位和型号预期占高。同柜已记录 U 位可在装配关系确认前查看。B03 实测 52U 原表刻度，18 个计算托盘和 9 个 NVLink 交换托盘读取锁定整柜型号的 1U，占高仍缺的 10 个设备保留起始 U 位索引。旧快照仅有 U 位时显示局部标尺。规则见 [Rack 消费契约 §14.4.3](contracts/consumption/RACK-CONSUMPTION-CONTRACT.md#1443-nvl72-项目规划柜高与跨视图核查)。
- Topology 差额补录保存成功后，沿既有后台任务刷新当前检查范围，任务完成后更新补录清单和 Topology 默认的规划快照。已保存但仍在旧快照里的机柜型号可在原配置抽屉补同步。默认入口读取场景当前版本，明确选择的历史版本仍按原快照读取。已补同步 NVL72 的 41 个机柜和 CA2 的 67 个机柜，8999 浏览器核对 CA2 a1 在新快照显示 52U。
- NVL72 的 684 条装配关系已有识别候选，当前快照尚未捕获正式父子关系。沿原采用和入库流程复用这些候选，再捕获新 Revision。原快照仍可按已登记机柜下钻设备和端接。尚未登记的 4 条 ISP 外联需明确对端设备及端口。CA2 的 4 台序列号冲突设备及关联的 384 条未写端接沿原审核流程处理。实际网络观测与硬件发现分别由 Fabric、Provision 补齐。

- 五工作区的 Planning 布局与消费语义以冻结提交 `a8fe18c` 和已批准增量为基线。全局低密度位置摘要与按需关系、网络角色与语义束、物理布线矩阵/BioFabric、链路追踪、机柜画布由同一固定工程快照提供事实。按真实位置层级分组，缺失 Pod 不猜；网络按已有平面和角色展示。束线/矩阵成员可按稳定 ID 精确下钻。
- Global/Network 走轻上下文和专用投影；成员、端口、矩阵、链路与单柜按需查询和分页。五视图共用只读工程快照切换，范围与 Revision 一并固定；切换清除旧版本的选择、成员引用与游标。Planning 可绘制未发布快照；Network Implementation 须匹配同项目 Fabric Delivery 和精确实际 Revision；Installed 的后端已接受同项目 Provision Delivery 与精确实际 Revision；现有前端周期入口仍待实机联调。
- Topology HTTP 1.8.1 将物理布线页的完整矩阵外连接与实际缺端分开计数和下钻；Q2 补集语义保留。增量见 [Topology 消费契约 §23](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md)。
- Topology HTTP 1.9.0 增加 NVL72 单柜配线的只读投影。柜级汇总与分组分页复用 `GET /topology/connections?view=nvl72`，按固定快照和整柜成员查询 PA/PB、南北向、带外及电源管理。点击具体连接才在背视或双面画布定位两端；未知几何可看装配示意。仅 NVL72 专用画布使用新增查询。契约见 [Rack §14.4.2](contracts/consumption/RACK-CONSUMPTION-CONTRACT.md#1442-nvl72-整柜配线消费)。
- 新版识别批次 `01a1f70f-2b4d-7d9d-9cbf-424024736853` 入库 8,819 条记录，4 条 ISP 外联等待明确对端。Topology 差额任务 `01a1f759-54ff-716f-938e-21df4c74d608` 成功生成 Planning 快照 `441ceb42-03ea-414c-9bc9-b0bdb8165dc4`。快照包含 7,150 条连接，B03 包含 37 个装配成员与 192 条出柜端接（PA/PB 各 72、南北向 36、带外 4、电源管理 8）。在 8999 浏览器核对了分组、单托盘 PA/PB 各 4 条、线缆高亮及普通机柜 A10。此版尚无正式机柜落位元组，B03 按装配示意绘制；机柜负载缺明确单位。开发环境 PostgreSQL 的 Docker 共享内存上限调为 256 MiB，修复并发读取时容器共享内存不足。
- 柜高验收缺口：快照 `441ceb42-03ea-414c-9bc9-b0bdb8165dc4` 的 59 个 Rack 无柜体型号绑定，18 个整柜均锁定通用 GB300 NVL72 版本 `ace68041-c0dd-49a8-9257-118b7c5b3ce9`，该版本具备装配和网络模板，柜体 U 高与外形尺寸为空。具备尺寸的 Supermicro SRS-GB300-NVL72-M1 是另一精确 SKU，原工作簿未确认该 SKU。B03 的「落位图」O60 明示机柜，左右 N61/P61 起始的 1–52 轴与资产关联尚未写入 CMDB 规划快照。后续验收单列「匹配精确型号」「有柜体几何」「按源规划刻度绘制」三项，分别对账，不能用任何一项替代下一项。
- Room 3D 优先使用固定快照的项目空间几何，缺失时明确为示意。普通机柜保留空间、双面、正背和剖面以及端接导航；NVL72 按精确整柜配置使用专用画布，缺失内部 U 位时显示装配示意。实际观测与规划分别呈现，LLDP 不生成 Cable，无合格转发数据不推断逻辑路径。
- 2026-11-20 早期 GB300 NVL72 资料项目实测固定 Planning Revision `35017e83-3a69-4649-8bcd-b25febe824c8`。捕获 18 个整柜、324 个计算托盘、162 个交换托盘、144 个电源架、36 台柜内管理交换机和 7,150 条完整端接，其中 3,456 条跨整柜边界。浏览器验证修复后的 B03 有 37 个装配成员，背视选择端口可追溯真实线缆。[机柜](docs/qa/topology-nvl72/imported-b03-spatial.png) · [端接](docs/qa/topology-nvl72/imported-b03-endpoint.png)
- 此次验收使用独立 CMDB 快照。原导入仍有 4 条 ISP 外联待补充稳定对端，尚未形成正式开局 Release。网络架构已读取完整物理端接，快照缺少正式 Fabric 成员和网络平面分类。
- 空间工作台的机柜范围使用单列滚动列表，超长名称省略显示，悬停可查看全名，切换继续使用稳定 Rack ID。[浏览器验收](docs/qa/topology-room-spatial/rack-scope-long-name.png)使用固定项目快照，长名称仅在测试响应中替换。
- 正式消费入口是 [Topology 消费契约 §12–21](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md)、[Rack 消费契约](contracts/consumption/RACK-CONSUMPTION-CONTRACT.md) 和 [字段字典](contracts/consumption/RACK-CONSUMPTION-FIELDS.csv)。前端位于 `apps/web/src/features/topology/`，后端由 CMDB 的 `topology_*.go` 查询和投影提供。
- 缺失的位置层级投影、实测 Room/面板几何、配电端接及部分逻辑/运行证据继续记在 [交付记录 §17–20](docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md) 和 Rack 契约 §12，按具体能力显示。已有 [概览](docs/qa/topology-overviews/)、[布线与追踪](docs/qa/topology-cabling-trace/)、[快照](docs/qa/topology-snapshots/) 和 [NVL72](docs/qa/topology-nvl72/) 验收证据。万级生产并发 SLO 待实测。

## Fabric 首族配置、实际版本交付与 Docker 闭环

- 当前 Fabric 消费已冻结在 [网络输入契约 §13](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#13-当前-fabric-消费冻结2026-11-18)。后续 Kickoff 网络实施准备沿固定版本做缺项检查和交接，设备进度由 Fabric 的实际接入与正式交付驱动。
- Sidebar 提供实施设备、ZTP、实施工作台和任务记录；独立「网络架构」快捷入口已移除。设备页继承已发布规划，支持缺项核查、设备详情的规划/实际并列、地址录入及 Excel 导入导出。设备工程建议读取当前项目与版本，经专用 Skill 给出有界缺项建议；配置以确认工件和审阅命令为准。
- 工作台路由为 `workbench/plan`、`workbench/commands`、`workbench/results`，均在项目 Fabric 下。规划结果形成逐设备配置目标；命令按交换机冻结与审阅。正式下发复用 Flows 执行配置，将同批不同设备的命令作为独立目标输入；只读 Dry Run 保留原独立链路。
- Results 按 CI 回采并打开对应 Flows 批次的该设备日志。设备错误带结构化结果和退出码，局部失败保留成功设备的回采。Fabric 根据实际回采比较并写入 CMDB；显式完成适用目标后捕获固定实际 Revision 并产生交付，供 Topology 消费。
- Cumulus ZTP 走原生 Kea 探活、租约/引导、设备回报、SSH 互信及纳管，和正式命令派发独立。开发基线为 Cumulus NVUE 5.16 首族，包含适用的基础、端口、路由/BFD 和 RoCE 配置与回采。
- NVL72 柜内管理交换机由同一固定快照的真实外联决定是否进入 Fabric 实施候选。与同柜内部设备的端接保留在 CMDB。已登记柜间外联的管理交换机按 OOB 处理，适用 NOS 和目标确认由原实施流程处理。
- 详见 [Fabric API 基线](contracts/FABRIC-API-BASELINE.md) 末节、[首族 Docker 交付](docs/qa/fabric-completion/) 和 [原生 ZTP](docs/qa/fabric-ztp-native/)。当前正式下发联调提交 `9a0e058`，真实 Kestra + 双 Docker NVUE 通过逐设备命令、混合成功/身份冲突、幂等、授权及回采。现场交换机、ONIE/NOS 安装升级和特定 ASIC 策略仍按机型、版本与执行环境单独验收。

## Flows / Kestra

- Keel 自研 React 工作台经 Go Adapter 接入原生 Kestra。Studio 提供脚本/YAML、流程画布、固定版本文件、保存校验、运行及 AI 草稿审阅；执行中心提供原生生命周期、子执行、TaskRun、日志和结果。
- 通用工程任务路由为 `/projects/:projectId/flows/jobs[/<batch_id>]`。Keel 手动任务和可信模块均可提供固定脚本与逐目标输入，一个批次独立跟踪各目标。Fabric 正式下发已接入，共用能力保留给 Provision；来源由服务端识别。项目执行配置负责凭据、镜像、网络和主机信任。
- Flows「批量命令」位于 `/projects/:projectId/flows/commands`。设备随当前项目及可选部署读取，执行复用 Kestra 脚本批次，右侧逐节点展示状态、退出码和命令回显，批次可刷新恢复并进入工程任务。隔离库中用两台真实 SSH 测试容器验证 `date` 回显，另验证未发布节点被排除且直接提交被拒绝。主开发库目前暂无已发布的装机交付。 [验收截图](docs/qa/flows/batch-commands/output-1440.png)
- 工程任务详情按目标显示冻结输入、运行记录、输出及日志；按需打开常驻的日志 Ask，分析范围跟随当前任务或目标。业务验收由提交模块完成。既有 Auto Jobs API 和独立 Dry Run 继续按其契约使用。
- [Flows API 基线 §11–13](contracts/FLOWS-API-BASELINE.md) 记录通用执行及日志契约；[真实引擎验收](docs/qa/flows/stage3/)、[脚本批次](docs/qa/flows/script-batches/) 与 [日志 Ask](docs/qa/flows/engineering-inline-ask/) 存放既有证据。大型 OS/固件流式传输、生产运行隔离及负载 SLO 仍需专项验收。

## Provision 装机执行与正式交付

- Provision 主入口为 `/projects/:projectId/provision/pxe` 与 `/projects/:projectId/provision/os-gpu`。前者负责基于固定发布准备与建批、按目标引导及异常恢复；后者按基线差异组织设备，接入现有 Flows 逐目标任务、日志与核对，包含正式交付子视图。旧总览、准备和交付链接分别归入对应工作台，保留目标与固定版本上下文。
- 两种 Kickoff 开局共用固定 `provision_input`。前端复用 Provision 0.3.0 的建批、引导、基线采集/比对、CMDB 观测审核和交付。现有命令批次 API 仅供已交付目标；配置拉齐入口以实际支持的操作为准。正式交付携带 Delivery ID 与实际 CMDB Revision 进入 Topology Installed。模拟执行与预演单独标识。
- NVL72 计算托盘以自身稳定 CI 为装机目标。托盘有独立型号时优先使用；否则按固定快照的整柜绑定及确切装配模板路径解析兼容型号，装机输入同时提供该精确型号版本。托盘的 CMDB 型号绑定保持原样。
- [Provision 0.3.0](contracts/openapi/provision.yaml) 支持批次、逐目标引导准备、取消和失败重试，保存操作及事件。PXE/iPXE 以明确 MAC、目标磁盘、安装程序实测序列号与校验过的工件为边界；HTTP 镜像支持范围读取，可生成独立 Kea 子网预留。启动与首次启动分别记录，回报按目标和尝试幂等。环境和现场交接见 [配置说明](infra/dev/README.md#provision-pxe-与实际回采)。
- OS 启动后经通用 Flows 读取实际 OS、Kernel、BIOS 和适用 GPU 软件/身份。基线不一致保留差异；审核后经 CMDB owning command 写入 observed 软件，未核验的设备和 GPU 标识按共享候选处理。显式交付根据默认实际采集与适用基线检查同一 CI 的正式事实，保存部分成功和确切 Revision。Topology 1.8.0 兼容增量见 [消费契约 §22](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#22-provision-实际装机交付消费)。
- `00083–00085` 已在隔离 PostgreSQL 迁移。范围验收覆盖固定清单、镜像内容与 Range、目标盘和回报重放、独立回采结果接线、CMDB 软件与身份审核、部分交付、版本不匹配、项目隔离及项目清理。首次安装使用测试工件，回采通过可控 Flows 结果；现场 BMC、启动网、镜像适配与 GPU 软件部署尚待首个真机组合。既有 [准备阶段浏览器截图](docs/qa/provision/) 对应 0.1.0 页面。
