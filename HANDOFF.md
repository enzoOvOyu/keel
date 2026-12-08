# Keel V2.1.8 当前开发交接

**收口日期 2026-11-25。** 从当前模块和用户任务继续，旧阶段、历史实现和验收过程可在 Git 及各模块证据中查阅。工作方式见 [AGENTS.md](AGENTS.md)。

- 本地开发入口为前端 `8999`、后端 `8082`、数据库 `keel_dev`、Kestra OSS `2.0.7`。本地开发数据库已应用迁移 `00119`。外部访问与热更新沿现有代理和 `KEEL_VITE_CLIENT_PORT` 配置。 [开发环境](infra/dev/README.md)
- 正式 HTTP 版本、生成客户端和消费规范集中在契约总表。`2aa314f` 已同步九模块版本、两处 CMDB 兼容入口与打包产物，并修正 Kickoff 既有请求头和 Provision 独立契约的会话引用。本地九模块代表性只读接口已验证。 [契约总表](contracts/README.md)
- 工程链路沿 **Kickoff 确认入库 → CMDB 固定 Revision → 三个场景按用途消费**。Fabric／Provision 回写实际事实并分别形成交付，Topology 在相应周期读取精确版本，Flows 承担模块发起的执行。规划、型号预期、观测和核验各有独立含义。 [交付状态规则](contracts/governance/API-CONTRACT-GOVERNANCE.md#14-交付阶段状态与消费基线2026-11-16已批准)

## 平台、账号与项目

- 登录进入工程驾驶舱 `/`，页头可创建项目。未选项目时，侧栏仍展示各工程模块及子菜单。点击项目功能会打开顶栏项目选择器，选定后进入刚才点击的功能。工程路由、权限和请求上下文按项目隔离，适用的部署范围作为可选参数，租户归属在服务端处理。 [请求上下文](keel-v2-master-spec/00-master/ADR-PROJECT-WORKSPACE-REQUEST-CONTEXT.md)
- 管理入口为「用户」「用户权限」与 Admin 的项目设置 `/admin/projects`。项目永久删除由 Project API 0.4.0 接受并后台执行，`GET /projects/{project_id}/deletion` 返回清理状态。清理范围含项目专属数据库记录、凭据、对象、Kestra 执行及 Kea 引导，保留共享资产、全局目录和平台审计。任务失败保留重试入口。 [项目 API](contracts/openapi/project.yaml) · [驾驶舱验收](docs/qa/engineering-dashboard/)
- 2026-11-28 清理本地 `keel_dev` 的 140 个历史项目并核对残留，项目数为 0。项目文件前缀以及对应 Kestra 执行、版本、日志、指标和触发器均已清理。浏览器对含实际上传文件的验证项目提交永久删除，184 毫秒收到 202，约 2.3 秒后查到完成，项目和文件均已移除。Kestra 旧执行按命名空间查询，兼容无 kind 的记录，Flow 历史修订在最终删除前处理。
- 2026-12-07 本地 `keel_dev` 经项目删除队列永久清理 17 个项目，仅保留 SU 规划的 B300 大型（`d420bd89`）、B200 大型（`b0c78a51`）和 GB300 NVL72 大型（`05dbb571`）。17 个任务均成功。已对照项目、Kickoff 导入、CMDB Revision 与项目归属、Fabric 工作区及 Provision 装机交接，核对删除项目均无记录。清理时临时使用的索引与函数查询设置已恢复。
- AI Provider 已接入 Chat Completions 与 Responses 的地址、密钥、模型和连通测试。模块通过 AI Gateway 和任务路由调用，模型输出用于候选与建议，工程判断和写入由所属服务执行。RAGFlow 向量模型由平台配置入口验证。 [RAGFlow 环境](infra/ragflow/README.md)

## CMDB

- 已交付资产总览、资产清单、Asset 360 和型号库。列表与详情消费授权项目事实，按固定快照查询身份、位置、端口、连接、组件和证据。工程交付进度与运维生命周期分别显示。Fabric 发现并关联原 CI 后进入网络实施中，目标核验及显式完成后进入网络实施完成。 [CMDB API 设计](contracts/design/cmdb/API-CONTRACTS.md) · [数据库契约](contracts/data/cmdb/CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md) · [界面验收](docs/qa/cmdb-frontend-closure/)
- 快照捕获批量判定连接两端的成员资格，并一次求出接口状态和邻居证据的设备归属。处理大规模项目时，Kickoff 可生成工程入库基线并进入分块写入。 [连接捕获](services/api/internal/cmdb/revisions.go) · [网络事实捕获](services/api/internal/cmdb/revision_network.go)
- 型号库按 `model_type` 分类，线缆、光模块和转接器分别录入。支持平台和租户目录、候选审核、类型化规格与模板、不可变发布配置。复用精确 Model Revision 补齐预期，保留已确认的实例值。新选型仅列可用发布配置，历史绑定仍精确可读。界面显示「配置名 · 第 N 版」，`publication_number` 表示配置内发布顺序。48U／52U 通用容量模板与 Eaton 精确型号供选择。 [目录核查](docs/qa/cmdb-catalog/catalog-audit-2026-11-24.md)
- 型号库已按原厂资料发布 Dell F710、VAST Ceres 六配置和 HGX B300 GPU 的功耗更新。替代版本覆盖的旧版停用，历史绑定保持精确。另发布 H3C R4900 G7 高性能测试配置的最大功耗和 SN2201、DGX NVL72 的官方规划参考功耗。工程开局切换型号后明确要求选择发布版本，实际核查请求已验证携带精确修订 ID。 [目录复核](docs/qa/cmdb-catalog/catalog-power-and-version-review-2026-11-30.md)
- 型号绑定展开预期组件、槽位、接口和端口模板。实际硬件按实物 CI 记录，「已关联」统计固定版本中显式的实物对应关系。CMDB 硬件页支持关联实际组件，关系保存生效及记录时间、证据与结束历史。Provision 回采后的自动关联缺口见文末。 [Rack 对象与字段契约](contracts/consumption/RACK-CONSUMPTION-CONTRACT.md) · [关联服务](services/api/internal/cmdb/realization.go)
- CMDB 1.19.0 增加固定规划 SU、成员设施、计算平面和端接追踪四个分页分区。工程快照已接入，按同组、同平面读取服务器／计算托盘到 Leaf、Spine、Core 的原 Connection。单独标记已记录的 A/B 共用交换机、机柜、故障域和本机网卡。DGX B300 精确型号支持 GPU 参考索引与 OSFP/CX8 的映射。共用 PDU 或冷却的设备级路径仍依赖现场登记。 [消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#173-cmdb-固定计算规划查询)
- 独立 QA 项目 `ff5c642a-4a33-4841-bb4b-49f9d7328ed6` 从交互生成到正式入库，固定 Revision `490b8d21-24d4-49a0-b629-65ba3556c759` 读回 4 台 DGX B300、32 GPU、136 条规划端接。指定设备分页读取 80 条链路，包括 16 条带 GPU 参考索引的接入和 64 条 Leaf–Spine。两平面共用 1 个机柜、32 个本机网卡。柜内 PDU 与冷却分区另有独立 PostgreSQL 工程事实回归。 [桌面验收](docs/qa/cmdb-frontend-closure/compute-reference-trace-1440.png)
- 项目下新增 CMDB「备件库」`/cmdb/spares`。CMDB 1.11.0 沿用时态项目归属的 `assignment_role=spare`，可搜索并打开原 CI。 [备件契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#15-项目备件与网络实施范围)

## Kickoff

项目选择智能资料开局或交互式工程开局后保持单一模式。任务按项目持久化。正式入库收口固定 CMDB Revision，有效时间覆盖本批最后一次成功写入，按依赖分块写入并支持重试。资料别名解析用于资料候选。交互式生成规划按精确设备名称与稳定身份解析端点。 [Kickoff API 设计](contracts/design/kickoff/API-AND-EVENT-CONTRACTS.md)

### 智能资料开局

- 当前识别器为 `engineering-skill-v9`，文档与通用证据提示分别是 `engineering-document-v16` 和 `engineering-evidence-v7`。XLSX／CSV 原件与解析结果留在项目对象存储。明确结构由确定性提取处理，复杂区域由 AI Gateway 理解，Go 校验证据、合并格和公式、跨表身份、真实端点及重复关系。柜号别名需有原表同柜依据。知识来自工程规则、已批准 Knowledge Pack 和项目资料，RAGFlow 只提供经来源版本筛选的参照。 [入口](services/api/internal/kickoff/pipeline.go) · [Skill 设计](keel-v2-master-spec/05-kickoff/04-agent-skill/ENGINEERING-AGENT-SKILL.md)
- 识别成果按 GPU 工程、管理／存储／CPU 工程和其他资料组织。保留资料来源、系统待关联、需判断、待映射及已处理信息。匹配发布型号用于辅助补齐，原表明确值优先。用户确认候选、确认采用并冻结，再提交正式 CMDB 入库。真正的身份冲突或缺端保留证据和处理入口。
- 六份原表验收已核对 24,696 条明文双端，25,427 条已写端接在固定 Planning 快照逐条读回，RAGFlow 结果送入模型 13 次，原表证据支持的生效修正为 0。该轮六批为部分入库，未达到 Fabric 的正式批次要求。CA2 的 4 台序列号冲突设备与 384 条依赖端接属于该批次的残留。独立的 32／64 台 B300 资料样例核对 568／1,120 条端接，22／30 台交换机形成 848／1,664 个 Fabric 配置端口目标。 [六表验收](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md) · [B300 Fabric 对账](docs/qa/kickoff-review/source-import-b300-64-fabric-1440.png)

### 交互式工程开局

**生成器定版基线。** 算法 `planning-2026-12-07.1`，Kickoff OpenAPI `1.59.0`。按精确型号、网络组、接口模式和交换机选择厂商 SU。2–8 台 DGX NDR 可核算双 QM9700 的 BasePOD 接线；B300 Spectrum-X 可在同一官方 SU 下比较 64 台参考接线和 32 台工程接线块。故障规模按各方案的实际端口对计算，NVL72 计到外联计算托盘。RAGFlow 按适用产品和技术检索已发布知识包。[生成器](services/api/internal/kickoff/planning/reference_plans.go) · [逐型号 SU、接线来源与字段](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1712-本期工程方案)

**工程输入网络选型。** Kickoff OpenAPI `1.69.0`。现有 BOM 加入需求后，选型区按完整草稿自动刷新推荐。后端按已发布配置和同组库存核算可用候选，也展示型号或交换机不足时的有条件建议。每个候选都有各自的线速、定容设备组和接线预览，左侧选择与原画布联动。确认时把候选身份和接法写入草稿，由既有工程输入流程保存；生成重新核对本期设备并沿用该接法。型号、物料及机房资源影响建议复用。RAGFlow 定容和逐端口接线分专题检索，保留固定知识包、片段位置与引用。B300 的 Spectrum-X 与 XDR 候选按型号和交换机能力匹配。定向回归覆盖两种参考及组间隔离，B300 草稿 `ba6245ec` 已在独立后端核对确认与画布请求。Rubin Enterprise 已发布整柜、计算托盘、四款 Spectrum-6 和两款 1.6T 光模块，共八个型号修订；四份 NVIDIA 公开资料已提取 66 个片段并进入硬件矩阵活动知识包。跨 SU 并发校验从实际接入关系读取平面，P8 已回归。现有型号库可登记已核实的无源配线面板通道，Kickoff 按明确接线表生成逐通道物理段并按实际共用缆件计料。CMDB 1.28.0 固定规划路径与长度，Topology 1.24.0 对完整路径做双向验证，Fabric 从同一固定版本读取配置对端。接线表可指定计算双端、实际 Plane／Rail、单向线速及直连或无源路径。指定范围保留已选交换机并覆盖每台计算节点，其他网络组继续正常求解。整柜可从型号库直接绑定已发布配置。Rubin NCP #1151654 的自动选型仍需 OEM 和布线厂商的确切 SKU、CPO 端口规格及面板通道表。工程接线表已接入 CVT XLSX 与 JSON。XLSX 按 Circuit-ID 和段序组合 Links／Patch，精确匹配已发布料号并核对双端及面板通道。导入显示原表行号，用户确认后应用到当前草稿。 [型号发布回读](keel-v2-master-spec/04-cmdb/catalog-seed/spectrum6-rubin-publication.json) [选型与消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1712-本期工程方案)
- BOM 选型回归覆盖仅主机的有条件推荐、B300 同一参考的两种接法、确认接法传入生成、库存及光模块改变后的失效提示和 Rubin 两类参考的证据边界。浏览器核对 B300 小型草稿 `faaf8239` 应用已有 BOM 后自动刷新推荐，大型草稿 `224e238d` 确认同面双 Rail 后保留 `paired_rails` 和稳定选型 ID。新项目 `26cf0fe6-f258-4bd8-8f2c-9a6588edfef7` 复用小型 BOM 草稿参数，完成正式入库。Topology 和 Fabric 在同一 Planning Revision `4ec5d624-c073-4e8d-92e7-8346fe12c4e5` 各消费 36 条端接，双端身份、Plane、Rail、线速和事实状态一致，Fabric 设备范围为 3 台交换机。 [任务书及验收](Keel-Kickoff-BOM-Network-Architecture-Taskbook.md#附录--升级前的验收记录)
- BOM 的 CPU、管理和存储接入共用网络预览及规划生成。型号库端口和同组交换机决定带内、独立存储或明确可共网的接法，专用存储按双方兼容线速确定主机和设备两侧。已确认的容量与接法优先。固定知识包按 BasePOD、B300 和产品专项证据检索。用 B300 大型输入及对象存储工程快照只读回放，显式与自动两路均生成计算 4,096、带内 132、带外 236、存储 294 条端接。独立 API 另验证纯 CPU、纯存储和混合输入预览。 [网络消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1712-本期工程方案) · [知识现状](docs/knowledge/README.md#cpu-与存储组网证据)
- 128 台 B300 混合项目使用已确认的 `paired_rails` 生成并入库。Planning Revision `83c179d3-b0a3-41a4-9d94-627aa9060b72` 与生成记录的 4,752 条端接双端配对无差异，Topology 和 Fabric 已绑定该版本并通过端接抽查。Fabric 实施范围为 68 台交换机。样例施工路径依据不足的 4,094 条连接保留待选标准长度。 [验收细节](Keel-Kickoff-BOM-Network-Architecture-Taskbook.md#附录--升级前的验收记录)
- **Vera Rubin NCP。** Kickoff 1.70.0、生成器 `planning-2026-12-08.6` 按 NVOnline #1151654 为 SN6600-LD、SN6810-LD、SN6800-LD 求 14 柜八平面方案的参考定容。三种实现按各自正式料号计算库存，平面归属按实际机箱分别呈现。已发布的结构化规则索引加入活动知识包 `01a25609-1998-71d1-96c8-48576764083a`，共 70 个来源。原 PDF 留在本地授权范围。历史草稿沿用其引用的包。 [定容依据](docs/knowledge/RUBIN-NCP-SPX-RULES.md) · [消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1712-本期工程方案)
- **交互式开局 1.71.0。** 确认已核查的工程输入后直接启动原后台生成。生成器 `planning-2026-12-08.7` 将 Rubin 定容、库存差额、32 条每托盘的参考 Lane 及固定知识索引保存到该次计划。集中核查可重开参考候选；经施工校验的候选进入正式方案。已将八平面整柜及托盘两个独立变体通过 CMDB 发布回读。参考托盘按第 14、29–32 页与 CVT 定义展开，RHS 光模块按精确参考端口和已发布料号匹配。OEM 现场别名、指定面板料号、通道和项目光路继续由实际工程证据提供。布局与四类 BOM 自动产出完整可施工候选、CMX／HPS／控制网专项及 Astra／EVPN 交接、RAGFlow 专项命中和同版本下游验收仍未完成。 [型号发布回读](keel-v2-master-spec/04-cmdb/catalog-seed/spectrum6-rubin-publication.json) · [升级任务书](Keel-Kickoff-BOM-Network-Architecture-Taskbook.md)
  14 柜按已保存输入浏览器验收生成 `01a25631-6a77-73cc-a049-95149368d602`。一次确认提交后台，集中核查可切换 3 个参考选项，均为 8,064 条参考接入 Lane，实际生成施工端接 0 条。该轮使用已保存的草稿，未覆盖重新上传五份文件、光路装配和下游发布。
- **Rubin 逐端口求解。** Kickoff 1.72.0、生成器 `planning-2026-12-08.8` 从当前 BOM 分配 Leaf／Spine，按已发布托盘和交换机配置生成各自独立的候选记录。带内／存储／OOB 沿用原有求解。未完成实物光路核查的接线拥有稳定双端、Plane、Rail 和 SU，可分页、筛选和导出，在施工端接之外单独计数。14 柜 SN6600-LD 草稿生成 `01a2564d-d700-7be3-8313-87541e75c03e` 回读 8,064 条接入、8,064 条上联，每平面各 2,016 条合计 Lane。该样例未提供合格光路，施工端接 0 条，单次任务约 2.9 秒。双候选测试 `01a25652-6a4e-7eb8-bef5-16141f86c729` 在实际 API 中分别回读 SN6600-LD、SN6800-LD 的 16,128 条待核 Lane，浏览器完成方案切换和参考托盘端口下钻，Excel 的「待核光路」独立列出 16,128 条明细。每候选逐 Lane 明细预算 262,144 条，超出仍保留参考定容。SN6800-LD 的 MMC 原生通道与施工导入兼容，该分支实物端口和用料、专用配套网络以及 CMDB 和下游尚未做全链路验收。 [消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1712-本期工程方案)
- **Rubin Kickoff 施工表回填。** 生成器 `planning-2026-12-08.9` 在 50,000 条及以下的待核方案导出 CVT 的 Nodes、Links、Patch。前两张表预填候选设备键、端口路径、Plane、Rail 和线速。按已核实 OEM 配线补入物料和通道后，从网络连接要求的「工程接线表」回传。校验与再次生成都使用候选分配的 Leaf／Spine 键，已验证的施工表直接形成物理记录，不重复添加参考 Lane。确认入库关联当前候选的核验结果。隔离 API 回放通过 16,128 行 Links 导出，空物料回传定位到首条 Links 记录，确认入库返回 `RUBIN_NCP_PHYSICAL_WIRING_REQUIRED`。本地样例仍缺已核定的配线与料号，实际施工计划入库未验收。
- **网络先选，规划后生成。** 生成器 `planning-2026-12-08.10`。工程输入依次录入机房、设备，然后在「网络连接要求」请求基于当前草稿的候选。推荐不会发起完整规划任务。可选约束独立收起，选择写入当前网络组的架构 ID，最后由确认生成动作启动任务。用户已选的 Rubin 实现约束求解；已定容、仅待光路证据的候选可生成参考规划，正式入库仍要求核实的施工端接。已修正预览请求的非空名称，并将本地后端更新到同一代码版本。Rubin 计算接入与上联按候选已发布配置回读 200 Gb/s。浏览器实际完成 14 柜 SN6800-LD `01a25680-013a-750b-aef3-7d91bbe63108`、14 柜 SN6600-LD `01a25681-92f5-715b-9825-3afc56aae96f`、28 柜 SN6800-LD `01a25680-6319-7735-991c-c9d280adc76b`，分别为 16,128、16,128、32,256 条待核参考 Lane，施工端接均为 0 条。7 柜命中 NCP 索引但无可选候选。工作台仍缺小规模可执行规则、Rubin 光路和 OOB 模板，未推进下游验收。
- **Rubin NCP 电力与带外。** 生成器 `planning-2026-12-08.11`，整柜修订 `9c6ef929-c062-4de2-8cdf-f1813d68ca9b` 继承第 39 页每柜 227 kW 建设参考值，并绑定第 16 页的两个独立管理 ToR、Host／BF4 BMC 与 NVLink 托盘端口分工。SN2201_M DC 与三种 Spectrum-6 管理端口已按官方资料发布。14 柜 `01a2568a-d5ac-76be-b287-64214c936019`、28 柜 `01a2568c-56cb-7211-82e3-85e41a8b24a4` 各生成 882／1,764 条柜内 1 Gb/s 管理端接，端点和功耗通过 API 回读。使用两台已登记汇聚时，14 柜 `01a2568d-5aab-7d9a-ae00-ec0f48f4a20a` 再生成 56 条 100 Gb/s 上联，逐 ToR 满足两个独立对端。参考计算 Lane 为 16,128／32,256，计算施工端接为 0。带外铜缆已返回匹配 SKU，案例缺高程和走线路径，标准长度仍待确定。仍需 OEM 柜体、功率架端口与计算光路资料，7 柜双平面和专用南北向网络未完整验收。 [规则与 PDF 命中](docs/knowledge/RUBIN-NCP-SPX-RULES.md) · [型号发布回读](keel-v2-master-spec/04-cmdb/catalog-seed/spectrum6-rubin-publication.json)


**工程输入光模块选型。** 设备需求核查按本期端口组复用生成器的双端匹配；线缆设置可指定已发布模块或恢复自动选型。QM9700 的 32 个数据笼口、DGX B200 的计算笼口已有独立型号修订。旧绑定核查后可由用户切换。[型号发布记录](keel-v2-master-spec/04-cmdb/catalog-seed/ndr-cage-optics-publication.json) · [核查实现](services/api/internal/kickoff/planning/optic_review.go)

**存储接入与方案续写。** 存储组未指定独立对端数时按客户组所选型号、端口用途、线速与接法计算。GB300 单托盘只有一个符合条件的存储口时默认单对端，显式双对端按两条独立路径核查。已确认方案入库失败可在原批次重试。B300 大型项目的 200 台待写设备已全部完成，固定 Revision 为 `ed69acc7-5722-4806-9172-e1496fea7614`，含 9,444 条规划端接。[型号规则](services/api/internal/kickoff/planning/site.go) · [批次续写](services/api/internal/kickoff/planning_confirmation.go)

**交互式规划设备命名。** 生成后用项目短代码、已登记机房机柜、实施位置、设备类型与角色、数字 ID 组成小写名称。迁移 00136 按项目固定生成设备编号，同一键在备选方案和重算中继续沿用。工程记录键和 CMDB 资产匹配键保持稳定。集中核查可打开中英文命名说明，设备与落位、端接、工作簿使用同一名称。已确认入库的规划名称随 CMDB 固定版本消费。现场 hostname、资料识别原名与历史发布独立保留。 2026-12-07 已将 B300 大型项目 `d420bd89` 已确认方案的 206 台设备按该规则更新到 CMDB 原 CI。迁移 00136 已在本地应用。当前资产逐台读回一致。Topology 当前规划发布 `3aed4a32` 使用快照 `4f4a45c2`，保持原 4,758 条端接与原成员。网络实施、装机工作快照 `580ed654` 和 Provision 装机批次 `01a23f21` 已读回新名称，批次更新了 138 台目标。原规划 `a10deb73` 及此前正式实施交付保留发布时的名称。两份 Kickoff 现用方案按各自实际柜位同步 48,404 条设备、落位、端口、接口、端接记录，同一设备沿用编号。Fabric 新交接 `bd02b7b0` 的网络参数与原发布逐项相同，工作区修订 2、方案修订 14 保留五个实施范围。设备 API 核实 68 台交换机均使用新名称。历史命令和执行结果按原版本保留。机柜名包含已登记机房前缀时，设备名中的机柜段使用相对柜号。[命名实现](services/api/internal/kickoff/planning_naming.go) · [集中核查说明](apps/web/src/features/kickoff/PlanningNamingRule.tsx)

**集中核查选择方案。** 通过 `generation_id + solution_key` 选择本期规划。摘要、落位、设备、端接、线缆、备件和 Excel 读取同一份结果。已采用的方案按 `staged_solution` 固定。每套接线按双端、Rail、所属 SU、落位和物料去重。[12 项目逐批验收](docs/qa/kickoff-generator-replan/su-wiring-2026-12-03.md) · [接线规则回归](services/api/internal/kickoff/planning/access_group_test.go) · [集中核查](apps/web/src/features/kickoff/PlanningReview.tsx)
- 集中检查的「备件规划」按本期型号修订汇总实施用量和方案备件，可选填额外备件。整机逐台、线缆和模块按 SKU 数量入项目备件库，随原确认入库固定。已用 B300 项目 `eceb8d86-c35d-4c11-88c5-32bac6ce6b6d` 验收，固定 Revision `893e1557-e52e-45c2-b9ff-8a9eb16ded9a` 完成 730/730 条入库，14 台自动交换机备件和 4 条手填备件记录均未进入 12 台 Fabric 目标或 10 台 Provision 目标。 [规划入库契约](contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md#备件规划)
- Kickoff 1.62.0 的「设备需求」按施工图识别流程在同一卡片切换手动录入与客户 BOM。上传 GPU／CPU／存储／网络清单后，后台的 `kickoff-bom-v1` 经 AI Gateway 定位原表明细和型号、数量、分类字段，Go 回读原值、用已发布型号精确匹配。数量不明确时保留已识别的型号与角色，用户核对后再应用到草稿。「添加设备组」统一提供设备、线缆和光模块入口。线缆和光模块在集中核查按方案显示录入量、用量和自动备件，确认入库时通过原备件归属固定。网络设置由左侧确认按钮应用到画布。 [BOM 与备件消费](contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md#客户-bom) · [Kickoff API](contracts/openapi/kickoff.yaml)
  2026-12-08 在独立项目 `a2cbb4d9-3274-404b-a0c3-8e88c5c98488` 以真实 AI Gateway 复测 8 份合成 XLSX／CSV。识别 22 条明细，其中 17 条可加入、5 条待核对。浏览器验证了保留采购数量歧义及补数量后应用到草稿。 [BOM Skill](services/api/internal/kickoff/skill/bom/SKILL.md)
  同日复用该项目，用常驻 8999 服务复测第二批 8 份合成清单，逐行核对 34 条明细及 36 条排除行。混合存储 BOM 正确区分存储网、带外及存储后端交换机。29 条可应用，5 条因角色或订购数量待核对。规划草稿 `2584e9f5-9fc9-4e10-96b9-2aea2e47397c` 保存后读回 20 个设备组和 7 项物料 SKU。
  随后修复分类切换与上传之间的时序，8 份样例复测均回读到正确任务分类。复用该项目的 B300 小规模验收方案，生成 36 条端接，确认后 203/203 条记录写入。固定 Planning Revision `a17013bf-b97f-42f3-8072-2f705fea3e6d` 的 7 个物料备件 SKU 与集中核查及 Excel「备件规划」逐项一致。本地 dev AI Provider 的互动规划主模型可用上下文调至 65,536 token、输出上限 8,192 token。8 份异构样例合并草稿已通过上下文及结构化输出校验，交换机选型校验拒绝了该提案。新的 B300 小规模草稿由 AI 选中 DGX B300 Spectrum 官方参考，保留知识证据，生成 36 条端接，落位、路径及线缆规格无缺项。

- **网络实施准备。** 交互式开局使用「Fabric 实施交接」绑定当前已入库方案、发布并接收网络输入，显示实际实施设备。资料开局使用原缺项计算。B300 小规模和 H200 小规模已在本地通过浏览器交接。 [消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#14-kickoff-网络实施缺项检查)
- **工程输入与参考选择。** GPU 型号、实际数量和精确发布型号修订定义计算规模，以每个计算组匹配参考架构和适用档位。核查、网络预览与正式生成复用型号端口、速率、模式和定容规则，明确输入优先于推荐。AI Gateway 使用草稿固定知识包和通过来源修订过滤的 RAGFlow 片段辅助选择参考与排序可执行建议，Go 核算设备、落位、容量与端接。有适用参考时可按确定性规则生成。机房资源、设备需求、网络连接和工程约束按同一草稿联动，网络示意显示两端兼容线速。工程约束汇总本期采用的供电、落位、网络冗余和物料限制，缺项定位到原输入。PXE 的启动范围、网口与服务由 Provision 在实施配置中确认。 [参考选择](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#工程输入核查与参考选择) · [工程输入](apps/web/src/features/kickoff/EngineeringConstraints.tsx)
- **南北向端口与管理备件。** `planning-2026-12-01.8` 用精确型号、端口模板和项目存储模式核算逐托盘端接。GB200 M1/M2 与 S1/S2 各归其网；GB300 独立方案每托盘 1×400G 带内和 1×400G 存储，融合方案双口接两个独立对端并记录 `storage_inband`。独立方案要求双存储对端时保留端口缺项。管理交换机依据组内端接定容，自身管理口不计带内负载，自动备件复用既有规划入库与 Fabric 排除路径。12 份固定输入和型号快照回放覆盖六类设备的大小规模，GB200 18/576 个托盘均生成双带内、双存储，GB300 18/504 个均生成一带内、一存储，另以 18 托盘验证融合模式 36 条共网端接。该回放覆盖生成端，没有发布新的项目 Revision。[接线依据](https://docs.nvidia.com/mission-control/docs/north-south-network-deployment-guide/latest/nsnetcfg-input-file-format-manifest.html#gb300-compute-tray-connections)
- **计算网络。** 完整 SU 与本期缩编分开定容。匹配的 H100／H200／B200 InfiniBand 参考可按 32 节点 SU 为 UFM 预留，H200 首档明确区分 31 台计算主机与 32 节点定容。DGX B300 Spectrum-X 完整档按 64 台，小规模按已选端口与上联容量定容，两面各由一台兼容 Leaf 承接时可省去独立 Spine。GB200 SuperPOD 以 8 柜参考 SU 定容，GB300 Spectrum-X 单柜保留 144 条计算接入且无需独立 Spine，多柜按参考档位、Rail 和实际端口核算 Leaf、Spine、Core，超出精确档位提示复核。同一项目允许不同计算组采用 RoCE 或 InfiniBand。按最终端接核算单向速率、逐 SU 及并发跨 SU 容量和故障后接入能力，记录 SU、Compute Pod、Plane、Rail 和有证据的 GPU 槽位亲和。A/B 分柜以实际端接和平面交换机的机柜身份核查，分别报告共用交换机、共柜、未落位或缺失平面。现场供电路由留给现场验收。 [规模核查](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#174-大规模规划核查与-ai-传参) · [分柜复测](docs/qa/kickoff-generator-replan/full-plan-review-2026-12-01.md#ab-分柜核查)
- **非计算网络与整柜。** 带内管理、独立存储与 OOB 分别按设备用途和已选端口生成。独立存储保留 DDN AI400X3、VAST DASE、Dell PowerScale F710 和自定义方案，分别核算主机线速、阵列可达、对端数量及聚合读写目标。共网保留适用主机 Bond 的计划成员；OOB 保留单 BMC 接入，冗余在支持的汇聚层核算。NVL72 按精确整柜配置和装配模板生成设备、柜内管理端接及柜外上联，已发布的 Vertiv 电源架 PMC 按每架一个 1 GbE RJ45 处理。外联对端待定时保留本端预留，从 Fabric 备件候选中排除相关设备。 [存储与整柜网络](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1710-整柜存储与计算交换层的端口预算) · [整柜验收](docs/qa/kickoff-rack-scale/)
- **落位、电力与选型。** 机房与设备组约束共同参与落位，按实际未落位设备试排并建议增柜，全机房供电分区同步柜位成员并保留已确认总容量，独立分区按登记成员计算。上游容量选填，单柜上限参与规划。功耗优先用型号最大值，其次为厂商规划参考，仅有典型值时默认乘 1.25，工程约束可调整该系数，单柜供电预留另算。线缆按两端兼容性、实际路径及施工余量选 SKU，固定规划存标准长度；共用分支物料按总成计数，每条双端分支保留独立 Connection。 [功耗契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1713-设备规划功耗) · [固定规划映射](contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md)
- **集中检查与导出。** 本期摘要展示 GPU、SU、实际架构和机房承载。约束用绿色满足、蓝色选填、黄色需处理及红色未通过。端接按固定生成批次分页，新批次使用迁移 `00125` 的成员索引，历史批次使用紧凑查询。Excel 直接从同一方案导出机房布局、机柜正背视、网络示意、电力、物料和按用途拆分的端接，区分规划走线路径与 SKU 标准长度，端接表按固定修订解析两端模块的型号与料号，修订 ID 单列保留。 `.7` 重新生成 6 项目 12 套方案共 55,330 条端接。GB300 大型工作簿核对 15,654 条端接及 26,368 个已选模块端点。 [集中检查](apps/web/src/features/kickoff/PlanningReview.tsx) · [工作簿](services/api/internal/kickoff/planning_export.go)
- **验收边界。** 最近全量复算用 `.6` 覆盖 H100、H200、B200、B300、GB200、GB300 的 6 个项目和 12 份大小规模草稿，逐条核对 55,330 条端接，该轮缺端、端口重复、未定路径和线缆规格均为 0。`.7` 专项复算 B300／GB300 大小四份方案，设备全部落位，A/B 交换机已分柜。GB300 大型方案端接分组概览实测 515 ms、浏览器展开约 618 ms，Excel 核对 15,654 条端接。以上复算留在集中检查。固定 CMDB Revision 与下游消费按后文专项记录判断，万卡规模端到端、现场供电与应用吞吐仍需实测。超出精确参考档位及有条件 SKU 的项目继续保留对应复核项。 [总复测](docs/qa/kickoff-generator-replan/full-plan-review-2026-12-01.md) · [目录修订记录](docs/qa/kickoff-generator-replan/catalog-closure-2026-11-30.md) · [固定版本对账](docs/qa/kickoff-cmdb-planning/README.md)

- 原六项目新版规划均已生成。B300 测试草稿补足完整 SU 的 16 台 Leaf、8 台 Spine。对已有模拟观测的项目重新入库时，同名 Interface 与 Port 以及并存的 planned／observed 落位触发错误冲突。H100 部分写入 336 项，未产生新 Planning Revision；其余五组停在确认清单。原下游快照继续可读，模拟数据保留原版本。 [逐项目复核](docs/qa/fabric-consumption-completion/six-model-replan-2026-11-29.md)

- 生成端接每 48 条形成一个入库检查点。GB200／GB300 的原 200 条写入块在两分钟工作租约内未能完成时会整块回滚。分批后沿原确认清单续写，固定规划分别读回 4,209／2,161 条，保留两端、线缆和原事实层。 [入库分批](services/api/internal/kickoff/commit_connection_batches.go) · [六型号复测](docs/qa/fabric-consumption-completion/six-gpu-native-retest-2026-11-28.md)

- 「保存并生成」在草稿保存成功后一次写入草稿 ID 和规划生成步骤，草稿列表刷新期间保留这次跳转。新建走查项目 `d97e8ae8-3299-4530-8336-4e59ec6253e9` 中，已有草稿保存后进入第 2 步并可刷新恢复。 [步骤路由](apps/web/src/features/kickoff/Interactive.tsx)

- 工程输入 → 规划生成 → 集中检查 → 场景准备。机房资源在同一卡片切换手工录入或施工图识别。图纸后台任务保留图签、标注、坐标和原图证据。MVAC／HVAC 图提取柜位、冷热通道、围护及朝向，明确适用于柜位或机房的供电证据才进入草稿。缺失的可用功率可直接补填。DZ 验收在单任务中应用了 230 个柜位及空间特征，测试供电数值沿后续规划保留，记录见 `ff55074`。 [任务书](Keel-Kickoff-Interactive-Engineering-Taskbook.md) · [施工图任务](services/api/internal/kickoff/room_drawing.go)
- 上述走查项目以 2 台 DGX B300、2 台 Leaf、2 台 Spine、1 台 OOB 和模拟 3 m 桥架高度生成并入库 368／368 项，含 70 条双端和精确目录 SKU。拓扑准备的 Revision `30e243aa-74e0-4053-8fae-2ab4e26ab484` 人工补录项为 0，同版本物理布线读取 70 条、缺端 0。已从这一版本发布并接收 Fabric 输入。录入 5 个测试管理地址和 4 个 Loopback 后，Plane A 两台交换机确认实施方案 r1。命令生成与发现续测见 Fabric。 [命令生成权限](contracts/openapi/fabric.yaml)
- 同一项目重走「规划生成 → 集中检查 → 导出 → 确认入库」。同柜 BMC 样例按柜内水平路径和施工余量改选 4.57 m（原 7.62 m），跨柜样例选 15.24 m。CMDB 现有线缆在型号与已有值兼容时可原位补齐缺失规格，机柜图跨柜端接卡读取同一线缆长度。新入库批次 `4ce5c03c-c98f-4c61-a088-d462e9627533` 停在 158／368 项成功，210 项回滚，未生成新快照。回采把两个端口的 CI 展示名更新为 `swp7s1`、`swp13s0`，原规划事实仍在同一 CI。入库按展示名查找，漏掉规划名称后重复创建，触发时态唯一约束。修复点是按所属设备与有效规划端口名解析到原稳定 ID，再沿本批次续测场景准备与下游。 [入库端点解析](services/api/internal/cmdb/import_source_connection.go)
- 规划端口按有效规划名复用原 Port CI。交互式批次按原确认续提，旧批次 368／368 项写入 Revision `aecf9a03-7f50-4947-86e9-0551f4c93267` 后发现 5 条同柜 OOB 选型未生效。已确认的交互式重新选型现在更新同一 Cable CI 的 planned 规格与型号绑定。相同项目新批次 `61d0ac28-82a2-4969-9513-53ace4d3e4bf` 入库 368／368 项，Revision `e10b489b-2a48-4fe7-884f-a036b8b64a37` 中 70 条端接的 SKU、长度与型号绑定全部对齐，原 Cable 和 Connection ID 保留。旧快照仍读 7.62 m，新快照读 4.57 m。拓扑准备 0 组补录，五个工作区用同一新版本打开，跨柜 15.24 m 在物理布线下钻的链路追踪及机柜背视均可见。 [提交计划核对](services/api/internal/kickoff/commit_relation_refresh.go) · [线缆规格提交](services/api/internal/cmdb/import_details.go)
- 机房来源切换只替换机柜、布局、路径及机房设施分组，当前存储与客户外联继续随同一工程草稿。未应用的手工布局在保存前就地应用或撤销。设备需求核查与正式生成复用共享供电和故障后上限，并按所选整柜型号读取成员修订；CPU、管理和存储组不进入 GPU 架构筛选。 [布局提交验收](docs/qa/kickoff-network-workspace/room-layout-pending-1440.png)
- GPU 端口需求、模式建议与实际布线共用型号和托盘端口目录。CPU 的两条带内链路优先分配到不同交换机，存储与纯带内交换机分开匹配，BMC 保留独立带外路径。混合 B300 和 GB300 NVL72 两个新建项目均核对生成、CMDB 入库与 Fabric 发布成员数量。记录包含 CPU 网卡、NVL72 管理上联及选线的缺项。 [验收](docs/qa/kickoff-network-handoff/README.md)
- 逐设备计划 Bond、Plane 与 Rail 已随规划端接进入 CMDB 1.15.0 固定版本。Fabric 0.29.0 在方案核查显示成员及对端，原参数编辑可按这些 Port ID 选目标。Topology 1.11.0 可读取明确的计划平面与 Rail。GB300 双平面配置与五个 100 GbE AOC 目录规格已发布。五个新建项目核对生成、入库、消费，共网项目已发布 Provision 输入并建批。 [契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#16-已确认的计划布线及-bond-成员) · [验收](docs/qa/kickoff-network-closure/README.md)
- Kickoff 1.34.0 → CMDB 1.20.0 固定规划新增明确 Cluster→SU、Fabric→Plane／Connection、Rack→设施分区／馈电和 PDU→馈电查询。计划分支总成的型号与标准长度随 Connection 入库。2,000 卡混合组 37,990 项、1,920 卡 InfiniBand 组 28,472 项、704 卡以太网组 16,474 项已逐字段核对生成与确认清单。正式快照结果和剩余工程输入边界见 [三组对账](docs/qa/kickoff-cmdb-planning/README.md)，消费入口见 [固定规划契约](contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md)。
- 88 卡 B300／GB300 NVL72 专项固定 Revision `38a46ffa-bedb-4d11-8056-afabab2c9440` 已复核 1,580 个确认项，读回差异为 0。整柜与托盘端口按各自属主 CI 解析，Fabric 摘要按稳定 ID 返回一条。规模用例继续按各自实际快照判断。 [对账记录](docs/qa/kickoff-cmdb-planning/README.md)
- 生成器 `planning-2026-11-27.2` 与 CMDB 1.21.0 补齐已声明的设备规划 PSU→机柜回路，固定机柜查询保留正常及失效负载和覆盖状态。已生成的柜体规划宽深随机柜资产保存。现场 PSU、插座和接线继续走现场事实。 [固定规划契约](contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md)
- 供电专项固定 Revision `56fc28d8-367e-46ec-84a0-bd8a1d3da318` 已核对 14 个确认项、8 个独立机柜、12 个规划 PSU 位置及 4 个 PDU，差异为 0。生成方案的 PDU 提交统一引用规划机柜资源，修复提前生成同名机柜的问题。 [供电对账](docs/qa/kickoff-cmdb-planning/README.md#cmdb-1210-供电专项)
- 生成器 `planning-2026-11-27.3` 的同名机柜专项固定 Revision `cf9ed5e3-86e0-4f6f-b3b5-34339482882d` 已核对 14 个确认项，差异为 0。新柜身份、设备落位和整柜装配沿机柜资源键；已绑定的机柜沿稳定 CI。 [固定规划契约](contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md)
- 新规划端接在同一事务写完成的 Connection、Cable 和规划属性，固定设备设施查询按 Revision 批量定位。342 项供电与端接专项的固定 Revision `d6c494e1-d57e-4b44-a7e0-a167798597d4` 逐项一致。较早的规模样例、实际写入进度及差异单列在 [对账记录](docs/qa/kickoff-cmdb-planning/README.md#固定版本对账与写入优化)。
- NVL72 按精确型号建模为整柜系统，以稳定父 CI 与装配模板路径生成和读取柜内资产。外联按已登记成员端口和用途规划，内部工厂连接属于装配。柜内实际几何、最大功耗等以证据为准。GB200／GB300 既有 QA 分别对账 300／298 条入库端接，型号和采购边界见 [整柜验收](docs/qa/kickoff-rack-scale/)。
- 最新的 64 台 DGX B300 验收项目为 `00189435-b02b-45fa-aa12-2c3a0f58fc01`。11,054 项已入库，Revision `f29fb32e-7f17-455e-b380-8a5fea2474c8` 对齐 24 柜、115 台设备落位、2,160 条双端与目录长度、4,320 个接口端口映射。Topology 准备为 ready，Fabric 同版待填 51 个管理地址、48 个 Loopback。QA 使用测试场地数据，该次验收未执行现场下发。 [验收记录](docs/qa/kickoff-planning-upgrade/README.md)
- 正式批次 `13764afb-f248-4c39-a80f-60ef818105d5` 曾在 139／11,054 项停住。首个 200 端口分块原超出 120 秒执行窗口。按项目与批次限定真实端点后再展开历史与名称，原分块约 4 秒写完。原批次续提后 60 个分块均成功，固定 Revision `ad312480-8602-4102-a32f-73e737a96c5f`。拓扑准备 0 组补录，按该 Revision 分 11 页读回 2,160 条端接，双端、SKU、长度、平面与 Rail 逐条对齐，五个工作区入口可打开。2,112 条跨柜线缆全部有长度。 [端口解析查询](services/api/internal/cmdb/import_relations.go)

### 场景交接

- Kickoff 1.36.0、CMDB 1.22.0、Fabric 0.31.0 修复固定交接。规划器 `planning-2026-11-28.3` 与 AI 提案 v14 按组保存技术与架构，物理 Ethernet 与 RoCE 意图分别入库，IB 不报 Ethernet Loopback，缺项来自确认方案。DGX NVL72 的 48U 装配和 Supermicro M1 的 48U 几何按精确型号持久化。CPU 可独立开局，存储主机、前端及私有后端分速选型，共用分支按物理总成计数。B300 RoCE／Ethernet、DGX GB300 48U、Dell 和 VAST 样例已由 Fabric 接收固定输入。Supermicro GB200／GB300 的固定 Revision 已由 Topology 读回 48U。Supermicro GB300 的托盘消费整柜登记的平顶 OSFP 要求，原生 800GbE 的 72 条 Leaf–Spine 端接已配光学组合并核对固定版本，72 条托盘上联仍待对应物料。VAST 的 200G 无源光纤分路已按 MPO 出口和两端模块固定版本写入；原布局与同排布置各保留 108 条端接，物料待选均为 0。 交接复查覆盖 15 个项目、71 个 Fabric 网络范围，逐范围核对固定版本和配置目标，已补齐 H200、B200、DGX／OEM GB200、纯 CPU、DDN 及 B300＋H200 混合规划的 Fabric 草案和固定网络范围。计算组保存实际采用的技术和模式；精确参考及其设计缺省仅在匹配后记录；只有带外端接的 Leaf 不再进入默认路由和 Loopback 范围。UFM 型号 MUA960B 已发布 2×NDR、带外端口和 689 W 整机最大功耗。设备需求选定 UFM 后随 IB 计算组生成独立 Leaf 接入，固定版本交接已复测。VAST Gen6 CBox 已发布基础 BMC 和带 i350 管理口的配置，Ceres V2 DBox 已发布管理/IPMI 共口，按一条物理端接处理。最新生成复测止于 Kickoff。DDN 双控制器 M/B 接入带外，四个存储端口跨两个交换机笼口精确分组；VAST 管理共口只生成一条端接。两种规划均无待选和待配。Dell F710 的 8 条 100G 前端链路按两个 10 m 分路总成生成，混合速率分配避开禁用笼口，单机最高功耗 887 W 已计入规划。Supermicro 的具体柜内带外出口和 GB300 原生 800G 托盘到 SN5610 的精确物料仍待确认。QM9700 与 Dell 私有后端的实施配置方案仍待对应适配。 [当前消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#176-按网络组确认实施输入) · [复测及固定版本](docs/qa/kickoff-fabric-preflight/RETEST.md)
- 两种开局共用 Topology 差额核查 `topology-preparation-v7`。首屏直接打开已入库的固定 Planning Revision，按需计算五个视图的差额。正式来源沿入库批次与补录快照的版本链读取，历史草稿及规划备件不计入本期补录。资料开局保留型号、落位及端口补录，NVL72 装配和未入库的端接沿原资料批次处理。交互式规划缺项回到工程输入或集中核查。资料补录后刷新固定成员范围，入库回执保留原 Revision。B300 大小方案浏览器核对了固定版本、旧草稿隔离，五个原大规模项目的历史误报在新 API 中归零。 [准备面板](apps/web/src/features/kickoff/TopologyPreparation.tsx) · [原差额验收](docs/qa/kickoff-topology-preparation/)
- Fabric 依网络输入契约消费明确端口、接口、端接及角色，地址缺口在实施设备录入，正式 IPAM 按发布依赖处理。Provision 从两种开局接受固定 `provision_input`。 [Fabric 输入](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#13-当前-fabric-消费冻结2026-11-18) · [Provision HTTP](contracts/openapi/provision.yaml)
- Fabric 首次接收或更新输入从当前项目的 Kickoff「场景准备 → 网络实施准备」进入。缺项计算完成后，通过「交接到 Fabric」确认当前报告的固定版本。有备件时可在这里批量确认，生成排除备件及关联端接的新版输入。 [交接契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#15-项目备件与网络实施范围) · [备件验收](docs/qa/fabric-spare-handoff/)

- DGX B300 交付贯穿复测固定目录型号对应的官方参考。组网模式与型号参考冲突时返回可调整的工程输入项，兼容模式已通过真实 AI Provider 返回 DGX Spectrum。沿同一固定 CMDB Revision 验证了 Topology、Fabric 和 Provision 的本地交接。 [复测记录](docs/qa/dgx-b300-delivery-retest/)

## Topology

- 五个 Planning 工作区以冻结实现 `a8fe18c` 及此后的已批准增量为基线。全局按实际位置层级聚合，项目有登记 Pod 时才显示这一层，未知位置进入未分组。网络架构使用登记角色、类型、语义束、正交通道和 Bipartite。束线采用兼容的平面、事实层和介质，线宽表达成员数。布线保留矩阵、BioFabric、Port Panel 和完整成员，区分缺端与矩阵外连接。追踪从已登记端点与证据读取物理路径，有合格转发证据时才解释逻辑路径。 [五工作区设计](keel-v2-master-spec/10-topology/TOPOLOGY-FIVE-WORKSPACES.md)
- 统一固定项目、Revision、周期及适用 Release／Delivery。Planning 可查看未发布的准备快照。Topology `1.22.0` 在 Fabric／Provision 有已接受的 CMDB 回采后开放「实施中／装机中」，可刷新回采。工作版本固定查询并复用同一截面，从正式快照列表隐藏。正式交付仍读取对应 Delivery 的精确 Revision。快照切换沿统一入口清除旧选择、成员引用和游标。跨视图传递稳定 ID 与站内返回路径。 [消费契约 §30](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md) · [六项目及浏览器验收](docs/qa/topology-working-view/README.md)
- Global／Network 用轻上下文与 `/global`、`/network` 专用投影。矩阵双轴分页，束线成员与端口按需，Gallery／Room 读摘要，单柜与部件按选择分页。聚合总量独立于显示窗口，成员与分页绑定授权范围、筛选及版本。 [查询和周期契约](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md) · [查询入口](services/api/internal/cmdb/topology_projection.go)
- 机柜保留空间、双面、正背、剖面及端接导航，用户确认的画布采用约 16px/U 等比尺寸。Room 区分规划空间、测绘与示意。NVL72 精确型号启用专用画布，按柜及成员分页查看 PA/PB、南北向、带外和电源管理，背视选择真实线缆。相同快照按正式落位、装配或已审核柜 ID 读取归属。源 U 刻度及模板占高可分别呈现，缺少有效几何时使用装配示意。 [Rack 消费](contracts/consumption/RACK-CONSUMPTION-CONTRACT.md) · [NVL72 验收](docs/qa/topology-nvl72/)
- 「计算补充信息」优先读取明确选定的入库批次，补录后更新原检查范围。机柜 Planning 读取固定快照的可用功率、供电方式、电压、A/B 路、故障域及已写入的规划负载。容量图使用已登记的可用、占用和保留 U。三个已入库项目逐柜核对 36 个柜位、180 个供电字段、93 条落位和 2,440 个端口的计数。NVL72 样例有 PA/PB 各 72 条端接及 4 条带外端接。整柜装配有 37 个子资产，现有型号缺物理柜高和柜内起始 U，采用装配示意。 [机柜投影](services/api/internal/cmdb/topology_projection.go) · [桌面验收](docs/qa/topology-nvl72/planning-supply-1440.png)
- 实际实现从 [工作区入口](apps/web/src/features/topology/Workspace.tsx) 和 [查询适配](apps/web/src/features/topology/query.ts) 定位，具体图形看对应视图的设计。已有证据见 [概览](docs/qa/topology-overviews/)、[布线与追踪](docs/qa/topology-cabling-trace/) 和 [快照切换](docs/qa/topology-snapshots/)。
- 网络架构与物理布线按固定规划快照展示端点用途、网络组、Plane、Rail、Bond 和线缆型号版本。网络实施页按交付、实际 Revision 和设备读取八类回采事实，保留原规划参照。CMDB `1.16.0` 选择性记录经核验的端口 VLAN 与网桥。 [字段对账与验收](docs/qa/kickoff-fabric-topology-audit/README.md)
- Topology `1.21.0` 全局拓扑用按登记位置排列的机柜索引，搜索按稳定 CI 定位。柜内目录、Server × Leaf 矩阵、跨柜连接及原始端接在同一工作区打开。位置摘要跨分页返回未定位总数。首屏只读位置摘要，开启连接层后读取真实连接。 [消费契约](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#17-global--network-dedicated-planning-projections--openapi-15)
- Topology `1.20.0` 网络架构用固定快照并列展示计算与存储、带内、带外。A/B 同 CI 的独立口共用设备节点。范围可细化到 Fabric、Pod、SU、Rail，设备邻接按对端 CI 分页并返回完整计数，具体端接按选定对端另查。实施回采沿 Fabric Delivery 与实际 Revision，装机沿对应 Provision Delivery。 [消费契约](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#29-network-architecture-多平面与-podtopology-http-1200) · [验收](docs/qa/topology-cabling-trace/NETWORK-ATLAS.md)
- Topology `1.13.0` 的物理布线可组合固定 Revision、SU、计算 Plane 和 Rail。新增 SU 成员、跨柜、Rail 与 Leaf、Spine 与 Core、GPU 路径和共同故障点矩阵。现有端接、BioFabric、清单和导出沿同一范围。规划 GPU 亲和与现场 GPU 标识保持各自语义。B300 样例通过 A/B、Rail、成员与游标核对，2,000 卡样例按同一固定范围读取 7,228 条端接的矩阵窗口。 [验收](docs/qa/topology-cabling-trace/MATRIX-DIMENSIONS.md)
- Topology `1.16.0` 的 BioFabric 以设备 CI 为行、物理 Cable 为列，沿固定 Revision 提供 PixiJS／SVG 视口与精确成员。新增 ToR 机柜接入与双接入核查、A/B 网络组对账、独立存储和显式带内共网图例。互连数量按真实线缆统计，逻辑配对沿 CMDB 的实际证据。 [消费契约](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#28-biofabric-torab-与存储范围topology-http-1160) · [验收](docs/qa/topology-cabling-trace/BIOFABRIC-DEVICE.md)
- Installed 可按实际交付直接分页查看设备，无现场机柜落位时仍可下钻。CMDB `1.17.0` 的单设备固定查询读取物理部件、GPU/PCI 身份、接口状态、交付冻结的软件和已有关系。计划与网络回执按交付的原规划版本独立切换。 [字段对账](docs/qa/kickoff-fabric-provision-topology-audit/README.md)

## Fabric

- 2026-12-04 以 H100／H200 四个大小项目复核固定规划并生成模拟端接输入，共 166 台交换机、5,776 条双端连接。16 个范围的预览目标均与确认方案一致。混合 NOS 的带外范围有 12 台不具备可执行配置，H200 大型另有两台 Cisco 缺端口名称。模拟回采和浏览器入口已分项记录，现场下发及正式交付待验收。 [本批走查](docs/qa/fabric-h100-h200-2026-12-04/README.md)

- 同批 B200 大小两个项目复核 85 台交换机、2,916 条双端、八个预览范围。大型 3,752 个配置端口齐全，小型 273／281，带外一台设备有 8 个规划端口与观测 Port ID 冲突。两项目的计算网均为 IB，RoCE 无损预设用于存储网。正式配置下发及交付待验收。 [B200 走查](docs/qa/fabric-b200-2026-12-04/README.md)

- B300 大小项目以固定 Planning Revision 走查 400G RoCEv2 A/B。小型 2 台交换机保存 128 个接口地址，大型 48 台保存 6,144 个接口地址和两面 Leaf–Spine eBGP。四个平面各一台代表交换机通过只读预演。Provision 核对 2,176 个计算口两端地址与 MAC 绑定，小型 8 台及大型 128 台完成 Flows 网络阶段模拟执行和重启后复核。已补齐按稳定端口编制和回读 IPv4 转发、按 Leaf 与 eBGP 对端编制和回读跨 ASN ECMP。新版四个平面共 50 台交换机的旧命令逐台对比无差异，增量仅为 6,272 条转发、32 条多路径命令。隔离 Docker 中，小型 2 台和大型 48 台计算交换机均完成模拟交付。正式网络实施版本逐条还原小型 128 条、大型 6,144 条 LLDP 邻接的稳定端点，装机工作版本分别读回 128 个及 2,048 个已观测计算 Port 和接口绑定。大型 4,096 条物理规划端接逐项对账，交换机配置回读差异 0。LLDP 与物理 Cable 各自保留独立事实。大型带内、带外、存储配置和真机数据面未列入本轮验收。 [全链路复查](docs/qa/b300-rocev2-provision-2026-12-04/FULL-WALK.md) · [NOS 与端口适配](docs/qa/fabric-remediation-2026-12-04/README.md)

- Cumulus 5.16 的 RoCEv2 命令预览从已发布方案编译 PFC 数据优先级、该优先级到 RoCE TC 3 的映射、DSCP／PCP 分类和显式 ECN 开关。无自定义参数时沿用 NVUE 预设。当前适配器可生成单个无损数据优先级，无法映射的优先级组合显示在 RoCE 模块待处理项。回采核对交换机读出的 ECN 和流量分类。已用隔离输入重新生成 PFC 4、DSCP 26、ECN 关闭的命令，并验证模拟回采能识别与申请值的差异。现场交换机的实际部署和流量验证仍待验收。 [命令生成](services/api/internal/fabric/configuration_rules.go) · [Cumulus 5.16 RoCE](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-1-and-Switch-Ports/Quality-of-Service/RDMA-over-Converged-Ethernet-RoCE/)

- 交互式开局的 Fabric 实施交接固定计算组、技术、参考架构和 Spine 需求。实施工作台按网络组与端接给出 RoCE 端口范围，方案建议和设备命令建议沿同一 Release。MLNX-OS 可对比已映射 IB 端口的协商速率与 Rail 规划。现场命令回读仍需真实设备验收。[交接契约 §17.14](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1714-交互式开局的网络实施交接)

- 项目 DL 已有通用 Fabric 配置权限，无需为本地 admin 逐项目加部署或审批权限。执行仍使用项目内的 SSH 运行配置。

- 2026-12-01 全部 13 个本地项目已接收各自固定的 Kickoff 网络规划。Fabric 按设备与用途收敛角色候选和已登记 Fabric 成员，已确认方案更新时同步收敛本期目标。默认网络组按端接记录的 SU 和平面读取容量。70 个配置范围覆盖 1,400 台交换机，55,462 条规划端接按项目和网络用途核对数量一致；当前项目均尚未具备现场下发条件。 [逐项目核查与剩余问题](docs/qa/fabric-planning-handoff-2026-12-01/README.md)

- Fabric 0.36.0 为已匹配型号修订的 QM9700 和 N9K-C93108TC-FX 增加 MLNX-OS／NX-OS 原生命令，沿用配置审批、Flows 工程任务、回采和固定交付快照。支持主机名、管理 IPv4、已确认端口管理启停，地址变更保留设备当前 VRF。六个新项目逐项核对 12,776 条规划记录及 2,390 条双端端接，35 个范围均可生成预览，13 台模拟交换机完成基线实施和交付快照读回。 [六型号网络交付复测](docs/qa/fabric-consumption-completion/six-gpu-native-retest-2026-11-28.md)

- 同用途旧范围不会替换固定 Fabric。未绑定端口不影响其他设备事实的只读回采，已解决的连接、身份和 NOS 待办随实际回采更新。Topology 按各自固定快照读取设备序列号与基线。UFM、现场链路和协议运行核查仍须单独采集。 [此前的 Cumulus 验收](docs/qa/fabric-consumption-completion/six-gpu-projects-2026-11-28.md)

- Fabric 0.35.0 浏览器逐项目复测覆盖本地 140 个项目。88 个工作区实际探活，27 个生成待确认方案，61 个重新生成默认范围预览（238 台、523 条命令）。4 个有实施记录的项目均可查看单条命令起止时间并跳到 Flows 同设备日志。具体接入、管理子网、现场身份、端口映射和 NVL72 型号缺项见 [复测报告](docs/qa/fabric-consumption-completion/workbench-functional-retest-0350-2026-11-28.md)。

- Fabric 0.35.0 / CMDB 1.23.0 支持按 VRF 配置 IPv4、IPv6 单播与明确的前缀宣告。命令生成、NVUE 回采、时态写入和固定 Revision 投影使用同一语义。迁移 113 已应用到本地。Cumulus 模拟项目 d97e8ae8 从方案 r4 的浏览器命令生成，经 Flows 下发、实际回采和交付后，在 CMDB Revision 6682bcfe-8191-4747-85d9-196fb3e1ed3e 读回双栈单播与两个宣告前缀。 [BGP 编辑验收](docs/qa/fabric-consumption-completion/bgp-address-families-1440.png) · [BGP 接口基线](contracts/FABRIC-API-BASELINE.md#fabric-0350--cmdb-1230--bgp-地址族和前缀宣告)

- 浏览器逐项目走查覆盖本地 140 个项目，88 个已接入工作区完成六类入口检查。独立 Cumulus 模拟在浏览器走通命令编辑、独立批准、Flows 提交、回采、交付和 Topology 原快照跳转。命令审核覆盖 60 个项目的 877 个设备目标，修正 3 个 NVL72 项目 6 台交换机的主机名、自定义 Bond 类型声明和任务结果路由。真实 BGP 会话、RoCE 运行和非 Cumulus 设备验收仍依赖现场。 [逐项走查和命令审核](docs/qa/fabric-consumption-completion/workbench-functional-review-2026-11-28.md)

- Fabric `0.34.0` 的实施结果默认读取已提交批次，设备详情分别读取当前计划与最近成功回采。已复核 88 个工作区、60 个确认方案、4 个执行项目的 11 个批次和 61 条逐设备执行回执。资料开局模拟的旧方案回采可从设备详情打开，预览项目显示尚未执行。独立 PostgreSQL 的 Fabric 集成验证通过。 [接口基线](contracts/FABRIC-API-BASELINE.md#fabric-0340--实施回执与回采入口) · [浏览器证据](docs/qa/fabric-consumption-completion/historical-device-readback-1440.png)

- 本地 140 个项目已核对实际工作台记录。88 个已接收网络输入，其中 28 个未确认方案、1 个未生成预览、55 个仅生成预览、4 个已执行并回采。现有 55 台设备已有配置回采，默认详情能关联当前方案的 29 台，其余 26 台的回采只能从历史进入。资料开局全流程模拟抽查到一台设备旧方案保留 64 条端口回采，但默认详情的当前工件为空。 [逐项目核查](docs/qa/fabric-consumption-completion/workbench-data-audit-2026-11-28.csv)

- 项目交付负责人默认拥有本项目的配置准备权限（`fabric.configure`），用于生成预览和编辑设备命令。迁移 112 同时覆盖现有项目绑定和新建项目默认角色。Fabric 0.43.0 将命令下发、发现回采、ZTP 和交付统一到既有项目配置权限 `fabric.configure`。保存并核对命令后由发起者直接提交。当前请求绑定项目、命令修订、目标清单及凭据，旧审批记录可查询。 [权限收口迁移](db/migrations/00135_fabric_retire_deployment_approval_grants.sql)

- 命令与实施逐设备展示身份、NOS、管理地址、SSH 用户、端口和方案参数待办，按相同处理入口聚合。发现按稳定 CI 限定到当前设备，地址直达原录入表单，路由或接口参数沿同版范围打开。命令预览继承设备准备记录的 SSH 端口，空值使用 22。方案端口编辑按原 Bond 成员分组，Cumulus 单交换机完整成员可显式绑定既有 Bond 目标。跨设备聚合、新 NOS 操作和现场端接证据仍按实施范围和设备能力核对。真实浏览器验证项目 `5aac5fd8` 的工件 `5d9f9b4e` 同时返回身份、NOS、端口、管理地址、SSH 用户待办，发现和地址路由通过。 [命令工作台验收](docs/qa/fabric-consumption-completion/workbench-actions-1440.png)

- 54 个历史 QA 方案已按原生成版本完整入库，全部固定交接、审查并生成命令预览。已核对 222 个网络范围、19,302 条端接、1,984 台规划网络设备和 20,058 个确认范围端口成员。17 个范围未获得配置档案分配，835 个预览目标待采集设备身份。批量交接读写连接争用和规划任务中断续跑已修复。迁移 111 将端接校验限定到稳定端口的时态版本，已在本地应用。正式下发、回采和 Topology 实施读回由独立 Cumulus 模拟闭环支撑，其他 NOS 按现有适配与实际证据判定。 [逐项目、逐范围及工作台证据](docs/qa/fabric-consumption-completion/cohort-54/)

- Fabric `0.33.0` 读取固定的 Fabric／Plane、SU／Rail、同版容量、拆分父口与通道、存储约束、Bond 完整成员和带外上联。24 个历史工作区的 100 个范围通过最新候选生成与审查。隔离项目的新命令经 Flows 下发并回采，固定交付 Revision 的 32 条端口配置及路由和 RoCE 已由 Topology 读取。失败 ZTP 可针对单设备重新引导，原记录保留，回归已走通 Kea、Option 239、TFTP、新脚本和 SSH 正式纳管。IB／UFM、Dell 非 Cumulus 适配和各项目正式交付仍按实际能力和记录核对。 [逐项目及验收证据](docs/qa/fabric-consumption-completion/) · [组网输入契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#178-固定-su-容量与拆分实施)

- 组网方案消费已核查本轮 82 个历史项目。78 个有生成结果，24 个现有工作区走现行 API 复核 116 个范围，报告保留实际绑定的生成版本。确认 16 个空计算实施范围以及 11 个 IB、2 个存储后端范围缺适用档案。已按场景归并消费适配顺序。 [全量项目与范围记录](docs/qa/kickoff-fabric-preflight/FABRIC-HISTORICAL-NETWORK-AUDIT.md) · [字段级断点](docs/qa/kickoff-fabric-preflight/FABRIC-CONSUMPTION-GAPS.md) · [Fabric 全功能补齐实施任务书](keel-v2-master-spec/Keel-Fabric-Network-Consumption-Completion-Taskbook.md)

- 64 台独立 B300 走查项目 `f40abd67` 从 Release `d414059d-f0f6-42d6-b974-30a0fd571903` 接收 51 台网络设备。Excel 已保存 51 条管理地址与 48 条 Loopback。原失败 ZTP 批次保留，通过新版入口对单台重启引导，真实 Kea、TFTP 和回报成功，SSH 已纳管。该走查使用隔离管理网，后台原默认路由保持不变。 [批次证据](docs/qa/fabric-consumption-completion/ztp-retry.json)

- 上述重规划 Revision `e10b489b-2a48-4fe7-884f-a036b8b64a37` 已从开局网络实施准备发布为 Release `fecfbc20-8f97-4052-bcc6-0c567fb34f68`，Fabric 工作区接收为输入 r2，显示 5 台网络设备及既有管理地址。走查停在 ZTP 管理网入口。浏览器探活显示 Kea 运行且 TFTP 可用，该项目尚未配置 Kea 管理子网；两台原走查交换机是 SSH/NVUE 模拟，无法执行设备侧 DHCP/引导。续测需为当前项目提供隔离 DHCP 子网和能走 DHCP Option 239 / TFTP 的模拟目标。新输入下后续命令、交付及 Topology 实施视角未继续。 [Kea 本地接入](infra/dev/kea/README.md)

- Fabric `0.25.0`。实施工作台先按固定 Kickoff Release 和 CMDB Revision 选择真实 GPU 计算、CPU／带内、存储或带外等网络范围，再独立编制、核查和确认。确认一组保留其他组，后台任务与命令按同一范围衔接，共用设备的配置按稳定端口合并。Cumulus 5.16 支持明确端口的 Access／Trunk／Native VLAN 和实测核对。Skill v7 按组内实际架构、适用配置和已审核知识提供建议。 [编制契约](contracts/FABRIC-API-BASELINE.md#fabric-0250--分网络编制与二层端口目标) · [实测和截图](docs/qa/fabric-workbench-upgrade/#fabric-0250-分网络编制)
- ZTP 由固定纳管版本驱动设备批次，支持原生 Cumulus、ONIE 安装引用和已有固定脚本。回采单列运行证据，交付批量复查当前 CMDB 事实。 [工作台和纳管验收](docs/qa/fabric-workbench-upgrade/)
- 项目下有实施设备、ZTP、实施工作台和任务记录。实施设备以已确认规划为上下文，支持规划／实际对照、地址录入、Excel 和当前版本的 AI 缺项建议。NVL72 柜内管理交换机以已登记柜外连接确定实施范围。
- Cumulus ZTP 使用原生 Kea，按项目管理接口和子网探活，关联租约、引导、设备回报及 SSH 互信。实施工作台的 `workbench/plan`、`workbench/commands`、`workbench/results` 分别承接逐设备配置目标、冻结命令及回采。正式下发和只读回采复用项目 Flows 执行配置，各自保留独立回执。
- 「命令与实施」同页保留配置范围和生成操作，下面展示所选交换机的命令。设备深链接按稳定 ID 定位，刷新保留选择。 [入口验收](docs/qa/fabric-command-entry/)
- 命令生成入口提示缺少项目实施权限，命令组成不全的设备显示「部分配置待补」。Cumulus 只读发现以已绑定的 Spectrum 型号笼口、拆分能力和实读通道对齐原规划 Port CI。走查项目以 NE 重新发现后，Leaf 的 32 个、Spine 的 16 个 2×400G 通道全部复用规划 Port ID。两台设备按命令 r1 经项目所有者 DL 审批，由 NE 使用项目 SSH 执行配置提交。 [发现身份匹配](services/api/internal/cmdb/network_breakout_discovery.go)
- 走查项目 Plane A 的两台模拟交换机通过正式批次 `b2a89d5c-a4fa-4eab-a5a6-0bad38d00860` 下发与回采，均退出 0。交付 `da11c896-92ff-5449-8894-bc3ecbdb0d36` 固定实际 Revision `2fbcba56-de07-42e0-9493-f4e4b582b4d2`。从交付入口打开 Topology 网络实施，实际事实可查 4 条地址、48 条端口配置、两台的 RoCE、路由与 NOS。模拟器没有发现邻接，拓扑按部分交付显示。
- 正式下发按当前 CMDB 项目归属检查已选设备。包含已确认备件或已移出范围的目标时整批返回冲突。相同已保存命令版本和目标集合的重试返回原回执，目标有变化时返回冲突。 [下发约束](contracts/FABRIC-API-BASELINE.md#实施工作台命令下发)
- Fabric `0.27.0` 的实施结果以设备选择、独立命令执行记录和直接展示的配置核对为主。命令记录沿冻结顺序显示任务提交、起止时间及逐命令结果。历史按已有 Flows 回执读取。 [结果契约](contracts/FABRIC-API-BASELINE.md#fabric-0270--逐命令执行记录)
- Fabric `0.29.0` 以固定端接所在的网络组、平面及端口用途确定范围，实施设备展示同源的布线、接口用途、Rail 及规划 Bond。缩小选择保持范围 ID；OOB 与计算域各自编制。 [场景输入契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#16-已确认的计划布线及-bond-成员)
- 首族 NVUE 5.16 支持适用的基础、端口、路由／BFD、RoCE 配置及回采。CMDB 根据确认的实际事实记录，适用目标显式完成后捕获 Fabric Delivery 与实际 Revision。Docker 已验证 DHCP、SSH、逐设备执行、回采、局部失败与版本消费，现场的机型及 ASIC 能力另行核验。 [任务书](keel-v2-master-spec/Keel-Fabric-Implementation-Taskbook-v2.1.8-complete.md) · [API 基线](contracts/FABRIC-API-BASELINE.md) · [首族验收](docs/qa/fabric-completion/)
- Fabric 0.22.0 / CMDB 1.9.0 已闭环接口 CIDR、VRF、网关实际回采及默认 NE 的交付。DZ 第二轮验证三台 Docker 接入、只读回采、正式批次、固定实际版本与 Topology 地址展示，Provision 使用同一实际 Revision 发布两台测试安装目标的输入。五条地址事实、两条路由、两条 RoCE 可查，项目仍是部分交付。51 台设备查询实测 429 毫秒。 [DZ 第二轮验收](docs/qa/fabric-dz-sim/retest.md)

## Flows

- Keel 自研工作台通过 Go Adapter 使用原生 Kestra。Studio 管理 YAML、画布、版本文件、运行与 AI 草稿审阅，执行中心查询任务运行、日志及输出。工程任务 `/projects/:projectId/flows/jobs[/<batch_id>]` 以项目和来源组织固定脚本、逐目标参数及结果，日志 Ask 跟随当前任务或目标。业务确认由提交模块处理。
- Fabric 正式下发和 Provision 回采复用通用执行。已交付设备的批量命令入口为 `/projects/:projectId/flows/commands`，逐节点显示输出、退出码和状态，批次可恢复。隔离环境中真实 SSH 两节点的 `date` 已验收。 [Flows API 基线](contracts/FLOWS-API-BASELINE.md) · [真实引擎验收](docs/qa/flows/stage3/) · [批量命令](docs/qa/flows/batch-commands/output-1440.png)
- Flows `2.12.0` 支持项目 SSH 执行配置。Fabric 提交与 Flows 批量命令提供同一录入表单，项目 `flows.manage` 可录入私钥与可信主机公钥。私钥在 Keel SecretStore 加密保存，运行时使用 Kestra 原生 `SECRET` 输入。走查项目通过浏览器保存、选择配置并登录两台本地模拟交换机，执行详情对私钥脱敏。 [项目 SSH API 与部署配置](contracts/FLOWS-API-BASELINE.md#11-直接脚本批次与工程任务2026-11-18280)

## Provision

- **实施工作台闭环 · Provision 0.25.0。** 按截止阶段读取逐机派发条件及缺项。试点与后续波次按实施组推进，某组失败保留该组的暂停边界，其他组仍可执行。已完成目标凭同一方案和原任务回执从下一阶段续接。改变当前管理路径时，编译器从固定规划取唯一同地址族管理 IP，引导已固定主机密钥的目标先在设备本地安排回退，再从新地址走 Flows SSH 和序列号核验。新地址核验后用于实施和回采，原 PXE 首启回报仍保留。Disk 按稳定成员配置 RAID 1 或 LVM，并能按 WWID 核对已映射的多路径卷。Post 可选 DCGM 枚举或 containerd 服务连接回读。结果显示同一运行的已核验、事实登记和可发布范围，并保留失败节点的续办及复采。隔离 PostgreSQL 验证续接和登记，浏览器覆盖阶段选择、卷与服务参数，Python 复测超时回退文件。实际系统的管理链路切换、卷重启恢复和服务实机功能仍待现场验收。 [实施契约](contracts/openapi/provision.yaml) · [调度回归](services/api/internal/provision/implementation_scheduler_test.go)

- **OS 驱动与软件分轮。** 明确选择目标内核时，先安装已确认的镜像包和 headers，按需重启并核对运行内核；随后安装固定版本的驱动与软件包。驱动要求重启时在下一轮之前读回新 boot ID。后续加载所选模块，回读 GPU 枚举和驱动实际版本，再进入 Network。单纯加载模块可在本轮直接确认。旧工件按原冻结脚本和回执推进。隔离 PostgreSQL 用编译后的 OS 工件、模拟 Flows 回执验证两次重启顺序和最终登记；真机内核切换、驱动加载待现场验证。 [编译与回读](services/api/internal/provision/implementation_compile.go) · [分轮回归](services/api/internal/provision/implementation_scheduler_test.go)

- **PXE 到系统实施。** 批次和设备侧栏用已接受的装机回报、管理地址及序列号判定交接，实施选择器沿用同一条件。自动网络回采仍独立显示和刷新。隔离 Docker 双节点实跑首启 HTTP 和 SSH，错序列号被拒绝，核验后两台合并到同一回采。浏览器核对批次交接链接。 [首启回归](services/api/internal/provision/first_boot_discovery_test.go)

- **PXE 装机工作台 · Provision 0.24.0。** 默认按批次打开并保留 URL 中的批次和阶段筛选。工作台用一张设备表跟踪装机，在侧栏完成批次创建、设备回报查看和 DHCP 引导交接。选历史装机输入时以该发布与 CMDB Revision 创建批次。首启报文通过身份检查后记录首次回报时间，SSH 登录未通过时仍处于安装流程；自动回采在安装确认后继续刷新批次。隔离库回归覆盖 SSH 待核验、重放和回采收敛，桌面浏览器使用隔离 API 数据走查批次切换、筛选、交接和新建回到批次。实际 DHCP、写盘和现场启动待实机验收。 [Provision API](contracts/openapi/provision.yaml) · [首启回归](services/api/internal/provision/first_boot_discovery_test.go)

- 本地 13 项目模拟验收中，10 个有效交接项目的全部 981 个 CI 已完成 Provision，32 份 Installed Revision 与固定规划成员逐项对账。B300 两台存储节点通过四阶段模拟实施和工程事实登记。修复首次确认方案的跳转竞争及 Flows 大脚本环境变量长度超限。大规模 B300、GB200、GB300 仍需完成新版规划入库并重发交接。[逐项目验收](docs/qa/provision-alignment/cohort-simulation-2026-12-02.md)

- **服务器实施工作台 · Provision 0.23.0。** PXE 消费本批冻结的镜像、安装盘、启动口和带内管理接入。Ubuntu 自动安装将项目 SSH 公钥与管理网络写入目标系统，首启回报管理地址、序列号、内核和物理网卡。Keel 实际登录后确认装机，并将同批就绪的主机合并派给 Flows 做只读回采。现场脚本可通过启动清单取得同一公钥、管理 Netplan 和网卡探针。PXE 目标详情显示首启口数与回采状态。[PXE 首启和回采](services/api/internal/provision/first_boot_discovery.go) · [Provision API](contracts/openapi/provision.yaml)
- 方案按服务器角色编制。OS 一次安装选定的内核、驱动和软件，Network 按逐机端口实施地址、Bond/VLAN、源策略路由和 RoCEv2，Disk 配置数据卷，Post 处理系统参数、开机模块和启动脚本。Flows 分轮实施并回读重启前后的 boot ID。网络页可检查首启或最新回采的永久 MAC、PCI、RDMA 和 LLDP，以同机证据绑定规划端口；回采晚于方案确认时可补上端口身份，已确认的地址和策略仍随版本固定。隔离数据库已覆盖两台主机同批首启、一次 Flows 提交、逐机结果、错接、回报重放与多轮恢复。桌面浏览器验证了 B300 网络页、两个安装入口和延迟回采自动刷新时保留组内草稿。缺少现场网卡证据或需要重新核对接线时，可从网络页按组发起只读采集。实际硬件的重启、驱动加载、管理路径切换和 RDMA 通信留待现场验收。[服务器实施工作台](keel-v2-master-spec/Keel-Provision-Alignment-Workbench-Refactor-Taskbook.md) · [首启交接回归](services/api/internal/provision/first_boot_discovery_test.go)
- 方案编制按内核、驱动与软件 → 网络 → 数据卷 → 系统配置连续填写，可回看修改或保存草稿。最后一步一次确认全部实施组并生成命令，进入对应方案的第一阶段。命令实施沿用相同的四栏，按目标、阶段和轮次显示 Flows 的 Python 源文件与本机工程输入。选择配置类别可定位脚本和 JSON 中对应的行。新确认方案分阶段提交。旧方案按其冻结的程序和参数格式预览与派发。方案确认令牌覆盖逐机序列号，脚本页的 SHA-256 单独按实际源文件计算。[实施预览契约](contracts/openapi/provision.yaml) · [逐机预览与派发回归](services/api/internal/provision/implementation_scheduler_test.go) · [分阶段命令](docs/qa/provision-alignment/four-stage-commands.png) · [Flows 执行预览](docs/qa/provision-alignment/flows-execution-artifact.png)
- Ubuntu 本地源通过官方签名索引提供 Noble、Resolute 的 amd64、arm64 包。组安装清单通过目标内核、GPU 驱动和额外软件包编制，显式工程版本要求随发布冻结；已确定驱动可在确认发行版后匹配。选择精确包版本时冻结发行版、架构和 SHA256。开发环境的目录使用 8998，供装机管理网直接下载时设置可达的 `KEEL_UBUNTU_REPO_BIND` 和 `KEEL_UBUNTU_REPO_PUBLIC_URL`。目录、签名和软件包分开缓存。地址预览使用当前项目的正式 IPAM 地址域和前缀。确认配址生成固定修订并沿装机交接采用。现场 CIDR 和路由随接口观测回采。[交接与实际状态](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#服务器实施与装机镜像) · [多轮隔离验收](services/api/internal/provision/implementation_scheduler_test.go)

- 网络页按服务器组和交接网络编址。计算网可逐 Plane、Rail 选池，或从一个项目网段按已选边界划分子网。逐口预览现有和拟分配 CIDR、源策略路由及不足数量。确认后目标采用正式 IPAM 修订，实施命令沿用同一组地址。隔离库覆盖双平面、管理网隔离、预览零写入、重复确认及 Netplan、RDMA 逐连接地址归属。B300 小规模项目浏览器读到 A/B 各 8 口，仅给 A 选池时 7 口取得拟分配地址，B 面仍保留原规划。 [B300 网络预览](docs/qa/provision-alignment/network-address-allocation.png) · [服务器网络消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#服务器实施与装机镜像) · [贯穿回归](services/api/internal/kickoff/provision_integration_test.go)
- 自动生成静态命令时，Provision 的共享 IPv4 网段按服务器名称末段完整数字 ID 设置主机偏移，适用于自动配址的计算、管理和存储接入。地址预览、IPAM 确认、Netplan 与 RDMA 工件沿用同一分配。编号冲突或子网不够时沿现有缺项提示处理；已明确的地址、点到点链路和已确认工件沿用原记录。

- RoCEv2 共享 IPv4 子网的新地址以服务器名称末段完整编号作为子网内偏移，例如节点 00035 使用 /24 的 .35。编号被占用、保留或超出前缀时直接报告冲突，已确认的分配仍随原修订消费。点对点 /31 使用已确认的双端地址。分段子网先满足容量，同容量时按 Plane／Rail 排列，既有地址分配及登记的网关继续沿固定修订使用。对于明确 A/B 和 Rail 的计算端口，自动表号为 A 的 1100 + Rail、B 的 1200 + Rail，保留明确设置及发布过的编号。网络脚本以源地址核对内核实际所选路由表与端口，带内管理优先沿用主路由表。无网关的直连 RoCEv2 计算口在自己的表中拒绝跨子网流量，避免计算源地址落到系统管理默认路由。隔离库走查核对地址预览、确认回执、CMDB 固定修订和下发脚本的表号及源规则一致。点对点编址仍从已确认的两端地址消费，Provision 分配不会独立生成交换机配置。 隔离 Linux 下三种接入各跑两轮，验证原持久配置重载、A 面断开及 B 面／管理可达。新确认工件从本批同 Fabric、同网络组／Plane／Rail、同地址族的其他主机选择同子网与跨子网探测目标，每种最多一个；跨子网仅从已确认有网关的源口发起 FIB 核查。读回核对本机实际选中的表、接口与下一跳。复测确认只匹配远端地址的抢先规则、以及同表同出口的错误下一跳均识别为偏差。已冻结的旧工件沿原方式读取。 [策略路由模拟复测](docs/qa/b300-rocev2-provision-2026-12-04/FULL-WALK.md#provision-服务器策略路由模拟复测)已用 B300 真机路由样本验证 Netplan 生成，并在隔离 Linux 网络空间验证计算和管理源地址各自选路。 [地址分配](services/api/internal/cmdb/ipam_host_subnets.go) · [编号](services/api/internal/provision/implementation_routing.go) · [内核回读](services/api/internal/provision/baseline_collector.py)

- 已确认的计算网与存储 RoCE 接入统一采用 RoCEv2。固定规划连接保留协议版本，Fabric 继承适用端口，Provision 按端口核对 GID 和 RDMA CM 默认模式，Validation 使用指定 v2 GID 的实测记录判断协议。Topology 的计数表示规划连接。[交接字段与证据](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md)

- Kickoff 1.50.0、Fabric 0.39.0、Provision 0.12.0 共用已入库规划的实施参数。装机批次固定逐 CI、逐端口目标，Provision 当前网络编制入口见上。配置拉齐支持逐机选择预览差异、同批下发、失败节点重试和执行后复采。B300、H200、GB300 的 10 个模拟目标有 81 条逐端口对账记录，6 台完成 Flows 模拟变更及复采。B300 现场包用于回放核对。真实网络变更留待现场验收。[验收记录](docs/qa/provision-alignment/README.md) · [消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#统一实施参数与服务器端对照)

- 交互式开局第四步使用“Provision 装机交接”。服务端从指定已完成入库的 generation 获取固定 CMDB Revision，一次交接本期服务器、计算托盘和存储目标，排除备件。PXE 工作区读取同一交接回执；镜像、目标盘和启动网络仍在装机输入发布时确认。B300 小规模项目 `925b04e7-9df7-45d3-83b6-c162c47e66af` 的 10 个 CI 已逐项核对（4 台 GPU、2 台管理、4 台存储），重复交接保持同一场景版本。B300 备件验收项目从浏览器点击交接并进入 PXE，工作区读回 10 个目标，页面运行时异常为 0。

- 同一走查项目 `d97e8ae8-3299-4530-8336-4e59ec6253e9` 已配置项目专属的独立 iPXE 模拟镜像、引导工件及双机 SSH。开局装机输入 `f6d91e84-6fc0-4fc3-aba1-8031864cbf92` 检查无阻塞，原规划 Revision、两条启动 MAC、镜像摘要及目标盘沿发布进入装机批次 `01a2176d-f5cd-7689-8cad-a97260268549`。两台本地模拟设备通过真实引导 HTTP 资源与签名安装回报，同一 Flows 批次 `19ac7b69-e64f-4981-a35c-f2fb1d30b5c9` SSH 回采两台通过。 [装机目录与本地部署](infra/dev/README.md#provision-装机输入配置)
- 两台新序列号以首启与同 CI 的 SSH 回采对照，经 CMDB 审核后发布交付 `582d22b1-8f05-583d-8bf6-f8a7e1237f0b`，固定实际 Revision `3f6e6341-6c40-4a0f-8b65-59ee70e1a7c3`。Topology 从交付入口读取两台设备的序列号、共 16 个 GPU UUID 和 16 条 PCI BDF、56 个实物部件、6 条软件事实及 2 条网口 MAC／状态／速率。此轮使用独立引导网络和模拟回报，现场 DHCP、写盘和 U 位仍待实测。首启管理地址留在 Provision 回报，实际快照有接口状态、无地址事实或现场落位。
- 配置拉齐和交付汇总读取 CMDB 当前的设备与 GPU 身份待办，裁决后自动清除已处理项。Linux 回采可按 SMBIOS Type 39 登记有可信序列号的电源模块。
- 六型号同项目续测完成 58 个安装目标的模拟首启、Flows 回采和固定装机交付，共读回 224 个 GPU 身份。Installed 保留 NVL72 父装配，Fleet 读取两整柜位置，48U 规划刻度与实测几何分开。六项目的 Validation 基线均已运行，硬件覆盖和互联待现场证据，交付验收仍未签收。 [逐项目对账](docs/qa/provision-handoff-batch/six-model-downstream-2026-11-29.md)
- 六型号续测修正了型号硬件核查范围。共 50／124 项可比，其中 12 台管理节点缺型号部件基线，另有 62 项待补匹配实物证据。NVLink 跨托盘核查按采集主机、GPU UUID、PCI 地址、注册状态和同一 Clique 验证；装机硬件关系查询按两个端点计证据。四个 IB 场景的 8 个目标通过 UFM 只读 Flows 模拟任务，现场配置、CMDB 端口事实回写和 DDN 专用采集待正式设备数据。 [续测记录](docs/qa/provision-handoff-batch/six-model-downstream-2026-11-29.md#同项目软件补齐复测)
- 同六项目已补齐隔离演示数据，固定在各自独立的模拟工程快照。190 台交换机回采、58 个装机目标软件补采、314 条落位、224 条 NVLink 模拟关系、48 个存储控制器均已读回。原 Planning、Fabric Delivery 和 Provision Delivery 保留，模拟数据沿对应 Flows、CMDB 和 Validation 读取。 [项目、任务与快照对照](docs/qa/provision-handoff-batch/six-model-sim-data-2026-11-29.md)

- PXE 工作台以装机目标、装机批次、镜像与装机配置三个入口承接 Kickoff；历史批次及单设备记录可由原链接恢复。目标按固定 Revision 查询和分类，NVL72 以托盘 CI 执行、按父设备查看。保存批次和准备引导使用独立动作，执行页按批次进度变化刷新目标详情。Provision 0.11.0 暴露项目可用镜像摘要和配置，CMDB 1.24.1 支持固定规划的目标搜索；同次发布可为不同目标指定兼容的配置版本。8999 浏览器核对 B300 普通服务器与 GB300 托盘、位置、配置编辑及三个入口。隔离库通过发布、建批、生产网引导依赖、安装回报、交付集成测试。两个浏览器项目当前没有匹配的项目装机配置，现场设备启动仍待验证。[工作台截图](docs/qa/provision-handoff-batch/pxe-console-nvl72.png) · [装机接口](contracts/openapi/provision.yaml)
- Kickoff 装机准备按设备补充实际启动网卡 MAC 和目标盘，可将已确认值随发布传给 PXE；缺 MAC 时在装机批次补录一次。具备相应权限时，可从场景准备直接建批。PXE 以批次显示引导准备、现场启动与真实安装回报。网络启动需要可从装机网络访问的 DHCP 和引导服务、有效镜像及明确目标盘。通过带外控制启动时才需要可用 BMC。 [工作台](apps/web/src/features/provision/PxeWorkspace.tsx) · [HTTP 契约](contracts/openapi/provision.yaml)
- CMDB HTTP 1.14.0 支持在装机准备中按目标 CI 和固定 Revision 分页读取规划端接。正式装机输入发布时，读取同时绑定 Release 和目标范围。界面在设备详情显示适用的带内／带外端接，启动网卡 MAC 与目标盘仍独立填写。 [验收](docs/qa/kickoff-network-handoff/README.md)
- 生产网启动准备按目标 CI、启动网、双方端口和正式 Network Input 校验，读取对端交换机在同一 Network Input 下的交付 Revision 和端口配置。缺项按设备提示，独立 PXE 继续使用自身的引导条件。当前现场启动、地址域可达性仍靠实际装机网验证。 [装机校验](services/api/internal/kickoff/provision_scenario.go)
- PXE 带外准备与设备详情共用单一抽屉。切换时更新当前批次的 URL 选择，关闭后保留批次和筛选。 [工作台](apps/web/src/features/provision/PxeWorkspace.tsx)
- Provision 0.9.0 的配置拉齐按设备查看安装结果、实际配置与差异。一次选择共用执行配置的设备，由一个 Flows 工程任务只读采集并自动核对逐台结果。审核后的软件与硬件观测写回原 CMDB CI，交付绑定实际 Revision，供 Topology Installed、Fleet 和已交付命令目标消费。现场网络启动、安装与带外控制仍需真机验证。 [任务书](keel-v2-master-spec/Keel-ProvisionTaskbook.md) · [验收](docs/qa/provision-handoff-batch/) · [消费契约](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#22-provision-实际装机交付消费)
- Provision 0.9.1 的批次读回固定型号。建批保留开局已确认的启动 MAC，生产网装机冻结发布与对端端口证据。在配置拉齐中随审核保存已实测的主机接口 MAC、状态和速率，并延用稳定接口身份。 [六段对账](docs/qa/kickoff-fabric-provision-topology-audit/README.md)

## 实施后设备工作区与 Provision 硬件维护

- Fabric 0.28.0 延续设备路由，设备详情接入实际接口、LLDP 覆盖、精确配置及核查、执行和资产历史。列表使用固定输入的服务器端机柜筛选、稳定排序和分页。规划 Cable 与已观测邻接保持独立。 [设备详情验收](docs/qa/nextstage/fabric/)
- Fleet 使用 `/fleet` 的总览、设备、GPU 与异常。CMDB 1.13.0 在同一授权读取范围内区分 GPU 主机、NVL72 整柜及成员、CPU 和存储设备。机柜主对象沿稳定父 CI 下钻，分别统计已登记、已观测、已交付计算托盘与物理 GPU。列表快速查看和分类型 360 复用正式 CMDB 数据及按设备授权读取的 Provision 实施结果。驾驶舱、项目页面与 Fleet 共享侧栏导航范围，Fleet 查询可独立切换为全部授权项目。 [Fleet 契约](contracts/openapi/cmdb-facts.yaml) · [验收](docs/qa/nextstage/)
- Fleet 入口与驾驶舱之间复用所携带工作空间的会话和项目缓存。Fleet 查询范围可独立切换并随侧栏入口恢复，`/fleet` 直接渲染总览。最新浏览器复测记录了导航期间的应用壳、会话和范围请求。 [复测](docs/qa/nextstage/README.md#fleet-入口导航回归)
- Provision 0.8.0 的固定 Revision 目标读取支持整柜托盘型号兼容和 GPU 预期数量。装机和已审批回采分别记录完成度。GPU 采集覆盖、实际数量及差异独立呈现，准确观测可先入库，存在差异的目标继续待核对。硬件管理沿原 BMC 绑定读取设备公布的 Redfish 资源，分别显示物理磁盘、逻辑卷、控制器、供电与可用性证据。批次带外核验复用已验证关系，需补充时按设备序列号验证端点并使用现有 SecretStore。 [HTTP 契约](contracts/openapi/provision.yaml) · [SIM 和启动配置](infra/dev/provision-redfish/README.md)
- 固件升级从目标设备选择或上传固件，上传可按已验证的 Redfish 清单补全同类设备兼容属性并计算摘要。经 Kestra 受控编排，在批次逐台显示变更前、计划与实际回读版本及 CMDB 回执。既有隔离验收覆盖三台 SIM 的 Canary 和后续波次、独立审批、S3 上传及恢复。现场启用仍要求已验证的机型／BMC 版本和适用动作。 [执行回执](docs/qa/nextstage/provision-firmware-result.json) · [边界与验收](docs/qa/nextstage/README.md)

## 生命周期比较与交付验收

- 项目侧栏「交付验收」下有机房与整柜、网络验收、软硬件基线、GPU 通信验收、负载与长稳、交付签收。工程驾驶舱可直接进入。原 `/validation/lifecycle` 导向机房与整柜。历史比较、问题处置和原签收报告继续可访问。 [HTTP 0.4.0](contracts/openapi/validation.yaml) · [交互设计](contracts/design/validation/DELIVERY-WORKBENCH-UX-PROPOSAL.md)
- 工程核查固定项目范围、规划 Revision、实际回执和原证据。新回执按稳定成员判断影响，保留未受影响范围的原结论。柜级和设备级设施读数支持人工记录、Provision 已核实 Redfish 和已校验的同版长稳站点数据。Fabric 阶段可基于确认的网络平面与双端物理端口独立运行 RDMA 和已批准的切换验证。PFC／ECN、IB 计数变化、Bond 回读和实际恢复证据采用各自口径。 [消费契约](contracts/consumption/LIFECYCLE-COMPARISON-CONTRACT.md)
- B300、GB200 NVL72、GB300 NVL72 和独立 Fabric 有验收方案模板。批准标准和精确目标组后，套件后台执行，回执包含逐项状态，可复测未通过组。覆盖 CPU、STREAM、CUDA、精确软件版本、DCGM、NCCL、NVBandwidth、HPL／HPL-MxP、FIO 和站点负载。测量以独立数据集后台导入并校验摘要，按目标、GPU 对和时间窗口读取。签收可纳入运维接收、用户验收、移交材料和管理确认，报告冻结同一证据。迁移 `00098`、`00099`。 [现场执行配置](infra/dev/validation/README.md)
- 专项实测由项目 Flow Binding、现场工具和授权设备映射驱动。PDU／CDU 自动数据需要现场采集器，控制路径切换需要站点批准的执行器。真机贯穿和生产规模验收由后续现场安排。 [当前桌面检查](docs/qa/lifecycle/qualification-suites/README.md) · [既有规划验收](docs/qa/lifecycle/professional/README.md)
- B300 双入口已贯穿到交付验收。两个当前固定规划落位分别通过 94/94、54/54 项。模拟网络配置签收分别覆盖 30 台交换机（8,156/8,156）和 22 台（2,360/2,360）。96 台装机基线已签收，核对了 768 个模拟 GPU UUID。交互组增配两台 Spine 后，新规划、网络和装机回执沿同一规划版本追溯。历史交付按自己的固定版本读取，精确签收成员以交付回执为准。现场物理链路、网络运行回采和 GPU 性能仍待实测。 [双入口验收记录](docs/qa/b300-dual-entry-sim/README.md)

## 代码质量治理

- Phase B 已修正驾驶舱和 Topology 固定装机回执、统一工作区主区域并优化 CMDB 清单。Fabric 执行结果和 Kickoff 来源／证据从编排组件拆出。CI 和浏览器用例已对齐现行账号／项目入口。 [Phase B 与实屏](docs/quality-review/CLEANUP-CHANGELOG.md)
- 线缆重算复用生效端口索引，B300 和 NVL72 的完整结果与基线对账。Worker 可记录数据库阶段错误。已验证旧工作台本地产物可清理，当前资源与兼容 API 保留。 [后端复验](docs/quality-review/CLEANUP-CHANGELOG.md#代码与界面)
- Phase C 已收口接手入口。根目录记录开发约定、启动和当前交接，设计包保留任务导航及权威索引。正式 OpenAPI 和数据契约继续在 `contracts/`。Validation 已修复会话引用，重生成与漂移检查通过。Flows 逐目标终态仍从 Kestra 获取。 [接手指引](keel-v2-master-spec/CODEX-START-HERE.md) · [权威索引](keel-v2-master-spec/00-master/DOCUMENT-INDEX-AND-AUTHORITY.md)

- Phase D 的契约、生产构建、精确签收浏览器与 Go vet 通过。仓库格式、两项 ESLint 及 Kickoff 四组集成失败归因到既有基线。 [完整验收与证据](docs/quality-review/ENGINEERING-QUALITY-ACCEPTANCE.md)

## 当前缺口与验收边界

- **2026-12-03 六型号、14 个项目走查。** 14 个当前草稿在集中核查。10 个项目对已接收的固定规划实测 43 个 Fabric 范围候选，正式 Fabric Delivery 为 0。三个大规模项目的固定快照因部分交换机已解除项目归属而返回 403，B300 接线核查项目尚无已接收输入。Provision 历史模拟交付按同一 Planning Revision 为 981/981，按当前装机 Release 为 968/981。GB300 两个新草稿分别有 18、504 个专用存储端点未满足双对端要求。[逐项目结果与复现](docs/qa/kickoff-fabric-provision-walkthrough/2026-12-03.md)

- **六型号隔离模拟（2026-11-29）**。六个全新交互开局项目固定 Planning Revision，累计确认入库 19,128 条。通过签名 iPXE、Flows 基线和 Provision 写回 58 台设备及 224 张模拟 GPU，DDN 侧回写 48 个模拟控制器。CMDB 以连接事实层定位相同 Port CI 的对应时态，避免规划端口遮蔽观测端口。交付进度以项目的原生 Fabric／Provision Delivery 和实际固定版本为准。 [项目与验收记录](docs/qa/six-gpu-full-simulation/README.md)
- **预期与实物关联**。已审核回采经 CMDB 复用现有身份裁决定义和关联命令。无冲突的强身份可登记实物，型号和预期位置能唯一确定时自动关联。无稳定身份、重复或歧义项保留原回采供人核对。进入新实际快照的对应关系用于 Topology「已关联」统计，历史 Planning 保持固定版本。NVL72 专用管理、互联及整柜健康仍取现场授权证据。 [身份与实物回写](services/api/internal/cmdb/provision_inventory.go) · [关联](services/api/internal/cmdb/provision_realization.go)
- **本地恢复**。用 `./scripts/dev-up.sh --all` 恢复当前的容器和数据卷。Flows 测试目标的主机密钥在受保护的本地目录持久化，重启后可恢复严格主机校验。 [启动说明](infra/dev/README.md)
- **Topology 投影**。已核对 B02 的 75 kW、415 V、A/B 规划供电参数写入固定 CMDB 快照。机柜电力页目前读取型号额定值，还缺这些项目规划值的展示。RoCE／OOB 用途可分组，正式 Fabric／Rail 的固定读侧仍缺。现场实测几何、配电关系及适用逻辑证据继续按原消费契约登记。 [交付记录](docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md) · [Rack 缺项](contracts/consumption/RACK-CONSUMPTION-CONTRACT.md)
- **型号与项目事实**。精确功耗和机柜装配按现有来源与配置记录。SN5610／SN2201 的已知功耗条件用于估算，厂商整机最大值仍待证据。个别项目的型号绑定、NVL72 装配确认、ISP 对端或冲突按各批次证据处理。 [功耗证据](docs/qa/cmdb-catalog/power-evidence-2026-11-18.md)
- **现场与容量**。待现场验收的范围包括 Fabric 实际交换机与适用 ONIE/NOS 组合、Provision BMC／装机网络／镜像／GPU 软件及 Installed 浏览器联调。大工件传输、生产运行隔离、万级并发与运行 SLO 尚需专项验收。最近 B300 QA 的 60 个入库分块约用 10 分钟，验收记录保留阶段实测。 [入库及耗时](docs/qa/kickoff-planning-upgrade/README.md)
