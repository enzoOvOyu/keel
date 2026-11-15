# Project Module Specification

## 1. Purpose

Project is the business and authorization context for delivery work. It groups assets and Kickoff preparation and later will scope Topology/Fabric/Provision work.

## 2. Project data model

Project:
- id UUID
- code (unique within tenant)
- name
- customer_name/reference (optional)
- description
- status: draft / active / on_hold / completed / archived
- environment/site references as applicable
- owner_user_id
- created_at / updated_at
- archived_at nullable

ProjectMember:
- id
- project_id
- user_id
- role_id or project role binding
- status
- joined_at
- invited_by

Do not copy user profile data into project membership; reference User.

## 3. Screens

### Project list `/projects`
- Title and create button.
- Search by project code/name/customer.
- Filters: status, owner, membership.
- Table columns: Project, Code, Customer, Owner, Members, Status, Updated.
- Row click opens project overview.
- Empty state has one clear Create Project action.
- Pagination and sorting are server-side.

### Create Project
Use a focused dialog or page, not a multi-step wizard.
Required: project name, project code, owner.
Optional: customer, description, site/timezone.
On create, current user becomes owner unless explicitly assigned otherwise.
Validate code uniqueness on server.

### Project overview `/projects/:projectId`
- Header: project name, code, status, owner, actions.
- Compact summary: asset count, kickoff status if data exists, members.
- Tabs: Overview, Deployments, Members, Settings.
- Do not duplicate Topology/Fabric/Provision dashboards inside Project. Project overview may show project-scoped entry links and deployment context; each product owns its workspace.

### Deployments
- Show deployments under the project with name/code, target architecture, site, status and date range.
- Create/edit/archive Deployment using a compact focused form.
- A Project may contain one or more Deployments; do not force a DeploymentWave unless staged delivery is real.
- `target_architecture` is a project/deployment label/reference, not a replacement for device-level model binding.
- Deployment scope is passed to Kickoff and Topology where the operation is specific to one deployment.

### Members
- Search existing users.
- Assign project role.
- Bulk add/remove where safe.
- Show pending/inactive members.
- Owner cannot be removed if it would leave project without an owner.
- All membership changes audited.

### Settings
- Edit name, description, customer reference, owner.
- Change status.
- Archive with impact summary; archive is not hard delete.
- Project code immutable after creation unless explicit admin operation.

## 4. Project context

- Global project switcher in topbar.
- Remember last selected project per user if supported.
- Project selection changes project-scoped queries only.
- Admin/global pages do not accidentally inherit project filters.
- If no project selected, project-scoped pages show a clear selection state.
- Unauthorized project IDs must not leak existence or data.
- Project route must verify membership/permission server-side.

## 5. API
- `GET /api/v1/projects`
- `POST /api/v1/projects`
- `GET /api/v1/projects/{id}`
- `PATCH /api/v1/projects/{id}`
- `POST /api/v1/projects/{id}/archive`
- `GET /api/v1/projects/{id}/deployments`
- `POST /api/v1/projects/{id}/deployments`
- `GET /api/v1/deployments/{deploymentId}`
- `PATCH /api/v1/deployments/{deploymentId}`
- `POST /api/v1/deployments/{deploymentId}/archive`
- `GET /api/v1/projects/{id}/members`
- `POST /api/v1/projects/{id}/members`
- `PATCH /api/v1/projects/{id}/members/{memberId}`
- `DELETE /api/v1/projects/{id}/members/{memberId}`

## 6. Acceptance
- User sees only authorized projects.
- Project creation establishes owner membership.
- Project switch changes scoped data correctly.
- Project owner can create multiple deployments and each scoped module receives the correct deployment_id.
- Project membership immediately affects API authorization.
- Archive preserves historical records.


## 7. GPU data-center deployment context

Project may contain one or more Deployments. A Deployment represents a concrete data-center rollout/cluster/phase and may reference Site/Room/Rack scopes. Do not duplicate the physical location hierarchy in Project; CMDB owns Site/Room/Row/Rack.

Minimal Deployment fields:
- id, project_id, code, name
- deployment_type
- target_architecture (reference/label such as HGX H200, HGX B200, GB200 NVL72, GB300 NVL72, Mixed GPU Cluster)
- status
- site_id (optional until known)
- start_at/end_at (optional)

Only add DeploymentWave when the project genuinely has phased delivery batches. Do not force every project to create waves.

The project context passed to CMDB/Kickoff/Topology APIs includes project_id and, where relevant, deployment_id. Project membership/RBAC scopes apply to all deployments under the project unless a narrower deployment permission model is explicitly required.

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.


## 8. Tenant and Deployment relationship
- Project is always owned by one Tenant (`tenant_id`).
- Deployment belongs to one Project and inherits tenant scope.
- Deployment is the concrete engineering rollout/cluster/site phase context.
- Assets are CMDB-owned; Project/Deployment uses association records and scope, not duplicate asset rows.
- A Project may include mixed GPU compute, storage, management, OOB/IB switches and multiple deployments.
- Deployment target architecture is descriptive and does not constrain every asset to the same model family.


## 9. Tenant-aware project creation and context
- `tenant_id` is derived from the authenticated active-tenant context; the client cannot create a Project in an arbitrary tenant by submitting a body field.
- Project code uniqueness is enforced by database constraint on `(tenant_id, normalized_code)`.
- Project list, create, update, archive and membership APIs always enforce tenant membership.
- A user with multiple tenant memberships must select/switch active Tenant before accessing tenant-scoped projects.
- Project switcher and Tenant switcher are distinct controls; changing Tenant clears an invalid active Project/Deployment.

## 10. Unified Delivery Overview (not a new orchestration module)

Project Overview is the user-facing cross-module summary for one Project/Deployment:
- current stage and module readiness;
- latest Kickoff releases;
- Topology snapshot availability;
- Fabric workspace/change/implementation status when built;
- Provision discovery/plan/execution status when built;
- latest CMDB revision;
- blockers, stale inputs and required owner actions;
- recent engineering activity.

The Overview is a read projection from module-owned states. It does not mutate their states, schedule work, create a global workflow or replace Kestra.

Every status item includes `source_module`, `source_object_id`, `source_revision`, `updated_at` and action link. Unknown/unavailable is distinct from not started.


## 11. Delivery Overview API and aggregation contract
Required read endpoint: `GET /api/v1/projects/{projectId}/delivery-overview?deployment_id={deploymentId}`. It returns a projection only; it does not write module states.

Response sections:
- `context`: tenant/project/deployment IDs, current context revision.
- `stage_summary`: aggregate stage status and explanation.
- `modules[]`: module key, source object ID, source revision/release, status, updated_at, freshness, action route.
- `releases[]`: latest relevant immutable release references and consumer receipts.
- `blockers[]`: stable blocker code, owner module, affected release/object, reason and action route.
- `recent_activity[]`: audit/activity references, not duplicated raw event payloads.

Aggregation rules:
- Module-owned state is authoritative; Project never edits it.
- `NOT_STARTED` means no module record exists; `UNKNOWN` means source unavailable; `STALE` means dependency revision changed; `BLOCKED` requires explicit blocker evidence; `READY` means that module's own readiness gate passed; `COMPLETED` means the module's declared phase exit criteria were satisfied.
- Project-level summary is derived from the selected Deployment and explicit dependencies. It must not infer completion from a successful Kestra execution alone.
- Cache keys include tenant/project/deployment/context revision; stale data must be visibly marked.

## 12. P2 implementation clarification (2026-11-09)

- See ADR-KEEL-V2-005 for the pre-project creation permission boundary. `project.create` is tenant-scoped, while existing project data remains explicitly member-scoped.
- Formal source of truth: `contracts/openapi/project.yaml`. Use snake_case path identifiers. Supporting read endpoints expose only scoped owner/member candidates and project role templates. `GET/POST /auth/engineering-context` persists the selected project/deployment per session; tenant changes clear both.
- `If-Match` on project/deployment edits uses that object's revision. Member edits use the containing project's revision; membership and deployment writes advance the project revision. Ownership transfer keeps the previous owner's existing membership, and assigns the new owner the DL template.
- P2 site references are optional. The UI does not invent a CMDB site directory or accept free-form UUIDs; site selection is integrated in P3. Deployment architecture is descriptive only.
- Delivery Overview currently reports unavailable future source modules as UNKNOWN, with null source revision/time. Empty releases/blockers mean no authoritative evidence exists; they are not claims of readiness or completion. No background aggregation job or workflow scheduler is added.
- Membership forms operate on existing tenant users, including invited users whose inactive account status is visible. Access requires an active account. Bulk membership endpoints are not introduced; all current writes are explicit single-member operations.


## 12. Unified engineering cockpit and lightweight Project drawer — approved frontend revision (2026-11-15)

This latest user-approved revision supersedes the screen/navigation composition in §3. There is one **Engineering Cockpit / 工程驾驶舱**: login `/` resolves the latest accessible project (one list item) and enters `/projects/:projectId/overview`. No duplicate Engineering Dashboard/Control Console or project-card landing. Sidebar keeps one cockpit entry and the engineering modules; Project is a secondary button opening a shared Sheet.

The Project Sheet provides server-side search, eight-item cursor pagination, scope selection and simple creation (name/code, owner is the signed-in user). Current Project settings stay inside that same Sheet and contain only rename and lifecycle status. Rename has its own Save name button. Status buttons only stage a selection; **Save status** performs the existing PATCH or archive operation. Selecting a status never writes. Archive/restore remain supported; unrelated metadata and current If-Match Revision are preserved. No nested management Drawer, Deployment/Member tabs, member management, deployment creation or owner-transfer frontend workflow. Backend tables, historical deployments/members and permission enforcement are not deleted.

`/projects`, `/projects/:id`, `/projects/:id/manage` and old tab bookmarks are compatibility entries resolving to the cockpit or its settings Sheet; they no longer represent separate Project management workspaces. Project controls use the signed-in account's effective permission grants from login/shared engineering context, without a private page permission query or new local role policy. No tenant selector/session switch. Shared module project/deployment navigation preserves existing request scope; removing the management UI does not rewrite historical scoped facts.

Engineering outputs are the main content: lifecycle band; CMDB project aggregates/category drill-down; latest source-import task/actual decisions, or one interactive plan's requested devices/groups/rack resources; five Topology entries; latest three Flows executions; recorded blockers and engineering activity. Existing generated types/clients only. Input quantities, registered assets, execution success and business completion stay distinct. No full inventory/port/cable downloads, per-project fanout, indefinite polling or synthetic production data. Cache/request cancellation isolates user/project/deployment.

Future Fabric/Provision/Operations regions are reserved. The current Project delivery-overview backend still returns UNKNOWN module statuses; the cockpit does not invent percentages, infer completion from asset counts or equate Flow success with acceptance. Actual module progress requires later owning-module projection integration (known data gap, outside this pure frontend task). No backend/API/schema/migration/core-model/frozen-Topology change.

Global Design System/Component Stack apply: compact lifecycle structure, engineering facts/AI/visualization/automation regions, short reduced-motion-aware entrance effects and one focus-managed Project Sheet. Consecutive identical recent audit actions are grouped with the actual record count. Evidence: `docs/qa/engineering-dashboard/`; status/rename request verification intercepts writes only in the browser, never changes real project data.
