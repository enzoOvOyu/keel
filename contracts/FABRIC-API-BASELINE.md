# Fabric API implementation baseline

Date: 2026-11-16. HTTP authority: `openapi/fabric.yaml` **0.1.0**, aggregated by `openapi/openapi.yaml`. This is the first delivered input/intent/advice slice, not completion of F0–F9 or hardware UAT. Existing CMDB1.5.0 / Kickoff1.11.0 / Topology1.6.1 / Flows2.2.0 wire schemas remain unchanged.

## Implemented operations and real consumers

| Operation | Consumer | Authority / effect |
| --- | --- | --- |
| `GET /fabric/workspace` | Project Fabric entry | Authorized project / optional deployment; current accepted immutable input references only |
| `PUT /fabric/workspace` | Input acceptance sheet | Verifies actual `network_input` Release + exact CMDB/IP dependency; revision CAS, immutable input history and genuine consumer receipt. Does not alter CMDB facts |
| `GET /fabric/plan` | Network plan tab | Latest Fabric-owned intent revision, still bound to its original accepted input revision |
| `PUT /fabric/plan` | Plane / role editor | Typed purpose/technology and stable device/plane mappings; exact Release membership, revision CAS; no physical CI/port/cable writes |
| `POST /fabric/assistant` | Contextual engineering advice / failure diagnosis | AIGateway `fabric.planning` / `fabric.diagnostics`; explicit bounded selected scope; no command/config execution, save, approval, CMDB write or progress transition |

Existing producer/consumer operations now implemented for this slice:

- Original Kickoff `fabric` scenario GET/PATCH/validate/preparation/readiness, formal Release publication/list/detail/status/receipts. No new parallel release API. Device-only release membership is explicit selected device IDs, or all captured devices except rack/cable when selection is empty; sorting/hash happen server-side. Empty selected device scope is not a published successful deployment.
- Original `GET /cmdb/projects/{projectId}/fabric-input`: `devices`, `model_revisions`, `interfaces`, `ports`, `connections`. Reads captured immutable records, never latest. Counts before page, page-before-large-model-enrichment, keyset cursors bound to actor/authorization/project/deployment/release/revision/section/limit. Both connection endpoints must belong to selected captured device scope. Stable CI identities and existing typed records are preserved.
- CMDB exposes typed authorized in-process application boundaries used by Fabric; callers do not query CMDB private tables. Kickoff owns publication, CMDB owns facts, Fabric owns input acceptance and intent, Flows owns execution evidence.

## Scope, state and ownership

Route: `/projects/:projectId/fabric`, tabs restore through URL. Requests use the existing project adapter; no login-session project/tenant switching. Permissions come from shared `useEngineering`, not the global-only account session permission list. Backend enforcement remains independent.

`fabric.workspace` points at the current accepted version; `fabric.input_snapshot` retains every accepted dependency set. `fabric.plan_revision.workspace_revision` references that exact immutable input. Updating input does not rewrite older intent or Planning snapshots. Reaccepting the same Release replays the existing workspace/receipt. An older plan is labeled as authored against earlier input, not silently rebased.

No discovery has taken place in this slice. All existing asset lifecycle/fact layers remain unchanged. Input acceptance, a saved plan, AI output, or an existing Flow SUCCESS cannot set “网络实施中/网络实施完成”. Fabric onboarding and completion authority / CMDB read projection remain the next implementation dependency.

Existing Fabric permissions are activated at project scope: DL read/blueprint/approve; NE read/blueprint/configure/deploy; OPS/Observer read. No new tenant selector or generic CMDB status writer. Existing project membership authorization remains in force; existing unrelated module grants are not changed.

## AI boundary

- `fabric.planning` needs project `fabric.blueprint.write`; `fabric.diagnostics` needs `fabric.read` plus authorized Flows execution evidence. Only Fabric task executions in the same deployment can be diagnosed.
- New routes initially reuse an already tested/enabled Flows primary model if one is configured. They are independent records: changing/unbinding Fabric never changes Flows/Kickoff. Provider page exposes separate human-readable Fabric integrations.
- Uses the existing Go Gateway, credential store, protocols, usage records and operation IDs; no fabricated Kickoff import. Selected CI and knowledge chunk IDs are constrained by schema and rechecked by Go.
- Resolves one approved Knowledge Pack version per request, retrieves through the owning Knowledge service, retains source revision/hash/section and resolves citations server-side. Missing reference coverage is explicit; model output remains advisory. `approved_knowledge` source permission is required when a pack is supplied.
- If AI is unavailable, input acceptance, device browsing and manual network intent editing continue. No automatic calls on entering a page, no autonomous tools or external navigation.

## Repository integration map

| Layer | Existing foundation / added implementation |
| --- | --- |
| HTTP / generated types | Original aggregate + new `fabric.yaml`; existing `scripts/generate.sh` / drift check; standalone `fabricclient`, shared TS client |
| Fabric application | `services/api/internal/fabric/{service,assistant}.go`; existing IAM transaction/audit and Project scope services |
| Input producer | Original `kickoff/releases.go`, new scenario handler `kickoff/network_scenario.go`; original Release tables extended with scenario-specific integrity checks |
| Fact projection | `cmdb/fabric_input.go`, original service registration; existing captured revision/asset/port/interface/model/connection records |
| AI / knowledge | Existing AIGateway extended with two explicit operation profiles; Knowledge Service exposes current approved pack reference; existing Flows service exposes authorized Keel execution evidence |
| Persistence | Additive goose00061; Fabric-only workspace/input/intent tables, Kickoff network authoring/version/check records; sqlc-generated models. No frozen CMDB table/model migration |
| Frontend | `features/fabric/Workspace.tsx`, scoped shared AppShell/route, shadcn controls, TanStack queries, shared loading/error/Sheet/Toast and bilingual resources |

## Explicit remaining dependencies

These are not fabricated empty facts or broad workspace admission gates:

1. Fixed IP Plan draft/commit/revision runtime is not implemented by the existing CMDB, so this release path only accepts **no IP dependency**. IP draft/address-domain/source-network-fact/profile references are explicitly unsupported in preparation rather than silently discarded. Implement through their original owners when the corresponding real configuration operation is added.
2. Remaining declared `fabric-input` sections (`termination_points`, address domains, prefixes, IP assignments, source-backed network facts, observed facts) return explicit `FABRIC_SECTION_UNAVAILABLE` until their pinned owner projections are implemented. Current delivered workbench does not call them. Do not treat all 11 section schemas as runtime delivery.
3. Real read-only collector / registered business Job and Binding, device identity reconciliation, authorized Fabric Producer/canonical network writeback and authoritative implementation progress have not been implemented here. No custom SSH worker or second task engine was added.
4. Full Blueprint/Port Intent/configuration/ChangeSet/approval/batch execution/ZTP/NOS/Routing/RoCE and completion delivery remain F2–F9. The current plan editor is initial plane/role intent, not a config compiler or a claimed full Blueprint.
5. The diagnostics UI/API is connected to existing authorized Flows evidence. No real failing Fabric business execution exists yet, so that real hardware diagnostic acceptance is pending; planning advice has been exercised through the real configured Provider.
6. Frozen Topology Planning is unchanged. Network Implementation remains closed until qualified actual facts and a fixed delivery reference exist.

## Acceptance evidence

`docs/qa/fabric-bootstrap/`: explicit independent QA project, six registered planning fixtures, actual snapshot/release/workspace/intent, real Provider advice, browser request timings and desktop screenshots. These are labeled test inputs, not hardware observations or production SLO proof. No hardware/configuration command was executed.

Focused Go tests and isolated PostgreSQL HTTP integration cover release replay, fixed membership/counts/paging, cursor isolation, project isolation, optimistic intent revision, allowed references and no AI fact writes. Prior Topology publication is separately regression-tested. Builds/generation and exact results are recorded in HANDOFF; do not infer unrun tests from this checklist.
