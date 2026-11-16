# Cross-Module API Contract Governance

## 1. Single source
OpenAPI 3.1 is the single source of truth for HTTP APIs. Keep specs in `contracts/openapi/` grouped by domain or a single root spec with references. Generate/validate frontend types from these contracts.

## 2. Common context headers/fields
- `X-Request-ID` (or platform standard)
- authenticated session
- project scope from route/body/context, validated server-side
- deployment_id when operation is deployment-specific
- `If-Match`/revision token for concurrency-sensitive writes where appropriate
- `Idempotency-Key` for retryable create/bulk operations

Do not trust client-supplied project_id without authorization validation.

## 3. Shared response metadata
Where versioned snapshots are relevant:
- schema_version
- project_id
- deployment_id (optional)
- revision_id
- release_id (optional)
- generated_at
- partial/truncated flags where relevant

## 4. API compatibility
- Stable operationId and error codes.
- No module-specific pagination conventions.
- No silent enum semantic changes.
- Breaking changes require API version change or documented compatibility period.
- Consumers must ignore unknown additive fields but reject unsupported schema major versions.
- Contract tests validate producer and consumer.

## 5. Ownership
- Auth/IAM owns session and permission decisions.
- Project owns project membership/context.
- CMDB owns asset/hardware/physical connectivity facts.
- Kickoff owns import/review/release records.
- Topology owns query response projections, not asset facts.
- Future Fabric/Provision/Auto Jobs own their respective business intents/execution.


## 6. Required repository artifacts

- `contracts/openapi/openapi.yaml` (or a modular OpenAPI root with `$ref`) is the authoritative API contract.
- `contracts/schemas/` contains reusable JSON Schema definitions for domain payloads and import/release artifacts.
- `packages/api-client/` is generated from OpenAPI; do not hand-maintain duplicate DTO types.
- Each implemented module contributes its paths/schemas and examples before its handler/UI is considered complete.
- CI must run OpenAPI lint, schema validation and generated-client drift check.
- API descriptions and operation summaries should be bilingual (zh-CN / en-US) for human-facing contracts; property names and enum wire values remain stable English.


## 7. Multi-tenant and observation metadata
All tenant-scoped APIs resolve tenant from authenticated context and validate project/deployment membership. Do not rely on caller-provided tenant_id as authorization proof.

For observed facts written by Fabric/Provision, include:
- `source_system`
- `collector_id`
- `collector_version`
- `observed_at`
- `source_revision_id`
- `evidence_ref`
- `fact_state=observed` or `verified`
- `tenant_id/project_id/deployment_id` as applicable

For CMDB enrichment, use append/versioned observation or explicit fact revision. Do not overwrite planned/expected facts.


## 8. Greenfield API version freeze
All module examples use `/api/v1`. Legacy source documents mentioning `/api/v2` are not authoritative for this new codebase. OpenAPI 3.1 root specs must define the shared server path and module tags consistently.


## 9. Required machine-readable contract artifacts
Markdown API descriptions are design references, not the executable contract. Before implementing an endpoint, create/update the corresponding OpenAPI 3.1 YAML under `contracts/openapi/`:
- `platform.yaml` (auth, tenant, admin, audit, logs, settings, storage)
- `project.yaml`
- `cmdb.yaml` (includes IPAM)
- `kickoff.yaml`
- `topology.yaml`
- later `fabric.yaml` and `provision.yaml`

Use shared components for auth, tenant/project/deployment context, pagination, error envelope, revision/ETag and provenance. Run lint and frontend type generation in CI. Do not hand-maintain a second frontend API type model.


## 10. Canonical ID and DTO mapping
- `ci_id` is the universal CMDB CI primary key.
- `asset_id` is the Asset-class alias of the same UUID, not a second identity.
- `component_id`, `interface_id`, `port_id` are typed API aliases of their CI UUIDs.
- `external_ref_id` is a separate mapping-record ID; provider identifiers are never primary keys.
- API DTOs must use the typed alias appropriate to the endpoint while preserving the same underlying UUID.


## 11. Canonical pagination contract
All collection endpoints use cursor pagination:
- request: `cursor?`, `limit` (default 50, maximum 200), `sort?`, `order?`, filters.
- response: `items`, `next_cursor`, `has_more`.
- `total` is optional and returned only when explicitly requested and affordable.
Do not mix `page/page_size` with cursor pagination in new APIs.

## 12. Cross-module Release Envelope and Consumer Receipt

Every cross-module handoff that must be reproducible uses an immutable Release:
- release_id, release_type, schema_version;
- tenant_id, project_id, deployment_id;
- source_module, source_object_id;
- source_revision_ids[];
- cmdb_revision_id;
- snapshot_hash;
- created_at, created_by;
- provenance_refs[];
- readiness_summary.

Consumer receipt:
- consumer_module;
- release_id;
- consumed_revision;
- consumed_at;
- consumption_status (`accepted`, `rejected`, `stale`, `partially_accepted`);
- rejection_reasons[].

Do not let Fabric/Provision/Topology silently consume `latest` during a long-running operation. A plan/change/execution records the exact Release ID it used. Upstream changes create a stale-input finding and require an explicit rebase or new plan.

## 13. CMDB cross-consumer contract acceptance

CMDB's contract gate is a shared fact lifecycle for Topology/Fabric/Provision, not page endpoint coverage. Use the single editable CMDB fact body at repository `contracts/openapi/cmdb-facts.yaml`, referenced by domain entry `contracts/openapi/cmdb.yaml` and platform entry `contracts/openapi/openapi.yaml`. The former design-package path is a compatibility link only; never maintain a second body. CI must lint the root AND execute Go/TypeScript generation, compile generated code, check drift and validate typed positive/negative payload fixtures. The Go CMDB HTTP client is generated with oapi-codegen; TypeScript uses root-generated types with existing openapi-fetch.

CMDB-owned fact projections reuse the same typed record schemas. Kickoff owns Release/ConsumerReceipt; CMDB owns the revision manifest and enforces exact authorized Release/revision bindings via published service/query contracts. Shared release payload shape is `contracts/schemas/cmdb-consumer-release.schema.json`; it does not implement Kickoff endpoints. Retained immutable revisions cannot silently resolve to latest. Consumer field mappings and source authority rules are part of this gate, even when syntactically valid OpenAPI can generate code.
