# 六型号交互式开局到网络实施验收

2026-11-28。本地真实服务、六个新项目。每套都有两台管理主机、独立带内交换设备、四台 DDN AI400X3 存储设备及专用存储网、OOB 接入设备。计算场景使用 H100、H200、B200、B300、GB200 NVL72、GB300 NVL72 各自的型号修订，IB 场景另有 UFM 主机。规模是本地功能验收样本。

## 逐项目结果

| 项目 | GPU | 确认入库记录 | 双端端接 | Fabric 范围审核 | 命令预览成功 |
|---|---:|---:|---:|---:|---:|
| H100 | 16 | 1,780 | 340 | 5 | 3/5 |
| H200 | 16 | 1,780 | 340 | 5 | 3/5 |
| B200 | 16 | 1,780 | 340 | 5 | 3/5 |
| B300 | 32 | 1,066 | 198 | 7 | 7/7 |
| GB200 | 72 | 4,209 | 784 | 6 | 5/6 |
| GB300 | 72 | 2,161 | 388 | 7 | 7/7 |

- 确认清单与固定 Planning Revision 逐记录比对，涵盖稳定 ID、型号修订、设备角色、机柜与 U 位、端口和接口、线缆的采购长度与介质、端接两端、SU／Plane／Rail、故障域、电力分路及冷却分区。六个项目共 12,776 条记录和 2,390 条端接，逐项一致。用双端成员及端口使用唯一性检查排除了单纯总数相等的误判。
- Topology 复核 96 个机柜、108 个网络范围、82 次物理链路追踪，逐条核对固定版本的全部端接及线缆规格。两个 NVL72 整柜视图显示 48U。每项目用桌面浏览器打开五个 Topology 入口与五个 Fabric 入口。
- Fabric 以各自固定 Release 审核 35 个范围。检查了计算网、存储网、带内和 OOB 的成员、配置目标与地址录入。B300 和 GB300 的 A/B 分别生成命令，算网 BGP 与 RoCE 单独检查；OOB 的命令没有 BGP 或 RoCE。共读回 82 个目标的 1,014 条预览命令。预览仅表示命令工件已生成，逐设备仍以已发现端口和现场事实判断可执行内容。
- 每项目选一台隔离 Cumulus 模拟 OOB 交换机，实际保存命令、独立审批、经 Flows 下发并完成回采。Fabric 和 CMDB 记录的主机名一致，Topology 从交付快照显示原 CI、回采序列号和基线，旧规划快照依然保留。六个项目都在浏览器打开「实际配置与观测」，读到各自的基线记录。

## 修复

- 固定 Fabric 与 Plane 有稳定 ID 时，确认同用途的旧式未分组范围不改变已登记范围的 ID 或成员。B300 可独立连续确认 A/B、带内、存储和 OOB。
- 只读回采遇到尚未绑定的现场端口时，保留已采集的设备身份、NOS 及其他配置，未绑定端口仍未核查。已补连接参数、已采到身份和 NOS 的目标消除相应旧提示，保留真实待办。
- Topology 明细使用本次固定快照的序列号身份。多个不同的序列号只显示冲突状态，避免从最新状态覆盖历史规划。读取只作用于当前结果页。
- 本地型号库发布了 GB200／GB300 的 BlueField 端口修订、B200 选配 10GBASE-T 主机管理修订、Cisco 10GBASE-T 交换机及 Panduit Cat 6A 铜缆规格。GB300 按其单 DPU 双口配置，GB200 保留双 DPU 配置。末轮有 620 条确定 SKU 和 1,770 条条件选型，后者仍需按记录的组合条件确认采购。 [NVIDIA NVL72 硬件](https://docs.nvidia.com/dgx/dgxgb200-user-guide/hardware.html) · [GB300 托盘配置](https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/appendix-node-configurations.html) · [DGX B200 用户指南](https://docs.nvidia.com/dgx/dgxb200-user-guide/introduction-to-dgxb200.html) · [Cisco 数据表](https://www.cisco.com/c/en/us/products/collateral/switches/nexus-9000-series-switches/datasheet-c78-742284.html) · [Panduit 规格](https://www.panduit.com/content/dam/panduit/en/products/media/8/48/548/0548/110060548.pdf)

本地型号库新增或修订的主要版本：

| 配置 | Model Revision |
|---|---|
| DGX GB200 · Mission Control 48U · BlueField-3 | `d86cb312-b8a9-4553-9149-1a4c0a7fbe63` |
| DGX GB300 · Mission Control 48U · BlueField-3 | `976e1718-20df-4a65-9c46-8af9fed92613` |
| DGX B200 · 选装 10GBASE-T 主机管理 | `d3544013-4745-402b-a599-c28eb934be83` |
| N9K-C93108TC-FX · 48×10GBASE-T + 6×100G | `6ba3d11d-55ce-4f93-b070-04e31fe82c46` |

## 验收边界

- H100、H200、B200、GB200 的 InfiniBand 计算范围，以及前三个项目的 NX-OS 带内管理范围通过规划审核，但缺相应实施配置档案或适配，合计七个范围无法生成本地命令工件。这是实施能力差额，规划端接已有从 Kickoff 到 Fabric 的完整证据。
- 六个交付快照均只含一台设备的模拟基线。本轮没有实际线缆观测、IB/UFM 真机、全量端口映射、实际 BGP 会话或 RoCE 运行证据，Topology 实施覆盖保持「部分」，实际端接查询显示 0。
- GB200 是单柜缩编场景，部分参考 Leaf 只规划了上联、缺计算托盘下联，Fabric 明确提示。待投产前须按完整 SU 或明确的分期确认用途。两套 NVL72 保留厂内 NVLink 已知装配，未给出厂内的精确端接。外形、允许的电力负载、PDU U 位及现场部署服务仍按各自证据核查。
- 这些是实验室项目，录入的管理地址、Loopback 和 ASN 为测试用途。带内铜口型号和端接按所选硬件核实。

## 固定版本与交付追溯

| 项目 | Project ID | Planning Revision | Fabric Release | 实施交付 ID | 实施 Revision |
|---|---|---|---|---|---|
| H100 | `0d32f013-8d9f-4386-a04c-636a5129b03f` | `896e61d5-e39d-4a64-88e9-ab63975279b8` | `2633be9d-d555-4b1f-84f2-ce792ef1ee35` | `a8badf70-f698-5e5d-9adb-46a55786e6d7` | `61a7f335-4b57-4648-9c64-de46bf88f74e` |
| H200 | `9070e0fd-35d9-4f87-bcd0-8b73a2204b61` | `7e3f3501-5ea3-42f2-bdd1-c6480418da49` | `dcef6705-4f71-4963-9c35-7b5f2237f7e0` | `fb91b8c9-d005-5a41-a0ba-14a9cdd43926` | `fa880085-1493-456b-94d8-fdd114606835` |
| B200 | `53fb139a-828e-4c94-ac46-e28e5632ecae` | `24e88d5c-630a-4743-98d9-a26589a5d010` | `be8cc3a3-3ead-406e-90f4-8bdf36bce5b2` | `c297ae04-9ce5-53d9-b533-db8453898f12` | `241dd8f6-cf68-4e13-89b3-a191eec52d7c` |
| B300 | `1e63a053-0081-4168-9b42-7705d37650e7` | `fa426425-c2db-4b57-a058-7f81f9fd61c3` | `fbf960f6-5824-46a7-b0a2-c9f604175ae8` | `6fe6f922-15e8-54a2-8f51-e71fc6670364` | `d9a087c5-04f8-4390-9413-f555a68fbcbd` |
| GB200 | `9373502e-d1da-43c9-b4f0-78cc2c2c4793` | `b848728d-96ef-4fdd-a88a-395e9aeb5514` | `bf28ef0b-5121-4625-8310-6d365bc051ba` | `c500e02c-79d1-51fa-ae98-2c808c2b97f1` | `a050bac6-537d-443c-ba8f-50e028c7a608` |
| GB300 | `3046081c-6b13-44b1-a248-45afa6b55996` | `4082b48c-2775-4119-893c-4b39f9242a36` | `bd732819-9b67-4d23-9965-01c5b9b44a3b` | `f6f0deae-86b7-5165-a25a-c8782ad94732` | `006a63fe-23c5-4778-9d81-d57893dfe07a` |

| 项目 | 模拟交换机 CI | 回采序列号 | Flows 任务 | Topology 显示 |
|---|---|---|---|---|
| H100 | `2a41d86d-76cd-4b53-8c49-bda304eb8d8b` | `KEEL-STATEFUL-02` | `c9b66909-b485-474e-8513-9f0286007952` | 网络实施 · 部分覆盖 |
| H200 | `83aa1e16-b4de-4dfe-95d9-0a7072866034` | `KEEL-STATEFUL-03` | `1eba1624-cebe-436d-bdea-3772869fd9dc` | 网络实施 · 部分覆盖 |
| B200 | `00214f27-6ee0-48aa-b0b8-27a488c6ea1b` | `KEEL-STATEFUL-04` | `ff870b30-6f1c-4e19-a4c2-92798659147f` | 网络实施 · 部分覆盖 |
| B300 | `03b80ce4-13dc-4eed-82d0-1dffe01c72f4` | `KEEL-STATEFUL-01` | `423d1338-a7e3-4379-87c8-528f415d35f7` | 网络实施 · 部分覆盖 |
| GB200 | `86ef558a-94d9-4451-9e1b-23175afaac40` | `KEEL-WALK-D97E8AE8-142` | `92da8c6e-5f1b-439b-bf0f-b0c8d4e03188` | 网络实施 · 部分覆盖 |
| GB300 | `1ab42d45-16bb-4750-b0ff-8122f997d707` | `KEEL-WALK-D97E8AE8-141` | `20a85433-0ce7-483e-a7e1-8bfe4a3875d3` | 网络实施 · 部分覆盖 |
