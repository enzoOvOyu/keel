# Keel Auto Jobs — Kestra Adoption and Integration Contract

**Decision:** Adopt Kestra as the execution/workflow foundation. Keel does not build its own generic Auto Jobs engine.

## 1. Responsibility split

Kestra provides:
- workflow/flow runtime;
- scheduler and triggers;
- workers/execution;
- task orchestration;
- execution logs and outputs;
- retry/timeout primitives supported by the selected Kestra version.

Keel provides:
- business-facing task catalog and templates for Fabric/Provision;
- typed and versioned task input/output contracts;
- target resolution using CMDB asset IDs and project/deployment scope;
- Keel RBAC checks before invocation;
- mapping Keel users/projects to Kestra execution identity/namespace;
- invocation adapter;
- execution status/log/output read adapter;
- business state mapping and evidence references;
- UI integrated into Fabric/Provision business pages when those modules are built.

Keel must not reimplement scheduler, worker, generic Flow editor, SSH executor, retry engine or execution log store.

## 2. Integration pattern

`Fabric/Provision Domain Service -> Keel Kestra Adapter -> Kestra API -> Flow Execution -> Kestra Output -> Keel Result Mapper -> Fabric/Provision Domain State`

Do not let the browser call Kestra directly. Credentials and namespace access remain server-side.

## 3. Task catalog contract

Each registered task template should declare:
- `task_key`
- `display_name`
- `domain` (fabric / provision)
- `kestra_namespace`
- `kestra_flow_id`
- `kestra_flow_revision` or immutable version reference
- `input_schema_version`
- `output_schema_version`
- `target_types`
- `required_permissions`
- `supports_dry_run`
- `supports_cancel`
- `supports_retry`
- `supports_rollback`
- `timeout_policy`
- `concurrency_policy`
- `capability_constraints`
- `documentation_ref`

Do not assume every Flow supports retry, rollback, dry-run or cancellation. UI actions are enabled only when the selected Flow contract advertises support.

## 4. Invocation envelope

Minimum input:
- `request_id`
- `project_id`
- `deployment_id` (when applicable)
- `initiated_by`
- `target_assets[]` with stable `asset_id`
- `source_release_id` / `config_artifact_id`
- `task_key`
- `input_schema_version`
- `parameters`
- `idempotency_key`

The adapter validates scope, permission, asset existence, artifact revision and input schema before invoking Kestra.

## 5. Execution mapping

Store a Keel execution reference:
- `keel_execution_id`
- `kestra_execution_id`
- `kestra_namespace`
- `flow_id`
- `flow_revision`
- `task_key`
- `project_id` / `deployment_id`
- target asset IDs
- source release/artifact IDs
- status
- started_at / ended_at
- result reference
- last synchronization time

Keep Kestra execution ID and Keel business operation ID distinct.

## 6. State mapping

Map Kestra-native execution states into a stable Keel adapter state, but retain original Kestra state:
- queued
- running
- paused
- success
- failed
- killed/cancelled
- warning/partial (business-derived only where output contract supports it)
- unknown

A Kestra Flow success is not automatically Fabric Network Ready or Provision Installation Complete. Domain-specific post-checks and validation determine business completion.

## 7. Security and operations

- No Kestra API token in frontend.
- Least-privilege service account and namespace separation.
- Keel authorizes every invocation before forwarding.
- Audit actor, project, deployment, target assets, task key and execution ID.
- Do not log secrets or full credential payloads.
- Adapter handles timeouts, retries and idempotency without duplicating Flow execution.
- Poll/webhook strategy depends on deployed Kestra version and available capabilities; confirm in implementation ADR.

## 8. Implementation order

- Select Kestra version and deployment mode.
- Validate API/auth/namespace/flow execution contract.
- Implement one vertical slice (e.g. Fabric dry-run task or Provision preflight task).
- Add task catalog and schema validation.
- Add status/log/output synchronization.
- Add domain-specific result mapping.
- Expand task templates only when Fabric/Provision workflows are defined.

## 9. Non-goals

- Building a Keel workflow designer.
- Building a Keel scheduler or worker pool.
- Replacing Kestra UI in full.
- Reimplementing SSH execution.
- Creating a generic task marketplace before real task templates exist.


## 10. Product/UI boundary

- Do not build a proprietary Auto Jobs product UI that duplicates Kestra Flow authoring, scheduling, workers or execution management.
- Fabric and Provision own business-facing execution context: target assets, plan, wave, preflight, approval, execution status and domain result.
- Kestra owns generic Flow authoring/runtime and its native execution details.
- Keel may provide a small task catalog/operations page only if users need to browse approved task templates; it is not a second Flow Designer.
- Link to or embed the relevant Kestra execution detail only when SSO, namespace isolation and authorization can be enforced safely. Otherwise show a Keel read-only summary and a controlled deep link.

## 11. Integrated baseline (2026-11-13)

- Runtime: pinned OSS 2.0.7, server-side login session and CSRF. Credentials use the existing SecretStore; development bootstrap reads the ignored Kestra environment file. No credential is delivered to the browser.
- Project namespace: `keel.p<project UUID without hyphens>`; the native UI/API adapter validates namespace paths, execution ownership, request sources and server-enforced search scope. Native task authoring is privileged `flows.manage`; read, launch and cancellation use separate existing `flows.read` / `autojobs.execution.*` permissions. Existing project membership remains mandatory.
- HTTP authority: `contracts/openapi/flows.yaml` 1.0.0, included in the root; generated Go client/types and existing TypeScript client. Keel owns only Job Definition, fixed Flow Binding and Keel Execution, in `flows` schema (migration 00049).
- The current real consumers are the Flows Job launcher, binding form, execution list/detail and native workbench. Fabric/Provision domain implementations remain outside this delivery. Their common invocation structure has independent versioned input/output schemas. `fabric.adapter_check.v1` and `provision.adapter_check.v1` are explicitly safe integration checks; they do not configure or install devices.
- A binding fixes a native Flow revision and a binding revision. Launch persists actor/project/deployment/targets/optional source references and the exact input. Project-scoped idempotency keys reject different inputs. Transport uncertainty is `unknown`, reconciled by the stable Keel execution label; it never triggers an automatic duplicate dispatch.
- Native runtime state is retained. Output JSON is read from Kestra 2's Outputs API and validated independently; `business_status=not_evaluated` even when the Flow succeeds. No business acceptance, CMDB enrichment or fabricated result is produced.
- Status is synchronized on demand by execution details and the visible execution-list page (at most four concurrent native reads; terminal rows remain database-only). The list never scans all project executions or returns full request/output payloads. Durable launch dispatch has a bounded context independent of a disconnected HTTP caller; no additional Keel worker/scheduler/webhook runtime. Logs use Kestra server pagination. Retry/rollback remain disabled for the two checks, as declared by their capability contracts.
- Release/configuration artifacts remain owner-validated inputs. No Fabric/Provision artifact producer or published Network/Provision Release reader is currently registered; supplying such references returns an explicit unavailable/unsupported error rather than consuming latest or accepting an unverified reference. Their future owners bind the adapter boundary when built.
- Native integration serves upstream assets and API through the authorized Go adapter, mounts Kestra's Vue workbench into a dedicated React workspace, and retains its own editor/canvas/Execution UI. No iframe, alternate designer, task runtime or Secret Manager is introduced. Native assets are pinned to the selected runtime; upgrade acceptance must cover this mount boundary.

### 11.1 Native workbench host and acceptance

- Keel owns project navigation/identity; the hosted native surface retains Flow Code, No-code, Topology canvas, Flow management, native Executions/Gantt/task states/logs. Its upstream global administration/tenant sidebar is hidden, with project-local Flow/Execution/Log navigation in Keel. No tenant chooser or native service credential is introduced into the user workflow.
- Native CSS is scoped to the native surface. Native chart readers receive only Kestra-prefixed tokens; those values are restored on exit. Upstream root-relative requests are normalized to the same authorized adapter; streaming request bodies are materialized for HTTP/1.1 compatibility. A native PWA worker is not registered over Keel.
- A fresh draft URL initializes the native shell and enters through its authoring action, preserving query parameters with a one-shot native route guard. Existing Flow/Execution routes retain their stable native IDs and project paths. Language changes do not remount the native app.
- Server configuration: `KESTRA_URL`, `KESTRA_USERNAME` (development fallback `KESTRA_ADMIN_USERNAME`), `KESTRA_PASSWORD_REF` (`purpose=kestra_password`, `scope=platform`, `owner=flows`). Only local development bootstraps from ignored `KESTRA_ADMIN_PASSWORD`; production uses SecretStore references. Missing optional Kestra configuration does not prevent other Keel modules from starting.
- Reproducible safe runtime/API acceptance: `tests/flows/kestra_e2e.py`. Evidence and real desktop screenshots: `docs/qa/flows/`. Native drafts, saved revisions, task canvas, native execution/logs, Keel Job submission, output contract, project/RBAC isolation and namespace-bound searches are covered. Diagnostic success is never domain acceptance.


### 11.2 Source-customized workbench baseline (2026-11-14)

This user-approved baseline supersedes the §11.1 runtime vendor-asset rewriting/mount workaround. The runtime remains Kestra OSS 2.0.7; the frontend is built from its exact commit `49b62a2c820d37e98a1c7b63aa35fd83f960d4ec`, with Apache 2.0 attribution retained. `integrations/kestra-workbench/` holds the source customization and reproducible build. No compressed JS replacement, browser fetch/XHR monkey-patching, PWA or mandatory page reload remains. Vue owns navigation inside its mounted workspace; React owns project/module navigation and unmounts the native app on exit. Shared source links, editor links, markdown and opened windows do not navigate outside Keel.

- Native Flow Code/scripts, No-code, dependency canvas, Flow/revision management, execution graphs/task states and logs remain native capabilities. Keel shell, project selection, session/CSRF and authorization stay unchanged. Native styles are scoped at build time and mapped to Keel tokens; editor and portal lifecycles are cleaned up. The upstream inline-completion disposal callback is adapted to the pinned Monaco API.
- Both server and UI anonymous reports are disabled in deployed Kestra configuration. Source announcement/report/PostHog initialization is removed; plugin marketplace enrichment no longer runs in the browser. Installed plugin documentation remains local. General help is provided in the workspace; vendor marketing/community/support jumps are removed. Community blueprint functionality uses a pinned local source catalog, including source, description/tags, paging/search and graph preview; browsing never downloads resources from a vendor. The immutable blueprint resource snapshot is `8dc29343076f5f672ad3ab827c1b6d5643691d94`. Templates can still contain actions requiring external systems when a user deliberately executes them; no such task is run by resource browsing.
- HTTP contract is now `flows.yaml` 1.1.0, aggregated and generated. `POST /flows/assistant` is the real source-editor consumer: explain/draft/repair via the existing AIGateway and new `flows.authoring` profile. AI Provider's module-integration selection configures the model independently of Kickoff. This explicitly extends the former Kickoff-only/browser-inference boundary for bounded Flow authoring; it is not a generic chat/tool endpoint. Outputs are candidates, native validated and only handed to the editor for user review. No automatic save, execution, CMDB write or model-controlled tools. Provider credentials remain server-side.
- Migration 00050 adds the route and non-import AI usage scope (`project_id`/`operation_id`, nullable import_id). Flow requests do not create synthetic Kickoff imports or require Kickoff import permission. Existing Kickoff routing/protocol, SecretStore, configured provider capability tests and usage controls are reused. Missing AI configuration leaves all deterministic workbench functionality available.
- Active execution list refresh stays bounded to the visible page, skips recently synchronized rows and keeps cached rows/last real sync time if an upstream refresh fails. Native Logs charts use their real data type, with server-enforced project namespace in both chart definition and global filters; a user filter cannot replace project authorization.
- Generated frontend assets and offline resources must be built before frontend packaging and supplied to the backend resource reader (`KEEL_FLOWS_RESOURCES`). Source builds require Node 24+, npm 11.7+ and the pinned Python build requirement. The reproducible script builds in an ignored cache and publishes only completed output. Development uses the existing Vite service; production bundles are still subject to size budgets, not an unmeasured production SLO.

Native source Me/action checks are adapted from the current Keel project permission context; read, Flow authoring/AI, launch and execution control remain separate. UI permission updates do not reload the native app, and never replace server authorization.
