# 交互式工程开局 → Fabric 交接前验收

整改后的项目、固定版本和实际剩余输入见 [复测记录](RETEST.md)。

2026-11-27。本地 8999，生成器 `planning-2026-11-27.6`。每个场景新建项目，使用已发布型号修订、明确设备数量、合成机房与电力条件。通过正式 API 保存工程输入、运行网络预览、生成、分页读取均衡方案。基础样例实际确认入库，再按固定 Planning Revision 对账。桌面浏览器核对了混合项目的计算网设置、旧整柜版本的集中检查和 B300 的网络实施准备。本轮止于 Fabric 差额计算，未发布 `network_input`，未接收实施工作区，也未下发任何命令。

权威口径：[Kickoff → CMDB 固定规划契约](../../../contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md) · [Fabric 交接契约 §17](../../../contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#17-计算单元平面与独立存储规划) · [NVIDIA DGX B300 官方网络](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html) · [DGX B300 端口](https://docs.nvidia.com/dgx/dgxb300-user-guide/introduction-to-dgxb300.html#dgx-b300-port-description) · [NVIDIA DGX GB200 官方网络](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-gb200/latest/network-fabrics.html) · [NVIDIA GB300 NVL72 网络](https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/network-logical-architecture.html) · [DGX H100](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-h100/latest/network-fabrics.html) · [DGX H200](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-h200/latest/network-fabrics.html) · [DGX B200](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-b200/latest/network-fabrics.html)

## 本轮可确认的网络能力

- DGX H100、H200 和 B200 分别按精确型号走 8 条单向 400G InfiniBand 计算接入，每节点 3.2 Tb/s。小规模样例沿参考规模保留 Leaf–Spine，采购数量要按实际计划审核。三个样例的 272 条计算端接均有条件选型。自动默认 1:1 计算目标，UFM 未提供时明确提示。
- DGX B300 64 台生成 2,160 条双端。A/B 各 1,024 条计算端接，另有 112 条 OOB 端接。每节点 A/B 各 3.2 Tb/s，每面 SU 接入与 Leaf 上联均为 204.8 Tb/s，0 条未选线缆、0 条路径待定。每对 A/B 计算通道同属实际主机，保留本机共享 ConnectX-8／OSFP 风险提示。
- DGX GB300 当前双平面配置展开 18 个计算托盘、9 个互联托盘、8 个电源架和 2 台管理交换机。计算面 A/B 各 144 条，包含托盘接入与 Leaf–Spine，每托盘单面线速 1.6 Tb/s。独立带外共 36 条，部分计算线缆有选型条件。8 条 100G 带外上联与 28 条 1G 带外端接分别保存。
- 显式输入优先于参考缺省值。B300 把单交换机故障后的最低接入设为 3,600 Gbps、超售比设为 2:1、独立故障域设为 false，生成结果原样保留；容量核查报告实际计划上界 3,200 Gbps。AI 实测返回推荐参考与模式。设备范围仍取结构化输入。手工参考生成虽只默认勾选 OOB，后端能按所选精确参考补回 B300 和 H100 的计算模式。
- 正确登记两条带内口和独立 BMC 的 CPU 配置进入混合计划，两台 CPU 各接不同带内交换机且各有独立 BMC。显式选两个 Bond 成员的 DDN 用例保存每台 GPU 主机的 2 个成员、2 个独立交换机对端及接口用途。规划成员只描述物理计划和结组意图，Fabric 仍确认实际模式和配置。

## 交接问题及整改建议

**优先修复计算 RoCE 意图在确认清单中丢失。** 两个 B300 新项目均使用 4 台同型号 DGX B300，计算接入与上联计数相同。自动推荐的候选摘要显示 RoCE，显式 Ethernet 的摘要显示 Ethernet，两个项目各 128 条计算端接及其 256 个接口在固定 CMDB 快照均保存为通用 `ethernet` 用途。GB300 Twin-Planar 同样如此。交换机和物理端口的技术是 Ethernet，计算网络是否需要 RoCE 是另外的工程意图。当前只在 `roce-rail-leaf-spine` 配对路径标记 RoCE，双平面重点数据在生成摘要中缺乏可交接的显式标记。Fabric 的规划目标按固定端点用途或存储 RoCE 意图判断，Kickoff 的发布也只额外携带独立存储的技术意图。应让明确的计算 RoCE 意图进入固定的组／平面及计划接口，用既有 Fabric 范围消费，复验纯 Ethernet 不生成 RoCE 目标、B300 和 GB300 的 RoCE 平面可计算相应目标、OOB 永远不混入。 [生成接口属性](../../../services/api/internal/kickoff/planning/engine.go#L1018) · [发布](../../../services/api/internal/kickoff/network_scenario.go#L323) · [Fabric 目标推导](../../../services/api/internal/fabric/planning_network_scope.go#L177)


| 问题 | 复现及根因 | 修复与复验 |
| --- | --- | --- |
| 混合项目不能按网络组明确指定计算技术 | 自动推荐下 H200 的 IB 与 B300／GB300 的 RoCE 同案生成 820 条。显式选 RoCE 后，合法的 IB 组使整次生成失败，返回 `ENGINEERING_TECHNOLOGY_NOT_APPLICABLE`。表单在组内显示项，实际写项目级技术与模式。OpenAPI 的每组要求仅有集群、Pod、故障域、存活线速、超售、对端与利旧等字段。 | 项目级技术和模式作为缺省偏好，每个计算组保存有效参考、技术和模式。表单现有 Pod 名称录入，另应补已有契约的 `compute_cluster` 输入；没有明确集群键时保留未知。预览、AI、手工生成、确定性匹配与固定快照共用这份数据。复验修改一组时另一组的技术、线速、端口、Rail 保持一致。 [前端](../../../apps/web/src/features/kickoff/InteractiveNetwork.tsx#L229) · [输入字段](../../../contracts/openapi/kickoff.yaml#L8369) · [模式合并](../../../services/api/internal/kickoff/planning/port_modes.go#L126) |
| GB300 的录入完整率掩盖了生成缺项 | 固定 Revision 逐项一致，仍报 2 台柜内 ToR 缺型号。双平面发布版的管理 ToR 有上联模板，`model_revision_id` 成员修订为空；父级端口前缀只给端口。整柜专属宽、深、高和装配 U 位未录入。预留柜位后生成器按设计清除通用空柜规格，柜身高度和托盘 U 位随之为空。`unplaced_count=0` 仅说明柜位已分配。 | 按具体整柜版本补有证据的机柜几何、装配位和可实施 ToR 的型号、端口、角色。没有官方数据的 OEM 变体按厂家装配表或项目订单选择，避免套用通用空柜数据。复验柜身、安装位置和成员类型，以及 Fabric 原 CI、成员型号和端口。 [型号展开](../../../services/api/internal/kickoff/planning/assembly.go#L13) · [整柜预留](../../../services/api/internal/kickoff/planning/assembly.go#L67) |
| GB200 整柜带外和 IB 物料不完整 | 按一次小规模输入先报 Leaf–Spine 容量不足。以 32 Leaf、24 Spine 重算后该项消失，但仍有 72 条托盘 OSFP 至固定分拆的 Leaf 子口无合格物料，整柜带外上联为 0。已发布成员模板未给 ToR 标记外联用途或有效型号，`ASSEMBLY_OOB_UPLINK_UNKNOWN` 又未计入未连接摘要。老 GB200、GB300 修订可由历史草稿或 API 明确指定，只有整柜对象，展开托盘和计算端接均为 0。 | 给在用版本补精确 ToR 对接和验证过的 NDR400 组件，按整个物理笼口及分支拓扑匹配，区分待选和已具备采购条件。型号选择按用途标注可规划版本，旧草稿提示确认替代修订。将缺整柜外联写入有效缺项，不依赖总数量。 [OOB 检查](../../../services/api/internal/kickoff/planning/network.go#L125) · [汇总逻辑](../../../services/api/internal/kickoff/planning/summary.go#L11) · [型号选择](../../../apps/web/src/features/kickoff/ModelConfigurationPicker.tsx#L288) |
| OEM 整柜缺自己的参考适配 | Supermicro GB200、GB300 在 180 kW 柜位和 30% 预留下可用 126 kW，无法落位，电力拒绝正确。仅把测试场地改到 220 kW 后，未落位清零，两组仍告警 `REFERENCE_PORT_RULE_UNAVAILABLE` 和无带外上联。分别有 72／144 条待选物料；GB300 还报共享故障域。不能以 NVIDIA DGX 型号的 Rail、带宽、柜内 OOB 来代替 OEM 型号。 | 给 OEM 修订登记自己的端口归属、布线及参考适用范围。缺厂家证据时保留项目输入和报告，不移植 DGX 拓扑。测试以真实负载、机柜宽深、预留容量及端口身份通过后再认证。 [型号匹配](../../../services/api/internal/kickoff/planning/compute_recipe.go#L27) |
| 纯 CPU／存储／管理项目无法保存 | 新项目 CPU＋带内交换机＋OOB，空 GPU 类型和旧客户端随附 `b300` 均为 HTTP 400。前后端从设备组清掉 GPU 类别，保存仍要求至少一种 GPU。混合用例可生成 CPU 网络；固定基础型 H3C 没有可变的项目网卡登记时，两台 CPU 无带内端接，只有 OOB 缺口和最大功耗提醒。 | 当不存在 GPU 设备时允许空计算类别，由实际设备组生成 CPU、管理、存储、带外，不虚设平台。已有完整 GPU 分支继续校验。型号库只保存固定规格；具体 CPU NIC、BMC 和功耗可引用确认后的项目配置。计算 CPU 无带内口时在设备需求指出缺哪种配置。 [归一化](../../../services/api/internal/kickoff/interactive_compute.go#L6) · [保存校验](../../../services/api/internal/kickoff/interactive.go#L152) · [前端条件](../../../apps/web/src/features/kickoff/Interactive.tsx#L675) · [带内端口判断](../../../services/api/internal/kickoff/planning/network.go#L483) |
| 存储只允许整个网络组使用一个速率模板 | DDN 400G 的 4 条 GPU 侧存储成员配对成功，16 条存储设备侧 OSFP 到分拆 OSFP 有双端但无合格物料。自定义 H3C 型号没有实际选装端口，两台存储没有客户端接入。VAST 200G 有 4 条 CBox 接入，GPU 存储接入为 0，DBox 后端未规划。Dell F710 两节点正确报告最少 3 台。补足 3 台后，6 条 100G 前端仍无合格物料，GPU 客户侧仍无端接。生成同一个 `link_gbps` 同时筛主机和存储两侧，厂商后端只提示独立确认。低速带内交换机不具备给 B300 高速共网的能力，更换 SN5610 后仍有 8 条选线及部分低速 CPU 端口缺项。 | 保存独立的主机接入与存储前端速率、交换机断点和精确介质，并基于配置核算两边端口、主机至存储割容量及故障后能力。VAST CBox—DBox 和 Dell 后端按项目交付范围建立独立成员及物料清单。DDN 补可匹配的模块／分支组合。共网明确高速与 RJ45 接入各由哪些设备承担，实测按规划 Bond 的真实成员核对。 [统一速率配对](../../../services/api/internal/kickoff/planning/network.go#L448) · [后端与容量核查](../../../services/api/internal/kickoff/planning/site.go#L299) · [Dell F710 最低规模与端口](https://www.dell.com/en-us/infohub/articles/powerscale-all-flash-f210-f710-f910) · [Dell SuperPOD 前后端](https://www.dell.com/en-us/infohub/articles/dell-powerscale-storage-reference-architecture-for-nvidia-dgx-superpod) · [NVIDIA 已认证存储](https://docs.nvidia.com/certification-technology/certified-storage/systems-list) |
| 65 台跨 SU 把对端规模当成网络超售 | 65 台拆成 64＋1 台，2,241 条双端，A/B 均可达。SU1 每面接入和 Leaf 上联均为 204.8 Tb/s，只有 1 台的 SU2 每面接收上界 3.2 Tb/s。当前用本地 204.8 除以包含对端承载限制的 3.2，报 64:1。这个数是该流量方向的上界口径，无法定位网络链路超售，也无法证明面向计划满配规模时的骨干满足目标。 | 拆分物理网络割集容量、实际对端可承载量和约定流量目标。按同一规划规模输出实配与目标，对不足分别指明对端节点数、Leaf/Spine/Core 或故障域。 [容量核算](../../../services/api/internal/kickoff/planning/compute_units.go#L270) |
| Fabric 差额误把 IB 角色判成 Ethernet 路由目标 | H100 固定快照有 286 条端接，12 台 QM9700 Leaf／Spine 被要求填 Loopback。缺项 SQL 以设备角色判定，只排除 OOB。Fabric 的实施规划范围已有 IB 不走该路由配置的逻辑，两处口径不同。管理地址属交接后的合法录入项；IB 的实施还需核实 UFM、适用 NOS 和运行适配，Cumulus NVUE 能力不能用来认证 QM9700。 | 缺项计算按固定平面技术与设备角色判定实际配置目标，复用同一口径。复验同一混合项目只给适用 Ethernet 路由设备报 Loopback，QM9700 走 IB 对应检查。 [CMDB 缺项 SQL](../../../services/api/internal/cmdb/fabric_gap_counts.go#L84) · [Fabric 路由范围](../../../services/api/internal/fabric/planning_network_scope.go#L751) |
| Fabric 差额只能证明固定快照存在物理成员 | 报表检查型号、端口、用途、登记双端、管理地址和 Loopback。已有一条 1G OOB 线会被计作设备有连接。报表看不到预期 Leaf–Spine、整柜 ToR 上联、存储客户端是否被生成。GB300 固定快照即使高度、组件型号不全仍能展示交接入口。 | 继续保留地址在 Fabric 录入。进入交接前，把当前已确认方案保存的逐组关键缺项带到同一页面，按计算、存储、带内、带外区分角色和预期端接。已明确不在本期范围的内容单独说明。复验只接 BMC 的 Leaf 不会被当作已完成计算布线。 [固定端接计数](../../../services/api/internal/cmdb/fabric_gap_counts.go#L45) · [交接按钮条件](../../../apps/web/src/features/kickoff/FabricPreparation.tsx#L237) |

工程输入已承接型号、网络组、角色、计算架构、A/B 故障域、存活线速、跨 SU 目标、存储模式、用途、Bond、线缆方式、OOB 汇聚与外联。缺少明确设备或上游对端时，应展示对应平面选择未完成，并保留实际已选设备与已生成端接。管理 IP、适用的 Loopback、BGP ASN／邻居、生产 VLAN／VRF、QoS／PFC／ECN、现场端口名与实际链路线速按 Fabric 实施确定。Kickoff 负责被确认的网络目的、范围、型号修订、端口、预期连接及可追溯的设计约束。内部 NVLink 厂内连接、电源实接和实际 GPU UUID 沿实物证据补充。未实施的样例不能证明真实链路性能、设备适配或万卡 SLO。



## 场景索引

下表计数依次为双端、待选线缆、生成摘要报告的未连端点和未落位设备。整柜上联缺配置不计入现有未连端点摘要。只有完成入库和固定版本差额计算的项目标为「差额计算」。计划和任务可用项目 ID 在「交互式工程开局」打开。

| 场景 | 项目 ID | 生成 ID | 端接 / 选线 / 未连 / 未落位 | 实测终点 |
| --- | --- | --- | --- | --- |
| `b200` | `2988102b-2f6d-4ba8-b345-79170b73ac9f` | `01a21c1c-ea0e-74bd-858e-e0ad737cbad6` | 286 / 0 / 0 / 0 | 差额计算 |
| `b300-64` | `9e0b954a-d2b5-47ef-acec-6fb65f5f4ddc` | `01a21c1f-57e6-705b-859e-840405c0350d` | 2160 / 0 / 0 / 0 | 仅生成 |
| `b300-65` | `07e7e7b6-e2ec-452d-a1a8-381897d8cae0` | `01a21c28-24c4-79b4-8639-3162eb385e03` | 2241 / 0 / 0 / 0 | 仅生成 |
| `b300-ai` | `dac1a23e-9c49-4c79-9559-31b095f303e2` | `01a21c1e-3a02-79ef-847e-2a7506d8d257` | 144 / 0 / 0 / 0 | 仅生成 |
| `b300-ddn-bond` | `545f86fb-156e-43ed-bf76-0db1581c9248` | `01a21c23-920d-76ba-987e-042bc68473a4` | 112 / 16 / 4 / 0 | 仅生成 |
| `b300-ethernet` | `ee45a049-2d7d-4013-8f2d-5ec7fbb034c9` | `01a21c20-a94a-7359-89ea-f06f2949eb29` | 144 / 0 / 0 / 0 | 差额计算 |
| `b300-override` | `43d8bb12-9dc0-4222-bbf5-eb96c10b62f0` | `01a21c20-b711-78bb-9f02-111c49d34480` | 144 / 0 / 0 / 0 | 仅生成 |
| `b300` | `5aac5fd8-3c5a-4eba-8951-839c28d1eb54` | `01a21c1c-f7fd-7ae7-b21b-1f5512833b84` | 140 / 0 / 0 / 0 | 差额计算 |
| `b300-ui-manual` | `b9f4aeba-fd2f-416d-9aec-532a18f2e7d4` | `01a21c20-81fe-7084-a865-2a3beb1a189f` | 144 / 0 / 0 / 0 | 仅生成 |
| `cpu-and-oob-h3c` | `abfe9f31-ce16-49b1-ba2d-3469880c39e4` | `01a21c22-056b-70a9-bfba-0b2586422880` | 82 / 0 / 2 / 0 | 仅生成 |
| `cpu-no-gpu` | `cf2300b8-bcd5-4320-8242-cbb82a33c3b1` | `—` | 草稿保存 HTTP 400 | 未保存 |
| `cpu` | `706171d3-7e6d-44c8-9f85-0ddd920a744b` | `—` | 草稿保存 HTTP 400 | 未保存 |
| `gb200-legacy` | `eab031c1-caa8-4e3d-ae1c-029d60ddad9e` | `01a21c1f-1dba-7c62-9b2e-df836aa0cd94` | 56 / 0 / 0 / 0 | 仅生成 |
| `gb200-sized` | `ae74e61d-0b49-40ab-aec2-eb091e0f2506` | `01a21c1e-200c-73c8-9db3-6e56807c3580` | 704 / 72 / 0 / 0 | 仅生成 |
| `gb200` | `fe8507ff-8e62-4f1e-9e3d-08ff3ea3c11a` | `01a21c1d-0551-709f-a917-d0c571e5b731` | 120 / 72 / 0 / 0 | 仅生成 |
| `gb200-supermicro-power` | `3bae515f-d2d9-4087-92cc-08df2c415da8` | `01a21c24-a6e0-7914-86ca-26ec183c7d57` | 200 / 72 / 0 / 0 | 仅生成 |
| `gb200-supermicro` | `75a9d538-31ec-4e9b-a9ae-fa8fb5b631f9` | `01a21c23-6bc1-7321-85d2-c883363975ad` | 200 / 72 / 0 / 36 | 仅生成 |
| `gb300-legacy` | `41502553-265c-41d1-b4e1-7448c75fb225` | `01a21c1f-2cd3-7897-b69d-47c13331b777` | 32 / 0 / 0 / 0 | 仅生成 |
| `gb300` | `6c9827f7-600c-4b4d-820c-186aaac7fd5b` | `01a21c1d-1137-79f6-b458-51edf19781d0` | 324 / 0 / 0 / 0 | 差额计算 |
| `gb300-supermicro-power` | `d75bea94-93e1-4912-9a1b-31ccbacb726b` | `01a21c24-bd4d-7132-bd05-9242ab84e97b` | 176 / 144 / 0 / 0 | 仅生成 |
| `gb300-supermicro` | `553fca9e-1310-45f1-be3f-08b7d3055cef` | `01a21c23-79ed-770f-85ae-12b29dcf9961` | 176 / 144 / 0 / 36 | 仅生成 |
| `h100` | `036e787a-46dc-48a0-be41-a4e443bc3666` | `01a21c1c-cfb6-7465-aa64-9c6fbd8fc789` | 286 / 0 / 0 / 0 | 差额计算 |
| `h100-ui-manual` | `4eee6e2b-12e8-4933-a553-2d15a4b58afa` | `01a21c20-8f97-77ca-8a74-7b86e1a17261` | 286 / 0 / 0 / 0 | 仅生成 |
| `h200` | `f2169144-137f-44e3-baee-5fe5b49e0f1f` | `01a21c1c-dd0a-7b4e-9d31-84edf434f76d` | 286 / 0 / 0 / 0 | 差额计算 |
| `mixed-converged-qualified` | `fbe4d6c6-11d4-4dc4-be4b-a4c333197156` | `01a21c1f-0f93-7baa-bcd8-d8e7f9b7e4e5` | 90 / 8 / 6 / 0 | 仅生成 |
| `mixed-converged` | `e4ddbc75-679a-4cf6-a079-bc5bbf16f414` | `01a21c1d-2cf5-760c-a352-a4ca50a7cb85` | 84 / 0 / 8 / 0 | 仅生成 |
| `mixed-ddn` | `10ba7dcd-bfac-422c-ba75-318ef8ae1882` | `01a21c1d-1f35-73ed-b115-0f325432acfb` | 108 / 16 / 4 / 0 | 仅生成 |
| `mixed-dell-3` | `4a19b5c4-9b67-4c8e-a73b-5778f65b554b` | `01a21c24-d5e0-7bd9-8408-79d34c4cc947` | 96 / 6 / 11 / 0 | 仅生成 |
| `mixed-dell` | `939629f4-0325-4723-a89e-210081dfd1e9` | `01a21c1f-017e-76f0-8a65-188a95a5e8fb` | 90 / 4 / 10 / 0 | 仅生成 |
| `mixed-dual-tech` | `d0a879d2-5b10-432a-9c11-32217a898a81` | `01a21c1f-3ad1-7582-9501-779e733172fa` | 820 / 18 / 6 / 0 | 仅生成 |
| `mixed-global-roce` | `c28b340b-a1e6-43bf-86b8-eca90da666f5` | `01a21c21-f7aa-70c8-951a-1e70b21da7ad` | 生成失败，`ENGINEERING_TECHNOLOGY_NOT_APPLICABLE` | 生成失败 |
| `mixed-h3c` | `945197ae-60a4-49d3-926c-db76c1a107c4` | `01a21c1d-392d-7874-b581-622093e4bd70` | 94 / 8 / 4 / 0 | 仅生成 |
| `mixed-vast` | `bbd0baf4-7ef9-4d10-ab56-6adea3073d7a` | `01a21c1e-f18c-706d-8434-aad15f96eafc` | 90 / 4 / 8 / 0 | 仅生成 |

## 固定 Planning Revision 对账

逐项核对生成与确认清单、型号绑定、资产、端口、接口、落位、连接两端、线缆长度与目录修订、计划事实层、计算组和设施字段。差异数指传递过程中新增的差异。已缺失的生成字段与不合格的工程方案仍在上述清单中。

| 场景 | 固定 Planning Revision | 确认项 / 双端 | 对账差异 | Fabric 缺项 |
| --- | --- | ---: | ---: | --- |
| `b200` | `e6e74bd8-a81e-4eba-a561-b593721597ce` | 1482 / 286 | 0 | 管理地址 14、Loopback 12 |
| `b300-ethernet` | `5db6fa90-586a-424e-a60c-314a2873327d` | 776 / 144 | 0 | 管理地址 14、Loopback 12 |
| `b300` | `8ed97083-5e6f-4f38-9cbb-30f7260a43ed` | 748 / 140 | 0 | 管理地址 10、Loopback 8 |
| `gb300` | `48b36e0f-df78-49c3-9e1d-4b4afe15144e` | 1776 / 324 | 0 | 管理地址 32、Loopback 24、型号修订 2 |
| `h100` | `d751b265-04aa-4768-87c0-724792eda7a7` | 1482 / 286 | 0 | 管理地址 14、Loopback 12 |
| `h200` | `a6c6335e-41da-4ba7-a2be-9ac32fe5d773` | 1482 / 286 | 0 | 管理地址 14、Loopback 12 |
