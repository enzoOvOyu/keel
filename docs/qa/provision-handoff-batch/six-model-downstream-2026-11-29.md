# 六型号装机交付与下游对账

2026-11-29。本地隔离测试沿用[六型号网络交付复测](../fabric-consumption-completion/six-gpu-native-retest-2026-11-28.md)的同一批项目。沿 Kickoff 固定装机发布、Provision 建批、iPXE 引导和签名首启回报、Flows/Kestra SSH 回采、CMDB 实物关联、装机交付、Topology Installed、Fleet、Validation 逐项目检查。

| 项目 | 装机目标 | GPU 身份 | 实物部件 | 软件事实 | 接口状态 | 逐目标规划端接核对 |
|---|---:|---:|---:|---:|---:|---:|
| H100 | 4 | 16 | 44 | 10 | 4 | 28 |
| H200 | 4 | 16 | 44 | 10 | 4 | 28 |
| B200 | 4 | 16 | 44 | 10 | 4 | 28 |
| B300 | 6 | 32 | 74 | 16 | 6 | 86 |
| GB200 | 20 | 72 | 212 | 58 | 20 | 96 |
| GB300 | 20 | 72 | 212 | 58 | 20 | 168 |
| 合计 | 58 | 224 | 630 | 162 | 58 | 434 |

装机目标包括 10 台八卡机、12 台 CPU 管理节点和 36 个 NVL72 计算托盘。八卡机及 CPU 管理节点使用 x86_64，NVL72 托盘使用 AArch64。两个 NVL72 项目各读回同一整柜 CI、18 个已交付托盘、72 个实物 GPU 和固定机柜位置。DDN AI400X3 各项目 4 台，共 24 台，可在 Fleet 核对存储分类及规划身份，沿设备专用部署方式交付。UFM 和网络设备保留各自的规划身份。

按稳定 ID 核对目标 CI、原机柜、端口两端、网络用途、Plane、Rail、Bond 和线速。装机阶段保留规划端接的规划语义，实际回采的序列号、GPU UUID、PCI BDF 和接口状态留在装机 Revision。同一型号的固定版本保留原值。434 是逐目标的比较次数。

## 本轮修复

- 装机 Revision 固定交付目标时同时固定必要的父装配和机柜上下文。NVL72 托盘的原整柜 CI 能在 Topology Installed 展开。整柜成员指向同一机柜时，Fleet 可按该机柜定位。两柜均绘出 48U 规划刻度，实际柜高和现场实装位置待测量。见[GB300 桌面画布](six-model-gb300-installed-1440.png)。
- 配置拉齐与交付汇总读取 CMDB 最新身份裁决。待核对的身份明确显示，裁决完成即从待办清除。普通和 NVL72 目标均按原 CI 写回。
- Linux 回采读取 SMBIOS Type 39 的具名电源模块，有可信序列号才登记实物。H100 管理节点补采读回两个 PSU，观测 ID 为 `7163620c-b4bd-402c-bc41-56af95c02b62`、`7fb227eb-d259-481f-a6af-bc83b5020e4a`。该补采发生于交付固定之后，原快照及表中计数保留。见 [DMTF SMBIOS](https://www.dmtf.org/sites/default/files/standards/documents/DSP0134_3.1.1.pdf)。

## 固定版本与验收

| 项目 | 装机输入 Release | Provision 批次 | Provision Delivery | Installed Revision | Validation 记录 |
|---|---|---|---|---|---|---|
| H100 | `87f77e63-3da1-4054-a173-ab55ea363d37` | `01a224d0-2a5e-7abd-876d-651cd6dc3ce1` | `8ca58c02-93d4-53bb-8f34-b46c41380894` | `743c66d9-5024-462f-ba40-1b6ae2f2da2a` | `01a224da-df06-7def-b2e9-696efccbb756` |
| H200 | `ca78dcc2-f3bb-4321-92e8-e06ed8317cb4` | `01a224d0-61c2-777e-ba91-ab0ac3d31577` | `b38b2c90-5201-5c2a-809d-b75936b05e48` | `25f7ff89-2031-4ef1-88c5-e1ccab66014a` | `01a224da-e122-71bf-af5c-735597fa6c88` |
| B200 | `685ef136-d081-446c-aefa-8ce629e608ab` | `01a224d0-6162-7d5b-bc70-2fefaa452b76` | `6a54bef5-3384-541c-b53b-a16b79ddcf07` | `63f75713-6d3b-46d1-93e4-ae82c46f75eb` | `01a224da-ff23-7822-a116-e96277b096ff` |
| B300 | `1916cbfe-93cf-4032-8505-a8a88edc3fda` | `01a224d0-7baf-759d-8aea-1703412e897a` | `0ac11ab7-ae2a-5313-8420-003d9cecd981` | `08bad0e0-30f0-49e1-8246-0d265779bb74` | `01a224db-05f2-7d58-b348-8ffa331a9e8b` |
| GB200 | `2c2d1e1a-08ce-4ae7-bd7d-19ee5f288863` | `01a224d0-8198-7c8b-8b87-3ee3624373c9` | `e416f388-4356-5b82-94d1-64d0b13fdf95` | `d14b0a68-9854-493d-9c6b-61cdcdc80ca1` | `01a224da-be86-70d0-adb2-23a541fdf5b5` |
| GB300 | `13aaed35-dd44-4f64-a621-02d0e8b94ea0` | `01a224d0-8d16-753e-91f8-6aba46160a8b` | `f8383e48-ddf1-50ce-b801-afc88c9fb9a7` | `11f5bafc-f5b5-4995-a538-7d82af0cb66a` | `01a224da-c07c-7b41-afb4-c04e8f0a2dff` |

- 六次 Validation 的规划范围、装机覆盖、软件基线、GPU 身份均通过。部分硬件覆盖和 GPU 互联缺少实测，各次状态为 `partial`，未达到签收条件。另核对设施检查与网络实施检查使用原固定来源。
- 桌面 1440×900 浏览器覆盖六个项目的 PXE、配置拉齐、Topology、Fleet 和 Validation，核对实际请求与对应项目和交付。NVL72 两柜均看到 48U 规划刻度标识。
- 本轮通过实际 API、HTTP 引导工件、签名回报及 Kestra SSH 执行路径，硬件与安装回报来自隔离模拟。现场 DHCP、BMC、磁盘写入、DDN/UFM 采集、机柜设施实测、RDMA/NCCL 性能与 GPU 互联仍需相应现场证据。
