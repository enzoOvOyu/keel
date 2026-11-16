# Topology 完整展示数据契约与开发依据

版本：**v1.0 · 2026-11-11**。维护对象：五个工作区的真实消费需求、来源映射和缺口台账。本文是可迭代的实施材料，不是新的 CMDB 架构、全局设计系统或已发布 OpenAPI。

## 1. 使用方式与冻结边界

后续每项开发按“功能编号 → 字段编号 → 现有来源 → 版本/权限 → 缺失行为 → 验收条目”定位。先满足消费者，再由实际缺口驱动补录；不以铺满页面、通过静态 YAML 解析或生成客户端作为闭环。

**本版本只记录需求，不修改任何 CMDB 冻结模型、API、数据库约束或字段权威规则。**

- CMDB 是身份和工程事实唯一权威。复用资产、型号 Revision、Expected Component、Component、Realization、Interface、Port、TerminationPoint、Placement、Cable、Connection、ExternalRef、时态关系。
- 不新增平行 Topology 资产表；视图分组、布局位置、边束、矩阵排序、相机、展示分解和本地草稿均为呈现数据。
- 不修改 `ci_id` 身份体系；不合并 expected/observed，不放宽合法关系、安装、GPU 身份及字段写入权威。
- 新投影可以组合既有事实、计算统计并携带缺失原因；不能借 JSONB/`attributes`/通用 observation value 绕过类型、字段白名单和领域校验。
- 若确实需要扩展领域能力，先在 §9 登记具体消费失败、现有来源不能满足的原因、影响和最小方案；按现有契约治理处理，**本文不自动授权修改冻结模型**。
- 上一轮未提交的 `contracts/openapi/topology.yaml`、根 OpenAPI 引用及生成文件是**未冻结草稿**。其中字段、阶段常量和查询能力不作为本文的数据事实来源；后续须按本文和权威契约收口，不因已生成 TypeScript 就认为可交付。本轮不覆盖这些未完成改动。

权威来源（字段名称以机器契约为准）：

| 代号 | 来源与适用范围 |
| --- | --- |
| T | [五工作区规范](../keel-v2-master-spec/10-topology/TOPOLOGY-FIVE-WORKSPACES.md) §2–9、§12–14；五种视觉语法、真实证据、查询、阶段和性能 |
| R | [机柜规范](../keel-v2-master-spec/10-topology/rack-visualization.md) §4–5；几何、映射、覆盖和规划/实际比较；其中历史审计数字不是当前项目数据 |
| X | [Topology 产品交互参考](../keel-v2-master-spec/10-topology/topology.md) §4；只用产品语义，不移植旧代码、旧 API 或样例事实 |
| C | [权威 CMDB OpenAPI](../keel-v2-master-spec/contracts/openapi/cmdb.yaml) `components.schemas` 与消费路径；仓库 [CMDB 入口](../contracts/openapi/cmdb.yaml) 引用此契约 |
| S | [共享输入/查询契约](../keel-v2-master-spec/06-shared-contracts/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md) §5–11；§10 覆盖前文旧 wire 简写 |
| K | [Kickoff OpenAPI](../contracts/openapi/kickoff.yaml)、[共享 Release schema](../contracts/schemas/cmdb-consumer-release.schema.json)；发布、readiness、不可变 Release 与 ConsumerReceipt |
| D | `04-cmdb/01-domain-model`、`08-gpu-identity`、`09-temporal-graph`、`10-authority`、`13-database`；沿用冻结规则，只在具体字段争议时查对应章节 |
| UI | [全局设计系统](../keel-v2-master-spec/01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md)、[组件复用](../keel-v2-master-spec/01-platform-foundation/COMPONENT-STACK-AND-REUSE.md)；共享控件、状态和视觉，不替代领域契约 |

## 2. 契约状态与项目数据状态必须分开

| 标记 | 含义 | 后续动作 |
| --- | --- | --- |
| E | **已有字段定义**，可复用指定 schema | 不新增同义字段；仍须按需确认真实消费链，不代表所有 handler/固定版本投影已经实现 |
| P | **消费投影待落实**，基础事实已有 | 在 Topology/CMDB 既有只读边界实现组合、聚合、分页、固定版本读取；不改事实模型 |
| G | **明确消费契约缺口**，尚无可引用的完整类型/映射 | 登记最小补充；不得在前端先造事实或默认值 |
| F | **后续生产者依赖**，Fabric/Provision/FIB/遥测尚未交付 | 保留来源和资格要求，显示 unavailable；不阻塞无关 Planning 功能 |

上述标记与项目数据的 `已提供 / 待补录 / 冲突 / 不适用 / 未检查` 正交。**本轮未查询项目数据库，不能将任何项目字段标为已具备或已缺失。**项目有空值不证明模型没有字段；schema 有字段也不证明服务端已存储并返回它。

必需级别：**B**＝该功能基础；**C**＝条件启用（缺少只降级对应能力）；**O**＝可选增强。B 是某个功能的门槛，不是所有项目、阶段的统一入库必填要求。

## 3. 所有工作区共用的版本、身份与证据底座

| ID / 级别 | 准确来源/字段 | 消费语义与缺失处理 | 状态 |
| --- | --- | --- | --- |
| D01 B | C `CmdbAsset.ci_id/asset_id/tenant_id/display_name/asset_type/revision` | UUID 关联，名称展示；同名不合并。显示名历史值未捕获则标名称不可用，稳定 ID 可复制，禁止偷读当前名冒充历史名 | E/P |
| D02 B | C `CmdbRevisionRef.revision_id/revision/schema_version/snapshot_hash/created_at`；`CmdbRevisionManifest.project_id/deployment_id/valid_at/known_at/asset_set_hash/source_revision_ids/model_revision_ids/sections` | 每次交互固定版本和成员集。`created_at/generated_at` 不能当观测时间。无法读取历史成员是版本错误/不可用，不是空图 | E/P |
| D03 B（正式 Planning） | K `topology_input.release_id/release_type/schema_version/tenant_id/project_id/deployment_id/source_module/source_object_id/source_revision_ids/cmdb_revision_id/snapshot_hash/created_at/created_by/provenance_refs/readiness_summary/payload.asset_set_hash` | 服务端验证已发布、类型、当前授权、确切 CMDB Revision 与成员集；客户端不能拼接已发布 envelope。缺 Release 可工程准备读取，但不得称正式 Planning 交付 | E/P |
| D04 B | C `CmdbProvenanceRef.source_system/source_object_id/source_revision_id/collector_id/collector_version/evidence_ref/observed_at/received_at/authority_policy_revision`（按原可选性） | 引用有来源权限的证据；无 locator 只显示可解析引用，不造 XLSX 行号。详情可追溯源文件/工作表/单元格或采集记录，具体 locator 由来源拥有者提供 | E/P |
| D05 B | 各 canonical 对象 `fact_state`；Connection `verification_state`；关系/Placement/ExternalRef/EngineeringFact 的 `valid_from/valid_to/recorded_from/recorded_to` | 完整性、事实层、核验、freshness、设备健康五个维度分别表达。公共 FactState 枚举不代表每种实体均允许所有状态；服从各领域约束 | E/P |
| D06 C | `CmdbExternalRef.external_ref_id/ci_id/provider/provider_instance/entity_family/identifier_type/identifier_value/scope_ci_id/generation/parent_external_ref_id/valid_*/recorded_*/evidence_ref` | SN、GPU UUID、PCI BDF、MAC、IB GUID、MIG alias 使用既有作用域/代际规则。SN 非普遍前置；重复或冲突显示待确认，不用它替换 CI 主键 | E/P |
| D07 B | S §5/§9 查询 envelope：scope、stage、snapshot/revision fingerprint、来源版本、覆盖与分页 | Topology projection 的稳定字段仍待落实；`snapshot_id` 与 CMDB Revision 不应未经定义就混为一个 ID | P |
| D08 C | C `CmdbEngineeringFact.fact_id/ci_id/field_path/value/value_state/fact_state/provenance/valid_*/recorded_*`；`CmdbObservationField` 白名单及字段权威矩阵 | UNKNOWN/NOT_OBSERVED/SOURCE_UNAVAILABLE 按契约返回 null；保留来源时间。自由 JSON 值不意味着可以写任何 QoS/电力字段 | E/P，新增事实类别须单独治理 |

来源 hash 分开：CMDB 消费页 `source_snapshot_hash` 对应 `cmdb_revision.snapshot_hash`；`asset_set_hash` 固定成员；Release 的 `snapshot_hash` 按 Release 的封存规则解释，**不擅自认定等于 CMDB hash**。不要新增 `kickoff_publish_id`，旧文档这一名字映射到正式 `release_id`。落位/端接历史使用 Revision 捕获成员，不再单独找“最新 placement_revision”。

## 4. 五个工作区的字段级消费清单

本节所有关联还需 D01–D08 的适用上下文。字段未注明单位时沿用源 schema，不转换为无单位字符串。派生值必须能返回原始成员。

### 4.1 W1 全局拓扑：位置、范围与跨组连接

| ID / 级别 | 功能与字段来源 | 关联、查询与缺失行为 | 状态 |
| --- | --- | --- | --- |
| G01 B | C `CmdbRackHierarchyNode.ci_id/parent_ci_id/level/name/fact_state/provenance`；level 为 site/datacenter/region/pod/room/row/rack | 父子按 CI 引用；授权层级固定在同一 Revision。无父归属进入未定位，不按命名拼层级，不从网络社区猜机柜位置 | E/P |
| G02 B | D01 + `CmdbPlacement.asset_id/rack_id` | 机柜→设备通过选定事实层的落位；没有落位的已授权设备仍可在目录找到。跨部署汇总必须明确范围 | E/P |
| G03 B | D01/D06 + `CmdbAsset.model_name/model_revision_id/device_role` | 名称/型号/已登记别名搜索；返回稳定 ID 和定位范围。SN 缺失不妨碍设备目录。`device_role` 可选，不猜角色 | E/P |
| G04 B | Connection/TP/Port（C01–C03） | 按真实端接产生跨组 bundle；每组/束带 distinct 设备、Connection、Cable 数及精确成员引用。跨范围端点按权限显式处理 | P |
| G05 C | 同范围 C01–C04 | Rack×Leaf 局部矩阵；缺角色保留未分类条目，不能从矩阵消失后称全部完整 | P |
| G06 O | 经测绘的空间位置、坐标单位/原点/方向、位置证据 | 只有完整可信坐标才能称机房平面/实际距离；否则确定性示意布局。本文不定义新坐标事实字段 | G/F |

### 4.2 W2 网络架构：显式网络归属与工程证据

| ID / 级别 | 功能与字段来源 | 关联、查询与缺失行为 | 状态 |
| --- | --- | --- | --- |
| N01 B（角色图） | `CmdbAsset.device_role`；D01；`CmdbInterface.network_purpose/interface_kind`；`CmdbPort.port_kind` | 角色、技术族、协议、用途是不同维度。Ethernet 与 RoCE 不互斥；未知角色进入未分类区。消费字段存在不等于角色写入能力已验收 | E/P |
| N02 C（Fabric/Rail 分组） | 需要明确 Fabric/Plane/Rail、成员 CI/端口/接口、角色/用途、有效时间及来源 Revision | C 的通用关系壳不能证明已定义这些关系类型和成员映射；不得沿用 Mock `compute-ethernet` 常量。不根据 IB/GPU 名称生成 Fabric | G；网络意图由 Fabric 拥有 |
| N03 B | C01–C04 + 位置组 G01/G02 | bundle 分组键至少区分范围、版本、事实层、已知网络归属、端点组和介质/技术；组内可展示速率分布。线宽编码有界记录数量，不是带宽 | P |
| N04 C | `CmdbPort.supported_speed_bps/configured_speed_bps/oper_speed_bps`；`CmdbCable.rated_speed_bps`；型号能力 | 单位 bps；型号支持、配置值、运行观测分别展示。不拿支持速率或多线条数推导吞吐/超售比/LAG容量 | E/P；运行观测 F |
| N05 C（RoCE） | 所需信息：端口/接口、配置版本/应用状态、trust、DSCP/PCP→priority→TC/queue、PFC TX/RX priorities、ECN、CNP、调度/ETS、buffer/headroom、适用硬件/软件、来源和时间 | 这是 Fabric 配置/实施证据的**语义需求清单，尚非已存在 wire 字段**。不全局硬编码 priority/queue 3；有线不等于无损就绪；配置/应用/观测不可混淆 | G/F |
| N06 C | 同端口/queue 及时间窗口的 PFC pause、ECN mark、CNP、discard/error、queue occupancy；单位/计数器重置/采样间隔/覆盖 | 外部观测按授权引用，CMDB 不承载高频时序；无数据不显示 0、健康或拥塞结论。不由一处计数推断端到端原因 | G/F |
| N07 C | 已审核 Rail/故障域归属、冗余设计引用、对应设备/端口成员 | 多根线≠冗余；对失效影响仅给证据/依赖，未有模型不能展示受影响 GPU 数或 HA 结论 | G/F |
| N08 C | H01–H04；网络接口→NIC/HCA→服务器/Tray→GPU 已有合法关系 | 主机侧 RDMA/GPU 上下文按需展开，保留 PCIe/NUMA 等已有事实的作用域；不从 GPU 数量推导网络拓扑 | E/P；特定映射缺口另登记 |

补充网络事实映射：

| ID / 级别 | 已有来源与仍需的信息 | 消费边界 | 状态 |
| --- | --- | --- | --- |
| N09 C | `CmdbSourceBackedNetworkFact.fact_id/subject_ci_id/fact_type/value/source_ref/fact_state`；fact_type已有 vlan/vrf/vni/asn/bgp_neighbor/mtu/network_role/plane/tier/qos/gateway/dns | 现有类型壳和类别应复用，不另造网络事实表；但`value`不是已完成的Fabric/Rail/QoS结构。需要对应类型的明确字段解释、版本和Topology消费映射，不能宣称这些语义完全不存在或已经完整可用 | E/P/G |
| N10 C | `CmdbInterfaceStateObservation.interface_id/mac_address/oper_state/oper_speed_bps`；`CmdbAdjacencyObservation.local_port_id/remote_port_id/protocol/valid_from/valid_to`，protocol为lldp/ib_discovery；完整观测envelope携带来源 | link up/down与规划连接分开；未观测不能当down；邻接不是永久线缆。MTU适用值可来自N09；FEC、autoneg、admin state、光模块/光功率DDM等详细配置/观测仍按类型化来源补齐，不从up推断全部兼容 | E/P，详细证据G/F |

### 4.3 W3 物理布线：端点、线缆与规模化索引

| ID / 级别 | 功能与准确字段 | 关联、查询与缺失行为 | 状态 |
| --- | --- | --- | --- |
| C01 B | `CmdbTopologyTerminationPoint.termination_point_ci_id/owner_ci_id/interface_ci_id/port_ci_id/name/endpoint_type/fact_state/provenance` | `Connection.endpoint_a_id/endpoint_b_id` 指 TP；先按 endpoint_type 解析接口/物理端口，再定位 owner。不能把所有 endpoint UUID 当 port_id | E/P |
| C02 B | `CmdbPort.ci_id/port_id/owner_asset_id/component_id/name/port_kind/supported_speed_bps/configured_speed_bps/oper_speed_bps/fact_state/provenance`；`CmdbInterface.interface_id/owner_asset_id/component_id/name/interface_kind/network_purpose/mac_address/port_id` | UI 编号面板只绘制已登记实例；预期模板另层展示。端口名非身份；MAC 不作通用主键。接口未映射物理端口时保留 unresolved | E/P |
| C03 B | `CmdbConnection.connection_id/endpoint_a_id/endpoint_b_id/cable_id/connection_kind/fact_state/verification_state/revision/valid_*/recorded_*/provenance`；可选 `physical_port_a_id/physical_port_b_id/owner_asset_a_id/owner_asset_b_id` 与名称 | 这些可选投影必须来自同版本；A/B 只是存储顺序。`cable_id` 可 null：显示没有登记线缆，不补造 Cable CI；Connection、Cable 分别计数 | E/P |
| C04 C（线缆详情） | `CmdbCable.ci_id/cable_id/part_number/cable_type/media_type/connector_a_type/connector_b_type/length_mm/rated_speed_bps/fact_state/provenance` 及可选 revision、双时态 | 长度 mm；rated speed bps。缺长度显示未知，不从图线长度计算；介质/接头未知不统一填光纤 | E/P |
| C05 B | 原始异常来源引用、已知端点、缺失/冲突原因、候选关联、核验/观测状态 | **正式 CmdbConnection 双端非空，不得为显示缺端而放宽。**未解析导入/观测需独立证据投影；没有获准来源接口时报告该能力不可用，不伪造“半条正式 Connection” | G/P |
| C06 B | 从 C01–C04 派生行/列 ID及标签、计数、异常数、分组键、member_query_ref、排除原因 | Server×Switch / Leaf×Spine / Rack×Leaf / Port Pair 均为二部索引。零记录与轴未加载不同；缺端/缺角色/范围外不静默消失 | P |
| C07 C | `CmdbPinnedModelRevision.port_templates[].template_path/component_template_ref/name/port_kind/supported_speed_bps/connector/breakout_modes`；mode 的 child_count/child_speed_bps/source_software/requires_disabled_template_paths | 模板仅描述可支持结构；不能同时实例化全部 breakout 备选。实际 breakout 父子/启用模式与模板→实例映射必须明确，不能按端口名字猜 lane | E；实际映射消费 P/G |
| C08 B | C03/C04/D04/D05 + 统一过滤上下文 | Inventory 保留全部授权异常；BioFabric 每列线缆，多连接/分支必须明确 Connection/端点归属，不能强制压成一根只有两端的直线；复杂语义未实现时保留清单并标不支持绘图 | P |

### 4.4 W4 链路追踪：能被证据证明的连续性

| ID / 级别 | 必需数据 | 查询/显示语义 | 状态 |
| --- | --- | --- | --- |
| L01 B | C01–C04 的起点 TP/物理端口、候选 Connection/Cable ID、同一 snapshot；D04/D05 | 返回按阅读顺序排列的端点/连接/线缆段、断点、停止原因。无 Cable ID 仍可显示登记连接，但不能发明线缆节点 | E/P |
| L02 C | 已定义且验证的 patch-through：内部双端稳定引用、连续性类型、事实层、有效/记录时间、来源与验证证据 | 缺少明确领域类型/消费映射时在设备端口停止。不能利用任意 relationship_type 或设备邻接 BFS 穿过交换机 | G |
| L03 B | 候选关系列表、分支原因、精确候选 ID、分页与截断标识 | 多候选必须显式选择；不能默认第一条。起始设备其他端接只是关联索引，不宣称下一跳/备路/故障传播 | P |
| L04 C | 同版本/范围的观测来源及时间、连接核验与差异证据 | LLDP/FDB/ARP/DDM 仅证据，不能变成永久接线；没有实际观测时保留“未观测” | E/P/F |
| L05 C（逻辑追踪） | FIB/转发表来源、设备/接口、VRF、地址族、源/目的查询、方向、观察窗口及支持的转发语义 | 未有合格来源返回 UNSUPPORTED 和缺失原因；BGP 邻居不等于转发路径。不阻塞物理追踪 | G/F |

### 4.5 W5 机柜：型号、几何、实物组成、配电与比较

| ID / 级别 | 准确字段/来源 | 消费规则和缺失处理 | 状态 |
| --- | --- | --- | --- |
| R01 B（精确立面） | 机柜 Asset + 固定型号绑定；`CmdbPinnedModelRevision.model_revision_id/model_id/variant_id/revision_label/specification`；`specification.infrastructure.rack_height_u` | 使用已绑定确切 Revision，禁止因型号更新而替换历史规格。不硬编码42U/52U；柜高未知可显示目录/配置缺口，不能画带刻度的假立面 | E/P |
| R02 B | `CmdbPlacement.placement_id/asset_id/rack_id/u_start/u_height/mounting_face/fact_state/revision/valid_*/recorded_*/provenance`；`rack_model_revision_id/asset_model_revision_id/rack_height_u/height_exception_reason`（按源可选性） | u_start 为最低占位 U，半 U 精度；按原安装规则绘图。不把缺面补 front；没有正式 Placement 的对象进未定位区 | E/P |
| R03 C | `specification.width_mm/height_mm/depth_mm/u_height/weight_kg`；`infrastructure.mounting_width_inches/usable_depth_mm/rail_depth_min_mm/rail_depth_max_mm/static_load_kg/dynamic_load_kg/airflow` | mm、U、kg、inch分别标注；额定尺寸不代表现场净空/可安装性。深度未知用开放示意，不给固定透视厚度冒充真实深度 | E/P |
| R04 B（容量） | 同层同版本有效 R02 区间 + R01 柜高 | 占用 U 按区间并集、连续未占用区间派生；前后视不重复计数。异常/越界/未定位单独计数；“未占用”不等于已确认可安装 | P |
| R05 C | H01–H04，C01–C04 | 型号预期/实际组件/Realization分层；选设备→组件→端口→线缆→对端机柜，同一 CI 全视图联动；不复制全套 Asset360 业务 | E/P |
| R06 B（型号配电信息） | `specification.power_w`；`infrastructure.category/phase_count/input_voltage_min_v/input_voltage_max_v/outlet_count/outlet_type/rated_power_va/output_power_w/typical_power_w/maximum_power_w/power_condition` | V、W、VA分别显示；型号额定、典型、最大及条件分开。机柜本身无值则未知，可展示明确关联的 PDU/UPS 型号；没有型号关系不人为配置“两路 PDU” | E/P |
| R07 C（实际供电图） | PDU/UPS/PSU 实体、插座/输入端稳定身份、供电连接、回路/支路/相位、A/B feed 与冗余归属、有效/记录时间及来源 | 型号 outlet_count 不是插口实例；两台 PDU 不证明 A/B 冗余。现有完整 PowerConnection 消费 DTO 未确定，先显示额定配置和缺口；不能复用网络 Connection 偷渡供电语义 | G/F |
| R08 C | 机柜项目预算/设计负载及单位/工况/批准来源；实际测点的对象、单位、采样窗口、时间、freshness和覆盖 | 预算不由设备最大功率简单求和认定；W/VA不直接换算；无观测不画负载/热力/健康仪表，静态额定配置仍可展示 | G/F |
| R09 C | 安装 full-depth/安装偏移、0U侧挂位置与方向、相关几何证据 | 展示需求不修改冻结 Placement；0U 设备若尚无获准安装关系只进未定位/0U托盘，不能创建 u_height=0 的正式 Placement；未知面/深度不通过碰撞校验 | G |
| R10 O | 与型号 Revision 匹配的面板/CAD/GLTF引用、front/rear、尺寸/坐标系、hash/revision、许可/来源、anchor→port_template→port_ci 显式映射 | 缺素材用中性轮廓和编号端口；缺映射关闭热点。仅载入已授权素材，不虚构风扇/盘位/光口位置；可选3D不阻塞2D | G |
| R11 C（规划/实际比较） | D02/D03 的规划来源、合格实际快照、相同范围、各字段覆盖及 CI配对；R02/H01/C03 等两侧值 | 按数量→型号→机柜→U→身份映射逐级开启。未观测不算实物缺失；无身份不能按位置/名称自动配对。差异不是 Acceptance 结论 | E/P/F |

### 4.6 跨视图硬件与型号映射

| ID / 级别 | 准确来源 | 语义边界 | 状态 |
| --- | --- | --- | --- |
| H01 C | `CmdbTopologyExpectedComponent.expectation_id/parent_asset_ci_id/component_type/model_revision_id/slot_ci_id/quantity/fact_state/provenance`；PinnedModelRevision 的 component/slot/interface/port_templates | expectation_id 不是实物 component_id；型号能力可减少补录，不能生成SN/MAC/实际接线。聚合GPU数量分开 expected/registered/observed，未知数量不填零 | E/P |
| H02 C | `CmdbHardwareComponent.component_id/parent_ci_id/component_type/display_name/model_revision_id/slot_id/fact_state/provenance`；`CmdbTopologySlot.slot_ci_id/parent_asset_ci_id/slot_type/slot_name/position/capacity/supported_component_types` | server/Tray/board/NIC/HCA/GPU等以合法父子身份追溯；卡、槽位、模板不是同一对象 | E/P |
| H03 C | `CmdbComponentRealization.realization_id/expectation_id/component_id/fact_state/valid_*/recorded_*/provenance` | 明确预期如何被实物实现；无关联标未匹配，不按型号相同自动认定实现 | E/P |
| H04 C | `CmdbRelationship.relationship_id/from_ci_id/to_ci_id/relationship_type/direction/attributes/fact_state/valid_*/recorded_*/provenance` + D06 | 只消费冻结的合法关系类型与属性；NVLink/NVSwitch/PCIe/NUMA/MIG/HCA关系需要相应真实证据，不能把空 attributes 当通用拓扑扩展口。身份作用域/代际沿用CMDB，不再重验全模型 | E/P/F |
| H05 C | `CmdbPinnedModelRevision.source_evidence[].field_path/source_url/source_title/source_revision/applicable_variant_id/captured_at/review_state/unit` | 精确型号/变体/Revision及证据适用性；不因名称近似把 SN5610/B300 参数套到其他设备。资料采集时间不当设备发现时间 | E/P |
| H06 C | `CmdbMIGResource.resource_ci_id/parent_gpu_ci_id/parent_gi_ci_id/entity_family/gi_id/compute_instance_id/generation/profile/mig_uuid`；`CmdbMIGResourceState.resource/fact_state/valid_*/recorded_*/provenance` | 复用GPU专项身份/代际，MIG逻辑资源不当独立物理GPU计数；其固定Revision消费入口和Topology按需展开映射待落实，不因页面增加而改身份模型 | E/P/F |
| H07 C | `CmdbObservedSoftwareFact.fact_id/ci_id/component_ci_id/software_family/version/observed_at/provenance/fact_state` | 已有Provision软件事实定义应复用；Topology输入section目前没有独立observed_software_facts，不擅自往observed_facts塞不同wire类型。Installed按需消费需明确跨模块投影；不硬编码驱动/固件兼容结论 | E/P/F |

## 5. 五类查询的交付约束（投影需求，不是另一套领域模型）

以下是后续 OpenAPI 必须兑现的语义。已定义的来源字段使用原名；尚无冻结 wire 名的聚合字段在此列为**投影待定**，不能直接当作后端已有实现。

### 5.1 共用输入与响应

- 输入：明确项目/部署范围、合格交付快照或确切工程准备 Revision、事实层、范围根对象、适用筛选、cursor/limit。租户从服务端认证上下文派生；不能靠前端 tenant_id 授权。
- 每页响应：已解析 scope、交付阶段及来源资格、固定 CMDB Revision/相关 Release、schema_version、snapshot fingerprint、generated_at、精确对象、覆盖/排除信息、`next_cursor/has_more`。未知总量可以不报，不能报“已加载数＝总数”。
- `total/included/excluded/visible` 必须标计数单位和范围；`total=included+excluded` 只对同一已授权母集合的互斥分类成立。截断/未加载不是事实缺失。覆盖率只有确定分母时才计算。
- completeness / verification / freshness / capability / health 独立。权限不足不得通过总数、对端名、成员引用或错误细节泄漏未授权对象；也不能把未授权说成现场不存在。
- cursor、member_query_ref、缓存键至少绑定主体/授权上下文、项目/部署、来源版本、事实层、筛选与排序。每次读取仍由服务端重新授权；跨版本/范围引用拒绝，不静默重置到 latest。
- stable ordering 必须有稳定 ID tie-breaker；标签、布局坐标和排序位置不能成为对象键。切范围取消旧请求并清理旧选择；跨视图只传稳定 ID及固定来源上下文。
- 请求有界，默认组级展示；前端不得下载全项目连接再自行分页。initial overview ≤200 nodes/500 edges，local ≤300 nodes/1000 edges；成员页≤200、展开线/BioFabric默认≤24，来自 T §5。这些是呈现预算，不是CMDB数据上限。

### 5.2 Q1 全局子图 / 网络角色投影

| 项目 | 必须表达 |
| --- | --- |
| 请求 | 位置层级或网络语义视图、授权 root、bounded depth、搜索、已登记网络归属过滤、未定位集合、游标/预算 |
| 响应对象 | 节点稳定 CI、对象类型、历史显示名、明确父级/成员范围、事实层；关系稳定 ID、类型、双端；组统计、异常/未分类统计、member_query_ref |
| 展开 | Pod→Rack→设备→按需端口；角色→真实设备组；未知角色可查。节点目录有独立有界分页，不把所有端口嵌入资产节点 |
| 证据/缺口 | 位置缺失与网络归属缺失分别标注；跨组边来自 C03，位置邻近不形成边；聚合不能吞掉缺端记录 |
| 验收 | 相同来源重复查询保持身份/排序；调整布局、搜索高亮不改变CMDB关系；目录可找到未定位设备 |

### 5.3 Q2 连接矩阵

| 项目 | 必须表达 |
| --- | --- |
| 请求 | axes（Server×Switch、Leaf×Spine、Rack×Leaf、Port Pair）、scope/网络/事实层/介质等适用过滤；有界行列窗口；所有游标绑定同一快照 |
| 响应对象 | 行列各自的稳定ID、类型、标签及后续分页；cell的分组类别、Connection/Cable计数、异常提示、member_query_ref；轴/单元格可见范围及排除原因 |
| 成员口径 | 单元格是集合，不是连通路径；A/B反转不改变同一二部关系。行列未加载与“本格0记录”区别明显 |
| 空值/异常 | `·` 仅代表当前查询无记录；缺角色、缺端、类型不在当前轴上的记录保留其他入口，不能抛弃 |
| 验收 | 同一cell成员计数与Q3一致；翻页/切表达不换来源；避免仅返回非零cells却无法区分空轴与未加载轴 |

### 5.4 Q3 精确连接成员 / Inventory / BioFabric / Port Panel

| 项目 | 必须表达 |
| --- | --- |
| 请求 | 明确 asset/port/TP/Cable/Connection 或 member_query_ref；异常状态、搜索、游标。无效或跨范围成员引用报错 |
| 响应对象 | C03 原始关系 + C01 typed TP + 可解析 C02 + C04（可缺）+ 两端授权设备/位置摘要；source refs、事实/核验/时间、缺口原因 |
| 按需展开 | 点击端口加载该端口关系；选择格/束加载精确成员；不把所有端口/连接塞进每个资产响应 |
| 异常来源 | 正式关系、未解析来源证据、缺失线缆资料分别标明。异常投影不伪装正式 CmdbConnection，不要求修改其非空双端约束 |
| 验收 | Q2/Q1成员→清单→双端证据→Q4使用同一ID；重复Cable多Connection不重复算线缆，不能丢弃支路或重命名身份 |

### 5.5 Q4 物理追踪

| 项目 | 必须表达 |
| --- | --- |
| 请求 | 起点TP/端口、physical/logical、固定来源、显式候选Connection/Cable；适用时目标端点。logical所需FIB条件独立校验 |
| 响应对象 | 有序segments（类型、稳定ID、双端、原关系/线缆引用、证据）；breakpoints/stop reason；alternatives及分页；integrity/verification/freshness/coverage |
| 语义 | 起点多连接先选择；无内部贯通证据在设备端口停止。支路只是相关记录，不自动延伸为主路径 |
| 不支持 | Logical缺FIB返回UNSUPPORTED；patch-through未建模仅停止对应段；缺端保留已知来源，不造unknown资产 |
| 验收 | 反向选择只改变阅读顺序，不改变事实方向；每一跳可回到Q3精确记录；部分结果不能宣称端到端完整 |

### 5.6 Q5 机柜详情与安装投影

| 项目 | 必须表达 |
| --- | --- |
| 请求 | rack CI、固定来源/事实层；设备/组件/端口/端接等有界子集合的游标或详情请求；比较时明确左右版本 |
| 响应对象 | R01/R03准确型号规格与证据；R02完整落位；有效占位并集/覆盖/异常；分页设备摘要；R06额定配置；真实配电能力/缺口；按需C/H映射 |
| 计数 | 柜高、占用U/未占用区间、已定位/未定位、expected与observed组件数分开；统计可服务端全范围计算，但不得用当前分页设备数冒充整柜总数 |
| 几何 | 若落位引用的rack_model_revision与当前绑定不同，按历史来源表达并提示差异，不套新尺寸；未知柜高/深度/面有确定降级 |
| 配电 | 额定参数不因无遥测而隐藏；PowerConnection不完整则不给供电路径/冗余/负载结论；显示明确关联的PDU/UPS/PSU，不能枚举型号目录冒充已安装 |
| 验收 | Gallery/前后/空间/剖面共享同一几何和CI；仅呈现转换；草稿与事实分开；柜内端接可定位授权远端，范围切换保持相同快照 |

## 6. Release、三阶段与历史读取：与查询后端同步前置

### 6.1 最小链路

1. **工程准备读取**：已有 `GET /cmdb/revisions/{revisionId}`、`.../assets`、`.../model-revisions`、`.../external-refs`、`.../engineering?section=...`。只读取明确Revision，不制造已发布状态。各section能力不同，不能认为此接口已经覆盖正式消费者的全部section。
2. **正式Planning消费**：Kickoff按既有readiness/发布契约生成`topology_input`；消费者通过拥有者的`PublishedReleaseReader`复核发布状态/授权/类型/固定版本，使用C的`GET /cmdb/projects/{projectId}/topology-input`。参数包含`projectId`、可选部署、**必需的`cmdb_revision_id/kickoff_release_id/section`**以及分页。不能用准备接口绕过正式发布门禁。
3. 上述消费页已定义section：`assets/hierarchy/model_revisions/expected_components/components/realizations/slots/interfaces/ports/termination_points/placements/cables/connections/relationships/external_refs/observed_facts`。这些是**输入事实页**，不是Q1–Q5工作区聚合接口已经完成。
4. Topology产生只读投影，Q1–Q5、导出、证据、分页复用同一绑定。ConsumerReceipt只记录可信消费者真实接收结果，不能浏览器自行写accepted；发布成功不等于已消费成功。
5. 当前正式发布/读取服务未完成处列P，按最小发布读取链补齐，**不提前扩展识别和补录页面**。不能用自由填写Release ID、伪造readiness或测试Release替代正式发布。

### 6.2 阶段资格

| 阶段 | 来源与新增信息 | 不满足时 | 所属边界 |
| --- | --- | --- | --- |
| 工程准备（非第四个正式生命周期） | 选定CMDB Revision，无正式规划发布 | 显示准备状态；不能标Planning已交付 | 只读编制入口 |
| Planning | 已发布Topology Input Release + 固定CMDB planned/expected/已审核连接证据 | 阻断正式Planning消费，但保留明确准备读取 | Kickoff发布，CMDB事实，Topology投影 |
| Network Implementation | 原规划基线 + Fabric已交付实施版本/设备、接口、配置、现场观测 + 对应CMDB Revision | 未交付unavailable；部分交付仅丰富对应对象范围 | Fabric拥有配置/实施证据，遵循CMDB字段权威回写 |
| Installed | 上述基线 + Provision已交付发现/安装版本、身份、实际组件/NIC/GPU/软件与对应CMDB Revision | 缺实际数据不复制规划，未交付对象仍未观测 | Provision拥有发现/实施证据，CMDB规范化 |

阶段由已交付来源形成，不能由用户下拉切换制造。历史选择仅选择已经存在且有资格的版本。Fabric/Provision Revision、coverage和观测来源的具体投递wire尚需其模块契约确定，本材料记录需求，不先定义两套新发布协议。

### 6.3 版本与时态规则

- 来源必须能区分事实有效截面`valid_at`与知识截面`known_at`；关系引用具体捕获版本。显示采集时间使用provenance，不把页面生成时间当采集时间。
- 入口若支持共享规范的`latest_accepted_snapshot=true`，只用于**一次解析已接受快照**；返回后立刻固定snapshot。不得在各页/各section分别读取latest；本轮优先显式固定版本入口。
- 新观测产生新快照，原Planning与历史关系保留。旧版本可复现；来源失效/stale提示不等于改写其内容。409须提供清晰恢复操作，不自动改版本。
- 比较两侧固定scope/Revision/来源资格，逐字段报告覆盖。实体匹配依赖稳定CI或已审核映射；别名generation/作用域遵循CMDB。
- 发布时间、readiness state、核验状态不是设备健康/现场验收结论；Topology只提供证据。

## 7. 缺失、异常与交互状态

| 情形 | 必须显示/操作 | 禁止行为 |
| --- | --- | --- |
| 数据加载、翻页 | 保持已固定版本，显示加载范围；失败可重试原请求 | 失败自动换Mock/latest |
| 授权范围为空 | 无授权数据或明确无记录，提供选择范围入口 | 暴露未授权设备名/计数/关系另一端 |
| 版本404/不匹配409 | 指明固定来源不可用/引用不匹配，保留选择，显式重新选版本 | 显示空图或悄悄更换版本 |
| 缺字段/未收集 | unknown/not_observed/source_unavailable的适用语义；可定位补录项 | null→0、未知面→front、无记录→空闲 |
| 数据冲突 | 原事实/来源和可解释冲突；跳CMDB受控流程 | Topology自行合并身份、选任意值或写正式事实 |
| 不完整/被排除/截断 | 分别给原因、数量口径及可操作清单/下一页 | 裁掉数据后仍标complete |
| 不支持能力 | 仅对应能力降级；说明缺FIB/几何/供电映射等来源 | 用静态动画或邻接推断伪装可用 |
| 数据stale | 显示证据时间、所用窗口/规则和来源版本 | 无freshness策略就随意标过期，或从缺失计数判健康 |
| 导出/复制/URL恢复 | 固定scope/filter/revision及稳定IDs；标明partial与来源 | 导出当前页却称全部、导出后制造事实 |

中英文本只翻译展示标签，不翻译稳定ID/枚举wire值。UTC传输，本地化显示保留时间意义；长设备名可截断但详情可读，端口原名不可被不可逆缩写替代。错误使用真实code和可解释原因，不统一“操作未完成”。

## 8. 型号复用与后续补录需求的计算

先按功能和阶段建立“要证明的事实”，再检查同范围同版本能否满足；不能直接按数据库列的非空率判定就绪。

| 信息 | 可由绑定型号提供 | 必须来自项目/现场 |
| --- | --- | --- |
| 服务器/GPU/交换机/机柜规格 | 已审核型号Revision的尺寸、额定电力、组件/槽位/端口模板、支持速率、breakout能力 | 选择哪一型号/变体；实际身份、固件/软件、安装位置和配置 |
| 交换机端口 | 型号预期cage/端口、支持的拆分结构及适用软件条件 | 实例端口、启用拆分模式、lane/接口映射、真实接线、配置与运行速率 |
| 机柜/配电 | 型号柜高/深度/承重及PDU/UPS额定规格 | 柜归属、落位、PDU实例/插口/回路、供电端接、预算与实际负载 |
| GPU组成 | expected类型/数量/槽位 | 物理component CI、序列/UUID、实际组成、Realization、NIC/HCA/PCIe/NUMA关系及观测 |

补录算法语义：

1. 选定W/Q功能、阶段和资格明确的来源版本，枚举适用B/C字段。
2. 优先复用同版本CMDB事实及已绑定型号可提供的**预期**信息。
3. 后续Kickoff识别结果先作为候选；经审核、权威校验并进入正式CMDB后才算已满足。不得用未采纳候选提前通过消费门槛。
4. 已有事实冲突、来源不适用、版本不同或权限不可用均不算满足；分开形成“补值”“确认关联/版本”“解决冲突”“待生产者”“契约能力待开发”。
5. 以稳定对象/字段/范围/来源版本去重，跨五视图复用一条补录任务；不能每个页面再要求用户填一次SN/型号/U位。

补录记录格式（**实施台账模板，不是新CMDB表或已冻结API**）：

| 栏位 | 内容 |
| --- | --- |
| requirement_id | 本文G/N/C/L/R/H/D编号，允许一项关联多个工作区 |
| object_ref | asset/port/expectation/connection等稳定类型+ID；未识别对象仅持来源候选引用，不假造CI |
| scope + source_binding | 租户/项目/部署，CMDB Revision、适用Release、来源记录 |
| field_path / relation_requirement | 有契约用确切路径；缺契约引用GAP编号，不写自创wire字段 |
| need / unit / fact_layer | 哪个功能需要、单位、planned/expected/observed/verified资格 |
| availability | 已满足/待补录/冲突/不适用/待生产者/待契约/未检查；null原因单列 |
| reusable_source | 型号Revision+template_path或已有事实/证据引用 |
| responsible_source | CMDB受控编辑、Kickoff候选审核、Fabric或Provision后续交付 |
| blocking_scope | 阻塞哪个动作，是否仅影响高级能力；不得笼统阻塞整个项目 |
| resolution_evidence | 补齐后的事实/Revision/测试场景引用，不只勾选“完成” |

## 9. 契约/投影缺口台账（不等于项目缺数）

| GAP | 关联需求 | 当前确定的缺口 | 最小动作 / 归属 | 阻塞范围 |
| --- | --- | --- | --- | --- |
| 01 | D07、Q1–Q5 | 五查询尚未有交付可用的完整投影；未提交草稿不是冻结基线 | 按本文收口OpenAPI，复用canonical schemas，落实服务端授权/固定版本/聚合/精确成员；Topology读取层 | 五页真实闭环 |
| 02 | D03、§6 | 正式Release/readiness/读取与Receipt服务链未完成 | 复用K发布契约与PublishedReleaseReader边界，和查询后端同步落实最小链；不改识别 | 正式Planning交付；不阻塞标识清楚的准备读取 |
| 03 | G01/G02、D02 | hierarchy、型号几何及其关联在固定Revision的消费覆盖须随接入落实，不能从“已有字段”推断已捕获 | 对已有capture/read链补对应投影；先确认缺的是历史引用还是读取，不预设新表 | 精确历史位置/几何 |
| 04 | N01/N02/N07 | device_role已有可选字段；明确Fabric/Plane/Rail/故障域成员与时间的完整消费映射尚缺 | 角色先确认现有写入/捕获；复用N09已有类别但补明确成员/值语义；网络归属由合法领域契约提供，Topology只读。不得写进任意attributes | 相应角色/网络/冗余分组；不阻塞物理端接清单 |
| 05 | C05 | 正式Connection双端必需；未解析来源记录尚无确定的统一异常投影 | 保持正式模型，定义来源明确的只读异常条目与证据引用；由源模块提供，不新建半条事实 | 缺端/冲突托盘的真实来源 |
| 06 | C07、R10 | 预期模板→实际端口及实际breakout/anchor映射消费尚待明确 | 优先复用已有Realization/端口关系；确无定义时独立补充契约；不按名字推断 | 预期/实际端口比较、精确面板热点 |
| 07 | L02 | patch-through的允许关系类型、方向/连续性与核验消费未确定 | 在领域允许范围内明确映射；缺失时停在设备端口，不改GPU关系模型 | 跨配线架连续追踪 |
| 08 | R07/R08 | 完整PowerConnection、插口/回路/冗余及项目预算消费DTO尚缺 | 先交付既有型号额定字段；实际供电与预算来源按能力单独定契约，不借网络Connection替代 | 供电路径/冗余/负载判断；不阻塞额定配置展示 |
| 09 | R09/R10/G06 | 0U侧挂/full-depth/offset/现场坐标/精确面板素材映射不是现成完整契约 | 保持Placement约束；未知/未定位降级。仅实际增强功能需要时增量处理 | 对应精确几何/3D能力；不阻塞合法U立面 |
| 10 | N05/N06/L05 | 已有N09 qos/mtu等类别及N10接口观测；详细QoS配置证据、队列指标、FIB来源及类型化消费尚未交付 | Fabric/观测拥有者定义版本、作用域、字段权威、时间和能力；本轮不扩展Observation白名单 | RoCE判读/逻辑追踪/实时覆盖 |
| 11 | H04、R11、§6 | Fabric/Provision交付与实际快照映射、比较资格尚待生产者 | 保留Planning，按真实交付丰富；显式scope/coverage和来源引用 | Network Implementation/Installed/实际比较 |
| 12 | D04、Q1–Q5 | 来源locator、历史显示名和证据权限在各投影的完整覆盖待接入验证 | 精确历史源引用；不可用明确标注，不从latest补名；未授权来源不泄漏 | 相应历史详情和追溯，不等价CMDB重构 |

所有GAP均不是自动更改冻结模型的理由。完成判据是对应真实消费成立；不是再次运行一遍全库一致性检查。项目数据补录清单另按§8生成，本轮不伪造项目覆盖率。

## 10. 后续集中验收矩阵

仅记录验收条件，本轮不执行SQL、代码生成或浏览器测试。

| AC | 场景/输入 | 应得到的结果 |
| --- | --- | --- |
| 01 | 同一正式Release/Revision贯穿五页 | CI/端点/成员相同；hash与范围不漂移；原计划不被观测覆盖 |
| 02 | 相同设备名、不同CI；改名后的历史Revision | 不混身份；历史值保持或明确不可用；不得补最新名 |
| 03 | Rack/Pod未知、角色缺失、项目没有端口 | 未定位/未分类/未登记分别表达；不是健康空白图 |
| 04 | 交换A/B；同束含不同事实层/介质；多Connection引用一Cable | 集合与身份保持；不兼容项分组；连接/线缆计数分开 |
| 05 | 选格/束→分页成员→BioFabric/清单→追踪→机柜 | 同一成员引用；可返回原筛选；权限/快照改变旧引用不可复用 |
| 06 | 无Cable的正式Connection；未解析来源的单端记录 | 不造Cable；异常来源不伪装正式双端关系；缺口可追溯 |
| 07 | 多候选端接、无patch-through、无FIB | 显式选择/设备边界停止/UNSUPPORTED，不自动BFS |
| 08 | 有型号但未绑定、绑定其他变体/Revision、模板无实际端口 | 不套规格；展示绑定/适用性缺口；expected不等于实物 |
| 09 | 合法半U、双面重复投影、无高度/深度、0U对象 | 占用并集准确；未知降级；不改Placement约束，不制造安装许可 |
| 10 | 只有PDU型号额定信息，无实际插口/供电/遥测 | 显示正确V/W/VA规格，缺供电路径/负载不画假图 |
| 11 | 规划与实际部分覆盖、MIG/别名代际不同、无身份配对 | 按资格比较；未观测不算缺失；不把别名当全局CI |
| 12 | 403/404/409、过期来源、查询失败、跨租户/部署请求 | 明确真实状态，无Mock/latest fallback；计数/证据不泄漏 |
| 13 | 版本/筛选变更时翻页、取消旧请求、恢复URL、导出 | 游标/缓存正确隔离；所有结果固定来源；partial导出不称全量 |
| 14 | 按T§9指定规模、明确测试机器/浏览器/数据分布 | 记录query/render/layout耗时、响应bytes、内存、可见/总量与交互；服务端聚合分页，不用小Mock声明生产SLO |

首次实现关系/身份映射时做针对性深入验证，之后依赖领域规则与关键路径回归；不因新增页面重验完整GPU模型。只有新的映射、更改规则或真实消费失败才扩大验证。

性能材料必须区分真实项目样本、明确标注的测试数据与视觉Mock；记录样本规模、稀疏度、缺端比例、机柜/角色分布、查询范围、冷/热运行、样本次数和分位数。禁止通过截图耗时或单次空库请求宣称P95达标；性能验收不要求先向项目导入几万根假线。

## 11. 实施与迭代顺序

1. 以本文字段编号与Q1–Q5收口消费契约；同步落实最小Release/固定Revision读取。先处理GAP01/02及确实影响当前路径的GAP03。
2. 先贯通已绑定机柜型号/几何/额定电力，再接设备/端口/落位/线缆/证据；沿表标记E/P/G/F和项目数据状态。只补真实消费失败，不扩展完整Fabric/Provision产品。
3. 五个工作区接真实数据；未知或不支持能力按表降级，不能靠Mock填满生产页面。集中执行AC清单和规模测量。
4. 只宣称Topology自身通过的能力可用；不宣称Kickoff全流程完成。
5. 再以 `docs/test.xlsx` 验证通用识别→审核候选→绑定型号/复用预期结构→计算差额→受控写入CMDB→固定发布→五视图真实消费。识别不按单一XLSX格式重写。

迭代规则：保留ID，不删除旧问题掩盖差异。每次仅更新受影响字段行/GAP/AC及下表；如wire新增或语义变更，链接对应OpenAPI版本/提交。schema定义、handler实现、项目有数据、浏览器通过四件事分别记录。未来不再另起第二份Topology数据基准。

| 版本 | 范围/变更 | 是否改冻结CMDB | 验收状态 |
| --- | --- | --- | --- |
| v1.0 · 2026-11-11 | 五页字段映射、五类查询、最小交付链、12项缺口、补录模板、14项验收与迭代规则 | 否；仅文档 | 文档与现有schema名称/引用核对；无业务运行验收 |

## 12. 当前状态说明

已交付的是**可用于后续开发的数据需求基准**，不是“完整消费API已实现”。五视图视觉样例、准备Revision读取与此前测试记录见附录；正式投影、交付链、实际来源覆盖仍按GAP台账推进。

2026-11-11 后续实施进展：`contracts/openapi/topology.yaml` 已定义五个只读 operation，Go handler 位于 `services/api/internal/cmdb/topology_query.go`，通过 CMDB 所有者读取其固定成员。已生成根 OpenAPI/TypeScript/Go 类型。**这是一版可调用的准备查询基础，不是本文 Q1–Q5 全部要求已完成，也不将 GAP01/02 关闭。**

| operation | 当前真实实现 | 仍未完成/边界 |
| --- | --- | --- |
| `topologyGetSubgraph` | 固定资产版本、所选事实层落位、绑定型号 Revision/规格/模板、预期 GPU 数；有界分页、搜索/类型/未落位筛选 | 层级、跨组束边、工程归属与完整网络角色投影未完成；不能将资产节点页宣称完整子图 |
| `topologyGetMatrix` | server_switch/leaf_spine/rack_leaf/port_pair 非零单元格，A/B 方向归一、介质分组、精确成员 selector、排除计数 | 独立行列窗口和无连接轴未完成；角色未登记的连接计入排除，不推断 leaf/spine |
| `topologyGetConnections` | 固定端接及原始 TP/解析物理端口、两端资产、可空 Cable、原始 provenance、成员/设备/端口筛选与游标 | 来源 locator 解析及上游未捕获对象不补造；半端待审核记录仍待独立来源 |
| `topologyTrace` | 从任一端物理端口读取捕获的连接，候选选择、端点边界、缺端/无记录状态；逻辑模式明确 UNSUPPORTED | 没有 patch-through/转发表依据时不延伸路径 |
| `topologyGetRack` | 固定机柜型号及规格、设备分页、整个 Revision 落位 U 区间并集；未知几何不默认52U | 预期供电型号依赖展开、实际供电关系和完整五工作区 Adapter 未完成 |

- 版本/权限：每次检查 CMDB 当前可见性与 `topology.read`，拒绝 scope 不匹配；游标绑定主体/租户/版本/过滤条件/limit。无 Release 为 `preparation`；请求 Release 而发布读取服务未装配时明确 503，不回退 latest，也不返回 Planning 成功。
- **GAP02仍开放**：仅建立 Release 所有者校验接入边界，尚未实现 Kickoff 正式发布/读取和真实 ConsumerReceipt。不得把回调接口当作最小发布链已完成。该链仍是下一步与查询收口同步前置的工作，不延期到所有补录页面完成后。
- 定向验收：隔离 PostgreSQL 库验证矩阵→成员→反向物理追踪、历史端口名称稳定、跨租户拒绝、成员/分页范围不匹配、缺 Release 服务拒绝、52U型号读取、全柜占用和一项设备分页。测试库执行结束已删除；没有扫描或修改用户项目数据。
- 尚未验收：生产规模 SLO、完整真实五视图/浏览器、正式 Release。前端当前仍保持明确标识的 Mock 画布和原有准备事实读取，不把本次后端进展冒充页面接入完成。下一步先完成发布读取和所需聚合/轴语义，再接已有专业画布；项目缺数进入 P5 清单。
- 无 CMDB canonical/schema/migration 改动；只增加消费投影契约与实现。新增测试仅覆盖本次读取路径，不重验 GPU 整体模型。

### 12.1 五工作区真实接入（2026-11-11，本次更新）

现有 `/topology` 与五个子路由默认进入真实模式，`LiveWorkspace.tsx` 使用生成客户端/TanStack Query 读取同一固定 Revision。原样例保留在源码中，不再作为生产路由的数据回退。本节取代上文“前端仍为Mock”的当前状态描述；上文后端尚缺能力仍有效。

- 全局：按真实机柜落位聚合，未定位单独保留；目录/搜索/选择读取稳定资产身份，不构造 Pod。网络：已登记角色列与未分类设备分开，使用真实端接分束、介质与事实层分开，兼容现有精确成员/双端对照。
- 布线：服务端矩阵总计/排除计数、精确成员查询；已载入结果支持24行/16列窗口和继续载入；BioFabric/编号端口/清单继续复用现有专业组件。独立登记端口通过固定Revision engineering页加载，不限于已连线端口。
- 追踪：用户明确选择连接，调用真实物理追踪API；保留原始TP与物理端口语义、不自动挑第一条连接、不穿越交换机。没有Cable CI仍按真实Connection渲染和下钻，不能制造Cable身份。
- 机柜：独立详情查询加载真实型号规格、几何、完整占用U并集、分页落位；无几何显示不可绘制，绝不默认52U。型号额定参数与观测分离；局部展示草稿以Revision隔离，不写事实。
- 数据来源入口支持读取明确Revision/Release，或显式调用既有CMDB捕获接口固定当前项目事实（需`cmdb.assets.update`）。无Release明确标“工程准备”，不冒充正式Planning；Fabric/Provision未交付不可切换成已完成阶段。
- “导出补录需求”输出当前Revision/context、载入覆盖和partial、稳定asset_id/connection_id、型号/落位/角色/几何缺数及来源证据；这是P5开发输入材料，不是正式Release或可直接写CMDB的命令。部分页不会标成整个项目完整。

**当前环境实际数据（只读查询）**：开发库 `keel_dev` 资产实例0；项目 `123` 的项目资产关联0。不能据此说CMDB缺这些字段，也不创建虚构业务资产。当前用户项目应看到空态，先由Kickoff识别/型号复用/关联和补录产生事实。型号目录与资产实例是不同对象，不能拿预置型号自动填满Topology。

**P5衔接范围**：以本节导出和§4字段编号作为差额输入；先处理项目成员集、型号Revision绑定、实例端口、落位和真实端接证据。位置层级/Fabric归属、正式Release读取发布及消费者回执仍是明确开发依赖；不将它们混入“项目缺数”或假称已经完成。完整独立矩阵轴、生产规模SLO、未来实施观测比较依旧未验收。

**验收**：现有5174五个真实视图+8082后端已生效。TypeScript及Vite构建通过；目标lint无错误（既有TanStack Compiler warning保留）。一次集中浏览器闭环使用隔离数据库中明确标为QA的三资产/两端口/一端接，经真实API验证五视图、精确矩阵下钻、物理追踪、未知几何降级、补录需求下载和390px无整页溢出；没有Mock网络响应，隔离库已删除。夹具创建最初使用过期If-Match被412拒绝，修正夹具读取当前revision后通过，没有修改领域规则。未重验GPU整体模型或宣称生产规模性能通过。

## 附录：此前展示实施记录（历史，不替代本文v1.0基准）

以下保留原记录用于追溯。其中Mock数量、测试结果、当时API状态与后续顺序只代表记录时点；当前范围、实施顺序和契约状态以本文§1–12及用户最新指令为准。

原记录标题：Topology 五工作区：数据需求、生命周期与当前交付

2026-11-11。实施记录，不是第二份全局 UI 规范或新 CMDB 架构。

### 1. 用户最新决定与边界

先实现五个工作区的专业表达和交互，验证 CMDB 数据能力，再接 Kickoff 通用识别及差额补录。允许隔离、明确标注的 Mock 支撑展示设计，禁止将其当作项目事实。当前模块只读；布局、束线、矩阵排序、相机和本地草稿都不能写 CMDB。Topology 提供后续独立 Acceptance 所需证据，不审批或判定工程验收。

权威：10-topology 的 TOPOLOGY-FIVE-WORKSPACES、IMPLEMENTATION-PLAN，以及新提供的 topology.md、rack-visualization.md 中适用的产品交互要求；全局令牌/组件服从 Global Design System 和 Component Stack。历史原型中的旧数据库、旧 API、既有上线声明、旧紫色令牌与历史样本数量不移植。

### 2. 生命周期来自工程交付，不是任意选择的 UI 模式

| 工程交付 | Topology 如何形成/丰富 | 必须固定的来源 | 尚未交付时 |
|---|---|---|---|
| Kickoff 已审核、发布基础工程信息 | Planning 基线：planned/expected、审核后的连接；型号预期结构独立于实物 | Kickoff Release、CMDB Revision、asset_set_hash、source_snapshot_hash、schema_version | 不伪造已发布状态；Mock 只称“样例” |
| Fabric 实施并回写合格观测 | Network Implementation：网络设备、接口、配置引用、现场连接观测；保留原规划 | 原 Kickoff 基线、Fabric 实施 Revision、对应 CMDB Revision、观测时间/证据 | 等待 Fabric 交付；不把规划端接改标 observed |
| Provision 实施并回写发现结果 | Installed：服务器/Tray、实际组件/NIC/GPU、软件、发现结果；保留网络实施与规划证据 | Provision Revision、关联网络实施来源、CMDB Revision、原 Kickoff 基线 | 等待 Provision 交付；不把预期 GPU 数量当实际 GPU |

生产接入时以服务端验证过的交付来源形成快照，不能让用户通过一个 stage 下拉框生成新阶段。部分设备完成时明确范围和覆盖率，不把整个项目升级成“已完成”。回看历史是选择已有合格版本，不是选择未来生命周期。

同一交互必须绑定 snapshot_id/revision fingerprint；长时间查询、分页、成员、追踪和详情不得混用 latest。关系保留 valid_from/valid_to、recorded_from/recorded_to，观测保留 observed_at/freshness。新观测不能覆写规划或历史关系。过期提示和新快照分开；旧快照可复现，但读取仍重新授权。

### 3. 五工作区的任务—数据—补录对应

| 工作区/用户任务 | CMDB 已定义的来源与字段 | 必需的查询投影 | 缺项后的行为/补录来源 |
|---|---|---|---|
| Global：定位 Pod→Rack→设备，展开局部连接 | CmdbRackHierarchyNode(ci_id,parent_ci_id,level,name,fact_state)、CmdbAsset(asset_id,display_name,asset_type,model_revision_id)、CmdbPlacement | 授权层级聚合、稳定排序、可展开有界子图、Rack×Leaf 精确成员、未定位设备集 | 位置不明进入 Unplaced；补 CMDB 层级/落位，不从名称猜 Pod |
| Network：理解角色和分组互联 | CmdbAsset.device_role；ports/termination_points/connections；源事实中的明确 Fabric/技术/用途关系 | 同 Fabric、事实层、技术/介质、端点分组的 bundles；member_query_ref、exact connection/cable IDs | 角色/Fabric 归属缺失时待确认，不按 leaf/spine 名称猜；需明确消费 DTO 的 Fabric 成员映射，不能沿用 Mock 常量 |
| Cabling：矩阵、BioFabric、Port Panel、Inventory | CmdbPort(port_id,owner_asset_id,name,port_kind,supported_speed_bps)、CmdbTopologyTerminationPoint(termination_point_ci_id,port_ci_id/interface_ci_id)、CmdbCable、CmdbConnection | 二部矩阵和精确成员分页；included/excluded/total；不完整端接独立投影 | 缺端点保留记录但不画完整边；端口模板提供预期结构，不能提供实际接线；未记录不等于空闲 |
| Trace：从端口查看证据能证明的路径 | typed TerminationPoint→Connection→peer，Cable ID、来源、verification、valid/recorded times；显式 patch-through 关系 | 物理段、断点、alternatives、停止原因、证据；起始设备其他连接独立展示 | 无内部贯通关系在设备端口停止；无 VRF/地址族/方向/窗口 FIB，逻辑追踪 UNSUPPORTED；不是普通 BFS |
| Rack：整体范围→空间/双面/剖面→端口与证据 | Rack hierarchy；CmdbPlacement(u_start,u_height,mounting_face)；CmdbRackGeometryResponse(rack_height_u,usable_depth_mm,mounting_width_inches)；CmdbModelSpecification(u_height,width_mm,height_mm,depth_mm)；组件、预期结构及端接 | 同一几何模型派生 Gallery/空间/双面/剖面；U 并集、未知几何、端口映射、柜外端点导航 | 型号已知尺寸直接复用。未知面/深度不补默认值；缺型号面板仅编号示意。供电/遥测无合格数据不展示仪表 |

设备名用于显示/搜索，不能成为身份；资产、型号、端口和线缆最终都使用 CMDB 稳定标识。当前 Mock 的 a/b 是已解析的端口引用，**不是生产 Connection wire DTO**；生产 Adapter 必须通过 typed TerminationPoint 解析 port/interface，不能把 endpoint UUID 一律当 port_id。

### 4. 字段分类和具体契约接入缺口

1. **已有契约直接复用**：资产/型号/规格、机柜 Geometry、空间层级、端口/接口/TP、Placement、Cable/Connection、Expected Component/physical Component/Realization、provenance、关系双时态。前端 model.ts 通过 generated components Pick 复用已有字段。
2. **已有实体但仍需消费投影**：资产集与层级/几何固定版本读取；跨页精确聚合成员；束的 Fabric/技术/介质/fact 分组；capability/freshness/coverage；部分端接查询。它们属于 Topology 只读查询，不新增资产事实库。
3. **明确需要核实/补齐的字段契约**：当前 CmdbPlacement.mounting_face 只有 front/rear/both，unknown 不能伪装 front；缺失位置应保留缺口，不能伪造正式 Placement。型号 depth_mm 已有，但 full_depth/安装偏移、精确面板素材及 port anchor、测绘 room XY/坐标系与证据不能用视图默认值补成事实；后续按具体功能必要性补契约。
4. **正式消费链尚未完成**：当前 topology.yaml 仍没有五类查询操作。发布固定 Revision、receipt、阶段快照和权限绑定必须实现后再接生产，不能把本轮本地数据接口当 HTTP 契约已完成。
5. **不可用能力有明确原因**：逻辑追踪缺 FIB；跨 patch panel 追踪缺显式贯通证据；实装对照缺配对快照与稳定身份映射；精确 3D/CAD、功率/健康/热力缺几何和实时观测。可选 3D 不能阻塞 2D 交付。

补录计算：所选功能和工程阶段要求 − 同范围同版本的 CMDB 已有事实 − 审核采纳的资料信息 − 已绑定型号 Revision 可提供的预期结构。冲突、歧义与版本不适用不能算已满足。汇总/样例/预期不能升级为 observed/verified。只要求当前功能真正需要的缺项，不对所有项目全局强制 SN/MAC/现场固件。

### 5. 页面实施契约

- 用户：当前登录用户查看明确隔离的展示预览；无项目数据读取、写入或外部 AI 调用。生产必须复用服务端 Tenant/Project/Deployment 授权和 topology 读取权限，Mock 不构成权限验收。
- 对象/数据：一份稳定 synthetic snapshot，8 柜、42 设备、81 连接（其中 1 条缺端）；同身份跨五视图联动。型号为明确 illustrative 配置，不声明 B300/SN5610 厂商实物规格。
- 操作：搜索/范围、精确成员下钻、对象证据、端口追踪、机柜定位、分页、URL 恢复、带 Mock 来源的 JSON 导出；机柜半 U 展示草稿保存在独立 localStorage，不提交 CMDB。
- 状态：正常、无匹配、缺端、未现场核验、未知深度、无转发证据；当前使用本地静态快照，不用假网络等待伪装 loading/error。生产 Adapter 的 loading/403/409/partial/cursor recovery 留在正式接口接入验收。
- 渲染：XYFlow 仅用于节点/边画布交互；矩阵用可访问表格，Inventory 用 TanStack Table + shadcn；BioFabric/轨迹/机柜是领域 SVG/布局，不另造图引擎。共享 CSS 令牌、Radix/shadcn、Lucide、i18next。
- 生命周期：公共进度条只说明工程交付来源和等待依赖，没有阶段切换控件；Mock 不构造 Fabric/Provision 已完成的状态。

### 6. 当前交付与后续验收边界

本轮交付五个工作区的隔离 Mock 展示与关键交互、数据需求记录、真实浏览器检查。不是生产 Topology API/权限/Release/性能全量验收，不宣称当前 CMDB 字段已支持所有高级能力。

后续顺序：补齐五类 OpenAPI 查询/生成客户端和固定版本 Adapter → 复用 CMDB 建立实际生产投影、生命周期交付快照/Receipt → 将同一组页面切换为真实数据并集中验收 → 回接 Kickoff 通用识别、型号复用、差额补录 → test.xlsx 真实全流程。不得为每个场景重写识别流程。

待继续实现的设计项：正式后端读取、授权分页/版本恢复、明确 patch-through 分支、生产来源详情链接、完整空间几何/前后端口素材、机柜高级选择性分解与可选 3D、条件实装对照、规模基准。没有借 Mock 宣称这些能力已实现。

### 7. 本轮定向验证

- 两项领域测试通过：42 设备/81 连接的稳定引用、缺端保留、精确成员；U 区间并集、重复占位不重复计数、半 U、越界排除。
- TypeScript 和 Vite production build 通过；Topology lazy chunk 约 234 kB（gzip 73 kB），原有应用主 chunk 大于 500 kB 提示保留。目标 ESLint 无错误；TanStack Table 的 React Compiler incompatible-library 提示保留，与项目既有表格一致。
- 已登录真实浏览器对五页及 Matrix→成员→证据→物理追踪、Logical UNSUPPORTED、BioFabric、编号端口、双面选择、半 U 草稿保存/恢复、英文、无匹配、1920/1440/1280/390 布线页面进行检查；无整页横向溢出、无 browser pageerror。浏览器验证使用临时测试用户，完成后清理其 session/role/user，不修改用户业务数据。
- 当前本地开发环境单次导航加截图耗时约 Global 2.24s / Network 1.37s / Cabling 1.11s / Trace 1.26s / Rack 0.81s；这包含截图开销且只有单次小样本，**不是生产首屏 SLO、P95 或数据库性能基准**。不以 Mock 证明 10k/50k 容量验收。
- 截图和执行结果保存在本机 `/tmp/keel-topology/`，页面部署在既有 5174 `/topology` 和五个子路由；无新端口、无 API/schema 变更。

#### 2026-11-11：机柜展示与电力配置补充

- 按更新后的 rack-visualization.md，只修改当前机柜视图：柜体/导轨/设备轮廓层次、独立正/背视、背视登记端口索引、选中设备聚焦/展示分解/侧板隐藏。共用原 U 坐标与资产身份，分解只位移图形并保留原位置轮廓，未知深度仍为虚线开放边界。
- 单柜下方新增“型号与供电配置”。机柜配置复用 CmdbModelSpecification 与 infrastructure 的 rack_height_u/mounting_width_inches/usable_depth_mm/static_load_kg；型号功率规格使用 specification.power_w。PDU/UPS 型号额定信息复用 phase_count/input_voltage_min_v/input_voltage_max_v/outlet_count/outlet_type/rated_power_va/output_power_w。每项保留型号 Revision；VA 与 W 分开，不推导实际功耗。
- 当前整页仍是 Mock，新增 52U/19in 和两组预期 PDU 配置也是明确标注的合成示例，不代表读取了用户实际 CMDB 型号，也不声明某个真实机柜具备这些参数。无项目机柜预算、实际供电连接、实时负载时显示未知，不用型号参数代替项目配置或观测。不因无监控而隐藏静态额定配置。
- 后续接入：机柜资产→已绑定型号 Revision→静态规格；预期 PDU→对应已发布型号；实际 PDU/电源模块→CMDB 组件/关系→供电连接；实时负载另接带时间/单位/范围的合格观测。当前生成契约未提供完整 PowerConnection 消费 DTO，生产接入时补齐该明确缺口，不在前端猜接线、回路或 A/B 冗余。
- TS 检查及目标 lint；机柜定向浏览器验证聚焦、分解、隐藏侧板、背视端口到证据、供电配置和 390px 无整页横向溢出。未重新扫描或回归其他工作区，未改 API/数据库。

#### 2026-11-11：GPU 实施信息展示收口与真实读取起步

本轮只优化信息表达/检索/聚合，保留 42 设备、81 连接的原样例规模；没有以扩大 Mock 数量代替规模验收。

| 工程任务 | 当前界面行为 | 后续真实数据边界 |
| --- | --- | --- |
| 从项目定位 Pod/机柜/设备 | 全局保持位置层级；目录每页 12 项，全部可翻页；支持精确身份检索，歧义搜索不自动选第一个 | 位置与 Fabric 归属分开；未上架不猜 Pod；后端授权范围分页 |
| 理解网络结构和失效隔离 | Fabric 过滤；A/B 对调不改变聚合成员；零记录不画假边；跨 Fabric/事实层/介质分开边束 | Rail、Plane、故障域来自明确事实，多线不等于冗余；边粗不等于带宽 |
| 万级端接中定位施工对象 | 默认 Rack × Leaf，下钻精确线缆；Server × Leaf、Leaf × Spine 可切换；矩阵每窗口最多 24 行 × 16 列，行列独立翻页；索引一次建立，避免逐格扫描全部连接 | 正式查询需服务端聚合+游标；当前本地窗口仅对 Mock，不宣称生产规模达标 |
| 管理缺端和计数口径 | 所有视图保留缺端入口；分别统计 unique Connection、Cable 和被引用 Port；端接表分开展示事实状态与验证状态 | Breakout/LAG/连接/线缆不可互换计数；无记录不表示空闲；后续部分结果须带 coverage |
| 现场追线与定位机柜 | 端接双端附机柜/U；机柜有自身端接清单；物理追踪明确独立支路不是下一跳，介质使用记录值 | 显式 patch-through 才可延伸；逻辑转发仍需 FIB；不能用邻接图推导影响范围 |
| 检查空间、预期硬件和配电 | 型号额定值、规划 U 占用、实际观测分开；预期 GPU 数量缺失时显示未知；本地草稿不写事实 | 空余 U 不保证深度/承重/供电/散热满足；PDU/UPS/PowerConnection 真实契约与额定参数分开 |
| 检查 RoCE 工程证据 | 网络/追踪页可展开证据边界；明确未接入的 QoS、Rail、Provision 证据，不显示虚假健康度 | Fabric 的端口 Trust、DSCP/PCP→Priority→TC/Queue、PFC、ECN/CNP、ETS/Buffer 配置与实际观测分层；Provision 的 NIC/HCA/GPU/PCIe/NUMA/软件版本按身份追溯；时序指标不存为 CMDB 静态事实 |

RoCE 信息分类核对 [NVIDIA Cumulus Linux RoCE 文档](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux/Layer-1-and-Switch-Ports/Quality-of-Service/RDMA-over-Converged-Ethernet-RoCE/)。其配置区分 trust/mapping、TC、PFC、ECN 与调度/缓冲区，且硬件和配置模式有差异。因此这里不硬编码某个优先级/队列为所有项目的“无损标准”，不由连线完整推导 RoCE 就绪，也不提前开发 Fabric 配置功能。

下一步已开始：数据依据面板可在当前工程上下文中读取已有固定 CMDB Revision，复用已生成客户端和既有 GET revision / assets / engineering 契约；资产、端口、端接按需每页 25 条，显示 valid_at、known_at、snapshot_hash。查询缓存包含用户、租户、项目、部署、上下文版本、Revision、section、cursor；请求支持取消，不自动遍历全量、不回退 latest。错误保持真实错误，空类别不推断现场不存在。该入口是**工程准备读取**，不是 Release 执行消费；真实事实与样例画布不混合。

尚未完成：五类 Topology 服务端投影 DTO/分页聚合、生产画布 Adapter、Release/ConsumerReceipt、后续实际观测对照和规模 SLO；`contracts/openapi/topology.yaml` 仍是空路径预留。本轮没有修改 API/schema 或 CMDB事实规则，不能据此宣称正式 Topology 后端已完成。正式消费者接入依次推进这些已记录事项，不再反复重审 GPU 身份模型。

本轮验证：3项领域用例及五视图定向浏览器交互通过；TS/Vite build通过，Topology lazy chunk约251.54kB/gzip77.76kB。固定版本入口在独立临时数据库/当前Go服务上验证了manifest/hash、资产/端口/端接空页和404不回退；没有以空页读取冒充非空生产投影/规模性能验收。临时库、服务、测试登录状态均已清理。保留既有TanStack Compiler warning和主chunk体积提示。

## 2026-11-12 — Planning consumption completeness and read projection

- Cursor pages are transport units, not graph scope. The live workspace automatically continues node/connection cursors for the same pinned Revision; rack details, port inventory and matrix cells also continue automatically. Do not render missing-location conclusions from an incomplete node stream. Member tables can still paginate their visible rows.
- Preserve intra-group connections as selectable bundles, including same-rack connections. A connection cannot disappear solely because its endpoint devices share a presentation group. Initial fit must include the rendered graph extent.
- `detail=summary` is an additive Topology read projection: stable identities, typed model specifications and engineering facts remain; source details/template collections and additional evidence are deferred. `details_deferred`/context `detail_level` declare this. Selecting an object retrieves `detail=full` at the same Revision; connections support exact `connection_id`. Default remains full. No frozen CMDB schema or fact mutation.
- Planning facts can render before Fabric/Provision delivery. Unpublished pinned data is labelled planning with fixed version; it does not claim a published Release or actual implementation.
- Current implementation assembles the summary scope client-side with sequential cursor requests per stream. This fixes current scope completeness; it is not a claim that arbitrary large projects have server-side aggregate graph queries or have passed large-scale performance acceptance.

## 13. 五视图 × 三生命周期实施契约 v1.1（2026-11-12）

本节是用户本次授权的实施基线，配套 `contracts/openapi/topology.yaml` 1.1.0；扩展既有消费投影，不修改冻结 CMDB 核心模型。本节覆盖上文历史实施记录中的前端全量拉取、以资产页冒充子图、画组内自环和固定 Mock 分组做法。`11f90df` 是视觉/交互基准，不是工程结构或数据分布规范。历史完成声明不代表本节已经验收，须按下表逐项以实现证据收口。

### 13.1 统一来源、阶段与缺口

- 五视图和所有下钻使用同一项目/部署、`cmdb_revision_id`、`valid_at/known_at`、适用 Release。页面进入时由已有项目准备结果/已发布来源解析确切版本；不要求用户手填版本，不在每个请求读取 latest。用户明确刷新来源才切换版本。
- `stage=planning|network_implementation|installed` 表示工程生命周期，不等同 `fact_state`。规划以已确认入库的 planned 事实和独立 expected 型号结构绘制。无正式 Release 可以绘制并标明未发布；`delivery_state=preparation` 只是发布资格，不能成为空图或补录门禁。
- Network Implementation 引用原规划及 Fabric 合格实施来源；Installed 加上 Provision 合格发现来源。Context `stage_availability` 与 `sources` 必须由服务器解析真实生产者证据，不能仅凭客户端stage或CMDB存在observed字段宣布阶段交付。当前没有对应生产者交付时明确 unavailable，保留规划可用。部分交付仅覆盖实际有证据对象，不能复制规划当实际，也不能把未观测判成缺失设备。未来生产者wire由其既有模块契约提供，Topology本次不新造发布协议。
- `TopologyRequirementGap` 统一引用本文G/N/C/L/R/H/D需求ID、对象、字段、影响功能、数量与可读原因；`data_missing`才考虑补录，`source_conflict`去审核，`projection_unavailable`属于开发，`producer_pending`等待后续交付，`optional_enrichment`只提示增强。缺Pod不等于缺Rack；未加载不等于未登记；无精确深度不阻挡合法U位展示。
- 来源优先：同Revision已确认实例事实 > 同来源已审核输入 > 明确绑定型号提供的预期/额定值。型号只补相应可复用空项，不覆盖实例高度、端接、角色和位置，不生成SN/真实接线。

### 13.2 字段映射与表现职责

| 投影字段/对象 | CMDB来源 | 视图使用/计算 |
| --- | --- | --- |
| `TopologyGroup.ci_id/label/kind/parent_group_id` | G01真实层级、Asset稳定ID和历史名称、G02固定Placement | 真实层级优先；无Pod可直接显示已知机柜层，不能造两Pod。`group_id`是稳定展示标识，不是新增CI；项目容器不是物理位置事实 |
| `TopologyGroup.role` | Asset显式device_role与asset_type，适用的已审核network_role | 角色列为显示分类，保留原始角色；server类不能因原文不是compute漏掉；角色未知独立可查，不从名称推断 |
| `TopologyNetworkScope` | 已有明确network/plane/purpose事实与固定来源引用 | 只显示可追溯的已知归属；用途分组不冒充Fabric身份；没有确定来源保留unclassified。规范缺映射与项目缺事实分开，不把OOB和计算网当同一已确认平面 |
| `TopologyBundle` | C01–C04端点→owner→真实位置/角色组 | 同范围、版本、事实层、网络、介质/技术、端点组聚合；`internal`表示组内成员，用局部矩阵/清单而非主图自环；交叉处不形成节点 |
| `TopologyAxisWindow` / `TopologyMatrixCell` | 同Revision登记资产/端口集合及完整连接集合 | 行列轴独立游标，包含已登记但无连接对象；不是仅从非零cells推轴。窗口内返回全部非零类别，未加载轴不同于0记录 |
| `TopologyConnectionMember.location_a/location_b` | 同Revision的端点owner、Placement、Rack历史名称 | 双端摘要服务Bipartite、BioFabric、Inventory、Trace与跨柜定位；null是来源确实无值，不是当前资产页未包含 |
| `TopologyRackSummary` / placement_preview | Rack Asset、绑定型号Revision、完整固定Placement集、expected组件 | 全柜统计在分页前算；预览只有轻量U几何，不含全柜证据/端口；预期GPU数量单列，不叫已安装GPU |
| Rack details / free_u_intervals | R01–R06的型号规格、有效U区间并集 | Gallery/Spatial/Dual/Section共用U模型，半U保留；区间[start_u,end_u)，U1起点1。未知深度使用开放示意；额定电力与实际负载分开 |
| Trace items / reason | 明确TP、Port、Connection、Cable和来源 | 端口—连接/线缆—端口，不通过交换机推断连续性；无Cable仍保留Connection；多候选显式选择 |

已有真实项目仅作为数据分布参考，不作为硬编码：`test-b300` Revision `275c9e44-b611-4640-95f0-8347b63e1a98`，64服务器、30交换机、20机柜、94已落位设备、1120完整连接；所有引用机柜存在且有柜高，连接有双端设备与线缆规格记录。16个服务器柜没有Leaf，4个网络柜各有5个登记Leaf（其中包含管理网用途设备）；这正是必须按端接而不是同柜关系布局的验收输入。当前consumer返回服务器角色原文`GPU compute server`，不能只匹配`compute`。这些数字不证明全部高级电力、几何、网络归属已齐备。

### 13.3 Q1–Q5 执行语义

**Q1 `/topology/subgraph`**
- 全局画布必须按 `topology.md` §4.1 使用位置容器内的常驻 Rack×Leaf 矩阵、机柜索引和服务器标记；机柜卡片连线图不符合该要求，缩小卡片也不构成交付。已知位置层级以 `location_level`（沿用 Canonical 的 site/datacenter/region/pod/room/row/rack）和父引用区分；缺少 Pod 时进入明确的未分组容器，机柜仍是机柜。
- `view=fabric&group_by=role`在后端先聚合交换角色，服务器仍按真实机柜组成 `hosts:<rack_id>`；未知角色单独聚合。展开指定角色时其它角色保持聚合。默认`group_by=device`兼容原查询。`relationship=all|leaf_spine|server_leaf`在计数前限定关系集合；仅明确角色端接可作为上联，不将所有机柜之间的连接统称上联。role_group没有物理CI，所有束仍有精确成员引用。
- `view=assets`保留现有对象详情/目录分页；`hierarchy`提供Cluster Map；`fabric`提供Fabric Flow；`racks`提供Gallery。不是四种事实库。
- hierarchy/fabric响应必须有`groups/boundary_groups/bundles/connection_coverage/bundle_has_more/bundle_next_cursor`，即使为空。返回束的两端必须在groups或boundary_groups解析；不能让前端回头扫全资产补端点。
- 完整范围先聚合，再分页显示组/束；`group_id`展开返回的组；`bundle_cursor`独立控制束窗口。图元预算≤200节点/500束；如果跨页，仍给完整范围计数及可查询成员，不宣称已画全部。组内连接留局部矩阵/成员，不用自环淹没主图。
- racks返回`rack_summaries`；Gallery只拉可见机柜轻量摘要；`placement_preview/preview_partial`声明缩略落位覆盖。点选单柜读Q5，不加载整个项目端口。

**Q2 `/topology/matrix`**
- `axes=server_leaf`专用于服务器到明确 Leaf 的局部矩阵，不用 server_switch 冒充。矩阵 `excluded_member_query_ref` 指向同范围、版本和axes下的精确补集，包含缺端及不适用的端点类别；该集合独立分页、计数等于coverage.excluded，不含仅在行列当前窗口之外的合法成员。
- `row_limit/column_limit`或任一轴cursor进入轴窗口模式；默认24×16。兼容旧cell游标但正式页面用轴窗口。
- `rows/columns/window_complete`必回；当前矩形所有cells不受旧limit截断；全范围coverage与可见窗口计数分开。独立轴分页，0连接对象可见；A/B互换保持集合。
- 范围矩阵的轴包含本范围登记对象及当前真实连接的边界端点。例如服务器柜没有Leaf，也必须显示其柜外Leaf列；不能只从柜内资产选列而画成空矩阵。边界只来自该范围matrix_members，不加载无关项目端点，计数母集合不变。成员下钻携带签发时同一root/scope，不因选择动作更换范围。
- 每cell可按事实/网络/介质技术分类，`connection_count`与distinct`cable_count`分别统计。没有cell仅表示该完整矩形中没有记录，非空闲/断线证明。

**Q3 `/topology/connections`**
- 束、矩阵、对象的`member_query_ref`是服务器签发/绑定的可复算选择条件，不是浏览器传一批IDs自称成员。绑定主体授权范围、project/deployment、Revision、stage/fact、筛选/排序；服务器检查selector类型/字段并重新授权，不能回退全量集合。
- refs可由明确条件验证或现有签名机制保护；不为此引入新存储。分页每页≤200，精确成员总数与上级统计一致。无Cable不造CI；Connection作为关系选择主键，Cable保持独立可空身份。
- BioFabric按成员页展开≤24列；Bipartite按≤12条；展开束≤24条；Inventory保留当前轴外的连接入口。分页只是明细展示，不是事实缺失。

**Q4 `/topology/trace`**
- 明确起点和必要候选，返回同版本有序items和停止原因。规划物理段不依赖Fabric/Provision，不将未核验当不可绘图。多跳仅明确patch-through，逻辑FIB未具备只影响逻辑查询。

**Q5 `/topology/racks/{rack_id}/detail`**
- summary、占用U、free_u_intervals必须先按整柜集合计算，再给设备页；精确立面按单柜逐页取得所需落位，不能把一页设备当整柜。
- 同柜端接与跨柜对端通过Q3；端口索引从已登记实例读取，未连接端口仍可列出。型号expected端口模板不是已实现物理端口，不生成实际映射。
- 额定电力存在就显示；无PDU实例/PowerConnection不画实际供电图。布局草稿按项目/Revision/rack隔离，保存不写CMDB。
- `view=components|expected_components|slots|realizations&asset_id=<柜内设备CI>`按需读取该设备的组成/映射。默认`view=placements`保持兼容；映射模式`devices=[]`，`mapping.section`指定唯一返回的typed数组，外层coverage/游标用于该集合。组件后代依据同Revision已捕获父子关系递归，不依据名称或当前状态。分别复用`CmdbHardwareComponent`、`CmdbComponentExpectationStatus`、`CmdbPhysicalSlot`、`CmdbComponentRealization`，不把预期组件当实物，不要求前端读取整个项目再筛选。

**计数与性能共识**：`TopologyCoverage.unit`声明口径；在同一互斥分类母集合中total=included+excluded；visible是当前窗口实际代表的成员数，不是图元数量。distinct Cable数不能替代Connection数。先窄标量过滤/聚合，再展开当前对象证据，复用现有SQL索引与固定成员引用；不下载全项目连接到浏览器再分组，不用截前50条换取性能。

### 13.4 实施验收（不得以编译/无控制台错误代替）

**开发完整度与项目数据完整度分开验收。** 五视图能力以 `10-topology` 的完整设计要求为边界，不以当前项目已经录入的字段、角色、层级或数量为边界。现有项目是接入样本，不是功能裁剪依据；有契约但当前没有值的功能仍须实现其适配、展示和交互。缺少生产者实际交付不允许伪造实际事实，但不能省略相应来源和视图支持。不得将尚未实现的查询/投影/交互写成客户补录任务。

后续补录记录沿用本文需求编号，逐项注明：所需字段与稳定对象引用、来源契约、影响视图/具体能力、当前缺的是事实还是实现、可复用型号信息、补齐后预期表现。该记录服务补录开发，不开展与当前展示实现无关的 CMDB 数据审计，也不要求数据先全部补齐才继续 Topology 开发。

| 编号 | 输入/动作 | 可执行断言 |
| --- | --- | --- |
| V1 | 固定真实Revision请求hierarchy/fabric，改变limit/翻页 | full-scope connection total不变；所有返回bundle端点可解析；同一成员在同一分类内不重不漏；窗口之外有游标/明确计数 |
| V2 | A/B颠倒、跨柜、多Leaf、组内连接 | 分组成员集合不变；无同柜假连线；组内成员仍可局部矩阵/清单查到，不被丢弃或默认改画自环 |
| V3 | Q2返回一个轴窗口并点击cell | 窗口包含合法零连接轴；Q3全部页ID集合数等于cell connection_count，distinct cable数等于cable_count；换窗口不改总量 |
| V4 | 同一成员进入BioFabric→证据→Trace→Rack | Connection/TP/Port/asset/rack IDs和Revision全程一致；跨柜定位正确；不按名字重新关联 |
| V5 | 当前真实数据94落位/20柜/1120连接 | 不产生“前端未加载=位置未登记”；角色原文不漏服务器；未分类网络不被自动标为RoCE/OOB/Fabric |
| V6 | 单柜设备limit=1与完整单柜 | occupied_u/summary/free intervals一致；半U和双面不重复；型号尺寸不足只影响对应精度；Gallery与Dual同设备U一致 |
| V7 | planning无Release、后续阶段未交付 | 规划正常绘图并明确未发布；未来阶段不伪造，不能阻断规划；不额外要求SN/型号/Pod满足全部功能 |
| V8 | 项目/范围/版本切换、返回、选择高亮 | 无旧响应覆盖；无全项目cursor drain；布局选择不乱跳；身份、权限、来源不漂移 |
| V9 | 不可用投影、后续producer、可选精度、真实缺值 | 只有适用真实缺值进入P5；按需求ID去重和批量处理；已确认实例值不被型号默认覆盖 |
| V10 | 浏览器打开五视图总览和选中态 | 保持11f90df视觉语法：ClusterMap/FabricFlow/Matrix/Metro/Gallery-Dual-Spatial；没有把它们替换成普通图/列表；关键文字可读，关联点击正确 |

阶段交付通过上面实际断言后记录代码commit、真实范围、浏览器结果与性能；超大规模SLO必须另有测量，不能由当前样本或Mock外推。本次root负责契约和审查，GPT-6.1 Sol负责实现与聚焦联调；wire变更由root统一更新本文件及现有OpenAPI，禁止前后端自行另造字段。

补充端口面板查询：Q3 `view=ports&asset_id=<设备CI>` 返回同版本该设备登记端口 `ports`（包含未连接端口），`items=[]`，共用游标及`coverage.unit=port`。必须明确设备范围，不能前端扫描全项目ports后筛选。`view=connections`默认行为不变。新增枚举显式命名避免生成Go常量污染既有Readiness枚举。

契约校验：`scripts/check-topology-contract.py` 验证聚合响应的条件必需字段、矩阵窗口成对字段和缺口类别；它只验证wire结构，V1–V10领域/浏览器验收仍须由实际服务证明。

### 13.5 数据来源边界与开发责任（不能作为功能裁剪理由）

| 需求 | 当前准确边界 | 后续动作归属 |
| --- | --- | --- |
| G01真实DC/Region/Pod/Rack层级 | Canonical已有`CmdbRackHierarchyNode`，但固定Revision缺少对应层级捕获来源；当前真实Rack/Placement不等于完整上层层级 | 记录为固定来源实现缺口，不让客户重复填写已有信息；前端按契约支持location/parent_group_id与逐级展开，不硬编码仅Rack |
| R05/H01–H03组成与映射 | 固定Revision已有组件、预期、槽位、realization事实；此前五视图缺按设备读取 | 本次补Q5按设备分页投影与Mapping展示；不是客户数据补录任务 |
| R06型号几何与额定配电 | 固定型号Revision已有规格、infrastructure字段 | 本次完整展示；实例已有值优先，缺失规格按型号Revision记入后续补录材料，不能把VA当W或额定当实测 |
| R07实际供电连接 | 尚无已冻结PowerConnection消费DTO/完整来源，网络Connection不可代替 | 保留明确来源能力缺口；不能要求用户填一个尚不存在的输入能力，也不能伪造供电图。型号配电展示不受影响 |

以上记录不是本项目数据审计结果；实现完成情况应附实际交付证据，不能由接口定义或空状态替代。未来符合契约的数据进入后，应直接驱动对应视图，而非为每一种新项目重新编写画图逻辑。

## 14. 两工作区展示整改与后续缺项（2026-11-12）

本节更新既有消费基准，不建立第二套产品规范。本次仅整改 Global / Network，保留五工作区、三生命周期、固定 Revision 和 CMDB 权威边界。用户最新指令：缺项记录供后续开发，继续实现现有正式契约可支持的展示；不得把开发缺口变成项目入库门禁或要求客户手填。

### 14.1 当前设计来源与版本核对

- 当前设计包 MANIFEST 声明 V2.1.8；10-topology 只有 IMPLEMENTATION-PLAN.md、TOPOLOGY-FIVE-WORKSPACES.md、topology.md、rack-visualization.md，无目录 README/MANIFEST，也未找到名为 topology(1).md 的文件。不得宣称已读取不存在的文件或认定两个文件逐字相同。
- topology.md 声明四工作区产品交互 V3（2026-10-31）；TOPOLOGY-FIVE-WORKSPACES.md 声明 implementation baseline v1.0.0。其 §12“机柜文件尚未提供”是过时归档说明：当前 rack-visualization.md 确实存在。本轮仅遵循机柜跨视图身份/上下文/事实边界，不改机柜实现。
- 04-cmdb 相关目录各自没有 README/MANIFEST；使用其实际 Canonical、Identity、Temporal、Authority、Query、Database 文件。04-cmdb/MANIFEST.json v1.0.0 为旧目录清单，不能代替当前契约。全局 DOCUMENT-INDEX-AND-AUTHORITY.md 决定优先级；用户本轮明确的多网络类型要求细化旧三列示例。
- HTTP 源：根 contracts/openapi/cmdb.yaml 引用设计包 contracts/openapi/cmdb.yaml；Topology 查询源为根 contracts/openapi/topology.yaml（info.version=1.1.0）。实际生成类型存在于 packages/api-client/src/schema.d.ts、services/api/internal/platform/httpapi/generated.go、services/api/internal/cmdbclient/generated.go。文件存在不等于本轮重新完成生成/编译/漂移验收；本轮无 wire 变更，不重复生成。

### 14.2 页面任务、数据和动作对应

| 工作区 | 展示与动作 | 当前正式数据/API | 本次边界 |
| --- | --- | --- | --- |
| Global 默认 | 项目范围 → 真实位置容器 → 机柜/服务器小标记与紧凑资源摘要 | topologyGetSubgraph hierarchy/racks；TopologyGroup.ci_id/parent_group_id/location_level，TopologyRackSummary | 真实 Rack 可独立成容器；未放置资产单独保留；不能生成缺失的 DC/Region/Pod |
| Global 网络叠加 | 位置排序不变，按需显示跨位置真实连接束；点击后分页成员 | hierarchy relationship=all；TopologyBundle.member_query_ref；topologyGetConnections | 只画当前画布能解析两端的束；跨页关系仍可由组内成员入口及 bundle cursor 查询。线宽是有上限的 Connection 数编码 |
| Global 局部 | 选位置展开 Rack/Server × Leaf 和设备目录；单元格打开真实成员 | topologyGetMatrix rack_leaf/server_leaf，独立行列游标 | 有登记 Leaf 角色时使用对应矩阵；点号不代表现场空闲。矩阵只在展开时查询，不再首屏对每个机柜请求矩阵 |
| Network 物理结构 | 先按实际角色形成骨架，再画兼容语义束；展开角色/设备、选束、双端对照 | topologyGetSubgraph fabric/group_by=role/group_id；TopologyGroup.role；Connections 精确分页 | 列由返回的显式角色产生；无该角色不造空列；未知保持未分类。用途范围不称 Fabric 身份，亦不据名称生成 IB/NVLink 网络 |
| Network 搜索/查看 | 搜索只定位/高亮相同稳定对象，不删去非匹配结构；同一对象栏查看设备/端接 | assets 的 q 搜索；现有 Workspace Evidence；已有布线端口入口 | 当前仓库未找到 NetworkDeviceDrawer/ServerDetailDrawer 组件；继续使用已有唯一对象栏，不另造第二个抽屉。完整设备抽屉接入留待实际共享组件提供 |
| Network 逻辑/运行层 | 单独切层，明确说明该查询尚无对应投影；不能将 Cable 复制成逻辑/运行线 | 当前 Q1/Q3 未提供这两层的类型化数据 | 只显示 unavailable 原因与返回物理层入口；不制造新 API/字段，不假装完整多网络适配已经交付 |

用户/权限：当前账号在 project workspace 的授权范围，复用 topology.read 和 CMDB 授权。页面动作全为读取/展示；不写位置、角色、身份或网络关系。事实字段使用返回值；布局、列序、缩放、选择为派生展示状态。保留 QueryState 的 Loading/403/404/409/422/504 和服务端 coverage/partial。Evidence Panel 默认关闭；Escape 复用既有关闭/焦点恢复。

### 14.3 最小契约/实现差异台账（后续开发输入）

以下为差异说明，不是已批准的新 wire 字段；优先补既有契约实现，不改冻结 CMDB 核心模型，也不另造 Topology API。

| 编号、来源 | 具体差异与代码证据 | 最小动作 / 影响范围 |
| --- | --- | --- |
| G01；Canonical §4.1、Q1 | CMDB 已定义 CmdbRackHierarchyNode(ci_id,parent_ci_id,level,name,fact_state,provenance)，但 revisions.go revisionSections 未捕获 hierarchy；topology_projection.go topologyGroupBody 只能返回 rack/unknown。root_id 过滤只识别资产/机柜，不能完成 DC/Region/Pod 祖先定位 | 先落实现有层级的固定版本来源与历史成员读取，再使 Q1 root/group/搜索定位返回同版本祖先与子组；不把旧 Revision 拼接当前父归属。全局仍可显示真实机柜，完整上层导航尚未交付 |
| N02；Network §4.1–4.2、现有 N09 | TopologyNetworkScope 只有 key/label/state/source_refs；purpose: 键来自捕获接口 network_purpose，不等于 Fabric ID。Q1/Q2/Q3 没有正式 fabric_id 语义、成员引用或 Network Plane 技术/协议/用途的分离映射 | 在现有 CMDB 所有者契约上明确实际 Fabric/Plane 身份、成员、类型及版本来源，给既有查询补最小映射/筛选；未知不能自动分到 RoCE/OOB/IB。当前显式角色物理结构不依赖该扩展 |
| N09/N10；Authority、Network §4.3 | CmdbSourceBackedNetworkFact 有类别但 value 无类型化消费解释；Topology 查询没有逻辑成员/配置引用与 LLDP/FDB/ARP/FIB/接口观测的独立证据投影 | 将已批准来源类型映射到现有查询/组件，只显示拥有者允许消费的事实；按 Source/valid/observed 时间和 Revision 分层。禁止 Cable 推导 VLAN、LLDP 覆写 Cable。FIB 追踪不在本轮实现 |
| H04/H06；GPU Identity §4、Database §12 | CMDB 捕获硬件关系/MIG；Q1 分组和 Q3 仍是根资产物理端接，不是 GPU/NVSwitch domain 或 HCA/IB membership 投影 | 明确既有硬件关系/域成员的类型化消费适配及端点 ID；GPU UUID/BDF/DCGM/MIG 继续按既有作用域/代际解析。不能用普通服务器 Cable 冒充 NVLink。相应专用网络视图尚未交付 |
| D03；Shared §10、API Governance §12 | cmdb.Service.TopologyRelease 回调存在，main.go 实例化未装配；传 release_id 会返回 503，而无 Release 的 preparation 可读 | 接既有发布拥有者的正式读取端口，验证发布状态/授权/类型/精确 CMDB Revision，再记录可信 ConsumerReceipt。不得删校验使发布假成功；不阻断准备版本绘图 |
| D07；三生命周期、Authority | TopologyContext 有 stage_availability/source 壳，topologyAccess 对后两周期仍返回 STAGE_UNAVAILABLE；没有合格 Fabric/Provision 交付解析。当前 preparation 被列为 planning available，必须结合 delivery_state，不能称已发布交付 | 后续生产者提供正式交付后接入同一固定版本读取；Planning/Network/Installed 分开资格与覆盖。当前明确未发布/尚未交付，不复用上一周期冒充实际 |
| D05/C03；Evidence §6 | ConnectionMember integrity 只有 complete/incomplete；topologyMemberBody 固定 unverified，VM freshness 固定 unknown；没有冲突分类或规则化 stale 结果 | 在既有事实/Observation 权威上补真实 verification/conflict/freshness 投影与来源时间；无保鲜策略不设任意 TTL。不把端接完整当 verified/healthy。异常不得汇入完整健康结论 |
| G03；Global 搜索 | assets q 已支持名称、资产 ID、捕获 aliases；当前 SQL 未加入 model_name 查询；搜索响应也无完整位置祖先链 | 扩展同一 q 语义实现型号搜索并返回固定 Revision 定位所需层级，更新原 operation 描述后生成客户端。现有 Hostname/SN/稳定 CI 搜索继续可用 |
| D07；共享状态/性能 | 当前 coverage.partial 主要表达窗口；无完整 stale/truncated/unsupported 能力矩阵；尚无大规模 SLO/完整布局与内存基线 | 只在既有响应上补必要能力语义；后续按规定规模测 query/bytes/layout/render/heap。当前小样本浏览器结果不能外推生产 SLO |

项目“没有数据”和以上“缺实现/缺契约/待生产者”分开记录。没有 Fabric、上层位置或未来周期不能使已登记规划连接无法绘图；客户补录只面向已有输入能力内真实缺失的事实。

### 14.4 本轮验收与后续顺序

已有固定 Revision、分页、生成 Client、授权 Query Key、统一选择/错误状态继续复用。本轮不重验整个 CMDB/GPU 模型，不执行数据补写，不新建测试项目，不改变 test-b300 工程事实。

当前实现只声明：位置组织/可切网络关联、局部矩阵按需加载、实际角色列、精确成员及双端对照、固定版本与 URL 状态可用。完整 DC→Region→Pod、正式 Fabric 类型适配、逻辑/运行证据、后两周期真实来源按上表继续开发；不能把 unavailable 页面当这些能力已完成。

后续按依赖落实 G01 固定层级投影、N02 显式网络身份与成员、N09/N10 分层证据、D03 正式 Release 装配；Fabric/Provision 按其实施阶段接来源。现有 Cabling/Trace/Rack 及 CMDB 核心模型不随此次展示整改重做。

本轮聚焦验证记录：TypeScript 与变更文件 ESLint 通过；3 个 focused tests 通过（范围固定、稳定 ID/站内返回、显式角色不由名称推断）。真实 API 浏览器使用 test-b300 的 Revision `275c9e44-b611-4640-95f0-8347b63e1a98`，1440×900 / 1920×1080 验证位置标记、网络叠加前后组序不变、局部矩阵成员、网络束→画布内双端配对、逻辑层 unavailable、URL 刷新恢复。期间无 pageerror、无失败 Topology 请求；未使用路由 Mock 或写 CMDB。一次复查遇到临时 UI session 过期，续建会话后完成，不改授权规则。

样本测量（开发环境，不是 SLO）：一次首屏到标记/摘要可操作约 2208ms；本次交互中查询往返约 100–1331ms，响应约 2–150KB（随后将结构模式的成员请求延后到用户切换成员视图）；角色骨架 3 个列容器；全局组窗 12；末次全局 DOM 888、JS heap 约 103MB；页面无横向溢出。未独立测量 Go SQL 时间、布局 CPU 时间、纯渲染时间、峰值内存或全部规模档位；不能宣称满足生产性能/完整验收。截图留在开发机 `/tmp/keel-topology-projection/redesign-*.png`。

补充交互落实：Network 的结构总览/双端配对/成员清单在同一主画布内切换，成员不再堆在长画布下面；每页配对取服务端实际记录，不做笛卡尔积。Global 概览标记区分实际登记服务器/交换机，保持稳定 CI 选择；预期 GPU 文案与实际硬件分开。Network 相机位置/缩放写 URL，Sidebar 保留两页各自必要视图状态。

## 15. 阶段 A：Global / Network 设计理解与实现差异审查（待用户确认）

**审查基线：`a5e115f`。本节是待确认的整改稿，未进入阶段 B；本轮不修改页面、查询、API 或 CMDB 模型。** 本节取代 §14 中“已具备部分控件即可视为专业工作区”的交付判断。此前 60% 等估算撤回，不作为产品验收结果。

### 15.1 阅读清单、真实路径与权威关系

下表路径均相对 `keel-v2-master-spec/`；“全文”是实际阅读全文，不代表文中历史实现声明已在本仓库成立。原始设计所引论文的摘要/全文阅读声明属于该文档作者的历史记录，本轮没有重新研究或宣称复现那些算法。

| 实际文件 | 本轮阅读范围 / 版本 | 对本任务的约束 |
| --- | --- | --- |
| `CODEX-START-HERE.md`、根 `AGENTS.md` | 全文；当前工作区内容 | 专业业务文档不是可选参考；阶段 A 后必须待确认 |
| `MANIFEST.json`、`04-cmdb/MANIFEST.json` | 全文；总包 V2.1.8 / CMDB 清单 v1.0.0 | 总包清单未收录两份新增原稿；清单中的操作数和字节数不能代替当前文件 |
| `00-master/DOCUMENT-INDEX-AND-AUTHORITY.md` | 全文；当前版本 | ADR → 冻结基线/平台上下文 → Phase → 契约/全局 UI → 模块 → 历史参考 |
| `00-master/PHASE-EXECUTION-AND-ACCEPTANCE.md` | 权威映射、UX gate、Phase 5 全节 | 本轮实施口径为 Planning 两工作区；B/C 仅契约边界，不计未来生产者开发进度 |
| `10-topology/topology.md` | **全文 199 行**；V3；SHA-256 前缀 `ad6a8488317f` | §1/§4.1/§4.2/§6/§14.1–14.2 是两个工作区的对象、结构、交互与方法依据 |
| `10-topology/rack-visualization.md` | **全文 277 行**；2026-10-31；`273ba68863dd` | §1、§4.2–4.4、§5：同一身份、位置/展示分离、跨视图选择、来源资格；不在本轮实施 Rack |
| `10-topology/TOPOLOGY-FIVE-WORKSPACES.md` | **全文 461 行**；v1.0.0；`63f7ff2021d0` | §2、§3.1–3.2、§4–10、三阶段 §12、§13–14：语法、查询、规模、状态与验收 |
| `10-topology/IMPLEMENTATION-PLAN.md` | **全文 44 行**；`af2b73606e56` | T0/T1/T2/T5 的依赖与退出条件；有接口不等于 T2 视觉语法合格 |
| `04-cmdb/01-domain-model/CANONICAL-CMDB-MODEL.md` | 全文 298 行 | §2.1–2.10、§3–4、身份统一/连续富化：CI/组件/端点/关系/状态边界 |
| `04-cmdb/01-domain-model/ASSET-AND-MODEL-RULES.md` | 本任务完整相关章节 §4.1–4.3、§5–8 | 位置、Rack Scale、预期/实际 GPU 数、Port/Interface/TP、Cable/Connection 与网络权威 |
| `04-cmdb/08-gpu-identity/GPU-CMDB-IDENTITY-AND-RECONCILIATION.md` | 全文 249 行 | §3–7、§10–13：GPU UUID、Host-scoped BDF、DCGM epoch、MIG 父系/代际，禁止伪造身份 |
| `04-cmdb/09-temporal-graph/GPU-CMDB-TEMPORAL-GRAPH-AND-EVENTS.md` | 全文 151 行 | §2–3、§7、§10：关系类型/双时态/固定 Revision，不从邻接推导新的事实 |
| `04-cmdb/10-authority/GPU-CMDB-DATA-AUTHORITY-MATRIX.md` | 全文 82 行 | 字段权威、规划不被观测覆盖、LLDP 不是 Cable、freshness 不凭空设 TTL |
| `04-cmdb/11-query-model/GPU-CMDB-DECISION-QUERY-CATALOG.md` | 全文 72 行 | §2–4：决策查询、身份搜索、按需对象详情与历史关系 |
| `04-cmdb/04-api/API-CONTRACTS.md` | 本任务完整相关章节 §1–6、§8、§13–16及连接/位置/身份/固定版本读取增补 | 规范解释与已实施记录分开；实际 wire 以 OpenAPI 为准 |
| `04-cmdb/13-database/CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md` | 相关 §1–5/§8/§11–12、端点/连接/Placement/固定 Revision 实现章节 | 不建立 Topology 事实库；引用真实历史版本，不扩大成数据库整改任务 |
| `06-shared-contracts/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md` | 全文 110 行 | §1–2/§5–10：所有权、三阶段、版本、输入页与展示查询的区别 |
| `06-shared-contracts/API-CONTRACT-GOVERNANCE.md` | 全文 | §9–13：OpenAPI、类型别名、游标、Release 与 ConsumerReceipt |
| `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md` | 全文；v2.0.0 | §1–4、§6–10、§12–15：禁止重复卡片替代专业布局、状态/双语与真实浏览器验收 |
| `01-platform-foundation/COMPONENT-STACK-AND-REUSE.md` | 全文 | §2/§4–5/§9：复用 TanStack/XYFlow；共享原语但不共享两页业务语法 |
| 根 `contracts/openapi/topology.yaml` | 两页 Q1/Q2/Q3 完整 operation、Context/Group/Bundle/Matrix/Member/NetworkScope schemas | v1.1.0；当前查询字段，不是完整产品设计已经实现的证明 |
| 设计包 `contracts/openapi/cmdb.yaml`、根 `$ref` 入口及现有 Go/TS 生成代码 | 本任务引用的 CI/端点/连接/层级/来源/Revision/消费页定义及生成类型 | 不重新生成、不手写第二套 wire DTO；本轮不重新宣称生成/漂移验收通过 |

**原文件核对结果：** 工作目录及 `/home/ubuntu/work` 下未找到 `topology(1).md` 或 `topology (1).md`；找到并全文阅读的是 `10-topology/topology.md`。不能声称二者逐字一致。阶段 B 前需要确认这一归档文件是否就是用户所指原稿；若另有版本，应先核对差异。10-topology 只有上述四个文件，没有本目录 README/MANIFEST；相关 CMDB 子目录也无独立 README/MANIFEST。保留这些归档差异，不擅自修改用户设计文件。

**历史/设计/当前实现必须分开：** topology.md §2 的旧路径、旧表/G6/ELK 和样本数量是历史审计；rack 文中的 prototype、16 柜、512 GPU、Three.js 独立原型不是当前项目数据或可直接依赖的生产能力。当前采用 React/TS/XYFlow，以生成 API 读取 CMDB。五工作区规范“rack 文件未提供”的 §12 已过时；同一文档另一个 §12 是生命周期，引用时必须注明标题。本轮用户明确的多网络类型和分阶段确认要求优先于旧原型的单一 RoCE 三列示例。

### 15.2 审查结论：错在对象组织和关系表达，不是配色

**Global 不合格的具体原因：** 当前 `QueryGlobal.tsx:38` 虽能识别返回的 Pod，但当前 Q1 的 hierarchy 投影只提供 Rack/unknown 分组；页面 `:421` 将每柜排成同等大小的三列卡片。容器内部主要是重复资源数和小标记，没有用父子位置边界、内嵌矩阵及跨边界连接共同表达集群。`PodCluster:820–828` 只有 expanded 时启用查询，此时 axes 必然是 server_leaf；写在另一分支的 rack_leaf 在该调用中从不启用。开启网络后另加 Backbone、SVG 曲线及按钮行，仍然是卡片列表外附连线，而不是同一 Hybrid Graph 的协调结构。

**Network 不合格的具体原因：** 当前 `QueryGraphs.tsx:412–450` 将每个角色整体画成一个 RoleColumn，展开后的设备仍在列框内部；默认边使用 `aggregateData` 的角色总览束（`:382–389`），再挂到列框或 collapsedHandles。选择设备前，设备展开与连接细节并未同步变化，容易让人把角色框当成一个实物汇线节点。`SemanticBundle:29` 的固定 Bézier 通道和少量 hash 偏移只改变线形，没有定义真实 Fabric 骨架、局部路由走廊和相交语义。`networkColumns` 按实际角色生成列有所改善，但**所有网络仍共用这一种列布局**，不是类型驱动的 Fabric Flow。

**不能把“截图没展示”误写成“代码完全不存在”：** 当前已存在 Server×Leaf 查询、member_query_ref、Connections 分页，以及 `Bipartite` 双端配对（`:906`，选束后可切换）。这些能力应保留；但它们还未形成设计要求的范围→结构→成员→证据闭环，不能据此把两页报为达标。反过来，也不能为了整改把已有成员/端点/分页能力删掉重造。

### 15.3 设计条款—现状—整改—验收差异矩阵

来源简称：T=topology.md；W=TOPOLOGY-FIVE-WORKSPACES.md；R=rack-visualization.md；S=共享 Topology 输入契约；D=Global Design System；C=Canonical/CMDB 查询/API；U=本轮用户明确要求。

| 条款 / 来源章节 | 当前实际情况 | 待确认整改 | 验收依据 |
| --- | --- | --- | --- |
| G1 确定性层级；T4.1、W3.1、C 位置规则 | Group 有 parent/level 壳，capture/Q1 未给上层父链；Rack 被当作首页主单元 | 使用真实 DC/Region/Pod 复合范围边界；未知上层保留“上层位置未登记”区，已知 Rack 不改名为 Pod | 同一 CI 的父链与固定版本一致；无命名/社区推断 |
| G2 Cluster Map；T4.1、D4.5/10.3 | 三列普通机柜卡片，独立重复 KPI | 一个可缩放/平移的复合位置画布；Pod 包含 Rack 行/设备标记/小矩阵，不再逐柜重复卡片 | 无选中态首屏能解释组成与局部关联，非资产卡片目录 |
| G3 Hybrid Graph；T14.1、W2/3.1 | 卡片之外加 Backbone/曲线；层间对象未统一为图形锚点 | 位置骨架不动；组内局部矩阵与组外语义束在同一坐标/选择上下文协调 | 开关关联/高亮不改变位置归属和坐标 |
| G4 组内矩阵；T4.1、W3.1 | Server×Leaf 可调用；该组件 Rack×Leaf 分支不可达；未形成 Pod 局部层次 | Pod 概览提供 Rack×Leaf 小矩阵；Pod 展开切 Server×Leaf；双轴及窗口清楚 | 同一单元格的 Connection IDs/Cable IDs 可完整分页还原 |
| G5 组外束；T4.1、W5/6 | 只画两端均在当前卡片窗的路径；成员按钮散落卡片脚部 | 真实边界锚点及单一束选中模型；页外对端用明确边界引用与成员入口，不能消失 | 可见/跨窗计数明确，所有成员可回查，不画假对端 |
| G6 搜索定位；T4.1、W4/10 | q 搜索存在；无完整祖先链，命中只能定位已知 Rack；无 Enter 统一定位 | 搜索结果携带可解析的固定版本定位路径；选择/Enter 聚焦同一资产 | Hostname/SN/CI 搜索稳定 CI；无 Pod 时诚实保留未知层级 |
| G7 资源与异常；W2/3.1/6、C GPU 规则 | 有局部 counts、预期 GPU、小缺端按钮；状态/异常入口分散 | 范围内 distinct 汇总一条；Expected GPU 与登记实物分开；缺端/未分组在画布状态区可见 | 不叠加跨层重复资产；未知不填零；缺端不画完整束 |
| G8 分页；W5/13、D7.1 | `:493–506` group 与 bundle 两个 Pager 同样式堆叠；局部/成员又各有操作区 | 一个画布状态栏内分别命名“范围窗口/连接束窗口”；成员只在成员区分页 | 保留两套独立 cursor 语义，不合并成一个 cursor，不重复无名上下页 |
| N1 Fabric 选择；T4.2、W3.2、U4.1 | network_scope 为 purpose:…/unclassified；不是 Fabric ID | 用真实 Fabric/Plane 身份、成员、技术/协议/用途驱动选择；用途过滤不能冒充 Fabric | 不凭名称创建网络；缺归属只标缺口，不阻断已知物理记录 |
| N2 类型表达；W3.2、U4.1–4.2 | 所有角色套 RoleColumn；IB/NVLink 组件/域不在该图的投影中 | 按实际类型采用各自结构适配，详见 15.5；不引入通用自由图 | IB 不出现伪 VLAN；NVLink 不画 Ethernet Spine–Leaf；无数据不造节点 |
| N3 结构展开；T4.2、W3.2 | 展开后默认仍取角色总览束；设备行与边锚点不一致 | 选角色/设备组时，其对象与当前组级边同步细化；其他范围保持聚合 | 展开前后成员并集一致，束不误挂到角色标题作为实物节点 |
| N4 语义聚合；T4.2、W3.2、U4.4 | 按 network_scope/media/technology/事实层聚合；缺正式 Fabric/角色归属语义 | 服务端先选真实兼容集合再聚合；布局只路由，不能重分类成员 | 同 Fabric/层/类型/端点语义一致；不同网络/冲突/缺端不混束 |
| N5 束线编码；T4.2、W6、U4.4 | 有计数与有上线宽，但扇形相似线/角色汇合语义不清 | 分配明确语义走廊，端点锚定真实对象/组边界；线旁 Connection 数及可查 Cable 数 | 线宽不表示速率/流量；交叉和转弯不产生 CI/邻接 |
| N6 成员展开；T4.2、W5 | 有 Q3 分页/配对；缺“最多24条局部成员线”的协调展开 | 选束后单一成员区域；可展开当前最多24条真实连接，再用分页 | 未绘制成员仍可查，不能仅取前 N 条当全部 |
| N7 Bipartite；T4.2、W3.2、U4.5 | 有逐记录 A/B 配对页，但未与设备/端口选择充分联动 | 同一束在结构/双端配对/清单间切换，复用同一成员引用；端点可独立选中 | 只画真实 pair；分页/选择保持同一 Revision；A/B 不表示业务方向 |
| N8 三类语义；T14.1、S7、U4.3 | 物理可读，另两层只有查询缺失提示；不能称三层已实施 | Planning 可有物理规划和逻辑规划；运行观测仅有来源时显示，缺项记录 | Cable 不推导 VLAN；无 FIB 只影响 Logical Trace，不否定已知逻辑规划 |
| X1 统一上下文；T3、W4/8、S9–10 | 已有项目/Revision 查询基础；scope 有时指展示组，有时为 root；缺 Fabric ID | 授权 scope、位置 scope、网络 scope 分开；统一稳定 CI/Port/Cable/选择对象 | 同项目/同版本跨页不重新按名称找设备 |
| X2 URL/返回；T4.1–4.2、W4、R4.2 | URL setter 存在；Sidebar 白名单未携带 row/col/bundle/member/scope 等 | 稳定 ID 与显示 scope 保存；opaque 引用只在原绑定一致时复用，不跨查询复用 cursor | Global→Network→返回同位置/选中集合/筛选；刷新不丢上下文 |
| X3 唯一详情；W4、R4.3、U4.6 | Workspace 统一 Evidence 已存在；未找到名为 NetworkDeviceDrawer 的当前共享实现 | 保留一个对象栏；确认共享设备详情的真实入口再复用，不凭历史文档新造 Drawer | 默认无空栏；切对象不嵌套；Escape 恢复焦点 |
| X4 状态；W6/8、D9 | QueryState 识别 HTTP 错误；freshness=unknown、verification 固定 unverified；无完整冲突投影 | 分别呈现 coverage、完整性、核验与来源状态；缺投影记开发缺口 | planned 可画图，不被当失败；无数据、无权限、不支持和过期不混淆 |
| X5 三周期；W 三阶段§12、S6–10 | Planning 准备可读；正式 Release 回调未装配；B/C 未交付 | 本轮只做 Planning，保留同一上下文/版本/事实层的后续接入设计 | 不把 B/C 的实际开发列本轮任务；不把规划改标 observed |
| X6 专业架构；W3/5、Component Stack5/9 | QueryGraphs(fabric:boolean) 留通用图分支；JSX 内混合分组/布局/选边/路由 | 两个独立业务 ViewModel/布局/renderer，共享 API/选择/原语；不共享同一业务 Graph | 查询、语义聚合、布局、渲染可独立核查，全部只读 |
| X7 视觉/键盘/双语；D4/12–14、W14 | 有 tokens/i18n/键盘基础，仍有硬编码中文、长画布与重复动作 | 在专业语法成立后做密度/焦点/双语验收，不以 CSS 微调替代前述整改 | 1440×900、1920×1080 实际完成主任务，不以截图或 tsc 代替 |

### 15.4 Global 待确认页面结构：一个位置画布，两种语义尺度

```text
项目工作空间（沿用 AppShell）
全局拓扑  / Planning / 固定 Revision                  搜索 Hostname / SN / CI
DC → Region → 当前范围                      [网络关联开关] [设备目录]
范围内 Rack / Server / GPU(expected或registered) / Switch   未分组 / 缺端入口
┌──────────────── 同一复合画布，非机柜卡片列表 ────────────────┐
│ 真实 Region 边界                                               │
│ ┌ Pod 边界 ──────────────────┐      ┌ 相邻 Pod 边界 ───────┐   │
│ │ Rack 索引 + 登记设备小标记   │      │ 同一位置层级对象      │   │
│ │ Rack × Leaf 小矩阵           │══════│ 真实组外束锚点        │   │
│ │ 选择 Pod → Server×Leaf 细节  │      │                      │   │
│ └────────────────────────────┘      └──────────────────────┘   │
│ 上层位置未登记：保留真实 Rack；未落位资产在独立未知区             │
└───────────────────────────────────────────────────────────────┘
画布状态栏：可见/范围总量/未纳入；范围窗口；连接束窗口
按需成员区：所选单元格或束的精确 Connection/Cable + 双端 + 独立分页
选中单个对象才打开右侧唯一对象栏；关闭后主画布恢复宽度
```

1. **初始组织单位是实际位置层级，不是每柜一张业务 Card。** Region/Pod 是复合画布容器，Rack 是内部索引行，Server 是登记身份标记，Leaf 是小矩阵列。位置容器可为矩形，但必须承载包含关系、局部关联和边界锚点，不能仅装名称/KPI。
2. **局部矩阵是 Hybrid Graph 的一部分。** Pod 内 Rack×Leaf 提供概览，选 Pod 后用同一位置上下文展开 Server×Leaf。可见 Pod 的矩阵窗口按预算查询，隐藏范围不预下载。网络开关控制组外关系叠加；局部关系按选择渐进展示，不改变分组。行/列不代表物理 XY、流量方向或现场空闲。
3. **外部束是查询事实的展示。** 每束锚定真实 Pod/位置组的边界和相应端点集合；锚点/走廊不是新交换机。组外暂不可见端点用边界引用/定位动作处理，不把它画进错误 Pod，也不静默丢弃其成员。选择后只强调相关端点，其他位置保持。
4. **未知上层不伪造 Pod。** 已知 Rack 仍能显示；“上层位置未登记”是缺口分区而非物理 CI。未落位资产与“已知 Rack、未知 Pod”不同。不能为了展示而要求全项目先补齐 Pod、SN、型号或现场观测。
5. **布局由真实父链与稳定排序决定。** 同一 Revision/展开集合使用同一容器位置；搜索/选择仅聚焦/高亮。展开可增加局部显示空间，收回必须还原概览位置。来源数据更新才显式重算，不能每次筛选随机打散。
6. **搜索定位不是过滤后重画一张小图。** 命中已登记位置时沿完整父链展开并选中同一 CI；缺祖先返回已知 Rack/未知上层。结果不在当前窗口时定位到对应范围窗口；名称只用于搜索，定位永远用 ID。

### 15.5 Network 待确认页面结构：先选网络语义，再选其真实结构

```text
网络架构 / Planning / 同一固定 Revision
位置范围  [真实 Fabric / Plane]  搜索/高亮  [Physical | Logical | Evidence]
网络名称 · 技术/协议/用途 · 来源/覆盖摘要                         紧凑图例
┌──────────────────── 类型对应的结构主画布 ─────────────────────┐
│ 已登记网络对象 / 设备组 / 真实成员边界                           │
│ 结构骨架 → 兼容连接集合 → 有界语义束 → 选中成员局部展开           │
│ 选束后：[结构总览 | 双端配对 | 成员清单]，三种表达共享同一集合     │
└───────────────────────────────────────────────────────────────┘
单一状态栏 / 适用窗口控制；异常及未分类物理记录入口
选设备/端口/连接 → 同一对象栏；不预留空详情栏
```

| 已有明确网络类型/事实时 | 对应结构表达 | 不允许替代成什么 |
| --- | --- | --- |
| Ethernet / RoCE 且有角色证据 | Spine/Leaf/Compute Group 角色层；组内实际设备可展开，关联沿稳定语义走廊路由 | 一个代表全部 Spine 的“实物盒子”；RoCE 就绪/健康/吞吐量仪表 |
| InfiniBand | 真实 Subnet/Fabric 范围、IB Switch、HCA 和 Port 的成员/连接层 | Ethernet VLAN、按名称猜 IB、统一三列图 |
| NVLink / NVSwitch | 已声明 Domain/系统装配上下文中的 GPU/NVSwitch 及类型化硬件关系 | 服务器 Cable 替代 NVLink；NVL72 压成一台普通主机 |
| OOB / In-band | 分离的管理网络、交换机、真实管理接口/端点、服务器/BMC 关联 | 从普通网线推断管理平面，或把两个管理平面混在业务网络 |
| Storage | 登记存储节点、NIC/HCA、交换机和已确认成员/物理关系 | 从用途或设备名推断未提供的存储协议/路径 |
| 项目定义类型 | 依据已登记成员和关系语义作明确的分组/双端表达；能力不足时保留对象/缺口 | 任意自由布局后统一称 Fabric Flow |

**聚合与路由：** Go/既有查询所有者确定同范围、版本、Fabric、事实层、端点语义组、兼容介质/技术的完整集合；返回 group/bundle/member_query_ref。前端不扫描项目全量记录重算事实分组。布局阶段安排对象和语义走廊，renderer 只画返回成员的摘要/选中局部。宽度用有上限的记录数编码，旁标准确 Connection 数，详情另列 distinct Cable 数；不同介质/层/网络保持独立线型/标签与成员引用，不能画完所有线再用曲线掩盖混乱。

**展开与双端核查：** 选束先高亮两端集合并显示可直接发现的“展开成员/双端配对/清单”。局部最多24条可选实际记录，剩余通过服务端游标访问；Bipartite 默认12条，左右实体为实际设备/端口，连线只对应已返回的 pair，可独立选择端点或 Connection。同一设备重复出现的配对不产生新设备身份；A/B 是存储端点顺序，不画业务流向箭头。成员分页不改变束总数，也不能只对当前页声称“全部成员”。

**事实层：** Physical 页面可画规划端接，但必须标 planned；Logical 页面可显示来源明确的规划 VLAN/VRF/VNI/Subnet/ASN 和成员，不要求 Fabric 已实施。Operational 仅在存在观测来源/时间时启用对应对象。无 FIB 只表示不能做 Logical Trace，不得用它阻断规划逻辑事实展示。缺少某层来源应局部提示，不把整个 Planning 页判失败。

**当前缺正式 Fabric 身份时：** 保留“网络归属未登记”的规划物理记录和精确端点查询；不把 purpose:…、相同角色或共同 unknown 值当成已证明同 Fabric 的依据，不给项目制造虚构平面。多类型能力的数据差异沿 §14.3 记录；本轮不因此提前开发 Fabric/Provision 生产者。

### 15.6 数据字段 → 图形元素 → 查询映射

以下是展示映射，**不是新增 OpenAPI DTO**。缺项停留在已有台账，不用前端自造字段补足；实际生成类型仍唯一。

| 图形/交互对象 | 权威字段与当前查询 | 展示规则 / 缺项处理 |
| --- | --- | --- |
| 项目/授权范围 | 路由 projectId、EngineeringContext、Q1/Q2/Q3 project_id/scope_type/deployment_id；服务端权限 | scope_type 是授权范围类别，不是 Pod 或图布局；客户端不扩大项目 |
| 位置边界/面包屑 | CmdbRackHierarchyNode.ci_id/parent_ci_id/level/name；TopologyGroup.group_id/ci_id/parent_group_id/location_level | 真实父链决定包含；group_id 为展示引用，不作为 Asset CI。上层捕获缺口 G01 仍开放 |
| Rack/设备标记 | TopologyNode.asset.ci_id/asset_id/display_name/asset_type/device_subtype；placement.rack_id；Model Revision | 名称可变，CI 不变；模板不造实物 GPU。Rack 不是 Pod，U 位不变成机房 XY |
| 资源摘要 | TopologyGroup.asset_count/rack_count、TopologyRackSummary.server_count/switch_count/expected_gpu_count | 同一范围 distinct 计数；Expected 与登记实物分开；当前 counts 的 YAML 公用锚点导致生成注释把多种数量均描述为 Rack 数，需后续修原契约描述，不能据此误改数值语义 |
| 局部矩阵 | Q2 axes=rack_leaf/server_leaf；rows/columns.items 的 id/label/kind，cells.row_id/column_id/member_query_ref/connection_count/cable_count/fact_state/media_type | 同一实体轴；格子主数按 Connection，Cable distinct 可在明细列；无记录≠断线。必须明确可见窗口与总范围 |
| 组外/网络束 | Q1 bundles.source_group_id/target_group_id/internal/fact_state/network_scope/media_type/technology/connection_count/cable_count/member_query_ref | 端点必须能解析；internal 不画自环；当前 network_scope 没有替代 Fabric ID 的资格 |
| 精确物理配对 | Q3 member.connection.connection_id/endpoint_a_id/endpoint_b_id/cable_id；physical_port_a_id/physical_port_b_id、owner_asset_*；asset_a/b、endpoint_a/b | 原始 endpoint 是 TP；先分清 Interface/Port，再取解析物理端口，不把所有 UUID 叫 port_id |
| Cable 与关系集合 | Q3 cable.cable_id + connection.connection_id；可空 Cable；未来类型化 Relationship 引用 | 不凭一条 Connection 创建 Cable 身份；无 Cable ID 时保留实际 Connection/证据，不能伪造“全部 Cable” |
| Fabric / Plane 选择 | 需要明确成员、实际稳定 Fabric/域 ID、技术/协议/用途和版本；现仅 TopologyNetworkScope.key/label/state/source_refs | N02；当前用途键不等于 Fabric ID；未知不猜、不静默跨 Fabric 混束 |
| 逻辑规划 | CmdbSourceBackedNetworkFact.fact_id/subject_ci_id/fact_type/value/source_ref/fact_state 及合法消费映射 | 类别壳不等于已类型化投影；从现有事实引用补投影，不能由 Cable 推导 VLAN/VRF |
| GPU/IB 专用结构 | HardwareComponent、typed Relationship/硬件关系、domain membership、外部身份/GI-CI generation | 预期模板与实物/动态资源分开；GPU UUID/BDF/DCGM/MIG/IB GUID 不互换身份；H04/N02 输入能力缺口保留 |
| 事实/证据/版本 | context.cmdb_revision(revision_id/schema_version/snapshot_hash/created_at)、release_id、valid_at/known_at；provenance.evidence_ref/source_system/source_revision_id/observed_at/received_at；Connection verification_state/valid_*/recorded_* | 四种 fact 状态、核验、完整性、freshness 分别编码；来源时间不冒充现场采集完成；没有 freshness policy 保留 unknown |
| 覆盖/异常/分页 | coverage.total/included/excluded/visible/partial/unit、has_more/next_cursor、bundle cursor、Q2 axis windows/excluded_member_query_ref | 可见数不是项目总数；不同单位不能相加；未定位、缺端、冲突、partial/stale 均不能在聚合中被洗掉 |

### 15.7 交互动作 → 确定性业务行为

| 用户动作 | 读取/展示行为 | 保留与清理 |
| --- | --- | --- |
| 选择 DC/Region/Pod | 固定 Revision 的授权子范围查询，展示同一身份对象的更细层级 | 保留项目/版本；取消旧范围请求；新范围外选择清理 |
| 搜索并 Enter/选结果 | Q1 assets/正式搜索映射返回真实 CI，沿已知父链定位并选中 | q 不改位置分组；不按名称模糊导航；未知祖先仍标未知 |
| 打开网络关联 | 原位置画布不移动，只加当前兼容连接摘要 | 不改 Rack/Pod 归属、不生成 CMDB 关系 |
| 展开 Pod | Rack×Leaf 概览 → Server×Leaf 局部窗口及目录 | 保存 overview 布局/筛选/视口；关闭恢复；不复制设备身份 |
| 点矩阵单元格 | 用原 member_query_ref 读完整成员及分页，选对象再取 detail=full | 保留 row/col/范围/Revision，不能拿当前页轴重新推导成员 |
| 点全局组外束 / 网络束 | 选中完整语义集合，高亮双端，打开同一个成员入口 | bundle 是显示 ID，member_query_ref 为服务端绑定，不自行拼成员 UUID |
| 展开角色/设备组 | 同步请求该层 group 与对应分辨率的边 | 其他组不任意重排；不得仍把总览角色束伪挂到新设备 |
| 进入 Bipartite / 清单 | 原 selector、scope、Revision 下改变表达，分页仍是实际记录 | 回结构时恢复相同束和相机；不做端点笛卡尔积 |
| 点设备 / 端口 / Cable | 稳定 CI/Port/Connection/Cable 开唯一对象栏；有实际 rack_id 才定位机柜 | 主画布保留；Escape 关闭并回焦点；不新建嵌套 Drawer |
| Global → Network → 返回 | 携带项目/位置 scope、已知 Fabric ID、稳定选择、q 和原版本；布线/机柜亦同 | 同义上下文保留，查询专属 cursor 不跨 operation 复用；return_to 仅站内 |
| 选择新数据版本 | 显式切换固定 Revision 后重新解析 scope 和成员引用 | 旧 selector/cursor 不复用；旧版本仍可回看，不混 latest |

### 15.8 保留、重构、移除的实施边界（均待确认）

- **保留：** ProjectContext/项目路由适配、生成 Client、query.ts 中的固定版本和授权 Query Key、取消旧请求、scopedTopologyQuery、原始 CI/TP/Port/Cable/Connection、Q2/Q3 精确成员/轴/游标、已有对象栏和 Escape、shared tokens/组件。保留 Cabling、Trace、Rack 已有功能，不借此重写。
- **重构：** Global 的位置/关系显示 ViewModel 与 compound 布局、Pod 内矩阵和边界锚点；Network 的网络类型适配、真实对象层级展开、语义束与成员联动；统一选择与 Sidebar 状态映射；单一画布状态栏；来源状态与真实双语表达。
- **拟移除的是错误页面组合，不是业务功能：** 逐柜重复 KPI/Card 模板；将整列角色框当物理汇点的连线组织；脱离当前展开分辨率的 aggregateData 默认边；与用户任务脱节的重复 Pager 区域；QueryGraphs 中用于套两种工作区的 fabric:boolean 业务分支。成员、目录、矩阵、证据等能力迁入新任务链，不能删除入口后称已优化。
- **明确分离：** `生成API读取 → 只读领域ViewModel → 服务端兼容聚合结果 → 纯布局计算 → 专业renderer → 共享选择/对象栏`。Global 与 Network 各有独立业务 renderer 和布局；可以复用 XYFlow 的 pan/zoom/selection、基础边原语、矩阵/成员表，但不通过一张万能 Graph 切皮肤。
- **不增加：** 新资产/关系主库、通用可视化框架、新组件库、自动发现/配置执行/Acceptance、Fabric/Provision 工作流。只有测量证明需要时才采用已选技术中的异步布局；若用 Worker，结果绑定 request sequence 防止旧布局覆盖新范围。

### 15.9 Planning 验收与阶段 B 进入条件

| Planning 验收场景 | 必须看到的结果 |
| --- | --- |
| 有完整 DC/Region/Pod/Rack 的同版本输入 | 正确复合边界/内嵌矩阵/组外束；不能自动退回卡片列表 |
| 缺上层、仅知 Rack 或无落位 | 已知范围继续可读，未知层级/未落位分开；不猜位置、不加全局门禁 |
| 概览→Pod→单元格/束→分页成员→端口/设备/线缆 | 同一稳定身份和版本；全部成员可还原；回去恢复原布局/筛选 |
| 角色组展开→设备级互联→Bipartite | 当前显示分辨率与成员语义同步；没有假汇线节点或笛卡尔积 |
| 不同实际网络/介质/事实层、无 Fabric 归属 | 明确独立兼容集合或未知入口；不能通过同 unknown 值合并成已确认 Fabric |
| planned/expected、缺端、冲突、权限裁剪、partial/stale/unsupported | 不伪造实际/健康；异常可追溯；缺某项不掩盖已有正确规划关系 |
| Global/Network 来回、URL刷新、搜索、键盘 | 项目、scope、Revision、选择对象一致；一栏详情；中英文可用 |
| 1440×900、1920×1080 与设计规模预算 | 画布为主体、无重复卡片/KPI/分页操作堆叠；实测 query/bytes/layout/render/heap，各项未测明示 |

以上是**后续验收定义，不是本轮通过记录**。阶段 A 不运行反复业务测试，不修改 test-b300 或其他项目事实，不重新生成契约。

阶段 B 仅在用户确认本节的 Global 结构、Network 结构、保留/重构/移除范围后开始。`topology(1).md` 的原稿对应关系一并确认；未确认前保留文档输入缺口。G01/N02 等缺项按已有 §14.3 记录后续开发，不把 Fabric/Provision 实际开发算进 Planning。审查结论为：**当前两页不符合已批准的专业可视化设计；已有查询/成员基础可以复用，页面信息架构和两种 renderer 必须重做。**

## 16. 阶段 B：Planning 两页重做交付记录（2026-11-12）

用户随后明确要求“按照我的设计完成”，据此进入阶段 B；未扩大到 Fabric/Provision 实施。本节记录实际实现，不把 §15 的全部契约缺项或未来周期宣称已完成。

| §15 对应整改 | 本轮代码与实际行为 |
| --- | --- |
| G1/G2/G3/G4 | `global-structure.ts` 按实际 parent_group_id/location_level 建立位置复合结构；实际 DC/Region 祖先有独立边界，Pod/已知范围内包含 Rack 行、登记设备标记和 Rack×Leaf 小矩阵。`QueryGlobal.tsx` 是独立 Hybrid 画布，不再逐柜渲染重复 KPI 卡片。当前真实 Revision 无上层父链时使用明确的“上层位置未登记”展示区，不伪造 Pod；已知 Rack 仍可读。点击真实机柜/Pod 范围进入 Server×Leaf 和设备目录，精确单元格仍读原 Q3 selector |
| G5/G7/G8 | 网络关联开关不改位置归属；Q1 返回的真实束按稳定位置端点路由，可点击原成员；同一未知上层展示区内的 Rack 关联也不画假汇线设备。画布仅有一条状态栏，明确区分位置窗口、束窗口、行/列窗口和成员分页。摘要明确标“当前窗口”，不把本页计数当整个项目总数，GPU 标 expected |
| N3/N4/N5 | 原 `QueryGraphs` 的通用业务分支被独立 `QueryNetwork.tsx` 替换；`network-view-model.ts` 与专业 renderer 分离。真实角色标题、独立设备或设备组锚点形成结构，展开读取当前 Q1 group/bundle 分辨率，不再用总览 aggregateData 覆盖。先结构后语义走廊；成员与兼容类别仍由服务端决定；有上限的线宽与准确数量仅表示记录数 |
| N6/N7 | 选束在同一主区域切结构、≤24条实际成员线、12条/页双端配对、成员清单。同一 member_query_ref 与版本；设备、端口、Connection 可独立打开同一个对象栏；无端点笛卡尔积、无 A/B 流向推断。全部未绘制成员仍可分页访问 |
| X1/X2/X3 | Sidebar 保留稳定对象、矩阵单元格、束与源 selector；Global 的真实位置 focus 传给 Network 的 root，返回使用同项目内原 URL 恢复。浏览器证实来回范围和局部选择一致。修复实际发现的两个事件问题：非可选复合节点默认 pointer-events 导致内部按钮点不到；画布晚到的 viewport 回写使用旧 URL 覆盖刚选中的成员。当前共享 set 合并即时 URL，程序性 viewport 事件不写用户状态 |
| X4/X6/X7 | 两页各自的查询/只读展示模型/布局/renderer 分离，共享生成 Client、对象栏、错误处理、原语与 CSS tokens。默认阅读缩放，不 fitView 压缩长列文字。对象栏补完整稳定 ID、复用 CopyValue、按需 full 证据、实际事实/核验状态；来源详情折叠，不占主画布。新增文案双语化；刷新新 Revision 清理旧窗口 cursor |

**保留的真实输入边界：** G01 上层位置的固定版本捕获/查询仍未由本轮写入；N02 正式 Fabric/Plane 身份和多类型专用关系投影仍缺，当前网络页明确是已登记规划物理互联/用途过滤，不伪称正式 Fabric 或 RoCE/IB/NVLink 类型视图已交付。Logical/Operational 缺来源时明确能力不可用；它们不阻断规划物理关系。正式 Release 装配与后续 Fabric/Provision 交付继续沿 §14.3 台账推进，不添加全局入库门禁，不把未来生产者开发计入本轮进度。

**集中验证结果：** TypeScript/目标 ESLint 通过；4 个 focused tests 覆盖固定查询范围、稳定选择/返回目标、显式角色不由名称推断、真实父链/边界节点不混入主位置窗口。真实 API 浏览器使用 test-b300 的固定 Revision `275c9e44-b611-4640-95f0-8347b63e1a98`：1440×900、1920×1080，网络开关前后位置不变、矩阵→精确成员、Rack→Server×Leaf、刷新恢复、Global→Network 位置范围→返回原局部、Network 实际设备展开与双端配对。一次集中流程零 pageerror、零 ReactFlow 警告、全部 Topology 请求 200。未改项目数据、未执行外部 AI、未重新审查 GPU 模型或生成契约。

**开发环境样本而非生产 SLO：** 本次首屏至矩阵可操作约 3077ms；采集到的请求含传输约 162–1762ms、响应约 2–76KB；网络对象窗口 27 个对象（不等于镜头内可见数），末次全局 DOM 1052、JS heap 约116MB，无页面横向溢出。独立布局 CPU、纯渲染时间、进程峰值内存及大规模档位未测，不宣称性能预算/SLO已通过。后续性能工作应针对确有耗时的查询/渲染，不截断工程数据换速度。

截图和原始只读浏览器结果保存在 `/tmp/keel-topology-projection/planning-*.png`、`planning-check.json`；它们证明本轮指定真实流程，不代替用户对最终设计效果的验收。纯位置分层测试使用独立测试对象，不进入生产数据路径；真实项目缺父链时没有注入虚构 Region/Pod。

本轮无 OpenAPI/schema/migration/CMDB 权威模型变更。原 Cabling、Trace、Rack 路由与业务保留。后续先由产品审核这两页当前表现；输入契约缺项已有台账，不借页面整改重做其他模块。

### 16.1 用户纠正后的首页：实际层级优先，矩阵按需核查

用户明确当前项目只有 Data Center → Rack，不应把不存在的 Pod 或“上层位置未登记”作为主视觉。本次覆盖 §16 中“首页 inline Rack×Leaf”的表达决策：默认首页为机柜与柜内已登记设备索引；只在实际返回 datacenter 父链时绘制其边界，跳过不存在的中间层级。无上层投影时仍直接展示机柜，不新增资料门禁，不从设备名称构造 DC/Pod。示意位置不表示机房坐标，设备 U 值直接使用 placement_preview。

- Rack 标签选择稳定 rack CI；设备条目选择稳定 asset CI；只展示实际落位预览，preview_partial 的机柜保留“全部设备与连接”入口。首页不重复每柜 GPU/Server KPI。
- 选中机柜时独立以该 rack root 调用正式 Q1，展示其真实对端、精确连接数量和成员引用；不能用首页的连接分页代替该柜关系。真实边界机柜可补入关联层；原窗口机柜顺序不随选择变化。连接沿机柜间通道绘制，无选中机柜时不堆叠全项目连线。
- Server×Leaf 矩阵在“核查连接”中调用 Q2；成员继续经 Q3 按固定 Revision 和生成该引用的 rack root 读取。保留设备目录、缺端入口、分页、证据面板、跨工作区导航；新机柜示意镜头 URL 与旧矩阵镜头分开保存。
- 当前 test-b300 固定快照仍不含可读的 DC 上级投影；此为既有 G01 数据/投影边界记录，不阻塞机柜与物理连接展示，也不要求用户补 Pod。未来只补正式位置投影，不修改冻结 CMDB 核心模型。

本次仅改前端，无 API/schema/业务规则变更。真实浏览器已走通 1440×900 / 1920×1080、机柜选择、关联查询、矩阵成员及返回概览，无 pageerror；TypeScript/目标 ESLint 验证。截图 `/tmp/keel-topology-projection/rack-map-*.png`。不宣称整个五视图或生产性能已验收。

### 16.2 Network：角色骨架、正交通道与按需成员

用户进一步明确禁止无限扇出、线穿节点、标签覆盖、不同事实层混画。本轮依照 topology.md §4.2、§14.1 和 TOPOLOGY-FIVE-WORKSPACES.md §3.2 修改 Network：

| 设计要求 | 当前展示与行为 |
|---|---|
| 先骨架后连接 | 取消首次自动展开 Spine；角色与位置分组只取 Q1，单列实体排列，现有角色仍可点击按需展开。没有完整 Fabric 身份时不冒充单一 Fabric。 |
| 正交路由 / 固定锚点 | XYFlow 左右固定锚点；相邻层走列间空白通道，同层走侧方通道，跨越中间层走全部节点上方。Host 取消两列错位，避免连线穿过同层另一列。 |
| 语义分隔 | 总览只绘制当前选择的 network_scope + fact_state + media_type + technology 类别。不同类别保留各自服务端 bundle/成员引用并可在选择区切换，不作为同一束合并。兼容束可共用呈现通道；共线路段、分叉与转弯不创建网络对象或推导额外邻接。 |
| 按需展开 | 概览显示兼容服务端束；显式选择束/设备或展开角色后，画布聚焦当前确切束并保留其余骨架上下文。全部当前窗口束保留在共享 Select/目录，可逐一核查，不截断成员数量。 |
| 无标签碰撞 | 从总览边线上移除标签；两端名称、准确 Connection 数、事实层、已知介质在独立选择区展示，成员由 Q3 固定版本分页。 |
| 非带宽编码 | 图中线宽不随记录数、速率或流量变化；planned 虚线、expected 点线、observed 实线、verified 加重实线，选中事实层同时有文字。不存在的运行证据不伪造。 |
| 局部双端 | “核查双端”直接打开真实 A/B 端口配对；原局部成员图改为每条 Connection 一行并对齐双端，保留真实 CI/Port/Connection ID，消除去重后节点错位导致的交叉。重复出现的端口只是同一稳定 ID 的逐条展示，不创建新端口。 |

仅参考公开展示方法，不引入新图形库：Cisco Nexus Dashboard Insights 的网络上下文/设备下钻；yWorks Hierarchical Layout 的分层正交路由；React Flow Multiple Handles 的稳定锚点。链接分别为 https://www.cisco.com/c/en/us/td/docs/dcn/ndi/6x/articles-651/ndi-topology-ndfc.html 、https://live.yworks.com/demos/layout-features/hierarchical/ 、https://reactflow.dev/examples/layout/elkjs-multiple-handles 。未安装 yFiles/G6/ELK 或修改既定组件栈。

真实 test-b300 浏览器返回 17 个总览 bundle 图元，选择→双端分页数据正常，零 pageerror、零 Topology HTTP 失败；截图 network-modern-1440.png / network-modern-pairs.png。新增一个路由关键路径测试覆盖相邻、同层、跳层通道；TypeScript 和目标 ESLint 检查。本轮不宣称已完成未知 Fabric/IB/NVLink 类型化投影；既有 N02/N09/N10 缺项仍在台账，不改冻结 CMDB 核心或新增 API。

### 16.3 纠正上一轮数据遮蔽：独立 CI、原始角色、真实对端

§16.2 不是网络架构完整验收。本次用户指出的 64 台服务器和 OOB 缺失属实现错误，不能归因于用户资料不完整，也不能用更换线型解释。已定位并修正：

1. `topologyGrouping` 的 `group_by=device` 实际仍把所有 server 聚合为 hosts:rack。现按契约返回每台服务器/交换机的稳定 CI；`group_by=role` 保留为显式聚合查询，网络默认不再使用它代替设备目录。test-b300 的固定版本实际返回 94 个 device：64 server + 30 switch。
2. 查询把 CMDB 原始 `oob-leaf` / `oob-spine` 归一化成 leaf/spine，抹去已有角色语义。现保留 `source_role` 用于资产/分组/双端显示；归一化 role 仅用于已有矩阵轴及明确的角色关系过滤。角色来自该固定版本的 CMDB 记录，不从 Hostname 推断。6 台 OOB 设备以实际 CI 和登记角色独立可见。
3. root 查询先剔除对端资产再 JOIN 连接，导致跨柜/设备边界的真实关系消失。现独立保留授权 Revision 中真实连接的边界端点，主范围组仍由 is_primary 控制分页与计数，对端进入 boundary_groups；不扩大租户/项目授权，不读其他 Revision。
4. 删除默认单一语义类别筛选对其他已登记连接的遮蔽。当前物理端接展示全部已返回的选中设备关联束，分别保留 scope/fact/media/technology、成员引用和数量，不把不同类别合并成一个工程事实；选择束仅高亮，不删除其他关系。
5. 设备范围通过正式生成 Client 的 Q1 获取，摘要分页按显示预算读取，无全量端口/Cable 下载。全部设备使用稳定 CI 排布，服务器不再由不透明“主机组”代替；原生滚动与角色索引使后续行可达，URL 恢复设备和角色位置，保留真实搜索高亮、双端、成员和唯一详情栏。

**对用户最新 §4.1–4.6 的真实状态：** 当前接口 `TopologyNetworkScope` 只有 key/label/state/source_refs，没有正式 Fabric/Plane 类型和成员投影。登记角色 oob-leaf 能证明角色，不能单独创造 fabric_id 或逻辑连通。因此本次提供的是可确认的规划物理端接与角色组织，不能称作已完成 Ethernet/IB/NVLink/Storage 类型适配。受影响的类型专用实现暂停在契约边界，沿用 N02/N09/N10 台账：需要在既有 scope/context 契约补充稳定 Fabric/Plane 引用、明确类型、成员对象/端口、事实层和固定版本来源，再提供对应正式投影；不另造 Topology API，不改冻结 CI/Relationship 模型。Logical/Operational 继续显示实际缺项，绝不以 Cable 推导 VLAN/VRF/FIB，不将未来 Fabric/Provision 数据源作为当前 Planning 漏项。

**实际验证：** 固定 test-b300 Revision，浏览器断言 64 server、30 switch、其中 6 个 OOB 名称对应的已登记 CI 均存在；设备选择 OOB 后取得 24 个真实关联束并能读取双端成员；零 pageerror / Topology HTTP 失败。API `group_by=device` 为 94 个独立设备；单设备 root 查询保留实际边界对端。TypeScript / 目标 ESLint、一个角色保留/路由空隙测试通过；既有后端集成用例增加 device 粒度断言，但未重复执行整个 CMDB 集成大套件。截图 network-ci-overview.png、network-ci-servers.png、network-ci-oob-pairs.png。本轮修改只读查询投影和前端；无业务事实写入、契约生成、迁移或 CMDB 核心模型变更，不宣称网络架构完整交付。

### 16.4 Planning Network Architecture implementation closure (v1.2)

This section supersedes the single-device default and partial-design claims in §16.2–16.3. Default is now **Architecture Overview**; **Device Connections** remains a drilldown. Network-specific rendering, pure layout/routing, aggregation queries and canonical facts are separated. No global Design System replacement, competing renderer, CMDB model migration, external AI call or production fixture was introduced.

| Required behavior | Delivered mapping |
|---|---|
| Fabric/plane-driven expression | `TopologyNetworkScope` v1.2 supplies type, classification basis, support, nullable Fabric ID, independent protocol/technology/purpose and source references. Ethernet, IB, management, storage, custom and unknown use their own role adapters; NVLink has a separate canonical hardware view. The selector contains actual returned scopes only. |
| All source devices, no opaque host substitution | Default role/rack groups embed canonical asset previews with stable IDs. test-b300's 16 actual rack containers expose all 64 server markers, plus 30 switch markers including all 6 OOB devices. Rack headers use captured parent CI; no Pod or location guess. Device mode retains independent CIs. |
| Semantic bundles | Server aggregation keeps network scope, fact layer, compatible media/technology and exact endpoint groups. Incompatible or unresolved multi-purpose memberships remain separate; multiple purposes alone do not invalidate a Cable. Internal bundles remain inspectable instead of drawing fake self-loops. Full counts, scoped member refs and independent cursor windows are retained. |
| Readable flow | Deterministic columns/role skeleton, compact rack markers, responsive 2/3 rack columns, orthogonal corridors, stable per-bundle anchors and numeric Connection badges outside node bodies. No fan curves, bandwidth/health inference or full-port graph. Count labels have endpoint/fact tooltips and directly open exact pairs. |
| Management context | Explicit OOB roles remain OOB infrastructure; business switches and servers reached through management connections become managed endpoints in that context. Their canonical IDs/original roles are unchanged. No inferred VLAN or traffic direction. |
| Bipartite / evidence | Paginated exact A/B device/port pairs, local member links and member inventory share the same Q3 selector. Per-Connection local rows align endpoints; no Cartesian links. Existing unique inspector handles asset/port/connection evidence and canonical hardware component/relationship evidence. |
| Source/URL correctness | Project route, authorization version, fixed CMDB Revision, network scope, visual mode, selected CI/group, member-root binding and cursor windows are preserved. Scope changes clear old bound cursors. Search highlights actual API-returned IDs and keeps other context; selected previews locate by stable ID. New contract cache version prevents stale pre-v1.2 payloads during deployment. |
| Boundaries | Source stages remain Planning / Network Implementation / Installed; later unqualified producers stay unavailable. Snapshot/permission/errors use the shared states; missing geometry/role/type does not block existing physical records. |

**Focused evidence:** Go HTTP types and TypeScript client were actually regenerated; a standalone Go Topology client was generated and compiled. Backend descriptor tests and six focused source/selection/role/layout tests passed. The 23 existing projection contract cases passed, and a real returned aggregate payload passed JSON Schema validation with format checks. The real response has 20 presentation groups + 94 distinct asset previews = 114 objects under the combined 200 budget, with all 64 server CI IDs. Real browser workflow covered overview, exact members, OOB scope, device focus, endpoint pairing and both desktop sizes; zero page errors or failed Topology responses. Geometry audit of the current overview found 36 orthogonal paths, zero node-interior crossings and zero clipped server labels. Screenshots and raw checks are `/tmp/keel-topology-projection/network-final-*.png`, `final-role.json`; these are review evidence, not a claim of production SLO or future hardware certification.

#### Remaining source requirements for supplementation (not new display gates)

| Data requirement | Current test-b300 evidence | Bulk enrichment/producer owner |
|---|---|---|
| Formal Fabric/Plane identity and membership | No captured formal Fabric reference; `fabric_id=null`. OOB has explicit reviewed-role evidence only. | Future approved planning/Fabric source must supply stable membership/reference; do not manufacture a Fabric from role/purpose/hostname or change frozen CI identity. |
| Business plane purpose/protocol/technology | 1024 physical records remain unclassified; 96 OOB-role-related records are separately traceable. Connection technology is unknown in the supplied revision. | Kickoff P5/CMDB enrichment by interface/port group and reviewed engineering context; use existing `network_purpose` / Connection technology fields. No need to hand-edit every Cable or overwrite accurate endpoints. Model templates only supplement expected facts. |
| Logical network facts | No approved VLAN/VRF/VNI/Subnet/ASN member projection in this revision. | Approved planning/Fabric inputs and corresponding canonical projection; retain explicit unsupported layer until supplied. Cable is not logical reachability. |
| Operational / lossless-network evidence | No qualified LLDP/FDB/ARP/FIB, PFC/ECN/queue or interface operational observations. | Fabric producer, with scope, source, time and Revision. Future lifecycle, not unfinished Planning UI. Never claim healthy/RoCE-lossless/validated from cable quantity. |
| NVLink domain / physical GPU and HCA identities | Current project is planning assets/ports/Cables; no captured planning NVLink relationship/domain set is asserted. | Canonical GPU/NVSwitch/HCA component identities and actual typed relationships, plus explicit domain/subnet membership where applicable. Existing hardware reader preserves true IDs/provenance and paged partial status; no expected-template-to-physical-CI conversion. |
| Published Release assembly | Current preparation reads pin the actual CMDB Revision. Existing formal published-release reader assembly is a separate previously recorded producer dependency (D03). | Kickoff publication/consumer assembly; do not bypass validation or label preparation as a published/as-built delivery. |

These entries are concrete follow-up input/projection references for supplementation; they do not authorize expanding into Fabric/Provision implementation or another CMDB schema. No future producer stage is counted as current Planning UI work.


## 17. Rack-first Planning delivery — 2026-11-13

User approved implementation against the 8080 demo interaction and the existing Rack Consumption Contract, replacing the previous rack presentation rather than adding another asset product.

### Engineering/data changes

- Read-only Topology OpenAPI v1.3.0: dedicated `/topology/context`; exact Node port/physical-component counts; Rack registered-GPU/port summaries; selected-device paged Port summaries and explicit Interface mappings. Same CMDB IDs, fixed Revision, server authorization, existing Q1–Q5 semantics and cursor binding. Generated aggregate Go HTTP models and TS client updated; standalone Topology Go client generated/compiled. No frozen CMDB model/schema changes.
- Reworked shared SQL execution: narrow captured-member joins, applicable CTE inlining, selected-device root for Port counts, summaries before payload expansion. Removed repeated network scope catalog computation from every data response. Migration00048 creates correlated revision-member statistics and ANALYZE only; existing relevant period/version tables were ANALYZEd. Statistics repair and join shape are both necessary evidence; this is not a claim that HTTP payload size caused the old slowness.
- Fixed captured Placement U-validation text: missing captured capacity is `not_evaluable`. A bound model may supply known displayed cabinet U, but does not retroactively assert an old Placement validation passed.

### Rack presentation

Gallery and Room load cursor-paged summaries (24/page); a single Rack loads only its own placements. Spatial/Front/Rear/Dual/Section share a stable device selection, U-sorted tree, zoom/focus/explode and install overlay. Rear/port selection progressively loads exact port capability/config/operational references and Connection/Cable/remote endpoint; unknown actual panel coordinates are an index, not fabricated panel geometry. Right-side Asset, Ports, Parts, Fit, Space, Power and Data tabs keep detail contextual. Expected components remain distinct from physical components. Published model electrical ratings are not actual load. Room is lazy, demand-rendered Three.js schematic; no site coordinates or physical distances are claimed. Placement draft/undo/save/export are local presentation state, never CMDB writes.

### Focused evidence and limits

Real `test-b300`, Revision `ae6d29df-5f7b-4470-a940-fc9ed708c818`: 20 racks,64 servers,30 switches,2240 ports,1120 Connections. Validated real Context/Gallery/detail/ports/exact-port/members/network/matrix payloads against the current bundled JSON Schemas. Summary equals selected rack detail, port count equals exact members, paged port lookahead does not leak an extra interface, Network bundle sum remains1120 and Matrix server axis64. Source records were not rewritten, and no synthetic dataset was substituted.

Development samples after query/statistics changes: initial idle sample Context196ms/Gallery776ms/detail129ms/ports171ms/connections138ms; final batch during frontend restart/dependency compilation had121–2819ms API responses. Actual response sizes2.5–124KB. The first rack workspace was usable in approximately3–6s in these development runs. These are samples, not latency percentiles or a ten-thousand-connection production SLO. The current dataset is1120connections. Rendered source membership is complete within its explicit paging windows; performance is not achieved by selecting the first50facts.

Full physical dimensions/rail coordinates,0U/full_depth,actual breakout/panel anchors,power Outlet connections and qualified future producer facts remain the existing Rack Contract§12 gaps. Main display uses all known Planning identities/placements/connections without adding those gaps as import/display gates. Formal published Release assembly remains the previously recorded producer wiring; preparation is not labeled published/as-built. Other four workspaces reuse improved read execution/context without a product redesign in this task.

Browser acceptance additionally covered1440×900 Spatial/Rear/Dual/Section/Gallery/Room and1920×1080 selected-device/Expected composition. Local draft move/save/undo,SVG download,exact Port URL reload and a real Connection endpoint jump to remote rack/device passed. English labels switched successfully. Successful final workflow checks recorded no page errors or failed Topology API responses. Development-container Three.js dependency synchronization and Vite restart were necessary deployment steps, not source-data failures.


### 17.1 User-directed 8080 rack canvas replica

The earlier774df48 delivery did not meet the reference's canvas visual quality or Cable drawing interaction. Replaced RackCanvas's white blocks with the supplied demo's cabinet rails/grid,blue-grey servers,teal switches,violet selection,parallel rear reference plane,paired front/rear and open Section grammar. Scoped drawing CSS does not replace shared app tokens/controls. Actual52U/planning identities and model/placement facts remain authoritative; demo42U/synthetic quantities are not imported.

Canvas now receives exact Q3 Connection/Cable data for selected Port or Connection. Device-level guide anchors,orthogonal association line and a real remote Rack/Asset/Port entry are interactive across Front/Rear/Dual/Spatial. Selecting the line opens that Connection; changing projection preserves identity. Unselected cached members must not produce an arbitrary line. Per-device port page and exact selected-port lookup are reused with the information panel; no whole-project endpoint download. Pan/zoom/fit/focus/explode/side reference,U selection and locally isolated placement draft remain presentation actions. Exported SVG carries computed fonts/materials/strokes. Unknown actual geometry/port anchors remain schematic rather than a display gate. No API/schema/CMDB fact changes in this follow-up.

Focused follow-up acceptance: all five drawings,pan/fit/focus/explode/side controls and same Cable across projections were exercised against test-b300. Real guide→Connection selection→remote Rack/Port navigation,computed-style SVG export and1920desktop passed with no page/API failure in the endpoint workflow. Pointer draft half-U snap/undo/keyboard move were verified without a CMDB write. TypeScript/Vite build and targeted ESLint passed; large bundle warnings remain. No API/schema migration or future producer work in this replica.


### 17.2 Rack module bug audit and fixes — 2026-11-13

Audit followed rack-visualization.md§4.1–4.3/§5 and Rack Consumption Contract§14/§14.1. Current approved drawing palette,aspect ratio and16px/U reading baseline preserved. No API/schema/CMDB writes or future producer requirements added.

| ID | Actual defect / root | Applied fix |
| --- | --- | --- |
| R01 | Search effect replayed stale local input after browser Back,including a Back that cancels a pending Router render. | Debounce only explicit edits; cancel pending edits on query change/unmount; restore input from actual URL on popstate. |
| R02 | Initial implicit Rack→explicit URL Rack changed QueryRacks component key and discarded unsaved draft; changing racks also retained the prior device-search filter. | Workspace lifetime follows project+Revision; actual RackCanvas keyed by Rack; draft snapshot stays Rack-scoped; device filter resets on a different rack. |
| R03 | After Save→Undo to original position,empty draft could not be saved; simple clicks/invalid moves created phantom undo entries; storednull/array could crash map usage. | Compare current/persisted snapshots,allow saving cleared state,lazy-load typed numeric local draft,and add drag history only at first accepted movement. Local browser data only. |
| R04 | In draft mode,Dual rear click was treated as Front because pointer-up checked only globalmode. | Preserve clicked face in pointer transaction and open the corresponding detail tab. |
| R05 | Stale owner overrode an explicitly selected Asset CI,showing a different device despite correct URL selection. | Explicit asset selection takes priority; owner resolves Port/Connection/Component contexts only. |
| R06 | Incoming endpoint jump omitted owner/Port; outgoing navigation retained old network/mapping/trace cursor; Trace always started at A even when inspecting B. | Carry exact endpoint identity,clear incompatible presentation selectors,and start from selected/current-device Port. Port/Connection pagers have distinct accessible groups. |
| R07 | Empty project left disabled detail query pending forever; Context/Gallery/detail loading placeholders stacked. | Explicit no-rack state and one active-workspace loading area;403 and other error states remain visible. Empty Room does not instantiate a fake scene. |
| R08 | Room drawing buffer scaled with devicePixelRatio but canvas CSS dimensions were not constrained,misaligning labels/picking on Retina. | Canvas CSS matches host dimensions while buffer retains capped DPR. |
| R09 | Room selection was private component state,lost on refresh,and Rack key changes recreated the scene/camera. | URL Rack ID controls selection; project/Revision lifetime preserves the scene during selection; opening workspace still uses the same stable rack. |

Focused regression file:`tests/topology-rack.spec.ts` uses opt-in `TOPOLOGY_UI_FIXTURE` for an authorized read-only representative project/session. Tests never submit CMDB commands. Real test-b300 workflow covered search/Back,implicit Rack selection retaining draft,save/undo/clear/reload,malformed local draft,stale owner,dual rear click,seven detail tabs,exact Cable,port-page next/reset,SVG download,remote Rack/Port→physical trace and device-search reset. Empty and403 cases are explicitly browser-intercepted responses,not fabricated production facts. Room at DPR2 verified CSS/buffer sizing,URL reload and scene retention,then returned to the same rack workspace. All three focused scenarios passed in their relevant runs; no broad CMDB/GPU invariant suite rerun. Screenshots were inspected from Playwright output; production10k-scale latency and future source completeness are not claimed by this audit.

## 18. 物理布线 / 链路追踪：Demo 交互与正式查询闭环（2026-11-13）

本轮范围是 Planning 的这两个工作区及其与机柜空间的往返。依据 `10-topology/topology.md` §4.3、§4.4、§6，`TOPOLOGY-FIVE-WORKSPACES.md` §3.3、§3.4、§7、§14，Rack 契约的稳定 ID/按需消费边界，全局 Design System / Component Stack，以及共享输入查询契约§12–§15。8080 Demo 只提供视觉/交互基准，未复制其合成数据、固定数量或虚构健康状态。

| 原始条款 / 对象与动作 | 页面与实现 | 结果及边界 |
| --- | --- | --- |
| §4.3 Connection Matrix；明确行列与精确成员 | QueryCabling：Server×Switch 默认、其他已批准轴可切换；独立行列游标；固定表头；位置/名称/连接数由服务端完整排序后分页；单元格按介质/技术/用途类别保留 selector | 单元格→BioFabric→Inventory 保持精确成员；included / total / excluded 与可见窗口分别统计；不把空格解释成空闲或断线。回到矩阵概览时清理端口/设备/单条记录的检查筛选，不留下标签与查询不一致的状态。 |
| §4.3 BioFabric；唯一 Port 行、Cable 列/组 | §18.1纠正：按唯一Cable选最多24列；唯一实际Port为行；同Cable多Connection不增列，多组端点不拼线；固定标签、独立端点操作和精确成员表 | 不把交叉当关系、不把同 Cable 的独立段串成未登记路径；无 Cable 保留 Connection 身份。逐页展开完整集合，不截断统计。 |
| §4.3 Port Panel；登记端口而非当前连接页 | 搜索式共享 Command/Popover 设备选择器；Q3登记端口48/页；显示真实类型、速率能力及完整匹配连接数；选端口查看精确端接 | 端口数量不来自名称或当前 Cable 页。面板明确是编号示意；能力未知不猜型号。当前样例多数 Port 类型/速率能力尚未知，属于上游补齐项。 |
| §4.3 Inventory、排除项、导出 | 精确 Connection/Cable/asset/port/member 筛选；包含矩阵外和缺端入口；记录25/页；导出显式按200/页遍历当前筛选，支持取消 | 不把首25条/首50条冒充全部，也不为了画图预下载全项目。保存/恢复只保存视图偏好，不写事实。 |
| §4.4 Metro Route；真实端口、缺端、多候选 | QueryTrace：设备/登记端口选择→开始；端口→物理端接→对端；无记录仍显示真实 origin；多候选显式选择；停在端口边界 | Q4 origin 采用同 Revision 的 canonical Port/Asset/location；不存在端口404和已存在但无记录区分。没有默认首候选、交换机穿越或图 BFS。 |
| §4.4 Tree / Table | Tree 是起始设备的独立端接，单独分页；Table 展示两端、介质/长度、事实/核验、记录/有效时间、观测缺口；完整原始证据按需读取 | 实际与规划不混淆；证据不占主画布；支路不暗示下一跳、备路或影响。通用 Freshness/运行观测投影尚缺，不用记录时间替代观测时间。 |
| §7 共享范围、版本与跨视图交互 | state.ts 使用规范项目工作区路径；携带稳定 Rack/Asset/Port/Connection ID；清理旧游标；安全 return_to；URL刷新恢复；Escape关闭统一面板 | 真实 Matrix→Cable→Trace→Rack→返回、同 Port 和固定 Revision 已在浏览器通过；旧的 `/racks?view=trace` 路径错位已修复，Sidebar 正确选中。 |
| §14 执行与性能 | 只查询当前显示模式；矩阵/成员/端口独立分页；固定Revision窄列资产、落位和端口索引只计算一次；Interface/Port用途按类型建一次索引，精确筛选先于宽字段展开 | 不创建新资产库/新框架/域迁移；没有按样例名称、64台或设备连接模式写规则。 |

正式 wire 增量为 Topology OpenAPI v1.4（原有 operation）：Matrix order_by 和轴位置/排序元数据；Q3 cable_id；Q4 root_id 文档化及 typed origin。Go HTTP / TS 产物已生成，独立 Go Topology Client 已实际生成编译。冻结 `cmdb.yaml` 哈希仍为 `dc4fd1b40cfa8e5db13d31f4e731e5c827e2decdcb0b53040bd138c59f7ce7c9`；无 CMDB 核心/数据库 schema 变更。范围、版本、成员、空值规则继续沿用既有契约。

验证：新增 `tests/topology-cabling-trace.spec.ts` 两个只读场景，分别覆盖真实浏览器四模式/CSV/刷新/跨视图及真实API游标、计数、Cable/Port精准筛选、origin、404和跨项目边界；通过。既有机柜主流程回归通过（约41秒，不重跑全 CMDB/GPU 模型）。23个已有Schema正反例、Go cmdb/httpapi包测试、独立Go客户端编译、TypeScript/目标ESLint/前端生产构建通过。OpenAPI有效，保留原有31个条件Schema lint警告；前端保留既有大chunk警告。一次发布启动与浏览器会话请求抢跑导致的失败在服务就绪后复测通过，未增加产品重试门禁。

真实样例仍为 test-b300 固定 Revision `ae6d29df-5f7b-4470-a940-fc9ed708c818`：1120 Connection、2240 Port、64 Server、30 Switch。实际执行计划的关联查询约1847ms→54ms，Matrix轴页约142–206ms，9端口查询约107ms，集合和分母未缩减。用途索引优化后的完整关联查询约54ms。这里只记录本机样例实测，不宣称万级、并发或生产P95/SLO已达成。

真实浏览器截图（1440×900及1920×1080）：[矩阵](qa/topology-cabling-trace/cabling-1440.png)、[BioFabric](qa/topology-cabling-trace/biofabric-1440.png)、[Port Panel](qa/topology-cabling-trace/ports-1920.png)、[Metro/Tree/Table](qa/topology-cabling-trace/trace-1920.png)。

保留缺项：合格FIB/VRF/AF/方向/时间窗口来源、明确patch-through、通用Freshness/Conflict投影、真实面板几何仍由所属领域后续补齐；当前样例 Cable 介质和 Port 能力未知不从料号推断。当前真实样例没有覆盖所有缺端/多候选/零连接组合，不把浏览器正常路径验证冒充所有源状态的现场验证。Fabric/Provision生产者尚未交付仅作依赖记录，不作为Planning绘制门禁。本轮不开发这两个未来周期。


### 18.1 BioFabric 设计偏离整改

上一版的“同Cable独立Connection段列”不符合原始设计；之前只验证BioFabric可渲染/切换，验收不充分。本次按topology.md§4.3重新修正：唯一Port行/唯一Cable列、固定端口标签、列编号与原始成员表、端点独立选择、缺端局部问号；图表按设备/矩阵单元格/实际范围加载。端点选择只更新统一对象选择，不再悄悄把owner写成筛选改变整个图。

Q3新增兼容的view=cables（Topology1.4.1），复用同一成员筛选SQL。服务端先分页24个唯一Cable，再按列读取最多4个成员预览；额外成员明确标识并按独立游标下钻，多组端点不拼成一条路线。无Cable的真实Connection保留独立标识。普通Q3、Trace及Matrix成员接口共享筛选语义，固定Revision/授权不变，CMDB核心及数据库schema不变。

新测试`tests/topology-biofabric.spec.ts`覆盖同Cable多成员、同名不同ID端口、A/B反转、缺端和部分预览，以及真实设备范围的唯一列、横向滚动标签固定、端点选择不改范围、列成员精准读取与URL恢复。相关Cabling/Trace浏览器和API回归通过。实际1120线缆样例的24列查询约221–318ms/155KB，未宣称万级生产SLO。截图沿用本节BioFabric链接并更新为整改后的真实界面。版本1.4.1及字段语义见共享契约§16；不再用上一版实现解释覆盖设计要求。

## 19. Global / Network Planning 重构（2026-11-13）

依据：当前归档 `10-topology/topology.md` §4.1/4.2、§6/§14，五工作区规范§3.1/3.2及查询/规模要求、Rack消费契约的稳定ID/版本边界、共享契约§12–17，以及全局Design System/Component Stack。独立`topology(1).md`未归档，不声称已读取。用户已明确无Pod时按实际位置层级消费，不造Pod。

| 原始要求 | 当前落地 | 验收/界限 |
|---|---|---|
| Global最低密度、位置与关系分开 | 实际Rack轮廓/摘要的确定性位置图，选中后局部矩阵/目录；关系层显式开启 | 默认无端口/连接/矩阵请求。当前数据仅Rack级，不能伪造DC/Pod或现场平面坐标。 |
| 局部矩阵、聚合成员 | Server×Leaf双轴独立分页，单元格/位置关系束→精确Q3成员 | 同Revision、稳定CI/Port/Connection/Cable；计数不以预览页代替总量。 |
| Network结构先于连线 | 实际角色/类型骨架、正交语义束、服务器按实际Rack渐进展开、完整分页目录 | 不硬套三列/Spine–Leaf，不按名称判网络类型；角色组边界不是实物节点，绘制不得暗示某行交换机与某柜一一配对。 |
| 网络平面与事实分层 | 真实用途/角色/技术范围及计数；物理、逻辑、观测分开 | 未分类保持未分类。OOB独立存在；无合格投影的逻辑/观测显示unsupported，不推导VLAN/VRF或运行健康。 |
| 双端核查 | 选束→Bipartite真实端点配对/记录表、分页、设备/端口统一详情 | 不生成笛卡尔积；A/B不是流量方向。完整证据只在选中对象后读。 |
| 性能与逻辑正确性 | 两个专用API/SQL内核，轻context，窄列一次索引、分页后富化，取消旧范围请求 | 修复按柜展开SQL非法聚合500、目录落位证据过载、跨视图成员被默认平面覆盖、翻译资源漏注册、异步挂载后宽度观察失效及列表页脚重叠。 |

API：Topology1.5新增`/global`与`/network`正式operation，复用原生成Schema；旧subgraph保留其他视图兼容。Go/TS生成代码同步，独立Go Client可生成并编译。数据库与冻结CMDB核心未改。查询参数、计数和窗口定义以共享契约§17/OpenAPI为准。

当前真实样例：20Rack、64Server、30Switch、1120Connection。默认未分类网络包含64Server+16Leaf+8Spine、1024Connection；OOB另有96Connection，不能将6台OOB交换机的排除误报为数据丢失。按柜展开仍包含同样的64Server和完整1024Connection。SQL实测Global约16ms、Network约138ms、按柜约92ms；执行计划确认Global不扫描Port/Connection表。HTTP样例耗时/字节及实际截图见`docs/qa/topology-overviews/`；未宣称万级/并发SLO。

保留供后续补录/领域读侧开发：
1. 当前Captured Revision没有DC/Region/Pod强类型上层位置投影；Rack可正常展示。需要所属CMDB查询契约补齐后再按真实层级展开。
2. 实际Fabric/rail标识与逻辑成员、Subnet/VLAN/VRF/VNI/ASN，及运行观测/Freshness读侧尚不完整。用途/角色范围不是正式Fabric身份；不在Topology造另一套网络事实。
3. 当前样例多数介质/技术未知。按未知类别聚合并保留精确成员，不能由料号/设备名自动补事实。独立NVLink硬件读侧保留，IB/Storage的逻辑和运行层须有对应真实投影才展示。
4. 仓库没有单独命名的`NetworkDeviceDrawer`；复用现有唯一Workspace对象/证据面板，不新造竞争抽屉。
5. Fabric/Provision后续生产者及原Rack契约§12缺项沿原记录，不计为本轮Planning新增业务任务。

本轮验证：Go cmdb/httpapi编译/测试；独立Go Client实际生成并编译；23个Schema正反例；TypeScript、定向ESLint、生产构建；2个布局语义测试；真实Global/Network浏览器流程（含Sidebar跨视图成员、URL刷新）；已有Cabling/Trace的2个API/UI回归通过。修复末次目录落位标签遗漏后，用真实API单独核对实际rack_name及响应大小。旧的大JS chunk构建提示仍在，不作本轮全站拆包重构。

真实浏览器证据：[Global1440](qa/topology-overviews/global-1440.png)、[Global1920/局部关系](qa/topology-overviews/global-1920.png)、[矩阵/成员](qa/topology-overviews/global-local-1440.png)、[Network1440](qa/topology-overviews/network-1440.png)、[Bipartite1920](qa/topology-overviews/network-members-1920.png)、[按柜展开](qa/topology-overviews/network-racks-1920.png)、[OOB](qa/topology-overviews/network-oob-1920.png)。[HTTP字节/耗时、DOM/堆采样及SQL计划摘要](qa/topology-overviews/metrics.json)。堆采样是浏览器暴露的单时点值，不是峰值内存；当前未独立测量GPU绘制耗时或生产并发P95。

目录真实12节点响应从约221KB降至26KB，同时补齐Captured Rack名称，避免已有落位被前端误显示为“未落位”。此优化不删除资产、不减少集合总量、不隐藏完整证据访问。


## 20. Kickoff Planning 补录计算对齐冻结契约（2026-11-13）

本节记录Kickoff补录规则`topology-preparation-v5`，不修改Topology 1.5.0、CMDB模型、五工作区或Rack 0.2.0契约。依据共享输入契约§12–17与Rack消费§3、§5、§8、§10、§12。`ready`只表示当前确认范围通过本轮Planning差额检查，不代表正式Release、后续生产者或全部未来能力完成。

| 冻结要求 | 本轮实现 |
|---|---|
| Cable不是需落位设备；统计不能把查询排除当成员不存在 | 检查从捕获的资产类型识别Cable并跳过设备规则，消除`REVISION_MEMBER_MISSING`误报；不缩减项目目标集 |
| 缺某类输入只影响对应能力 | 不再因任一服务器/交换机零端口全局阻塞；未提供来源端点不要求用户凭空补写。缺柜高/落位/角色继续局部提示，已有规划可读 |
| 固定Revision与精确集合 | 端口按已确认、已入库且`committed_at<=manifest.known_at`的来源端点与捕获端口名字集合求差，优先已解析的稳定Asset ID，旧来源仅用已解析目录的唯一精确别名；型号模板不生成端口实例 |
| 来源入库闭环 | 仅已确认来源纳入比较，按来源任务汇总尚未入库及回执CI未被快照捕获的数量，按所选工作区适用类型筛选；排除显式移除的关系。继续既有采用/入库任务，不开旁路写CMDB、不把未确认识别记录当事实 |
| 几何与身份一致 | 与冻结机柜摘要采用同样的Placement捕获柜高/型号与绑定回退口径；几何版本冲突独立提示，不替换原绑定/安装。落位表单优先稳定Rack ID，名称只作旧来源辅助 |
| 领域/投影缺项不是用户输入 | 上层位置、正式Fabric/逻辑/运行投影、机柜高级几何/供电读侧分为3个`contract_unavailable`说明组；不计入人工unknown/warning/blocking。详细缺项仍沿Rack§12，不追加新必填字段 |

性能边界：捕获端口按owner批量聚合一次；来源差额仅传成员UUID和窄列统计，不下载项目全量工程详情到浏览器。沿用原持久任务/200条成员批次与固定快照捕获，没有重构冻结查询或声称万级生产SLO达标。

验证：独立库`TestTopologyPreparationFrozenContract`覆盖Cable、已有部分端口仍缺来源端点、未确认/晚于快照的来源不参与建议、选择Global不增加未选择的关系任务、来源待入库/回执差集、能力项不阻断及计算/读取计数一致；原`TestReviewCommitTransaction`通过，覆盖采用/入库和持久补录任务；CMDB适用缺项单测通过。定向ESLint、TS检查、Vite构建通过，既有大chunk提示保留；测试库均清理。

当前环境test-b300实际计算任务`01a1d59f-70e8-701e-919a-0d9edfd31c6c`成功，1234个项目对象，固定Revision `e9963b2e-b472-47db-be54-ced40d4fea45`：人工项0、阻塞0、能力依赖3。只新增准备任务/不可变快照与检查记录，没有运行AI识别、采用或事实写入。1440×900、1920×1080真实浏览器验证刷新恢复、固定项目/Revision链接，无pageerror、HTTP失败或页面写请求；[截图1440](qa/kickoff-topology-preparation/ready-1440.png)、[截图1920](qa/kickoff-topology-preparation/ready-1920.png)、[证据](qa/kickoff-topology-preparation/evidence.json)。未发布Release；旧v4检查保留追溯，其他项目需显式重新计算生成v5，不覆盖历史。


## 20. Room 3D 已审核规划空间消费 — 2026-11-16

Topology 1.6.0兼容扩展原分页机柜摘要spatial；字段级定义/来源/坐标边界见共享消费契约§14.2、Rack消费0.3.0§14.2。此前§17的Room仅示意结论由本节更新：已有CMDB规划坐标按固定Revision消费，缺坐标才示意，不能宣称已实测。不同layout_id分别查看，型号尺寸不冒充现场测量；缺尺寸仅外形示意。没有修改核心模型、迁移或引入平行事实API。

真实读验证使用已有隔离QA项目4593bf2a-8cd5-4815-86a7-b73527b01820、固定Revision1f0c9ee8-da7b-433b-8030-d0e4316c22eb；原已入库6柜分属3个独立布局，0坐标、0.7m间距、10×6m房间及0.6×1.222×2.4364m型号外形实际返回。test-b300原固定版本验证无坐标示意回退。仅读取现有数据，未重跑识别/规划/入库。查询新增空间字段由当前机柜页批量读取；不扩大全图、不逐柜查询。Go测试、构建、TS/Vite、定向ESLint与OpenAPI校验通过，截图/结果见docs/qa/topology-room-spatial/。小QA耗时不等于生产规模SLO。

未交付仍包括现场测绘来源/精度与其他坐标生产者适配；沿原G04登记，不阻断已有规划或示意模式。
