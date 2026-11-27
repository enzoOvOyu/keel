# 物理布线工程维度验收

Topology HTTP 1.13.0 使用真实应用 API 和已有固定项目快照。工程场地为验收样例，端接、GPU 槽位亲和、型号及位置读取固定 CMDB 成员。见[消费契约 §26](../../../contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#26-物理布线工程维度topology-http-1130)。

- B300＋CPU＋存储验收项目 `f282aa81-e537-40b4-916d-28d6c3ab3104`，Planning Revision `6f0f8c05-cc53-4797-a5de-77f791cc595a`。目标 SU 包含 36 条范围端接，其中 A、B 各 16 条完整计算端接。每面各有 8 个主机接入端口和 24 个交换机端口。
- 校对 12 种轴组合的覆盖关系与有数据单元格的确切 Connection 成员。分别以 A/B、Rail 核对原字段。一面发出的成员引用与窗口游标用于另一面时返回 409。单独按设备进入 GPU 路径，可按真实上联到达 Spine。
- 故障点轴可见同一主机 NIC 上的 A+B 依赖。矩阵可见和范围统计按 Connection 去重。清单保留物理端接与原始端点。
- 2,000 卡混合项目 `a8dbddca-ab70-471a-875a-6b4a09dcf34b`，Planning Revision `6030f2bd-f4bb-4374-a467-b66d31dce944`。未选 SU 时，SU × Plane 从 7,228 条范围端接中归类 6,000 条，返回 10 个 SU 和 8 个组内计算平面。此检查核对查询窗口与范围统计。
- 1440 × 900 桌面浏览器核对 [SU × Plane](su-plane-1440.png) 和 [故障点 × GPU](fault-gpu-1440.png)。切到 A 面后点击单元格，成员 API 返回同一 A 平面的 16 条记录。切换维度并刷新后恢复选择，无页面运行错误。Go、TypeScript 及生成契约检查已通过。
