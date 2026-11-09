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
