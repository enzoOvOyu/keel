# Execution Center — scope and time

Authority: latest user instruction (scope/time as primary, no need to focus on canvas), Flows taskbook §2.4/§6, KESTRA-ADOPTION-AND-INTEGRATION §14–15, global KEEL-GLOBAL-DESIGN-SYSTEM and COMPONENT-STACK-AND-REUSE, original API Governance and Flows OpenAPI. Current user instruction specializes the prior graph-first layout; it does not change Kestra or domain ownership.

| User/design requirement | Actual mapping |
|---|---|
| See where a batch was submitted | Current-page optional dispatch metadata from exact persisted submissions; detail uses existing Auto Job request's unique stable asset IDs, not task counts or inferred names |
| See who and when | IAM actor reference/current display name, original submission receipt time, native start/end and elapsed time, with explicit non-acknowledgement semantics |
| Search by time | Existing started_after/before now used in UI/URL, native filtering before pagination; invalid/inverted ranges rejected; real boundary evidence in time-range.json |
| Understand results per target | Exact unique target_id from task report, or schema-validated owning-module asset_id output; no name approximation, fake completion, business state transition or CMDB writes |
| Canvas secondary | Default Scope & time; TaskRun timeline and execution graph remain separate opt-in tabs; default does not fetch graph |
| Existing operational tools | Logs/inputs/outputs/files/source, TaskRun selection, native controls, AI fix links and parent/child links retained; action permissions unchanged |
| Real local trials | Classified as local-only even after native replay; actual script exit code from Kestra artifact shown independently from engine collection SUCCESS |
| Authorization/context | Existing project route + server scope; Auto Jobs metadata additionally requires autojobs.execution.read; absent records/permission remain unknown |
| Shared UI and density | Existing Shell/Header, Field/Select, Collection/TanStack table, tabs and shared semantic tokens; no new dependency or page framework |

Implementation is isolated in `/tmp/keel-flows-execution-center`, `feat/flows-execution-center`; preview http://localhost:5190 / API8088, no main merge or main-service restart. The main worktree contains concurrent Fabric0.14 and design changes; this branch starts from the last committed main state and never copies or overwrites those edits. Preview disables shared background consumers/bootstrap and uses unique service names.

Formal Flows API **2.5.0** adds only optional `WorkbenchExecutionSummary.dispatch` and an existing permission in workbench context. Semantics and native time-filter correction are recorded in `contracts/FLOWS-API-BASELINE.md` §8 and API inventory. Go/TypeScript generated artifacts follow the original toolchain. No new endpoint, migration, scheduler, executor, device bridge or result database.

Known boundaries: native trigger runs without a Keel receipt have unknown submission/actor scope; raw manual inputs have no generic device contract. No anchor identity, scheduled dispatch time or per-device acknowledgement/start/end is invented. Names shown in device rows are actual reported output, not current CMDB facts. Known Fabric output versions are consumed only after their owning registered schema validates; other versions stay available through raw outputs/files. Referenced asset IDs remain the scope authority. Native engine SUCCESS does not mean devices or business delivery succeeded.

Verification artifacts are actual read-only queries against existing authorized execution history. No device commands or new executions are triggered by this acceptance. Temporary QA authentication is removed after checks. `api-result.json` validates current responses/schema, pagination/cursor isolation and invalid times; `time-range.json` proves the upper boundary applies to start even when end is later. Focused DB-backed Go tests check permission, project and revision isolation without altering permissions/bindings. Screenshots/browser-result.json cover the actual worktree preview.

Checks passed: 21 Node presentation/document/graph/config tests; focused Go tests and the opt-in TestDispatchMetadataLiveScopeAndPermission against the actual local DB; original check-flows-generated.sh (lint/bundle/Go/TS drift + affected packages); TypeScript/Vite build; focused ESLint. Existing chunk-size/Library mixed-import and contract warnings remain. Real browser 1440/1920/1280, Chinese/English, scope matching, time filtering, deep-link refresh and local-trial exit output passed with zero page/API errors; default view made no graph requests. No hardware command or execution was submitted.

Primary source for the time-range adapter correction: Kestra v2.0.7 `webserver/.../utils/QueryFilterUtils.java` (updateFilters rewrites START_DATE operands) and `jdbc/.../repository/AbstractJdbcExecutionRepository.java` (dateFilter selects the actual column for native interval bounds), verified from the pinned local upstream checkout and the running engine. This is an adapter correction to existing public started_before semantics.
