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

## 同项目软件补齐复测

使用上表原有 Provision Delivery 与 Installed Revision 重新发起 Validation。型号核查只比较已声明的部件预期，实物清单仍可查询额外采集的部件。没有型号部件基线的设备单独保留一个待确认项。旧验收记录保留。

| 项目 | 硬件比对原统计 | 修复后 | 新 Validation Run | UFM 只读模拟 Flows 批次 |
|---|---:|---:|---|---|
| H100 | 4/26 | 4/18 | `01a22590-5833-77f3-9aa4-a779a067c49a` | `72f4a737-d12b-46a1-8f3c-31a7b4c38a00` |
| H200 | 4/26 | 4/18 | `01a22590-618b-757a-ae08-19ff4bef77fa` | `2d91086c-7b32-4502-87d6-3c99b57dbfb5` |
| B200 | 2/28 | 2/18 | `01a22590-6f2c-72e5-b20b-c5995bc10bde` | `a871fd63-4322-4a00-a18b-ae224fc993ae` |
| B300 | 4/46 | 4/30 | `01a22590-78c5-704a-af9d-a93f68c4ce94` | RoCE，未分配 UFM |
| GB200 | 18/100 | 18/20 | `01a22590-80cc-73e8-ab6c-4a2ca813ee23` | `9f8e09eb-da50-4bf9-91c8-b2771dc6c6ef` |
| GB300 | 18/100 | 18/20 | `01a22590-8d8c-73ee-ab07-069cb6bf36b7` | RoCE，未分配 UFM |
| 合计 | 50/326 | 50/124 | | 4 批次，8 个目标 |

- 原先的 276 个待确认项中，202 项源于核查把仅有实物观测的部件算进型号对比。剩余 74 项中，12 项是 CPU 管理节点缺部件基线，62 项是普通八卡机的部件证据数量或类别未覆盖型号预期。后者包括 CPU、内存、盘、HCA、DPU、PSU 与 NVSwitch。组合清单按型号证据和已采到的身份逐项保留。
- NVL72 专项核查同时比较采集主机、GPU UUID、PCI 地址、注册状态、Cluster UUID 和 Clique。对 6 个项目原目标清单共 46 个 GPU 目标、224 个 GPU 构造了隔离解析样本。跨 Clique、GPU 身份变化和受限健康状态均未通过。普通服务器的局部矩阵检查拒绝重复行、无效 `NV0` 与不对称连接。既有 NCCL 模拟的混合传输、缺路由和数据错误分支已回归。CMDB 中真实的 NVLink 关系按两个端点读取，六份固定装机快照缺实际互联关系，交付仍未签收。 [NVIDIA MNNVL 验证](https://docs.nvidia.com/multi-node-nvlink-systems/mnnvl-user-guide/verifying.html)
- 四个 IB 项目执行正式 Flows/Kestra 批次，SSH 到隔离目标并通过 HTTPS 读取模拟 UFM。8 个目标均返回对应的 GUID、UFM/OpenSM 版本及各自 2 个端口的状态。结果带 `SIMULATION ONLY` 标记，留在工程任务。实际 UFM 授权、Subnet Manager 配置、端口映射和 CMDB 网络回写仍待现场。 [UFM 任务契约](../../../contracts/FABRIC-API-BASELINE.md#ufm-只读回采任务)
- 六个项目各 4 台 DDN AI400X3，以原 24 个 CI 对账 Fleet 及固定规划中 192 条双端端接。无装机回执归到 DDN 资产。隔离 Redfish SIM 通过通用协议和 Provision HTTP 集成测试，涉及带外绑定、上电回读、BIOS 重启后确认和固件未生效识别。AI400X3 的 EXAScaler Management Framework 需要明确版本接口或真实样本才能验证设备实际采集。 [DDN AI400X3](https://www.ddn.com/products/ai400x3/)

六项目各选 1 个原 GPU 主机或托盘做补充回采。每个目标在 Provision 与 CMDB 均核对 2 个 PSU 观测，原交付快照保持原记录。

| 项目 | 补采基线 | CMDB PSU 观测数 |
|---|---|---:|
| H100 | `c351bc5d-4813-5411-b0f0-57e242b9dc21` | 2 |
| H200 | `8dc411ea-c95a-508d-8062-a4d4ff1d35d8` | 2 |
| B200 | `54f216a8-ed86-5ae2-947e-a377d5302683` | 2 |
| B300 | `82b3f73b-9e4f-559b-b75c-12769b29fed1` | 2 |
| GB200 | `8be23f21-a08b-5c4d-8689-8cbcd838cfbd` | 2 |
| GB300 | `9ddee154-1d74-5e7e-8129-9cc2dd078b8c` | 2 |
