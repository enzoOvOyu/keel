# Keel V2 Module Traceability & Engineering Coverage Matrix

本矩阵用于检查“完整 GPU 数据中心工程基础平台”是否真正贯穿每个模块。每个模块只消费自己职责内的数据，不重复成为事实源。

## 1. 模块 × 工程对象覆盖

| 工程对象/能力 | Login | Admin/RBAC | Project | CMDB | Kickoff | Topology | Fabric next stage | Provision next stage | Kestra execution foundation | Fleet/Monitor later |
|---|---|---|---|---|---|---|---|---|---|---|
| User identity/session | Owner | Uses | Uses | Uses | Uses | Uses | Uses | Uses | Uses | Uses |
| Project/Deployment scope | — | Authorize | Owner | Reference | Owner context | Filter | Scope | Scope | Scope | Filter |
| Asset ID/SN/hostname | — | Permission | Reference | Owner | Resolve | Render | Reference | Reference | Target ref | Reference |
| GPU/HGX/DGX components | — | Permission | Scope | Owner | Import/validate | Render | Capability input | Compatibility input | Target ref | Inventory ref |
| Ordinary servers/storage/management | — | Permission | Scope | Owner | Import/validate | Render | Network endpoint | Install target | Target ref | Inventory |
| In-band/OOB switches | — | Permission | Scope | Owner | Import/validate | Render | Blueprint/device onboarding | — | Target ref | Monitor |
| Interfaces/MAC/ports | — | Permission | Scope | Owner | Match/prepare | Render | Config endpoint | Boot dependency | Target ref | Telemetry key |
| Rack/Placement | — | Permission | Scope | Owner | Prepare/review | 2D/3D display | Physical input | Optional context | — | Location |
| Cable/physical connections | — | Permission | Scope | Owner | Import/review | Visualize/trace | Physical input | — | — | — |
| IP Assignment | — | Permission | Scope | Canonical IPAM owner* | Import/match/release | Display/reference | Consume | Conditional boot dependency | Task input | Address context |
| Fabric Blueprint/Intent | — | Permission | Scope | No ownership | Pass source facts only | No ownership | Owner | Consume if needed | Execute via task | Observe |
| OS/Image/Driver/Firmware target | — | Permission | Scope | Hardware compatibility ref | Prepare/release | Display ref if needed | Host profile only if network-specific | Owner/executor | Execute | Observe actual |
| Job execution | — | Permission | Scope | — | No execution | — | Invoke | Invoke | Owner | Observe result |
| Validation evidence | — | Permission | Scope | Basic entity rules | Scenario readiness | Topology evidence | Network assurance | Install validation | Execution evidence | Telemetry evidence |
| Telemetry/alerts | — | Permission | Scope | Link only | Not owner | Optional read | Assurance consumer | Install state consumer | Job result | Monitor owner |
| Issues/tickets | — | Permission | Scope | Asset link | Import issue link | Evidence link | Change link | Install link | Job link | Alert link |

\* IPAM 权威归属已冻结：CMDB/platform data domain 提供唯一 IPAM Domain Service；Kickoff Fabric 场景是导入/补录入口；Fabric 只消费发布版本，不双写。

## 2. GPU / 数据中心形态覆盖验收矩阵

| 场景 | 必须能表达 | 不能错误推断 |
|---|---|---|
| H200 SXM HGX | GPU SXM、Baseboard、CPU、NVSwitch（按确切 SKU）、NIC/HCA、BMC、PSU | 不得因 H200 推断 8 GPU 或固定 NVSwitch |
| H200 NVL | PCIe GPU、Slot、NVLink Bridge（如实际配置）、Host NIC | 不得套用 SXM Baseboard 模板 |
| B200/B300 HGX/DGX/OEM | 具体系统变体、GPU/CPU/Memory/NIC/DPU/PCIe/NVLink、固件兼容 | 不得将所有 OEM 服务器视为同一 BOM |
| GB200/GB300 Rack Scale | Rack Assembly、Compute Tray、NVLink Switch Tray、Power Shelf、管理网络、内部互联、外部连接 | 不得将整柜简化为普通 Server |
| Storage Server/Appliance | CPU、DIMM、HBA/RAID、NVMe/SAS/SATA、NIC、PSU、BMC、Storage Role | 不得强制 GPU 组件 |
| Management/Control/Login Server | 普通 Server、角色、管理/业务接口、BMC/OOB、OS Profile | 不得默认等同 GPU Compute Node |
| In-band Switch | Switch、管理/业务用途、端口、上联/下联、网络域 | 不得与 OOB 角色混淆 |
| OOB Switch | Switch、OOB role、BMC/PDU/设备管理端口连接 | 不得将其管理口和业务端口合并成单一 IP 字段 |
| Mixed Network | Ethernet/IB/NVLink、多网络用途、逻辑隔离引用 | 不得强制每种网络都有 IP/VLAN/VRF |

## 3. 模块级闭环验收

### Login/Admin/Project
- 用户身份与工程权限分离。
- 全局角色与项目角色分离。
- 项目/部署范围贯穿所有业务 API。
- 角色权限覆盖 Observer、DE、DL、NE、R&D、Admin 的实际职责；权限码是判定依据，角色名称不是代码分支。

### CMDB
- 可表达所有矩阵中的资产类别。
- 同一设备在多个视图/模块保持同一个 asset_id。
- 型号预期结构与实际组件分离。
- Interface/Port/MAC/IP、RackPlacement、Cable/Connection 不混为一体。

### Kickoff
- 多文件导入只补缺失信息。
- 设备身份和型号规则先于 Agent。
- Topology 输入可审核。
- Network 主要 IP Plan 导入和接口绑定。
- Provisioning 采用 Profile/Group/Exception。
- 三场景可并行准备，按真实依赖决定发布门禁。

### Topology
- 五个工作区共享稳定 ID、快照和证据。
- 聚合边/矩阵/束线可追溯到原始 Cable/Connection。
- 无记录不等于断开/空闲。
- 无 FIB 不做 Logical Trace。
- 2D Rack 是工程主视图，3D 仅可选增强。

### Next-stage and later modules
- Fabric 只拥有网络意图和配置交付。
- Provision 只拥有安装执行与结果。
- Auto Jobs 是 Keel 业务集成层，Kestra 是唯一通用执行运行时。
- Validation 汇总跨阶段证据。
- Fleet 资产身份来自 CMDB。
- Monitor 遥测权威，不复制 CMDB。
- Issues/Flows 通过稳定引用关联业务对象。

## 4. 统一 Definition of Done

任何模块完成前必须证明：
1. 其数据所有权明确，没有重复事实源。
2. 项目/部署范围和 RBAC 生效。
3. API 契约有 OpenAPI 定义。
4. zh-CN/en-US 使用同一全局 Design System。
5. 设备/网络/硬件对象引用稳定 ID。
6. 有错误、空态、部分成功和权限状态。
7. 与直接上下游的端到端契约测试通过。
8. 没有创建未批准的未来模块业务功能。


## 5. Continuous CMDB enrichment by implementation stage

| Stage | Producer | CMDB enrichment | Topology view | Downstream consumer |
|---|---|---|---|---|
| Kickoff planning | Kickoff | planned assets, expected model structure, planned placement, planned cable, IP assignments | Planning/Logical | Topology, Fabric, Provision |
| Network implementation | Fabric + device adapters | observed switch, NOS, ports, MAC/IP, LLDP, applied config references, link observations | Network Implementation / Actual | later Acceptance, Monitor |
| Server installation | Provision + hardware adapters | observed server/tray identity, components, BIOS/firmware/OS/driver facts | Installed / Actual | later Acceptance, Fleet, Monitor |
| Acceptance | Future Acceptance/Validation | verified facts and sign-off evidence (via controlled domain APIs) | Evidence views | operations |
| Operations | Fleet/Monitor/Issues | lifecycle, telemetry references, issue links; CMDB identity remains authoritative | current inventory/topology context | operations teams |

No stage overwrites earlier planned/expected facts. The same asset_id is retained throughout.


## GPU CMDB decision coverage

| Decision query | CMDB capability | External authority |
|---|---|---|
| GPU UUID → host/asset/model | scoped external identity + CI graph | DCGM/NVML/Redfish identity observations |
| Current GPU/MIG allocation | temporal runtime allocation projection | Kubernetes DRA/device plugin/Slurm scheduler |
| Historical GPU allocation/network attachment | bitemporal relationship graph | source events and collection history |
| GPU/NIC/Leaf failure impact | typed bounded graph traversal | CMDB topology + runtime allocation + Monitor incident refs |
| Baseline compliance | desired/observed version projection | Kickoff/Provision/Fabric/Validation |
| Retire readiness | guarded lifecycle and dependency query | maintenance/erase/operations evidence |

CMDB is the correlation and decision-data layer; it is not the source of scheduler allocation, time-series metrics or all validation decisions.
