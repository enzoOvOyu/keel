# Keel V2 Built-in Role Permission Baseline

Role names are templates. Authorization uses permission codes and scope, never hardcoded role-name checks.

| Permission domain | Platform Admin | Tenant Admin | DL | DE | NE | SE | OPS | R&D | Observer |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Global tenant/user/platform-role/settings | Full | — | — | — | — | — | — | — | — |
| Tenant members/settings/tenant roles | Full | Own tenant | — | — | — | — | — | — | — |
| Global SSO/provider/model/task routing | Full | — | — | — | — | — | — | — | — |
| Global Knowledge Source approval/pack publish | Full | — | — | — | — | — | — | — | — |
| Tenant AI processing opt-in | Full* | Own tenant | — | — | — | — | — | — | — |
| Global audit/platform logs | Full | Tenant-scoped if granted | — | — | — | — | — | — | — |
| Project read | Full* | Only if Project member | Authorized | Authorized | Authorized | Authorized | Authorized | Authorized | Read |
| Project settings/members | Full* | — | Manage | — | — | — | — | — | — |
| CMDB asset read | Full* | Only if Project member | Authorized | Authorized | Authorized | Authorized | Authorized | Authorized | Read |
| CMDB asset create/update | Full* | — | Authorized | Authorized | Scoped | Scoped | If granted | Authorized | — |
| Model Catalog manage | Full | — | — | — | — | If granted | — | If granted | — |
| Kickoff import/review | Full* | — | Manage/approve | Execute/review | Network review | Server review | Read/triage | If granted | Read |
| Kickoff publish | Full* | — | Approve | If granted | Network scope | Provision scope | — | If granted | — |
| Topology read | Full* | Only if Project member | Authorized | Authorized | Authorized | Authorized | Authorized | Authorized | Read |
| Fabric (next phase) | Full* | — | Approve | If granted | Network scope | — | Read | If granted | Read |
| Provision (next phase) | Full* | — | Approve | If granted | — | Server scope | Read | If granted | Read |
| Kestra invocation via Keel | Full* | — | Approve | Execute if granted | Network tasks | Server tasks | — | Dev tasks if granted | — |

`Full*` is audited and safety-gated. Platform Admin does not silently gain ordinary Project membership; break-glass access is explicit and audited. Tenant Admin is scoped to one Tenant and does not automatically receive project engineering permissions.

Mandatory: default deny; Platform/Tenant/Project scopes distinct; tenant isolation server-side; Project role bindings cannot cross tenant boundary; prevent last-admin lockout; all grants/revocations audited. Global AI Provider/Knowledge Pack administration is Platform Admin only; Tenant Admin may opt in/out only its own Tenant AI policy.

`permission-catalog.json` is the machine-readable canonical seed.


## P2 creation boundary clarification
`project.create` is tenant-scoped (ADR-KEEL-V2-005) and assigned to Platform Admin and Tenant Admin templates. Active membership in the selected tenant remains mandatory. Existing project access still requires explicit project membership and role binding; the creation permission does not grant project read/manage access. The DL project template no longer carries creation permission for unrelated projects. Project-owner membership cannot be removed from the project or its tenant before ownership transfer (or project archival). Account deactivation remains a separate security operation; no implicit break-glass access is introduced.
