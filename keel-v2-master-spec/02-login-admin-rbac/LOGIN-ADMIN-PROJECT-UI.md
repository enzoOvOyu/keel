# Login / Admin / Project UI Interaction Details

All screens MUST conform to `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`. This file only defines module-specific composition.

## Login
- Centered compact auth panel on calm neutral background.
- Keel mark and concise platform label.
- Username/email and password fields.
- Primary Sign in action.
- Forgot password link only when recovery backend is implemented.
- No marketing hero, oversized illustration, decorative dashboard preview or social login unless explicitly required.
- Inline credential error uses generic wording.
- Loading and disabled submit state.

## Admin
### Users
- Data table with user, email, global roles, project memberships, status, last login.
- Search and compact filters.
- User create/edit in Sheet or focused page.
- Role changes visible as chips with clear scope.
- Deactivation confirmation explains access impact.

### Roles & Permissions
- Permission matrix grouped by domain (Platform, Project, CMDB, Kickoff, future reserved).
- Global and project scope clearly separated.
- Role editor is a structured checkbox matrix, not a visual policy DSL.
- Changes show a concise diff before save.
- Prevent last-admin lockout and unsafe self-demotion.

### Audit
- Searchable table, time/action/actor/target/scope/outcome.
- Detail expands event metadata; secrets and sensitive payloads never shown.

### Settings
- Small set of platform settings only. No generic configuration builder.

## Project
### Project list
- Table-first; project name/code, customer, owner, members, status, updated.
- Create Project primary action.
- Search and status/owner filters.
- No oversized project cards.

### Create Project
- Focused form: name, code, owner required; customer/description/site optional.
- No wizard.
- Current user becomes owner by default.

### Project overview
- Header with project identity, code, owner and status.
- Compact summary and three tabs: Overview, Members, Settings.
- Do not fabricate future module dashboards.

### Members
- Search users, assign project-scoped role, bulk add/remove where safe.
- Member list makes global role and project role visibly distinct.

### Project switcher
- Same shared component in global topbar.
- Searchable list, recent projects, clear current selection.
- Switching context updates project-scoped data only.

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.


## Admin current-phase completeness
The Admin UI must include Tenant Management, Users, Roles & Permissions, Authentication/SSO provider toggles, Audit Log, Platform Logs, Global Settings and Object Storage configuration/status. These are real current-phase pages, not placeholders. Platform Logs are read-only operational log search; do not implement a custom log collector.

All pages use the global design system and zh-CN/en-US i18n.


## Tenant switcher
- Display only when the user belongs to multiple tenants; otherwise show a compact tenant context.
- Searchable list includes tenant name, status and current selection.
- Switching tenant first validates membership server-side, then clears any project/deployment selection outside the new tenant.
- Show a short loading state and prevent stale queries from the previous tenant from rendering.
- Tenant switch is not a Project switch; both contexts must be visually distinct.
