# Admin UI Completion Specification

**Current-phase requirement.** This document fills the interaction gaps for Admin functions already approved in `LOGIN-ADMIN-RBAC.md`.

## 1. Admin navigation

- Tenants
- Users
- Roles & Permissions
- Authentication / SSO
- Audit Log
- Platform Logs
- Global Settings
- Object Storage
- AI Providers & Knowledge (single Admin page; no separate Knowledge Center)
- AI Providers & Knowledge (single Admin page; no separate Knowledge Center)

Platform Admin sees all sections. Tenant Admin sees only tenant-scoped sections allowed by permission codes. Global platform settings, global SSO provider configuration and platform logs are not visible to Tenant Admin unless explicitly delegated.

## 2. Tenant management

### List
Columns: tenant name/code, status, member count, project count, created time, last activity.
Filters: status, created range, keyword.
Actions: create, view, suspend, activate.

### Detail
Tabs: Overview, Members, Projects (read-only association), Settings, Audit.
Suspension confirmation explains that new sessions/writes are blocked while historical records remain.
Do not offer hard delete for a tenant with business data.

## 3. User management

List columns: display name, email, status, tenant memberships, global role, last login, identity providers.
Detail sections: profile, tenant memberships, project memberships, linked identities, sessions, security history.
Actions: invite, activate/deactivate, revoke sessions, link/unlink identity (permission gated).
Never display password hashes, OIDC tokens, client secrets or S3 keys.

Invitation state: pending / accepted / expired / revoked.
If SMTP is not configured, Admin may use a controlled one-time invitation link generated server-side with short expiry; show it once and audit access.

## 4. Roles & Permissions

- Role list distinguishes platform roles, tenant roles and project role templates.
- Role detail uses grouped permission checkboxes.
- Permission scope is explicit: platform / tenant / project / deployment.
- Save preview lists added and removed permission codes.
- Built-in protected roles cannot be deleted; cloning is allowed.
- Prevent removing the final effective Platform Admin or Tenant Admin in the relevant scope.
- Role name/description are localized labels; permission codes are stable English.

## 5. Authentication / SSO

Provider list: provider name, protocol, allowed tenant scope, data-policy review status, region, enabled state, last test, configuration status.
Provider detail form:
- issuer URL;
- client ID;
- client secret reference (write-only);
- authorization/token/JWKS endpoints (auto-discover from issuer where possible);
- scopes;
- claim mapping;
- allowed domains/tenant mapping policy;
- JIT vs invite-only;
- data region, retention terms, training-use terms review, policy evidence/reference and allowed tenant list.
- enabled toggle.

Interactions:
- Draft → Test → Save → Enable.
- Enabling requires successful connection and structured-output capability tests plus an approved data-processing policy for the tenant data classes that will be sent.
- Disabling an IdP does not remove linked identities.
- If local login is disabled, require at least one tested enabled SSO provider and a recovery/break-glass Admin path.
- Do not permit a configuration change that locks out all administrators.

## 6. Audit Log

Filters: time range, actor, action, target type/id, tenant, project, outcome, request ID.
Table: time, actor, action, target, scope, outcome.
Detail: safe change summary, before/after field diff, request ID, source IP where policy allows.
Audit records are immutable; no edit/delete UI.

## 7. Platform Logs

Read-only operational log search. Filters: time, severity, service/module, request ID, trace ID, tenant (privileged).
Detail shows structured fields with secret redaction. Provide copy request ID and trace ID.
Do not expose raw credential payloads, environment variables, tokens or unredacted file contents.
If the log backend is unavailable, show a clear degraded state; do not silently show an empty result.

## 8. Global Settings

Use grouped settings, not a generic key/value editor:
- Authentication policy.
- Session/password policy.
- Default locale/timezone.
- S3 object storage.
- Upload limits.
- Audit/log retention references.
- Maintenance/read-only mode.

Each group has Save/Cancel and a concise impact preview. Sensitive changes require re-authentication or approval if configured.

## 9. Object Storage

Show provider (S3-compatible), endpoint, bucket, region, path-style, TLS status, credential reference (masked), health and last test.
Actions: configure, test connection, save.
Never expose secret key after save. Do not make buckets public. Storage test must perform safe put/head/delete against a dedicated test prefix, not overwrite user files.

## 10. Global UI states
All Admin pages implement loading, empty, permission denied, backend unavailable, validation error, partial results and stale states. Destructive/security-sensitive actions require confirmation with impact text. All copy is zh-CN/en-US.

## 11. Route and API mapping
Use `00-master/ROUTES-AND-NAVIGATION.md` for route authority and `06-shared-contracts/ACTIVE-MODULE-API-INVENTORY.md` for `/api/v1` operations. Every visible action must map to an operationId in OpenAPI. A route/page is not complete if its primary action has no API contract or permission code.

## 12. AI Providers, Model Routing & Knowledge Sources

Route: `/admin/ai/providers`.

Provider table shows provider name, adapter/protocol, endpoint host (no credential), enabled state, last test and health. Detail supports configure, test connection, test model capabilities and enable/disable. Models section shows model ID, capabilities and task-profile assignments. Task profiles cover Kickoff document semantics, cross-file resolution, model variant disambiguation and validation explanation. Primary/fallback models must pass required capability tests. Secret is write-only. All changes are audited. If no provider is enabled, display a clear AI unavailable state; Kickoff deterministic/manual workflows remain available.


### AI page tabs
The existing `/admin/ai/providers` page contains three tabs:
- Providers & Models: endpoint, SecretStore reference state, connection/capability test and enablement.
- Task Routing: primary/fallback model, task profile, token/time budgets and data policy.
- Knowledge Sources: upload/register official document, show scan/extraction/applicability state, review/approve/withdraw, build/test/activate Knowledge Pack Revision.

Knowledge Sources is a compact governance surface only. It does not provide a chat UI, prompt editor, visual rule editor or general document-management product. Platform Admin alone can approve global sources and activate a pack (`platform.ai.knowledge.publish`). Provider/model/routing changes require the corresponding `platform.ai.*.manage` permissions.

### Tenant AI Policy
Tenant Detail -> Settings includes an AI Processing section. Default off. Tenant Admin can opt in to approved provider processing and see allowed data classes/budget. The page clearly states that project document excerpts may be sent to the configured provider. Disabling stops new calls.


### AI page tabs
The existing `/admin/ai/providers` page contains three tabs:
- Providers & Models: endpoint, SecretStore reference state, connection/capability test and enablement.
- Task Routing: primary/fallback model, task profile, token/time budgets and data policy.
- Knowledge Sources: upload/register official document, show scan/extraction/applicability state, review/approve/withdraw, build/test/activate Knowledge Pack Revision.

Knowledge Sources is a compact governance surface only. It does not provide a chat UI, prompt editor, visual rule editor or general document-management product. Platform Admin alone can approve global sources and activate a pack.

### Tenant AI Policy
Tenant Detail -> Settings includes an AI Processing section. Default off. Tenant Admin can opt in to approved provider processing and see allowed data classes/budget. The page clearly states that project document excerpts may be sent to the configured provider. Disabling stops new calls.

Knowledge Sources is a Phase 4 tab within the existing `/admin/ai/providers` page. Providers/Models and Task Routing are Phase 1. Tenant AI Processing opt-in is in Tenant Detail -> Settings.
