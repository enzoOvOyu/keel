# 02. Canonical Engineering Data Model

## 0. 目标模型与 V1 实施边界（必须先读）

本文件描述 Keel 长期可扩展的目标领域，不代表 V1 要创建所有实体表、页面或服务。V1 只实现 Kickoff 端到端闭环实际需要的最小集合：

- 项目引用、Rack、Asset/Device、Manufacturer/Model 引用。
- Component（覆盖服务器、GPU、CPU、NIC/HCA/DPU、Switch、PDU 等当前项目需要的类型）。
- RackPlacement、TerminationPoint/Interface/Port、Cable/PhysicalConnection。
- 必要的 Network/Subnet/IPAssignment（优先复用现有 Fabric/IPAM 权威服务）。
- Provisioning Profile/设备组绑定/例外配置（优先复用 Provision 现有配置目录）。
- ImportJob、Evidence/Provenance、Validation、Revision/Release 的最小实现。

PCIe/NVLink 内部互联、复杂 Breakout/LAG、完整 PDU/PowerFeed、液冷、完整 IPAM 产品能力等，只有当当前交付项目或下游消费者确实需要时才进入 V1；否则保留扩展模型说明，不新增空表和复杂 UI。

**判断标准：实体存在于目标模型，不等于 V1 必须实现；字段出现在厂商标准，不等于 Kickoff 必须采集；只有下游消费、规则校验或真实工程审核需要的数据才进入 V1 必填范围。**

## 1. 建模原则

本模型是 Keel 的目标业务模型，不是对旧 CSV 或旧数据库字段的一对一复制。采用稳定 UUID、明确实体边界、显式关系、版本化规格和字段级来源。数据库表可以按实现优化，但 API/Schema 语义必须稳定。

### 1.1 统一标识
- 所有正式实体使用内部 UUID 主键；不得用 SN、hostname、MAC、设备名或机柜位置作为主键。
- 外部标识保存在 `asset_identifier`，包含 namespace、type、value、valid_from/to、source。
- SN 唯一性按 manufacturer + identifier_type + lifecycle/有效状态策略实现；不能盲目全局唯一，因为不同厂商/组件可能有各自编号空间。
- MAC 属于网络接口/NetworkDeviceFunction，不属于服务器根资产；支持 burned-in MAC、当前 MAC、虚拟 MAC、历史 MAC 和来源。
- 设备名可变；重命名不得改变 Asset ID。
- 规划资产和实际资产通过 Binding/Realization 关联，不以空 SN 作为建模失败。

### 1.2 项目范围
资产可属于 Organization/Site，并通过 ProjectAsset 或 ProjectAssignment 关联项目。不要把一个物理资产复制成多个项目资产；项目作用域与资产身份分开。对于项目独占资产，业务约束可以要求只有一个有效项目归属；对于共享设施设备则允许多项目引用。

## 2. 领域和核心实体

### A. Context & Facility
- `organization(id, code, name)`
- `project(id, organization_id, code, name, status, timezone)`
- `deployment(id, project_id, code, name, deployment_type, status)`
- `region(id, code, name, country_code)`
- `data_center(id, region_id, code, name)`
- `site(id, data_center_id, code, name)`
- `room(id, site_id, code, name, floor)`
- `row(id, room_id, code, name)`
- `rack(id, row_id, code, rack_height_u, width_mm, depth_mm, weight_capacity_kg, rack_type, coordinate_frame_id)`
- `rack_placement(id, asset_id, rack_id, u_start, u_height, mounting_face, rail, x_mm, y_mm, z_mm, placement_kind, valid_from, valid_to)`

Rack 的 `rack_height_u` 与设备 `u_height` 必须分开；设备 U 位在 `rack_placement`，不作为设备静态属性。U 位约定从底部向顶部计数；`u_start` 与 `u_height` 使用 Decimal/精确数值并按项目/设备类型配置允许步进，不能默认所有设备只允许整数或 0.5U。Front/Rear 是安装面，不等于机柜坐标轴。物理尺寸 mm 与 UI 画布坐标分离；x/y/z 只有在有真实 coordinate_frame_id 和测量依据时才代表物理坐标。

### B. Asset & Identity
- `asset(id, asset_type, name, description, lifecycle_state, created_at, retired_at)`
- `device(asset_id, device_type, manufacturer_id, model_id, model_revision_id, hostname, management_controller_id)`
- `asset_identifier(id, asset_id, identifier_type, namespace, value_normalized, value_raw, valid_from, valid_to, source_id)`
- `project_asset(id, project_id, asset_id, project_role, planned_quantity_group, status)`
- `asset_binding(id, planned_asset_id, physical_asset_id, binding_type, status, bound_at, evidence_id)`
- `asset_relationship(id, source_asset_id, target_asset_id, relationship_type, valid_from, valid_to, source_id)`

设备类型使用可扩展 catalog，不在代码中硬编码少量型号：Server、Switch、Router、Storage、RackScaleSystem、ComputeTray、NVLinkSwitchTray、PowerShelf、PDU、UPS、BMC/Manager、Other。BMC/管理控制器可作为独立管理资源关联到主机，但不能未经判断就当成机架设备。

### C. Model Catalog
- `manufacturer(id, name, code)`
- `product_family(id, manufacturer_id, name, category)`
- `product_model(id, manufacturer_id, family_id, model_code, marketing_name, form_factor)`
- `model_revision(id, model_id, revision, source_uri, valid_from, valid_to, verification_state)`
- `model_attribute(id, model_revision_id, attribute_path, value_json, unit, applicability)`
- `model_component_template(id, model_revision_id, component_type, slot_template, quantity_min, quantity_max)`
- `model_interface_template(id, model_revision_id, interface_role, interface_type, speed_capability, quantity)`
- `compatibility_rule(id, subject_model_revision_id, dependency_model_revision_id, software_or_firmware_range, rule_version, source_id)`

型号资料必须版本化、有来源、有适用条件。Marketing model 不一定足以确定具体硬件配置；同型号不同 BOM/机箱/网卡/电源变体必须通过 configuration variant / system profile 区分。型号属性只产生 Expected，不自动产生 Observed/Verified。

### D. Hardware Composition
- `hardware_component(id, parent_asset_id, component_type, model_id, model_revision_id, serial_number, part_number, hardware_revision, lifecycle_state)`
- `hardware_slot(id, owner_asset_id, slot_id, slot_type, location_label, capabilities_json)`
- `component_installation(id, component_id, slot_id, installed_at, removed_at, installation_state)`
- `component_relationship(id, source_component_id, target_component_id, relationship_type, attributes_json)`
- `compute_node_profile(id, asset_id, cpu_socket_count, gpu_declared_count, memory_capacity_bytes, profile_revision)`

GPU、CPU、DIMM、NIC、HCA、DPU、NVSwitch、PCIe Switch、NVMe、PSU、Fan、Optic 等均作为 component_type 或专用扩展。只有当对象有独立身份、生命周期、采集或关系需求时才建立独立子实体；避免为了类型细分而创建大量空表。

GPU 关键属性：vendor/model、form_factor（SXM/PCIe 等）、memory_capacity_bytes、memory_type、memory_bandwidth_bps、power_limit_w、mig_capability、firmware/driver compatibility。实际数值必须从对应产品/系统配置来源获得，不允许仅按“ H200 ”推断系统拓扑。

### E. Hardware Interconnect
- `interconnect_domain(id, owner_asset_id, technology, domain_kind, revision_id)`
- `interconnect_node(id, domain_id, component_id, node_role)`
- `interconnect_port(id, component_id, port_name, technology, capability_json)`
- `interconnect_link(id, source_port_id, target_port_id, technology, link_width, generation, bandwidth_bps, status)`
- `numa_node(id, owner_asset_id, node_index)`
- `component_numa_affinity(component_id, numa_node_id, affinity_type)`

PCIe、NVLink、NVSwitch、NUMA、GPU Direct 相关拓扑与外部以太网/IB 布线分域建模。不能把 GPU 内部 NVLink 当成普通 Cable，也不能假设所有 H200 NVL、H200 SXM、HGX、DGX 使用同一种 GPU 互联结构。PCIe path 可以由设备发现/平台配置生成，保存 observed topology 和 source。

### F. Physical Connectivity
- `termination_point(id, owner_asset_id, component_id, name, tp_kind, directionality, capability_json)`
- `network_interface(id, termination_point_id, interface_name, interface_kind, mac_address_current, mtu_bytes, admin_state, oper_state)`
- `physical_port(id, termination_point_id, port_name, port_role, supported_speed_bps, supported_media, breakout_capability)`
- `transceiver(id, component_id, form_factor, media_type, wavelength_nm, max_speed_bps, vendor_part_number)`
- `cable(id, cable_type, media_type, connector_a, connector_b, length_mm, rated_speed_bps, part_number)`
- `physical_connection(id, cable_id, endpoint_a_tp_id, endpoint_b_tp_id, connection_kind, fact_state, valid_from, valid_to)`
- `breakout_group(id, parent_port_id, lane_count, breakout_mode)`
- `breakout_member(id, breakout_group_id, child_tp_id, lane_index)`
- `lag(id, network_id, name, protocol, min_links)` / `lag_member(lag_id, interface_id, member_role)`

Interface 与 Port 统一以 TerminationPoint 参与连接，但保留各自扩展属性。Cable 是物理介质；Connection 表示端点之间的物理安装/连接事实；NetworkLink 是逻辑网络关系，不能混用。

一条 Cable 在基础模型中默认有两个物理端点；若需要 MPO 多芯、AOC/DAC、patch panel、配线架或多段链路，应显式建模 Connector/PanelPort/PathSegment，不能把多芯结构简化为虚构的多根独立线缆。Breakout 的物理父端口、逻辑子端口和 lane mapping 必须可表达。

### G. Network & IPAM
- `network_domain(id, project_id, name, technology, purpose, owner_system, external_ref)`
- `network(id, domain_id, name, layer, network_type, parent_network_id, status)`
- `network_node(id, network_id, asset_id, node_role)`
- `network_termination_point(id, network_node_id, termination_point_id, logical_name)`
- `network_link(id, network_id, source_ntp_id, target_ntp_id, link_type, supporting_connection_id, attributes_json)`
- `subnet(id, network_id, cidr, address_family, gateway_address, vrf_ref, status)`
- `ip_address(id, address_family, address_binary_or_native, canonical_text)`
- `ip_assignment(id, ip_address_id, termination_point_id, subnet_id, assignment_kind, status, valid_from, valid_to, source_id)`
- `ip_pool(id, subnet_id, range_start, range_end, allocation_policy)`
- `vlan_ref(id, owner_system, external_id, vlan_id, name)`
- `vrf_ref(id, owner_system, external_id, name, rd, rt_attributes)`
- `vni_ref(id, owner_system, external_id, vni, network_ref)`
- `network_profile_binding(id, project_id, network_id, profile_ref, revision)`

Network type 支持 Ethernet、InfiniBand、NVLink、Management、Storage、PowerManagement、Overlay、Other；不同技术使用不同扩展 Schema。不能强制 NVLink/IB 所有对象都有 IP/VLAN/VRF。

RFC 8345 的 Network/Node/Link/Termination Point 和层级/底层映射思想作为抽象参考。Keel 可以用关系表实现，不必照搬 YANG 存储结构。

### H. Power & Environment
- `power_domain(id, site_id, name, redundancy_domain)`
- `pdu(id, asset_id, input_voltage_v, rated_power_w, phase_count)`
- `power_outlet(id, pdu_id, outlet_name, rated_voltage_v, rated_current_a, outlet_type)`
- `power_supply(id, component_id, rated_power_w, input_spec_json, redundancy_role)`
- `power_feed(id, power_domain_id, source_ref, feed_name)`
- `power_connection(id, power_supply_id, power_outlet_id, feed_id, fact_state)`
- `cooling_zone(id, room_id, cooling_type, design_capacity_w)`
- `thermal_profile(id, model_revision_id, heat_output_w, airflow_direction, liquid_cooling_requirements_json)`
- `capacity_budget(id, scope_type, scope_id, capacity_type, design_value, unit, effective_revision)`

P0 建模与导入关键引用；基础容量规则按资料可用性启用。液冷 CDU/Manifold/Coolant Loop 可作为 P1 扩展，不把它们设为所有项目必填。

### I. Configuration & Provisioning
- `configuration_profile(id, profile_type, name, version, owner_system)`
- `project_profile_binding(id, project_id, profile_id, target_selector, priority)`
- `device_profile_override(id, asset_id, profile_type, profile_id, reason, approval_state)`
- `resolved_configuration(id, asset_id, profile_type, resolved_payload, source_revision, compatibility_status)`
- `image_reference(id, catalog_ref, os_family, os_version, architecture, digest, availability)`
- `firmware_baseline(id, name, version, compatibility_set)`
- `driver_profile(id, name, gpu_driver, cuda_version, network_driver, ofed_version, compatibility_set)`

Provisioning 目标配置与 observed/executed 状态分离。Kickoff 负责解析目标配置和缺项，不执行安装。

### J. Governance
- `source_document(id, project_id, file_name, mime_type, checksum, uploaded_by, uploaded_at, storage_ref)`
- `import_job(id, project_id, mode, status, source_document_id, idempotency_key)`
- `skill_invocation(invocation_id, import_job_id, task_profile, provider_id, model_id, skill_version, prompt_version, schema_version, knowledge_pack_revision, input_hash, output_hash, usage_ref, status)` and `extraction_record(candidate_id, import_job_id, skill_invocation_id NULLABLE, candidate_type, candidate_payload, schema_version, created_at)`. `skill_invocation` records one AI call; `extraction_record` records one candidate result (including deterministic candidates with no invocation). Provider/prompt metadata is not duplicated on each candidate.
- `evidence(id, source_document_id, locator_type, locator_json, raw_value, normalized_value)`; this `id` is the `project_evidence_ref` exposed to Skill context. Knowledge refs resolve to approved `platform.knowledge_chunk` records via a server-issued `knowledge_evidence_ref`.
- `field_provenance(id, entity_type, entity_id, field_path, value_hash, evidence_id, source_kind, confidence, confirmed_by, confirmed_at)`
- `data_revision(id, project_id, revision_no, parent_revision_id, created_by, created_at, change_set_id)`
- `change_set(id, project_id, actor, reason, before_revision, after_revision, status)`
- `validation_rule(id, rule_code, version, scope, severity, condition_schema, enabled)`
- `validation_result(id, rule_code, rule_version, entity_ref, field_path, status, severity, evidence_json)`
- `scenario_readiness(id, project_id, scenario, revision_id, status, blocking_count, warning_count, calculated_at)`
- `scenario_release(id, project_id, scenario, release_no, revision_id, schema_version, snapshot_ref, released_by, released_at)`

## 3. 关键关系

- Project 通过 ProjectAsset 关联 Asset；资产身份不依赖项目名。
- RackPlacement 连接 Rack 与 Asset，位置历史采用有效时间段。
- HardwareComponent 通过 parent_asset_id/parent_component_id 组成层级；Slot 与 Installation 表示可更换安装关系。
- TerminationPoint 属于 Asset 或 Component；Cable 连接两个 TerminationPoint。
- NetworkNode 关联 Asset；NetworkTerminationPoint 关联物理 TerminationPoint；NetworkLink 表示指定网络层中的逻辑链路。
- IPAssignment 绑定 TerminationPoint，而不是直接绑定 Server 根资产。
- PowerConnection 连接设备 PowerSupply 与 PDU Outlet/PowerFeed。
- ModelRevision 提供 Expected capability；Observed component inventory 独立保存。
- Provenance 关联实体字段，而非只关联导入批次。

## 4. 四类事实状态

每个工程事实/关系必须能表达：
- `planned`：规划输入。
- `expected`：由型号/模板推导的预期值。
- `observed`：现场或设备发现值。
- `verified`：有验证证据的核实结果。

状态不是一个可随意覆盖的 enum 字段。推荐将事实值、fact_state、source、valid time 和 revision 组成记录；当一个字段同时存在 planned/observed 时必须能并存。Verified 应关联 ValidationResult/Evidence，而不是只设置布尔值。

## 5. 生命周期

Asset lifecycle：planned -> ordered -> received -> inventoried -> installed -> commissioned -> operational -> maintenance -> retired/decommissioned；允许 cancelled、replaced、quarantined。不是所有项目都必须经过每个状态。

Connection lifecycle：planned -> installed/observed -> verified -> disconnected/retired。规划连接不能自动成为 verified。

IP assignment：planned -> reserved -> assigned -> observed -> released；地址占用唯一性必须在事务/数据库约束层实现。

## 6. GPU 形态支持策略

型号/平台通过数据驱动 catalog，不用代码写死 H200/H100/B200/B300/GB200/GB300。

最低支持的产品形态：
- H100/H200 SXM：HGX 4-GPU/8-GPU 等经厂商确认的平台变体。
- H200 NVL：PCIe GPU、2-way/4-way NVLink Bridge 等实际支持配置。
- B200/B300 SXM：HGX Baseboard、GPU/NIC/DPU/PCIe 组件。
- GB200/GB300 NVL72：RackScaleSystem、ComputeTray、NVLinkSwitchTray、PowerShelf、OOB/IB/Ethernet 组件。
- 多厂商 PCIe GPU 服务器及其他加速器平台。

注意：H200 SXM 与 H200 NVL 不能视为同一个硬件型号；DGX/HGX/MGX 是系统/平台形态，不等于 GPU 芯片型号。NVL72 不是一台普通服务器；其 Rack Scale 子组件必须能独立表示。具体数量、功耗、端口、带宽等参数以具体厂商型号 revision 和交付 BOM 为准，不在代码中写固定推断。

## 7. 单位、枚举和命名

- 所有 API 字段采用明确语义名称：`rack_height_u`、`device_u_height`、`u_start`，禁止 `u_height` 在 Rack/Device 复用。
- 速率统一 `*_bps`，容量统一 byte；显示层再转换 GB/TB/Gbps。
- 物理尺寸 mm，长度 mm；功率 W，电压 V，电流 A，温度摄氏度。
- 时间 RFC3339/ISO 8601 UTC。
- Enum 使用稳定机器值，UI label 可本地化。
- 不把 `status`、`role`、`type` 这种过宽泛字段当跨实体通用语义；使用 `lifecycle_state`、`admin_state`、`oper_state`、`device_role`、`port_role` 等明确命名。
- `source` 作为展示别名不得替代 field-level provenance。

## 8. 旧字段迁移原则

旧字段清单见 `references/legacy-topology-cmdb-field-inventory.csv`。逐项分类 Keep / Refactor / Alias / Derived / Deprecate。例：
- `rack_u` -> `u_start` 兼容读取别名，逐步弃用。
- 旧 `u_height` -> Rack.rack_height_u 或 RackPlacement.device_u_height，按实体上下文迁移，禁止原样保留为语义模糊字段。
- `management_ip`/`management_address` -> Interface/IPAssignment，旧 API 可短期投影。
- `mac` -> Interface/TerminationPoint identifier。
- `endpoint_a_uid`/`endpoint_b_uid` -> Cable endpoint FK。
- `gpu_count` -> declared/expected count 与 observed component count 分开。
- `speed` -> 展示别名；规范字段使用 `speed_bps`/`rated_speed_bps`。
- `registered_device_count`、`placement_coverage`、`visualization_summary` -> 只读投影计算字段，不作为事实写入。

不得仅凭 CSV 字段名称推断真实数据库结构；P0 必须核对 migrations、models、queries 和真实 API payload。


## Identity authority
Kickoff does not own a separate AssetIdentifier store. It calls CMDB identity resolution and uses CMDB `ci_id`; `asset_id` in Kickoff DTOs is the same UUID alias for Asset-class CI. All provider identities are resolved through CMDB's unified `external_ref` service.


### 2026-11-11 用户确认：型号增强与持续采用任务

- 型号是自动数据富化来源，不是设备采用门禁。唯一匹配到可读的已发布配置时自动关联精确Revision；没有匹配或存在多种配置时保留来源名称并提示可后补，设备身份和已知字段仍可正常采用。不得要求先建型号再采用设备。
- 匹配配置的规格、组件/槽位/接口/端口模板在待入库候选中保存为model_enrichment（Expected），并在详情展示；来源资料保持独立，不被模板覆盖。正式提交复用CMDB既有型号绑定和预期结构生成，不伪造Observed。
- 全选直接冻结服务端选择范围并创建持久任务，不把浏览器逐页下载当作批处理引擎。现有Kickoff PostgreSQL Worker执行准备与采用，按批保存进度；切页、刷新和关闭浏览器不取消任务。准备完成后一次预览/确认，后台执行审核决定，正式入库继续走既有提交命令。
- 未就绪的实际关系/身份异常与参考资料保留，不阻止同一任务内其他就绪记录采用。不得再以“检查型号”为默认阻断或让用户重抄已知配置。
