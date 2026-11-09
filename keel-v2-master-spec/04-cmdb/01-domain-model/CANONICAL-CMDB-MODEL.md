# Canonical CMDB Domain Model

## 1. 模型总原则

本模型定义 Keel 权威资产数据。它参考 DMTF Redfish、RFC 8345、OpenConfig、NVIDIA GPU 系统结构，但不复制外部 API Schema。外部系统通过 Adapter 映射到 Canonical Model。

核心区别：
- `Asset` 是统一身份根。
- `Device` 是可管理设备实例。
- `HardwareComponent` 是设备内部/附属组件。
- `Interface` 和 `Port` 是网络端点对象。
- `Cable` 是物理线缆资产。
- `Connection` 是端点之间的物理连接事实。
- `RackPlacement` 是有时间效力的位置关系。
- `ModelRevision` 提供 expected 模板。
- `ObservedInventory`/Component Instance 记录实际发现。
- `NetworkIntent`、`ProvisioningProfile` 由 Fabric/Provision 权威维护。

## 2. 核心实体

### 2.1 Asset

必需字段：
- `ci_id UUID PK`
- `asset_type`
- `name`
- `lifecycle_state`
- `created_at`, `updated_at`
- `retired_at nullable`
- `project_scope` 或关联 ProjectAsset（支持共享资产）

规则：
- UUID 不可变。
- 名称可改。
- 不以 SN、MAC、IP、hostname、Rack/U 为主键。
- 支持 planned asset 与 physical asset 的身份绑定。
- 资产退役不物理删除历史记录。

### 2.2 Device

`ci_id PK/FK`
- `device_subtype`: server / switch / router / storage / rack_scale_system / compute_tray / switch_tray / power_shelf / pdu / ups / bmc_manager / other
- `manufacturer_id`
- `model_revision_id nullable`
- `hostname nullable`
- `management_controller_ref nullable`
- `fact_state`

Rack Scale 的 Rack Assembly、Compute Tray、NVLink Switch Tray、Power Shelf 必须能分别表达；不能将 NVL72 整体压成普通 Server。

### 2.3 ExternalRef（统一外部身份映射）

- `external_ref_id`
- `ci_id`
- `provider`, `provider_instance`, `entity_family`
- `identifier_type`: serial / vendor_asset_tag / external_id / service_tag / uuid / other
- `namespace`（厂商、来源系统或适用范围）
- `value_normalized`
- `value_raw`
- `valid_from`, `valid_to`
- `is_primary`

唯一性由 identifier_type + namespace + 适用范围决定；不能假设所有 SN 都在全世界无条件唯一。

MAC 属于 Interface/Network Function，不放 ExternalRef 作为设备级主身份。

### 2.4 Model Catalog

- `Manufacturer(id, name, code)`
- `ProductFamily(id, manufacturer_id, name)`
- `ProductModel(id, family_id, model_name, part_number)`
- `ModelVariant(id, product_model_id, form_factor, configuration_key)`
- `ModelRevision(id, model_variant_id, revision, source_ref, effective_at, status)`

ModelRevision 可引用：
- HardwareProfile
- ComponentTemplate
- SlotTemplate
- InterfaceTemplate
- PortTemplate
- CapabilityProfile
- PhysicalProfile（尺寸、U 高、重量）
- PowerProfile（额定/最大/输入条件）
- CompatibilityProfile

型号库数据必须有来源与修订。未知参数为 null/unknown，禁止模型推断后写成确定规格。

### 2.5 HardwareComponent / HardwareSlot

`HardwareComponent`：
- `ci_id`
- `parent_asset_id`
- `component_type`: cpu / gpu / memory / nic / hca / dpu / nvswitch / pcie_switch / drive / storage_controller / psu / fan / optic / board / tray_module / other
- `model_revision_id nullable`
- `serial_number nullable`
- `part_number nullable`
- `slot_id nullable`
- `fact_state`: expected / observed / verified
- `source_ref`

`HardwareSlot`：
- `ci_id`
- `parent_asset_id`
- `slot_type`
- `slot_name`
- `position`
- `supported_component_types`
- `capacity`
- `template_source`

`ComponentInstallation`：
- `component_id`
- `slot_id`
- `installed_at`
- `removed_at`
- `status`

Expected Component 与 Observed Component 必须分开。型号模板展开的是预期结构，不是伪造实际硬件实例。Expected Component 使用 ComponentExpectation/Expected Slot；现场发现后创建物理 Component CI，并通过 `fulfills_expected_component` 关系关联，不得将预期占位与真实 GPU CI 直接合并。

### 2.6 GPU 专业建模

GPU 是 HardwareComponent 的子类型，可有：
- `gpu_architecture`
- `form_factor`（SXM / PCIe / other）
- `memory_capacity_bytes`
- `memory_type`
- `tdp_w`
- `pcie_generation`
- `nvlink_generation`
- `mig_capable`

不要把以上属性全部硬编码在 GPU 表；可采用稳定核心列 + 类型化扩展属性。

必须表达 H100/H200 SXM、H200 NVL、HGX H200 4/8 GPU、DGX H200、第三方认证服务器、B200/B300 HGX，以及 GB200/GB300 Rack Scale 的不同模板。

特别规则：
- H200 SXM 与 H200 NVL 不能共享错误的互联/功耗模板。
- DGX H200 是完整系统型号，不等于 H200 GPU 型号。
- HGX 4-GPU/8-GPU 通过具体系统变体描述。
- 不凭 GPU 型号推断整机 GPU 数量、NVSwitch、NIC 数量或 PCIe 关系。
- GB200/GB300 NVL72 支持 Rack Assembly、Compute Tray、NVLink Switch Tray、Power Shelf 等层级。
- GPU/CPU/NIC/PCIe/NVLink/NUMA 关系只在有官方资料、实际发现或经审核模板时建立。

### 2.7 Interface / Port / Transceiver

`Interface`：主机/网卡/管理控制器上的网络功能接口。
- `ci_id`, `owner_asset_id`, `component_id nullable`, `name`
- `mac_address nullable`
- `interface_kind`
- `fact_state`

`Port`：交换机/设备物理端口。
- `ci_id`, `owner_asset_id`, `name`, `port_kind`
- `supported_speed_bps`（能力）
- `configured_speed_bps`（配置）
- `oper_speed_bps`（运行状态）
- `admin_state`, `oper_state`

`Transceiver`：可更换光模块/收发器，独立组件并有安装关系；DDM 是监控观测，不是静态型号字段。

统一 `TerminationPoint` 可引用 Interface 或 Port，供拓扑 Link/Connection 使用。

### 2.8 Cable / Connection

Cable：
- `ci_id`, `cable_type`, `media_type`
- `connector_a_type`, `connector_b_type`
- `length_mm nullable`
- `rated_speed_bps nullable`
- `part_number`, `serial_number nullable`

Connection：
- `ci_id`, `endpoint_a_id`, `endpoint_b_id`
- `cable_id nullable`
- `connection_kind`
- `fact_state`: planned / observed / verified
- `verification_state`
- `valid_from`, `valid_to`

规则：
- Planned 不等于 Verified。
- Breakout 使用 parent/child port + lane mapping，不虚构多根线缆。
- LAG 是多个物理成员链路的逻辑聚合。
- 端口连接数约束按端点类型定义，不能全局固定为 1。
- Link Tracing 由关系查询实现，不建立重复事实模型。

### 2.9 Rack / RackPlacement

Rack：
- `ci_id`, `code`, `rack_height_u`
- `width_mm`, `depth_mm`, `weight_capacity_kg nullable`

RackPlacement：
- `id`, `rack_id`, `asset_id`
- `u_start`, `u_height`
- `mounting_face`
- `rail nullable`
- `x_mm/y_mm/z_mm nullable`
- `coordinate_frame_id nullable`
- `fact_state`
- `valid_from`, `valid_to`

`rack_height_u` 与设备 `u_height` 严格分开。UI 坐标不得作为物理测量坐标。

### 2.10 关系类型

至少支持：
- contains / installed_in
- mounted_at
- component_of
- installed_in_slot
- connected_to
- terminates_at
- powered_by
- managed_by
- supports
- replaced_by
- logical_member_of

关系必须有明确类型、端点类型约束和来源；不使用一个任意 `parent_id` 代替所有关系。

## 3. 事实与状态

字段值或关系需表达：
- planned
- expected
- observed
- verified

生命周期状态独立：
- planned / ordered / received / inventoried / installed / commissioned / operational / maintenance / retired / replaced

不要把“事实状态”和“资产生命周期状态”混为一个 status 字段。

## 4. 与其他模块的权威边界

- Fabric：Network Intent、VLAN/VRF/BGP/MTU 等配置权威；CMDB 保存设备端点及必要引用。
- Provision：OS Image、BIOS、Firmware、Driver Profile 权威；CMDB 仅保存硬件资产和必要引用。
- Monitor：健康指标/遥测权威；CMDB 仅关联资产身份。
- Kickoff：导入与场景补录；最终写入经 CMDB Domain API。
- Topology：专业拓扑视图；读取 CMDB 投影，不重复保存资产身份。

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.


## 11. Multi-tenant and catalog scope
- Tenant-owned assets and project associations include `tenant_id`.
- A Project belongs to one Tenant.
- Global Model Catalog is platform-owned; Tenant Model Catalog is tenant-owned.
- Model binding stores catalog scope, model revision and source revision.
- Tenant-specific custom model never mutates a global model.

## 12. Continuous enrichment
CMDB stores planned, expected, observed and verified facts as separate values or versioned observations. Fabric and Provision write observations through CMDB domain APIs with `source_system`, `collector`, `collector_version`, `observed_at`, `source_revision` and evidence reference. Do not overwrite original Kickoff planning facts.

## 13. Software and firmware observations
CMDB may record observed installed software/firmware facts as inventory observations:
- OS family/version/kernel.
- GPU driver/CUDA.
- NIC/HCA/OFED.
- DPU/DOCA.
- BIOS/BMC/GPU/NIC/DPU firmware.
These are observed inventory facts, not a fixed installation policy. Provision owns target profile/installation execution; CMDB records what is actually present and when/how it was observed.

## 15. CI identity unification (overrides duplicate identifier ambiguity)

- `ci_id` is the single database primary key for every managed CI.
- `asset_id` for Asset-class entities and `component_id`/`interface_id` for typed APIs are semantic aliases of the same `ci_id`, not additional IDs.
- `ExternalRef` in this document is a read/query view over the unified `external_ref` store defined in `08-gpu-identity/GPU-CMDB-IDENTITY-AND-RECONCILIATION.md`; do not create a duplicate identifier table.
- Model-generated expected hardware is represented as `ComponentExpectation`/Expected Slot records. Actual discovered hardware is a physical Component CI; link it to the expectation with a typed realization relation. Do not merge a template expectation with a physical GPU CI merely because they occupy the same slot.


## 16. Tenant ownership and project/deployment association (canonical)
- A CI is owned by exactly one Tenant. `tenant_id` is immutable after creation except a privileged, audited tenant-transfer migration; normal APIs cannot move CIs across tenants.
- A CI is not owned by a Project. Project/Deployment scope is represented by a temporal association record (`project_ci_assignment`) with `tenant_id`, `project_id`, `deployment_id`, `ci_id`, `assignment_role`, `valid_from`, `valid_to`, `recorded_from`, `recorded_to`, `source_release_id` and provenance.
- A CI may be referenced by multiple projects only when an explicit shared-resource policy permits it. The same physical CI cannot be silently duplicated to make project filtering easier.
- Reassignment closes the previous association and creates a new one; historical project ownership remains queryable.
- Tenant-wide CMDB views show only CIs in the active tenant and only project associations the user is authorized to see. Project-scoped pages filter through the association table.
- `project_id` is not a CI primary key or a substitute for tenant ownership.


## 16. Identity implementation authority (supersedes earlier shorthand in this file)

The database implementation contract `04-cmdb/13-database/CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md` and GPU identity contract `04-cmdb/08-gpu-identity/GPU-CMDB-IDENTITY-AND-RECONCILIATION.md` are authoritative for physical database keys:
- Every managed CI has one `ci_id` primary key.
- Asset `asset_id`, component `component_id`, interface `interface_id`, port `port_id` are API/domain aliases of the same CI UUID, not separate generated IDs.
- One `external_ref` table stores all external identities for every CI type. Do not create a second `AssetIdentifier` table.
- A model-generated Expected Component is a `ComponentExpectation`, not a physical CI. A discovered component gets its own CI and a realization relation.

### Infrastructure model profiles and candidates (CMDB first delivery)

ModelRevision may carry `specification.infrastructure` (`cmdb.infrastructure.v1`): switch ASIC/capacity, rack usable U/mounting width/depth/rails/load or PDU/UPS electrical ratings. The closed OpenAPI schema defines units and category restrictions. These are model capabilities, not device observations or project intent. PortTemplate adds connector and conditional breakout alternatives; Expected port identity remains the exact source template path, never every breakout child at once. Rack usable U is distinct from chassis external height. Candidate, optional origin project and based-on revision belong to the existing versioned catalog identity; approved publication never changes already bound revisions. See catalog governance §11 for workflow and evidence semantics.

### 2026-11-09 classification correction

ProductModel owns required `model_type`; configurations and infrastructure profiles inherit it. Manufacturer and device category are separate dimensions. GPU components, GPU baseboards, complete servers, bare racks and rack-scale systems must remain distinguishable. Draft/candidate revisions are editable with exact ETag; pending review is returned before edits, published/deprecated content remains immutable. Official reference facts and model-local extension schemas retain field sources; unknown topology is not synthesized from counts. See Model Catalog Governance's type-first workflow for the UI/API acceptance contract.
