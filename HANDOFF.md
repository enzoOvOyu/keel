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
| 0.1.0 | 0.2.0 | 0.3.0 | 1.7.0 | 1.22.0 | 1.8.0 | 2.11.0 | 0.21.0 | 0.3.0 |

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
- 权威正文见 [API 治理 §14](contracts/governance/API-CONTRACT-GOVERNANCE.md)、[CMDB API](contracts/design/cmdb/API-CONTRACTS.md) 和 [数据库契约](contracts/data/cmdb/CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md)。既有证据见 [CMDB 前端](docs/qa/cmdb-frontend-closure/)、[状态展示](docs/qa/cmdb-state-presentation/) 和 [型号库](docs/qa/cmdb-catalog/)。
- 已发布型号的功耗核查与新增 Revision 见 [2026-11-18 功耗证据](docs/qa/cmdb-catalog/power-evidence-2026-11-18.md)。SN5610、SN2201 记录官方功耗条件，整机最大功耗仍待准确资料。
- 主开发库通过型号生命周期 API 退役 37 个被同 Variant 新版覆盖的旧版本。保留已入库资产的精确绑定。另有 11 个旧版本仍可用，分别涉及 NVL72 模板路径差异、H100 已发布模板引用、SN2201/SN5610 未完成开局引用。新开局选 DGX B300 `rack-scale-2026-11-16.1`，SN5610/SN2201 选 `official-2026-11-18-power-evidence`。

## Kickoff 两种开局

- 智能资料开局识别工作区按原接口分别展示识别时的双端与校验结果、当前人工判断、采用冻结和正式入库。工程数据表补齐端点槽位、Breakout、管理地址及规划规格，NVL72 保留整柜结构与柜外设备，工作簿参考和知识详情按需展开。入库记录按实际提交状态显示失败分组，原表证据展示工作表、单元格与公式结果。已在 8999 使用 CA2 和 GB300 NVL72 项目做只读浏览器核对。
- 智能资料识别当前为 Skill v9。Kickoff HTTP 1.23.0 在端点设备搜索中增补源表序列号、落位和坐标。自动和区域重读共用合并格、公式缓存及同工作簿精确引用。按来源范围和强身份关联设备，按物理端口合并互补证据，人工修正只重算相关端接。重试复用成功区域检查点。确认采用冻结成员，分组写入按固定依赖顺序，序列号冲突隔离到单台设备。六份原表的 24,696 条明文双端独立核对均一致。识别效果、真实入库及场景边界见[验收记录](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md#skill-v9-六份原表与正式写入验收2026-11-22)。
- 资料识别 Skill v8 在归并设备并建立稳定端点索引后执行 AI 角色分析。工程分类使用已登记用途、角色、型号及关联设备 ID。首轮略过的结构区域可按原表术语发起 RAGFlow 局部复判，适用补充需有原表单元格和知识引用。缺少角色提案与实际处理失败分别记录。审核按端点设备身份、物理端口冲突及原文映射区域组织，搜索和分页沿同一项目及导入批次。Kickoff HTTP 1.22.0 扩展既有 review-queues、candidate-selection 和 reconcile。一次人工决策可将同组引用关联至已识别设备，或保留冲突端口的正确记录。Go 重查受影响端接，采用与正式提交仍走现有流程。[验收记录](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md#skill-v8-工程归并与审核验收2026-11-22)
- 智能资料识别和重新关联共用设备归并。按明确资产标识和唯一来源名称归属地址规划，原行作为设备引用证据保留。分隔符不同的来源标签需机柜和 U 位同时印证后才解析为同一设备。六份原表在空项目复跑保持 36,683 条完整双端，可采用端接从 19,801 增至 25,821。CA2 逐对核对的 4,506 条全部恢复，抽验一条及两端设备真实入库并在 Topology 固定版本读回。[交付验收](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md#跨表设备归并交付验收2026-11-22)
- `8235c54` 在六个无 CI 独立项目全量复跑，六份原件的 36,683 条完整双端与 v7 逐对一致，19,801 条通过端接规则。CA2 新批次为 2,522 条，历史候选重算为 6,996 条。同名的缺类型候选导致 113 个真实设备名称发生误歧义，影响 4,506 条原可采用端接。具体分表、核对结果和运行批次见[六份原表全量复跑](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md#端接整改后六份原表全量复跑2026-11-22)。
- 智能资料开局先解析正式 CI 或同批设备候选，再按原表端口、槽位、Breakout 和方案范围校验端接。明确类型的端接表设备可生成带来源证据的规划候选。采用预览将依赖设备纳入同一次确认，写入设备后按候选 `result_ci_id` 解析真实端口并通过原 CMDB 端接服务提交。重新核对关联复用现有 `/kickoff/imports/{id}/reconcile` 和已识别候选。资料核查按实际端点缺项分组，保留真实冲突及重复记录证据。HTTP 版本和规划事实层沿现有契约。CA2 对照有 6,996 条可采用端接，抽取其中一条完成真实提交与 Topology 固定 Revision 消费。[验收记录](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md#端接候选依赖整改2026-11-22)
- 资料识别审核的六类状态由后端统一投影。真实端点身份缺口进入「需要判断」，已定位到待完善设备的端接进入「系统待关联」，设备修正后自动重查。原文待映射按资料区域查看，已过滤辅助信息在资料来源显示。Go 代码由 `keel-v2-dev-backend` 重启加载，前后端版本通过 8999 的实际请求验证。
- 资料识别 Skill v7 将 PSU/PDU 出口和相位回路作为供电规划证据。重复表头、占位与确定的布局中间计算进入资料来源内折叠的「已过滤的辅助信息」。Kickoff HTTP 1.21.0 在 `/kickoff/candidates/{candidateId}/resolve` 增加 `restore_reference`，经审核权限恢复为工程参考。概览按工程域记录可采用、待关联、需判断及实际问题组。RAGFlow 由术语疑点或影响连接的未知设备角色触发。六份原表通过实跑进入待审核，36,683 条完整端点对逐对保持，CA1 纠正 1,600 条供电误判。验收止于识别与审核分流。[v7 六份原表对照](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md#skill-v7-六份原表实跑2026-11-22)
- 资料识别 Skill v6 扩展并排次表和非端接主表的区域采样。Go 保留明确字段、隔离原表标注的备线和备选记录、核对唯一设备别名及物理端口冲突。跨表角色推断优先处理涉及端接的未知设备组。RAGFlow 专项检索后由 Skill 局部复判，适用的字段和区域用途修正同时引用原表和知识证据。运行摘要分别记检索命中、模型收到和修正采纳。人工核查按缺失的 A/Z 字段及端接冲突原因提供入口。六份原表复跑与固定 Revision 验收等待用户调度。
- 资料识别 Skill v5 优先采样分区边界与并排次表。文档理解按原表技术术语触发 RAGFlow 局部补查，覆盖设备归属、网络用途、端口记法和设备规格。跨表身份与确定性端接归并先于角色推断。入库关系解析保留原表明示槽位与 Breakout 分支，已有精确端口优先复用，未知硬件归属保留为带限定名称的规划端接。全量样本及现场复测等待用户指令。
- 资料识别复测修复明确 A/Z 表头及序列号落位回退，备线号和到货记录归参考。厂商缺失时保留来源 SN，明确的规划设备仍可采用。批量采用真实写入按依赖先排序再取 200 组。真实切片和独立项目采用入库的结果见 [复测与入库修复](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md#复测发现与入库修复)。
- RAGFlow v1.0.0 在独立 Compose 项目 `keel-ragflow` 运行。Keel 使用专用账号的已配置 Embedding，通过 `gpu-platform`、`network-infrastructure`、`device-specifications` 消费固定知识版本 `keel-kickoff-pilot-20261121.1`。六份已审核资料完成索引，共 480 个片段。检索按命中文档核对审批、版本与设备系列，识别检查点保留实际发送的摘录，原始 Excel 单元格仍是工程事实证据。[实施与验收](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md) · [部署与配置](infra/ragflow/README.md)
- 资料全表复跑的直读分支保留解析错误与分片暂停信号。旧分片没有可靠的全表完成证明，首次复跑重新读取原文件，后续沿 `keel-stream.2` 复用同项目、同源的成功分片。
- 新建 AI Provider 可仅保存连接。初始推理模型选填，详情页「配置向量模型」带当前 Provider 进入 RAGFlow 向量验证。推理测试继续使用 Chat Completions 或 Responses；向量模型由 RAGFlow 调用 Embedding 接口。

- 智能资料识别复用 GPU 参数、SkillRunner、Knowledge Pack 和工程证据。Kickoff HTTP 1.19.0 提供管理员诊断。服务故障或上下文超限沿原识别路径继续，保留原表候选。结构能力包括同源解析切片复用、次表识别、资产编号／SN／GUID 归属、反向重复及逐端接冲突核查。识别页将已读出双端和冲突分别展示，等待设备绑定由原采用流程处理。CMDB／Topology HTTP 契约保持冻结。[真实工作簿与正式效果验收边界](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md)

- 真实端接资料识别回归（2026-11-20）：复用现有智能资料识别链路。XLSX 空白尾列不计入有效列宽，真实公式和物理坐标保留。双端字段由明确表头和列段识别，合并设备字段追溯到锚点。只有同源证据能唯一关联时才绑定设备候选，无正式名称的规划设备仍待核对。线缆长度原文 `5M`、`10M` 分别表示 5 米、10 米。逐字段证据用米展示已确认单位的长度，接口 `length_mm` 按既有契约用毫米传递。估算长度独立保存。同一任务和识别版本的终态工程汇总复用检查点，实时审核计数仍由候选计算。CA4 真实 API 从 41 条提升为 159 条端接候选，154 条有规范长度，89 条关联到尚无正式名称的设备候选。CA1–CA4 原表经过解析与端接提取回归。NVL72 原样例仍识别 18 整柜、324 计算托盘和 216 条已对账带外端接。验收均止于识别，未采用或入库。
- CA1–CA4 的真实增强回归均到待审核。CA2 修复后批次 `01a1fcff-112d-7186-b60d-280f827f7b78` 完整读取 32 张表、22,107 行并生成 15,093 条端接候选。此前漏读的 `SPX`、`ETH-2k` 和八张 `GPU-2k` 分表共 9,370 条明文端接，与原行的两端设备和端口逐一核对一致。隔离库验证了原采用与入库、固定 Revision 捕获和 Topology 准备。真实工作簿验收在待审核结束。正式准确率量化仍需任务书原表对应和人工标注。

- Kickoff HTTP 1.15.0。资料确认冻结候选，用户再确认入库。正式写入和终止性审核共用批次结算。迁移 00086 结算已有成功写入、待处理和失败均为零的历史批次。
- 从已入库批次进入场景准备时，三个场景共享该批次的 CMDB Revision。新批次收口时在同一事务中捕获快照并保存 Revision。工程时间取最后一次成功写入时间，记录时间固定在收口，使用最后一次成功 CMDB 写入的操作者校验快照范围。旧批次如果已有固定版本则直接复用，尚无版本的旧批次在首次取用时补固定。用户分别发起 Topology、Fabric、Provision 核算。Fabric 缺项报告与同一批次快照绑定，刷新可恢复。
- 入库按执行批次集中读取证据与源文档版本，然后沿依赖顺序写入。Topology 全范围差额任务从已入库固定 Revision 一次装载授权成员，原子保存场景版本及任务进度。手选范围仍使用既有场景接口。64 台 B300 资料单项目复验入库 252.7 秒（9 批处理合计 238.7 秒，快照捕获 12.0 秒，提交 worker 排队合计约 1.6 秒），Topology 差额 2.8 秒。Revision `e9a3389d-d38d-43c4-a48f-fc73508abbae` 对账 1,120 条端接、30 台 Fabric 交换机，差额规则及分类与旧样例一致。历史 698.1 秒和 642.5 秒来自四路并发，负载与本次不同。

- 交互式规划生成器 `planning-2026-11-19.6` 按逐设备固定 U 位落位。设备需求的带外检查复用正式配线逻辑。独立带外接入直接分配管理口，明确录入汇聚设备后才使用适用的交换机间上联规则。冲突的计算网模式或同组参考规则提示确认，其他平面继续计算。无角色交换机保留资产，增购建议放在规划提示中，由用户在设备需求录入后重新生成。自动配对要求两端有共同速率。
- 交互式生成按逐组型号及端口模式计算同角色交换机容量，RoCE 用途随采用的架构写入规划接口和连接。线缆按各介质路径加安装余量匹配 SKU，支持明确选择光模块配纤。邻近交换机排序使用设备 U 位与安装面；碎片修复仅试排受影响机柜。线缆重算同步更新方案比较值及本轮建议。既有 generation 保留原历史结果，重新生成应用新算法。
- 规划按精确型号模板区分 GPU 计算口、主机管理口、BMC/交换机带外管理口及存储候选。设备需求选择「主机管理网络」交换机后，对同网络组已声明主机管理口生成独立端接，沿已存在的 role/purpose 和 CMDB 规划接口消费；不隐式增加交换机或推导 VLAN。AI 选择有证据的架构和端口模式，容量与缺口由 Go 计算。已批准并启用含 NVIDIA DGX B300 SuperPOD Network Fabrics 的知识包 `01a1f1fb-6a21-7269-a8e2-45520d8d80d6`（53 个来源），旧导入和方案继续按固定版本读取。
- 交互式草稿验收（2026-11-19）：AI 提案平面由架构模式和项目设备角色统一生成；管理网 RJ45 接入先匹配端口介质，再按落位选择。Leaf 上联预算按剩余端口容量增量核算。64 台 DGX B300、48 台 SN5610、5 台 SN2201 的三个方案各生成 2,226 条端接，计算 2,048、主机管理 64、带外 114，目录规格全部匹配；仅两台 SN2201 带外时保留 96 条有效配对并报告缺 16 个接入口。H100/H200/B200 已跑 RoCE、InfiniBand 与 OOB，H200 33 台验证跨 SU，光学组合的固件/安装资格仍保留条件状态。QM9700 与 SN2201 新发精确 MGT 版本，原版本保持历史引用。GB200/GB300 NVL72 已验证整柜与外部配线；GB200 InfiniBand 分支组件仍有待选，GB300 原生 800GbE 缺精确可用组合，原型号未登记的柜内管理 TOR 上联不靠目录猜测。此次测试止于生成、核查及导出。
- 浏览器验收项目 `1b916667-da05-42a7-9505-aa588fae2328`，8 台 DGX B300、24 台 SN5610、1 台 SN2201。确认后 1514 条规划记录全部入库。固定 CMDB Revision `ac7e9994-fb45-47ac-9daa-c11aa09f87bf` 中，Topology 读取 288 条端接，32 条 OOB 接入占用 64 个唯一端口；Fabric 发布同版本输入并读取 25 台交换机，含单独的 OOB 角色。[集中检查](docs/qa/kickoff-interactive/generator-review-1440.png) · [Fabric 设备](docs/qa/kickoff-interactive/generator-fabric-1440.png)

- 项目只选择一种开局，选择后冻结另一个入口。智能资料开局聚焦 XLSX/CSV：解析产物进入对象存储，Go Skill Runner 组织结构分析、固定 Knowledge Pack 检索、AI 候选和确定性批量提取。可直接采纳的事实与需人工判断的歧义分开呈现；识别工作区和持久任务记录按项目恢复。
- 资料识别 GPU 上下文与工程分组（2026-11-19）：用户选定的 GB200 / GB300 优先检索架构和整柜章节；预留原表型号检索。明确设备、位置与双端列可在模型漏区时直接提取。端接分组标题保留原文，端接速率单独记录。识别概览按同柜实际设备清单汇总 NVL72 结构；资料无精确代际时，所选 GPU 只显示为项目参考。同柜证据明确时直接补齐缺失的托盘类别。Go 原表回归及真实浏览器验证 `docs/test.xlsx` 的 18 柜、带外专表的 5 个分组和 216 条完整端接。实测止于待核对，4 个 AI 角色组超时。[识别概览](docs/qa/kickoff-skill-quality/gb300-source-recognition.png)
- 识别工作区在主栏的当前任务标题处切换任务，默认打开最新任务，菜单沿用任务分页。资料来源随任务切换并直接显示文件及已识别区段。 “查看未完成内容”在概览按处理阶段和原因展开 Skill 异常；有待识别原文时沿用工程数据筛选。
- 资料开局依次进行候选确认、采用冻结、CMDB 入库。型号精准匹配和模板复用帮助补齐，但型号缺失按实际用途提示。未入库候选和已捕获 Revision 的事实分别处理。
- 智能资料识别按明确区域区分设备与端接明细、机柜 U 轴、空间网格、距离估算、物料和规划电力。跨表补齐使用同一源文件内可追溯的规格、设备别名与机柜标识，保留原值和证据。CMDB 以已发布型号提供可唯一匹配的线缆和光模块版本，缺规格保留工程候选。已匹配设备高度可辅助落位，安装面和未确认的几何仍由项目确认。
- 原始 MM Layout 工作簿导入验收批次 `01a1f70f-2b4d-7d9d-9cbf-424024736853` 到达待审核。18 个 NVL72 整柜、112 台管理与存储服务器、7,154 条带双端标签的端接及毫米长度可对账，432 条路径估算独立保留。已识别 57 个机柜网格点、57 份机柜电力记录、38 行物料清单，4,239 条端接关联精确线缆型号版本。此批次验证识别与候选富化。
- 智能资料「识别概览」读取 Skill 工程汇总和当前批次候选。原始 MM Layout 批次分别展示 18 个 NVL72 整柜及装配成员、189 台独立网络设备、28 台管理与控制服务器、84 台存储服务器。概览保持原有整柜概览和大数字布局，整柜外设备单列，工程明细从工程数据查看。已识别两端标签但对端身份无法解析且未出现在本批设备清单的端接进入「需要你判断」，可按组打开端点修正表单。该批次共 4 条（ISP-1 至 ISP-4）。同批已识别设备的关联依赖继续由后台处理。
- NVL72 的装配归属和端接按已采用候选入库。提交阶段按 CMDB 每次 200 条的上限分批解析身份和关系，再按原执行组提交；既有冻结批次可重试未写入成员。
- 型号配置可核对每组当前正式型号、配置版本及数量。换型后台保存后，由用户选择是否重新识别；重识别从原批次按稳定来源对象继承人工选择的精确版本，再走正常目录校验。Kickoff OpenAPI 1.17.0 在既有型号分组查询增加 `matched_models`。
- 32 台 B300 智能资料开局实测见 [测试规划表](docs/B300-32-kickoff-test.xlsx)，项目 `qa-b300-32-mwm89vbs`。识别、采用、入库共写入 32 台服务器、22 台交换机、12 个机柜和 56 条 OOB 端接；两张计算网端接表各 256 行遇到 `AI_CONTEXT_LIMIT`，批次为部分入库。Topology 从固定 Revision `30b97716-ee09-409c-b7e5-5854cbc609c3` 读取上述规划事实，Fabric 准备返回 `FABRIC_PLANNING_COMMIT_REQUIRED`。测试表使用仓库 B300 样例生成，指定的 MM Layout 模板待提供。
- Skill 优化后在 `qa-b300-32-mwm8vny1` 复测。两张 256 行计算网端接表各取 5 行样本，网关未报上下文超限。通过固定 CMDB Revision `f73eeba9-911a-4b69-9c87-202a61a5903a`，逐一确认 568 条双端配对及原表行均正确。32 台服务器、22 台交换机和 12 个机柜在该项目可见。另有 48 条待处理或参考记录，整个批次仍为部分入库，Fabric 准备返回 `FABRIC_PLANNING_COMMIT_REQUIRED`。
- 资料开局与交互式共用写入后时间作为快照截止。多区域提取产生派生候选时关闭同源未决占位，已分类的参考资料留证且不计入场景阻塞。两份 B300 工作簿无需忽略合计行，正常收口并由 Fabric 对账 568/568（22 台）和 1,120/1,120（30 台）。历史已发布 Revision 维持原内容。Kickoff HTTP 1.16.1 增加审核任务的可选 `worker_queued`，采用区与任务记录据此区分排队和执行。B300 工程输入暂不展示 InfiniBand，旧 B300 IB 草稿在保存时清除 IB 参数。 [B300 网络选项](docs/qa/kickoff-review/b300-network-options-1440.png) · [资料开局 Fabric 对账](docs/qa/kickoff-review/source-import-b300-64-fabric-1440.png)
- 资料开局在审核前按设备、机柜、起始 U 和高度对账多设备机柜汇总，复用已覆盖的逐设备记录，并保留原表为参考证据。汇总中明确但未覆盖的落位进入既有审核，未知安装面继续核对。32 台 B300 原工作簿的 12 条汇总自动归为参考，622 条正常入库，Fabric 固定快照逐对验证 568 条端接、22 台交换机，无需手动忽略。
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
- 场景准备沿消费者固定契约计算差额。Topology 用对应 Revision，必要的缺项和投影能力缺口分开报告；Fabric 可消费固定 Network Input Release，涉及正式 IPAM 的链路按其发布依赖。Provision 以固定装机输入创建批次，合格的实际回采可发布正式交付。
- 场景准备 → 网络实施准备已接入计算缺项。按完成入库版本检查 Fabric 消费缺项，只呈现问题与处理入口。地址指引到 Fabric 实施设备。见 [消费契约 §14](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#14-kickoff-网络实施缺项检查)。
- 资料开局显式接口可绑定同设备物理端口，明确地址作为已审核规划来源供 Fabric 使用。网络实施准备按实际端口、端接和用途检查，移除通用的「缺接口」。Fabric 端口配置草案按已选方案复用固定快照端接，独立 OOB 从 RoCE 和路由生成范围排除。32/64 台 B300 资料快照实际生成 22/30 台交换机的 848/1664 个端口目标。两组各 6 台 OOB 均保留端口目标。[缺项检查](docs/qa/fabric-implementation/source-preparation-gaps-1440.png)及[单设备地址录入](docs/qa/fabric-implementation/source-address-field-1440.png)已在浏览器验收。
- 入口见 [Kickoff 契约](contracts/design/kickoff/API-AND-EVENT-CONTRACTS.md)、[交互式任务书](Keel-Kickoff-Interactive-Engineering-Taskbook.md) 和 [Fabric 输入契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md)。证据见 [资料 Skill](docs/qa/kickoff-skill-quality/)、[规划知识](docs/qa/kickoff-planning-knowledge/) 和 [Topology 补录](docs/qa/kickoff-topology-preparation/)。资料识别小样本通过，跨文件准确率和生产吞吐待评估。

### 交互式开局 NVL72 独立建模整改

- GB200、GB300 NVL72 按每个计算组的精确型号版本建模。整柜系统独占位置并按装配模板生成子资产，依据明确端口和用途规划外联；内部工厂连接不计入现场线缆采购。官方目录数据和装配边界见 [NVL72 型号证据](docs/qa/cmdb-nvl72-official/) 与 [开局验收](docs/qa/kickoff-rack-scale/)。

- `planning-2026-11-19.10` 修复交互式入库截止时间漏收同批后写端接、Fabric 实施设备误计柜内 TOR、整柜供电不足误报缺位置。真实入库后的固定快照已逐条对齐 GB200 的 300 条和 GB300 的 298 条端接，完成机柜消费及 GB200 Fabric 规划交接。普通 64 台 B300 回归保持 2,160 条端接。采购缺项和浏览器回执见上方验收记录。

## Topology 模块最终冻结交接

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
