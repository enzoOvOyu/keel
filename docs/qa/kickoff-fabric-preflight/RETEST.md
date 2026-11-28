# 交互式工程开局与 Fabric 交接复测

两个测试批次的完整项目清单、生成数据和固定版本对账见 [82 个项目全量对账](PROJECT-AUDIT.md)。

2026-11-27 在本地运行环境通过正式接口执行。各场景使用独立 QA 项目、已发布型号以及合成机房和供电输入。原始问题与样例来源见 [整改前记录](README.md)。

## 固定规划对账

对账以工程输入生成的均衡方案为起点，核对确认项、型号修订、稳定 ID、端接两端、线速、用途、Plane、Rail、目录线缆长度和规划事实层。CMDB 从各自固定 Revision 分页读回。

| 场景 | 项目 ID | 固定 Planning Revision | 确认项 / 双端 / 读回差异 |
| --- | --- | --- | ---: |
| B300 RoCE 双平面 | `6ddbd948-887e-4c9e-9ad4-3903d42cd41d` | `b19cfd23-94c7-4596-9969-61b6183966dd` | 748 / 140 / 0 |
| 同输入显式选择普通 Ethernet | `a7932ff3-e613-40be-99f5-c9567fd54cf1` | `4e0c7cd9-e92d-4267-81db-e15c25761c55` | 748 / 140 / 0 |
| H100 InfiniBand | `d8fc2def-7178-42ed-a245-601dcf928083` | `d71d412f-a286-4e20-a127-fb89697c92f2` | 1,482 / 286 / 0 |
| CPU、带内与 OOB | `2848b629-0f41-489d-96f9-4df99ded7910` | `c219bb99-098a-44e1-b151-be6250f20863` | 70 / 8 / 0 |
| DGX GB300 48U 装配及端接 | `381ff971-9f1b-4b34-a22a-ce403b475d99` | `4273eaea-bf87-4ef4-b5bf-760d34111aaf` | 1,813 / 324 / 0 |
| Dell F710 独立存储 | `2c7cde92-1552-46db-bd88-720d38a291c9` | `eb495f4f-d77d-400d-ac7d-8c25a4f794ef` | 614 / 108 / 0 |

- 两个 B300 版本均成功发布并被 Fabric 工作区接收。RoCE 方案每面产生对应配置候选，普通 Ethernet 的两个平面和两组 OOB 均为空。两个规划各有两台只接带外线的 Leaf，差额仍列为缺计算连接。H100 保留 14 个管理地址缺项，Ethernet Loopback 缺项为 0。
- 纯 CPU 方案只有带内和带外物理端接，4 条各自归类。H200 与 B200 均在新项目生成 286 条双端。混合方案在 `83b231e3-8eab-4783-bf96-486e7b59d934` 生成 64 条 B300 RoCE 和 272 条 H200 InfiniBand 计算端接。仅把 B300 设为普通 Ethernet 后，`ea106866-ac9d-4421-8987-e20d8861e6a0` 的 B300 64 条用途变化，H200 的 272 条完整记录逐条相同。API 预览的 H200 单链路 400G 与实际生成一致。带内、带外和存储保留独立用途。
- B300 64 台和 65 台分别生成 2,160 与 2,241 条双端，两组无待选线缆。65 台实际为 64＋1，满配侧每面本地接入及 Leaf 上联均为 204.8 Tb/s，当前另一侧实际接入为 3.2 Tb/s。两面均可达，按当前部署量核算，没有误报 64:1；规划上界与未来满配容量分开。
- 真实 AI 复测项目 `229c8f8f-5a40-4fe0-af95-8af9390bbc53` 以 `interactive-plan-v14` 成功生成 494 条双端。9 条知识引用随原提案保存，B300 保留 64 条 400G RoCE，H200 保留 272 条 400G InfiniBand。该混合样例仍有 2 条物料待定、10 个未配端点。
- DGX 48U 柜内有 18 个计算托盘、9 个 NVLink 交换托盘、8 个电源架和 2 台 ToR，使用型号发布修订的非连续 U 位，ToR 有独立型号和端口所有者。GB300 固定版本的 Topology 单柜详情返回 48U、整柜与 37 个柜内成员。Fabric 从同版接收并划分 A/B 与带外。GB200 新项目 `4e13c64d-894c-4e81-b6d4-38a0fbfd4882` 生成 710 条双端、0 条待选线缆、0 条未配端点。 [NVIDIA 48U 装配表](https://docs.nvidia.com/mission-control/docs/rack-bring-up-install/latest/config-for-provisioning/manual-addition-gb200-rack-entries.html#rack-position-reference-for-a-gb200-gb300-rack) · [目录发布记录](../../../keel-v2-master-spec/04-cmdb/catalog-seed/dgx-mission-control-48u-publication.json)

## 存储与现场输入

- DDN 400G 复测项目 `e6b5e31f-5c62-4bcb-9d64-e090599240a4` 有 4 条主机侧和 16 条存储前端端接。按新增发布的模块匹配后 0 条待选线缆，采购条目保留器件资格条件。该厂商配置还有 8 个管理或带外端点待配。
- VAST 复测项目 `b6af5274-0165-4a80-8967-7c9a14ac1abc` 有 4 条 400G 主机接入、4 条 200G CBox 前端和 12 条 200G CBox/DBox 私有后端端接。20 条仍待有证据的物料规格或组合。
- Dell 复测 4 条 400G 主机接入、6 条 100G 设备侧前端和 6 条 100G 私有后端都能从固定版本读回。Fabric 接收后分别返回两台前端与两台后端交换机。采用 Dell 推荐的 Z9264F-ON 并发布有明确长度的 QSFP28 线缆后，6 条后端均已选线，前端仍有 10 条物料待定。存储端容量上界 600 Gb/s 低于输入的合计 640 Gb/s。三台存储的管理与带外端点仍需按项目接口补齐。 [Dell SuperPOD 存储参考](https://www.dell.com/en-us/infohub/articles/dell-powerscale-storage-reference-architecture-for-nvidia-dgx-superpod) · [目录发布记录](../../../keel-v2-master-spec/04-cmdb/catalog-seed/dell-f710-backend-publication.json)
- OEM 整柜样例使用厂商自己的型号，功率可容纳时允许落位。厂商未提供确切布线、完整外部几何或 OOB 组合时，仍按计算范围返回具体缺项。旧 DGX 目录版本缺装配模板时提示重选，历史固定版本保持原目录事实。
- 设备现场地址、UFM 对端、目标端口固件与光模块的互操作、现场链路和实际吞吐以项目实施为准。本次没有执行交换机下发或真机验收。

桌面 Chromium 1440×900 已核对混合项目切换 H200／B300 网络组、400G 标签、A/B 画布及 Dell 差额读取。Go 的 Kickoff、规划器、CMDB、Fabric 测试及生成契约一致性检查已通过。

## 存储与 OEM 目录续修

- 新版规划按不同存储接入速率的实际端口需求分配交换机拆分。分支总成按每分支速率及两端连接器选型，不能仅按 800G 汇总速率互换 2×400G 和 4×200G。同一个物理笼口只有一个采购总成，未接设备的分支保留为空。
- Dell 新项目 `f29da090-bd49-4b7b-b0cd-362cf5260e59` 使用 4 台 F710 和厂商后端交换机。固定 Revision `45db0495-c7ea-4959-b1ca-2e8323ef130f` 的 676 个确认项、120 条双端读回差异为 0。管理口与 iDRAC 各 4 条，4 条 400G 主机线和 8 条 100G 后端已选到物料，前端仍有 8 条 QSFP28 到 OSFP 的 100G 组合待确认。这 8 条的路径上界为 5.13–5.36 m，Dell 的 5 m 100G 降速示例针对 SN2201 对端，不能当作 F710 的合格物料。实配 800G 存储侧接入覆盖用例 640G 同时需求，实际吞吐待实测。Fabric 已接收同版并区分存储前端、私有后端和带外范围。 [Dell F710 端口](https://www.dell.com/en-us/infohub/articles/high-performance-storage-reference-design-for-nvidia-cloud-partners-with-hgx-h200-b200-and-b300-gpus) · [Dell SN5600/SN5610 光电互连表 44–45](https://www.dell.com/en-us/infohub/articles/nvidia-spectrum-with-dell-sonic-cables-and-optics-for-the-ai-ethernet-fabric)
- VAST 保持两组对照的设备和端接均为 108 条。原路径 `3c92099a-9bf5-4fb3-a8e6-06e4b1c67db3` 的 4 条 400G 主机线已有候选，16 条 200G 因单个总成内至少一支超过已发布 ACC 的 5 米规格保留待选。紧凑路径 `c41f6ce3-cd87-4928-8b3d-a5020a4e2add` 的测试输入预留 0.5 m 服务余量，16 条 200G 由 5 套 5 米总成承载。固定 Revision `75c4257f-e6d6-4cde-819b-8cd62925f842` 的 608 个确认项、108 条双端读回差异为 0，Fabric 已接收同版并分别返回存储前端与私有后端。项目仍需核实精确硬件与固件，以及 VAST 可选管理网卡和既定 B2B IPMI 的部署方式。 [NVIDIA LinkX 物料表](https://docs.nvidia.com/400gbps-100g-pam4-transceivers-and-fiber-parts-list.pdf) · [VAST 安装指南](https://docs.vastdata.com/docs-5-5/docs/software-installation-guide)
- DDN 回归 112 条双端，端接物料待选为 0。AI400X3 的确切 BMC 与管理配置仍待订单或设备手册确认。
- Supermicro GB200 和 GB300 各以精确 48U 型号复测落位和端接。两组柜体均为 600 × 1,068 × 2,236 mm，分别沿各自的精确型号修订保存规划柜高。GB200 固定 Revision `0c1a591b-461c-4ca6-ae77-4927a22808ed` 的 1,210 个确认项、200 条双端读回差异为 0，Topology 的机柜查询读回 48U、规划宽度 0.6 m、深度 1.068 m 和真实规划坐标。两组 OEM 内部托盘坐标及带外上联仍需产品交付图；GB300 固定 Revision `ff5bdf14-ff14-4154-8bca-9e15a232a859` 的 1,032 个确认项、176 条双端读回差异为 0，Topology 同样返回 48U。144 条原生 800G 端接待选，含托盘至 Leaf 的 72 条和 Leaf 至 Spine 的 72 条。测试输入中的一个机柜故障域被 A/B 共用，生成器已报告。 [GB200 整柜规范](https://www.supermicro.com/en/products/rack/srs-gb200-nvl72) · [GB300 整柜规范](https://www.supermicro.com/en/products/rack/srs-gb300-nvl72) · [目录发布记录](../../../keel-v2-master-spec/04-cmdb/catalog-seed/storage-and-oem-followup-publication.json)

## 原生 800GbE 光纤续修

- Supermicro GB300 M1 发布四个计算托盘 OSFP 父端口的平顶要求。规划器 `planning-2026-11-27.12` 展开托盘时沿父模板取得要求，使用两端壳型与当前端口模式配对。测试项目 `b335af2e-d4b7-4b82-be46-89a3590081c8` 在保留 A/B 和 176 条双端的前提下，72 条 Leaf–Spine 线已匹配原生 800GbE EDR8 组合，10 米与 15 米各 36 条，软件条件仍随规划记录。72 条原生 800GbE 托盘上联保留待选，已排除只合适交换机的鳍片顶模块。每交换机组每柜至多两台时，实配 A/B 交换机机柜故障域互不重叠。固定 Revision `5a422d2a-cc84-4a95-8491-0432403049dc` 对账 1,032 个确认项、176 条双端，两端光模块型号修订、线缆型号、长度、连接端点、平面和事实层读回差异为 0。Fabric 同一版本返回 A、B 两个计算范围，Topology 同版返回 48U。 [NVIDIA 散热规格](https://www.nvidia.com/en-us/networking/interconnect/) · [Supermicro 托盘规格](https://www.supermicro.com/manuals/brochure/brochure_NVIDIA-Blackwell-Solutions.pdf) · [Dell 光学组合表 27–30](https://www.dell.com/en-us/infohub/articles/nvidia-spectrum-with-dell-sonic-cables-and-optics-for-the-ai-ethernet-fabric) · [Corning 产品表](https://www.corning.com/catalog/coc/documents/selection-guides/LAN-2495-AEN.pdf) · [目录发布记录](../../../keel-v2-master-spec/04-cmdb/catalog-seed/native-800gbe-optical-publication.json)
- Dell 官方 100GbE 前端参考明确给出 `MMS4X00-NS`、5 m `EFALU-PA2S1Q-005M` 分路光纤和 F710 端 `MMS1V70-CM`。该组合仍短于现有测试路径上界，且需要表达分路光纤及两侧光模块，不能以一根 ACC 作为同等工程事实。 [Dell PowerScale SuperPOD 参考表 4](https://www.dell.com/en-us/infohub/articles/dell-powerscale-storage-reference-architecture-for-nvidia-dgx-superpod)
- VAST 保持 1 m 服务余量，在测试项目 `ca7baf8a-f4f2-4fad-bc2d-8e44aa24fd66` 将存储限制在同一排、每类设备每柜至多一台。仍有 14 条 200G 端接所在总成超出 5 m，跨柜路径上界最高约 8.16 m。TE 公布了 10 m AOC 规格，但该资料未确认此项目的 SN5610 壳型及端点固件兼容。 [TE 光互连目录](https://www.te.com/content/dam/te-com/documents/consumer-devices/global/ddn-optical-transceivers-guide-en.pdf)

## 无源分路光纤续修

- 规划器 `planning-2026-11-27.13` 可用厂商确认的两端光模块与分路光纤，按在用 MPO 出口独立选择标准长度，使用出口共享键保留端接。MFP7E40 的 3、5、7、10 米已发布，适用光模块精确到型号修订，配置仍保留设备及固件适用条件。 [NVIDIA 分路光纤](https://networking-docs.nvidia.com/mfp7e40nxxxpub/application) · [NVIDIA 200G 分路组合](https://networking-docs.nvidia.com/mms4x00ns400/overview) · [目录发布记录](../../../keel-v2-master-spec/04-cmdb/catalog-seed/passive-optical-splitter-publication.json)
- VAST 同排布置项目 `74ecb65c-c554-489a-9e54-cceb4d94a389` 保留 1 米服务余量，原 14 条待选端接使用 7 条分路光纤，其中 7 米 2 条、10 米 5 条。固定 Revision `184663bc-a7e4-4aaa-81bd-68a5043235d9` 读回 608 个确认项和 108 条端接，差异为 0。总成与两个型号光模块均已进入版本成员，Fabric 同版读回存储前端和私有后端。
- VAST 原布局项目 `e8745357-c830-430f-877f-46720f81295f` 保留原布局及 1 米余量，原 16 条待选端接使用 8 条分路光纤，其中 5 米 2 条、7 米 6 条。固定 Revision `a3fb7c5a-e07b-4efd-a577-1c69523cd2f7` 对账 608 个确认项、108 条端接，差异为 0，Fabric 同版分开读取存储前端和私有后端。两个项目的 108 条端接均已匹配规划物料，现场光学资格与可选管理网卡仍需核实。
- Dell 100GbE 仍缺覆盖 5.13–5.36 米路径且具有明确源端 100G 逻辑通道到物理光口映射的分路物料。Dell 文档给出的 5 米前端组件保留原适用范围。GB300 M1 的 72 条原生 800G 托盘上联仍待准确的端点模式和配对证据。 [Dell 前端参考](https://www.dell.com/en-us/infohub/articles/dell-powerscale-storage-reference-architecture-for-nvidia-dgx-superpod) · [NVIDIA GB300 双平面](https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/network-logical-architecture.html)

## 多场景逐设备交接复核

复用本轮隔离项目，保持历史固定版本，用 Fabric 正式 API 逐网络范围生成并审查基线、端口、路由与 RoCE 候选。本轮复测覆盖 15 个项目、71 个网络范围。逐范围核对固定 Revision、目标 CI、端口归属和配置域，未发现不一致。该结果覆盖规划交接和配置目标审查。生成实际命令还需要相应的设备适配器、参数和操作权限。

| 场景 | 项目 ID | 固定 Planning Revision | 确认项 / 双端 / 读回差异 |
| --- | --- | --- | ---: |
| H200 InfiniBand | `cc4553d2-1f53-4cf5-8c71-5945301e5f88` | `35a626b2-b09b-47e9-938c-599fce4536bc` | 1,482 / 286 / 0 |
| B200 InfiniBand | `9abfbe7b-c077-4320-9a4e-9f443efb8ff3` | `7e71f0a1-442b-4f91-a9e8-9648683efdee` | 1,482 / 286 / 0 |
| B300 与 H200 混合 AI 提案重放 | `229c8f8f-5a40-4fe0-af95-8af9390bbc53` | `d1da25b5-3e55-4cd3-8aca-16159dd14f4c` | 2,786 / 494 / 0 |
| B300 与 H200 混合，使用新版 H200 型号 | `83b231e3-8eab-4783-bf96-486e7b59d934` | `09299648-ffa4-4b5a-b005-bd7f0f2ea3eb` | 2,786 / 494 / 0 |
| DDN 与 B300 | `920659e3-3f09-4bc4-a05a-ac4707b071ed` | `bdeae884-8f2a-4d9d-bbec-b2ee8bf366b7` | 636 / 112 / 0 |
| DGX GB200 48U | `4e13c64d-894c-4e81-b6d4-38a0fbfd4882` | `0610a734-e2ec-474b-b6fa-c0e86c09daf0` | 3,803 / 710 / 0 |

- B300 RoCE 与普通 Ethernet 均可按 A/B 和带外生成审查；普通 Ethernet 和 OOB 没有 RoCE。只有带外连接的余量 Leaf 原来由于计算角色被当成路由目标，修复后普通计算交换机必须在对应范围有固定 Ethernet 计算端接才采用默认路由。Kickoff 的 Loopback 差额采用同一原则。复测固定快照中 2 台仅有带外端接的 Leaf 路由目标从 2 台降为 0，Loopback 缺项由 8 台降为 6，仍保留 2 台缺计算连接。
- 纯 CPU 固定版本现已完成 Fabric 工作区接收。带内与 OOB 分别返回基线及端口候选，路由与 RoCE 为 0。首次 B300 配置工件尝试已保存计划，项目默认 DL 对 `fabric.configure` 返回 403。此验证未执行设备命令。
- H100、H200、B200 的 IB 范围可读回真实端口及独立带外配置，QM9700 对应 12 台交换机仍缺已发布基线和端口方案。Dell 私有后端 Z9264F-ON 同样缺配套设备适配方案。实现目标需由各自 NOS/UFM 能力支撑。
- 混合 AI 项目重新调用模型遇到 `AI_UNAVAILABLE`，随后用项目内已保存提案重放并交接。两条 H200 存储端接存在但原型号缺连接器，已按 NVIDIA 规格向 H100、H200 的同一配置发布四个 QSFP112 存储／带内端口及平顶散热要求。混合项目 `83b231e3-8eab-4783-bf96-486e7b59d934` 重生成 494 条双端，物料待选从 2 降为 0，模型未登记的管理或带外端口仍独立提示。 [NVIDIA 网络规格](https://docs.nvidia.com/dgx/dgxh100-user-guide/introduction-to-dgxh100.html#compute-and-storage-networking) · [目录发布](../../../keel-v2-master-spec/04-cmdb/catalog-seed/dgx-h100-h200-storage-port-publication.json)

- DGX GB200／GB300 型号的 48U 与内部装配位置已有厂商资料，所选版本的整柜外形宽深仍未登记。固定版本保留已知高度和托盘位置，外形尺寸继续要求准确的柜体图纸。Supermicro M1 已登记厂商外形尺寸。 [NVIDIA 48U 装配表](https://docs.nvidia.com/mission-control/docs/rack-bring-up-install/latest/config-for-provisioning/manual-addition-gb200-rack-entries.html#rack-position-reference-for-a-gb200-gb300-rack)

- `planning-2026-11-27.14` 在 DDN／B300 草稿中已走真实 API 核对缺省值。有效输入含代入的 RoCE、双平面、精确参考、每主机故障后 3,200 Gb/s、独立 A/B 故障域、1:1 跨 SU 目标，以及存储 320 Gb/s 和两个成员。显式用户值优先。

## 生成器最终复查（.14）

通过正式工程输入预览和生成接口，复用 13 个隔离项目的已保存输入重跑 `planning-2026-11-27.14`，保留原有固定快照。下表条数取均衡方案，13 个场景均无未落位。已有固定版本可对应上文；64/65 台此次仅核验生成结果。用户确认及新版固定发布仍分别作为验收步骤。

| 场景 | 双端 | 待选线缆 | 待配端点 | 工程结论 |
| --- | ---: | ---: | ---: | --- |
| B300 64 台／65 台 | 2,160／2,241 | 0／0 | 0／0 | RoCE A/B，每节点每面 3,200 Gb/s，跨 SU 目标 1:1。65 台保留 64+1 分组。 |
| H100／H200／B200 | 各 286 | 0 | 0 | 各采用本型号的 IB Rail 参考及 1:1 目标。未规划 UFM 管理连接。 |
| DGX GB200 NVL72 | 710 | 0 | 0 | 48U 装配和 IB Rail 规划生成，柜体宽深仍待型号依据。 |
| DGX GB300 NVL72 | 324 | 0 | 0 | 48U 装配和 RoCE A/B 规划生成，每计算托盘每面默认 1,600 Gb/s，柜体宽深仍待型号依据。 |
| Supermicro GB200 NVL72 | 200 | 0 | 1 | 48U 柜体落位。计算网有端接，但有效计算约束未返回，整柜无已登记 OOB 外联端口。 |
| Supermicro GB300 NVL72 | 176 | 72 | 1 | 有效约束只返回项目给定的 RoCE/A/B，缺 OEM 逐口依据；托盘线缆和整柜 OOB 外联仍未闭环。 |
| 纯 CPU | 8 | 0 | 0 | 仅带内和 OOB，各 4 条。 |
| DDN／VAST／Dell 独立存储 | 112／108／120 | 0／0／8 | 8／8／0 | 三组分别保留独立存储意图。DDN/VAST 仍有管理/带外端点缺失，Dell 仍缺 8 条前端物料。 |

待修结论与范围：

- OEM GB200 的计算端接已生成，但 `ApplyReferenceRequirements` 遇到没有精确参考匹配的组就跳过输出有效计算约束。应把已确定的技术和模式随组返回，来源标识为实际项目输入或生成规则。精确参考和需依赖厂商资料的 SU、Rail、端口模板单独补齐。OEM GB300 同样需要对应型号的托盘模式、带外口及完整装配依据。
- H100/H200/B200 的 UFM 缺项由生成器报告，当前样例没有指定实际管理节点和端口。应在工程输入与端接生成之间补实这一条链，沿同一 Planning Revision 交接真实的规划节点和端口。
- DDN、VAST 应根据选定配置补齐管理和带外端口。Dell F710 应采用覆盖实际路径且有配对证据的组合，或经用户确认调整路径后重算。采购物料待定的链路不能计作已能实施。
- 2,000 卡既有混合项目 `da2ffb9d-f928-439e-a0fe-c97eac4bac3a` 的固定 Revision `abc289d3-6839-4ca0-a34f-d08ffd201939` 有 37,990 个确认项、7,228 条双端，既有固定读回差异为 0。本轮 .14 逐场景重算未覆盖该规模的重新入库或 Fabric 交接。

### 生成器 .15 交接

- 修复基于型号端口布线却丢失有效网络参数的问题。Supermicro GB200 返回 InfiniBand 与 `ib-rail-leaf-spine`，Supermicro GB300 返回 RoCE 与 `ethernet-dual-plane`。没有精确厂商参考时仍保留真实采用的设置，参考专属约束维持缺项。混合 B300/H200 复测分别保留 RoCE A/B 和 IB Rail。
- 新隔离项目 `a6569e3b-bb24-4530-927b-e587701deb0a` 用同一 OEM GB200 工程输入确认入库。固定 Planning Revision `09419732-2637-4486-b900-6e4dd168510b` 逐项读回 1,210 个确认项，包括 144 条 IB 计算端接和 56 条 OOB 端接，差异为 0。Fabric 发布 `16ccbaa7-1899-4b11-988d-15e935b2992e` 读取同版并审查全部 4 个返回范围。该项目输入手动指定了 32 台 Leaf、24 台 Spine 和 3 台 OOB，准备报告保留 51 台无端接设备为待确认备件，另有管理地址和整柜带外端口缺项。测试未替用户确认备件用途。
- OEM GB300 的 72 条托盘上联仍缺确切托盘端模块与对端交换机的组合。厂商可验证 800G 托盘能力，ConnectX-8 固件表列出若干 RHS 模块，其连接器和对端组合仍须按具体料号验证。[Supermicro 系统规格](https://www.supermicro.com/en/products/rack/srs-gb300-nvl72) · [NVIDIA ConnectX-8 物料兼容表](https://networking-docs.nvidia.com/connectx8fwrn/40481000/validated-and-supported-cables-and-switches)

### 生成器 .16 的 UFM 管理端接

- 设备需求新增「InfiniBand 管理（UFM）」用途。工程输入复用设备组和型号修订字段，规划从该型号的真实 IB 端口分配到同组不同 Leaf 的剩余端口，带外路径独立。设备需求既可选已发布的 MUA960B，也可选已登记兼容端口的其他型号。MUA960B 的规划规格包含 1U、最大 689 W、两个 NDR OSFP 以及独立的主机管理和 BMC 端口。[NVIDIA 硬件手册](https://docs.nvidia.com/nvidia-ufm-enterprise-appliance-gen-3-0-ndr-hardware-user-manual.pdf) · [目录发布](../../../keel-v2-master-spec/04-cmdb/catalog-seed/ufm-enterprise-publication.json)
- H100 新项目 `f8281cbf-dd71-42bf-80bd-81b5cae3b266` 的固定 Revision `0296ad56-8d35-453c-96c2-5b436920268e` 对账 1,526 个确认项和 294 条双端，逐项差异为 0。新增 4 条 NDR 和 4 条带外均有目录线缆，Fabric 同版接收，准备回执不再报告 UFM 缺项。该项目初次采用仅登记端口的型号版本。
- B200 项目 `24446627-e359-4c11-90e2-7ead4cf708d0` 使用含 689 W 最大功率的正式修订。固定 Revision `444bdddf-b9d5-420e-9779-be66fcca39da` 对账 1,526 个确认项和 294 条双端，差异为 0；待选和待配均为 0。Fabric 读回同版并完成两个范围审查。Chromium 1440×900 已核对 UFM 用途正确回显。
- H200 新项目 `8166c370-360b-49d4-ba7d-2bd8238e8ea7` 使用带最大功耗的型号修订 `7d320868-8c85-47f2-ac7d-b57863d69a09`。固定 Revision `b2c1d403-329b-4340-a62d-550553c5605a` 对账 1,526 个确认项和 294 条双端，差异为 0。Fabric 工作区读回同版并完成计算和带外范围审查。UFM 端接、物料及功耗无缺项。

## 仅验收方案生成（2026-11-28）

使用已有项目，止于 Kickoff 集中检查。本轮未确认入库、未发布场景、未触发 Fabric。交接历史不计入本轮结论。

| 方案 | 生成任务 | 整体双端 / 待选 / 待配 / 未落位 | 工程核对 |
| --- | --- | ---: | --- |
| B300 + DDN AI400X3，4 台存储 | `01a21fb8-804a-7b40-b88e-b6de96d75aa4` | 128 / 0 / 0 / 0 | 每台数据端口 1/3 同一交换机笼口，2/4 进另一台，各 400 Gb/s。两边控制器各有 1GbE 管理口 M 和 BMC 口 B，四条均进入带外。 |
| B300 + VAST，2 台 Gen6 CBox、2 台 Ceres V2 DBox | `01a21fb8-8e66-7946-97b1-b204fe5e9ead` | 114 / 0 / 0 / 0 | CBox 选用 i350 变体，管理与 BMC 各走独立端口。DBox 的管理/IPMI 共口只生成一条带外端接。前端与私有后端分别保留。 |
| Supermicro GB200 NVL72 | `01a21fd4-c305-77e7-81c5-21ae32c061fa` | 200 / 0 / 1 / 0 | 整柜带外出口缺具体型号端口。 |
| Supermicro GB300 NVL72 | `01a21fd4-c317-7a08-b250-e8257f902016` | 176 / 72 / 1 / 0 | 整柜带外出口缺具体型号端口；72 条原生 800GbE 托盘链路待选。 |
| Dell F710 | `01a21fd4-7fcc-7a6b-8cf9-8ea300fa339e` | 120 / 0 / 0 / 0 | 8 条 100GbE 前端链路分配到两个 10 m 分路总成。另有 4 条 400GbE 存储主机链路，无端口冲突。4 台 F710 每台按 887 W 核算。 |

DDN 的原厂短距分路和当前走线的有条件光学方案分别记录。当前方案采用同笼口两个光出口，均分配到目录规格；所选光学组合仍需按具体设备、固件互操作核验。设施和部分型号的功耗核查仍有独立缺项。 [DDN 官方参考，§3.2.2](https://ddn.co.jp/wp/wp-content/uploads/2025/08/DDN-A3I-AI400X3-NVIDIA-GB200-NCP-Reference-Architecture-ja.pdf) · [Ceres V2 端口](https://docs.vastdata.com/reference/docs/ceres-dbox-port-information-ethernet)


- Dell 的 8 条前端链路估算上界为 5.13–5.36 m。两个 HPE R4D64A 10 m 总成分别落在各自交换机的 8×100G 奇数笼口，每个总成承载四条链路。相邻禁用笼口留空，400G 使用其他笼口。按 35 °C、200–240 V 对应的厂家整机最大值核算 F710。该分路作为条件物料，采购需确认光纤端面、极性及所选 NOS 互操作。测试项目的通用 CPU 设备功耗和站点设施容量仍待确认。[实际发布](../../../keel-v2-master-spec/04-cmdb/catalog-seed/dell-f710-long-fanout-publication.json)
- Supermicro 两个原方案的外部带外交换机已选。整柜公开资料只确认 1G/10G 管理能力，没有给出这两个测试配置的柜内交换机料号、上联口和对端。Cisco 公开的可选 GB300 配置有单独的 OOB 设备，不能归入当前整柜版本。[Supermicro GB200](https://www.supermicro.com/en/products/rack/srs-gb200-nvl72) · [Supermicro GB300](https://www.supermicro.com/datasheet/datasheet_SuperCluster_GB300_NVL72.pdf) · [Cisco 可选整柜配置](https://www.cisco.com/site/us/en/solutions/global-partners/supermicro/nvidia-gb300-nvl72-ds.html)
- GB300 的 72 条原生 800GbE 托盘至 SN5610 端接已形成，走线上界 4.25–5.95 m。需提供与托盘 RHS、SN5610 笼口及端口模式匹配的精确 AOC 长度料号，或两端光模块和光纤组合。Cisco 的已验证双 MPO-12 组合绑定 Cisco 参考配置，和当前 SN5610 的单 MPO-16 物料规格不同。[NVIDIA ConnectX-8 验证列表](https://networking-docs.nvidia.com/connectx8fwrn/40.51.1002/validated-and-supported-cables-and-switches) · [Cisco GB300 参考](https://www.cisco.com/c/en/us/products/collateral/data-center-networking/n9000-gb300-nvl72-cra.html) · [SN5610 光学配置](https://infohub.delltechnologies.com/en-us/l/nvidia-spectrum-with-dell-sonic-cables-and-optics-for-the-ai-ethernet-fabric/800-gbe-platforms-sn5600-sn5610/2/)
