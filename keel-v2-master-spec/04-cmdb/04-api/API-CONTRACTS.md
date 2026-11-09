# CMDB API 契约设计

## 1. API 原则

- Keel V2 是 Greenfield 新代码库，统一使用 `/api/v1`；所有模块必须遵循 `06-shared-contracts/API-CONTRACT-GOVERNANCE.md`，不得沿用旧系统路径。
- DTO 与数据库实体分离。
- 所有列表 server-side pagination。
- 所有批量操作返回逐项结果。
- 资产身份与关系通过稳定 UUID 引用。
- 不把完整关系树放进资产列表响应。
- 读接口支持字段投影/详情分区加载。
- 下游按版本读取稳定快照或 revision。

## 2. 核心 API

### Assets
- `GET /api/v1/cmdb/assets`
- `POST /api/v1/cmdb/assets`
- `GET /api/v1/cmdb/assets/{assetId}`
- `PATCH /api/v1/cmdb/assets/{assetId}`
- `POST /api/v1/cmdb/assets/bulk-update`
- `POST /api/v1/cmdb/assets/{assetId}/retire`

### Model Catalog
- `GET /api/v1/cmdb/manufacturers`
- `GET /api/v1/cmdb/models`
- `POST /api/v1/cmdb/models`
- `GET /api/v1/cmdb/models/{modelId}`
- `POST /api/v1/cmdb/models/{modelId}/revisions`
- `POST /api/v1/cmdb/assets/{assetId}/model-binding`

### Hardware
- `GET /api/v1/cmdb/assets/{assetId}/components`
- `GET /api/v1/cmdb/assets/{assetId}/interfaces`
- `GET /api/v1/cmdb/assets/{assetId}/ports`
- `POST /api/v1/cmdb/assets/{assetId}/component-installations`

### Connectivity
- `GET /api/v1/cmdb/connections`
- `POST /api/v1/cmdb/connections`
- `GET /api/v1/cmdb/termination-points/{id}/connections`
- `GET /api/v1/cmdb/cables/{id}`

### Placement
- `GET /api/v1/cmdb/racks/{rackId}/placements`
- `POST /api/v1/cmdb/placements`
- `PATCH /api/v1/cmdb/placements/{id}`

### Query / Projection
- `GET /api/v1/cmdb/assets/{assetId}/overview`
- `GET /api/v1/cmdb/assets/{assetId}/360`
- `GET /api/v1/cmdb/assets/{assetId}/relationships`
- `GET /api/v1/cmdb/search`

## 3. List Query

支持：
- `q`
- `asset_type`
- `manufacturer_id`
- `model_id`
- `lifecycle_state`
- `project_id`
- `rack_id`
- `fact_state`
- `cursor` / `limit`（默认 50，最大 200）
- `sort` / `order`

限制：
- 统一使用 cursor/limit；禁止 page/page_size/offset 与 Cursor Pagination 混用。
- 不允许任意 SQL 字段排序。
- 搜索字段白名单。
- 默认只返回列表必要字段。

## 4. 批量操作响应

批量操作应返回：
- `batch_id`
- `accepted_count`
- `succeeded_count`
- `failed_count`
- `items[]`：item_id、status、error_code、message
- `next_cursor`、`has_more`；大结果集的批量结果也必须分页。

支持幂等键 `Idempotency-Key`；相同 key 和相同 payload 重放不重复创建。

## 5. 错误格式

使用全平台统一错误 envelope `{code, message, details, request_id}`；逻辑字段至少：
- code
- message
- field_errors[]
- conflict_refs[]
- request_id

冲突错误必须返回可定位对象，不只返回“数据冲突”。

## 6. 领域事件

只为真实跨模块集成发布事件：
- AssetCreated
- AssetUpdated
- ModelBindingChanged
- ComponentInstalled
- ComponentRemoved
- PlacementChanged
- ConnectionChanged
- AssetRetired

事件至少包含：
- event_id
- event_type
- occurred_at
- asset_id / entity_id
- project_id
- revision
- change_summary

通过 Outbox 保证提交与事件发布一致；消费者按 event_id 幂等。不得在事件中传输大对象完整快照。

## 7. IPAM API（唯一权威写入服务）

IPAM 由 CMDB/platform data domain 提供，Kickoff Fabric 场景是导入/补录入口，Fabric 是下游消费者。

资源：
- `GET /api/v1/ipam/address-domains`
- `POST /api/v1/ipam/address-domains`
- `GET /api/v1/ipam/prefixes`
- `POST /api/v1/ipam/prefixes`
- `GET /api/v1/ipam/assignments`
- `POST /api/v1/ipam/assignments`
- `POST /api/v1/ipam/assignments/bulk`
- `PATCH /api/v1/ipam/assignments/{assignmentId}`
- `POST /api/v1/ipam/assignments/{assignmentId}/release`
- `GET /api/v1/ipam/interfaces/{interfaceId}/assignments`

IPAM assignment 必须关联：
- tenant_id / project_id / deployment_id（按作用域）
- address_domain_id（唯一性域，可关联 VRF 或独立网络域）
- interface_id（允许 Planned Interface）
- ip_address / prefix_length / address_family
- assignment_state: planned / reserved / assigned / released
- fact_state: planned / observed / verified
- source_import_id / provenance_ref / revision_id

规则：
- IP 不直接绑定根 Server Asset，必须绑定 Interface/Planned Interface。
- 唯一性在 address_domain_id + address_family + normalized_ip 范围内检查；anycast/shared IP 必须显式建模为共享用途，不能靠绕过唯一约束。
- MAC 是 Interface 身份/观测属性，不是 IPAM 主键。
- IP 规划允许在 MAC 未发现时绑定 Planned Interface。
- IPAM 写入与批量冲突检查必须事务化；批量响应逐项返回冲突对象。
- Fabric 读取已发布的 IP Plan revision，不建立第二套可写 IPAM。

## 8. 下游消费

Topology/Fabric/Provision 不读取 CMDB 前端 API，也不直接访问数据库。通过领域 API 或现有服务契约读取：
- 稳定 asset_id。
- 相关 component/interface/connection。
- model revision。
- 数据 revision。
- 来源/事实状态（需要时）。
- schema version。

Fabric 和 Provision 的配置权威仍属于各自模块；CMDB 只提供资产事实和引用。

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.


## 12. IP Plan revision commit support
In addition to individual assignment endpoints, define:
- `POST /api/v1/ipam/plan-drafts`
- `GET /api/v1/ipam/plan-drafts/{draftId}`
- `POST /api/v1/ipam/plan-drafts/{draftId}/validate`
- `POST /api/v1/ipam/plan-drafts/{draftId}/commit`
- `GET /api/v1/ipam/revisions/{revisionId}`

`commit` is transactional and idempotent. It returns `ip_plan_revision_id`, counts and item-level failures. Kickoff then publishes a Network Input Release referencing that exact revision. Drafts are not visible as active assignments to Fabric until included in a published release.


## 13. CI identity and project association APIs
- `GET /api/v1/cmdb/ci/{ciId}`
- `GET /api/v1/cmdb/ci/{ciId}/external-refs`
- `GET /api/v1/cmdb/identity/lookup?identifier_type=&value=&scope_ci_id=`
- `GET /api/v1/cmdb/identity/conflicts`
- `POST /api/v1/cmdb/identity/conflicts/{conflictId}/decision`
- `POST /api/v1/cmdb/observations/bulk`
- `GET /api/v1/cmdb/ci/{ciId}/history?valid_at=&known_at=`
- `GET /api/v1/cmdb/ci/{ciId}/relationships?valid_at=&known_at=&cursor=&limit=`
- `GET /api/v1/projects/{projectId}/cmdb/assets` (authorized project association projection)
- `POST /api/v1/cmdb/ci/{ciId}/project-assignments`
- `POST /api/v1/cmdb/ci/{ciId}/project-assignments/{assignmentId}/close`

All project assignment writes are temporal and audited. A physical CI is Tenant-owned; project membership is represented by `project_ci_assignment`, not a mutable project_id on the CI row.
