> **Executable contract:** `contracts/openapi/cmdb.yaml` is the machine-readable HTTP API authority for this module. This Markdown explains domain intent; when a route/schema detail differs, resolve the discrepancy explicitly before implementation and update both, with OpenAPI remaining the wire-contract source.

# CMDB API 契约设计

## 1. API 原则

- Keel V2 是 Greenfield 新代码库，统一使用 `/api/v1`；所有模块必须遵循 `contracts/governance/API-CONTRACT-GOVERNANCE.md`，不得沿用旧系统路径。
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

IPAM permission codes: `cmdb.ipam.read` and `cmdb.ipam.manage`; both are registered in `02-login-admin-rbac/permission-catalog.json`.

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

### Creator-pending assignment authorization (user-approved 2026-11-09)
`POST /cmdb/assets` keeps its frozen body and tenant ownership semantics. A project-authorized creator may create an unassigned asset using the authenticated session's validated project/deployment context and `cmdb.assets.create`. Store creator and original authorization context as pending-access metadata, not CI ownership. Until its first assignment, only that creator with still-valid original create permission may access it; do not expose it to other project members. Assignment requires authorized target project/deployment and source access. Successful assignment consumes pending access permanently; closing an assignment never restores creator access. Other access uses explicit authorized temporal associations (or an explicit tenant-scoped CMDB grant), never platform-admin identity alone. Recheck authorization before idempotent replay; revoked access cannot retrieve stored results. This rule changes no request/response fields or operation IDs.


## 14. Three consumer-specific CMDB fact projections (CMDB-owned read APIs)

The OpenAPI contract exposes three read-only projections:
- `GET /api/v1/cmdb/projects/{projectId}/topology-input`: planned/expected assets, component/slot/interface/port identities, rack placements and physical connection facts for the exact CMDB revision referenced by Kickoff Topology Release. Topology owns graph layout, trace, matrix and lifecycle-stage aggregation.
- `GET /api/v1/cmdb/projects/{projectId}/fabric-input`: devices, interfaces (MAC nullable), physical connections and IP assignments for the exact Kickoff Network Input Release / IP Plan revision. Fabric owns Blueprint/Intent/ConfigBuild/ChangeSet; CMDB only supplies facts and IPAM.
- `GET /api/v1/cmdb/projects/{projectId}/provision-input`: assets, model revisions, expected/observed hardware, interfaces and identity refs for the exact Kickoff Provision Input Release. Kickoff owns resolved target profile references; Provision owns discovery/install execution.

These APIs do not create or manage Kickoff releases. Each consumer must pass exact release/revision references; CMDB returns revision/hash metadata and never silently mixes current data into a pinned snapshot.


## 15. 三场景 CMDB 投影字段边界

- Topology：返回空间层级、CI/型号、Expected Component/Slot、Observed Component、Interface/Port/TerminationPoint、RackPlacement、Cable/Connection、事实状态和来源。图布局、连线路由、Trace 算法由 Topology 自己负责。
- Fabric：返回设备/型号/角色、接口（MAC 可空）、物理连接、Address Domain/Prefix/IP Assignment，以及项目资料中已存在且有证据的 VLAN/VRF/VNI/ASN/BGP/QoS 等输入事实。Blueprint/Intent/Plane/Tier/配置编译由 Fabric 负责。
- Provision：返回资产/型号、预期与实际硬件、接口、已观测 BIOS/BMC/GPU/NIC/DPU 固件、OS/Driver/CUDA/OFED/DOCA 等事实。目标镜像、目标版本、兼容性决策和最终目标配置由 Kickoff Provision Release / Provision 负责。

CMDB 只返回自身拥有的事实与固定 revision/hash；不创建或发布 Kickoff Release，不替代 Topology/Fabric/Provision 的业务对象。

## 16. V1.1 executable consumer contract (supersedes earlier wire examples)

The sole editable HTTP source is `contracts/openapi/cmdb.yaml`; repository `contracts/openapi/cmdb.yaml` is a reference-only entry included by the platform root. `Cmdb*` schemas and `cmdb*` operationIds avoid collisions with IAM/AI. Generate both clients; parsing YAML or bundling alone does not pass acceptance.

CMDB API acceptance is shared engineering facts for **Topology / Fabric / Provision**, not five UI pages. Consumers reuse canonical DTOs; they may not rename a Port CI into an Interface CI or infer missing actual facts. IDs such as asset_id/interface_id are typed aliases of ci_id, not separately generated keys. UUID equality and endpoint ownership are domain/database invariants.

### Exact revision acquisition and reading
1. Kickoff calls `POST /api/v1/cmdb/revisions` after reviewed domain writes. Request supplies project/deployment, valid_at and source revisions; optional asset_ids restrict the authorized set. An omitted asset set means all authorized assignments within that scope at valid_at. Response is an immutable manifest, not a Release.
2. Capture in one repeatable-read transaction: server determines known_at, temporal assignment membership, canonical fact versions, model revisions and IP revisions; stores manifest/member references and snapshot hash before responding. Do not equate per-CI revision numbers with a project-wide revision.
3. `GET /api/v1/cmdb/revisions/{revisionId}` returns that manifest. A pinned version is retained while any Release references it. No mutation of old manifests. Referenced model revisions and observation versions remain addressable. Unknown revision returns 404, never current/latest.
4. Kickoff publishes its own immutable Release referencing this revision and asset-set hash. For network plans use the exact CMDB/IP revision pair returned by plan commit. A later identity, model, project assignment or observation change creates a new revision, never changes an old Release.
5. All three `/cmdb/projects/{projectId}/*-input` reads require `kickoff_release_id`, `cmdb_revision_id`, and one `section`. Validate the published Release via Kickoff's published query service: type, tenant/project/deployment, asset set and revision must match. Failure is RELEASE_NOT_PUBLISHED / RELEASE_REVISION_MISMATCH; absent dependency service is unavailable, never bypass validation.
6. One section per page: `items`, `next_cursor`, `has_more`, optional affordable `total`. Cursor binds actor-visible tenant/scope, Release, CMDB revision, section, limit, stable last ID. A changed binding returns CURSOR_SCOPE_MISMATCH/409. Do not paginate several independent arrays with one cursor. No unbounded nested interfaces/components. The root snapshot hash describes the complete immutable revision, not the page bytes; generated_at is retrieval time.
7. Current permission checks still apply to historical reads. Revoked project access never becomes accessible by supplying an old Release. Tenant is always from authenticated context. A snapshot cannot reveal another project's association metadata.

### Commands, observations and recovery
- Ordinary browser HTTP uses the existing keel_session cookie and X-CSRF-Token for writes. Internal adapters call the domain service with authenticated producer/tenant/project context; no new JWT authentication architecture is introduced.
- Idempotency is scoped by tenant + authenticated actor/producer + operation + key. Store normalized request hash and original result in the same transaction as domain change/outbox; same key/different request is 409 IDEMPOTENCY_CONFLICT. Replay resolution precedes stale If-Match checks.
- `POST /cmdb/observations/bulk` is a bounded synchronous receipt (200, max 200), not an unqueryable 202 job. It returns accepted/candidate/conflict/historical/rejected/duplicate per item and the authority policy revision; accepted observation is not automatically verified fact. Invalid/untrusted request fails before any writes; valid batches can report item rejection without claiming total success.
- `field_path` selects a frozen typed field group. It is not arbitrary JSON Patch. Source+collector are verified against the authenticated producer. Authority, locks, provenance and event ordering rules are in the field matrix; model binding, project assignment, planned facts and IP allocation are not observation-writable.
- IP direct bulk create is all-or-nothing; use draft/validate/commit for publishable plans. Create/PATCH requests carry at most 200 entries; larger plans are assembled in the same draft through stable item_id upserts and explicit removals. Omitted items remain unchanged. PATCH uses If-Match and expected_revision and invalidates validation; commit is atomic for the complete draft, not one page. Committed drafts are immutable.
- Commit revalidates under transaction/database constraints; on any conflict no assignments, revision or outbox are committed. 409 details.ipam_conflicts identifies item/address/domain and conflicting assignment/interface. Success has failed_count=0 and records draft → IP revision → CMDB revision atomically.
- If commit response is lost, retry the same key or GET draft; it returns committed ip_plan_revision_id. GET IP revision is typed and cursor-paged. If Kickoff publication fails, retain committed facts, retry the **same publication** with its original idempotency key and exact version pair. Never rerun allocation or roll back committed facts merely because publication failed. Fabric only reads a published, matching Release. Changed plan needs a new draft/revision/Release.

### Wire mappings and non-goals
- `kickoff_publish_id` in old text maps to `kickoff_release_id` in the CMDB projection and `release_id` in Kickoff's envelope; no separate publication UUID. `cmdb_revision_id` maps to `cmdb_revision.revision_id`. `network_plan_revision_id` in V1 is the exact `ip_plan_revision_id`; do not generate another ID.
- `source_snapshot_hash` is the referenced CMDB manifest hash and equals `cmdb_revision.snapshot_hash`; asset_set_hash/device_set_hash are the hash of sorted selected Asset CI IDs, not hashes of a page. Hashes use SHA-256 over the documented canonical snapshot manifest (stable key order, sorted member tuples; no retrieval timestamps).
- address_family is `ipv4|ipv6`; address_usage is `unicast_exclusive|anycast_shared|multicast` in create/read/consumer payloads. A shared group is mandatory for anycast; it does not authorize arbitrary reuse.
- GPU generation/epoch/source_sequence are opaque strings. Value states are VALUE/UNKNOWN/NOT_OBSERVED/EXPLICIT_CLEAR/SOURCE_UNAVAILABLE. No payload omission is interpreted as clear.
- Topology owns stage aggregation/layout/trace; CMDB input does not duplicate these APIs. Fabric owns Intent/ConfigBuild; Provision/Kickoff owns target profile, image digest, compatibility and resolved target configuration. Such consumer-owned fields must not be added back to CMDB projections.

This freezes contracts, not a claim that runtime endpoints, SQL migrations or future consumer products have already been implemented. Implementation acceptance must prove the negative cases as well as successful reads.

### Model catalog read projection (2026-11-09)

`GET /api/v1/cmdb/catalog` (`cmdbListCatalog`) is the typed read projection for the catalog list, not a new fact authority. `CmdbCatalogEntry` joins a model, its readable manufacturer, optional Variant and that Variant's exact latest Revision; models without Variants remain visible. Revision summaries include state, source title/count and four template counts. Cursor filters are `q`, `catalog_scope`, `state`, `model_id`; `state=published` returns the most recently published revision per variant, even when a newer draft exists. Other state filters apply to the latest revision. Historical published component references are selected through the existing model Revision list with `state=published`, then stored by exact revision ID.

`asset_count` counts currently bound assets across revisions of the row's Variant, under the caller's authorized tenant and active project/deployment context. `asset_count_scope` explicitly reports `project`, `authorized_tenant`, or `no_tenant_context`; the last returns null counts, never global totals. The cursor binds filters and authorization context. Asset drilldown uses the existing authorized asset list with `model_id`; it is a model-wide list, not a claim that all assets use the selected detail Revision. No completeness percentage or hardware capability is inferred from template counts.

The OpenAPI source is `contracts/openapi/cmdb.yaml` in this design package; generated Go/TypeScript schemas and executable payload cases cover this addition. Existing operations, consumer projections and schemas remain unchanged. This adds no database schema or independently maintained catalog cache.

### Project-driven candidate and typed profile additions

`POST /cmdb/models/{modelId}/revisions` accepts optional `initial_state=draft|candidate`, authorized `origin_project_id` for tenant revisions, and readable `based_on_revision_id`. Existing exact revision reads carry these references. Candidate validation uses the existing paginated `/preview` operation, including field evidence and typed-profile checks; `submit_review` performs the same blocking checks and `publish` requires human confirmation, evidence approval and pending_review for candidates. No autonomous Agent publication endpoint is introduced.

`CmdbModelSpecification.infrastructure` and `CmdbPortTemplate.breakout_modes` are shared by exact Revision reads and existing consumer model snapshots; no consumer-local copy or latest lookup is allowed. Breakout alternatives describe capability, not configured ports. Rack geometry is an immutable model profile consumed through the pinned ModelRevision. Bind only published compatible categories; an explicitly unknown legacy category preserves existing bindings. Consumers must preserve optional typed fields and source template references. Runtime Topology/Fabric/Provision endpoint completion remains tracked independently from this catalog addition.

Model extension registration uses `GET/POST /cmdb/model-extension-schemas`, the same Global/Tenant catalog permissions and cursor/idempotency conventions. Responses identify an immutable schema version. A model specification may pin `extension_schema_id` and supply `extensions`; values must satisfy that readable schema and field-level evidence coverage. Global revisions cannot reference tenant-private schemas or based-on revisions. A new schema/version does not reinterpret existing model data. Rack profile capacity uses the established `rack_height_u` name.

### 2026-11-09 — Catalog type ownership and configuration editing

`CmdbModel` and `CmdbModelCreate` now require `model_type` (`CmdbModelType`). It owns configuration classification and must be preserved by consumers; manufacturer is independent. `CmdbInfrastructureProfile.category` additionally supports baseboard and rack_scale_system. PUT on the existing model/revision resource replaces only draft/candidate contents using `CmdbModelRevisionCreate`, If-Match and Idempotency-Key; published/deprecated revisions are immutable, and the variant identity cannot change. Go/TypeScript clients and fixtures are updated from the authoritative OpenAPI, not hand-maintained types.

### Inventory review API increment (schema 17)

OpenAPI `contracts/openapi/cmdb.yaml` remains authoritative:

- `GET /cmdb/observation-producers`: own actor's sources in an authorized exact project/deployment; cursor page. `POST` registers a manual `hardware.inventory` source with explicit evidence approval and `cmdb.sources.manage`; never enrolls an external adapter. Producer identity/grants are immutable.
- `GET /cmdb/assets/{assetId}/observations`: direct-Host hardware observations, original assertion/provenance/status plus separate resolution, candidate and resolved-CI references. No unsupported observation is represented as accepted.
- `GET /cmdb/identity/conflicts`: requires `asset_id`, supports status/cursor; returns only eligible inventory candidates and authorized scoped matches. `POST .../{conflictId}/decision`: revision 1 → immutable decision/revision 2, nonempty reason and evidence; acceptance must reference the observation evidence. `separate_ci` creates a genuinely new physical CI; `same_ci` requires the unique exact match and an authorized existing physical component; `reject_candidate` preserves the original observation. Same-key replay reauthorizes and returns the original receipt; another decision fails 412.
- Explicit newer epochs preserve CI identity and temporal history. Physical GPU prefers GPU UUID; serial plus explicit physical Host context is secondary evidence requiring human review. Runtime/position identifiers alone are insufficient. Source conflicts, historical assertions, unknown values, MIG/resource-family facts, nested components, installation/Host moves and verified-fact replacement cannot be silently materialized through this command.
- Canonical inventory is available through existing components, GPU identity and relationship projections after review. This increment does not claim immutable cross-module snapshot/Release export, Expected realization, or consumers themselves are implemented.

### Relationship workspace filtering

`GET /cmdb/ci/{ciId}/relationships` accepts optional `fact_state` using `CmdbFactState`. Filtering happens before pagination and is included in the cursor scope. Omission returns all authorized relationship facts. Current implementation returns physical `component_of` periods; absent planned/expected/verified rows remain empty, never synthesized. `valid_at`/`known_at` and current endpoint/Host authorization remain enforced.

### Hardware composition commands (2026-11-10)

- OpenAPI is authoritative for asset-scoped `component-expectations`, `component-realizations`, `slots`, and `component-installations`. Read lists use cursor pagination and valid_at/known_at; write commands require asset If-Match, CSRF, idempotency and `cmdb.assets.update`, and reauthorize on replay.
- Realization explicitly associates a reviewed physical component with one Expected row of the current binding. Match Host, component type and exact component model when specified; enforce quantity and temporal exclusivity. `unlinked_count` means unconfirmed correspondence, not missing hardware. Closing preserves the hardware CI and bitemporal history. Model rebinding ends old realization at effective_at; no implicit transfer to new Expected identities.
- Physical slots are evidenced single mounting positions, independently registered as CIs. Grouped Expected slot capacity does not create a physical slot. Slot parent may be the Host or an actual component of that Host. Existing installation POST supports observed, evidence-backed installation/replacement, exact current occupant confirmation, and explicit removal. Read responses include authorized names; UUIDs remain stable identifiers. Installed_at cannot precede the recorded physical slot or be in the future.
- Installation changes slot/parent periods, component revision/event, root revision/event, audit and receipt atomically. Exclusive slot/component occupancy, same Host/type and containment-cycle rules apply. Replacement/removal does not delete or automatically retire the displaced CI. These commands do not configure hardware, move between Hosts, or declare verified acceptance.

### MIG observation reconciliation (2026-11-10)

- Reuse `POST /cmdb/observations/bulk` with the frozen `gpu.mig_hierarchy` payload and field authority policy. Manual producer registration may explicitly request `field_paths: [gpu.mig_hierarchy]`; omitted fields retain the inventory-only default and existing producers are not broadened. Requires `cmdb.sources.manage`, approved captured evidence and the existing project/deployment boundary. No collector is automatically enabled.
- `GET /cmdb/gpus/{gpuId}/mig-resources` exposes cursor-paged typed resources, configuration generation, observed time, provenance, observed fact state, valid/known-time and current GPU revision. Unknown hierarchy is distinct from an explicitly reviewed empty snapshot.
- `GET /cmdb/gpus/{gpuId}/mig-observations` exposes immutable candidates and review results. `POST .../mig-observations/{observationId}/review` requires physical GPU If-Match, CSRF, idempotency, reason and the original source evidence; accept/reject is explicit. Acceptance rechecks producer status, project/physical GPU authorization and active immutable authority revision.
- First/new generation requires a complete snapshot. A partial same-generation snapshot only adds confirmed resources and never removes absent children. Complete replacement closes old temporal resources/aliases; previously closed generations/identities cannot be reopened. Older/equal-time assertions cannot roll back current facts. Profile/parent/family/IDs/generation of a resource are immutable; reconfiguration uses new resource CIs.
- GI identity is GPU + generation + GI; CI identity adds parent GI + CI number. `lookup` keeps `matched_ci` as the dynamic resource and returns its physical GPU/Host/model via `gpu`. Historical alias copies remap CI parent alias references to the corresponding GI historical row. Numeric IDs alone are never global identities.

### Hardware relation evidence review (2026-11-10)

OpenAPI adds `GET /cmdb/ci/{ciId}/relation-observations` and `POST /cmdb/ci/{ciId}/relation-observations/{observationId}/review`. The candidate is anchored at its from_ci_id. The existing Observation bulk operation and typed `CmdbRelationObservation` remain the capture contract. Manual producer registration may explicitly authorize topology.relationship; existing registrations are not broadened. Review requires anchor CI If-Match, CSRF, Idempotency-Key, decision, reason and original evidence_ref; the response contains observation_id, resolution and ci_revision.

Existing `GET /cmdb/ci/{ciId}/relationships` now returns typed interconnect facts alongside containment. For an asset anchor it also includes authorized hardware interconnects of that Host, pinned to the same valid_at/known_at pair and cursor. Stable relationship_id is retained across period changes; optional authorized display labels are presentation only. attributes.technology and nullable attributes.bandwidth_bps expose captured engineering attributes, not metrics. Both endpoints are permission-filtered before pagination. This is not the implementation of fixed CMDB Revision/consumer manifests; those remain a separate required integration milestone.

GPU UUID identity lookup reads the same authorized as-of PCIe/NVLink periods for its immediate relationship context; it does not maintain a second GPU relationship store. This adjacency context does not recursively expand a topology graph.

### Port / Interface curation and physical connection lifecycle (2026-11-10)

OpenAPI adds `cmdbRecordPort`, `cmdbRecordInterface`, `cmdbRevisePort`, `cmdbReviseInterface` on asset-scoped ports/interfaces; PUT keeps the endpoint CI and returns 200. Commands require root asset If-Match, CSRF and Idempotency-Key, explicit valid_from/evidence_ref and planned/observed fact_state. Port capability arrays may be empty (unknown), never inferred configured/operational speeds. Known IB GUID is immutable; null GUID may be enriched on the same CI. Interface read results include nullable port_id/port_name; names are display labels, not identity keys.

Existing endpoint and connection GET operations accept valid_at/known_at, with both dimensions pinned into cursor pagination. Existing `cmdbCreateConnection` is implemented for evidenced physical point-to-point links; valid_from and nonempty source_ref are required. Interfaces need a registered backing port. The additive `cmdbCloseConnection` operation requires connection If-Match, valid_to and evidence_ref. Optional cable remains null if unknown; unsupported arbitrary attributes are not accepted as canonical facts. Stable connection IDs, physical port IDs, owner IDs and authorized display labels are returned. Both endpoint scopes (and cable, if present) are checked before listing/mutation/replay. These reads share the relationship projection; fixed Revision and three-consumer integration remain a separate milestone.

### Rack placement curation and query increment (2026-11-10)

The existing `cmdbCreatePlacement` and `cmdbUpdatePlacement` operations are implemented. Create requires valid_from/evidence_ref and planned/observed state; PATCH requires placement If-Match, Idempotency-Key and evidence/effective time. Optional height_exception_reason documents a known device-height override; PATCH omission retains it and an empty string explicitly clears it, subject to height validation. Endpoint identity/fact layer cannot be changed with PATCH.

Added `cmdbClosePlacement` (explicit valid_to/evidence_ref, placement If-Match/idempotency), `cmdbListAssetPlacements`, and `cmdbGetRackGeometry`. Rack/asset lists support valid_at, known_at, fact_state and cursor pagination; geometry reads the precise effective ModelRevision, returning null when unregistered. Placement reads add authorized names, pinned rack/device revisions, capacity, height exception, U validation and explicit dimension_evaluation=not_evaluable. `rack_id` asset filtering now queries current placement facts across layers; it does not replace historical placement queries. `mounted_at` in the common relationship query reads the same periods. Existing Topology Placement schema references inherit additive fields, but fixed CMDB Revision consumer execution remains unimplemented until its dedicated integration milestone.

### Address-domain / prefix runtime increment (2026-11-10)

Implemented `cmdbListAddressDomains`, `cmdbCreateAddressDomain`, `cmdbListPrefixes`, `cmdbCreatePrefix`. Added `cmdbGetAddressDomain` for authoritative selection/URL restoration. Domain reads add scope_type, description and created_at; prefix reads add nullable gateway_ip, valid_from and created_at so written facts are not hidden from users. Generated Go/TypeScript clients remain the source-derived clients.

Domain mutations validate scope shape and actual engineering grants; prefix writes inherit the selected domain's authorization. A tenant-wide domain is never authorized by a project grant. List cursors bind authenticated actor/tenant, grants, filters and page size. Prefix creation canonicalizes host bits; duplicate canonical CIDR within a domain returns IPAM_PREFIX_EXISTS/409, malformed CIDR or wrong-family/out-of-prefix gateway returns 422. Unknown gateway remains null. Empty gateway input is treated as unregistered, not a generated network+1 address. Same-key retries return the original identity after reauthorization.

Current UI and usable role baseline target project/deployment address spaces. Tenant-wide IPAM grant provisioning is not provided by the current public role-management contract; retain explicit denial until that permission-contract gap is resolved. Allocation, anycast group authorization, network-profile reservation checks, IP Plan commit and fixed Revision/Release consumption are still pending, not silently implemented by these registration APIs.

### Implemented Revision capture, cable profile and search operations
Existing POST /cmdb/revisions and GET /cmdb/revisions/{revisionId} now capture/read the immutable manifest. Scope comes from authenticated tenant and checked project/deployment grants. No Release endpoint is simulated; three consumer projection endpoints retain their published Release preconditions for later integration.
GET /cmdb/cables/{id} supports fact_state/valid_at/known_at; PUT on the same path records/corrects planned or observed specifications using asset If-Match, idempotency and evidence. Returned cable profiles include optional temporal fields, revision and part_number. Missing profile returns CABLE_PROFILE_NOT_FOUND; no observed profile silently substitutes planning when a fact layer was requested.
GET /cmdb/search implements authorized CI/name/identifier/model search with cursor pagination. Asset list search additionally maps interface MAC/component aliases to their current root asset, keeping MAC off the Asset identity.

### 批量型号绑定实现补充（2026-11-10）

`POST /api/v1/cmdb/assets/model-bindings/bulk`：权威请求为 OpenAPI `CmdbBulkModelBindingCreate`，包含 `model_revision_id`、可选 `reason`、1–200 项 `asset_id/revision`。使用 Idempotency-Key；每项 revision 是该资产的乐观锁版本。授权失败拒绝请求；预期领域/版本冲突按项返回 `CmdbBulkResult`，成功项保留，失败项不产生绑定。重试失败项前重新读取资产版本，使用新的请求幂等键；原请求同键重放返回原批次结果。每项沿用单资产绑定、预期结构、事实历史与事件规则；未知内部错误整批回滚。

### 外部身份双时态查询（2026-11-10）

GET `/api/v1/cmdb/ci/{ciId}/external-refs` 支持 OpenAPI 可选 `valid_at` / `known_at`。任一提供时按双时态切片过滤，省略的另一时间默认为当前；分页固定该时间对。两者均省略时保留全部历史语义。当前权限始终复查；历史不是授权快照。此能力不代表设备级到货身份登记已经实现。

### 资产工作区与固定版本读取（2026-11-10）

- 已有 `POST /cmdb/assets/bulk-update` 沿用单资产字段规则；每项必须带当前 revision，否则该项返回 REVISION_REQUIRED。全目标授权后，预期领域/版本冲突按项回滚；成功项与批次幂等回执同事务，意外错误整批回滚。
- 已有 `GET /cmdb/assets/{assetId}/overview` 返回当前一致快照的真实数量；组件为已登记 observed/verified 物理 CI，预期数量为当前绑定模板 quantity 之和，接口与连接为当前有效记录。连接数复用双方端点和线缆可见性。
- 新增 `GET /cmdb/revisions/{revisionId}/assets` / `cmdbListRevisionAssets`，返回 `CmdbRevisionAssetPage`；精确资产/型号绑定/归属、原 snapshot reference、游标分页。当前授权不可由历史快照替代；缺失 Revision 返回 404，无 latest fallback。本接口供编制和事实读侧使用，不替代执行消费者的 Release 校验。


### Asset 360 and shared identity enrichment implementation

GET /cmdb/assets/{assetId}/360 returns typed bounded sections, exact read cut and continuation links. GET /cmdb/ci/{ciId}/history returns actual change-ledger entries; valid_from/provenance are nullable, and valid_at filtering is rejected when engineering effective time was not recorded. GET asset observations supports field_path=all and a cursor-pinned receipt known_at cutoff; receipt acceptance and current human resolution are separate.

Identity keys/external refs include optional manufacturer_id. Root asset serial/service-tag confirmation requires it; lookup may filter it and never treats an unscoped serial as globally unique. Manual producer registration explicitly permits identity.external_ref. Existing identity decisions confirm the original asset or reject the candidate. Returned manufacturer_name is a catalog display label, not an identity key. OpenAPI and generated Go/TypeScript remain authoritative.


### Implemented retirement and pinned catalog reads

POST asset /retire records an immutable reason and effective time with If-Match and idempotency; it preserves identity/fact state and does not end physical relationships. Future scheduling is unsupported. GET revision /model-revisions and /external-refs resolve exact manifest members for engineering preparation. Pinned model contents exclude mutable catalog state; alias knowledge closure after capture is not returned as snapshot content. These endpoints do not bypass the published Release requirements on execution consumer APIs.


### Asset workbench bulk commands

POST /cmdb/assets/retire/bulk and /project-assignments/bulk accept 1–200 asset_id/revision items and return CmdbBulkResult. Both reuse the single-item Domain Service rules. Authorize every source asset and destination scope before mutation/replay; sorted locks, per-item savepoints and transactional idempotency preserve successes. Assignment consumes creator pending access only on success; no automatic transfer or identity/lifecycle promotion.


### Kickoff authoring preparation operations (2026-11-10)

- POST `/api/v1/cmdb/assets/validate` and `/bulk-create` take `CmdbPlanningBatch`: authorized project/deployment, 1–200 stable item IDs and planned asset keys, typed existing AssetCreate fields. Validation is advisory; commit reruns it under planning-key locks. Response carries versioned creation-rule results and per-item commit results. Same-key replay returns the stored receipt after reauthorization; a different batch cannot silently reuse/merge another planned asset. Creation preserves creator-pending access; temporal assignment remains explicit. Manual planning evidence only until trusted Kickoff source enrollment is implemented.
- GET `/api/v1/cmdb/assets/{assetId}/relationships` uses the same authorized typed relationship query as the CI endpoint.
- GET `/api/v1/cmdb/revisions/{revisionId}/engineering` exposes pinned typed components, realizations, slots, interfaces, ports, placements, cables, connections, supported relationships and expected-component status. This is an authoring read, not a substitute for the three Release-bound consumer operations. The latter still require Kickoff published Release verification. Components in older manifests without captured labels fail explicitly instead of reading mutable names.
- Asset list optional summaries include model/configuration names, non-ambiguous current SN/verification state, registered/expected counts and authorized placement facts. Missing model means expected quantity unknown. These live summaries are not silently attached to fixed historical asset responses.

## Model Catalog API 1.2.0 — frozen backend baseline (2026-11-15)

This section records the completed catalog backend review and supersedes the earlier nine-value classification description. The authority is still `contracts/openapi/cmdb.yaml` (which references the existing design-package OpenAPI); no parallel catalog API, classification field or asset store is introduced. Model Catalog is the owner; other consumers must regenerate their clients and handle the expanded **existing `model_type`** enum.

### Type and field mapping

`Manufacturer → ProductModel(model_type) → ModelVariant(entity_scope) → ModelRevision` stays unchanged. The finite vocabulary is the existing device categories plus the Canonical Model's actual component/interconnect categories. Classification is never inferred from names, GPU marketing names or network roles.

| model_type | Configuration scope | Principal specification / structure | Consumer semantics |
|---|---|---|---|
| server | server_system | System dimensions/U/power; CPU/GPU/DIMM/NIC/HCA/etc Expected templates and interfaces | Complete server, not a GPU product |
| switch | switch_system | ASIC, switching capacity, power/airflow; real expected port names, cage connectors, speed sets and conditional Breakout | Role and project network settings remain project facts; documented control CPU/DIMM are allowed |
| rack | rack | Usable U, external dimensions, mounting/rail geometry, depth/load limits | Capacity-only generic templates remain explicitly incomplete for physical geometry |
| gpu | gpu_component | Per-GPU memory/form factor/MIG capability and documented extensions | Never use whole-system totals as per-GPU values |
| baseboard | baseboard | Exact board configuration and Expected composition | HGX/baseboard is not a DGX system |
| rack_scale_system | rack_scale_system | Exact reference composition, power/cooling specifications and source scope | NVL72 counts are model-scoped Expected references, not discovered components or inferred nesting |
| storage | storage | Enclosure specifications, disk/controller/NIC and port templates | No storage protocol inferred from cable or name |
| pdu / ups | same as type | Existing typed voltage/phase/outlets/VA/W profile and applicable conditions | Rated capability is not measured consumption |
| power_shelf / patch_panel | same as type | Documented power shelf/outlet extensions or expected port templates | A declared subtype of generic infrastructure can be matched explicitly; no name matching |
| cable | cable | Governed connector A/B, length in m, construction/topology, fiber mode/count/polarity/jacket and exact SKU | Passive fiber does not acquire a negotiated speed or actual route length; splitter is not point-to-point |
| optic | optic | Electrical form factor, optical connector, aggregate and per-optical-port rate in bps, port count, wavelength nm, reach m and conditions, protocols/cooling | 2×400G is not native single-port800G; UPC/APC and MM/SM remain distinct |
| adapter | adapter | Exact form-factor/connector conversion and documented lane/rate restrictions | QSA is not an optic, cable or multi-lane breakout |
| cpu / memory / nic / hca / dpu / nvswitch / pcie_switch / drive / storage_controller / psu / fan / board / tray_module | same as type | Component-specific documented specifications under an immutable extension schema; applicable Expected interfaces/ports | Stable component model category; no fabricated BOM or mandatory GPU properties |
| other | caller's explicit scope | Existing controlled extension mechanism for genuinely unclassified/custom products | Not the default bin for a known cable/optic/adapter |

All specifications remain sparse. Missing means unknown, not zero or unsupported. Core dimensions, GPU and infrastructure fields remain their existing typed fields; low-frequency/product-specific details use the existing immutable `model_extension_schema`. `infrastructure.category=other` is a legacy neutral profile for the newly classified component/interconnect products, not an alternative product classification. `product_kind=adapter` in an existing versioned extension can describe a NIC/HCA/DPU adapter family; **model_type** is the authoritative product category. Do not reinterpret BlueField as a QSA. Existing published engineering values/evidence are not edited to rename extension keys.

### Operation contract and review decisions

- `GET /cmdb/catalog`: one Model/Variant with its **exact latest** Revision, including the existing typed `specification`, four template counts and authorized asset count. New filters `model_type` and `manufacturer_id` intersect with `catalog_scope`, `q`, `state`, `model_id`; all filters and authorization context bind the cursor. State continues to filter the latest Revision, not silently pick an older published one. No full templates/asset lists or per-row HTTP enrichment.
- `GET /cmdb/models`: the same `model_type` filter for existing pickers/consumers; it is not a second classification API.
- `POST /cmdb/models`: existing requests remain accepted. Optional `initial_configuration` uses **CmdbModelVariantCreate**; Model and first Variant commit in one transaction. `initial_variant_id` is returned only for this creation convenience. Invalid scope rolls back creation; idempotent replay returns the same IDs.
- Variant POST, Revision POST/PUT, exact Revision GET, preview and transition endpoints remain the sole write/read operations. The configuration inherits model_type; contradictory extension product kinds and per-GPU properties in unrelated types are rejected. Documented switch control CPU/memory are not forbidden.
- A sparse draft/candidate may have `source_evidence: []`; it can be saved and enriched. Review/publication retain exact field/template evidence coverage, explicit approval, immutable published values and referenced-model availability. No extra completeness gate is added for missing optional specifications.
- Binding/preview use the same category compatibility: exact asset type, explicitly declared auxiliary-infrastructure subtype, or legacy generic `other`. Expected is never Physical; existing project bindings and fixed Revision manifests are not upgraded.
- Manufacturer remains the current readable registry. This revision does not add a tenant-owned manufacturer administration product or pretend that a registry POST exists.

### Existing-data review and correction

Migration00058 expands the same model_type constraint and corrects only unambiguous explicit configuration scopes/product kinds; no name heuristics, CI changes, new Revision identities or implicit binding upgrades. Curated seed replay inputs use the same corrected model_type so rerunning publication cannot duplicate the old products. Normal category immutability remains after this one-time approved correction.

Actual authorized global API review: **84 configurations**, **76 exact curated Revision snapshots** compared, populated fields/templates checked against approved evidence. **9 historical P4 Lab synthetic revisions** had no source evidence and were deprecated through the existing lifecycle API, retaining engineering contents and historical bindings. After correction, the audit reports zero identified issues in the current published configurations. This is the scope of the audit, not a claim that every possible product specification is known. Original115 Revisions retain engineering contents; all567 model bindings remain unchanged.

Known coverage boundaries remain explicit: generic48U/52U are capacity-only references; some rack usable-depth/board/assembly geometries are unknown; the exact bare MFM1T02A-LR optical details remain unverified; MMS1X00-NS400's official100m/500m conflict remains unresolved; different official MFP7E30 lists have different length scopes. Do not manufacture dimensions, reach or compatibility to satisfy a UI form. The per-configuration coverage fields, exact IDs and before/after fixture states are in `docs/qa/cmdb-catalog/catalog-data-audit*.json`, `catalog-fixture-retirement.json` and `catalog-preservation.json`. `scripts/audit-model-catalog.py` is a read-only repeatable review tool, not a new runtime gate.

### Acceptance and change discipline

Isolated empty-database goose migration and authenticated HTTP checks cover all28 types, atomic first configuration, category mismatch, sparse draft save, publication rejection without evidence, exact summary/Revision consistency, typed list filters, invalid enum/UUID and cursor/filter mismatch. Existing catalog scope/count, binding, revision/Expected and publication checks execute in the same fixture. Focused CMDB/Kickoff/HTTP tests pass. Go/TypeScript outputs are actually generated from the same OpenAPI; the TypeScript enum registry/form compatibility follows that generated enum. The old Topology1.5.0 HTTP/visual baseline remains untouched.

Further catalog changes must version this original OpenAPI and update this section plus HANDOFF. Consumers (Kickoff model matching/planning, CMDB selection/binding, Topology model display, future Fabric/Provision) must use the new existing-field enum and stable IDs rather than maintain nine-value allowlists or reinterpret component models as servers. UI work follows this frozen backend baseline; it cannot silently change classifications, units, lifecycle or publication meaning.


### Configuration-entry closure and controlled component schema (2026-11-15)

The frozen wire API remains1.2.0; no classification field or new endpoint was added during UI integration. The existing immutable model-extension registry now provides `Keel reviewed model planning facts1.1.0` (data seed migration00059 and catalog-component-extensions.json). It adds sparse CPU core/thread/clock/TDP, memory module capacity/rate, PCIe, storage, board/form-factor and fan fields with explicit units. Old1.0.0 definitions and published revisions are untouched. New environments receive the same built-in definition, so typed entry never depends on a manual JSON Schema setup. Normal entry can save without evidence; incomplete rack/switch draft persistence no longer depends on matching English error-message text. Preview/review/publication keep their actual requirements.

CMDB's own PlanningCatalog adapter now selects cable/optic/switch by the authoritative model_type rather than legacy extension product_kind, so a correctly typed new product is not silently omitted. Referenced component models are batch-resolved once and checked for compatible known category; generic other remains supported, board can reference baseboard and a tray module can reference its server model. This is a correction to existing template semantics, not a new completeness gate or asset identity model. The existing three real component-model references were inspected and are GPU→GPU; no data rewrite was needed.

The type-aware UI submits only generated request types to the frozen operations. Full configuration entry is a content workspace rather than an oversized Sheet; primary identity remains a small Sheet. Browser acceptance covers cable creation/edit, optic two-port semantics, CPU canonical unit readback and empty switch draft creation, with exact version reload, filters/return context and English labels. Per-type frontend mapping stays in the original CMDB UX specification, not a second design document. Current authorized custom catalog contains only this task's clearly named QA drafts; its separate data review is in catalog-custom-data-audit.json.

运行时预置配置同样由实际Catalog/精确Revision接口提供，静态seed仅为审查和重放资料，不是前端运行数据源。配置复制完整保留四类模板、来源和新Revision的based_on，编辑草稿保留其已有初始lineage；不存在前端猜测Source Revision、清空Slot/Interface或编造文档版本的捷径。


## Additive project overview aggregation — API1.3.0 (2026-11-15)

`GET /cmdb/overview`, operation `cmdbProjectOverview`, requires UUID `project_id`, accepts optional UUID `deployment_id`, and requires `cmdb.assets.read` plus the existing project/deployment authorization intersection. A principal bound to a deployment cannot widen its scope. Missing project is400; unauthorized scope remains403. It returns generated `CmdbProjectOverview` without writing an asset, Revision, Release or ChangeSet. All existing operations and schemas remain structurally unchanged.

One statement builds the visible current-project asset set before aggregates. `total_assets` equals the sum of `type_counts`, the sum of `fact_counts`, and `equipment_assets + cable_assets`. Equipment includes all non-cable asset CIs, including facilities. `physical_gpu_count` counts distinct current observed/verified GPU components under that set; zero is no registered actual GPU evidence, not a claim of GPU-free hardware. `model_counts` contains at most five non-cable groups by stable Model ID across configurations, with deterministic count/name/ID ordering; `model_other_count` covers remaining bound equipment. Names are labels only.

`coverage` explicitly returns each eligible and recorded count: model and serial coverage use non-cable equipment/facilities; location applies only to rack-placeable server/switch/router/storage/compute-tray/switch-tray/network-device/management-server categories and requires a current visible rack placement. Serial registration is not verification. These are registration statistics, not health, delivery or acceptance scores. `generated_at` labels live statement time; this endpoint does not accept or imply a fixed historical Revision. Saved engineering-fact manifests continue through their existing exact Revision operation, never mixed with live dashboard totals.

The actual consumer is project `/cmdb/overview`; it fetches one aggregate and eight recent rows, not full inventory/ports/cables. Go and TypeScript generated clients include the new operation. Empty/project isolation, denominator/count consistency and generated Go HTTP client usage are covered by `TestProjectOverviewScopeAndCounts`; desktop real API/chart navigation evidence is in `docs/qa/cmdb-overview/`.

## 型号目录发布编号与选型范围（CMDB 1.8.0，2026-11-24）

- `CmdbModelRevision` 和 `CmdbCatalogRevisionSummary` 的可选 `publication_number` 是目录读取的配置内发布顺序。按已记录发布时间及精确身份确定，停用的历史版参与编号，草稿无编号。目录显示「配置名 · 第 N 版」，写入、拷贝和历史引用仍以原 `revision_label` 和 `model_revision_id` 为准。工程快照、导入引用和写入 ETag 沿原事实投影。
- `GET /cmdb/models?published_only=true` 给新选型使用，只列至少存在一个已发布配置版本的授权型号。精确查找仍可读历史型号。`GET /cmdb/catalog?state=published` 每个配置读取最新已发布版本，草稿或停用版不会遮住所属配置的可用发布。权限、分页和其他目录状态维持原契约。

## 2026-11-16 兼容增量：CMDB 1.4.0 整柜装配

唯一HTTP正文仍为../../openapi/cmdb-facts.yaml。GET /cmdb/models新增可选compute_platform，绑定分页条件；CmdbInfrastructureProfile增加明确平台枚举。CmdbModelRevisionCreate/Revision/PinnedModelRevision增加assembly_templates：template_path、asset_type、quantity、可选成员Model Revision、port_template_prefix、external_network_purposes、半U精度u_start/u_step/u_height与mounting_face。未给位置/几何即未知，不由数量填满机柜。

CmdbAssetCreate/Asset增加成对parent_asset_id、assembly_template_path。父级必须在同租户和授权项目；有向装配不得循环；Planning命令不能覆盖Observed资产。Model Revision引用的成员型号必须published、可见且类型兼容；compute_tray/switch_tray复用既有tray_module型号类别，其他成员沿既有类型规则，禁止绑定根rack_scale_system型号。父关系是版本化资产装配身份，当前不等于新增完整双时态安装关系/PhysicalComponent。

创建、草稿编辑、发布证据、模型复制、精确Revision捕获与生成客户端均保留这些字段。原有客户端省略新增字段仍按原语义工作。根系统Model Revision含聚合Expected硬件；子设备没有精确型号不能绑定根Model Revision。正式接口不增加一套NVL72专用资产API。
