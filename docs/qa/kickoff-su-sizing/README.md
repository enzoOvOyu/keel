# 六型号 SU 定容与设备需求核查

2026-11-30 在六个原模拟项目中更新工程输入，使用 `planning-2026-11-30.1` 重新生成。以下为「均衡」方案。GB200 数量以整柜计，计算托盘是柜内成员。GB300 的选定参考是 Enterprise Spectrum-X，首档一个 NVL72 整柜。

| 参考项目 | 原数量 | 新计划数量 | GPU | 生成 ID | 已规划端接 | 未落位 |
| --- | ---: | ---: | ---: | --- | ---: | ---: |
| DGX H100 SuperPOD | 2 | 31 | 248 | `01a22a0c-708e-73bc-bfe4-82c38132a95e` | 659 | 0 |
| DGX H200 SuperPOD | 2 | 31 | 248 | `01a22a0c-7cd3-7477-9c83-7bcc879a13b5` | 659 | 0 |
| DGX B200 SuperPOD | 2 | 31 | 248 | `01a22a0c-8fa4-747a-bf9e-2799bce51845` | 659 | 0 |
| DGX B300 Spectrum-X | 4 | 64 | 512 | `01a22a0e-37d1-7bf1-89ff-db8c948962df` | 2,374 | 0 |
| DGX GB200 SuperPOD | 1 柜 | 8 柜 | 576 | `01a22a0e-5650-7cc3-9f93-08f04c7cfd58` | 1,426 | 0 |
| GB300 Enterprise Spectrum-X | 1 柜 | 1 柜 | 72 | `01a22a0e-6e32-7395-bc86-fe234f04f243` | 520 | 0 |

H100、H200、B200 的名义 SU 为 32 台，选择官方占用一个计算节点端口预算的 UFM 首档，共 31 台 GPU 服务器。 [H100](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-h100/latest/network-fabrics.html#compute-infiniband-fabric) · [H200](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-h200/latest/network-fabrics.html#compute-infiniband-fabric) · [B200](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-b200/latest/network-fabrics.html#compute-infiniband-fabric)

B300 和 GB200 放大了模拟机房柜位与桥架。GB200 放开原单排约束，B300 带外交换机从 2 台调整到 3 台以接入新增设备。H100、H200、B200、GB200 仍各有 2 个待配端点。部分型号功耗、GB200 OOB 上联和 NVL72 厂内连接仍以对应记录为准。六份方案停在集中检查，已发布规划与实施数据沿各自旧版本。

原 4 台 B300 输入通过实际核查接口返回 GPU 服务器差 60 台。若保留 4 台的本期规模，现有 16 台 Leaf 和 8 台 Spine 中有 14 台 Leaf、6 台 Spine 可作为计划备件。GB300 浏览器 [设备需求核查](device-demand-1440.png) 显示 8 台 Leaf 和 4 台 Spine 将在确认入库时登记为计划备件。隔离 PostgreSQL 回归验证计划备件在首个固定快照即被 Fabric 的既有范围规则排除。
