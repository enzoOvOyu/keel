# CMDB V2 迁移与兼容方案

## 1. 原则

- 不因新模型上线立即删除旧表/旧字段。
- 先确定真实存储与 API 投影差异。
- 旧字段清单是五个 Topology 页面消费证据，不等于数据库真实 Schema。
- 通过 Adapter/Projection 保持现有页面可用。
- 迁移必须可对账、可回滚。

## 2. 现有字段初步映射

| 旧字段 | Canonical 目标 | 处理 |
|---|---|---|
| `device_id` | `asset_id` FK | Refactor/Projection |
| `serial` | AssetIdentifier(serial) | Refactor |
| `model` | ProductModel/Variant 引用 + display_name | Refactor |
| `rack_uid` | RackPlacement.rack_id | Refactor |
| `rack_u` | RackPlacement.u_start | Deprecated alias |
| `u_start` | RackPlacement.u_start | Keep |
| `u_height` | Rack.rack_height_u 或 Placement.u_height | Split，禁止混用 |
| `mounting_face` / `face` | RackPlacement.mounting_face | Canonical enum mapping |
| `endpoint_a_uid` | Connection.endpoint_a_id | Refactor |
| `endpoint_b_uid` | Connection.endpoint_b_id | Refactor |
| `mac` | Interface.mac_address | Refactor |
| `management_ip` / `management_address` | IPAssignment / BMC Interface Assignment | Refactor |
| `rate_bps` | Port/Interface supported/configured/oper speed | Split |
| `speed` | display projection | Derived |
| `role` | DeviceRole / PortRole / NetworkRole | Split by semantics |
| `gpu_count` | declared/expected/observed/registered counts | Split |
| `registered_device_count` | rack placement aggregate | Derived |
| `placement_coverage` | topology/readiness projection | Derived |
| `visualization_summary` | Topology projection | Derived |
| `x_mm/y_mm/z_mm` | Placement coordinates + coordinate_frame_id | Keep only if physical coordinates are proven |
| `coordinate_frame_id` | Placement coordinate frame | Keep |
| `is_full_depth` | Model/Rack physical profile | Move to correct owner |
| `depth_mm/width_mm/height_mm` | Rack or Model PhysicalProfile | Split by entity |

## 3. 迁移阶段

1. 盘点真实表、索引、外键、JSON 字段和 API DTO。
2. 建立旧字段 -> Canonical 字段映射。
3. 识别同一资产的重复记录和身份冲突。
4. 建立新表/新列及双读适配，不急于双写所有对象。
5. 对资产、型号、组件、端点、连接、Placement 进行分批迁移。
6. 生成迁移对账报告：总数、重复、孤儿关系、字段差异。
7. 对五个 Topology 页面做旧/新读取结果对比。
8. 对 Fabric/Provision 进行消费契约回归。
9. 灰度切换读取，再切换写入。
10. 保留旧字段兼容层，达到稳定期后再删除。

## 4. 必须对账的指标

- Asset 总数及按类型计数。
- SN 冲突数。
- Model 未匹配数。
- Component 数量和 parent 引用完整率。
- Interface/Port 数量。
- Cable/Connection 数量及孤儿端点数。
- RackPlacement 数量、U 位冲突数。
- GPU 声明数/预期数/实际数差异。
- 五个 Topology 页面核心字段响应差异。
- Fabric/Provision 的 asset_id 关联成功率。

## 5. 回滚

- 新旧读写切换使用 feature flag。
- 数据迁移批次可识别、可重跑。
- 回滚不删除新数据；通过切回旧读路径和兼容视图保障服务。
- 不在未备份、未对账、未验证消费者前删除旧表。
