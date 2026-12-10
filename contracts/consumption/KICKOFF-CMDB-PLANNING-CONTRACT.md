# Kickoff → CMDB 固定规划数据

Kickoff 1.66.0 负责工程输入、方案生成和确认。CMDB 1.28.0 负责保存已确认工程事实及固定 Planning Revision。关系按项目和部署范围解析，所有以下输出为规划事实。已有模型、槽位与物理关系沿原 CMDB 实体读取。现场 UUID、PCI BDF、接线及实施状态由实际采集另行确认。

交互式完整方案入库完成时，固定版本按选定 generation 的实际入库回执收集设备和物理端接，纳入相关线缆、端点属主、装配父级与落位机柜。项目中其他历史设备保留原归属。部分成功的原批次按已确认成员续写，全部完成后才固定该方案的 Revision。

| 工程数据 | 确认后写入 | 固定 Revision 读取与核对 |
| --- | --- | --- |
| Cluster、SU、设备、托盘 | 明确声明的 `compute_cluster`、网络组、SU、参考规格、逻辑 Pod，以及设备的型号、GPU 数、装配归属随计划资产保存。 | `compute_units` 返回稳定 `cluster_id` 和 `unit_id`；`compute_members` 用 SU ID 返回稳定 Asset、父 Asset、Rack、型号修订和放置。未声明 Cluster 时保持缺失。 |
| Fabric、Plane、Rail、双端 | 每条已确认物理连接保存用途、网络组、物理 Fabric 类型、稳定 Fabric ID、明确的计算平面、Rail、规划单向线速和 Bond。 | `planning_fabrics` 返回范围、角色、技术、Cluster／Plane 引用；`connections&planning_fabric_id=…` 返回固定双端成员。A/B 共享同一块网卡时只在有规划映射依据的口径中报告；共享主机部件与交换侧故障域分别解释。 |
| 计算、管理、存储和带外 | 保留端口用途，不同 Fabric 角色独立。明确共网的存储与管理使用同一物理 Connection，保留 `storage_inband` 用途。已选存储产品、传输技术、每链路线速及声明的带宽和对端要求随对应存储／共网交换机资产入库。 | `planning_fabrics` 按角色返回同一规划版本的存储意图。端口成员、Bond、所处设备及对端从固定连接、接口、端口查询。 |
| 物料与长度 | 普通线缆保留目录型号及 SKU 标准长度。采购分支总成把总成键、型号修订及标准长度写在各条双端 Connection 上；分支仍共享一个采购键。 | `connections.planning_optical_assembly` 与 `cables` 使用毫米。总成型号随 Revision 捕获。被动分路以物理笼口和 MPO 出口为总成键；两端光模块修订按设备 `expected.optic.<父端口>.model_revision_id` 随同一版本捕获。项目估算走线长度用于选型，未选到目录时允许保存已知双端与未知 SKU。 |
| 机柜、设施、A/B 馈电 | 保留 Rack、U 位、安装面以及有依据的空间和路径引用。柜体规划宽深以米保存。有明确分配的设备保留 PSU 顺序及机柜回路键。机柜保留供电、液冷分区、已登记回路、规划负载和计算覆盖。 | `planning_rack_resources` 返回 Rack→分区、Rack→回路、PDU→回路、设备规划 PSU→回路。负载和失效负载为 W，并沿用同一版生成结果的计算覆盖状态。共享分区按同一 Zone ID 汇总一次，回路作用域为机柜。PSU 序号属于规划分配，现场插座、实际接线和 PSU 标识另行采集。 |
| 端口模式与拆分 | 已确认的模板路径、拆分通道、父口名、模式及目录 Connector 按规划端口期间保存。 | 固定 `ports.planning_topology` 逐 Port ID 读回，拆分标记描述规划条目。 |
| GPU、NIC、端口和交换层级 | 精确型号的 GPU 槽位／参考索引与 NIC 亲和，随有依据的计算端接保存。Leaf／Spine／Core 是原设备和端口。 | `compute_trace` 读实际保存的规划端接和型号证据。缺少厂内托盘端接资料时保留装配关系和已知外联。 |

无源配线面板的通道映射在型号修订的 `specification.optical_shuffle` 中登记。Kickoff 按项目导入的 `optical_shuffle_routes` 显式绑定已求解的双端、面板入口及每段已发布线缆修订。模块接入时另保留实际光口和通道。共享缆件用同一采购键计一根。CMDB 固定每条规划连接的 `planning_optical_assembly.passive_path`，保留路径键、段序和总段数，Plane、Rail 和线速沿物理段保留。 接线表的 `planned_compute` 直接指定计算网的 Plane、接入 Rail 和单向线速。双端必须与当前工程设备键和已选型号有效端口匹配。含此字段的网络组由接线表确定计算成员，覆盖每台计算节点，保留本组明确选定的交换机数量和角色。可导入无源路径及直连光纤段。文件支持最多 50,000 条光路，工程输入请求上限为 32 MiB。

分页游标绑定固定 Revision、快照哈希、查询分区、限定范围及页大小。审批后需要补充时，通过原流程创建新 Planning Revision；旧版本保留原来已登记的事实。规划详情只从确认清单与 CMDB 固定事实读取，历史缺少新字段的快照仍可读取原有范围。

端接通过结构化设备名解析唯一属主 CI，再解析端口名。整柜资产与子托盘分别持有各自端点。一个稳定 Fabric ID 在同一 Revision 返回一条摘要，成员仍逐条保留原技术和端点。

新版生成方案以机柜资源键确定新建机柜身份。已有机柜可以显式引用 CI ID。落位和整柜装配沿同一机柜资源键解析，显示名允许重复且用于展示。PDU 通过资源键和馈电键关联当前规划机柜。

整柜精确型号修订可按成员实例顺序保存 `u_positions`，单位为 U，支持半 U。列表长度等于模板成员数，保留跨段空位。连续布局继续使用 `u_start` 和 `u_step`。柜内既有稳定成员键不随坐标变化。确认后成员落位、安装面及柜体高度沿同一固定 Revision 查询。整柜根设备保存带 U 单位的 `location.planned_rack_height_u`，Topology 优先读取固定型号中的柜高。独立预留的整柜位置不继承通用机柜的可用 U 段。柜体宽深沿该型号证据，未登记的维度保持未知。 [DGX 48U 目录发布记录](../../keel-v2-master-spec/04-cmdb/catalog-seed/dgx-mission-control-48u-publication.json)

计算组和适用交换机保留实际采用的工程网络约束 `network.planning_requirements`。机柜保存实际采用的 `power.planning_reserve_ratio` 和 `power.planning_n_minus_one`。这些字段从确认清单随规划资产固定，供下游了解设计条件。设计目标的达成由生成核查结果和已保存的端接、供电事实判断。

正式字段见 [CMDB OpenAPI](../openapi/cmdb-facts.yaml) 与 [Kickoff OpenAPI](../openapi/kickoff.yaml)。Fabric、Topology、Provision 的读取适配保持原版本。

### 装机配置与规划端接

交互式开局发布主机网络端接。实际启动网络、网口及装机服务从 Provision 实施配置以及已交付的网络输入确认。Kickoff 1.46.0 将 `boot_groups` 标记为历史字段。旧版本随原输入保留，新生成的规划按现有网络端接规则处理。

Kickoff 1.49.0 的交互式装机交接以指定已入库的 generation 为起点，将固定 Planning Revision 的非备件装机候选 CI 一次写入装机场景准备。Provision 0.10.0 的 `GET /provision/workspace` 返回本期 `planning_handoff`（generation、CMDB Revision、目标总数）；固定的 CMDB 资产分页提供型号、角色、托盘归属及可读工程属性。相同版本重复交接保留已编辑的装机准备。项目范围中的存储设备能否启动由安装配置的型号与引导方式决定。正式 `provision_input` 发布、清单确认和实际启动仍沿独立操作推进。

装机输入支持通过已有 `device_overrides` 指定单设备的 `profile_revision_id`。优先级依次为设备例外、已登记设备组配置、项目默认配置。每个实际选用的版本都受项目范围和精确型号约束；发布时固定镜像摘要、引导条件和目标盘。规划目标仍来自交接的固定 Revision，批次从正式发布内选择。Provision 0.11.0 的镜像目录只读部署配置，轻量执行进度反映已接受的目标回报和引导准备任务。

## 备件规划

集中检查按已选方案的型号修订读取 `records?kind=spare_sku`。每行的 `quantity` 是实施用量，`planned_spare_quantity` 是生成器已划出的备件，`additional_spare_quantity` 是确认时另行增加的备件。本期设备需求、带型号的柜体与柜内部件、已选定型号的采购物料参加汇总。散件数量以件计，线缆以根计。

交互式工程输入的 `material_demands` 按已发布型号修订登记线缆和光模块数量。每套方案独立按相同 SKU 的选定物料用量计算备件，公式为 `max(录入需求 − 本期使用, 0)`。只出现于候选列表的型号不计用量。用量超过需求时报告差额。集中核查的 `requested_material_quantity` 返回原录入数量。工程工作簿的「备件规划」读取相同的已选方案汇总，列出录入数量、本期用量、自动备件与短缺。用户确认方案后，正数余量按 SKU 成批入库，批数量保存在 `source_details.engineering["planning.stock_quantity"]`。

整机等其他类型仍可在首次提交 `select` 时通过 `additional_spares` 按型号修订追加。已确认备件沿 CMDB 时态项目归属 `assignment_role=spare` 入备件库。Fabric 和 Provision 按固定 Revision 的归属筛选实施目标。

## 客户 BOM

设备 BOM 接收 GPU、CPU、存储和网络设备，物料 BOM 接收线缆和光模块。两个入口沿用施工图识别的任务流程。上传 XLSX／CSV 后返回任务 ID，后台按项目及部署范围解析文件，按工作表分块调用 `kickoff.customer_bom`，沿用交互式工程规划的 AI Provider 路由。Skill 输出源行和列坐标，Go 回读型号和数量、检验引用并匹配已发布配置。同时给出 AI 识别状态，常规表头解析作为回退。任务历史只返回摘要，任务详情在成功后返回源工作表、行号、数量、设备用途及唯一匹配的已发布型号配置。刷新或从任务历史打开可恢复识别结果。多配置同名、未知用途和无效数量留待核对。数量不明确时保留可确认的配置和用途，用户可在结果中补数量。用户应用后的设备进入 `device_groups`，线缆和光模块进入 `material_demands`。同一份清单的重复物料行按 SKU 合计，应用时更新草稿中对应 SKU 的需求数量。物料明细保留原表用途、业务范围和标称长度；标称长度用于匹配型号修订，工程布线距离由落位和桥架路径计算。已录入物料按类别限定可用 SKU，缺量在规划中体现，剩余数量进入备件。未提供的物料类别沿用方案推荐。修改物料库存保留已确认网络架构；重新生成时按最终端接、笼口模式与走线路径选型。Kickoff 1.85.0 的规划记录通过 `material_uses` 提供业务接入或上联、两端角色、可用的服务分区和模块安装侧。一个 SKU 可以跨业务使用，数量按实物计。参考通道保留独立计数。

NVIDIA CVT Unified Topology 将端到端回路与无源段按回路标识关联。Kickoff 的「工程接线表」接受归一后的 JSON，也接受带下列工程列的 CVT XLSX。上传沿现有项目资料接口保存原件，预览转换结果经过用户确认后进入当前草稿。格式或映射错误附带工作表行号。

| 工作表 | CVT 内容 | Keel 工程列 |
| --- | --- | --- |
| Nodes | NodeName 用于查找 A/Z 节点。 | 名称和工程设备键不同时，用 `Keel-Device-Key` 绑定。 |
| Links | A/Z 节点及端口、Protocol、Plane、Rail。穿面板的路径用 Circuit-ID 关联。直连读取 Cable-PN；有 Shuffle-ID 时要求 Patch。 | 将计算网行标记为 `Keel-Purpose=compute`，填写单向 `Keel-Line-Rate-Bps`。端口名称不同可填 `Keel-A-Port`／`Keel-Z-Port`。有光模块时填写 `Keel-A-Optic-Connector`／`Keel-A-Optic-Channel`，Z 端同理。 |
| Patch | Circuit-ID、连续 Segment-Index、双端名称、端口、Cable-PN。 | 面板端填写 `Termination-1-Keel-Channel`／`Termination-2-Keel-Channel`。名称或端口不同可在相应侧填写 `Termination-1-Keel-Device-Key` 和 `Termination-1-Keel-Port`，2 端同理。面板入口与出口在生成时对照已发布通道映射。 |

线缆和光模块按目录中唯一的已发布厂商料号绑定。料号缺失或对应多个已发布配置时，可以指定 `Keel-Cable-Revision`、`Keel-A-Optic-Revision` 或 `Keel-Z-Optic-Revision`。CVT 表中的项目名称、连接器编号和线速保留各自语义。 [NVIDIA CVT 工作簿](https://networking-docs.nvidia.com/cablevalidationtool/2.1.1/p2p-file)
