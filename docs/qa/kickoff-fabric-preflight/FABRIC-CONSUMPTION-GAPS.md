# 新版 Kickoff 规划的 Fabric 消费缺口

核查日期 2026-11-28。口径为当前运行的规划器 `planning-2026-11-28.3`、此前同日补齐 DDN 和 VAST 的 `.2` 结果、当前 Fabric 0.31.0 和固定规划契约。以下五个项目的新版生成均已成功，生成记录的 `staging_import_id` 均为空。项目里的历史工作区和交接结果排除。本文的 Fabric 缺口来自新版生成记录与当前代码及 API 的逐段比对，完成新版入库和发布后才可做同版本运行验收。

- **读取**表示代码已读取固定字段，仍需核对下游是否用于范围、配置或核查。
- **发布缺口**表示确认方案有该值，当前 Network Input 没有传递它，或 Fabric 未从同一固定版本读取它。
- **消费缺口**表示固定事实已有表达，Fabric 当前没有用它定位范围、构建配置或展示。源方案尚未提供的事实在项目行单列。

## 新版项目明细

链路数是新任务 `balanced` 明细中的双端记录。端口使用生成记录的设备键和端口名，入库后须用映射得到的稳定 CI、Port 和 Connection ID 对账。

| 项目 / 最新任务 | 新版确认对象 | 下游对账重点 | 源方案待确认 |
| --- | --- | --- | --- |
| Supermicro GB200 NVL72 · `950ded96-42eb-4d71-9cd5-046ddbcdbd06` · `01a21fd4-c305-77e7-81c5-21ae32c061fa` | 144 条 400Gb/s InfiniBand，56 条 1Gb/s 带外。技术和模式已确定为 IB / `ib-rail-leaf-spine`，精确参考为空，当前记录无 SU、Rail 标签。 | IB 与 OOB 分开，按交换机维护 IB 基线、端口目标及现场读回。无精确参考时保留通用 IB 方案，UFM 管理端接、节点计算端接、Leaf–Spine 分别核对。见 F02、F06、F09。 | 1 个整柜带外上联待具体型号端口。不能按 DGX GB200 硬套 SU、Rail 或整柜 OOB 口。 |
| Supermicro GB300 NVL72 · `b335af2e-d4b7-4b82-be46-89a3590081c8` · `01a21fd4-c317-7a08-b250-e8257f902016` | A/B 各 72 条原生 800Gb/s 计算线，物理 Ethernet、组意图 RoCE。带外含 28 条 1G 和 4 条 100G。要求 A/B 交换侧故障域独立。示例 `GB300-GPU-00001/compute-trays-010/OSFP3 ↔ GB300-LEAF-00001/Port 20`。 | 区分 A/B 成员，计算托盘与柜体的管理口分别追溯。原生 800G 使用一个端口，OOB 接入和汇聚目标保留各自速率。见 F01、F02、F03、F04、F07、F09。 | 72 条托盘计算链路待精确物料，1 个整柜带外上联待明确端口。本方案未登记 SU、Rail 或 GPU↔NIC 映射。 |
| B300 + Dell F710 · `f29da090-bd49-4b7b-b0cd-362cf5260e59` · `01a21fd4-7fcc-7a6b-8cf9-8ea300fa339e` | 120 条。计算 A/B 各 32 条 400G，每面 16 条带 Rail 和 GPU 亲和性。一组 SU、2 节点、16 卡。管理 10 条、带外 26 条。存储前端 8 条 100G F710、4 条 400G GPU，后端 8 条 100G。例 `F710-00004/data2 ↔ STOR-SW-00001/Port 1[8x100G:4]`，总成 `STOR-SW-00001/Port 1/mpo-1` 长度 10,000 mm。 | 存储前端与后端分别识别。100G 模式按父笼口及禁用相邻口编译，不能把物料分支当独立 800G 笼口，也不能把纯 Ethernet 存储带入 RoCE。核对 GPU 侧 400G 和私有后端逐 Port ID。见 F01–F05、F07、F08。 | 100G 分路为有条件物料。CPU 最大功耗及设施容量仍待确认。 |
| B300 + DDN AI400X3 · `920659e3-3f09-4bc4-a05a-ac4707b071ed` · `01a21fb8-804a-7b40-b88e-b6de96d75aa4` | 128 条。计算 A/B 各 32 条 400G，每面 16 条带 Rail 和 GPU 亲和性。管理 6 条、带外 38 条、独立 RoCE 存储 20 条 400G。4 台阵列的数据口 1/3、2/4 各对同一笼口的不同通道，分别接不同交换机。每台的两控制器管理口 M 和 BMC 口 B 均接带外。 | 存储 RoCE 只进入本组前端存储交换机、实际有端口的配置目标。独立的 M/B 记录保留设备、端口和用途。核对主机 320Gb/s、双对端约束和 DDN 成组接线。见 F01–F05、F07。 | 当前目录光学组合含采购条件，不能作为现场互操作证明。 |
| B300 + VAST DASE · `e8745357-c830-430f-877f-46720f81295f` · `01a21fb8-8e66-7946-97b1-b204fe5e9ead` | 114 条。计算 A/B 各 32 条 400G，每面 16 条含 Rail 和 GPU 亲和性。带内 8 条、带外 22 条；前端 CBox 4×200G 和 GPU 4×400G，私有后端 12×200G。16 条连接引用无源分路总成。示例 `CBOX-00002/data2 ↔ STOR-SW-00001/Port 1[4x200G:2]`，对应总成 7,000 mm。每个 Ceres V2 共用管理/IPMI 口只产生一条物理端接。 | 400G 主机、200G 存储设备、200G 私有后端分别按端口匹配。CBox 的 i350 和 BMC 保留独立端口，Ceres 共口不能重复形成端口目标。前端/后端均为 Ethernet，保持独立范围。见 F01–F05、F07、F08。 | 分路采购条件与实物读回分别展示。 |

## 适配清单

### F01 · 稳定 Fabric 身份没有进入实施范围

- CMDB 固定连接已定义 `planning_fabric_id`、`planning_fabric_type`、`planning_network_purpose`、端接和双端稳定 ID。当前 `FabricPlanningLink` 的读取只选网络组、平面、Rail、SU、逻辑 Pod、线速及 Bond，前三个维度未进入 Fabric。当前 `scopeKeyForGroup` 有 Fabric 自有 Plane ID 时用该 ID，否则按用途和显示名生成范围键。
- 当前实现已能保留明确 A/B、存储后端名字和 OOB 端点。多组、多业务域扩展时，该范围键不能表达同一用途下彼此独立的 Fabric 实例、明确的共用物理口或上游稳定平面身份；同一范围也失去精确 `planning_network_purpose`。这是契约表达缺口，暂未用新版同版本运行证实误合并。
- 实施验收按固定 Revision 的 Fabric ID、Plane ID、端接 ID、设备 ID、Port ID 对账。允许同名范围、同一设备多个范围和明确共网；配置编译只合并同一设备的兼容配置，冲突落到具体端口和两个范围。
- [CMDB 固定规划契约](../../../contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md) · [Fabric 固定事实读取](../../../services/api/internal/cmdb/fabric_preparation.go#L69) · [范围键](../../../services/api/internal/fabric/plan_scopes.go#L87)

### F02 · SU、Rail、Pod、A/B 与故障域停在不同层级

- 当前读取 `planning_unit`、`planning_rail`、`planning_compute_pod`、`planning_line_rate_bps` 后主要进入端口关联摘要；`plan/scopes`、核查结果的分组 DTO 只有用途、角色、平面、资产和连接数。CMDB `compute_units`、`compute_members`、`compute_planes`、`compute_trace` 已定义稳定成员、路径、机柜分区和共用故障因素；当前 Fabric 方案没有对应的引用和可核对结果。
- 计算组选择的技术、参考、模式、最低失效接入线速、独立故障域和跨 SU 超售目标未随 Fabric Release 传递。现在可确认端口是否存在，无法在 Fabric 方案确认里对账 SU 归属、Rail 顺序、双平面端口覆盖、Leaf–Spine/Core 跨 SU 连通及单交换机故障剩余容量。普通 Ethernet、RoCE 和 IB 仍需保留显式技术，不能靠设备名或平面名称等价还原。
- 验收用 B300 8 卡节点逐条核对 GPU 槽位、NIC、A/B 两个通道、跨 SU 的 Leaf/Spine/Core 对端及共享 NIC。GB200 精确参考项目另核对 IB Rail 和 SLG；没有精确参考的本次 OEM 方案保持字段为空。
- [规划查询及参数](../../../contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#173-cmdb-固定计算规划查询) · [当前摘要](../../../services/api/internal/fabric/planning_targets.go#L124) · [范围 Schema](../../../contracts/openapi/fabric.yaml#L5996)

### F03 · 计划端口线速和父笼口拆分没有形成确定配置目标

- 现路径用已连接的 Port ID 确定配置范围，线速作为链路上下文。基础型号配置的端口默认主要是 `admin up`，命令编译从已确认的配置参数读取 `speed`、`breakout` 等属性。现有显式输入、配置模板或 AI 建议可提供参数，但固定规划的父笼口模式及互斥关系没有确定性映射到目标。工作台列出端口即可产生普通端口目标的现状，不足以证明光笼和通道可下发。
- 按设备精确型号修订还原父笼口、选择模式、通道、禁用笼口，再生成配置目标。验收用 Dell 的 8×100G 占用及相邻偶口、VAST 的 4×200G、DGX B300 的 2×400G 和 OEM GB300 的原生 800G。比对端口目标、编译命令与读回，跟踪同一稳定 Port ID。避免对拆分后的子口重复下父口命令。
- [参考配置](../../../services/api/internal/fabric/planning_reference.go#L85) · [端口配置编译](../../../services/api/internal/fabric/configuration_plan.go#L146) · [速率和 breakout 规则](../../../services/api/internal/fabric/configuration_rules.go#L65)

### F04 · 存储前端、后端及带内共网的目标不完整

- 独立存储 Release 已带产品、传输、设备侧、主机侧和后端三个线速字段，Fabric 会读；后端有独立成员范围，也有不继承前端 RoCE 的分支。当前只为 `dedicated` 发布存储意图，未发布主机最低带宽、独立对端或成员要求。范围收窄仅在 `storage` 的 Scope 保留组意图。共网记录 `storage_inband` 在用途归一化时可落到 `inband`，现场实施上下文缺显式的第二项用途与约束。
- 后续让同一物理端接保留可核对的用途和精确速率，独立存储分主机侧、设备侧、后端。Dell、VAST 的私有后端纯 Ethernet；DDN 只有确认为 RoCE 的存储目标应用相应策略。验收覆盖共用交换机、共用物理端口、独立网络三个输入，以及同一计算组挂多个存储速率。
- [Release 组装](../../../services/api/internal/kickoff/network_scenario.go#L345) · [用途归一化](../../../services/api/internal/fabric/planning_network_scope.go#L66) · [范围过滤](../../../services/api/internal/fabric/plan_scopes.go#L201)

### F05 · 计划 Bond 可见，但缺完整实施语义核对

- 现有 `planned_bonds` 已读取 Bond 稳定 ID、主机、对端和成员数，参数编辑器可定位对端端口。须在一个固定版本逐组核对完整成员、缺失成员、各端口角色和对端故障域；跨范围时保留原始分组。物理分路总成、双独立接入、主机 Bond 是不同事实，DDN 的成组端接不能直接等同于 LACP。
- 验收覆盖双平面、带内存储共网、跨机箱聚合与无聚合的双口；已确认的主机模式及交换机侧协议、VLAN、MLAG 衔接按其实施归属，逐端口核验。还要测试部分成员只能提示缺项。
- [Bond 读模型](../../../services/api/internal/fabric/planned_bond.go#L13) · [参数编辑器](../../../apps/web/src/features/fabric/PlanTargetEditor.tsx#L225)

### F06 · IB / UFM 与非 Cumulus 的配置实现范围不足

- 当前自动参考配置仅对指定 Spectrum 型号走 Cumulus NVUE 5.16，配置档案校验也限制该适配器、版本。IB 端接可以消费、Ethernet Loopback 可避开 IB，但无法由同一实现形成 QM9700 的 IB 配置及 UFM 核查；非 Cumulus 的 Dell 私有后端也需要自身适配或标记外部托管。当前配置工件以单一适配器和 NOS 版本为基准，未来接入混合 NOS 后，配置编译必须按设备选择适配器并按兼容性组织工件。
- 设备准备需区分交换机 NOS、UFM 管理角色和端口用途。验收逐型号对照发布版本、UFM 到本组独立 Leaf 的接入、IB 管理端口与 GPU Rail 分离、IB / OOB 不进入 Ethernet 路由及 RoCE，外部托管范围保留计划端接和交接确认。
- [型号适配匹配](../../../services/api/internal/fabric/planning_reference.go#L19) · [配置档案限制](../../../services/api/internal/fabric/configuration_profiles.go#L103) · [工件适配器检查](../../../services/api/internal/fabric/configuration_plan.go#L165)

### F07 · 光模块、分路总成和 GPU 亲和性未接到实施核查

- CMDB 固定投影已支持端点 GPU/NIC 亲和性、Cable、目录修订、光学总成和规划长度。当前 Fabric 轻量端接事实没有读取 Cable ID、总成和亲和性。设备参数能定位固定端口，却无法核对父端口选定模块、共享总成的单次采购计数或现场模块差异。
- 用 Dell 两个 10m 总成和 VAST MPO 分路核对 `总成 → 父笼口 → 通道 → 双端 → 对端模块`。GPU 亲和性用于规划与实施对照，按精确型号映射保留槽位；现场 UUID、BDF、线缆与模块型号按采集证据写回。GB300 72 条待选物料仍展示缺项。
- [固定连接 Schema](../../../contracts/openapi/cmdb-facts.yaml#L9207) · [Fabric 轻量端接事实](../../../services/api/internal/cmdb/fabric_preparation.go#L69)

### F08 · 存储、带内管理、边界配置要按网络目的给出目标

- 当前配置域是基线、端口、路由、RoCE，可复用。上游新增的计算东西向、存储、带内管理、带外及边界用途，目前没有确定性映射到各自的规划核查项和实施目标。存储档位与 Bond 不应自动产生地址、VLAN、VRF、BGP 或租户路由。
- 后续把确有规划依据的端口角色、接口用途、组和对端用于目标建议。管理地址、Loopback、子网、VLAN/VRF、ASN 等缺失值保留在 Fabric 补录。验收时让同一交换机同时具备管理口、计算口或存储口，逐端口核对每个配置域为何适用及输入位于何处。
- [方案目标生成](../../../services/api/internal/fabric/network_plan.go#L311) · [工作台参数编辑](../../../apps/web/src/features/fabric/PlanTargetEditor.tsx)

### F09 · 整柜管理、带外汇聚和故障核查粒度

- 当前已有 OOB 独立用途，计算交换机的管理端接不自动把该设备列为带外实施设备。新版还需要区分 BMC 单口、管理/IPMI 共口、阵列控制器管理口、ToR 管理上联、OOB 汇聚和外部边界。当前分组 DTO 和核查枚举缺按接入角色、上联对端数、独立故障域的工程检查。
- 给已有明确链路按固定 Connection ID 核对两端及规划的最低上联数。单 BMC 口保留单端接，双上联要求作用在明确的 ToR/汇聚层。整柜物理组件与柜外交换机按真实项目角色纳入，不能把柜内 NVLink 或电力数据当成普通 Ethernet 实施目标。
- [带外成员规则](../../../services/api/internal/fabric/planning_network_scope.go#L260) · [核查 Schema](../../../contracts/openapi/fabric.yaml#L6059)

## 下一阶段的验收口径

同一次确认规划取 Generation ID、Import ID、CMDB Planning Revision、Release ID 和 Fabric 工作区版本。逐项目输出固定 `Fabric/Plane/SU/Rail → Connection/Port → 配置域/设备目标 → 命令计划` 的对应关系，记录无配置意图、业务待录入、物料待定与软件适配缺项。同一设备在多个合法范围时用端口级对账。大型 B300 跨 SU、精确参考 IB 多 Rail、混合网络组、存储共网与自定义边界应以当前生成器重新生成的正式样本验收；当前五个新版结果对这些场景只支持契约与代码层的结论。
