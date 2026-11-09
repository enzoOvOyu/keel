
# Keel V2 Final Engineering Implementation Baseline

**Status: approved Greenfield implementation baseline.**

## 1. Product definition

Keel is one GPU data-center engineering delivery product. Its value is connecting the entire project lifecycle, not accumulating independent tools:

`Kickoff -> Topology/Fabric(IPAM)/Provisioning scenario preparation -> CMDB continuous enrichment -> Topology staged engineering views -> Fabric and Provision implementation -> later formal acceptance -> CMDB operations foundation`

One Tenant/Project/Deployment context, one stable CI identity layer, one release contract, one design system. Each module retains its own domain objects and states.

## 2. Product boundaries

- Login: identity and session.
- Admin/RBAC: multi-tenant, users, roles, permission codes, optional OIDC, global settings, audit and platform-log query.
- Project: Project/Deployment/membership and read-only Delivery Overview projection.
- CMDB: canonical CI identity, model catalog, expected/observed hardware, physical relationships, IPAM, provenance, temporal history and read projections.
- Kickoff: multi-source import, deterministic normalization, Skill-assisted ambiguity resolution, review, CMDB commit, three scenario preparation and immutable releases.
- Topology: five engineering workspaces with Planning, Network Implementation and Installed stages; display/check/evidence, not formal acceptance workflow.
- Fabric: interactive network engineering workbench; iterative design, capability discovery, compile/inspect/diff/validate/approve/execute/observe.
- Provision: real-hardware discovery and installation product; vendor/software support is evidence-driven after lab access.
- Kestra: generic execution runtime for long-running infrastructure tasks; Keel does not build a competing scheduler/worker/SSH/Flow engine.
- Future Acceptance/Validation, Fleet, Monitor, Issues, Flows remain separate later products.

## 3. Non-negotiable architecture decisions

1. Greenfield: do not inspect, copy or port old code. User-supplied design/data exports are business evidence only.
2. Go modular monolith + React/TypeScript/Vite + PostgreSQL.
3. OpenAPI 3.1 is the HTTP contract source; API prefix `/api/v1`; JSON `snake_case`; cursor pagination only.
4. shadcn/ui + Radix + selected TanStack/ECharts/XYFlow stack; no second UI library or hand-built primitive engines.
5. S3-compatible object storage; MinIO is development backend.
6. PostgreSQL-backed bounded job runner is used only for Kickoff import/projection background work; Kestra handles later infrastructure execution.
7. Tenant is the security boundary. Project belongs to one Tenant; Deployment belongs to one Project. Every API enforces scope server-side.
8. `ci_id` is the single CMDB CI primary key. `asset_id`, `component_id`, `interface_id`, `port_id` are typed aliases of the same UUID for the relevant CI class.
9. External identifiers are scoped aliases in one `external_ref` store. Never use DCGM numeric ID, PCI BDF, hostname, MAC or IP as universal primary key.
10. ComponentExpectation is not a physical Component CI. Link discovered components through a typed realization relation.
11. CMDB facts preserve planned, expected, observed and verified; no stage overwrites earlier facts.
12. Relationships are first-class and bitemporal (`valid_time`, `recorded_time`). PostgreSQL first; no graph database until benchmarks prove need.
13. IPAM has one writer: CMDB/platform IPAM Domain Service. Kickoff Fabric tab is the import/review UI. Fabric consumes the published IP Plan Release.
14. Kickoff scenario keys are `topology`, `fabric`, `provisioning`; user labels match. Network release type is `network_input`.
15. Cross-module handoffs use immutable Release IDs, source revisions, CMDB revision, schema version, snapshot hash and ConsumerReceipt. Never silently consume latest in a long-running plan/execution.
16. Topology has Planning, Network Implementation and Installed views. Logical/planned and actual/physical layers are never silently merged.
17. Fabric is not a fixed wizard or one-click push flow. Capability is discovered per device/NOS/adapter.
18. Provision compatibility matrices are not frozen before real hardware/lab validation.
19. High-frequency telemetry remains in Monitor/TSDB. Kubernetes/DRA/Slurm remain scheduling authorities; CMDB consumes read-only allocation projections.
20. NetBox/Infrahub/Nautobot/Sunbird are design references; NICo/RMS/Config Manager/Topograph are adapter candidates, not mandatory dependencies.

## 4. Canonical implementation sequence

0. Foundation: repo, Go/React stack, shadcn blocks, design tokens, i18n, OpenAPI pipeline, PostgreSQL migrations, S3/MinIO, structured logs, tenant context, bounded background worker.
1. Login/Admin/RBAC: local auth, optional OIDC, tenants/users/roles/permissions, audit, platform logs, global settings/storage.
2. Project/Deployment: membership, scope, switchers, delivery overview projection.
3. CMDB: CI identity, Global/Tenant Catalog, expectations/realizations, GPU/MIG, temporal graph, authority/observations, IPAM, query projections and UI.
4. Kickoff: async import, Skill ambiguity assistance, review, batch commit, three scenarios, readiness and release.
5. Topology: five workspaces, bounded queries, evidence, anti-hairball, Rack 2D; 3D optional.
6. Kestra adapter: task catalog/contracts, RBAC, invocation, status/log/output, idempotency.
7. Fabric: interactive network engineering implementation.
8. Provision: real hardware discovery and installation implementation.
9. Later independent acceptance and operations products.

Fabric and Provision design refinement may proceed before Phase 6; execution slices require the accepted Kestra adapter.

## 5. Cross-module release contract

A release contains `release_id`, `release_type`, `tenant_id`, `project_id`, `deployment_id`, `schema_version`, `source_module`, `source_revision_ids`, `cmdb_revision_id`, `snapshot_hash`, `created_at`, `created_by`, `provenance_refs`, `readiness_summary`.

ConsumerReceipt contains `consumer_module`, `release_id`, `consumed_revision`, `consumed_at`, `consumption_status`, `rejection_reasons`. Releases are immutable; corrections create a new revision/release.

## 6. UI implementation rule

Use the Global Design System and `FRONTEND-IMPLEMENTATION-MATRIX.md`. Official shadcn/ui blocks are scaffolds, not screenshots to copy blindly. Shared primitives come from the selected libraries; only domain-specific compositions are custom. All pages implement loading, empty, no-results, error, partial, stale, conflict and permission states as applicable.

## 7. Open decisions are phase-specific, not global blockers

Deployment values such as OIDC provider, SMTP, MinIO endpoint, production log backend endpoint, real switch/NOS capability, Kestra worker network and Provision lab hardware are confirmed in the phase that needs them. Codex must not guess them or block unrelated phases.

## 8. Definition of Done

A phase is complete only when OpenAPI is linted, migrations work from empty DB, tenant/project authorization tests pass, domain invariants pass, frontend uses generated API types and real APIs, both locales work, UI states/accessibility pass, retries/idempotency/stale input are demonstrated, and performance is measured against a documented dataset.



## 6. Frozen runtime dependency boundaries

- SecretStore V1: AES-256-GCM encrypted PostgreSQL records; master key injected by `KEEL_SECRET_MASTER_KEY`; no Vault dependency.
- Development logs: OpenTelemetry Collector -> Loki only.
- Kickoff file pipeline: ClamAV scan + Excelize XLSX + standard CSV/JSON + yaml.v3 + Poppler text-PDF extraction; no `.xls` or OCR in V1.
- AI: OpenAI-compatible Chat Completions through AIGateway; text + structured JSON only; no model tool calling or autonomous browsing.
- Skill knowledge: global approved Knowledge Pack from explicitly uploaded official sources; project evidence stays scoped to ImportJob/tenant/project; PostgreSQL FTS + pg_trgm, no vector DB.
- Tenant AI policy defaults off. Admin provider configuration does not imply permission to send tenant documents externally.
- AI Provider/Gateway is Phase 1; Knowledge Pack ingestion and EngineeringSkillRunner are Phase 4.
