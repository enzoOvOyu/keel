
# CODEX START HERE — Keel V2 Greenfield

**Read this file first. It is the execution entrypoint, not a substitute for module specifications.**

## 1. Mission

Build one coherent GPU data-center engineering delivery product:

`Kickoff -> three scenario preparations -> staged Fabric/Provision implementation -> continuous CMDB enrichment -> Topology engineering evidence -> later formal acceptance -> CMDB operations foundation`

Keel is not a bundle of unrelated CMDB, IPAM, topology, network automation and provisioning products. All modules share Tenant/Project/Deployment context, CI identity, immutable releases, provenance and one Design System.

## 2. Read only these documents first

1. `00-master/DOCUMENT-INDEX-AND-AUTHORITY.md`
2. `00-master/FINAL-ENGINEERING-IMPLEMENTATION-BASELINE.md`
3. `00-master/PHASE-EXECUTION-AND-ACCEPTANCE.md`
4. `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md`
5. `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`
6. `01-platform-foundation/COMPONENT-STACK-AND-REUSE.md`
7. `01-platform-foundation/CODE-STANDARDS.md`

Then read only the documents for the active phase. Do not read the whole package for every task.

## 3. Frozen technical decisions

- Greenfield: do not inspect, copy, review or port old code. Supplied design documents and optional data exports are business evidence only.
- Backend: Go modular monolith + PostgreSQL. Frontend: React + TypeScript + Vite.
- HTTP API: OpenAPI 3.1, `/api/v1`, JSON `snake_case`, UTC timestamps, cursor pagination only.
- UI: shadcn/ui + Radix + selected TanStack/ECharts/XYFlow libraries. Do not build base controls/table/form/chart/graph engines or add a second component library.
- Object storage: S3-compatible API; MinIO is the development backend.
- Kickoff import/projection jobs: bounded PostgreSQL-backed worker only. Kestra is reserved for later infrastructure execution.
- Tenant is the security boundary. Project belongs to one Tenant; Deployment belongs to one Project. Enforce all scope checks server-side.
- CMDB `ci_id` is the only CI primary key. `asset_id`, `component_id`, `interface_id` and `port_id` are typed aliases of that same UUID.
- All external identifiers are scoped aliases in one `external_ref` store. DCGM numeric IDs, PCI BDF, hostname, MAC and IP are not universal primary keys.
- Expected Component and physical Component CI are separate; connect them through a realization relation.
- CMDB preserves planned, expected, observed and verified facts. Never overwrite planning history with later observations.
- Relationships are bitemporal. PostgreSQL first; no graph DB until benchmarks prove need.
- IPAM has one writer: CMDB/platform IPAM Domain Service. Kickoff Fabric tab is the IP Plan import/review UI. Fabric consumes the published Network Input Release.
- Kickoff scenario keys: `topology`, `fabric`, `provisioning`. Release types: `topology_input`, `network_input`, `provision_input`.
- Cross-module handoffs use immutable Release IDs, exact source revisions, CMDB revision, schema version, snapshot hash and ConsumerReceipt. Never silently consume latest during a plan/execution.
- Topology has Planning, Network Implementation and Installed stages. Planned/logical and observed/physical data remain separate.
- Fabric is an interactive engineering workbench, not a fixed wizard or one-click push.
- Provision is real-hardware discovery-driven; do not invent OS/firmware/driver compatibility before lab validation.
- Kestra owns generic infrastructure execution. Do not build a competing scheduler, worker, SSH runner or Flow runtime.
- High-frequency telemetry remains outside CMDB. Scheduler/Kubernetes/DRA remains allocation authority; CMDB consumes read-only allocation projections.

## 4. Current build sequence

0. Foundation.
1. Login/Admin/RBAC.
2. Project/Deployment.
3. CMDB.
4. Kickoff.
5. Topology.
6. Kestra integration.
7. Fabric.
8. Provision.
9. Later independent Acceptance/Validation and operations products.

Use `PHASE-EXECUTION-AND-ACCEPTANCE.md` for exact slices and exit criteria. Do not implement later products during an earlier phase.

## 5. Code and delivery rules

- OpenAPI first; then migration/domain service/handler; then generated client and UI.
- Keep module ownership clear. No cross-module private-table writes.
- Use the selected official component libraries and page Blocks. No duplicate primitives.
- Chinese comments explain complex domain rules and non-obvious constraints only.
- Build vertical slices. Avoid broad repository review, excessive abstraction, excessive test suites and repeated full builds.
- Every visible button must have a real action. No fake success or mock business data in production paths.
- Every collection is server-paginated. Bulk writes are batched, idempotent and return item-level results.
- Every phase must run migrations from an empty DB and pass its documented authorization/domain/integration/UI acceptance.

## 6. First task

Execute only Phase 0 from `00-master/PHASE-EXECUTION-AND-ACCEPTANCE.md`. Use `CODEX-PHASE-0-TASK.md` as the task prompt. Stop after Phase 0 acceptance and report results; do not continue into Login/Admin without authorization.



## V2.1.5 final-review rule
The package has passed its final design consistency review for phased implementation. Do not perform another full-package review before coding. Read `00-master/DOCUMENT-INDEX-AND-AUTHORITY.md` for the task-specific authoritative docs. Do not add architecture or product scope unless a concrete acceptance case fails and an ADR is approved.

## Kickoff AI dependency (frozen)
- Engineering Skill domain knowledge comes from the versioned approved Knowledge Pack; read `05-kickoff/04-agent-skill/SKILL-KNOWLEDGE-SOURCES-AND-GOVERNANCE.md`.
- AI providers/models are configured in Admin through the shared AI Gateway; read `01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md`.
- Implement AI Provider Admin + Gateway in Phase 1; integrate Skill in Phase 4. Do not hardcode vendor SDKs or API keys in Kickoff. If AI is unavailable, deterministic/manual workflow continues.


## Final dependency rules (V2.1.7)
- Read `00-master/PRODUCT-READINESS-AND-OPEN-DECISIONS.md` for the only consolidated phase dependency matrix.
- SecretStore V1 is AES-256-GCM encrypted PostgreSQL with `KEEL_SECRET_MASTER_KEY`; do not introduce Vault as a required service.
- Kickoff files are scanned by ClamAV before parsing. V1 supports XLSX/CSV/digital-text PDF/JSON/YAML; no legacy XLS, scanned-PDF OCR or arbitrary web crawling.
- Use OpenTelemetry Collector -> Loki; do not choose Alloy.
- AI Provider/Gateway is Phase 1; Knowledge Sources tab/Knowledge Pack/EngineeringSkillRunner is Phase 4.
- Tenant AI processing defaults off. Provider configuration alone does not authorize sending project files to a model.
- V1 model calls are text + structured JSON through OpenAI-compatible Chat Completions. No model tool calling; Go EngineeringSkillRunner calls internal services.
- Project files are per-import evidence, never global Knowledge Pack sources. Official source content must be explicitly uploaded, scanned and approved.
