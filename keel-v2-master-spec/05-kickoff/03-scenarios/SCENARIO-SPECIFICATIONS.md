# 05. 三个消费场景的产品与数据规范

## 1. 共通原则

三个场景共享 CMDB Asset ID、Model Binding、Hardware Composition、RackPlacement、Interface 和 Physical Connection。场景配置不复制基础资产。每个场景拥有自己的 readiness、revision 和 release。

## 2. Topology 场景：基础工程审核

### 目标
审核工程资料形成的空间、设备、组件和物理连接事实，支撑 Global Topology、Network Architecture、Physical Cabling、Link Tracing、Rack Detail 五个视图。

### 工作流程
- 从 CMDB 读取基础数据和来源证据。
- 显示项目范围内未匹配型号、待绑定实际资产、缺失落位、接口缺失、端接不完整等问题。
- 用户在批量工作台修复异常；详细拓扑图作为空间/关系审核视图，不要求逐个打开设备表单。
- 规则检查 U 位冲突、机柜尺寸、端点存在、端口能力、Cable 介质/连接器兼容、规划/实际关系差异。
- 发布 Topology Release。

### 必须区分
- Planned Placement / Observed Placement。
- Planned Connection / Observed Connection / Verified Connection。
- Declared GPU count / Expected GPU count / Observed GPU component count。
- 逻辑网络链路和物理 Cable。

### 不阻断基础入库的字段
实际 SN、MAC、实测状态、实测固件和验证结果可在设备未到场时缺失。Topology 发布必填根据项目所需的视图范围和设备阶段确定；不能把“画出规划拓扑”与“物理连接已验证”混为一谈。

## 3. Network 场景：地址分配与 Fabric 输入准备

### 与 Fabric 的最终边界（统一决策）
- 网络场景的主要人工补录是 IP 规划文件导入、设备/接口匹配和异常处理；前提是基础资产与物理连接数据已具备。
- “IP 导入后 Fabric 可以开始工作”指 Kickoff 发布 Network Input Release 后，Fabric 可以创建 Workspace 并开始 Blueprint/Intent 设计；不代表 Fabric 已经具备配置编译、下发和交付验收条件。
- Kickoff 发布 `NetworkPlanRevision` 时，其语义为 Network Input/Bootstrap Plan：IP Assignment、接口绑定、网络域引用，以及原始工程资料中已经明确且经审核的网络规划事实。
- Kickoff 不要求用户在此处补齐 BGP、BFD、EVPN、VXLAN、QoS、PFC、ECN、Adaptive Routing 等 Fabric 配置意图。缺失项由 Fabric Blueprint/Intent 负责。
- 如果原始工程资料已经包含 ASN、BGP Neighbor、VLAN、VRF、VNI、QoS 等明确规划，Kickoff 必须保留来源和版本并随发布交付，不能要求用户在 Fabric 重复录入。
- Fabric 的配置编译门禁与 Kickoff 的 Network Input Release 门禁是两个不同层次：前者还需 Blueprint、Profile、设备能力和适配器支持。
- 详细契约见 `06-shared-contracts/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md`；未来 Fabric 产品设计见 `09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md`。



### 目标
尽可能只补录基础资料和 Fabric 网络方案未提供的数据，形成 Fabric 可消费的设备/接口/IP 关联输入。

### 明确边界
- Fabric/Network Domain 若已经拥有 Network Intent、VLAN、VRF、ASN、BGP、MTU、角色模板等权威配置，Kickoff 只引用其 profile/revision，不复制一套同名配置。
- CMDB/platform IPAM Domain Service 负责 IP Assignment 唯一写入和接口绑定；Kickoff Fabric 场景调用该服务，Fabric 消费发布版本。
- MAC 是接口身份/发现事实，不是一般意义的规划字段。未到场设备允许先绑定 Planned Interface，待发现后再绑定 MAC。

### 最小工作流
1. 选择项目网络 profile / Fabric intent revision。
2. 导入 IP 规划文件。
3. AI/规则识别列和地址语义。
4. 按稳定设备 ID/SN、接口名称、MAC、项目内唯一设备名进行匹配。
5. 将地址绑定到 Interface/Planned Interface；不能只绑定 Server 根资产。
6. 检查 IPv4/IPv6、CIDR、网段范围、保留地址、网关、地址池、重复分配、接口归属和网络引用。
7. 聚合展示未匹配、冲突、缺失和可自动确认项目。
8. 提交 IPAM 事务并计算 Network Readiness。
9. 发布 Network Release，Fabric 按 release_id 消费。

### IPAM 模型要求
- IPv4/IPv6 原生解析和规范化；CIDR 使用标准网络库校验。
- 支持 Subnet、IP Pool、Reserved Range、Gateway、Allocation、Release、历史有效期。
- 同一地址在同一地址管理域/租户范围内不能存在冲突有效分配；策略必须支持 Anycast/VRRP 等合法共享地址例外，且显式建模，不得简单全局唯一。
- 支持 VRF/Network scope；不能把同一地址在不同隔离网络中误判冲突。
- 保留 planned/reserved/assigned/observed/released 状态。
- 规划地址和实际发现地址并存并可比较。

### 网络发布门禁
按网络 profile 的目标设备/接口计算必填项。至少验证 IP 语法、地址范围、冲突、接口存在、网络引用有效、必要的 VLAN/VRF/MTU/role 参数由权威 Fabric profile 提供。不能要求每种网络都有 IP；NVLink 等非 IP 网络不适用 IPAM。

## 4. Provision 场景：装机目标配置解析

### 目标
用项目级模板和设备组继承，尽量避免逐台补录，形成 Provision/Auto Jobs 可消费的目标配置。

### 继承链
Model/Platform capability -> Compatibility Profile -> Project Provisioning Profile -> Device Group Binding -> Device Exception Override -> Resolved Target Config。

### 配置对象
- OS family/version/architecture。
- Image reference（必须使用 catalog ID、版本和 digest/immutable identifier）。
- GPU driver、CUDA/toolkit（若适用）。
- NIC driver/OFED（按硬件和 OS 适用）。
- BIOS profile。
- BMC/BIOS/GPU/NIC/DPU firmware baseline。
- Boot/PXE policy 和必要的网络依赖引用。
- 安装后验证 profile。

### 配置分组
按型号 revision、硬件 variant、NIC/DPU 类型、网络角色、目标 OS/软件栈分组。相同组应用统一模板；仅显示不兼容或例外设备。禁止对 64 台相同设备逐台打开表单。

### 兼容性
兼容性矩阵必须有来源、版本、适用硬件、OS、内核、驱动/固件范围和限制。Agent 可以推荐，但只有确定性 Compatibility Validator 能给出可发布结论。缺少可信兼容性资料时标记 `unknown` 并进入审核，不能自动判断 compatible。

### Provision 发布门禁
- 目标设备身份和型号绑定符合策略。
- Image 存在、架构匹配、digest 固定、可用。
- 适用的驱动/固件/BIOS profile 已解析。
- 兼容性状态满足策略。
- PXE/安装所需网络依赖有效。
- 设备级覆盖有原因和审批（按风险）。
- 发布记录锁定目标配置版本。

Kickoff 只准备配置，不执行安装、刷写和 PXE。执行状态由 Provision/Auto Jobs 返回。

## 5. 三场景依赖关系

Topology 是基础工程事实的主要审核场景；Network 和 Provision 可以在基础模型足够时并行准备。Provision 是否依赖 Network Release 由安装策略决定：若 PXE/管理网络是安装前置，则必须依赖对应网络 release；若使用独立管理链路或外部服务，则通过 profile 明确依赖，不强制全局串行。

## 6. 变更影响

变更只使受影响场景失效：
- RackPlacement 变化：Topology；如网络 profile 依赖 rack group，则 Network 相关投影。
- Interface/MAC/网卡型号变化：Topology connection、Network IP binding、Provision compatibility。
- IP Assignment 变化：Network；Provision 若依赖 PXE 网络则失效。
- OS Image/Driver/Firmware Profile 变化：Provision。
- 设备备注变化：不使其他场景失效。

依赖关系由字段级/实体级 dependency registry 定义，不用“任意 CMDB 变更导致全部场景 stale”。


## 7. 场景交互与依赖补充

- 三个场景不是全局串行流水线。基础资产/拓扑数据可先准备；Network 和 Provision 在依赖满足时并行。
- Network Release 是否为 Provision 前置，由具体 Boot/PXE/管理网络 profile 声明，不设全局硬依赖。
- 拓扑审核页面复用五个既有 Topology 视图；Kickoff 增加问题定位、来源证据、批量确认，不复制拓扑编辑器。
- Network 采用 IP 分配工作台；MAC 从接口事实继承，缺失时标记待发现，不能强制用户逐行输入。
- Provision 采用项目模板/设备组/例外差异视图；不得要求逐台填写同一份配置。
- 补录操作与初始导入使用同一 Domain API、Provenance、Validation、Revision 和 ChangeSet，不建立旁路写入。

详细交互见 `06-ux/INTERACTION-FLOWS-DETAILED.md`；Skill 触发边界见 `04-agent-skill/SKILL-INVOCATION-MATRIX.md`。

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.


## 8. Fabric 场景 Tab：IPAM / IP 规划录入入口（最终决策）

Kickoff 三个场景 Tab 的名称保持 Topology / Fabric / Provisioning。这里的 Fabric Tab 在 Kickoff 中不是 Fabric Blueprint 配置页，而是 Fabric 的网络输入准备入口。

### 用户操作
1. 导入 IP 规划表（CSV/XLSX）。
2. 系统按 Asset ID、SN、设备名、Interface ID/名称、MAC 证据匹配。
3. 自动将 IP 绑定到 Interface 或 Planned Interface。
4. 按网络/地址域批量检查子网、地址冲突、保留地址和重复绑定。
5. 只展示未匹配、冲突和缺失项；支持批量确认/修复。
6. 确认后调用唯一 IPAM Domain Service 写入。
7. 发布 Network Input Release，交给 Fabric 消费。

### 权威写入边界
- UI 入口位于 Kickoff 的 Fabric 场景 Tab。
- IPAM 写入由 CMDB/platform IPAM Domain Service 的唯一 API 执行；该归属已冻结，不得在 Kickoff 或 Fabric 内建立第二套写入存储。
- Fabric 是下游最终消费者，读取发布的 IP/接口映射版本。
- Fabric 自己维护 Blueprint、Plane/Tier、网络意图和配置。
- MAC 是接口事实/匹配证据；不是每行 IP 导入都必须人工填写的字段。
- 规划接口可在 MAC 尚未发现时接收计划 IP；现场 MAC 到达后绑定至同一 Planned Interface。

### 发布门禁
- 设备和接口映射无歧义。
- IP 格式、地址族、子网和地址域唯一性通过。
- 所引用 Network/VRF/Address Domain 存在或有明确待 Fabric 创建的引用状态。
- 原始来源、导入批次和修订版本保留。
- 发布后 IP Plan 不可原地修改；修改产生新 revision。

Kickoff 不要求用户在 Fabric Tab 填写 BGP、EVPN、VXLAN、PFC、ECN、QoS、NVUE 或 DMS 配置。


## 9. IP Plan draft, commit and release atomicity

The IP plan import flow must not create an inconsistent state where some assignments are committed but the scenario release silently fails.

Use this sequence:
1. Parse/import into an IP Plan Draft / staging revision; no canonical assignment is changed yet.
2. Validate all candidate assignments against address-domain, prefix, interface, conflict and authorization rules.
3. User confirms the proposed delta.
4. CMDB/IPAM Domain Service commits the assignment batch transactionally with `expected_revision` and idempotency key.
5. The commit returns an immutable `ip_plan_revision_id`.
6. Kickoff publishes a Network Input Release referencing that exact IP Plan revision and the CMDB snapshot.
7. If release publication fails after IPAM commit, keep the committed revision as an unpublished draft/revision, show an explicit recoverable `commit_succeeded_release_pending` state, and allow idempotent publish retry. Do not roll back unrelated prior assignments.
8. Fabric consumes only a published Network Input Release, never an unreviewed draft.

The IPAM service must support revisioned batches so the published release is a stable, reproducible input.
