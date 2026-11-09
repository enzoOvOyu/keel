# Routes and Navigation

## Implemented routes

### Authentication
- `/login`
- `/forgot-password`
- `/reset-password`
- `/403`
- `/session-expired`

### Workspace
- `/`
- `/projects`
- `/projects/new`
- `/projects/:projectId`
- `/projects/:projectId/members`
- `/projects/:projectId/settings`
- `/projects/:projectId/deployments`
- `/projects/:projectId/deployments/:deploymentId`

### CMDB
- `/cmdb/overview`
- `/cmdb/assets`
- `/cmdb/assets/:assetId`
- `/cmdb/models`
- `/cmdb/models/:modelId`
- `/cmdb/relationships`

### Kickoff
- `/projects/:projectId/kickoff`
- `/projects/:projectId/kickoff/import`
- `/projects/:projectId/kickoff/import/:jobId`
- `/projects/:projectId/kickoff/scenarios`
- `/projects/:projectId/kickoff/publish`

### Admin
- `/admin/tenants`
- `/admin/tenants/:tenantId`
- `/admin/users`
- `/admin/users/:userId`
- `/admin/roles`
- `/admin/auth/providers`
- `/admin/audit`
- `/admin/logs`
- `/admin/settings`
- `/admin/storage`
- `/admin/ai/providers` (Providers/Models, Task Routing and Knowledge Sources tabs; no separate Knowledge Center route) (Providers/Models and Task Routing in Phase 1; Knowledge Sources tab in Phase 4; no separate Knowledge Center route)

## Implemented Topology routes (project-scoped)
- `/projects/:projectId/topology?view=global`
- `/projects/:projectId/topology?view=network`
- `/projects/:projectId/topology?view=cabling`
- `/projects/:projectId/topology?view=trace`
- `/projects/:projectId/racks`
- `/projects/:projectId/racks/:rackId`

A project-scoped route is mandatory. `deployment_id` is an explicit query/context parameter when the view is deployment-specific; omitting it means aggregate all authorized deployments only when the user explicitly selects the project-wide scope.

Topology workspace switching remains in the Sidebar; do not duplicate these links as content tabs. Rack remains in the same topology navigation group.

## Temporarily reserved routes for approved next-stage products (after Topology)
- `/projects/:projectId/fabric/*` — approved next product after Topology.
- `/projects/:projectId/provision/*` — approved next product after Topology; real-hardware details are discovery-driven.
- `/projects/:projectId/auto-jobs/*` — Keel integration surface over Kestra; no custom execution engine.
- `/projects/:projectId/validation/*`
- `/fleet/*`
- `/monitor/*`
- `/projects/:projectId/issues/*`
- `/projects/:projectId/flows/*`

Until the relevant phase starts, these routes show a consistent Planned page. Once the phase is authorized, implement the product spec; do not treat the placeholder as the final product.

## Navigation behavior
- Active route clearly highlighted.
- Sidebar groups can collapse.
- Project switcher only affects project-scoped routes.
- Admin and global CMDB pages must not silently inherit a project filter unless explicitly selected.
- Unauthorized route renders 403 or not-found according to information disclosure policy.
- Preserve query/filter state in URL where practical.


## Platform-wide engineering context
Project-scoped business routes carry `projectId`; deployment-specific views must carry `deploymentId` as path or validated query context. Project-level views may aggregate all deployments only when explicitly selected. Global Admin routes remain outside project filter. All modules must use stable asset IDs and shared i18n/design system.


## Project delivery overview route
- `/projects/:projectId` is the Project Overview and includes the unified Delivery Overview projection.
- Deployment-specific overview may use `/projects/:projectId/deployments/:deploymentId`.
- Module routes must preserve the selected Project/Deployment context.
