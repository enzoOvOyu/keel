# 型号库规划功耗与配置版本复核

复核覆盖本地型号库的 159 个配置，按每个配置最新发布版本统计。服务器、交换机、存储和整柜设备的最大功耗缺项由 25 个配置降至 18 个。另补齐 B300 SXM 参考 GPU 的器件 TDP。

## 已发布并通过精确版本回读

| 型号与适用范围 | 更新 | 新版本 ID |
| --- | --- | --- |
| Dell PowerScale F710，25 GbE 前端与 100 GbE 后端 | 200–240 V、35 °C 时单节点最大 887 W，25 °C 时 769 W | `de4d8740-9d06-4b7f-bdb0-8f26a3c1e648` |
| VAST Ceres DF-30120V2，200 GbE／HDR200 | 最大 850 W，1U，机身深度 971.85 mm | `42d905c4-0b4b-4024-b223-ec60a6e608e2`／`af0f9b70-0b0b-4b58-9c5d-5e8fb70745e8` |
| VAST Ceres DF-3015V2，200 GbE／HDR200 | 最大 850 W，1U，机身深度 971.85 mm | `6e49d936-eeaa-46f2-89b8-0fa64085a4a3`／`463ed962-c366-4ed2-9a47-2d5a60af047e` |
| VAST Ceres DF-3060V2，200 GbE／HDR200 | 最大 850 W，1U，机身深度 971.85 mm | `8cf092c3-c6ad-46fa-bbbc-af34bbc57f1f`／`4f234b28-bae2-4156-8a22-21357aa1ca88` |
| HGX B300 的 Blackwell Ultra SXM GPU | 最高可配置 TDP 1,100 W，适用于该器件 | `b938e99f-07ee-4534-a08c-ae8643e27d35` |

规格来源：[Dell F710](https://www.dell.com/en-sg/shop/ipovw/powerscale-f710) · [VAST Ceres DF-30xxxV2](https://kb.vastdata.com/docs/clone-dbox-df-30xxxv2-ceres-datasheet) · [NVIDIA Blackwell Ultra](https://resources.nvidia.com/en-us-gpu-resources/blackwell-ultra-datasheet)

## 旧版清理

删除 4 个无引用、无发布历史的 QA 草稿。按 CMDB 生命周期停用 13 个已有更完整替代的旧发布版，并停用 2 个无引用、柜高缺失的测试配置。保留已引用的发布身份及其工程快照。Cisco 历史版本仍被 9 份工程草稿引用，H100 GPU 历史版本仍被 3 份发布模板引用，继续保留供原绑定读取。

## 仍缺精确设备证据的配置

| 范围 | 最大功耗待核实配置数 | 证据情况 |
| --- | ---: | --- |
| NVIDIA SN2201、SN5400、SN5600、SN5610 | 4 | 官方手册的典型及典型满光模块功耗可供规划参考。整机最大值未公开核实。 [SN2201](https://networking-docs.nvidia.com/sn2201hw/specifications) · [SN5000](https://networking-docs.nvidia.com/sn5000hw/specifications) |
| DGX GB200／GB300 及通用 GB300 NVL72 参考配置 | 5 | DGX 硬件手册给出约 120 kW。目录内独立的 Enterprise、Supermicro 配置保留各自已登记的值。 [DGX GB 硬件手册](https://docs.nvidia.com/dgx/dgxgb200-user-guide/hardware.html) |
| DDN AI400X3 | 4 | 400 GbE 配置已有参考架构中约 2.5 kW 的规划估算。其他接口配置的同一功耗口径和精确设备最大值仍需核实。 [DDN 参考架构](https://ddn.co.jp/wp/wp-content/uploads/2025/08/DDN-A3I-AI400X3-NVIDIA-GB200-NCP-Reference-Architecture-ja.pdf) |
| 四个 H3C 通用机型配置、一个 QA CPU 配置 | 5 | H3C 基础机型的采购 BOM 和实装配置会改变整机功耗。QA CPU 配置仍被工程草稿及快照引用。 [H3C R4900 G6 规格](https://www.h3c.com/en/Products_and_Solutions/Computing/UniServer_Series/Products_With_Picture/2U/R4900_G6/R4900_G6/) |

另有三个整柜配置缺柜高，一个仅有架构规格的整柜配置缺装配和端口模板，四个 H3C 通用机型未登记随实际选件变化的端口模板。已经引用停用 GB200 版本的测试草稿仍需在型号配置中手动选定已发布替代版。

## 浏览器验证

在 H100 小型 DDN 测试项目打开「设备需求」，由设备组进入型号抽屉，搜索并选择 Dell PowerScale F710。切换型号时显示「选择已发布版本」。继续选择 25 GbE 前端／100 GbE 后端第 3 版，配置详情没有最大功耗缺项。点击设备需求核查，浏览器发出的请求实际包含精确修订 ID `de4d8740-9d06-4b7f-bdb0-8f26a3c1e648`。验证用改动未保存到测试草稿。

## 第二轮原厂资料复核

| 型号和范围 | 本次发布内容 | 修订 ID |
| --- | --- | --- |
| H3C UniServer R4900 G7，Ecodesign 5PW101 高性能测试配置 | 整机最大功耗 1,334.84 W，单独配置。通用机型和 AP 配置保留原规格。 | `eccf28c4-39a5-4697-a2b4-dd4f04e8f7d7` |
| SN2201 AC | SuperPOD 预期峰值 135 W，录入规划参考配额。保留 98 W 典型值及原绑定。 | `a3e9db9f-7e51-4f54-ad4d-91a34e62ca6b` |
| DGX GB200 NVL72，两种已发布整柜配置 | MaxLPS 参考拓扑的 125 kW 单柜供电预算可用于预估。 | `9b90c846-e8b9-47a2-b6d6-0a7435a95d8f`／`1f31ed25-531e-45ef-a77b-e379ade90dcd` |
| DGX GB300 NVL72，两种已发布整柜配置 | Mission Control 18 节点满理论负载场景的 135 kW 设计供电预算可用于预估。 | `9111dd16-3274-4dc6-936a-4dc28bedfc25`／`9e144b34-4f1b-4973-93f5-7a325241d1f4` |

上述六个版本已通过 CMDB 发布并精确回读，适用的最大功耗或参考功耗字段都有获批来源。Kickoff 已有的规划功耗逻辑会读取这些参考值并标为估算。原草稿和历史快照继续引用原修订。 [H3C Ecodesign 5PW101](https://www.h3c.com/en/Support/Resource_Center/EN/Severs/Catalog/Rack_Server/R4900_G7/Technical_Documents/Install___Upgrade/Compliance_and_Safety_Information/H3C-26201/) · [NVIDIA SN2201 预期峰值](https://docs.nvidia.com/dgx-superpod/design-guides/dgx-superpod-data-center-design-h100/latest/planning.html#power-and-heat-dissipation) · [NVIDIA MaxLPS](https://docs.nvidia.com/datacenter/dps/versions/latest/guides/runbooks/maxlps-simple-mode-pilot.html) · [NVIDIA Mission Control 2.2](https://docs.nvidia.com/mission-control/docs/systems-administration-guide/2.2.0/prs/faq.html#example-1-configuring-a-pd-for-a-gb200gb300-nvl72-rack)

H3C R4300 G6 报告中标为最大功耗的数据与同一报告的空闲功耗相同。R4900 G6 的最大功耗行与额外空闲功耗允许值合计相同。两条均无法用于确认整机满载上限。DDN 的 2.5 kW 来自明确的 400 GbE 参考配置组额定用电。SFA400X3 数据表另述的是另一产品标识的供电规格。Enterprise GB300 文件的 142 kW 对应文件给出的直流带外交换机整柜配置。原先缺精确最大功耗的 18 个配置依然按各自适用证据核查。 [R4300 G6 合规报告](https://www.h3c.com/en/Support/Resource_Center/EN/Severs/Catalog/Rack_Server/R4300_G6/Technical_Documents/Install___Upgrade/Compliance_and_Safety_Information/H3C-16713/) · [R4900 G6 合规报告](https://www.h3c.com/en/Support/Resource_Center/EN/Severs/Catalog/Rack_Server/R4900_G6/Technical_Documents/Install___Upgrade/Compliance_and_Safety_Information/H3C-13569/202401/2026124_294551_0.htm) · [DDN AI400X3](https://ddn.co.jp/wp/wp-content/uploads/2025/08/DDN-A3I-AI400X3-NVIDIA-GB200-NCP-Reference-Architecture-ja.pdf) · [NVIDIA Enterprise GB300](https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/components.html)

## SN5610 选型与功耗显示

同一配置下的两个未被当前草稿、资产或发布模板引用的旧发布版已停用。第 6 版仍有草稿和 CMDB 资产绑定，第 7 版是当前配置的最新发布版本。工程输入选型保留当前绑定，并将第 7 版作为新选择。第 7 版保留厂商给出的无源线缆条件 900 W 和满配 64 光模块条件 2.08 kW。Kickoff 按后者估算规划功耗，页面明确展示参考值。 [NVIDIA SN5610 硬件手册](https://networking-docs.nvidia.com/sn5000hw/specifications#sn5610-specifications)

切换到项目的存储交换机时，前端仅显示与交换机有关的配置。后端忽略旧草稿中错误附加到交换机的主机 Bond 端口限制。H100 小型 DDN 项目在桌面浏览器重新点选 SN5610 平台型号和第 7 版，确认核查实际提交 `d827c6b4-8f72-4265-bda8-9cba52089908`。这次点选未保存到草稿。
