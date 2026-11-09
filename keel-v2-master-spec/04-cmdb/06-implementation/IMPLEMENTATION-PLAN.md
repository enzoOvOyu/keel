# CMDB V2 实施计划与验收

## P0：业务证据与契约审计（Greenfield，不审查旧代码）

本项目全新开发。Codex 不检查旧仓库代码、旧数据库实现、旧 Go packages 或旧 API Handler。

只检查可作为业务证据的材料：
1. 用户提供的 Topology 五模块文档及字段清单。
2. 已确认的 Fabric 设计文档。
3. 已确认的 Kickoff/CMDB 业务需求和公开官方资料。
4. 用户明确提供的脱敏历史数据导出（若有），仅用于数据形态/迁移映射。
5. 本 Master Package 内的跨模块数据所有权和消费者契约。

交付：`ENGINEERING-FIELD-MAPPING.md`、`CONSUMER-CONTRACTS.md`、`OPEN-DECISIONS.md`。不生成旧代码 CURRENT-STATE，不扫描旧仓库，不迁移旧实现结构。

## P1：冻结 Identity & Reconciliation Contract
- 先冻结 immutable CI ID 与 scoped ExternalRef。
- 冻结 GPU UUID / DCGM / PCI BDF / MIG / Kubernetes 标识映射。
- 冻结字段级 Authority/Freshness 和 Unknown/Missing/Clear 语义。
- 冻结 planned/expected/observed/verified。
- 冻结时态关系 valid_time + recorded_time。
- 再完成 Asset/Device/Identifier、Model/Variant/Revision、Component/Slot、Interface/Port、Cable/Connection、Rack/Placement。

## P1a：冻结 Typed Model & Temporal Graph
- CI Type Registry 使用版本化 JSON Schema 描述扩展和关系策略。
- 强类型关系表保存核心字段；JSONB 只保存低频扩展。
- 建立 append-only Observation/Change Ledger 和 Outbox。
- 建立 GPU/MIG 父子关系与 as-of 查询。

## P2：冻结 Canonical Model

- Asset/Device/Identifier。
- Manufacturer/Model/Variant/Revision。
- HardwareComponent/Slot/Installation。
- Interface/Port/Transceiver。
- Cable/Connection。
- Rack/Placement。
- planned/expected/observed/verified。
- 权威数据所有者和下游消费者。

退出：ER 图、字段字典、唯一性/关系约束和旧字段映射评审通过。

## P3：后端核心领域服务

- Asset CRUD 与身份解析。
- Model Catalog 和 Model Revision。
- 型号模板 expected 结构展开。
- Component/Slot/Interface/Port。
- RackPlacement。
- Cable/Connection。
- 资产 360 查询。
- 审计和来源。
- Topology 兼容投影。

退出：通过 API 可以完整创建 H200 规划服务器、绑定型号、展开 expected 结构、绑定实际设备、建立位置和连接关系。

## P4：CMDB 前端

按 `03-frontend/CMDB-UI-UX-SPEC.md` 完成：
- 资产总览。
- 资产清单。
- 资产 360。
- 型号目录。
- 关系与位置查询。

退出：真实 API 驱动，无大规模 Mock；常见任务无需多层跳转。

## P5：集成

- Topology 五个页面继续工作。
- Fabric 引用资产/接口/端点。
- Provision 引用设备、组件和 Model Revision。
- Auto Jobs 通过 asset_id 和 profile reference 执行。
- Fleet 共享统一身份。

退出：关键下游消费者对账通过。

## P6：性能、迁移和灰度

- 全量与增量数据压测。
- 列表、详情、关系查询压测。
- 如用户提供历史数据导出，执行新旧数据对账。
- 新系统按租户/项目/部署分批启用；不做旧代码双读或无约束双写。
- 回滚演练。

## 性能基线

不要直接写“10,000 条必须 60 秒”这类未验证承诺。先记录当前环境硬件、数据库版本、数据规模、索引、并发和缓存状态，再确定目标 SLO。

至少测：
- 1k / 10k / 50k assets。
- 组件、接口、端口、连接数量按真实 GPU 服务器比例扩展。
- 批量创建/更新。
- 型号绑定与模板展开。
- 资产列表 P50/P95/P99。
- Asset 360 P50/P95/P99。
- 关系查询 P50/P95/P99。
- 5/20/50 并发读写。
- 慢查询、锁等待、CPU、内存和连接池。

## 最小端到端验收用例

1. 创建一台无 SN 的 Planned H200 Server。
2. 绑定 H200 SXM Model Variant/Revision。
3. 展开 expected CPU/GPU/NIC/Slot/Interface 结构。
4. 实际发现数据到达后绑定真实 SN/MAC。
5. expected 与 observed 数量差异可见。
6. 将设备放入 Rack 指定 U 位，检测冲突。
7. 创建 Switch Port ↔ Server Interface Cable Connection。
8. 从资产 360 查看组件、接口、连接和位置。
9. 在现有 Topology 页面查看同一资产和连接。
10. Fabric/Provision 通过同一个 asset_id 引用资产。
11. 修改设备名称不改变 asset_id。
12. 组件替换保留历史。
13. 重复批量提交不重复创建资产。
14. 大批量导入无逐条 ORM 写入和 N+1 查询。
15. 迁移失败可回滚或从检查点恢复。

## 开发纪律

- P0 只审查业务证据，不审查旧代码。
- 先冻结目标模型与 API，再按垂直切片实现后端和 UI；不要求整个 CMDB 后端全部完成后才启动任何前端工作。
- 不全仓库无差别重构。
- 不因“先进”引入微服务、图数据库或通用规则 DSL。
- 不重做 Topology 图形页面。
- 不复制 Fabric/Provision 的配置权威数据。
- 不用 Mock 掩盖 API 未实现。
- 不把全部组件和关系放进单个 JSONB。
- 每阶段交付完整可运行闭环。


GPU P0 acceptance is required before DCGM/Kubernetes adapters: input any GPU UUID and resolve the same physical GPU CI, host asset, model and current/historical aliases. Runtime allocation ingestion is read-only and does not place CMDB in scheduler write path.

## 当前 P3/P4 必须包含：项目驱动基础设施型号

在 CMDB 首版验收前贯通 Tenant Model Candidate → 类型/来源校验 → 人工审核 → 不可变 Revision 发布 → 已有型号复用与项目资产绑定。复用现有目录状态机与 UI，不另建审批产品；Global 标准服务器/GPU 种子路线保留。实现 switch Port/Breakout capabilities、rack Geometry、PDU/UPS typed profile，SN5610 与仅已知 52U 的机柜作为示例；验证 Expected 端口与精确型号引用，无实际状态/项目配置混入。对应治理 §11、OpenAPI 的 infrastructure/Breakout schemas。此任务属于主计划 P3/P4，与 GPU 专项 P0–P3 编号无关；不开发 Kickoff Agent/页面。
