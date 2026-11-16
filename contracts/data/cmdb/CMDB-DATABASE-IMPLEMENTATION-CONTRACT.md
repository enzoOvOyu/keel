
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


## 11. Three consumer projection read models

CMDB exposes read projections over canonical CI/fact tables; it does not own consumer business resources or releases:
- Topology input projection: stable CI IDs, model revisions, expected/observed components, slots, interfaces/ports, rack placements, physical connections, fact state and provenance at a pinned CMDB revision.
- Fabric input projection: device/role facts, interface IDs and nullable MAC, physical connectivity, address domains, prefixes and IP assignments at the exact CMDB/IPAM revisions referenced by Kickoff Network Input Release.
- Provision input projection: asset/model/hardware/interface identities and expected/observed facts at the CMDB revision referenced by Kickoff Provision Input Release. Resolved OS/image/firmware/driver target config remains Kickoff-owned release data.

Use bounded projection queries/materialized views where justified. Never copy assets into a consumer-owned CMDB table; consumer snapshots reference `ci_id`, revision IDs and hashes.

## 12. V1.1 constraint freeze for contract implementation

These are required migration invariants, not a claim that production tables exist. Use pgx/sqlc + goose; no second identity store, EAV state store or graph database.

### Revision membership
- `cmdb.revision`: immutable revision_id, tenant_id, project_id, deployment_id, valid_at, known_at, schema_version, snapshot_hash, asset_set_hash, source revision references and section counts/hashes.
- `cmdb.revision_member`: revision_id, section, stable object ID, exact typed row/fact/model/relationship version reference. Unique `(revision_id, section, object_id, version_ref)`; tenant-scoped foreign keys. Member references point to immutable history versions in the existing typed domains, not mutable current rows. No universal JSONB current-value table.
- Capture manifest/membership in one consistent transaction; resolve all projection pages from that manifest. Pin referenced versions while Release references exist. Hash canonical manifest with stable ordered version tuples; exclude generated_at and other retrieval-time values.
- IP commit stores source draft ID/revision, immutable IP revision and CMDB revision pair in the same transaction as assignment versions, receipt and outbox. `UNIQUE(tenant_id, source_draft_id, source_draft_revision)` prevents second commits. A committed draft points to that result; cannot be edited. Revision read pagination is pinned to the version, not live assignments.

### External identity constraints
Store normalized_value separately from raw evidence. Canonical GPU UUID normalization uses canonical GPU- prefix and lowercase UUID; PCI BDF is normalized to domain:bus:device.function; GUID/MAC have type-specific canonical formatting. Generation is an opaque text epoch, not a global counter. All rows have tenant_id and nonempty entity_family; parent_external_ref_id is a tenant-scoped FK for MIG CI→GI identity context. Require parent/epoch fields for runtime identifiers, not for unrelated serial aliases.

Required PostgreSQL constraint forms (names/column spelling may follow the typed migration; semantics may not change):

```sql
CHECK (valid_to IS NULL OR valid_to > valid_from);
CHECK (recorded_to IS NULL OR recorded_to > recorded_from);
CHECK (identifier_type NOT IN ('dcgm_entity_id','pci_bdf','mig_uuid','mig_gi_id','mig_ci_id')
       OR (scope_ci_id IS NOT NULL AND generation IS NOT NULL AND generation <> ''));
CHECK (identifier_type <> 'dcgm_entity_id' OR
       (provider_instance IS NOT NULL AND provider_instance <> '' AND entity_family <> ''));
CHECK (identifier_type <> 'mig_ci_id' OR parent_external_ref_id IS NOT NULL);
```

Use `[from,to)` tstzrange with NULL upper as infinity, valid and recorded dimensions together. With btree_gist, exclude overlapping versions of an alias key:

```sql
EXCLUDE USING gist (
 tenant_id WITH =, provider WITH =,
 (coalesce(provider_instance, '')) WITH =, entity_family WITH =,
 identifier_type WITH =, normalized_value WITH =,
 (coalesce(scope_ci_id, '00000000-0000-0000-0000-000000000000'::uuid)) WITH =,
 (coalesce(parent_external_ref_id, '00000000-0000-0000-0000-000000000000'::uuid)) WITH =,
 (coalesce(generation, '')) WITH =,
 tstzrange(valid_from, valid_to, '[)') WITH &&,
 tstzrange(recorded_from, recorded_to, '[)') WITH &&
);
```

Reject nil UUIDs as actual CI/FK values; require nonempty optional strings when present so NULL normalization is unambiguous. Exclude conflicting physical GPU UUID ownership across providers, while allowing several provider mappings to the SAME physical CI:

```sql
EXCLUDE USING gist (
 tenant_id WITH =, normalized_value WITH =, ci_id WITH <>,
 tstzrange(valid_from, valid_to, '[)') WITH &&,
 tstzrange(recorded_from, recorded_to, '[)') WITH &&
) WHERE (identifier_type = 'gpu_uuid');
```

DCGM key includes HostEngine/host/epoch/family; a restart changes alias epoch, not GPU CI. PCI BDF uses host + enumeration epoch. MIG GI key includes parent GPU/config epoch/family/GI; MIG CI additionally includes parent GI (CI=0 under two GIs must not collide). MIG resource generation/parent are immutable; new generation creates new resource CIs and closes old hierarchy/allocations temporally. Out-of-order snapshots remain history and cannot reopen old resources as current.

NVSwitch and HCA are independently identifiable physical CIs; IB node GUID and port GUID are separate identity kinds. NVLink links/domain membership are typed temporal relations, not fabricated UUID aliases. Allowed endpoint types/direction: pcie_parent hardware→hardware; nvlink_connected_to GPU/NVSwitch↔GPU/NVSwitch; nvlink_domain_member GPU/NVSwitch→declared domain CI; hca_port HCA→Port; ib_fabric_member Port/HCA→declared fabric CI. Unknown scope/evidence produces unresolved/candidate, never guessed links. No blanket one-peer exclusion on NVLink/IB connectivity.

### Temporal ownership, placement and IP
- Project/deployment references and all relation endpoints use same-tenant composite FKs. Deployment must belong to the selected project. Cross-project sharing requires explicit policy, never duplicate physical CIs. Close old association instead of mutating its project ID.
- Exclusive slot installation and component realization exclude overlaps on slot and on physical component, within the same fact layer and overlapping valid+recorded ranges; corrections close the recorded range. Expected slots do not acquire physical CI identity through matching alone.
- Rack U occupancy uses numeric `[u_start,u_start+u_height)`; capacity end is rack_height_u+1. 0.5U requires explicit rack/device support. `both`/full-depth occupies front and rear; expand occupancy into those faces within the same transaction. Exclude Rack+face+U-range+valid-time+recorded-time overlap within the same planned/observed fact layer. Planned versus observed mismatch is evidence, not a cross-layer uniqueness violation.
- IPv4/IPv6 use native inet/cidr and a family/prefix CHECK (IPv4 ≤32, IPv6 ≤128). Domain/interface/FK/project relations must be authorized and tenant-consistent. Exclusive active address ownership key is tenant + address_domain_id + family + normalized host address; released/history rows cannot block reuse after valid-time closure. Planned/reserved/assigned active allocations reserve the address; fact-state changes cannot bypass exclusivity.
- Anycast uses an explicit shared_group with authorized member interfaces. One canonical address reservation per domain/address/active time is either exclusive or shared; shared members reference that reservation/group. Concurrent unicast versus shared ownership conflicts. Never rely on `WHERE address_usage='unicast'` alone, which would let a shared record steal the same address. Multicast is explicit group membership, not an exclusive host allocation.
- Validate/commit repeats uniqueness checks inside the write transaction; DB constraints are final authority. Conflict aborts ALL assignments/revision/outbox of that draft. Idempotency receipt and changes commit atomically; recovery reads stored result and never creates a second revision.

Required implementation cases: two hosts gpu_id=0; restart same GPU; same BDF different hosts; same MIG CI number under different GIs/epochs; provider UUID conflict; historical correction; cross-tenant endpoint; duplicate/concurrent IP; unicast/shared collision; half-U adjacency; published Release still reads old values after live observations.

### Infrastructure catalog implementation

Store typed model profile columns in `cmdb.infrastructure_profile` keyed by exact ModelRevision; store breakout modes in `cmdb.port_breakout_mode` with composite FK to the source PortTemplate. Enforce category, positive bounds, voltage/rail/power ranges and immutable published content. Revision origin project is a tenant-scoped FK; based-on Revision is a provenance link whose visibility is checked by the Domain Service. Existing Expected port rows reference the exact immutable source template and require no duplicate mutable capability store. Category mismatch must reject asset binding. Candidate validation/publication reuse the catalog service; no new workflow engine or arbitrary EAV fields.

Low-frequency extensions use `model_extension_schema` (immutable closed JSON Schema, scope, source and version); `model_revision.extension_schema_id` references it, and the existing controlled `extensions JSONB` is validated by the domain service. Core switch/geometry/electrical values remain typed columns. Published revisions and registered schema definitions cannot be rewritten; no unconstrained schema-less enrichment path is introduced.

### Schema 15–16: type ownership and official reference configurations

`product_model.model_type` is the immutable category owner. Database triggers constrain ModelVariant entity_scope and infrastructure_profile category to that owner (legacy generic `other` remains explicit). Draft/candidate edits replace typed template rows in one transaction with exact content ETag and command receipt; published rows keep existing immutability guards. Source-backed reference configurations are appended as new candidates, never overwriting older seed/published revisions. Initial data includes versioned extension definitions and per-field evidence, not physical observed CIs or project configurations.

### Schema 17 — inventory candidate / human identity decision

`identity_candidate(candidate_id → fact_observation, tenant_id, proposed_ci_id, parent_ci_id, created_at)` is immutable; a proposal deliberately has no FK to physical CI. The parent has a tenant-composite CI FK. A trigger verifies tenant, proposed identity, parent and eligible typed inventory assertion against the immutable receipt. Eligible schema-14 receipts are indexed into candidates without rewriting assertions or creating physical hardware.

`identity_decision(observation_id, tenant_id, target_ci_id, decision, reason, evidence_refs, actor_id, decided_at)` has a composite candidate FK, tenant-composite target CI FK, one decision per candidate, reject/null-target consistency, nonempty reason/evidence and append-only enforcement. Raw assertion status never changes. Review-state read projections derive from the decision.

Use existing `hardware_component`, `hardware_component_period`, `external_ref`, CI event, Outbox and idempotency receipt tables. No parallel canonical identity store or generic EAV is added. Current GPU UUID uniqueness and scoped alias exclusion constraints remain active. Period replacement splits valid-time history and closes recorded-time history; runtime epoch changes similarly retain prior knowledge. All canonical effects and review evidence commit in one transaction.

### Hardware composition implementation — schema 18

`component_realization` is immutable identity with composite tenant/asset/Expected and tenant/component FKs; `component_realization_period` preserves valid and recorded ranges. Exclusions prevent one actual component from simultaneously fulfilling two expectations; expectation row locking and temporal quantity checks enforce template capacity. Rebinding corrects the old timeline without deleting either Expected or physical identity.

`hardware_slot` records evidenced individual physical positions (capacity 1), independently of Expected slot aggregates. `component_installation` stores immutable periods with separate valid/recorded times, composite tenant endpoints, Host/type validation and GiST exclusions on slot and component. Corrections only close recorded ranges and append bounded valid history. Hardware parent coverage may span adjacent temporal versions of the same parent; containment cycles are forbidden. Domain writes lock the root before components and commit canonical events/Outbox with receipts.

### MIG implementation — schema 19

- `mig_generation` and bitemporal `mig_configuration_period` pin the physical GPU and opaque epoch. Exclude overlapping configuration periods for the same tenant/GPU; a generation's physical parent must be a GPU.
- `mig_resource` references a distinct `mig_resource` CI, physical GPU, optional parent GI and generation. Composite parent FK includes tenant/GPU/generation/GI number; conditional non-null checks distinguish GI from CI. Unique GI and parent-scoped CI numeric positions, immutable identity/profile, and same-family MIG UUID uniqueness prevent accidental reuse.
- `mig_resource_period` preserves valid/recorded ranges and provenance; database checks configuration and parent GI lifetime coverage. `mig_review` is append-only and references the immutable observation, reviewer, evidence, decision and resulting GPU revision.
- Root-before-GPU locks serialize reconciliation with physical inventory changes. Resource/alias creation uses GI-then-CI COPY; closure/history and canonical event/Outbox writes use set operations. Dynamic resources are not inserted into `hardware_component` and do not inflate physical inventory counts. Authorization inherits the physical GPU's currently authorized Host, including historical ended resources.
- Reconfiguration preserves prior aliases and remaps historical `parent_external_ref_id` consistently. Existing scheduler allocation projections are not fabricated; runtime-allocation ingestion/retention remains a subsequent GPU roadmap task.

### Schema 20: physical PCIe and NVLink facts

`hardware_relation` has an immutable tenant-scoped identity and typed hardware endpoints. `hardware_relation_period` stores direction, technology, nullable declared bandwidth, observed fact layer, exact Observation reference, provenance and both time dimensions as typed columns. NVLink identities order endpoints canonically. Period exclusions enforce one version per relationship and one PCIe parent per child at overlapping valid/recorded times; NVLink has no one-peer exclusion.

Database guards reject self links, non-physical endpoints, cross-tenant references, NVLink endpoints other than GPU/NVSwitch, incorrect direction/technology, PCIe cross-Host relationships, and PCIe cycles across overlapping temporal intervals. Recursive PCIe paths are bounded at 64; exceeding the bound fails explicitly. History rows allow recorded-range closure only. Review records and relation identities are immutable. Changing bandwidth uses a new effective interval, not an in-place overwrite; ending a relation requires explicit evidence and valid_to. Published consumer revisions will reference exact immutable periods, not current relation rows.

This increment does not implement HCA→Port, IB fabric or NVLink domain membership with placeholder CIs. Those retain §12's typed endpoint policy and are implemented with the physical port/domain capabilities.

### Schemas 21–22: termination points and physical connection history

Schema 21 adds typed `termination_point`, `network_port_period` and `network_interface_period`. Tenant composite FKs, immutable physical parent/kind, GUID uniqueness, temporal version/name exclusions and component-owner validation enforce stable identity. IB GUID is stored in each port period as well as the identity record, allowing one-time null→known enrichment without leaking future knowledge into historical reads. MAC aliases use the existing scoped `external_ref`; interface→port mapping validates physical parent and fact layer. Supported speeds, configured speed and operational speed remain separate typed facts.

Schema 22 adds immutable `physical_connection`, bitemporal `connection_period` and trigger-maintained `connection_port_occupancy`. Each physical point-to-point period reserves two compatible ports, separately by fact layer and valid/recorded intervals. Temporal exclusion rejects overlapping occupancy, including connections expressed via interfaces. Known cable assets have matching temporal exclusivity. Period guards check endpoint owners, physical mapping and Ethernet/IB technology. Active connections prevent silent interface remapping and port-technology changes. Explicit end closes recorded knowledge and inserts a bounded historical period atomically with occupancy. These tables do not substitute for logical IB fabric/NVLink domain membership or immutable consumer Revision manifests.

### Schema 23: rack placement identity, occupancy and model consistency

`rack_placement` stores stable tenant-scoped relation identity (rack asset, mounted asset, fact layer, revision). `rack_placement_period` stores typed half-U start/height, explicit front/rear/both face, pinned rack/device model revisions, rack usable capacity, optional height exception and bitemporal evidence. Composite tenant FKs and immutable identity/history guards are mandatory. Racks cannot be mounted inside racks through this command.

GiST exclusions cover rack + overlapping U range + intersecting face range + fact layer + valid/recorded intervals. A both-face record intersects front and rear; front and rear are independently addressable. A second exclusion prevents one asset occupying two positions in the same layer/time. Planned and observed occupancy remain separate. Capacity bounds, exact effective rack-model binding and device-height/exception checks run in database guards, not only handlers. Truncated historical copies retain their original model evidence rather than being reinterpreted using later bindings. A model-binding insertion checks overlapping placement periods so capacity/height cannot be invalidated through another write path.

Physical-fit evaluation is explicitly not_evaluable in this increment; no canvas coordinates, inferred rail geometry, power state or acceptance status are stored as physical facts.

### Schema 24: scoped address domains and canonical prefixes

`ip_address_domain` stores tenant, explicit scope_type, optional project/deployment, name, VRF reference, description, revision 1 and creation audit metadata. Composite Tenant→Project and Project→Deployment foreign keys plus a scope-shape CHECK prevent mismatched references. Display names are not identity keys and are not globally unique.

`ip_prefix` stores native cidr, optional inet gateway, address_domain_id, valid_from, description and creation metadata. Domain FK includes tenant. UNIQUE(tenant_id,address_domain_id,prefix) prevents canonical duplicates while allowing the same network in independent domains. A database CHECK enforces gateway family, host mask and subnet containment. Parent/child prefixes are allowed; prefix registration is not an IP allocation collision check. These first-version records cannot be overwritten/deleted directly; future metadata/lifecycle changes require an explicit versioned command rather than replacing their stable identities.

The existing cmdb.ipam.read/manage permissions are activated as project permissions, with the documented NE baseline. Asset update permissions do not imply IPAM access. No IP assignment, IP Plan revision or consumer snapshot table is fabricated by this increment.

### Implemented immutable capture and cable profiles (schema 25)
`revision` stores the exact contract manifest, engineering scope, valid/known cut and hashes. `revision_member` contains stable object IDs and explicit nullable typed FK columns (exactly one selected by section), including composite asset/assignment version references and tenant-scoped temporal row references. Published global/tenant model references are scope checked. Members are inserted before the manifest under a deferred FK, then sealed; updates/deletes are rejected. No universal current-value JSONB table is introduced. Ordered version/content tuples produce per-section hashes; later recorded_to closure is excluded from content hashes.

`cable_period` pins a cable Asset, strong typed specifications, fact layer, valid/recorded ranges and provenance. Exclusion prevents overlapping profiles within each fact layer. Unknown numeric facts remain NULL; unknown categorical specifications are explicit `unknown`. Existing external_ref rows now have the same knowledge-closure-only immutability guard as other typed history.


### Schema 26: asset identity reconciliation

external_ref adds optional manufacturer_id, required for root-asset serial_number/service_tag. Exclusion constraints enforce manufacturer/family uniqueness across providers and prohibit overlapping differing serial values/manufacturers on one asset. A trigger enforces root asset family and excludes runtime/parent scope. Existing candidate/decision tables accept identity.external_ref for same-CI confirmation or rejection. Immutable old revision hashes exclude the newly added column when NULL; new manufacturer-scoped aliases include it.


### Schema 27: retirement evidence

asset_retirement records asset revision, previous lifecycle, reason, actor and effective/recorded times. Tenant/asset FK and immutable evidence trigger preserve the decision. AssetVersion, change ledger and Outbox update in the same Domain Service transaction. No physical relation is implicitly removed by retirement.


### Schema 28：查询路径优化（2026-11-10）

增加 ci.display_name 的 pg_trgm GIN 索引和 hardware_component_period(tenant_id,ci_id) 索引。check_hardware_period 仅在父 CI 存在 hardware_component 身份时执行祖先递归；外键保证非组件身份没有组件时态行。父子有效期覆盖、身份/租户/型号范围、历史不可改写、真实组件循环规则保持。已通过循环拒绝测试及空库迁移，不改变领域字段或 OpenAPI。


### Schema 29: captured component labels

`revision_member.display_name` preserves the component label at capture; new component member content hashes include the label. This is presentation metadata attached to exact typed member versions, not a second JSON fact store. Existing immutable snapshots are not rewritten or backfilled from current CI labels. A pre-label snapshot with component members cannot serve that new engineering section and returns an explicit availability error. Other typed facts continue to use their immutable history FKs.

### 2026-11-12 — Source-backed planning connections

Explicit, reviewed device/port names can create planned Port/Connection facts before full specifications are available. `port_kind=unknown` and empty `supported_speed_bps` mean unprovided capability, never zero capability or observed hardware. Exact root-template names may enrich from the bound published Model Revision; no inferred breakout, component ownership, MAC, or cable-speed-to-port-capability conversion.

Migration 42 adds `unknown` to the internal physical connection technology category only for incomplete planned connections. Existing CI identities, immutable connection endpoints, bitemporal periods, port occupancy, scope authorization and provenance remain enforced. Known incompatible technologies remain rejected; observed connections still require compatible known technology and observed backing ports. Endpoint specification enrichment preserves history and may enrich an unknown planned connection only without contradicting its other endpoint. Unknown specifications remain a preparation warning, never a compatibility/acceptance success.

### Source-backed planning completeness correction (2026-11-12)

A planned rack placement with known U start, device height and mounting face does not require a published rack model. Migration 44 permits null rack model/capacity for this planned case, returning `u_validation=not_evaluable`; known capacity, face/U overlap, asset occupancy, tenant scope and temporal immutability remain enforced. Observed placement retains its geometry requirement. Unknown device height/face is never replaced with invented defaults.

The existing versioned `asset.attributes.reviewed_import` stores the closed `CmdbReviewedImportDetails` structure exposed as `source_details`, not arbitrary candidate JSON. Source detail enrichment uses the CMDB domain adapter and existing asset-version/event/outbox writers. Source cable profiles use typed cable periods and Kickoff provenance. Supplementary evidence does not mutate a frozen CMDB Revision or make source template text an observed component identity.

## 2026-11-16 / migration 00060：型号装配与Planning资产归属

- cmdb.assembly_template为Model Revision下的强类型模板表；模板路径主键、资产类型、数量、成员型号FK、端口前缀、外联用途、半U参数和face，published后沿原模板不可变规则。
- infrastructure_profile.compute_platform为可选受控六平台枚举；不增加第二套型号类型。
- asset与asset_version成对增加parent_asset_id/assembly_template_path；同租户父FK、非空路径、父索引；领域服务检查父级授权项目。循环检测在数据库内用同租户装配事务锁，防止并发各写半条环。
- 资产创建、COPY批量入库和每次版本捕获均显式列清单。规划装配变更写新asset_version/变更事件；既有Revision继续读旧版本。不是对实际安装领域关系的完整双时态替代。
- 不迁移已确认旧服务器为整柜，不修改旧发布型号或历史项目事实。新精确发布版本由正常审核发布API写入。

## Fabric discovery implementation increment — 2026-11-16

Implemented by goose00062/00063, without changing stable CI identity, Planning facts or the frozen Topology Planning query semantics:

- The existing `network_port_period` / `network_interface_period` temporal exclusions include `fact_state`. The same stable endpoint may retain planned and observed periods concurrently; within each layer, the original identity and owner/component/name temporal uniqueness remains enforced. Unknown collector MAC, physical-port binding or supported speeds cannot clear previously confirmed actual values. An explicit correction remains distinct from missing collection data.
- Typed `network_software_period`, `network_interface_state_period` and `network_adjacency_period` hold observed NOS, operational interface values and LLDP/IB adjacency respectively, with valid/recorded time and canonical provenance. They are not a second asset registry or arbitrary JSONB current-value store. Adjacency is not a Cable. Both neighbor endpoints resolve through exact authorized project identities; unresolved neighbors retain execution evidence, not invented edges.
- Only the trusted Fabric application bridge registers its four granted observation fields and materializes deterministic values through CMDB-owned commands. Public browser observation intake remains subject to its original producer/authority/candidate rules. `accepted` means reconciled canonical observation; it does not mean verified, device implementation complete or engineering acceptance.
- Fabric owns immutable onboarding/progress records referencing original CI, project/deployment, fixed input/intent and Keel Execution. CMDB composes a live read-only projection through the published Fabric application reader; no duplicate progress writer or manual lifecycle synchronization exists. The projection is not captured into historical asset versions. This first producer covers switches/routers; project summary totals explicitly count those current assigned network devices, not all project assets.
- LLDP exact-name/MAC and current endpoint lookups use dedicated narrow indexes. There is no per-project full topology download or scan for task preview/progress reads.

Full actual network delivery and capture of the new typed operational periods into a qualified actual Revision remain Fabric F8 work. This increment does not enable Topology's later lifecycle views or claim that they already consume these new typed periods.
