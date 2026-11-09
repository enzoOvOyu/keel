# Keel 资产规则标准（Asset Rules & Model Catalog）V1.1

> 本文件是 CMDB Canonical Asset Rules 的权威业务规则，Kickoff 调用 CMDB Domain Service 执行。本规范以用户提供的 Topology-CMDB 字段清单作为“现有消费证据”，结合 GPU 数据中心交付工程实践，定义目标资产规则。不得把现有页面字段直接等同于完整资产规则。

## 1. 目标与边界

Kickoff 的核心职责是：以尽可能少的用户交互，把多来源、非标准、大规模工程资料转换为准确、可追溯、可被 Topology、Fabric、Provision 消费的工程数据。

Kickoff 不建设 CMDB 管理门户、独立数据质量中心、独立变更管理中心、Agent 聊天工作台、可视化规则编辑器、工作流编排器，也不重做已完成的拓扑/机柜图功能。这些是 Keel 的独立产品能力或既有能力。Kickoff 只调用其服务/API，或向其交付数据。

本文件定义的是后端资产规则与型号规则，不要求把每条规则做成前端页面。V1 使用代码化规则/配置化字典即可，不引入通用规则 DSL。

## 2. 规则体系总览

资产规则按六层执行，顺序不可颠倒：

1. **类型识别（Classification）**：判断记录是项目、位置、设备、组件、接口、端口、线缆、网络对象还是配置对象。
2. **身份解析（Identity Resolution）**：建立稳定内部 ID，匹配规划资产、实际资产和外部标识。
3. **型号绑定（Model Binding）**：将品牌/型号/部件号匹配到 Model Catalog 的具体变体和修订。
4. **结构展开（Composition Expansion）**：按已确认的型号模板生成预期组件、槽位、接口和端口，不把预期值伪装成实际发现值。
5. **关系解析（Relationship Resolution）**：建立机柜落位、组件归属、接口端接、线缆、网络和供电关系。
6. **场景校验（Scenario Validation）**：根据 Topology、Fabric、Provision 的真实消费契约检查必需数据，并计算各场景就绪状态。

核心公式：

`可消费工程数据 = 已确认基础事实 + 有来源的型号继承 + 经确认的项目规划 + 满足条件的场景补录`

不允许以“字段填满”为目标；只补下游消费者实际需要且当前缺失的数据。

## 3. 规范术语与数据事实

每项属性必须能区分事实类型：

- `planned`：工程规划值。
- `expected`：由型号/模板推导的预期值。
- `observed`：从设备发现、Redfish、网络采集或现场核查获得的实际值。
- `verified`：经确定性规则或授权人员核实的值。

这些是属性值的事实状态，不是资产生命周期状态。不能用一个字段不断覆盖不同事实。

每项值应尽可能保留 `source_document_id`、`source_locator`、`source_type`、`captured_at`、`confirmed_by`、`confirmed_at`、`revision_id`。AI confidence 仅是候选排序信号，不是可信度证明。

## 4. Canonical 对象及归属

### 4.1 项目与位置

| 对象 | 权威字段 | 规则 |
|---|---|---|
| Project | id, code, name, status | 项目隔离边界；资产和导入批次必须有项目归属或明确的共享目录归属 |
| Site / Room / Row | id, parent_id, code, name | 层级引用必须有效 |
| Rack | id, code, rack_height_u, width_mm, depth_mm | `rack_height_u` 是机柜容量，不得复用设备 `u_height` |
| RackPlacement | id, rack_id, asset_id, u_start, u_height, mounting_face, valid_from, valid_to | 位置是有时间有效性的关系，不是 Asset 的永久身份字段 |

位置规则：
- 统一 U 位方向：从底部向顶部编号；项目若采用其他现场编号，必须显式记录坐标/编号约定，不能静默换算。
- `u_start`、`u_height` 使用 Decimal；仅允许项目/机柜策略支持的粒度，默认整 U，只有真实设备/导轨支持时才允许 0.5U。
- 占用范围统一为 numeric 半开区间 `[u_start, u_start + u_height)`；机柜上界为 `rack_height_u + 1`，整 U 与 0.5U 使用同一算法。
- 同一 Rack、同一安装面、同一有效时间段不能出现 U 位重叠。
- 设备 U 高度优先来自准确的 Model Revision；未知时不得凭设备名称推断，允许暂存规划记录，但阻止需要精确 Rack Elevation 的发布。
- Front/Rear 是安装/观察面语义；不得将 `back`、`rear`、`both` 随意归一化为 `front`。
- 机柜物理尺寸（mm）与前端画布坐标必须分开。`x_mm/y_mm/z_mm` 仅在有明确 coordinate frame 和测量/规划来源时使用。

### 4.2 Asset / Device / Identifier

建议逻辑对象：
- `Asset`：统一资产根身份，平台生成 UUID。
- `Device`：可管理设备实例，如 Server、Switch、PDU、Storage。
- `ExternalRef`：SN、厂商资产标签、外部系统 ID 等标识。
- `AssetBinding`：Planned Asset 与 Physical Asset 的绑定关系。
- `ModelBinding`：设备与 Model Revision 的绑定关系。

规则：
- 内部 `ci_id` 永久稳定；Asset API 的 `asset_id` 是同一 UUID 的类型别名，不使用 SN、hostname、设备名、IP、MAC 或 Rack/U 作为主键。
- 规划资产允许没有 SN/MAC；必须有项目内稳定的 `planned_asset_key` 或由系统生成的 planning UUID。
- SN 是设备级标识，按制造商/设备类别/适用范围建立唯一性约束；不能未经核实地把所有厂商 SN 做无条件全局唯一假设。
- MAC 属于网络接口/功能实例，不属于整台服务器的单一属性。多端口 NIC、BMC、DPU 可能有多个 MAC。
- hostname/device_name 可变；改名不得新建资产。
- 管理 IP 是 IP Assignment，不是 Asset 的身份字段。
- 同一物理设备不能同时绑定多个有效规划资产；同一规划资产在同一时刻不能绑定多个有效物理设备，替换必须有 replacement 关系和历史。
- 未识别型号可以暂存为 `model_binding_status=unresolved`，但不得继承猜测规格；是否阻断场景发布由场景规则决定。

### 4.3 设备类型分类

V1 至少支持以下可扩展类型，不要求为每种类型创建独立表：

- `server`
- `switch`
- `router`
- `storage_appliance`
- `rack_scale_system`
- `compute_tray`
- `switch_tray`
- `power_shelf`
- `pdu`
- `ups`
- `bmc_or_manager`
- `other`

使用 `asset_type` + `device_subtype` + `model_id` 区分类型与具体型号。禁止只根据名称包含 `leaf`、`spine`、`h200` 等字符串决定设备类别或角色。

### 4.4 Model Catalog（型号库）

逻辑结构：
`Manufacturer -> ProductFamily -> ProductModel -> ModelVariant -> ModelRevision`

Model Revision 可关联：
- `HardwareProfile`
- `ComponentTemplate`
- `SlotTemplate`
- `InterfaceTemplate`
- `PortTemplate`
- `CapabilityProfile`
- `PowerProfile`
- `CompatibilityProfile`
- `SourceReference`

型号规则：
1. 品牌、产品系列、产品型号、变体/形态必须分开。
2. `H200 SXM` 与 `H200 NVL` 是不同形态/变体；不得仅用 `gpu_model=H200` 推断系统结构。
3. `HGX H200 4-GPU`、`HGX H200 8-GPU`、`DGX H200`、第三方认证服务器必须可分别表达。
4. B200/B300 HGX、GB200/GB300 Rack Scale 系统分别使用不同的系统/组件模板。
5. 产品参数必须带官方来源、版本/发布日期、适用型号范围；厂商资料不明确时标为 `unknown`，不得编造。
6. 型号模板只生成 `expected` 组件/端口/槽位。真实到货/发现数据必须单独记录为 `observed`，二者差异形成待核查项。
7. 型号修订升级不能静默改变已有项目已发布数据；必须显式升级 Model Revision 并重新计算受影响场景。
8. 同一个 Model Catalog 可被多个项目引用；项目实例不复制一份型号规格。

## 5. GPU 服务器与 Rack Scale 资产规则

### 5.1 服务器基础组成

服务器可具有以下组件，按具体型号模板决定，不假设每台都有全部组件：
- CPU / Processor
- DIMM / Memory
- GPU
- NIC / Ethernet Adapter
- HCA / InfiniBand Adapter
- DPU
- PCIe Switch
- NVMe / Drive / Storage Controller
- PSU
- Fan / Cooling Module
- BMC / Management Controller
- Riser / Baseboard / Motherboard

每个 Component 至少具有：
`component_id, parent_asset_id, component_type, model_id?, serial_number?, part_number?, slot_id?, fact_state, source_ref`

数量字段（如 `gpu_count`、`nic_count`）是摘要/声明值，不替代组件实例。系统必须能区分：
- `declared_gpu_count`
- `expected_gpu_count`
- `observed_gpu_count`
- `registered_gpu_component_count`

这些值不一致时产生规则结果，不允许任意覆盖。

### 5.2 H100/H200/B200/B300

型号库必须能表达：
- GPU SKU 与封装形态（如 SXM、PCIe）。
- 显存类型/容量、功耗配置范围、互联能力。
- GPU 数量和所在 Baseboard/Slot。
- NVLink/NVSwitch 或 NVLink Bridge 关系（仅适用具体平台）。
- CPU、NUMA、PCIe Root/Slot、NIC/HCA 的关系（有资料时）。
- NIC/DPU 型号、数量、端口和固件基线引用。

重要规则：
- H200 SXM 与 H200 NVL 不能共用同一个硬件拓扑模板。
- HGX 4-GPU 与 8-GPU 配置不能只靠 `gpu_count` 临时区分。
- DGX 是完整系统型号，不等同于 GPU 型号。
- 不得推断某个 H200 服务器必然具有 NVSwitch；必须由系统型号/硬件清单证实。
- PCIe、NUMA、NVLink 拓扑只有在官方平台资料、Redfish/设备发现或经过确认的硬件清单支持时才建立；不确定时保留 unknown，不构造虚假拓扑。

### 5.3 GB200/GB300 Rack Scale

必须允许一个 Rack Scale System 由多个物理/可维护模块构成，例如：
- Rack Scale System / Rack Assembly
- Compute Tray
- NVLink Switch Tray
- Power Shelf
- Management / Fabric 组件
- 线缆与供电连接

Rack Scale System 不能建成一台普通 1U/2U Server；Tray/模块必须是独立资产或组件实例，并通过 containment/installation/connection 关系关联。是否独立 Asset 取决于是否需要独立序列号、维护、替换或生命周期管理。

### 5.4 组件槽位规则

`HardwareSlot` 表示可安装位置，至少包含：
`slot_id, parent_asset_id, slot_type, slot_name, position, supported_component_types, capacity, fact_state`

`ComponentInstallation` 表示组件安装关系：
`component_id, slot_id, installed_at?, removed_at?, status`

同一有效时间段同一 Slot 只能有一个占用组件；组件替换保留历史。不得把 slot index 当作组件永久 ID。

## 6. 网络接口与物理连接资产规则

### 6.1 Interface / Port / Transceiver

- `Interface`：主机/网卡/管理控制器的接口或 Network Device Function。
- `Port`：交换机或设备的物理端口。
- `Transceiver`：插入端口的可更换收发器。
- `TerminationPoint`：拓扑抽象端点，引用 Interface 或 Port。
- `Cable`：可识别的物理线缆/光纤组件。
- `Connection`：两个端点之间的物理连接事实。

MAC 归属于 Interface/Network Device Function；一个物理端口可以没有 MAC（例如纯交换端口）。BMC MAC 与主机业务 NIC MAC 必须分开。

端口能力和当前状态分开：
- `supported_speed_bps`：能力集合。
- `configured_speed_bps`：配置值。
- `oper_speed_bps`：实际运行值。
- `admin_state`：管理状态。
- `oper_state`：运行状态。

不得用单一 `speed` 字段混合能力、规划、配置和运行状态。

### 6.2 Cable / Connection

Cable 建议字段：
`id, cable_type, media_type, connector_a_type, connector_b_type, length_mm?, part_number?, serial_number?, rated_speed_bps?, fact_state`

Connection 建议字段：
`id, endpoint_a_id, endpoint_b_id, cable_id?, connection_kind, fact_state, verification_state, valid_from, valid_to`

规则：
- 端点必须存在且属于有效设备/组件。
- 连接器、介质、光模块、端口能力必须兼容。
- `planned` 连接不等于 `observed` 或 `verified` 连接。
- 同一端点是否允许多连接由端点类型/能力规则决定，不能全局硬编码“一端口只能一条关系”。
- Breakout 使用 Parent Port、Child Logical Port、Breakout Group/Lane Mapping 表达；不能为每个 Lane 虚构一根独立物理 Cable。
- LAG 是多个物理成员接口组成的逻辑聚合，不应把 LAG 当成单根物理线缆。
- 光模块是独立可替换组件/安装关系；DDM 指标属于采集观测，不属于静态型号属性。
- Link Tracing 是基于 Connection/NetworkLink 的查询能力，不另建一套重复事实表。

## 7. 机柜空间规则

Rack：
`rack_height_u, width_mm, depth_mm, weight_capacity_kg?`

设备型号：
`device_u_height, width_mm, depth_mm, weight_kg?`

RackPlacement：
`rack_id, asset_id, u_start, u_height, mounting_face, rail?, x_mm?, y_mm?, z_mm?, coordinate_frame_id?, fact_state`

规则：
- 机柜容量与设备占用 U 不得共用 `u_height`。
- `rack_u` 仅可作为旧字段兼容别名，Canonical 使用 `u_start`。
- `mounting_face` 的枚举必须固定并有映射，未知值不能默认 front。
- 坐标值必须带单位和 coordinate frame；UI 画布坐标不得写回物理坐标。
- 空间冲突、设备深度、导轨和门体干涉只有在输入足够时才执行对应规则；缺少尺寸时标记 not_evaluable，不得误报通过。

## 8. Network / IPAM 规则（Kickoff 只做消费必需部分）

Kickoff 不重建完整 Fabric 网络方案管理。Fabric 已拥有的 Network Intent、VLAN/VRF/BGP/MTU 等模型应由其权威服务维护；Kickoff 只引用所需 ID/Revision，并补充 IP Assignment 和设备接口映射。

IP Assignment 至少包含：
`id, project_id, network_id, termination_point_id, address, prefix_length, address_family, assignment_state, fact_state, revision_id`

规则：
- IPv4/IPv6 使用原生地址类型/标准库校验。
- 同一地址在同一适用 VRF/网络地址域内不得被重复有效分配；不能错误地对所有网络做无条件全局唯一。
- IP 必须属于指定 Subnet/Network。
- 网关、保留地址、DHCP 范围由 Network Profile 规则决定。
- 一个接口可以在不同网络/地址族下具有多个地址；不允许把 IP 直接塞进 Asset 主表。
- 设备尚未到场时，IP 可绑定 Planned Interface；实际 Interface 到场后再做受控绑定。
- MAC 由 Interface 身份/设备发现获得；IP 导入文件中的 MAC 可作为匹配证据，不能未经校验覆盖接口事实。
- 设备名匹配必须在项目范围唯一；SN/内部 ID 优先；MAC 作为接口级匹配。
- Fabric 若已拥有 VLAN/VRF 等权威配置，Kickoff 不复制配置，只保存引用和必要的分配关系。

## 9. Provisioning 资产与配置规则

Kickoff 只准备 Provision 可消费的目标配置，不执行 PXE、OS 安装、固件刷写或作业调度。

配置继承顺序：
`Model Capability/Compatibility -> Project Provisioning Profile -> Device Group Binding -> Device Override -> Resolved Config`

规则：
- 项目 Profile 绑定设备组，不要求逐台重复填写。
- 设备分组条件必须可解释：型号变体、硬件组成、网络角色、安装目标。
- 仅例外设备进入单独核查。
- OS Image、Driver、BIOS、Firmware Profile 必须引用已存在的目录/版本；不在 Kickoff 内复制镜像仓库。
- 兼容性必须基于明确的产品/OS/驱动/固件组合矩阵；缺乏依据时状态为 unknown/needs_review，不自动宣称兼容。
- Provision 消费的是 resolved configuration + source revision + profile revision，不是散落的表单字段。
- 配置变更应重新计算受影响设备组，不默认全项目重新录入。

## 10. 规则执行与结果结构

V1 使用确定性 Go 规则函数 + 版本化规则清单，不建设可视化规则编辑器或通用 DSL。

规则结果至少：
`rule_id, entity_type, entity_id, field_path?, severity, status, message, evidence_refs, suggested_action?, blocks_scenario`

Severity：
- `error`：阻断对应场景发布。
- `warning`：允许发布但需要按风险策略确认。
- `info`：提示。
- `not_evaluable`：缺少输入，不能判为通过。

Status：
- `pass`
- `fail`
- `needs_review`
- `not_evaluable`
- `waived`（需权限、原因、审计）

规则按三个场景分组，但共享底层规则：
- Common Asset Rules
- Topology Rules
- Network/IP Rules
- Provisioning Rules

规则必须有自动化测试。不得仅靠 Agent Prompt 判断唯一性、地址冲突、U 位重叠或端口合法性。

## 11. 最小规则清单（V1 必须）

### Asset / Identity
- ASSET-001：内部 Asset ID 唯一且不可变。
- ASSET-002：同一适用范围内 SN 冲突检测。
- ASSET-003：规划资产允许缺少 SN/MAC。
- ASSET-004：hostname/device_name 不作为主键。
- ASSET-005：一个实际设备不能重复绑定多个有效规划资产。
- ASSET-006：型号未解析不得静默继承规格。
- ASSET-007：型号变更需重新计算相关预期组件/场景状态。

### Model / Composition
- MODEL-001：Model 必须属于 Manufacturer。
- MODEL-002：设备绑定具体 Model Variant/Revision。
- MODEL-003：型号模板生成 expected 组件，不直接生成 observed 组件。
- MODEL-004：组件数量声明、预期数量、实际发现数量、登记实例数分别保存。
- MODEL-005：Slot 同时段唯一占用。
- MODEL-006：组件替换保留安装历史。
- MODEL-007：产品形态不同不得共用错误的硬件模板（例如 H200 SXM/NVL）。

### Rack / Placement
- RACK-001：U 位在机柜容量范围内。
- RACK-002：同 Rack/Face/有效时间段不得 U 位重叠。
- RACK-003：设备占用高度与型号/实例定义一致或显式例外。
- RACK-004：未知 mounting_face 不默认 front。
- RACK-005：物理尺寸与画布坐标分离。

### Connectivity
- CONN-001：Connection 两端引用有效 TerminationPoint。
- CONN-002：端口/接口类型和介质兼容。
- CONN-003：速率能力兼容；配置/运行速率单独校验。
- CONN-004：Breakout Lane 不重复。
- CONN-005：端口多连接限制按端点能力定义。
- CONN-006：planned/observed/verified 不互相覆盖。
- CONN-007：Transceiver 与端口规格兼容。

### Network
- NET-001：IP 格式与地址族正确。
- NET-002：IP 属于目标子网。
- NET-003：有效分配在正确地址域内唯一。
- NET-004：IP Assignment 指向有效接口/规划接口。
- NET-005：MAC 匹配不能覆盖已确认的接口身份。
- NET-006：Network Profile 引用有效。
- NET-007：Fabric 权威配置不在 Kickoff 重复创建。

### Provision
- PROV-001：目标设备具备有效 Model Binding。
- PROV-002：OS Image 引用有效。
- PROV-003：OS/Driver/Firmware/BIOS 组合有兼容性证据。
- PROV-004：安装所需网络依赖满足。
- PROV-005：设备组继承结果可解析且可追溯。
- PROV-006：设备级 Override 必须说明原因并覆盖指定字段，不复制整套配置。

## 12. H200/HGX/DGX/GB200/GB300 的型号表达约束

Model Catalog 必须通过数据配置表达，不允许在业务代码中为某个 SKU 写死分支。

至少需要覆盖以下“可表达能力”，具体组件数量和连接必须来自官方型号资料/实际 BOM/设备发现：

- H100 SXM / PCIe 平台。
- H200 SXM。
- H200 NVL PCIe。
- HGX H200 4-GPU / 8-GPU。
- DGX H200 完整系统。
- 第三方 H200 认证服务器。
- B200/B300 HGX 服务器。
- GB200/GB300 NVL72 Rack Scale，包括 Compute Tray、NVLink Switch Tray、Power Shelf 等模块。
- 其他厂商 GPU、NIC、DPU、交换机和存储设备。

不得根据 GPU 名称推断完整服务器型号、GPU 数量、NVSwitch 结构、PCIe 路径或功耗。所有模板数据必须带来源和适用范围。

## 13. V1 与后续范围

V1 必须实现：
- Asset/Device/Identifier。
- Manufacturer/Model/Model Variant/Revision 的基本绑定。
- 型号模板的最小 Component/Slot/Interface 展开。
- Rack/RackPlacement。
- Interface/Port/Cable/Connection。
- IP Assignment。
- Provisioning Profile 继承与例外。
- 上述最小确定性规则。
- 与 Topology/Fabric/Provision 的真实消费闭环。

V1 不要求建设：
- 完整 Redfish 设备发现平台。
- 完整 DCIM、电力仿真、液冷仿真。
- 通用规则 DSL/可视化规则编辑器。
- 所有厂商全部型号的预置目录。
- 完整 GPU 性能/健康数据平台。
- 复杂多层图数据库。

V1 必须预留扩展方式，但没有真实消费者的模型不应提前开发成页面或独立服务。

## 14. 规则验证样例

必须至少覆盖：
1. H200 SXM 与 H200 NVL 不能绑定错误模板。
2. HGX H200 8-GPU 的 expected GPU 数量与实际发现数对账。
3. 规划设备无 SN 时仍可创建并参与机柜规划。
4. 设备到场绑定 SN 后保持原 planning identity 历史。
5. Rack U 位冲突阻断拓扑发布。
6. planned cable 不被误标为 verified。
7. 交换机 Port 与服务器 Interface 正确连接。
8. MAC 缺失不阻断基础拓扑，但按网络场景策略提示。
9. 同一 VRF/地址域 IP 冲突阻断网络发布。
10. 同一项目 64 台同型号服务器一次模板应用，只有例外设备需处理。
11. 修改某台 NIC 型号，只使依赖它的接口/连接/IP/Provision 配置重新校验。
12. 型号库 revision 升级不会静默改变已发布配置。

## 15. 参考标准的使用方式

- NVIDIA 官方产品/部署资料：确认 GPU 产品形态、系统构成、Rack Inventory、P2P、网络和安装输入。
- DMTF Redfish：参考 ComputerSystem、Chassis、Processor、Memory、PCIeDevice、NetworkAdapter、EthernetInterface、Port、PowerSupply 等硬件对象。
- IETF RFC 8345：参考 Network、Node、Link、Termination Point 和多层网络映射。
- OpenConfig：参考网络接口和配置对象。
- TIA/OCP：作为布线、机柜和供电领域参考。

这些是建模依据，不是要求 Keel 原样复制标准结构。Keel Canonical Model 是自己的稳定领域模型，外部标准通过 Adapter/Mapping 转换。

## 16. 实施原则

先把规则做成可执行的确定性代码和数据，不先建设规则管理产品。

实现顺序：
1. 从用户现有 Topology 字段清单提取页面消费证据。
2. 与本规范的 Canonical Entity/Field 对照，形成 Keep/Refactor/Derived/Deprecated 映射。
3. 建立 Manufacturer/Model Catalog 最小模型。
4. 实现 Asset Identity + Model Binding。
5. 实现 Model Template 展开 expected 组件/接口。
6. 实现规划/实际绑定与物理关系。
7. 实现三场景必需规则。
8. 用 H200、B200/B300、GB200/GB300 代表性数据集验收。
9. 再让导入引擎和 Skill 消费这些规则。

禁止先做 Agent，再让 Agent 自己创造资产规则。


## 12. 身份与数据库实现统一规则

本文件定义业务规则；数据库主键与外部身份映射以 `04-cmdb/13-database/CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md` 为准：
- `ci_id` 是所有 CMDB CI 唯一数据库主键。
- Asset API 的 `asset_id` 与该 Asset CI 的 `ci_id` 是同一个 UUID，不创建第二个 ID。
- GPU/Component/Interface/Port 等类型 ID 也是对应 CI 的 `ci_id` 别名。
- 所有 SN、GPU UUID、DCGM ID、PCI BDF、MAC、IB GUID、Kubernetes UID 等统一进入 `external_ref`，不再建立独立 AssetIdentifier 持久化表。
- Expected Component 与 Physical Component CI 分开，通过 realization 关系关联。
