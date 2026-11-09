
# Frontend Implementation Matrix — Keel V2

**This matrix converts the Global Design System into buildable page contracts.**

## 1. Global shell

| Surface | Shared behavior | Required states | Data source |
|---|---|---|---|
| Tenant switcher | Only shown as selector for multi-tenant users; switch clears invalid project/deployment and old query cache | loading, no membership, error | Auth session / tenant membership |
| Project switcher | Only authorized projects in active tenant; preserves route intent where valid | no project, loading, forbidden | Project API |
| Deployment selector | Shown when multiple or route-specific deployment context applies | none, loading, stale | Project Deployment API |
| Global search | Search only registered entity types and return type/scope in results | empty, ambiguous, partial, error | Search API |
| User menu | profile, language, session/logout | loading, logout pending | Auth API |

## 2. Current-phase page matrix

| Module / route | Primary UI | Main interaction | API dependency | Required states |
|---|---|---|---|---|
| Login `/login` | compact login card with enabled methods | username/password; optional SSO provider | auth providers/login/OIDC | invalid credentials, locked/rate-limited, SSO error |
| Admin Tenants `/admin/tenants` | server-side data table + detail | create, suspend/activate with impact confirmation | admin tenant APIs | empty, forbidden, conflict, partial |
| Admin Users `/admin/users` | data table + user detail | invite, activate/deactivate, revoke sessions, identity links | admin user APIs | invite pending/expired, no SMTP, error |
| Admin Roles `/admin/roles` | role table + grouped permission editor | clone/edit/save diff; protect built-in roles | roles/permissions APIs | permission conflict, last-admin guard |
| Admin SSO `/admin/auth/providers` | provider table + focused config form | draft → test → save → enable | provider APIs | discovery failure, invalid claims, lockout guard |
| Admin Audit `/admin/audit` | immutable event table + diff detail | filter/export if authorized | audit API | empty, retention boundary, denied |
| Admin Logs `/admin/logs` | read-only structured log explorer | filter time/severity/service/request/trace | log backend adapter API | backend unavailable distinct from empty |
| Admin Settings `/admin/settings` | grouped settings forms | edit/save with impact preview | settings API | secret masked, validation, concurrency conflict |
| Admin AI Providers `/admin/ai/providers` | provider/model/task routing + Knowledge Sources tabs | test provider/model, route task, upload/review source, publish Knowledge Pack | AI Admin APIs | no provider, secret missing, capability unsupported, source scan failed, pack regression failed, provider unhealthy |
| Admin Storage `/admin/storage` | S3 config/status panel | configure/test/save | storage APIs | connection failure, secret write-only |
| Project List `/projects` | project table | create/open/archive | project APIs | no membership, empty, conflict |
| Project Overview `/projects/:id` | delivery overview projection | enter module, select deployment, resolve blocker | project delivery-overview API | stale module state, source unavailable |
| Project Deployments | deployment table | create/edit/archive/select | deployment APIs | empty, validation, archive guard |
| CMDB Overview `/cmdb/overview` | compact KPI + asset summary | filter/search/open assets | CMDB projections | no assets, partial data |
| CMDB Assets `/cmdb/assets` | TanStack server-side table | global identifier search, filters, batch safe actions | asset/search APIs | ambiguous identity, stale, partial |
| CMDB Asset 360 `/cmdb/assets/:id` | typed detail workspace | inspect facts/aliases/relationships/history | Asset 360 section APIs | tab unavailable by CI type, stale observation |
| CMDB Models `/cmdb/models` | Global/Tenant catalog table | import/manual create/review candidate/publish revision | model catalog APIs | draft, source missing, publish blocked |
| CMDB Relationships `/cmdb/relationships` | structured relation explorer | filter, as-of query, open Topology | relationship APIs | no evidence, truncated, stale |
| Kickoff Overview `/projects/:id/kickoff` | compact project opening status + import batches | start import/resume/open review | kickoff APIs | no source, active job, partial |
| Kickoff Import | file batch panel | upload, classify, preview, start processing | S3 upload + import APIs | upload failure, unsupported file, parsing warning |
| Kickoff Review | exception-first review table | bulk confirm/reject/resolve | candidates/review APIs | conflict, stale revision, partial chunk |
| Kickoff Scenarios | three tabs: Topology/Fabric/Provisioning | edit only missing required inputs; batch apply | scenario APIs + CMDB domain APIs | blocked/ready/stale |
| Kickoff Release | release summary | validate, publish, view consumer receipt | readiness/release APIs | publish pending, stale dependencies |
| Topology Global | hierarchical cluster map/hybrid graph | expand groups, filter, select node | subgraph API | partial/truncated, stale snapshot |
| Topology Network | network architecture flow | focus plane/tier/device, inspect relation | network subgraph API | unsupported capability, no data |
| Topology Cabling | connection matrix/inventory | drill into exact cable members | matrix/connections APIs | incomplete endpoints, no record |
| Topology Trace | route/tree/table | choose start/end/mode, inspect evidence | trace API | unsupported FIB, no path, ambiguity |
| Rack Detail | 2D front/rear elevation | inspect placement, component, power/cable details | rack detail API | unplaced, geometry unknown, 3D unavailable |

## 3. Interaction contract

- Use official shadcn/ui blocks for login, shell/sidebar, settings and table scaffolds; bind them to real Keel APIs.
- Use TanStack Table for all large data grids; server owns filtering/sorting/pagination.
- Use Sheet for preview/simple edit; Dialog for concise confirmation; dedicated page/workspace for complex engineering operations.
- Batch actions always show selected count, scope, impact summary and per-item result.
- Save operations use disabled/loading state; no success toast before server success.
- Optimistic updates are allowed only for reversible low-risk fields; identity, IPAM, lifecycle, relationship and release writes wait for server confirmation.
- URL stores route, active view, stable filters and snapshot/release where appropriate. Sensitive values never enter URL.
- All list pages support loading, empty, no-results, error, partial, stale and permission states.
- All forms preserve user input after validation/network failure.

## 4. UI acceptance

For every route, capture desktop 1440px and compact 1280px screenshots for default, loading, empty, error and detail/edit states where applicable. Validate keyboard focus, dialog focus return, accessible labels, responsive behavior and zh-CN/en-US. No dead buttons, fake data success or module-local duplicate primitives.


Tenant Detail Settings also includes the Tenant AI Processing opt-in control; no new route is created.

Tenant Detail Settings also includes the Tenant AI Processing opt-in control; no new route is created.
