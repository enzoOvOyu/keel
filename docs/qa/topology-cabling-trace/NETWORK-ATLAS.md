# Network Architecture 分层 Fabric 与双平面接入验收

Topology 1.18.0 在同一项目和固定工程快照内返回平面摘要、Pod／SU 分区与角色层级。编排参考 NVIDIA UFM 的分层网络图、展开与属性面板。Keel 以分层泳道作为主画布，同一 Fabric 内对齐登记角色层级，关系来自 CMDB 固定版本。 [消费契约](../../../contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#29-network-architecture-多平面与-podtopology-http-1180) · [NVIDIA UFM Network Map](https://docs.nvidia.com/networking/display/nvidia-ufm-enterprise-user-manual-v6-22-1.1.pdf) · [Cisco NDFC Fabric 边界与下钻](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-431/editing-fabric-settings-fabric-groups.html)

| 固定 Planning Revision | 正式 API 对账 |
| --- | --- |
| `6f0f8c05-cc53-4797-a5de-77f791cc595a` | 28 个设备 CI、80 条端接。A/B 各 16 条、独立存储 18 条、带内 9 条、OOB 21 条。A 面抽查的角色组为 1 台设备，束线的 8 条正式成员全部属于 A 面。 |
| `6030f2bd-f4bb-4374-a467-b66d31dce944` | 628 个设备 CI 和 7,228 条端接。16 个网络平面／Fabric 范围，包含独立的 6 套 OOB Fabric。B300 A 面选择 `POD-B300` 后的端接分母为 1,536。首屏有分页，端接总量保持完整。 |

本地单次 API 采样中，B300 响应约 36 KB、578 ms。2,000 卡总览响应约 104 KB、3.04 s。前端默认画布采用独立组与连接束窗口。

本轮数据验收覆盖 Planning。Network Implementation 保留已有回采入口，未登记逻辑关系时界面明确展示空态。

1440×900 Chromium 核对了 B300 的同一台服务器只在双平面计算区画一次。分别展开 A、B 两束各返回 8 条端接，两侧服务器端物理 Port ID 无交集。打开 Bipartite 后画布按剩余宽度重排，存储、带内、带外保留各自结构。样例 CPU 节点通过其实际带内和 OOB 端接显示，样例未登记独立 CPU 网络。2,000 卡快照返回 16 个网络范围，进入 B300 A 面并选择 `POD-B300` 后可定位 SU-1 和 SU-2 的设备组。主图显示服务端分页返回的真实分组与关系，并保留完整范围计数。 [主画布](network-atlas-1440.png) · [Pod 与 SU](network-atlas-pod-1440.png)
