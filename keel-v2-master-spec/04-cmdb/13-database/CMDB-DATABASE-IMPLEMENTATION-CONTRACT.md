
# CMDB Database Implementation Contract

**Purpose:** Remove ambiguity before SQL migrations. This is a logical schema contract, not a demand to create one table per bullet mechanically.

## 1. Schema ownership

Use PostgreSQL 16+ and enable `btree_gist` (bitemporal/exclusion constraints) and `pg_trgm` (CJK Knowledge Pack retrieval) extensions in the first migration. No pgvector is used in V1.

Use PostgreSQL schemas by domain boundary: `platform`, `iam`, `project`, `cmdb`, `kickoff`, `topology`, `integration`, `audit`. A modular monolith may share one PostgreSQL database. Modules may read other domains only through published application/query services; no cross-module private-table writes. Cross-schema foreign keys are allowed only for stable identity references and must be documented.

Every tenant-owned row has `tenant_id NOT NULL`. Global catalog rows use an explicit `catalog_scope='global'` and `tenant_id IS NULL`; tenant catalog rows require `catalog_scope='tenant'` and `tenant_id NOT NULL`, enforced by CHECK constraints.

## 2. Identity and asset tables

Minimum logical entities:
- `cmdb.ci`: `ci_id UUID PK`, `tenant_id`, `ci_type`, `display_name`, `lifecycle_state`, `created_at`, `updated_at`, `revision`.
- `cmdb.asset`: `ci_id PK/FK -> ci`, asset-class fields only. `asset_id` is the same UUID alias, not another column-generated identity.
- `cmdb.device`: `ci_id PK/FK -> ci`, device subtype/role and management metadata.
- `cmdb.hardware_component`: `ci_id PK/FK -> ci`, parent/owner reference and component type.
- `cmdb.interface`, `cmdb.port`, `cmdb.termination_point`: each uses `ci_id` as the single CI identity.
- `cmdb.external_ref`: mapping record ID plus provider, provider instance, entity family, identifier type/value, scope CI, generation, valid-time, recorded-time, evidence and verification. Never unique on `identifier_value` alone.
- `cmdb.component_expectation`: expected model/slot/component structure; not a physical CI.
- `cmdb.component_realization`: expectation-to-observed-CI relation with source, validity and verification.

## 3. Model catalog

- `cmdb.manufacturer`, `product_family`, `product_model`, `model_variant`, `model_revision`.
- `cmdb.model_source_evidence`: source URL/title/revision, field scope and review state.
- `cmdb.component_template`, `slot_template`, `interface_template`, `port_template`, `physical_profile`, `power_profile`, `capability_profile`.
- Published ModelRevision is immutable. Editing creates a new revision. Assets remain bound to the revision they accepted until explicitly rebound.
- Global catalog mutation is platform-admin only; Tenant Catalog mutation is tenant-scoped.

## 4. Relationships and facts

- `cmdb.ci_relationship`: typed endpoints, relation type, direction, attributes JSONB (sparse only), fact state, source, confidence, valid-time and recorded-time.
- `cmdb.fact_observation`: append-only source assertion with field path, typed/JSON value, value state, provider scope, observed/received time, source sequence, payload hash, schema version and evidence ref.
- `cmdb.identity_candidate`: unresolved external identity candidate, candidate CI set, match evidence, resolution status and reviewer decision.
- `cmdb.field_authority_policy`: versioned field/field-group source authority, freshness TTL, auto-accept, manual-lock and explicit-clear policy.
- `cmdb.ci_type_definition`: versioned CI type metadata and JSON Schema references; it does not dynamically create arbitrary tables.
- `cmdb.ci_change_event`: committed canonical change metadata and aggregate revision.
- `cmdb.runtime_allocation_projection`: read-only, temporal references from physical GPU/MIG resource CI to external scheduler/Cluster/Node/ResourceClaim/Pod/Job/Tenant identities; Kubernetes/DRA/Slurm remains authoritative. This is not a telemetry table and not a scheduler write path.
- `integration.outbox_event`: transactional publication record, unique `event_id`, delivery state and retry metadata.
- Current resolved values live in typed domain tables/projections; do not implement a universal EAV current-value store.

## 5. Project and physical assignment

- `project.project`, `project.deployment`, `project.project_member`.
- `cmdb.project_ci_assignment`: temporal Tenant-scoped association of CI to Project/Deployment. Do not put a single mutable `project_id` on a physical CI as its only scope.
- `cmdb.rack`, `cmdb.rack_placement`, `cmdb.cable`, `cmdb.connection`, `cmdb.component_installation`.
- Exclusive U-slot occupancy and exclusive component-slot installation use database constraints that account for active valid-time intervals. Do not apply exclusivity to network ports/relations that legitimately fan out.

## 6. IPAM (single writer)

- `cmdb.ip_address_domain`, `cmdb.ip_prefix`, `cmdb.ip_assignment`, `cmdb.ip_plan_draft`, `cmdb.ip_plan_revision`.
- IP assignment references `interface_ci_id` (including planned Interface CI), never only a Server CI.
- Uniqueness is scoped to `address_domain_id + address_family + normalized_ip` for exclusive unicast assignments. Anycast/shared assignments use an explicit shared-address model and must not bypass uniqueness informally.
- IP Plan commit is transactional and idempotent. Kickoff publishes a Network Input Release referencing the committed `ip_plan_revision_id`; Fabric consumes only that published Release.

## 7. Kickoff import tables

- `kickoff.import_job`, `import_file`, `stage_run`, `chunk_run`, `skill_invocation`, `extraction_record`, `review_decision`, `mapping_profile_revision`, `scenario_readiness`, `scenario_release`, `consumer_receipt`.
- Original file bytes live in S3/MinIO; PostgreSQL stores key, checksum, size, type, uploader, tenant/project scope and parser metadata.
- Each candidate carries server-issued project/knowledge evidence refs. Backend resolves project refs to source locator (file/sheet/row/column or page/table/cell), raw value and normalized value; model output never supplies authoritative locators.
- Import chunk writes are idempotent; chunk commit and outbox event are one transaction.

## 8. Tenant and referential constraints

- Tenant IDs are checked on every FK relation that crosses tenant-owned data. Use composite tenant-scoped FKs or domain-service checks plus database constraints where practical.
- Unique project code: `(tenant_id, normalized_code)`.
- External refs: scoped unique constraints by provider/provider_instance/entity_family/identifier_type/value/scope/generation and validity policy.
- Model binding references exact `model_revision_id`.
- Release dependencies reference immutable source revisions and snapshot hashes.
- Soft retirement closes lifecycle/validity; it does not delete CI or historical relationships.

## 9. Migration rules

- Migrations must run from an empty database in CI.
- Every migration has a down/rollback strategy where safe; irreversible data migrations must be explicitly marked and backed by restore plan.
- Seed data is deterministic and idempotent.
- Never put customer-specific demo assets in production seeds.
- Public model seed records are draft/unpublished until source review.



## 10. Platform AI, Knowledge Pack and SecretStore tables

The `platform` schema owns provider administration and global Knowledge Pack governance. Minimum logical entities:
- `platform.secret_record`: `secret_ref`, purpose, scope, owner, ciphertext, nonce, key_version, created/rotated timestamps. Plaintext is never stored or returned.
- `platform.ai_provider`: provider protocol/base URL, enabled state, allowed tenant scope, reviewed data-policy metadata, secret reference, timeout/rate/concurrency policy and revision.
- `platform.ai_model`: provider reference, provider model name, tested capabilities, context/output limits, enabled state and test revision.
- `platform.ai_task_profile`: task key, primary/fallback model, required capabilities, prompt/schema versions, allowed source classes, token/time/retry budgets and revision.
- `platform.tenant_ai_policy`: tenant ID, opt-in state (default false), allowed data classes, per-import budget and updated-by/time.
- `platform.ai_usage_event`: tenant/project/import job, provider/model/task, token counts, latency, cost estimate, outcome and correlation ID; never raw source text.
- `platform.knowledge_source` and `platform.knowledge_source_revision`: global official source metadata, S3 object reference, checksum, applicability, license/trust, reviewer and lifecycle state.
- `platform.knowledge_chunk`: source revision, chunk text, page/section locator, applicability metadata, generated `tsvector` and normalized text with trigram index.
- `platform.knowledge_pack_revision` and `platform.knowledge_pack_source`: immutable pack composition, exact source revisions/content hashes, schema/rule references, retrieval config version and regression status.
- `kickoff.skill_invocation`: ImportJob/task, provider/model/task profile, Skill/Prompt/schema/Knowledge Pack revisions, input/output hashes, usage, status and timestamps; no raw prompt or hidden reasoning.

Global Knowledge Sources are platform-scoped and contain approved external reference documents only. Project files and human corrections remain tenant/project scoped in Kickoff/CMDB tables and are not inserted into `platform.knowledge_source` or global `knowledge_chunk`.

`knowledge_chunk` uses PostgreSQL full-text search for English and `pg_trgm` for CJK/Chinese matching. V1 does not use pgvector. Source content is uploaded through Admin, scanned by ClamAV, extracted and approved before it can enter a Knowledge Pack.
