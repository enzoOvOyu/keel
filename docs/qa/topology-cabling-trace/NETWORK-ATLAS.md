# Network Architecture 分层 Fabric 与双平面接入验收

Topology 1.19.0 在同一固定工程快照内显示 Fabric、Plane、Pod、SU 和 Rail。主图默认使用相邻层曲线，点设备在当前工作区展开实际一跳邻接。 [消费契约](../../../contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#29-network-architecture-多平面与-podtopology-http-1190) · [NVIDIA UFM Network Map](https://docs.nvidia.com/networking/display/nvidia-ufm-enterprise-user-manual-v6-22-1.1.pdf) · [Cisco NDFC Fabric 边界与下钻](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-431/editing-fabric-settings-fabric-groups.html)

| 固定 Planning Revision | 正式 API 对账 |
| --- | --- |
| `6f0f8c05-cc53-4797-a5de-77f791cc595a` | 28 个设备 CI、80 条端接。A/B 各 16 条、独立存储 18 条、带内 9 条、OOB 21 条。A 面抽查的角色组为 1 台设备，束线的 8 条正式成员全部属于 A 面。 |
| `6030f2bd-f4bb-4374-a467-b66d31dce944` | 628 个设备 CI 和 7,228 条端接。16 个网络平面／Fabric 范围，包含独立的 6 套 OOB Fabric。B300 A 面选择 `POD-B300` 后的端接分母为 1,536。首屏有分页，端接总量保持完整。 |

本地单次 API 采样中，B300 响应约 36 KB、578 ms。2,000 卡总览响应约 104 KB、3.04 s。前端默认画布采用独立组与连接束窗口。

本轮数据验收覆盖 Planning。Network Implementation 保留已有回采入口，未登记逻辑关系时界面明确展示空态。

Chromium 在 1440×900 核对 B300 主画布，双平面服务器只画一次，点设备返回 20 条端接的完整邻接计数。2,000 卡快照返回 16 个网络范围。B300 A 面在 `POD-B300` 内有 1,536 条端接，限定 SU-1 后有 1,024 条。选中一台 Leaf 后在同一路径内查回 128 条原始邻接，侧栏展示真实两端、Rail、400 Gb/s 规划线速及厂商参考 GPU／NIC 对应。1920×1080 截图记录该设备邻接。 [主画布](network-atlas-1440.png) · [Pod 与 SU](network-atlas-pod-1440.png) · [设备邻接](network-device-1920.png)
