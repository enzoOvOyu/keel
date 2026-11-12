# ADR — Project workspace routing and request context

Status: Accepted by user instruction, 2026-11-11.

The user-facing hierarchy is account → project workspace → engineering feature. Login lands on `/projects`; existing project overview remains `/projects/:projectId`, and CMDB/Kickoff/Topology and subsequent engineering views use `/projects/:projectId/<module>`. Global account/platform administration stays outside the project workspace.

Existing tenant identifiers remain internal ownership/security data. Normal navigation exposes no tenant selection. Project requests resolve their tenant from the authorized project; account project listing uses the actor's project memberships across internal tenant boundaries.

Browser requests carry `X-Project-ID` from the workspace route and optional `X-Deployment-ID` from its query. The authenticated principal carries that request-local context. It does not update shared session project/tenant state. Scope checks reject mismatched engineering projects; CMDB fact queries narrow grants to the workspace, while published shared catalogs retain catalog authorization. Headerless existing integrations retain their established session behavior.

React Router remains the routing implementation. The project navigation adapter preserves existing feature-relative navigation and visual layouts. Client caches and page state are isolated per project. Import/background jobs retain their original persisted project and continue independently of browser navigation.

No tenant deletion, asset identity rewrite, data migration, new authorization roles, or change to CMDB fact ownership is required by this decision.

## 2026-11-12 — No tenant selection prerequisite

Project listing and project selection must work from an authenticated account even when the stored session tenant is null. Multiple internal memberships must never cause a tenant chooser to appear. New sessions automatically select a stable existing internal workspace, preferring project-creation authority and then existing owned active projects. Existing null-context sessions resolve the same internal default per request; project-route headers continue to override it without changing shared project state. No memberships or privileges are created by this fallback. Internal ownership is not an extra user workflow.

## 2026-11-12 — AI execution follows user/project permissions

Accepted by explicit user instruction: users and user permissions are sufficient; no tenant enrollment or tenant AI approval step is part of Kickoff. EngineeringSkillRunner and AI Gateway authorize the actor against the persisted import project. Existing internal ownership identifiers remain data isolation/audit keys; `iam.ai_policy` and provider tenant allowlists are not runtime admission gates for this account/project workflow.

Platform administrators select tested models through the existing task-routing action; selecting a model activates its provider. Provider enablement, model routing/capability, the deployment AI switch and project permission remain effective. Model outputs remain candidates; this decision does not grant models CMDB writes or remove source evidence/domain validation. Document structure/semantics can use project evidence without an official Knowledge Pack. Tasks requiring official vendor knowledge still require approved, pinned knowledge and must not invent it.
