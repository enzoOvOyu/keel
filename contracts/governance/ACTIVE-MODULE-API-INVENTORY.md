# Active Module API Inventory — Greenfield V2

**Purpose:** Endpoint coverage checklist for OpenAPI authoring. This is not a substitute for machine-readable schemas. Every operation below must be represented in OpenAPI 3.1 before its handler/UI integration is implemented.

The dated increments record their release baselines. Use the generated [current contract version index](../README.md#1-正式-http-契约) to identify each active module version.

## 1. Common contract

- Base path: `/api/v1`.
- JSON naming: `snake_case` across request/response payloads.
- IDs: UUID strings.
- Time: UTC RFC3339/ISO-8601.
- Pagination: cursor-based only for collection APIs; default `limit=50`, maximum `limit=200`; response includes `items`, `next_cursor`, `has_more`, `total` only when count is affordable/explicitly requested.
- Concurrency: `If-Match` with resource revision/ETag for mutable resources.
- Idempotency: `Idempotency-Key` for retryable creates and batch commands.
- Error envelope: `{code, message, details, request_id}`. Field errors and conflict references belong inside `details`.
- Tenant scope: derived from authenticated session/current tenant context and validated server-side. `tenant_id` in a body is never authorization proof.
- Project/deployment scope: validated against Tenant and membership.
- OpenAPI tags and operation summaries are bilingual; wire names/enums are English.

## 2. Authentication / Session

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/v1/auth/providers` | Public list of enabled login methods; no secrets |
| POST | `/api/v1/auth/login` | Username/password login |
| POST | `/api/v1/auth/logout` | Revoke current session |
| GET | `/api/v1/auth/session` | Current user, active tenant and session summary |
| POST | `/api/v1/auth/password/forgot` | Start reset flow; generic response |
| POST | `/api/v1/auth/password/reset` | Complete reset with one-time token |
| GET | `/api/v1/auth/oidc/{providerKey}/start` | Start Authorization Code + PKCE |
| GET | `/api/v1/auth/oidc/{providerKey}/callback` | OIDC callback; validate state/nonce/issuer/audience |
| POST | `/api/v1/auth/tenant/switch` | Switch active tenant after membership check |
| GET | `/api/v1/auth/sessions` | List own sessions (Admin can use scoped admin endpoint) |
| DELETE | `/api/v1/auth/sessions/{sessionId}` | Revoke own selected session |

Use secure HttpOnly cookies. Do not expose refresh/access tokens to browser JavaScript. If CSRF protection is cookie-based, define token/header behavior in OpenAPI.

## 3. Admin / Multi-tenant

### Tenants
- `GET /api/v1/admin/tenants`
- `POST /api/v1/admin/tenants`
- `GET /api/v1/admin/tenants/{tenantId}`
- `PATCH /api/v1/admin/tenants/{tenantId}`
- `POST /api/v1/admin/tenants/{tenantId}/suspend`
- `POST /api/v1/admin/tenants/{tenantId}/activate`
- `GET /api/v1/admin/tenants/{tenantId}/members`
- `POST /api/v1/admin/tenants/{tenantId}/members`
- `PATCH /api/v1/admin/tenants/{tenantId}/members/{memberId}`
- `DELETE /api/v1/admin/tenants/{tenantId}/members/{memberId}`

### Tenant-scoped roles and bindings
- `GET /api/v1/tenants/{tenant_id}/roles`
- `POST /api/v1/tenants/{tenant_id}/roles` (tenant-scoped custom role only; cannot create platform permissions)
- `PATCH /api/v1/tenants/{tenant_id}/roles/{role_id}`
- `POST /api/v1/tenants/{tenant_id}/roles/{role_id}/bindings`
- `DELETE /api/v1/tenants/{tenant_id}/roles/{role_id}/bindings/{binding_id}`

Tenant Admin can manage tenant-scoped membership and role bindings only. Platform role templates and the global permission catalog remain Platform Admin-owned.

### Users and identity bindings
- `GET /api/v1/admin/users`
- `POST /api/v1/admin/users/invitations`
- `GET /api/v1/admin/users/{userId}`
- `PATCH /api/v1/admin/users/{userId}`
- `POST /api/v1/admin/users/{userId}/activate`
- `POST /api/v1/admin/users/{userId}/deactivate`
- `POST /api/v1/admin/users/{userId}/sessions/revoke`
- `GET /api/v1/admin/users/{userId}/identities`
- `POST /api/v1/admin/users/{userId}/identities/link`
- `DELETE /api/v1/admin/users/{userId}/identities/{identityId}`

### Roles and permissions
- `GET /api/v1/admin/permissions`
- `GET /api/v1/admin/roles`
- `POST /api/v1/admin/roles`
- `GET /api/v1/admin/roles/{roleId}`
- `PATCH /api/v1/admin/roles/{roleId}`
- `POST /api/v1/admin/roles/{roleId}/bindings`
- `DELETE /api/v1/admin/roles/{roleId}/bindings/{bindingId}`

### SSO/OIDC provider management
- `GET /api/v1/admin/auth/providers`
- `POST /api/v1/admin/auth/providers`
- `GET /api/v1/admin/auth/providers/{providerId}`
- `PATCH /api/v1/admin/auth/providers/{providerId}`
- `POST /api/v1/admin/auth/providers/{providerId}/enable`
- `POST /api/v1/admin/auth/providers/{providerId}/disable`
- `POST /api/v1/admin/auth/providers/{providerId}/test`

Secret values are write-only and never returned. `test` reports safe connectivity/metadata, not secret material.

### Global settings / storage
- `GET /api/v1/admin/settings`
- `PATCH /api/v1/admin/settings`
- `GET /api/v1/admin/storage`
- `PUT /api/v1/admin/storage/config`
- `POST /api/v1/admin/storage/test`
- `GET /api/v1/admin/storage/health`

S3 secret keys are injected from secret references/environment. API responses show masked state/reference, never secret value.

### Audit / platform logs
- `GET /api/v1/admin/audit-events`
- `GET /api/v1/admin/audit-events/{eventId}`
- `GET /api/v1/admin/platform-logs`
- `GET /api/v1/admin/platform-logs/{logId}` (only if backend supports stable log records)

Platform logs are read-only query over the configured log backend; this API must not become a custom log ingestion endpoint.

## 4. Project / Deployment

### Project and Deployment endpoints
- `GET /api/v1/projects`
- `POST /api/v1/projects`
- `GET /api/v1/projects/{projectId}`
- `PATCH /api/v1/projects/{projectId}`
- `POST /api/v1/projects/{projectId}/archive`
- `GET /api/v1/projects/{projectId}/deployments`
- `POST /api/v1/projects/{projectId}/deployments`
- `GET /api/v1/deployments/{deploymentId}`
- `PATCH /api/v1/deployments/{deploymentId}`
- `POST /api/v1/deployments/{deploymentId}/archive`
- `GET /api/v1/projects/{projectId}/members`
- `POST /api/v1/projects/{projectId}/members`
- `PATCH /api/v1/projects/{projectId}/members/{memberId}`
- `DELETE /api/v1/projects/{projectId}/members/{memberId}`
- `GET /api/v1/projects/{projectId}/delivery-overview?deployment_id={deploymentId}`


- `GET /api/v1/projects/{projectId}/context` — authorized project and active deployment context.
- Every Project create operation binds `tenant_id` from session context and enforces code uniqueness within that tenant.

## 5. CMDB

Use `contracts/design/cmdb/API-CONTRACTS.md` plus GPU-specific identity/temporal APIs. Before OpenAPI generation, reconcile the following as one resource set:
- CI/Asset/Device identity and aliases;
- Model Catalog Global/Tenant scopes and revisions;
- Component Expectations vs physical Components;
- Slot installations;
- Interfaces/Ports/Transceivers;
- Rack/Placement;
- Cable/Connection and temporal relations;
- IPAM AddressDomain/Prefix/Assignment;
- Fact Observations and identity conflicts;
- as-of relationship and runtime allocation read projections.

Do not implement separate AssetIdentifier and ExternalRef write stores.

## 6. Kickoff

Use `contracts/design/kickoff/API-AND-EVENT-CONTRACTS.md`. Required operations:
- import create/status/cancel/retry;
- candidate list/detail;
- review/confirm/reject/resolve;
- mapping profile read/create/update;
- scenario readiness;
- scenario supplement save/bulk apply;
- scenario release create/read/stale;
- consumer receipt.
The Kickoff Fabric scenario calls CMDB IPAM APIs; it must not create its own IP assignment table.

## 7. Topology

Use `10-topology/TOPOLOGY-FIVE-WORKSPACES.md` and `contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md`:
- bounded subgraph;
- matrix and member query;
- connection inventory;
- physical/logical trace with evidence capability;
- rack detail/elevation/optional 3D geometry reference;
- stage/snapshot metadata.

All Topology APIs are project/deployment scoped and stage-aware.

## 8. Future Fabric and Provision

Fabric API groups to define when its implementation phase begins:
- workspace/source snapshots;
- Blueprint and revisions;
- Plane/Tier/device grouping;
- capability discovery;
- intent/profile authoring;
- ConfigBuild/preview/diff;
- validation findings;
- ChangeSet/approval;
- rollout plan/execution references;
- assurance snapshots and CMDB observation writeback.

Provision API groups remain discovery-driven and are not frozen until hardware access:
- discovery sessions/candidates;
- inventory observations;
- install plan/profile references;
- preflight;
- execution references through Kestra;
- per-device stage results;
- post-install observations and evidence.

Do not create future Fabric/Provision OpenAPI files during current phases except approved shared contracts. Add them when their phase starts.

## 9. Contract Definition of Done

An operation is not ready for implementation until OpenAPI defines:
- operationId, method/path, summary/description, tags and security;
- path/query/header parameters;
- request/response schema and examples;
- success and error status codes;
- permission code and tenant/project/deployment scope;
- pagination/concurrency/idempotency behavior;
- provenance/revision metadata where relevant.


## 10. AI Provider, Knowledge Sources and Tenant AI Policy

### Provider/model/task routing (Platform Admin)
Use the exact provider/model/task-routing operations in `01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md`:
- `GET/POST /api/v1/admin/ai/providers`
- `GET/PATCH /api/v1/admin/ai/providers/{provider_id}`
- `POST /api/v1/admin/ai/providers/{provider_id}/test`
- `POST /api/v1/admin/ai/providers/{provider_id}/enable`
- `POST /api/v1/admin/ai/providers/{provider_id}/disable`
- `POST /api/v1/admin/ai/providers/{provider_id}/models/test`
- `GET /api/v1/admin/ai/models`
- `POST /api/v1/admin/ai/models`
- `PATCH /api/v1/admin/ai/models/{model_id}`
- `GET /api/v1/admin/ai/task-profiles`
- `PUT /api/v1/admin/ai/task-profiles/{task_profile}`
- `GET /api/v1/admin/ai/usage`

### Knowledge source registry (same Admin AI page; no separate product)
- `GET /api/v1/admin/ai/knowledge-sources`
- `POST /api/v1/admin/ai/knowledge-sources` (multipart metadata + source file; S3 storage and ClamAV scan)
- `GET /api/v1/admin/ai/knowledge-sources/{source_id}`
- `POST /api/v1/admin/ai/knowledge-sources/{source_id}/ingest`
- `POST /api/v1/admin/ai/knowledge-sources/{source_id}/approve`
- `POST /api/v1/admin/ai/knowledge-sources/{source_id}/reject`
- `POST /api/v1/admin/ai/knowledge-sources/{source_id}/withdraw`
- `GET /api/v1/admin/ai/knowledge-packs`
- `GET /api/v1/admin/ai/knowledge-packs/{revision_id}`
- `POST /api/v1/admin/ai/knowledge-packs` (create immutable candidate revision from approved sources and exact schema/rule refs; runs retrieval regression)
- `POST /api/v1/admin/ai/knowledge-packs/{revision_id}/activate` (only after regression passes)
- `GET /api/v1/admin/ai/knowledge-packs/active`

Knowledge-source and pack operations require `platform.ai.knowledge.*` permissions. No arbitrary URL-fetch endpoint is exposed; canonical URL is citation metadata, and source content is uploaded explicitly.

### Tenant AI processing policy
- `GET /api/v1/tenants/{tenant_id}/ai-policy`
- `PUT /api/v1/tenants/{tenant_id}/ai-policy`

Tenant Admin may manage only the active tenant's opt-in policy; Platform Admin may inspect/disable any tenant policy. Every update is audited. Tenant policy defaults to disabled.

No browser-facing inference endpoint is exposed. Kickoff calls the internal AI Gateway. Provider secrets are never returned.


## 10. AI Provider, Knowledge Sources and Tenant AI Policy

### Provider/model/task routing (Platform Admin)
Use the exact provider/model/task-routing operations in `01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md`:
- `GET/POST /api/v1/admin/ai/providers`
- `GET/PATCH /api/v1/admin/ai/providers/{provider_id}`
- `POST /api/v1/admin/ai/providers/{provider_id}/test`
- `POST /api/v1/admin/ai/providers/{provider_id}/models/test`
- `GET/POST /api/v1/admin/ai/models`
- `PATCH /api/v1/admin/ai/models/{model_id}`
- `GET /api/v1/admin/ai/task-profiles`
- `PUT /api/v1/admin/ai/task-profiles/{task_profile}`
- `GET /api/v1/admin/ai/usage`

### Knowledge source registry (same Admin AI page; no separate product)
- `GET /api/v1/admin/ai/knowledge-sources`
- `POST /api/v1/admin/ai/knowledge-sources` (multipart metadata + source file; S3 storage and ClamAV scan)
- `GET /api/v1/admin/ai/knowledge-sources/{source_id}`
- `POST /api/v1/admin/ai/knowledge-sources/{source_id}/ingest`
- `POST /api/v1/admin/ai/knowledge-sources/{source_id}/approve`
- `POST /api/v1/admin/ai/knowledge-sources/{source_id}/withdraw`
- `GET /api/v1/admin/ai/knowledge-packs`
- `POST /api/v1/admin/ai/knowledge-packs` (create immutable candidate revision from approved sources and exact schema/rule refs; runs retrieval regression)
- `POST /api/v1/admin/ai/knowledge-packs/{revision_id}/activate` (only after regression passes)
- `GET /api/v1/admin/ai/knowledge-packs/active`

Knowledge-source and pack operations require `platform.ai.knowledge.*` permissions. No arbitrary URL-fetch endpoint is exposed; canonical URL is citation metadata, and source content is uploaded explicitly.

### Tenant AI processing policy
- `GET /api/v1/tenants/{tenant_id}/ai-policy`
- `PUT /api/v1/tenants/{tenant_id}/ai-policy`

Tenant Admin may manage only the active tenant's opt-in policy; Platform Admin may inspect/disable any tenant policy. Every update is audited. Tenant policy defaults to disabled.

No browser-facing inference endpoint is exposed. Kickoff calls the internal AI Gateway. Provider secrets are never returned.

## CMDB V1.1 consumer contract additions

The CMDB source now defines immutable revision capture/read, current/exact authority-policy read, typed observation receipts, draft upsert/recovery, and the three section-paged consumer projections. Repository root includes the `$ref`-only CMDB entry. OpenAPI operationIds use the `cmdb` prefix; generated consumer fields use shared `Cmdb*` schemas. Existing inventory lists are route coverage notes, not an alternative wire definition. Exact operation/Schema inventory is generated from `contracts/openapi/cmdb.yaml`.

### CMDB inventory review increment (schema 17)

- `cmdbListObservationProducers`: `GET /api/v1/cmdb/observation-producers` — own actor, exact authorized project/deployment, cursor page.
- `cmdbRegisterManualObservationProducer`: `POST /api/v1/cmdb/observation-producers` — privileged manual-source/evidence approval; does not register external adapters.
- `cmdbListAssetObservations`: `GET /api/v1/cmdb/assets/{assetId}/observations` — original hardware evidence and separate review state.
- Existing identity conflict list/decision operations are now implemented for inventory candidates; list is asset-scoped, decision requires reason/evidence, exact revision and idempotency. Actual component/alias/Host projections become readable only after successful reconciliation.

Wire definitions and generated client types remain in the single CMDB OpenAPI. These additions do not create consumer-owned facts or claim downstream Release/snapshot exporters are implemented.

### CMDB hardware composition increment (2026-11-10)

Authoritative operations are in `contracts/openapi/cmdb.yaml` and generated Go/TypeScript clients:
- `cmdbListComponentExpectations`, `cmdbListComponentRealizations`, `cmdbCreateComponentRealization`, `cmdbCloseComponentRealization`.
- `cmdbListPhysicalSlots`, `cmdbCreatePhysicalSlot`, `cmdbListComponentInstallations`, existing `cmdbInstallComponent`, and `cmdbRemoveComponent`.
- Asset scope and permission context are inherited server-side; writes use asset If-Match, CSRF, idempotency and evidence. Temporal read cursors pin valid/known time. These operations record canonical engineering facts, not Kickoff workflows or hardware execution.

### CMDB MIG hierarchy increment (2026-11-10)

Added executable operations: `cmdbListMIGResources`, `cmdbListMIGObservations`, `cmdbReviewMIGObservation`. Reuse existing Observation bulk intake, source registration and identity lookup. Manual registration adds optional explicit `field_paths` without broadening existing grants. MIG review requires physical GPU revision and the original evidence; read models preserve generation, scoped GI/CI identity, observed fact state, provenance and both temporal axes. No scheduler/collector execution API is introduced.

### CMDB physical interconnect increment (2026-11-10)

- `cmdbListRelationObservations`: GET `/cmdb/ci/{ciId}/relation-observations`, read permission, cursor page of immutable candidates and review resolution.
- `cmdbReviewRelationObservation`: POST `/cmdb/ci/{ciId}/relation-observations/{observationId}/review`, assets.update on both endpoints, anchor If-Match, evidence, reason and idempotency; PCIe/NVLink domain rules.
- `cmdbGetCIRelationshipsAsOf`: containment plus typed hardware interconnects, both endpoints authorized, stable identity and valid/known-time pagination. Host queries include their hardware interconnects.
- `cmdbRegisterManualObservationProducer`: explicit topology.relationship grant added; existing grants unchanged. OpenAPI generated Go/TypeScript clients remain authoritative.

### CMDB network endpoint / physical connection increment (2026-11-10)

- Added: `cmdbRecordPort`, `cmdbRecordInterface`, `cmdbRevisePort`, `cmdbReviseInterface`, `cmdbCloseConnection` in the authoritative cmdb.yaml and executable wrappers. Root-asset version protects endpoint commands; connection version protects explicit closure.
- Implemented existing Port/Interface/Connection/termination-point connection queries and physical `cmdbCreateConnection`, with valid_at/known_at, scope-filtered cursor pagination and typed stable endpoint identity. HCA→Port/connected_to use the same authorized period projections.
- Request/response schemas, generated Go/TypeScript clients and database models are synchronized. No collector authority, verified status, immutable consumer Revision or topology snapshot implementation is implied by this increment.

### CMDB rack placement increment (2026-11-10)

- Implemented `cmdbListRackPlacements`, `cmdbCreatePlacement`, `cmdbUpdatePlacement`; added `cmdbListAssetPlacements`, `cmdbClosePlacement`, `cmdbGetRackGeometry` in authoritative OpenAPI and executable wrappers.
- Added evidence, exact-model/capacity read fields, known_at/fact filtering and explicit end semantics. PATCH/close use placement revision; all mutations are idempotent. Current rack_id asset filtering and mounted_at projection share the canonical period store.
- Source evidence and planned/observed facts remain separate from verified acceptance. Geometry capability references are immutable model revisions; physical-fit result currently not_evaluable. This does not implement fixed consumer Revision manifests or power/IPAM workflows.

### CMDB IPAM address-space increment (2026-11-10)

- Implemented GET/POST `/ipam/address-domains` and `/ipam/prefixes`; added GET `/ipam/address-domains/{domainId}`. Read fields expose actual scope, gateway and effective/creation timestamps. Go/TypeScript generation is synchronized.
- Native IPv4/IPv6 prefix/gateway validation, domain-scoped exact-prefix uniqueness, authorization-before-pagination and idempotent registration are active. NE receives the existing project IPAM permissions per baseline; other roles require explicit grants.
- Tenant-scope IPAM grant provisioning remains a permission-contract dependency. Assignment/bulk/draft/validate/commit/revision/Release operations remain pending and must not be reported as implemented by this foundation.

### CMDB implemented runtime increment — fixed Revision, cable profiles, search
POST /cmdb/revisions; GET /cmdb/revisions/{revisionId}; GET/PUT /cmdb/cables/{id}; GET /cmdb/search. Cable read adds explicit fact/time selectors, cable write uses root asset revision and evidence. Consumer Release-bound projection operations remain dependent on the published Release service; do not equate manifest availability with three-consumer integration acceptance.

### CMDB 批量型号绑定（2026-11-10）

- `POST /api/v1/cmdb/assets/model-bindings/bulk` / `cmdbBulkBindAssetModels`：明确 Revision 模板与逐资产乐观锁版本，Idempotency-Key，按项成功/冲突结果；权限和领域规则沿用单资产绑定。OpenAPI 是字段来源，Go/TypeScript 生成和漂移已验证。

### CMDB 工作区读写补齐（2026-11-10）

已落实 `cmdbBulkUpdateAssets` 与 `cmdbGetAssetOverview`。新增 `cmdbListRevisionAssets`：GET /api/v1/cmdb/revisions/{revisionId}/assets，按固定 Revision 读取精确资产版本/型号绑定/归属，携带 CmdbRevisionRef，当前授权与游标分页；不是 published Release 执行读取的替代接口。


### CMDB 360 / shared identity enrichment delivery

Implemented existing GET asset /360 and CI /history; extended observation reads with field_path/receipt known_at. Existing Observation -> identity candidate -> decision API supports device aliases on the original CI with manufacturer-scoped serial validation. No new Kickoff workflow. Future Release consumer projections remain a separate integration boundary; source receipts are not canonical acceptance.


### Retirement and pinned preparation reads

Implemented POST /cmdb/assets/{assetId}/retire. Added GET /cmdb/revisions/{revisionId}/model-revisions and /external-refs for exact-version preparation reads; generated Go/TypeScript contract includes typed pinned model contents. Execution consumer Release authorization remains required on its separate endpoints.


## Flows / Auto Jobs (implemented 2026-11-13)

HTTP authority: repository `contracts/openapi/flows.yaml` 1.0.0, included in the root contract, with generated Go/TypeScript types and clients.

- `GET /flows/context`: actual authenticated runtime version and project namespace.
- `GET /auto-jobs/definitions`, `GET/PUT /flows/bindings`: versioned domain contracts and project-owned immutable Flow revision bindings (`If-Match`).
- `POST/GET /auto-jobs/executions`, `GET /auto-jobs/executions/{execution_id}`, `GET .../logs`, `POST .../cancel`: common Fabric/Provision invocation, project-scoped idempotency, typed output validation, thin cursor-paged summaries and runtime-owned log pagination. Flow success retains `business_status=not_evaluated`.
- `/flows/native/{project_id}/{native_path}`: version-pinned upstream native UI/API passthrough, not another domain API. Server applies Keel authentication, CSRF, project RBAC and namespace ownership; credentials remain server-side.
- Real consumers: project Flows workbench, Job binding/parameter form, execution list/detail and native execution links. The two diagnostic tasks perform no device operations. Fabric/Provision business services and their Release/artifact producers are not implemented by this integration.


### Flows source workbench and AI authoring (2026-11-14)

Flows HTTP authority is now `contracts/openapi/flows.yaml` 1.1.0. `POST /flows/assistant` has a real source-workbench consumer and generated Go/TypeScript request/response types: current YAML plus instruction → Gateway-generated candidate → native validation → explicit editor review. It requires project authoring permission; no automatic save/execute. Existing AI Provider task routing adds `flows.authoring`, independent from Kickoff. Native API passthrough remains project scoped; the obsolete upstream UI bootstrap redirects to the locally source-built workbench. Offline blueprint source/search/page/graph reads preserve the native consumer protocol.


### Interactive room resource reuse (2026-11-14)

Kickoff HTTP authority: repository `contracts/openapi/kickoff.yaml` **1.4.2**. `POST /kickoff/interactive/resources/reuse` is consumed by the interactive room resource workspace. It reads selected current-project rack identities, exact model bindings and authorized occupancy through the CMDB-owned batch adapter, returning typed planning resources with CI revision/read time and explicit availability basis. It requires project `kickoff.import.create` plus CMDB read authorization; no CMDB writes, parallel asset API or installed-availability assertion. File/paste continue using the existing resource upload/map operations. Go/TypeScript clients and HTTP types are generated.


### CMDB live project overview — additive API1.3.0 (2026-11-15)

- `GET /api/v1/cmdb/overview` (`cmdbProjectOverview`): required authorized project, optional intersected deployment; live asset/type/fact counts, distinct actual GPU count, stable-model Top5 and neutral registration denominators. Read-only consumer: project CMDB overview. Existing fixed-Revision consumer projections and prior operations remain unchanged. Exact request/response is in the original CMDB OpenAPI; no new asset store or migration.


## 2026-11-16 用户授权快照选择兼容增量

- CMDB **1.5.0**：`GET /cmdb/revisions` / `cmdbListCMDBRevisions` 已实现，消费者为Topology共用快照选择；授权项目/精确Deployment、分页摘要、固定引用及资产可见性，不下载工程图。
- Kickoff **1.11.0**：既有 `GET /kickoff/scenarios/{scenarioKey}/releases` / `kickoffListReleases` 增加可选 `cmdb_revision_id` 精确筛选；Topology查证所选快照的发布引用，不跨模块私表读取、不新建发布状态。
- Topology HTTP仍 **1.6.1**，五视图原查询不改；消费§20、HANDOFF及docs/qa/topology-snapshots为实际交付记录。未来Fabric/Provision周期未因本次只读入口而交付。


## Fabric 首段运行时 — 2026-11-16

新增正式 HTTP `contracts/openapi/fabric.yaml` **0.1.0**，聚合/Go/TS生成已接入。实际消费者为项目Fabric工作区：GET/PUT `/fabric/workspace`、GET/PUT `/fabric/plan`、POST `/fabric/assistant`。固定Network输入、初始Plane/Role意图、两类独立AI任务路由；不将建议作为事实或执行。运行时边界、原CMDB/Kickoff已实现分区与未交付项唯一交接入口为 `../FABRIC-API-BASELINE.md`。F2–F9/真实设备实施/CMDB实际富化及Topology实际周期不因本节变为完成。

## Fabric discovery/workbench increment — 2026-11-16

Current contracts: Fabric0.2.0, CMDB1.6.0, Flows2.2.0 compatible optional binding CAS; Kickoff1.11.0 and Topology1.6.1 unchanged. Actual intent/group/port/import/diff, durable batch preview/launch/read, native Cumulus collection, original-CI reconciliation and unified live delivery-progress consumers are implemented. New operations/owners/remaining F5–F9 scope and acceptance evidence are listed in `../FABRIC-API-BASELINE.md` current increment. Runtime operation authority remains the original OpenAPI, not this inventory. Unknown models/geometry/AI/optional collection fields do not gate discovery.

## Fabric fixed-file ZTP increment — 2026-11-16

Fabric0.3.0 adds immutable ZTP profile revisions, original-CI/MAC batches, explicit DHCP publication records, device-only short-lived fixed-script download/callback and durable per-target timelines. The actual Cumulus workspace/device consumers, ownership, recovery semantics and Docker/browser/hardware limits are in `../FABRIC-API-BASELINE.md` fixed-file ZTP increment. ZTP produces network_implementing only; configuration/completion remain ongoing. CMDB1.6.0, Flows2.2.0, Topology1.6.1 and Kickoff1.11.0 stay unchanged.


### Fabric verified configuration and qualified delivery — 2026-11-16

Fabric0.5.0/CMDB1.7.0/Topology1.7.0/Flows2.3.0: original OpenAPI adds typed immutable configuration profiles/change sets, native readonly preflight/approval/launch/result recovery, explicit project-scoped deliveries and pinned CMDB network engineering sections. Real consumers are Fabric Configuration/completion and Topology actual facts/lifecycle; no parallel asset API. Task `fabric.switch_configure.v1` requires its owning approved artifact; prior Auto Jobs remain compatible. Exact operations, source policy, units, capability limits and real stateful acceptance are in `contracts/FABRIC-API-BASELINE.md` final increment and Topology consumption§21. Hardware UAT/conditional ONIE and IP-dependent publication are not silently declared delivered.


## Fabric0.6.0 device preparation — 2026-11-17

- `GET /fabric/devices`: fixed-input network-device table, detail and default parameters, with conditional preparation issues.
- `PUT /fabric/devices/preparation`: audited, CAS-protected batches of connection parameters only.
- `GET /fabric/devices/preparation/export`: XLSX export of inherited data and editable connection parameters.
- `POST /fabric/devices/preparation/import`: scanned XLSX/CSV preview; no writes before confirmation.
- Existing `POST /fabric/assistant` gains bounded `mode=preparation`, expected workspace version and grouped review output; devices-only drawer confirmation, shared AI Gateway `fabric.planning`, no fact/execution writes.
- Authority/remaining upstream gaps: `../FABRIC-API-BASELINE.md` final device-preparation section. CMDB1.7.0/Topology1.7.0/Flows2.3.0/Kickoff1.11.0 unchanged.


## Fabric0.7.0 network planning — 2026-11-17

- `POST /api/v1/fabric/plan/generate` / `fabricGenerateNetworkPlan`: selected fixed-input network CIs + configuration domains + optional published profile choices → unsaved grouped candidate; optional bounded AI through existing fabric.planning. Does not execute or write CMDB.
- Existing `GET/PUT /api/v1/fabric/plan` adds optional typed `implementation`: exact CMDB source, complete group assignments, published profile revisions, advice and pending domains. Explicit confirmation only; original intent retained for compatible clients.
- `GET /api/v1/fabric/configuration/profiles/{profile_id}?revision=N` / `fabricGetConfigProfileRevision`: exact authorized fixed profile for the real plan-to-configuration handoff; no latest fallback.
- Real consumers: Network Plan generation/confirmation, Configuration exact group preparation and original ChangeSet preview. Contract/limits/evidence: `contracts/FABRIC-API-BASELINE.md` final section. Go/TS generated; isolated DB integration and real Provider/browser generation→confirmation→preview verified. No migration, device launch or CMDB/Topology schema change.


## Fabric0.8.0 persistent tasks — 2026-11-17

- `POST /fabric/background-tasks` / `fabricCreateBackgroundTask`: typed planning/device-review/configuration-preview request →202 persisted calculation. Conditional existing blueprint.write/configure permissions; original leased queue, no device execution.
- `GET /fabric/background-tasks/{task_id}` / `fabricGetBackgroundTask`: exact authorized request/state/typed result, restores across navigation/reload.
- `GET /fabric/task-records` / `fabricListTaskRecords`: scoped multi-source Fabric history with type/input-revision filtering and bound cursor pagination. Sidebar `/fabric/tasks` plus originating workspaces are actual consumers. Native detail/log APIs remain the original authority.
- Goose70 only Fabric-owned calculation persistence/queue-kind integration. Contracts/limits: `../FABRIC-API-BASELINE.md` final persistent-task section; CMDB/Topology/Flows wire versions unchanged.


## Fabric0.9.0 engineering-plan results — 2026-11-17

- Existing generate/background-task/confirm operations add optional typed `FabricImplementationPlan.network_context`: explicit plane/role/model groups and complete CI membership/coverage, recomputed from the owner on save. No new endpoint or migration.
- Planning result consumers display per-device concrete target parameters, fixed-input port/incident-connection inspection, actionable alternatives and precise configuration handoff. Compatible confirmed configuration revisions are retained on regeneration; Profile metadata is secondary.
- Existing CMDB `fabric-input` singleton connection filter now means incident at either end, with both endpoint members still authorized by the immutable Release. Canonical optional device/port names come from fixed snapshot members after paging. No CMDB core/Topology wire changes.
- Authority and verification: `../FABRIC-API-BASELINE.md` final engineering-plan result section; `../../docs/qa/fabric-plan-results/`.


### Flows 2.4.0 — local container script trials (2026-11-17)

The original Flows OpenAPI adds GET `/flows/workbench/execution-environments` and POST `/flows/workbench/script-trials`. Real consumers are the explicit Studio image picker and Shell/Python container dry-run panel. Existing project/RBAC/CSRF/idempotency, receipt reconciliation, Kestra Docker runner and execution/task-output/file APIs are reused. No migration or second executor. Verified Ubuntu 26.10 tools and original NVUE components from the Cumulus 5.18.3 repository run without KVM; this is not a full VX/ASIC/forwarding emulator. Exact API changes, generated clients and limits: `../FLOWS-API-BASELINE.md` §7; evidence: `docs/qa/flows/container-dry-run/`. Merged into the current main application at frontend5174/API8082 after explicit user authorization; the prior independent preview evidence remains archived. Current-runtime acceptance is in `docs/qa/flows/container-dry-run/current-environment/`.


### Flows 2.5.0 — execution scope and time (2026-11-17)

Existing execution list/detail summaries gain optional dispatch metadata from exact, project-scoped persisted submissions; Auto Jobs fields require its existing read permission. The Execution Center now consumes submitted asset scope, initiator and submission/engine timestamps, real per-device results and local-trial exit codes; the graph is secondary. Existing started_after/before filtering is exposed and its Kestra2.0.7 interval mapping corrected. No new endpoint, migration, executor or CMDB fact model. Source and field semantics: original `openapi/flows.yaml`, `../FLOWS-API-BASELINE.md` §8; Go/TS generated consumers and acceptance: `docs/qa/flows/execution-center/`. Merged into the current 5174/8082 environment after explicit user authorization, preserving Fabric0.14.0; main-runtime acceptance is archived in `docs/qa/flows/execution-center/current-environment/`.

## Fabric0.15.0 device address authoring — 2026-11-17

- Existing device preparation update/import/export now carries typed per-CI management/loopback/interface address goals, VRF and gateway. UI single edit, paged bulk/paste and Excel are actual consumers; all use the same authorized CAS handler. Address goals do not require discovered physical-port IDs or an upstream IPAM Release.
- Existing Plan confirmation captures address goals/preparation revisions; existing configuration generation consumes that immutable capture. No guessed site addresses from AI/shared templates, no implicit execution or CMDB fact writes.
- `GET /fabric/devices` defaults to observed identity/NOS summaries; `include_observed_details=true` serves selected-device evidence. `details_deferred` is not empty inventory; per-field observation times preserve earlier hardware evidence during partial readback. The two-column device drawer is the actual consumer.
- Fabric0.15 uses existing HTTP operations only. Forward migrations73/74, generated Go/TS/runtime schemas, actual scope and remaining formal IPAM/Flow-binding boundaries are recorded in `../FABRIC-API-BASELINE.md` final section and current HANDOFF.

### Flows 2.6.0 执行日志与生命周期增量（2026-11-17）
正式来源 `contracts/openapi/flows.yaml`：新增 execution logs/follow SSE；原日志及下载增加一致的任务/尝试/关键字/最低级别筛选，原执行详情增加真实 histories。Go/TypeScript沿原工具链生成。项目授权、凭据边界、实时窗口及原生resume修复见 `contracts/FLOWS-API-BASELINE.md` §9；无数据库迁移。


## Fabric 0.16.0 — Managed Kea DHCP (2026-11-17)

- GET/PUT `/fabric/ztp/environment`: ZTP project network and optional initialization resources; Fabric-owned CAS intent, not leases/CMDB facts.
- POST `/fabric/ztp/kea/probe`: actual DHCPv4 native service/socket/project-config readiness; read permission and CSRF.
- POST `/fabric/ztp/kea/apply`: deploy permission, explicit saved revision, native config-test/set/write preserving other projects.
- Existing ZTP batch/Flows/CMDB/Topology APIs retained. Script import, per-target Option239/image delivery and Flows batch execution are reserved. Source: contracts/openapi/fabric.yaml 0.16.0 and contracts/FABRIC-API-BASELINE.md.

### Flows2.7.0 批次执行日志 — 2026-11-17

正式原契约新增GET `/flows/workbench/executions/{execution_id}/batch`，由默认日志页实际消费：固定目标/Loop/TaskRun、整批进度先于分页、真实脚本时间、Schema验证后的设备结果。既有日志/输出/文件沿原授权按设备展开；无迁移/新引擎。生成与边界见 `../FLOWS-API-BASELINE.md` §10、HANDOFF和docs/qa/flows/batch-log/。


## Fabric 0.17.0 — Native ZTP publication (2026-11-17)

- POST `/fabric/ztp/batches/{batch_id}/kea-publication`: real Kea per-MAC reservation and Cumulus239/ONIE114 publication; fabric.deploy, fixed batch/project scope, no Flows Execution.
- Existing batch creation gains optional built-in profile/boot stage/static management address; response captures typed environment and actual address. Existing explicit Flows profiles/manual manifests remain compatible.
- Callback actual IP/diagnostic tail feeds existing scoped Fabric defaults and CMDB identity/NOS owner commands; no CMDB/IPAM/Topology contract change. Runtime and limits: contracts/FABRIC-API-BASELINE.md final native-ZTP increment.


## Fabric 0.18.0 — ZTP discovery and management confirmation

- `GET /fabric/ztp/discoveries` reads project-scoped native Kea leases.
- `POST /fabric/ztp/batches/{batch_id}/management-check` queues an actual SSH transport check. `POST /fabric/ztp/batches/{batch_id}/confirm` records the operator's confirmation.
- The device-token endpoints `GET /fabric/bootstrap/{token}/parameters` and `POST /fabric/bootstrap/{token}/progress` serve generated device parameters and capture device progress. The existing callback still binds actual results to the original CI.
- Existing environment, probe, batch and publication responses gain compatible fields. See `contracts/FABRIC-API-BASELINE.md`.

### Flows2.8.0 直接脚本批次与工程任务 — 2026-11-18

原OpenAPI新增POST/GET `/flows/script-batches`、GET `/flows/script-batches/options`及GET `/flows/script-batches/{batch_id}`。Fabric/Provision通过同一生成请求与owning应用方法直接提供脚本/节点，不要求注册Job或Flow绑定；HTTP来源固定flows。工程任务页面真实消费新建/历史/进度，既有逐节点日志/输出/文件复用。迁移00078仅提交元数据，独立预览先验收，主环境随本次合并应用；旧Auto Jobs保留。公共类型、授权/幂等/不确定响应核对、固定脚本和部署引用边界见`../FLOWS-API-BASELINE.md` §11；实际证据docs/qa/flows/script-batches/。本次按用户授权合并。Fabric/Provision业务页面接线与生产SLO仍待后续交付。
