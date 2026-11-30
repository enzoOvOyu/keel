# 型号资料补录和六项目复测

生成器 `planning-2026-11-30.4`。通过型号库正式 API 创建、审核和发布修订。六个测试草稿改绑相应修订，GB200 演示草稿增加一台同型号带外汇聚交换机。所有 GPU 型号和设备数量仍以原草稿为准。

| 新发布修订 | 新增信息 |
| --- | --- |
| Cisco N9K-C93108TC-FX `b122e533-4b7d-46c8-9a2b-d4df65333aa3` | 当前铜管理配置采用 `mgmt0`。补 460 W 整机最大功耗、276 W 典型功耗及机框尺寸。光管理口是替代接入方式，本配置只采用铜口。 [安装指南](https://www.cisco.com/c/en/us/td/docs/switches/datacenter/nexus9000/hw/aci_93108tc_fx/guide/b_c93108tc_fx_aci_mode_hardware_install_guide/b_c93108tc_fx_aci_mode_hardware_install_guide_chapter_01.html) · [规格表](https://www.cisco.com/c/en/us/td/docs/switches/datacenter/nexus9000/hw/aci_93108tc_fx/guide/b_c93108tc_fx_aci_mode_hardware_install_guide/b_c93108tc_fx_aci_mode_hardware_install_guide_appendix_0111.html) |
| DGX GB200 `db0d0a62-03ab-4ba1-a500-3feb92c78ec1` | 明确选用标准 MGX 48U 柜体，宽 600 mm、深 1,068 mm、高 2,236 mm。扩展架和 OEM 外形另按变体。 [NVIDIA 柜体设计](https://hc2025.hotchips.org/assets/program/tutorials/HC2025.T1DCRacks.S5.Norton.pdf) |
| DGX GB300 `40251d01-5e74-4d51-8db3-635a50d0deaf` | 同样采用标准 MGX 48U 柜体，保留 GB300 原计算托盘、网络端口及装配模板。 [NVIDIA Mission Control 落位定义](https://docs.nvidia.com/mission-control/docs/rack-bring-up-install/latest/config-for-provisioning/manual-addition-gb200-rack-entries.html) |
| DDN AI400X3 `e5d1645f-be6e-477d-b3bd-b0d4029fb7f7` | 厂商参考架构表按存储整机数量折算 2,500 W／台。用于参考预算，保留 `reference_estimate` 和证据。最大功耗由采购 BOM 上的相应配置提供。 [DDN 参考架构表 2](https://ddn.co.jp/wp/wp-content/uploads/2025/08/DDN-A3I-AI400X3-NVIDIA-GB200-NCP-Reference-Architecture-ja.pdf) |

OOB 接入定容计入实际 BMC 和共用管理口，整柜内的接入交换机只占用汇聚预算。上联使用两端兼容速率和介质，缺口提示带接入和汇聚组。GB200 原四台汇聚已占满 16 个 100G 口，第五台使两条待接的 100G 上联得以生成。供电和冷却区在已有容量但设备功耗缺失时明确写出缺少功耗的设备数量。

## 验收结果

| 项目 | GPU 数量 | 生成端接 | 未连接端点 | Generation ID |
| --- | ---: | ---: | ---: | --- |
| H100 | 248 | 661 | 0 | `01a22a4a-9278-784a-8c30-8261a4b2c830` |
| H200 | 248 | 661 | 0 | `01a22a4a-928d-7853-be60-15e669760bb2` |
| B200 | 248 | 661 | 0 | `01a22a4a-a673-77fd-b3d1-aa1b7ac5d9c8` |
| B300 | 512 | 2,374 | 0 | `01a22a4a-a67b-7e3e-9ff0-70cd00b129c0` |
| GB200 | 576 | 1,429 | 0 | `01a22a4a-baf7-79ee-8b7e-0826dc47a254` |
| GB300 | 72 | 228 | 0 | `01a22a4a-d2e5-72fc-a27a-53dca5efebf8` |

逐条核对了 6,014 条端接，双端可追溯，端口没有重复占用，线缆长度满足规划距离上限。所有候选方案的未连接端点、未落位设备、未选线缆和未定线路均为 0。H100、H200、B200 各恢复两个 Cisco 管理口。GB200 恢复两条 100G 带外上联并接入新增汇聚设备的自身管理口。九个 NVL72 的几何已进入生成记录。

## 剩余输入

- 六个项目每个仍有两台 `QA CPU 双带内 040012`。该测试型号没有真实采购 SKU 或可核算的最大功耗，已登记的供电／冷却区因此仍有负载待确认。
- 每项目四个 Eaton 0U PDU 已选型号、机柜和供电路，实际安装侧及固定点留待机房设计或现场资料。DHCP、DNS、NTP 和镜像源属于每项目的装机服务信息。
- GB200／GB300 的 NVLink 域和柜内组成有参考定义。逐端口的厂内背板配对仍需制造配置或实际发现，单独于现场线缆计划。
- 新规划保留在集中检查。既有已发布的工程事实仍由原 CMDB Revision 提供。
