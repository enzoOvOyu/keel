
# Keel V2 Phase Execution & Acceptance Plan

**This is the executable project plan. It does not expand product scope.**

## 1. Delivery rules

- Implement one phase at a time, but use vertical slices inside each phase so UI/API/domain are proven together.
- OpenAPI first for every operation; migrations before handler; generated client before UI integration.
- No phase may depend on unimplemented future product behavior. Use explicit unavailable/unsupported states.
- A phase exit requires its listed business flow to work against PostgreSQL and real APIs, not mock-only screens.

## 2. Phase-to-document authority map

The active phase must follow the exact authoritative documents below. `CODEX-START-HERE.md` and this plan are navigation/execution controls; module documents define detailed requirements. Do not read the entire package for each task.

| Phase | Scope | Required authoritative documents | UI/UX authority |
|---|---|---|---|
| 0 | Foundation | `01-platform-foundation/TECHNICAL-FOUNDATION.md`, `TECH-STACK-DECISIONS.md`, `CODE-STANDARDS.md`, `OBJECT-STORAGE-S3-CONTRACT.md`, `PLATFORM-LOGGING-AND-AUDIT-CONTRACT.md`, `06-shared-contracts/API-CONTRACT-GOVERNANCE.md` | `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`, `COMPONENT-STACK-AND-REUSE.md`, `FRONTEND-IMPLEMENTATION-MATRIX.md` |
| 1 | Login/Admin/RBAC | `02-login-admin-rbac/LOGIN-ADMIN-RBAC.md`, `ADMIN-UI-AND-API-DETAILS.md`, `ROLE-PERMISSION-BASELINE.md`, `permission-catalog.json`, AI Provider contract in `01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md` | Global Design System + Admin UI/API details + role UX rules in global system |
| 2 | Project/Deployment | `03-project/PROJECT-MODULE.md`, `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md`, `00-master/ROUTES-AND-NAVIGATION.md` | Global Design System + Project module page contract |
| 3 | CMDB | Entire relevant `04-cmdb/` authority: `00-overview/PRODUCT-AND-SCOPE.md`, `01-domain-model/ASSET-AND-MODEL-RULES.md`, `CANONICAL-CMDB-MODEL.md`, `02-backend/BACKEND-ARCHITECTURE.md`, `04-api/API-CONTRACTS.md`, `08-gpu-identity/`, `09-temporal-graph/`, `10-authority/`, `11-query-model/`, `13-database/`, plus `06-shared-contracts/` contracts | `04-cmdb/03-frontend/CMDB-UI-UX-SPEC.md` + Global Design System |
| 4 | Kickoff | Relevant `05-kickoff/` domain, ingestion, scenarios, skill, API, UX, schema, acceptance, performance and operations documents; CMDB rules/API; AI Provider contract; `06-shared-contracts/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md` | `05-kickoff/06-ux/UX-INTERACTION-STANDARDS.md`, `INTERACTION-FLOWS-DETAILED.md` + Global Design System |
| 5 | Topology | `10-topology/TOPOLOGY-FIVE-WORKSPACES.md`, `10-topology/IMPLEMENTATION-PLAN.md`, `06-shared-contracts/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md`, CMDB canonical model and Kickoff Release contracts | Topology five-workspace visual grammars + Global Design System |
| 6 | Kestra | `09-future-modules/KESTRA-ADOPTION-AND-INTEGRATION.md`, `00-master/KEEL-INTEGRATION-AND-ADAPTER-BOUNDARIES.md`, `06-shared-contracts/API-CONTRACT-GOVERNANCE.md` | Global Design System; execution-specific interaction from Kestra spec |
| 7 | Fabric | `09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md`, `FABRIC-DETAILED-REQUIREMENTS-REFERENCE.md` (technical reference only), `06-shared-contracts/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md`, CMDB and Kestra contracts | Fabric product/workbench interaction + Global Design System |
| 8 | Provision | `09-future-modules/PROVISION-PRODUCT-DESIGN-BRIEF.md`, CMDB, Kickoff Provision Release and Kestra contracts | Provision product interaction + Global Design System; detailed device procedure only after real hardware |
| 9 | Later products | `00-master/FUTURE-MODULE-CONTRACTS.md` and the relevant approved product specification when available | Global Design System plus that product's approved domain UX; no development until detailed design/contract gate exists |

**Precedence:** The Global Design System defines shared visual and base interaction rules. Module UX specs define domain-specific workflows and visual grammars. A module's specialized information density/visualization is not a violation of global consistency.

## 3. Per-phase UX acceptance gate

For every phase with UI work, acceptance must include four independent dimensions:
1. Business correctness: correct object, state, scope, permissions, API and downstream effect.
2. Information expression: correct domain grammar, hierarchy, density, provenance and unsupported/unknown state.
3. Interaction efficiency: shortest sensible task path, no unnecessary confirmations/re-entry/navigation, recoverable failures.
4. Browser verification: real API-backed states, screenshots at target sizes, keyboard/focus and zh-CN/en-US.

Phase-specific examples:
- Phase 1: role definition vs permission catalog vs role binding are distinct; Provider vs Model vs Task Routing are distinct; connection test, capability test, data-policy review and enablement are distinct.
- Phase 3: large asset list/search, type-aware Asset 360, external identity scope and fact-state semantics are verified.
- Phase 4: representative workbook import, exception-first review, batch decisions, three scenario tabs and Release lifecycle are verified.
- Phase 5: all five topology workspaces are verified against their own visual grammars and anti-hairball contracts.

A generic screenshot of the Shell does not satisfy a module's UI acceptance.

## 4. Phase 0 — Foundation

Slices:
1. Repository, Go/React workspace, lint/format/test commands, CI.
2. PostgreSQL migration runner and empty-database bootstrap.
3. OpenAPI 3.1 root, lint, generated TypeScript client and drift check.
4. Global Design System, shadcn/ui official components/blocks, AppShell, tenant/project context shell and i18n.
5. S3 adapter + MinIO development profile and integration test.
6. Structured logs, request/trace IDs, health/readiness and configuration boundary; use OpenTelemetry Collector -> Loki in development.
7. SecretStore V1 encryption foundation (AES-256-GCM, `KEEL_SECRET_MASTER_KEY`, key version metadata); no Vault dependency.
8. PostgreSQL-backed background job runner skeleton for Kickoff import/projection tasks only (lease, checkpoint, retry, concurrency limit).

Exit: fresh clone can start with documented command; migrations work from empty DB; UI shell works in both locales; generated API client is reproducible; MinIO put/get/head/delete test passes; health/logging works; SecretStore encryption/decryption/rotation-key-version tests pass.

## 5. Phase 1 — Login/Admin/RBAC

**Accepted execution scope adjustment (2026-11-09, explicit user instruction):** for the current P1 rebuild, AI Provider collects name, API endpoint, API key and protocol through SecretStore. External AI stays disabled. Model integration, capability tests, task routing, tenant AI policy and Skill invocation are deferred to Kickoff Skill development. The original AI exit additions below describe that later integration target and are not the current P1 completion gate. Local OIDC protocol tests remain required. Tenant V1 is flat membership plus explicit grants; no nested tenant/inherited project access is introduced. Record unresolved tenant policy in HANDOFF.md.

Slices:
1. User/tenant/membership/role/permission schema and seeds.
2. Local username/password, secure session, logout and bootstrap admin.
3. Tenant switch and server-side tenant isolation.
4. Project-scope permission middleware and authorization tests.
5. Admin tenant/user/role screens and APIs.
6. Optional OIDC provider config/test/enable/disable.
7. Audit event writing and search UI.
8. Loki-compatible platform log backend adapter and read-only UI.
9. Global settings and S3 configuration UI.
10. SecretStore integration for Admin-managed OIDC/SMTP/S3/AI credentials.
11. AI Provider administration, model capability tests, task profiles, tenant AI policy and internal AI Gateway.

Phase 1 AI exit addition: Admin can configure/test/enable an OpenAI-compatible provider/model, configure task routing, manage tenant AI opt-in, store credentials through SecretStore and pass structured-output, timeout, fallback, policy and secret-redaction tests. Knowledge source ingestion/Knowledge Pack is Phase 4, not Phase 1.

Exit: cross-tenant access denied by API tests; local login works without OIDC; enabling/disabling OIDC is configuration-driven; last-admin lockout prevented; audit events immutable; logs redact secrets; Admin can test/enable a provider/model, configure task routing and tenant AI policy, and the internal AI Gateway passes structured-output, timeout, fallback, policy and secret-redaction tests.

## 6. Phase 2 — Project/Deployment

Slices:
1. Tenant-scoped Project CRUD and unique code constraint.
2. Project members and scoped role bindings.
3. Deployment CRUD and active context.
4. Tenant/Project/Deployment switcher behavior.
5. Project Delivery Overview projection with source module status and blockers.

Exit: project creation assigns owner; user sees only authorized tenant projects; project/deployment switching clears stale query data; overview shows source freshness and does not mutate module state.

## 7. Phase 3 — CMDB core and GPU identity

Slices:
1. CI identity and external_ref; Asset ID typed alias; Tenant/project association.
2. Global/Tenant Model Catalog and source evidence; public seed imported as draft.
3. ComponentExpectation, physical Component CI and realization link.
4. Server/GPU/MIG/Interface/Port/Rack/Cable typed domain.
5. Field-level authority, observation, identity conflict and human resolution.
6. Temporal relationships, outbox and as-of queries.
7. IPAM Domain Service and revisioned plan drafts.
8. Asset/GPU search and 360 read projections.
9. CMDB UI: list, detail, catalog, relationship and identity conflict.

Exit: GPU UUID resolves to stable CI/host/model; DCGM ID is scoped; PCI BDF is host-scoped; MIG recreation preserves history; project assignment is temporal; IP conflict enforced in DB; expected/observed never merged.

## 8. Phase 4 — Kickoff

Slices:
1. S3 upload and ImportJob/chunk/checkpoint persistence.
2. ClamAV scan, file inspect/classify/parse/normalize pipeline using the frozen V1 format support.
3. Build the Knowledge Source registry and Knowledge Sources tab within the existing Admin AI page; upload, scan, extract, review and approve official source revisions.
4. Build PostgreSQL full-text + pg_trgm retrieval and publish/activate an immutable Knowledge Pack Revision after labeled retrieval regression.
5. Implement the Go EngineeringSkillRunner using the Phase 1 AI Gateway; model calls only for semantic ambiguity and return structured candidate content, never tool calls.
6. Resolve identity/model/relationships into candidates using CMDB domain services.
7. Exception-first review and batch decisions.
8. Chunked CMDB commit with idempotency and outbox.
9. Topology scenario preparation and readiness.
10. Fabric scenario IP Plan draft -> CMDB IPAM commit -> Network Input Release.
11. Provisioning scenario target references/groups/exceptions and release.
12. Release consumer receipt and stale dependency handling.

Phase 4 prerequisites for full Skill acceptance: Phase 1 AIGateway is deployed; at least one tested provider/model and outbound endpoint are configured; the test tenant has explicitly opted in; ClamAV is reachable; the required official source documents have been uploaded, scanned, approved and included in an active Knowledge Pack; representative sanitized project files are available.

Kickoff deterministic/manual functionality can be delivered and used while AI is disabled. However, Phase 4 is not declared fully complete until the Skill integration gate above passes. If provider, tenant opt-in or Knowledge Pack is missing, the UI must show AI enhancement unavailable and continue deterministic/manual processing; it must not report Skill acceptance as passed.

Exit: AI provider configured through Admin and gateway used by Skill; approved Knowledge Pack revision is recorded; every vendor-derived candidate cites a valid knowledge evidence ref; representative sanitized files import end-to-end; repeat import is idempotent; partial failure resumes by chunk; no direct Agent writes; IPAM commit/release recovery is explicit; three scenario releases are reproducible.

## 9. Phase 5 — Topology

Slices:
1. Snapshot and stage-aware query contract.
2. Global Topology subgraph with bounded expansion.
3. Network Architecture flow and semantic aggregation.
4. Physical Cabling matrix/inventory with exact member drilldown.
5. Physical Link Trace with evidence constraints; logical trace unsupported without FIB.
6. Rack 2D front/rear elevation and placement constraints.
7. Stage A Planning view from Kickoff/CMDB.
8. Stage B/C data contracts for later Fabric/Provision enrichment; no fake actual data.

Exit: five workspaces work on real CMDB/Kickoff data; every edge traces to facts/evidence; anti-hairball budgets hold; snapshots reproducible; no layout writes facts.

## 10. Phase 6 — Kestra integration foundation

Slices:
1. Select/version/deploy Kestra and service account.
2. Keel task catalog and typed input/output schema.
3. Tenant/project RBAC and execution identity mapping.
4. Invocation adapter and idempotency.
5. Status/log/output synchronization and cancellation/retry capability flags.
6. One real test Flow against a safe target.

Exit: Keel launches and tracks a Kestra execution; no secrets exposed; Flow success does not equal domain completion; task capability flags control UI actions.

## 11. Phase 7 — Fabric

Build from the approved Fabric workbench design and detailed reference. Discover actual device/NOS capability during the project. Implement one complete device-family vertical slice before broadening adapters.

Exit: user can design/inspect/compile/diff/validate a selected scope, approve a ChangeSet, execute a safe batch through Kestra and verify observed state/CMDB enrichment.

## 12. Phase 8 — Provision

Do not freeze detailed install matrix before real hardware is available. First lab slice must cover one real server/BMC/boot path, then extend to additional device roles and platforms based on evidence.

Exit: discovery resolves real hardware into CMDB, a validated installation task runs through Kestra, per-device results are captured, post-install observations enrich CMDB and failures can be resumed safely.

## 13. Global Definition of Done

A phase is complete only when:
1. OpenAPI contract is present, linted and generated client is current.
2. DB migrations run from an empty database.
3. Tenant/project/deployment authorization tests pass.
4. Domain invariants and critical integration tests pass.
5. UI uses selected shared components and real APIs.
6. zh-CN/en-US, keyboard/accessibility and all required UI states work.
7. Retry/idempotency/stale input/partial success semantics are demonstrated.
8. Performance is measured against the phase data profile.
9. Known limitations and external dependencies are documented.
10. Domain UX acceptance passed; real-browser screenshots and interaction evidence are attached for every UI-bearing slice.

