# ADR-KEEL-V2-005 — Project creation before a project exists

Status: Implemented clarification for the authorized Phase 2 slice, 2026-11-09.

## Concrete gap
The Project specification requires authenticated active-tenant creation and default owner membership. The original permission catalog classified `project.create` as project-scoped and assigned it only to the DL project template. That creates a bootstrap cycle: creating the first project would require a binding to a project that does not exist.

## Decision
- `project.create` is a tenant-scoped permission. Built-in Tenant Admin and Platform Admin receive it, but the caller must still be an active member of the selected tenant. Platform administration does not bypass tenant membership.
- Creation binds the tenant from the authenticated session, never the body. The selected owner must be an active tenant member; omitted owner means the current user. Creation establishes that owner's project membership and DL binding atomically.
- Project read/update/archive/member management remain project-scoped. Tenant or platform administration never grants implicit project engineering access. Assigning another owner does not automatically add the creator as a project member.
- Project members inherit access to deployments under that project. P2 does not introduce independent deployment-role editing, nested tenants, break-glass access or a second authorization system.
- Project permission checks require active tenant membership, active project membership, user state and explicit scoped role bindings. Project authorization is managed through the project member endpoints, not through platform/tenant binding removal.

## Consequences and evidence
Migration 00007 updates the existing permission seed incrementally. The canonical permission catalog is synchronized; historical migrations are unchanged. Integration tests cover creation, owner membership, tenant-admin nonmembership denial, cross-tenant denial, revocation, owner protection, archive and context clearing. This clarification does not change the frozen no-implicit-project-access rule.
