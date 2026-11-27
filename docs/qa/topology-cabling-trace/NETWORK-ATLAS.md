# Network Architecture 分层 Fabric 与双平面接入验收

Topology 1.20.0 在同一固定工程快照内显示 Fabric、Plane、Pod、SU 和 Rail。计算网与存储、管理网络并列。点设备后按真实对端 CI 展开邻接，选对端再查原始端接。 [消费契约](../../../contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#29-network-architecture-多平面与-podtopology-http-1200) · [NVIDIA UFM Network Map](https://docs.nvidia.com/networking/display/nvidia-ufm-enterprise-user-manual-v6-22-1.1.pdf) · [Cisco NDFC Fabric 边界与下钻](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-431/editing-fabric-settings-fabric-groups.html)

| 固定 Planning Revision | 正式 API 对账 |
| --- | --- |
| `6f0f8c05-cc53-4797-a5de-77f791cc595a` | 28 个设备 CI、80 条端接。A/B 各 16 条、独立存储 18 条、带内 9 条、OOB 21 条。A 面抽查的角色组为 1 台设备，束线的 8 条正式成员全部属于 A 面。 |
| `6030f2bd-f4bb-4374-a467-b66d31dce944` | 628 个设备 CI 和 7,228 条端接。16 个网络平面／Fabric 范围，包含独立的 6 套 OOB Fabric。B300 A 面选择 `POD-B300` 后的端接分母为 1,536。首屏有分页，端接总量保持完整。 |

本地单次 API 采样中，B300 响应约 36 KB、578 ms。2,000 卡总览响应约 104 KB、3.04 s。前端默认画布采用独立组与连接束窗口。

另用已交付 B300 模拟工程验证 Network Implementation 和 Installed 各自读取对应实际 Revision。网络实施快照返回实际配置与观测，基础配置窗口读到 22 条。装机阶段可打开同交付设备入口。两个快照均未登记观测物理端接，未借用规划端接作实际连线。

Chromium 在 1440×900 核对 B300 主画布，计算 A/B、存储、带内和带外同时显示，双平面服务器只画一次。该设备的范围内端接共 20 条，选择对端后可核对其独立端接计数与实际端口。2,000 卡快照返回 16 个网络范围。B300 A 面在 `POD-B300` 内有 1,536 条端接，限定 SU-1 后有 1,024 条。所选 Leaf 有 88 台不同对端和 128 条端接，前两页对端互不重复，连接总数一致，第一页可见上联和终端。1920×1080 下原图和设备邻接同时可见，侧栏展示所选对端的真实两端、Rail、规划线速及厂商参考 GPU／NIC 对应。 [主画布](network-atlas-1440.png) · [Pod 与 SU](network-atlas-pod-1440.png) · [设备邻接](network-device-1920.png)
