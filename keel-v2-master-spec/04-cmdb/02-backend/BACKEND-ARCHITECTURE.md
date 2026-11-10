# CMDB V2 后端架构与性能标准

## 1. 技术决策

优先采用：
- Go 模块化单体（Greenfield 新代码库，按 TECHNICAL-FOUNDATION.md 的冻结版本实施）。
- PostgreSQL 作为权威存储。
- Redis 仅在测量证明需要时用于缓存。
- Kickoff 导入/投影使用 ADR-KEEL-V2-004 定义的 PostgreSQL 有界任务表/Worker；CMDB 批量命令复用该机制，不另建任务引擎或消息平台。
- Outbox 仅用于需要可靠通知下游的事务事件。
- 不先引入 Neo4j/图数据库；先用 PostgreSQL 关系、索引、递归查询和专用关系查询服务。

## 2. Go 领域模块

建议按职责组织 package，不要求每个 package 独立服务：

- `asset`: Asset、Device、Identifier、Lifecycle
- `catalog`: Manufacturer、Model、Variant、Revision、Template
- `hardware`: Component、Slot、Installation、Capability
- `connectivity`: Interface、Port、Transceiver、Cable、Connection
- `facility`: Rack、Placement
- `relationship`: 关系约束与查询
- `provenance`: 来源证据与字段来源
- `projection`: Topology/Asset360 列表投影
- `integration`: Redfish、厂商 API、Fabric/Provision 适配器
- `api`: HTTP handler / DTO / auth

避免跨模块直接访问其他模块的数据库表；优先通过领域服务或明确的 repository contract。

## 3. 写侧

写操作必须走 Domain Service：
- 单条新增/修改。
- 批量创建/更新。
- 型号绑定与模板展开。
- 组件安装/移除。
- 位置变更。
- 连接创建/断开。
- 生命周期状态变更。

事务边界：
- 单资产及其必要关系的强一致操作使用单事务。
- 大批量导入按批次/分块事务，使用 staging 和幂等键。
- 不在一个超大事务中执行整份文件的解析、AI 请求、远程 API 和所有数据写入。
- 批次提交后记录处理 checkpoint，失败可从已完成阶段恢复。

批量写入：
- COPY / staging + INSERT SELECT / UPSERT，具体根据数据类型选用。
- 批量预加载 ID 映射，禁止逐行查找外键。
- 关系构建使用批量 ID 映射，不做 N+1。
- 唯一性由数据库约束兜底，业务层提供友好冲突信息。
- 幂等键基于 source/import batch + normalized identity；重复提交不得重复创建资产。

## 4. 读侧

建立少量真实需要的查询投影：
- Asset List Projection：列表常用字段、类型、型号、位置、状态。
- Asset 360 Projection：资产基础信息、组件摘要、接口摘要、关系摘要。
- Model Catalog Projection：型号、变体、组件模板摘要。
- Topology Compatibility Projection：保持五个现有 Topology 页面读取契约。
- Relationship Query：按资产/端点查询一跳关系、有限深度链路。

投影不是第二事实源，必须可重建。先使用 SQL View/物化视图或按需查询；不要一开始为每个页面建立独立缓存服务。

## 5. 性能设计

必须先建立当前基线，分段计时：
1. 请求/文件接收（如从 Kickoff 调用）
2. 解析与标准化
3. 身份匹配
4. 型号绑定
5. 模板展开
6. 关系构建
7. 数据库写入
8. 规则校验
9. 投影刷新
10. API 查询与序列化

重点避免：
- ORM 每条记录 Create/Save。
- 每条资产单独查型号。
- 每个端口单独查设备。
- 读取详情时无限递归加载关系。
- 列表接口返回全部组件/连接。
- JSONB 全字段扫描。
- 大表无索引排序/过滤。
- 前端加载所有资产后本地过滤。

数据库要求：
- 高频外键、项目范围、资产类型、型号、SN、hostname、MAC、rack_id、endpoint_id 建立有依据的索引。
- 对历史/软删除记录使用适当 partial index。
- 资产列表采用 server-side pagination；大规模导出使用异步流式导出。
- 查询默认字段白名单，详情按 Tab/section 懒加载。
- 关系遍历必须设置最大深度、结果上限和查询超时。
- 先通过 EXPLAIN ANALYZE 和真实数据确认瓶颈再增加索引。

性能验收不预设脱离环境的绝对秒数。先用 1k/10k/50k 资产及组件、接口、连接混合数据集建立基线，再由团队确认 SLO。至少记录 P50/P95/P99、吞吐、CPU、内存、锁等待、慢查询和缓存命中。

## 6. Redfish 与发现适配

Redfish 是发现/管理接口，不是 Keel Canonical Schema。
- Redfish Adapter 将 ComputerSystem、Chassis、Processor、Memory、PCIeDevice、NetworkAdapter、EthernetInterface、Port、PowerSupply 等映射到 Canonical。
- 保存外部资源 URI、服务标识、采集时间和来源。
- 厂商 OEM 扩展放入受控 extension JSON，不污染核心字段。
- 设备未实现标准 Redfish 属性时允许缺失，不因适配不完整而虚构值。
- 发现结果先作为 observed candidate；冲突规则决定自动更新还是待确认。

## 7. 安全与权限

- 复用 Keel 现有 RBAC，不另建一套账号体系。
- 读写按项目范围和资产权限控制。
- 型号目录维护权限与普通资产编辑权限分离。
- 批量导入/退役/替换等高影响操作需明确授权。
- CMDB 不保存 BMC/SSH 明文凭证；仅保存 Secret Reference。
- 记录关键变更审计：操作者、时间、对象、字段、前后值、来源。
- API 使用分页上限、请求体大小限制、超时和速率限制。

## 8. 可靠性

- 软删除/退役，保留引用历史。
- 外键和唯一约束保障核心一致性。
- 关键批量操作提供 dry-run 预览和结果报告；不建设通用工作流。
- 对下游事件使用 Outbox，消费方按 event_id 幂等处理。
- 下游失败不回滚已提交的资产事实，记录交付失败并允许重试。
- 备份、恢复、迁移和回滚按现有平台运维标准执行。

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.


## 13. Required GPU-specific indexes and constraints
- Unique scoped external reference key (provider + provider_instance + entity_family + identifier_type + normalized_value + scope/generation as required).
- GPU UUID lookup index.
- Host CI + PCI BDF + valid-time index.
- DCGM host-engine instance + generation + entity-family + numeric ID index.
- MIG parent CI + entity family + generation + GI/CI index.
- Relationship indexes by from_ci_id, to_ci_id, relation_type, tenant/project/deployment and valid-time range.
- Runtime allocation indexes by resource_ci_id, workload_ref, tenant_ref and valid-time range.
- Use partial/unique/exclusion constraints only for relations with real non-overlap rules.

Do not partition core CI tables by default. Partition append-only observation/event tables only after measured volume and retention justify it.

### Observation intake implementation boundary (2026-11-09)

The existing bounded bulk operation validates the exact OpenAPI 3.1 schema at runtime; `scripts/generate-observation-schema.py` extracts its reference closure without inventing another schema. Producer registration binds authenticated actor, tenant, project/deployment, source, collector and permitted fields. Registrations are immutable except revocation; manual evidence requires explicit approved references. No producer is automatically enrolled from a request or an ordinary asset-update grant.

Schema 14 persists immutable batch metadata, append-only assertions and source-version conflict records. Server-computed request hashes protect replay independently of the caller's source-payload hash. COPY appends bounded items in the same transaction as the command receipt. Replays retain the original policy/result, recheck authorization, and precede active-policy validation. Cross-project references are not accepted merely because the actor has access to both projects.

The current frozen policy remains candidate-only: intake does not create physical CIs, change planned/expected facts, or emit canonical-change Outbox events. Verification assertions without an authorized verification record are rejected. Source conflicts and out-of-order assertions remain readable audit evidence for subsequent reconciliation. Adapter enrollment/verification workflows and canonical identity reconciliation are subsequent work, not silently enabled by this intake implementation. Other modules must use CMDB services, never populate these tables directly.

### Inventory reconciliation vertical slice (schema 17)

- `ObservationProducer` registration is a project-authorized Domain Service command, independent of `cmdb.assets.update`: `cmdb.sources.manage` (initial protected DL grant). The public registration command registers **only the authenticated actor's manual hardware inventory source**, exact Project/Deployment and explicitly approved evidence. It cannot enroll external adapters or grant authority by naming DCGM/Provision in JSON. Existing trusted adapter enrollment remains separate.
- Eligible inventory receipts create typed `identity_candidate` records, not physical CI. `identity_decision` is immutable, records reviewer/reason/evidence/target and references the original candidate. The existing conflict-list/decision operations expose this workflow within Asset 360, with scope checks, cursor pagination, `If-Match` and idempotent commands. Request replay reauthorizes.
- A successful human decision atomically writes physical CI/component, bitemporal Host containment, scoped aliases, decision, CI change event, Outbox and command receipt. GPU UUID is strong identity; BDF/DCGM alone cannot create a GPU. Contradictory identifiers cannot be force-merged; inaccessible matches never disclose CI details. A new runtime epoch preserves the same physical CI and closes the previous runtime alias's valid range while preserving recorded-time history.
- This first write slice handles **direct physical Host components**. It explicitly rejects nested-assembly reconciliation, physical slot placement and Host moves pending their temporal installation commands. MIG remains a dynamic-resource family and cannot enter this physical component command. Old observations remain evidence and cannot roll current state back; verified hardware facts are not overwritten. Null model input does not erase an existing known model. Expected templates remain independent and never generate actual hardware.
- Manual identity review verifies the alias association and records its evidence; hardware remains `observed`. It is not equipment acceptance and does not promote inventory to `verified`. The frozen authority policy revision is unchanged. Full verification, Expected realization/installation, nested components and resource-family reconciliation remain subsequent slices in the existing plans, not completion of GPU P0/P1 or CMDB as a whole.

### MIG generation reconciliation implementation

Use the existing Observation producer/ledger and frozen manual/DCGM/NVML field authority. Explicit human review is a CMDB Domain Service command, not an external scheduler or GPU configuration action. Serialize on physical root and GPU, validate the bounded snapshot, preload resource/parent identity maps, COPY new GI/CI rows in parent order, and close removed periods/aliases in sets. Write GPU/resource revisions, immutable review, CI events, Outbox and idempotency receipt in one transaction. New epochs require complete snapshots; partial/unknown collection cannot delete resources. Current/historical read models derive from typed periods and reviewed source assertions, not a parallel JSON facts store.

### Hardware interconnect reconciliation (schema 20)

`topology.relationship` observations remain immutable evidence. The contextual relation review command promotes only evidenced PCIe child→parent and bidirectional GPU/NVSwitch NVLink observations; it does not write cable, HCA Port, declared fabric/domain membership, planned relations or verified facts. Those relations require their typed endpoint domains. HCA may be a physical PCIe endpoint; its port identity is distinct.

Review rechecks both endpoint permissions and original producer project/deployment scope, approved evidence, active policy and If-Match of the observation anchor CI. Replay reauthorizes both endpoints. Graph mutation uses a tenant advisory transaction lock before ordered Host locks, preserving PCIe cycle validation under concurrent commands. The fact, endpoint revision events/Outbox, review and idempotency receipt commit together. Canonical NVLink endpoint ordering prevents reverse duplicates and does not impose a single-peer rule.

Source-order comparison for `topology.relationship` is per producer + subject + relation type + endpoints, not a single last-value register for all relations of a GPU. Canonical review additionally rejects older/equal-time changes to the same relationship across sources. Validity changes preserve immutable relationship identity and bitemporal periods; explicit closure retains evidence. Compare API timestamps at PostgreSQL microsecond precision. Absence, UNKNOWN and collection failure never close links.

### Network endpoints and physical connections (2026-11-10)

The Domain Service now records evidence-backed manual planned/observed Port and Interface facts. These explicit curation commands do not impersonate external Observation producers or promote facts to verified. A termination point has a stable physical parent (asset or hardware component); a component-owned HCA port is not permanently identified by its current Host. Authorization derives from the current physical owner, while periods retain the effective owner and both time dimensions.

Unknown IB Port GUID may be enriched once on the existing CI. A known GUID cannot be replaced; prior periods retain their unknown value. MAC is a scoped interface alias, not physical-port identity. An interface may map to an explicitly registered port of the same owner/component/fact layer. Configured/operational speed stays unknown until supported evidence exists; capability speeds are not runtime measurements. HCA→Port and connected_to queries project the same typed periods rather than introducing a second graph store.

Physical point-to-point connection commands lock authorized roots in order, resolve endpoints again after locking, validate compatible Ethernet/IB ports and same project scope, and atomically write identity, periods, occupancy, event, Outbox and idempotency receipt. Interface endpoints require a backing physical port. Planned and observed occupancy are separate. This cardinality applies to physical point-to-point links only, not all NVLink/IB graph edges. Explicit termination preserves history and releases occupancy; absence does not disconnect. Optional cable CI must be an authorized cable asset. No cable metadata, breakout, LAG, fabric membership or connectivity verification is invented.

### Rack placement lifecycle (2026-11-10)

The facility Domain Service implements evidenced planned/observed placement, position correction and explicit end. Both rack and device require current server-side authorization and the same supported project scope. Root locks are ordered and shared with model binding. Placement identity preserves rack, asset and fact layer; moving to a different rack ends the old relation and creates a new one. Placement changes update both root revisions, asset versions, change ledger and Outbox in the same transaction as the idempotency receipt.

Capacity is read from the rack's exact effective published ModelRevision (`infrastructure.rack_height_u`), not inferred from chassis height. Each period pins that revision and the effective device model. A known device-height mismatch requires an explicit evidence-backed exception reason. Unknown height is an explicit instance assertion, not an inferred 1U default. Planned effective times may be future; observed facts cannot claim a future observation. Position corrections must follow the current effective interval and preserve both time dimensions.

Mounted-at relationship queries, asset-by-rack filtering and rack/asset Placement lists use the same typed period store. Current authorization applies to historical reads, and both endpoints are filtered before pagination. Model rebinding cannot silently shrink capacity below occupied U or invalidate known device height without a recorded exception. Physical depth/rail/door/load checks remain not_evaluable until implemented with sufficient measured inputs; U validation is not full physical-fit or verified acceptance. Power connections, measured rack-instance geometry, rail/coordinate assertions and consumer fixed-Revision materialization remain subsequent work.

### IPAM address-space foundation (2026-11-10)

The single CMDB-owned IPAM service now registers and reads AddressDomain and Prefix through their established APIs. Domain scope is immutable tenant/project/deployment metadata validated by IAM and the Project query service; caller-supplied project/deployment must be authorized, not merely syntactically valid. Prefixes inherit that domain scope. Both mutations use existing transaction/audit/idempotency receipt infrastructure, and replay rechecks write authorization. Lists apply authorization before cursor pagination; direct domain reads support restoring the selected address space from a URL.

Go net/netip parses and masks CIDRs; PostgreSQL cidr/inet stores canonical networks and optional host gateways. Gateways must share the prefix's family and belong to its network. Exact prefixes are unique inside one address domain, not globally. Parent/child prefixes may coexist. Absent gateway remains unknown; no DHCP pool, reserved-address, VLAN/VRF configuration, utilization or connectivity state is inferred. Prefix valid_from is stored and returned, including future effective registrations.

Scope boundary: the current UI offers project/deployment domains. Tenant-wide domain operations require explicit tenant-scope IPAM grants; current public role editing accepts permission codes only at their declared scope, while IPAM codes are project-scoped. Do not silently grant tenant access or change RBAC to bypass this gap. Tenant-wide grant provisioning/sharing requires an explicit later permission-contract decision. Project/NE address-space delivery does not depend on it.

These immutable first-version records are allocation prerequisites, not IP assignments or a published IP Plan. Assignment authority/temporal versions, all-or-nothing bulk writes, draft/validate/commit, immutable CMDB/IP Plan revision publication and downstream Release recovery remain the next IPAM work package. Do not invent cmdb_revision_id or claim that successful address-space calls prove three-consumer integration.

### Fixed engineering revisions and cable enrichment (schema 25)
Capture existing authorized, temporally assigned project/deployment assets in a repeatable-read transaction. Store the immutable manifest and typed member-version references together with the idempotency receipt; use COPY for members. Historical reads recheck current engineering and asset authorization. Exact asset versions, assignment revisions, model binding periods, published model revisions, expected structures, hardware/MIG/network/placement/cable periods and observation evidence are pinned. Knowledge closure never changes captured fact content. Consumer Release validation remains the later Kickoff/consumer integration boundary; this implementation does not fabricate a published Release or IP Plan.

Cable is an existing stable cable Asset plus typed bitemporal cable_period facts. Planned and observed profiles coexist; corrections close knowledge and preserve the earlier valid-time segment. Optional length/rated speed/part number may be unknown; identifiers stay in external_ref. This increment records specifications, not a positive connector/transceiver compatibility or connectivity verification result. Asset search resolves interface MAC and physical component identifiers back to their current root asset; the CI search returns the actual matching CI. All queries filter authorization before pagination.


### Implemented: shared identity enrichment and Asset 360

Asset 360 composes existing domain readers in one read-only repeatable-read transaction; bounded sections expose continuation links. Receipt pagination pins arrival cutoff; review resolution remains current. Future configuration/allocation/software-baseline sections report unavailable with their authority, never fabricated values. CI event history exposes recorded time; engineering valid time/provenance are nullable where the existing ledger did not record them. Use typed domain temporal queries for historical facts.

Device identity uses the existing identity.external_ref Observation, candidate and human decision flow. Confirmation attaches to the existing planning CI, preserving fact/lifecycle state. Serial/service-tag scope includes manufacturer and device family across providers. Corrections preserve valid/recorded history; conflicting different CIs cannot be merged by this command. Components/runtime retain their existing identity rules. No separate SN workflow or Kickoff Agent is introduced.


### 事务连接与查询性能实现（2026-11-10）

事务中的权限查询复用传入 DBTX，避免有限池持有连接后再等待第二条连接。请求内可复用同权限范围集合；资产、项目、部署仍逐项校验，不跨请求缓存授权。资产列表使用根资产授权；搜索先解析匹配资产，最终结果继续应用租户/项目过滤。时间游标保持原协议，排序使用原生时间列。实测及限制见仓库 docs/CMDB-PERFORMANCE-BASELINE.json。


### Planning batch and pinned engineering preparation (2026-11-10)

Planning validation and creation share the existing single-asset constraints. Commit preloads project planning keys, locks keys in stable order, stages valid rows with COPY and inserts CI/Asset/pending access/version/event/outbox in sets. Receipt is transactional; successful targets are reauthorized before replay. Invalid items never create a CI. Validation success is limited to planning creation and is not scenario readiness. Published Release verification and trusted Kickoff source enrollment remain future service integrations, not caller-supplied bypass flags.

Pinned engineering reads join typed period/member references, never current effective rows. List summaries are a separate page-bounded set query after the cursor page has been selected; no HTTP/detail request per row.
