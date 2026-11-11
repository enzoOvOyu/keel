# ADR — Project workspace routing and request context

Status: Accepted by user instruction, 2026-11-11.

The user-facing hierarchy is account → project workspace → engineering feature. Login lands on `/projects`; existing project overview remains `/projects/:projectId`, and CMDB/Kickoff/Topology and subsequent engineering views use `/projects/:projectId/<module>`. Global account/platform administration stays outside the project workspace.

Existing tenant identifiers remain internal ownership/security data. Normal navigation exposes no tenant selection. Project requests resolve their tenant from the authorized project; account project listing uses the actor's project memberships across internal tenant boundaries.

Browser requests carry `X-Project-ID` from the workspace route and optional `X-Deployment-ID` from its query. The authenticated principal carries that request-local context. It does not update shared session project/tenant state. Scope checks reject mismatched engineering projects; CMDB fact queries narrow grants to the workspace, while published shared catalogs retain catalog authorization. Headerless existing integrations retain their established session behavior.

React Router remains the routing implementation. The project navigation adapter preserves existing feature-relative navigation and visual layouts. Client caches and page state are isolated per project. Import/background jobs retain their original persisted project and continue independently of browser navigation.

No tenant deletion, asset identity rewrite, data migration, new authorization roles, or change to CMDB fact ownership is required by this decision.
