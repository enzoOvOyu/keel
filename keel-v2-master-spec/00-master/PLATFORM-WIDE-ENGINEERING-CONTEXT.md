# Keel V2 平台级工程上下文与生命周期

**权威文件｜适用于全部当前模块和未来模块**

## 1. 平台核心价值

Keel 是完整 GPU 数据中心工程交付与运维数据平台。

核心链路：

`Kickoff 开局 → 三场景消费/补录 → 分阶段实施 → CMDB 持续富化 → Topology 多阶段展示/检查 → 验收 → CMDB 运维数据支撑`

CMDB 不是一次性入库结果，而是贯穿项目规划、网络实施、服务器装机、验收和运维的持续演进工程数据底座。

## 2. 当前与后续产品路线

### 当前 Greenfield 基础建设
1. Login / Authentication
2. Admin / Multi-tenant RBAC / Audit / Logs / Global Settings
3. Project / Deployment
4. CMDB
5. Kickoff
6. Topology 五个专业工作区

### Topology 完成后的紧接阶段
1. Auto Jobs 平台集成：采用 Kestra 作为执行平台基座，不自研调度器、Worker、SSH 执行引擎或通用 Flow Runtime。
2. Fabric：已有完整产品设计，按交互式网络工程实施平台建设。
3. Provision：接入真实硬件环境后深化产品设计，采用发现驱动、证据驱动的方式实施。

Fabric 和 Provision 的业务准备可以提前，但执行闭环依赖 Kestra 集成。Validation、Fleet、Monitor、Issues、Flows 等后续产品按独立阶段建设。

## 3. 统一工程上下文

### 3.1 Tenant / Organization
- Tenant 是多租户数据隔离和授权边界。
- 用户可以属于一个或多个 Tenant（是否允许跨租户用户由平台策略控制）。
- Project 必须归属于一个 Tenant。
- 所有租户业务记录必须具备 tenant scope，不能只依赖前端 project filter 隔离。
- Global Model Catalog 是平台级只读/受控发布目录；Tenant Custom Catalog 属于租户。

### 3.2 Project / Deployment
- Project 是客户工程项目和业务授权边界。
- Deployment 是 Project 下具体数据中心部署、集群、交付批次或实施范围。
- 一个 Project 可有多个 Deployment。
- Deployment 可引用目标架构标签，例如 HGX H200、HGX B200、GB200 NVL72、GB300 NVL72、Mixed GPU Cluster。
- target_architecture 是架构标签，不替代设备级 Model Binding。
- Deployment 可关联 Site/Room/Rack 范围；物理空间层级由 CMDB 管理，不在 Project 重复建树。

### 3.3 Asset / Device
全平台统一使用 CMDB `asset_id`。设备身份不能由 hostname、SN、MAC、IP 或 Rack/U 代替。

设备是什么、承担什么角色、连接什么网络必须分开：
- `device_type`: server / switch / router / storage_appliance / rack_scale_system / tray / pdu / ups / other
- `device_role`: compute / storage / management / control_plane / login / provisioning / monitoring / utility / spine / leaf / border / oob_management / inband_management 等
- `network_purpose`: compute / storage / inband_management / out_of_band_management / provisioning / tenant_access / service / monitoring / cluster_interconnect
- `network_technology`: ethernet / infiniband / nvlink / proprietary / other
- `protocol_capability`: roce / bgp / evpn / vxlan / pfc / ecn / adaptive_routing 等

角色必须来自工程规划、已确认资料或设备配置，不能仅凭名称猜测。

## 4. CMDB 的持续富化模型

所有重要工程字段和关系区分四种事实：
- `planned`：Kickoff 或工程资料给出的规划。
- `expected`：型号/模板推导的预期结构。
- `observed`：Fabric、Provision、Redfish、设备发现或现场采集得到的实际值。
- `verified`：规则或授权工程师核验后的事实。

生命周期状态独立于事实状态：
`planned / ordered / received / inventoried / installed / commissioned / operational / maintenance / retired / replaced`

以上是既有生命周期枚举，不是交付消费者必须逐级通过的审批链。交付阶段状态与 Topology/Fabric/Provision 消费规则已按用户要求收口于 `contracts/governance/API-CONTRACT-GOVERNANCE.md` §14（仓库根目录）。规划入库可直接消费；维护、退役和替换等运维变更保留身份/时态历史，不能作为当前交付的前置门槛。

不得用新阶段 observed 值覆盖 planned/expected。差异必须保留并可追溯。

### Stage 1 — Kickoff 开局
建立：
- 项目/Deployment 规划资产身份。
- 全局/租户型号绑定。
- Expected Hardware Composition。
- Rack Placement 规划。
- Interface/Port 预期结构。
- Cable/Connection 规划。
- 网络场景的 IP Assignment。
- 装机场景的目标配置引用和设备组。

### Stage 2 — Fabric 实施
持续富化：
- 交换机和网络设备实际身份。
- 实际 NOS/版本、设备能力和接口信息。
- 实际 IP、MAC、端口状态和配置状态。
- 实际 ZTP、配置构建、部署和验证证据。
- 实际物理连接观测（如采集/现场核验）。
这些事实写入 CMDB 对应资产/接口/关系或受控 observation；Fabric 保留自己的 Blueprint、Intent、ConfigBuild、ChangeSet 和 Deployment 业务对象。

### Stage 3 — Provision 实施
接入真实硬件环境后采集：
- 实际服务器/Tray 身份、SN、型号和组件。
- GPU/CPU/Memory/NIC/HCA/DPU/Storage/PSU/BMC。
- BIOS、BMC、GPU、NIC、DPU 固件版本。
- OS、Kernel、Driver、CUDA/DOCA/OFED 等实际软件环境。
- 实际启动方式、安装结果和设备发现证据。
这些字段不预先假设每种设备都存在；由适配器/采集结果填充，并记录来源、时间、工具版本和确认状态。

### Stage 4 — 验收与运维
Topology 展示规划和实际多视角；未来独立 Acceptance/Validation 模块消费差异、实施结果和证据。CMDB 保留最终工程资产事实、生命周期和来源，供未来 Fleet/Monitor/Issues 等运维产品引用。

## 5. 模块职责与边界

| 模块 | 权威职责 | 不应拥有 |
|---|---|---|
| Login | 用户认证、会话、密码、可选 SSO | 项目工程权限 |
| Admin/RBAC | Tenant、用户管理、角色、权限、全局配置、审计和平台日志查询 | 资产事实 |
| Project | Project、Deployment、成员、项目上下文 | 设备身份和物理空间树 |
| CMDB | 资产身份、型号目录、硬件组成、接口、端口、物理连接、位置、观测事实 | Fabric Intent、Provision 执行、遥测时序库 |
| Kickoff | 文件导入、识别、资产规则执行、三个场景补录、发布 | 独立资产事实库、网络配置引擎、装机执行 |
| Topology | 规划/实际多视角、物理关系展示、工程检查与证据查询 | 资产关系写入源、完整验收工作流 |
| Fabric | 网络工程交互设计、Blueprint/Intent、配置生成、实施、网络验证 | CMDB 资产身份、通用任务执行引擎 |
| Provision | 真实硬件发现、安装准备/实施、安装结果 | CMDB 资产身份、通用任务执行引擎 |
| Auto Jobs | Kestra 集成后的统一执行能力 | 网络/装机业务意图 |
| Future Acceptance | 跨阶段规划/实际差异验收 | 资产身份来源 |
| Fleet/Monitor | 运维视图、遥测和告警 | CMDB 静态资产事实 |

## 6. 三场景的正确含义

### Topology 场景
Kickoff 收集基础资产、位置、型号、端口和物理连接规划，审核后发布。Topology 的基础规划视图在 Kickoff 三场景准备完成后即可形成。

### Fabric 场景
Kickoff 中的 Fabric Tab 是 IPAM/IP 规划导入入口。用户导入 IP 规划并匹配设备接口，补齐必要冲突后发布 Network Input Release。Fabric 消费该 Release 并进行网络工程设计和实施。Kickoff 不补齐全部 BGP/QoS/EVPN/NVUE 意图。

### Provision 场景
Kickoff 只准备已知的装机目标、设备组和可引用配置。真实硬件到场后的发现、兼容性确认和实际安装参数由 Provision 在真实环境中获取并持续写入 CMDB。不要在没有真机和目标软件栈证据前冻结完整安装矩阵。

## 7. Topology 三阶段视角

1. **Planning Topology**：来自 Kickoff/CMDB planned + expected + reviewed connection data。
2. **Implementation Topology**：Fabric 实施后，显示网络设备、接口、配置和现场连接观测。
3. **Installed Topology**：Provision 实施后，显示实际服务器/Tray、硬件组成、NIC/GPU、软件和设备发现结果。

每个视图必须标明数据阶段、快照/版本、事实状态和时间。逻辑规划与实际物理结构可以并列/叠加对照，但 Topology 不替代未来独立验收模块的差异审批工作流。

## 8. 全局集成上下文

跨模块按需携带：
- `tenant_id`
- `project_id`
- `deployment_id`
- `asset_id` / `component_id` / `interface_id`
- `schema_version`
- `source_revision_id` / `release_id`
- `snapshot_hash`
- `provenance_ref`
- `observed_at` / `collected_by` / `collector_version`

任何模块不得以设备名称作为唯一关联键。


## 9. IPAM and object storage decisions
- Kickoff's Fabric scenario tab is the only user-facing IP plan import/write entry in this phase.
- IP assignment persistence uses one authoritative IPAM domain API. Kickoff calls it; Fabric consumes the immutable published Network Input Release. No separate writable IPAM copies in Kickoff and Fabric.
- Object bytes use S3-compatible storage. Development uses MinIO; production provider is replaceable through configuration.


## 10. GPU-specific CMDB architecture
The canonical CMDB architecture is extended by:
- immutable CI identity and scoped external references;
- separate physical GPU and dynamic MIG resource CIs;
- field-level authority/freshness reconciliation;
- temporal typed relationship graph;
- append-only fact observation/change ledger;
- read-only scheduler/DRA allocation projections;
- no high-frequency telemetry or scheduler write path in CMDB.

Use the CMDB GPU architecture documents under `04-cmdb/08-gpu-identity` through `04-cmdb/12-implementation`. These documents refine, not replace, the platform-wide ownership boundaries.



## 11. Tenant ownership vs Project/Deployment association
A physical CI belongs to one Tenant. It is associated with Project/Deployment through a temporal assignment relation, not a mutable single `project_id` field. Reassignment closes the old association and creates a new one; history remains queryable. Shared CIs require an explicit shared-resource policy. Project-scoped authorization filters through these associations.

## 11. Kickoff AI Skill runtime dependency
Kickoff Engineering Skill uses a versioned, approved domain Knowledge Pack and the shared platform AI Gateway. Admin configures providers/models/task routing in Phase 1; Kickoff integrates the gateway in Phase 4. Skill knowledge authority is defined in `05-kickoff/04-agent-skill/SKILL-KNOWLEDGE-SOURCES-AND-GOVERNANCE.md`. No separate AI product/chat workspace or provider-specific SDK is built inside Kickoff.
