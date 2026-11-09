# Login / Multi-tenant Admin / RBAC Specification

## 1. Multi-tenant foundation

Tenant is the primary isolation boundary.
- Users may be tenant-local or explicitly assigned to multiple tenants, according to platform policy.
- Projects belong to exactly one tenant.
- Project membership grants project-level access within that tenant.
- Every tenant-owned table/API query must enforce `tenant_id` server-side.
- Never trust client-supplied tenant/project IDs without authorization checks.
- Global Catalog records are platform-owned and read-only to tenants unless an authorized contribution workflow is implemented.
- Tenant custom model templates are tenant-scoped.

## 2. Authentication

### Supported methods
1. Username + password: always available.
2. SSO/OIDC: optional, enabled/disabled by Admin configuration.
3. Multiple OIDC providers may be configured if the platform requires them; do not hardcode one IdP.

### Login behavior
- Login page shows enabled methods only.
- Username/password remains available unless an explicit platform policy disables local login.
- SSO button is shown only when at least one provider is enabled.
- SSO initiation uses OIDC Authorization Code + PKCE.
- Validate issuer, audience, signature, nonce, state, redirect URI and token expiry.
- Account linking policy must avoid accidental account takeover: link by verified identity claims and explicit policy, not email string alone.
- SSO first-login provisioning can be invite-only or JIT; this is an Admin-controlled setting.
- Local login and SSO identities map to one internal `user_id`.
- Session revocation and logout must work for both login paths.

### Security
- Argon2id password hashing or vetted equivalent.
- Secure HttpOnly cookies; Secure in production; SameSite and CSRF protection.
- Rate limit login and reset attempts.
- Generic invalid-credential errors.
- Password reset through configurable mail provider; never reveal account existence.
- First Admin bootstrap is a one-time deployment operation with mandatory credential rotation.
- Never store tokens/passwords in localStorage.

## 3. Admin functions required in current phase

Admin is not a placeholder. These capabilities are in current scope:

1. Tenant management.
2. Users and identity providers.
3. Roles and permission catalog.
4. Tenant and project role bindings.
5. SSO provider management and enable/disable switches.
6. Global configuration.
7. Audit log.
8. Platform/application log viewer.
9. Object storage configuration/status (secret values never re-displayed).
10. Session/security policy.
11. Shared AI Provider/Model/Task Routing and Knowledge Source governance (Platform Admin).
11. Shared AI Provider/Model/Task Routing and Knowledge Source governance (Platform Admin).

### Tenant management
- Create, suspend, activate tenant.
- Configure tenant name/code/status.
- Tenant admins and tenant membership.
- Tenant-level settings and custom catalog ownership.
- Tenant suspension blocks new sessions/API writes but preserves historical records.

### User management
- Create/invite users.
- Activate/deactivate.
- Bind local credentials and external SSO identities.
- Assign tenant roles and project roles.
- Reset/revoke sessions.
- Show last login and identity provider.
- Never show password/token secrets.

### Roles and permissions
Role templates:
- Platform Admin (`Admin`): global platform administration.
- Tenant Admin: manage members/settings and AI opt-in within one Tenant; no automatic Project membership.
- DL (Project/Delivery Lead): project delivery leadership and approval within assigned Project.
- DE (Delivery Engineer): general delivery engineering within assigned Project.
- NE (Network Engineer): network engineering permissions within assigned Project.
- SE (Server Engineer): server/hardware/provisioning preparation permissions within assigned Project.
- OPS (Operations Engineer): operational read/triage permissions within assigned Project.
- R&D: explicitly granted engineering/research permissions within assigned Project.
- Observer: read-only access within assigned Project.
Role labels may be localized; permission codes are authoritative.

Permission model:
`subject + action + resource + scope(tenant/project/deployment) + context`

Example permission codes:
- `platform.tenants.read/manage`
- `platform.users.read/manage`
- `platform.auth.providers.read/manage`
- `platform.settings.read/manage`
- `platform.audit.read`
- `platform.logs.read`
- `platform.ai.providers.read/manage`
- `platform.ai.models.read/manage`
- `platform.ai.routing.read/manage`
- `platform.ai.knowledge.read/manage/publish`
- `platform.ai.usage.read`
- `tenant.ai.policy.read/manage`
- `tenant.roles.read/manage`
- `project.read/create/update/archive`
- `project.members.read/manage`
- `cmdb.assets.read/create/update/retire`
- `cmdb.models.read/manage`
- `kickoff.import.read/create`
- `kickoff.review.read/approve`
- `kickoff.scenario.read/prepare`
- `kickoff.release.publish`
- `topology.read`
Future:
- `fabric.read/blueprint.write/configure/deploy/approve`
- `provision.read/plan.write/execute/approve`
- `autojobs.execution.read/launch/manage`

RBAC requirements:
- Deny by default.
- Platform Admin and Tenant Admin are distinct. Platform Admin owns the global permission catalog and built-in role templates; Tenant Admin manages only tenant members and tenant-scoped role bindings.
- Tenant Admin cannot access another tenant.
- Project roles cannot exceed tenant boundary.
- Role assignments are scoped; a Network Engineer in Tenant A does not automatically have Tenant B access.
- Multiple roles combine by permission union within the same authorized scope.
- Prevent last-admin lockout.
- Every grant/revoke and role edit is audited.
- Enforce server-side on every API; frontend visibility is not security.

## 4. Admin Audit and Platform Logs

These are separate functions.

### Audit Log
Business/security actions:
- login success/failure and SSO login outcome (without credentials/tokens);
- user/tenant/role/permission changes;
- project membership changes;
- global settings changes;
- CMDB critical mutations;
- Kickoff commit/publish;
- future Fabric/Provision approvals and deployments.
Fields:
`event_id, tenant_id, actor_user_id, action, target_type, target_id, scope, occurred_at, request_id, outcome, change_summary, source_ip?`
Retention configurable by platform policy. Do not log secrets or raw sensitive file content.

### Platform Logs
Operational application logs:
- service/module, severity, timestamp, request_id, trace_id, tenant_id (where safe), user_id (where safe), message and structured fields.
- Search/filter by time, severity, service, request_id.
- Access is highly privileged and audited.
- Avoid presenting raw infrastructure secrets or unredacted payloads.
- Logs are queried from configured log backend; Admin UI must not become a bespoke log ingestion engine.

## 5. Global Configuration
Required current-phase settings:
- platform name/branding (if configurable).
- local login enable/disable policy.
- SSO provider enable/disable and provider config.
- password/session policy.
- default locale/timezone.
- S3 object storage endpoint/bucket/region/path-style/health state.
- upload size limits.
- audit/log retention references.
- platform maintenance banner/readonly mode if required.

Sensitive values are written through secret manager/env injection and displayed masked. Do not store raw S3 secret key or OIDC client secret in ordinary settings tables.

## 6. Admin UI navigation
- Tenants
- Users
- Roles & Permissions
- Authentication / SSO
- Audit Log
- Platform Logs
- Global Settings
- Storage
- AI Providers & Knowledge (single page with Providers/Models, Task Routing, Knowledge Sources tabs)

Use the Global Design System and mature shared components. Do not create a custom permission visual DSL.

## 7. Acceptance
- Local login works with SSO disabled.
- SSO can be enabled/disabled without code change.
- Multiple providers can be configured.
- Tenant isolation tests prevent cross-tenant reads/writes.
- Tenant Admin cannot access global Admin functions.
- Network/Server/Operations Engineer permissions differ by permission codes.
- Audit records critical changes.
- Platform Logs are searchable and privileged.
- Secret fields never leak in GET APIs or logs.

## 8. AI Provider Administration (current phase)

Admin manages the shared platform AI Gateway configuration used by Kickoff Engineering Skill. See `01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md` for the full provider/model/task-routing contract. This is provider configuration, not an Agent chat workspace or a new AI product.


## 9. Tenant AI processing consent

Tenant AI policy is part of the existing Tenant Settings; it is not a separate module. Default `ai_processing_enabled=false`. Tenant Admin may enable external AI processing only when Platform Admin has allowed an approved provider for that tenant. The policy records allowed data classes and per-import token budget. Disabling the policy immediately prevents new model calls; existing ImportJobs retain their recorded execution history. Permission: `tenant.ai.policy.read/manage`.


## 9. Tenant AI processing consent

Tenant AI policy is part of the existing Tenant Settings; it is not a separate module. Default `ai_processing_enabled=false`. Tenant Admin may enable external AI processing only when Platform Admin has allowed an approved provider for that tenant. The policy records allowed data classes and per-import token budget. Disabling the policy immediately prevents new model calls; existing ImportJobs retain their recorded execution history. Permission: `tenant.ai.policy.read/manage`.
