# 交互式工程开局与 Fabric 交接复测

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
