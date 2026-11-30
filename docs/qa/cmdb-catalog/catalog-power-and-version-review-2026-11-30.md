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
