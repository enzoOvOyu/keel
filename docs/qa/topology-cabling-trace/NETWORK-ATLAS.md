# Network Architecture 多平面验收

Topology 1.17.0 在同一项目和固定工程快照内返回平面摘要、Pod／SU 分区与角色层级。编排参考 NVIDIA UFM 的分层网络图、展开与属性面板。Keel 使用独立画布，关系来自 CMDB 固定版本。 [消费契约](../../../contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#29-network-architecture-多平面与-podtopology-http-1170) · [NVIDIA UFM Network Map](https://docs.nvidia.com/networking/display/nvidia-ufm-enterprise-user-manual-v6-22-1.1.pdf)

| 固定 Planning Revision | 正式 API 对账 |
| --- | --- |
| `6f0f8c05-cc53-4797-a5de-77f791cc595a` | 28 个设备 CI、80 条端接。A/B 各 16 条、独立存储 18 条、带内 9 条、OOB 21 条。A 面抽查的角色组为 1 台设备，束线的 8 条正式成员全部属于 A 面。 |
| `6030f2bd-f4bb-4374-a467-b66d31dce944` | 628 个设备 CI 和 7,228 条端接。16 个网络平面／Fabric 范围，包含独立的 6 套 OOB Fabric。B300 A 面选择 `POD-B300` 后的端接分母为 1,536。首屏有分页，端接总量保持完整。 |

本地单次 API 采样中，B300 响应约 36 KB、578 ms。2,000 卡总览响应约 104 KB、3.04 s。前端默认画布采用独立组与连接束窗口。

本轮数据验收覆盖 Planning。Network Implementation 保留已有回采入口，未登记逻辑关系时界面明确展示空态。

1440×900 Chromium 验证同一 Fabric 的 A/B 并排，独立存储、带内和带外在总览分区展示。进入大样本的 B300 A 面后，`POD-B300` 下的 SU-1、SU-2 各有独立区域，可从定位条跳转。画布验证 PixiJS 初始化和束线数字，A 面 Bipartite 保留 8 条精确成员，刷新可恢复选择，组内目录和 Rail 切换沿原查询。 [多平面总览](network-atlas-1440.png) · [Pod 与 SU](network-atlas-pod-1440.png)
