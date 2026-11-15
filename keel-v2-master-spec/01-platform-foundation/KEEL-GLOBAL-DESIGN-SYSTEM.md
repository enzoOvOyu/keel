# Keel V2 Global Design System & UX Governance

**Version 2.0.0 · Single Global UI/UX Authority · All current and future modules**

This is the only global visual and interaction authority for Keel. It is mandatory for Login, Admin/RBAC, Project, CMDB, Kickoff, Topology, Fabric, Provision and all later modules. Module specifications may define domain information architecture, data density, visualization grammar and task workflows; they may not redefine global tokens, shell, base controls, shared states or interaction semantics.

## 1. Product design doctrine

Keel is a GPU data-center engineering delivery platform, not a generic CRUD admin template. It must be visually modern and professionally restrained while preserving engineering-grade information density and correctness.

The design doctrine has five rules:
1. **Backend complexity, frontend simplicity:** automate deterministic work and expose only decisions the user must make; never hide evidence or uncertainty.
2. **Domain-specific workspaces, shared visual language:** Kickoff, CMDB and Topology must not be forced into the same page template. They share Shell, tokens and primitives, but use different interaction grammars.
3. **Progressive disclosure:** default views show decision-critical information; secondary detail is revealed through expansion, Sheet, tabs or dedicated detail workspaces.
4. **Truth before decoration:** planned/expected/observed/verified, unknown, stale, conflict and unsupported states must remain explicit. A clean-looking diagram must never invent engineering facts.
5. **Task completion before component reuse:** shadcn/ui is a component foundation, not a product design. Codex must define the user task and information architecture before composing components.

## 2. Three-layer design authority

### L1 — Global Design System (this file)
Defines visual language, tokens, Shell, shared components, base interaction behavior, accessibility, responsive behavior and global QA.

### L2 — Domain UX specifications
Define each module's user tasks, information architecture, information density, visualization methods, page patterns, workflow and domain-specific components. Authoritative files:
- Admin/RBAC: `02-login-admin-rbac/ADMIN-UI-AND-API-DETAILS.md`, `LOGIN-ADMIN-RBAC.md`, `ROLE-PERMISSION-BASELINE.md`.
- CMDB: `04-cmdb/03-frontend/CMDB-UI-UX-SPEC.md`.
- Kickoff: `05-kickoff/06-ux/UX-INTERACTION-STANDARDS.md` and `INTERACTION-FLOWS-DETAILED.md`.
- Topology: `10-topology/TOPOLOGY-FIVE-WORKSPACES.md` and `IMPLEMENTATION-PLAN.md`.
- Fabric: `09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md`; detailed technical requirements remain reference/engineering evidence.
- Provision: `09-future-modules/PROVISION-PRODUCT-DESIGN-BRIEF.md`.

### L3 — Page/interaction contract
Before implementing a page or vertical slice, Codex must derive a concise implementation contract from L1/L2 and the relevant API/schema/permission contracts. It must identify: user and scope, task, business objects, primary information, field categories, actions and preconditions, API/permission mapping, states, failure recovery, downstream effects and acceptance scenarios. This is a task note in the implementation/PR, not another permanent design document unless the module's existing specification is missing a durable requirement.

## 3. Authority and conflict resolution

Resolve conflicts in this order:
1. Accepted ADRs and frozen business/domain decisions.
2. Global API/data/permission and cross-module contracts.
3. This Global Design System for visual and shared interaction behavior.
4. The active module's domain UX specification for its specialized workflow and visualization grammar.
5. Selected component-library defaults.
6. Codex inference.

A module UX specification may specialize layout and domain interaction but cannot redefine shared tokens or primitives. If business contracts do not support a proposed UI field/action, do not invent it: report the gap and update the authoritative API/domain contract first.

## 4. Visual language

### 4.1 Direction
Modern Enterprise SaaS / Engineering Workspace: precise, calm, high-density, readable, trustworthy and restrained. Borrow interaction quality and visual discipline from Linear, Vercel, Stripe and the official shadcn/ui ecosystem; do not copy their branding or turn Keel into a marketing site.

### 4.2 Semantic colors
Use CSS variables/Tailwind semantic tokens only; no module-local arbitrary hex colors.
- Background `#F7F8FA`; Surface `#FFFFFF`; Surface Subtle `#F2F4F7`.
- Foreground `#101828`; Secondary `#667085`; Muted `#98A2B3`.
- Border `#E4E7EC`; Strong Border `#D0D5DD`.
- Primary `#315EAB`; Primary Hover `#274F95`; Primary Foreground `#FFFFFF`.
- Success `#16835D`; Warning `#B7791F`; Destructive `#C44747`; Info `#3977B8`; Focus `#6B9CE5`.

Semantic status colors are not interchangeable. Pair color with text/icon; never encode state by color alone. Domain fact states (Planned/Expected/Observed/Verified) are distinct from lifecycle states and must use a consistent label/icon treatment.

### 4.3 Typography
- Chinese: Noto Sans SC; English: Inter; system fallbacks after both.
- Page title 24–28px / 600; section title 15–18px / 600; body 13–14px; table body 13px; helper text 12px minimum.
- IDs, SN, MAC, IP, UUID, hashes use monospace and copy affordance; numeric values use tabular numerals.
- Do not use 10px or smaller for normal business content.
- Use hierarchy through size, weight, alignment and spacing, not excessive color.

### 4.4 Spacing, controls and surfaces
- 4px base spacing; common scale 4/8/12/16/20/24/32/40/48/64.
- Topbar 64px. Expanded Sidebar 248px; collapsed 64px. Main content uses available width, default desktop padding 24px and compact 16px.
- Standard input/button height 40px; compact controls 32–36px only for dense toolbars/table actions.
- Small control radius 6–8px; cards/sheets 10–12px; do not make every element pill-shaped.
- Thin borders and restrained shadows. Use grouping/whitespace before adding another card.
- Data-heavy tables may use compact row heights 36–40px; standard rows 40–44px.

### 4.5 Prohibited visual outcomes
- Generic old-style Bootstrap-like admin layouts or browser-default controls.
- A page made entirely of identical gray cards, nested cards or decorative KPI tiles.
- Huge empty explanatory panels or oversized hero regions in operational workspaces.
- Too many competing primary buttons or repeated row-level buttons.
- Random generated IDs/names as primary display labels.
- Dense text shrunk to fit; instead use columns, detail panels, progressive disclosure and horizontal/vertical scroll intentionally.
- Fake charts, fake metrics, fake success or static demo values presented as live state.
- Different typography, colors, spacing, badges, button families or drawer behavior per module.

## 5. Global application shell

### 5.1 Structure
- Sidebar: brand, stable product navigation groups, current selection, stage availability and environment footer.
- Topbar: context controls, global search, functional notifications, language and user menu.
- Main workspace: breadcrumb/context, page title/description, one primary action, domain content.
- One active global context chain: Tenant -> Project -> Deployment. Admin/global pages do not silently inherit Project filters.

### 5.2 Context behavior
- Tenant switch clears/revalidates Project and Deployment; Project switch clears/revalidates Deployment.
- Project list only contains projects in the active tenant and authorized to the user.
- A single-tenant user should not see an unnecessary tenant dropdown.
- Display human-readable tenant/project/deployment names; UUID is secondary diagnostic information.
- Missing context has an intentional Empty State with one next action. Do not display placeholder UUIDs or arbitrary seeded tenant names.

### 5.3 Navigation
Navigation is grouped by user task/product domain, not database schema or microservice. Planned modules must have a consistent unavailable/stage label and cannot pretend to be active. A module becomes active only when its phase implementation gate passes.

## 6. Shared component and interaction contract

Use the selected stack in `COMPONENT-STACK-AND-REUSE.md`: shadcn/ui + Radix + Tailwind, TanStack Table/Query, React Hook Form + Zod, Lucide, Sonner, ECharts and XYFlow where appropriate. Reuse official blocks as starting points. Do not build a second component library or hand-code primitive equivalents.

Shared semantic components include AppShell, Sidebar, Topbar, PageHeader, Breadcrumbs, Button, IconButton, Input, Select/Combobox, FormField, DataTable, FilterBar, StatusBadge, FactStateBadge, Sheet, Dialog, DropdownMenu, Popover, Tooltip, Skeleton, EmptyState, ErrorState, InlineNotice, CopyableValue and ConfirmActionDialog.

Rules:
- One primary action per page/section; secondary actions use secondary/outline/ghost variants.
- Icon-only controls require tooltip and accessible name.
- Row actions belong in a menu unless a frequent, unambiguous primary action is justified.
- Sheet is for quick context/preview/light edit, not multi-step or large configuration flows.
- Dialog is for concise confirmation/choice, not a large table or full workflow.
- Long/complex tasks use a dedicated workspace or Wizard only when genuine dependency sequencing exists.
- Every button has a real action or explicit disabled reason. No dead controls.
- Save, Test, Approve, Enable, Publish and Execute are distinct business actions with distinct status transitions.

## 7. Page composition and information density

Do not force every page into “title + KPI cards + table”. Select a page grammar according to the user's task:
- Overview: current state, blockers, next action, recent evidence; only decision-relevant metrics.
- Resource List: search/filter, dense server-side table, selection/batch action, quick detail.
- Resource 360: stable identity header, type-aware tabs/sections, relationships, facts, provenance and history.
- Configuration Workspace: separated connection/basic/policy/advanced sections, validation, save/test/enable states.
- Wizard: clear step, progress, current decision, back/continue and recoverable validation.
- Review Queue: exception-first grouping, evidence, batch decisions and impact summary.
- Engineering Workbench: canvas/list/tree, scope controls, object inspector and evidence/operation panel; specialized to domain.
- Evidence/Comparison: time/revision scope, source, differences and traceability.

### 7.1 Information-density rules
- Show decision-critical fields by default; move secondary attributes into expandable sections or detail views.
- Density is not achieved by shrinking fonts. Use sensible column widths, sticky identity columns, column configuration, virtualization where needed, and detail panels.
- Tables must expose the fields required to make a decision, not every database field.
- Show scope and counts (visible/total/excluded) when aggregation/filtering is applied.
- Unknown is not zero; not observed is not disconnected; not configured is not healthy; empty is not failed.
- Avoid duplicate representations of the same object across cards, tables and charts unless each answers a distinct question.

## 8. Field and operation semantics

Every field must be classified before UI implementation:
- Required input; optional input; system-generated; derived; defaulted; conditional; advanced; compliance/approval; read-only fact.

Every operation must specify target object, scope, preconditions, permission code, API, resulting state, audit behavior and failure recovery. Labels must name business actions (“Test connection”, “Publish release”, “Revoke role binding”), not vague actions (“Process”, “Submit”, “Bind”).

Forms are grouped by business purpose, not DB column order. Required fields are visible; optional/advanced fields do not obscure the main task. Conditional fields appear only when applicable. Units are always shown. Errors appear beside fields or at the relevant section. Preserve entered values after failed submission.

## 9. Mandatory UI states

Cover applicable states explicitly:
1. Initial/Loading (skeleton, not blank flash).
2. Empty (why empty + next action).
3. Ready.
4. Editing/Dirty (unsaved changes visible).
5. Validating/Testing (progress and target).
6. Saving/Submitting (prevent duplicate submission).
7. Success (only after real API success; show resulting object/revision).
8. Error (cause, impact, recovery and request ID when available).
9. Partial success (per-item success/failure; no false overall success).
10. Disabled/Forbidden (reason, no client-side permission bypass).
11. Stale/Conflict (version mismatch and compare/reload path).
12. Unavailable/Unsupported (dependency or evidence missing; not displayed as empty or healthy).

## 10. Domain-specific UX is mandatory, not optional

The global Shell and tokens are shared; domain UX grammar must follow each module specification:

### 10.1 Kickoff — process-driven, exception-first, low interaction
- Primary workflow: Import -> Identify -> Validate/Review -> Commit -> Scenario Preparation -> Release.
- Default display prioritizes exceptions and decisions, not every successful row.
- Group similar issues; show count, severity, affected scenario, representative rows and source evidence. Support batch resolve/accept/reject/map.
- Successful deterministic records are summarized/collapsed; do not ask for per-row approval without a business rule requiring it.
- Scenario Preparation remains three tabs (Topology/Fabric/Provisioning), not three asset portals.
- Topology tab supplements existing Topology workspaces; do not duplicate graph/rack editors.
- Fabric tab is IP Plan import/matching/review and CMDB IPAM write entry; Fabric consumes the immutable Network Input Release.
- Provision tab applies project/device-group configuration and exceptions; no per-device repetitive form when group inheritance is valid.
- Chat is auxiliary; structured import/review cannot depend on chat.

### 10.2 CMDB — dense data workbench, stable identity, progressive detail
- Primary tasks: find CI, understand identity/model/location/lifecycle, inspect hardware/interfaces/relations, reconcile conflicts, review provenance/history.
- List views use dense but readable server-side tables, saved/query URL state, filters, batch actions and a fast preview.
- Asset 360 uses stable identity header and type-aware sections; only relevant tabs appear for the CI type.
- External identities are grouped by type, scope, authority, source and validity; do not flatten all aliases into a giant field list.
- Expected vs physical components and Planned/Expected/Observed/Verified facts remain distinct.
- CMDB is not a topology canvas, data-quality center, change-management center or monitoring console. Deep visual graph belongs to Topology; live metrics belong to future monitoring.

### 10.3 Topology — engineering visualization workbench with five distinct visual grammars
- Global Topology: clustered/hybrid graph, progressive expansion, stable layout, bounded node/edge budget.
- Network Architecture: Spine/Leaf/role hierarchy and semantic edge bundles with exact member drilldown.
- Physical Cabling: Connection Matrix first, then BioFabric/Port Panel/Cable Inventory; exact endpoint records remain queryable.
- Link Tracing: physical route grammar plus tree/evidence table; logical trace only with scoped FIB evidence.
- Rack: precise 2D front/rear elevation as engineering truth; optional 3D is supplemental and feature-flagged.
- Graph layout is presentation only and never creates facts. Every aggregate resolves to exact members. Do not force all five workspaces into a generic React Flow graph.

## 11. Professional configuration patterns

### 11.1 AI Provider / Model / Task Routing
Keep three distinct objects and workspaces/tabs:
- Provider: human-readable name, protocol, endpoint, authentication/SecretStore reference, allowed tenant scope and reviewed data-processing policy. For V1 protocol is fixed OpenAI-compatible Chat Completions; if only one protocol is supported, show it as a fixed explanatory value rather than a pointless selector. API Key is required on create, password-type, write-only; blank on edit means retain existing key.
- Model: owning Provider, display name, exact API Model ID, known context/output limits, tested text/structured-JSON capabilities and test status.
- Task Routing: task profile, primary/fallback model, token/time/retry budgets, source classes and `requires_knowledge_pack`.

Provider connection test, Model capability test, data-policy review, tenant opt-in, provider enablement and task routing are distinct states. Connection success does not mean policy approved or service enabled. Use human-readable tenant names, not UUID text inputs. Default timeout/concurrency are system defaults; advanced tuning is not required to create a provider.

### 11.2 RBAC
Separate Role Definition, Permission Catalog and Role Binding. Role list shows name, description, scope, built-in/custom, permission summary and binding count. Role detail shows actual permissions grouped by domain, not only a number. Member authorization is user-centric and names Tenant/Project scope. Built-in roles are protected. Unknown/random generated role labels are not presented as official roles; investigate seed/API provenance and show as unclassified pending governance.

## 12. Accessibility, bilingual and responsive behavior

- zh-CN/en-US via i18next; all visible text is translation-key based. Domain/API enum values remain stable English.
- Keyboard access for all controls; visible focus ring; Escape behavior for overlays; focus trap/restore for Dialog/Sheet.
- Tables and graphs need keyboard/list alternatives for core tasks.
- Respect reduced motion; no constant animation/parallax.
- Desktop-first operational layouts must remain usable at 1280px and 1024px. At 390px, use deliberate stacked/overflow patterns; do not merely shrink dense engineering tables into unreadable columns.

## 13. Codex page implementation workflow

Before coding a page/slice, Codex must briefly derive:
- user role and Tenant/Project/Deployment scope;
- business task and page grammar;
- objects/data source and fact/lifecycle states;
- required/optional/default/derived/advanced fields;
- primary/secondary actions and preconditions;
- API operations and permission codes;
- loading/empty/error/partial/stale/forbidden states;
- downstream effects and acceptance scenario;
- shared components and domain-specific visualization grammar.

Then: read authoritative module docs -> map data/API/permissions -> define information hierarchy and task path -> resolve missing contracts -> implement vertical slice -> test real behavior -> inspect browser at target sizes -> capture screenshots -> report evidence/limitations. Do not begin by writing JSX from a feature list.

## 14. Visual and interaction acceptance gate

Every UI-bearing phase must pass:
- Visual review at 1920x1080 and 1440x900; 1280x800 for dense screens; 390x844 for responsive behavior where applicable.
- Correct hierarchy, readable density, consistent tokens and no clipping/overlap/uncontrolled scroll.
- Real API data; no mock presented as live data.
- All visible controls work or have an explicit disabled reason.
- Main task can be completed through the shortest sensible path; no unnecessary page jumps or per-row confirmation.
- Required UI states, permission scopes, keyboard/focus and zh-CN/en-US verified.
- At least one real-browser screenshot per page; complex workflows capture initial, validation, success and failure/partial states.
- Domain-specific data-volume and interaction tests (Kickoff representative workbook; CMDB large asset/relationship set; Topology graph/matrix/trace/rack samples).

Passing TypeScript, using shadcn or matching tokens is not proof of UX quality. A page cannot be marked complete until business correctness, information expression, interaction efficiency and browser verification all pass.

## 15. Prohibited implementation shortcuts

- No generic CRUD template for Kickoff/CMDB/Topology.
- No all-fields-on-one-form or giant configuration Dialog.
- No complex workflow in a narrow Sheet.
- No repeated card layout to imitate modern SaaS.
- No hardcoded demo data or success toasts without backend response.
- No changing domain contracts to make a UI easier.
- No second component library, generic form builder, visual rule editor, chat-only import workflow or duplicate topology editor.
- No inventing unsupported physical/logical topology or hardware facts.

**Final principle: keep backend/domain rigor intact; hide unnecessary complexity, not engineering truth.**


## 16. P1 implementation baseline — 2026-11-09

This section incorporates the uploaded `KEEL-GLOBAL-UIUX-IMPLEMENTATION-STANDARD.md` into this single authority. The upload is source material, not a second evolving global standard. Sections 1–15 continue to govern all later modules.

### Login and shared shell
- Desktop login uses a 45% ink-blue brand pane and 55% light form pane; form max-width 400px. Use restrained topology linework, not decorative metric cards. No prefilled credentials; show password toggle, submitting state and recoverable inline errors. Only enabled SSO providers appear. Language switch stays in the upper-right. Mobile becomes one column.
- Shared shell uses the 248px Sidebar and 64px Topbar. Group navigation into workspace, organization/access, connections/configuration and activity. Current navigation has a background and a narrow accent, not color alone. Future modules retain routes and use a clock/tooltip; do not duplicate “planned” badges on every surface.
- Tenant context displays a name and a searchable selector only when switching is possible. Project/deployment controls remain unavailable until their phase. Global search searches available pages; do not imply unimplemented business search. Notification UI must explain unavailable integration rather than invent events.
- Mobile topbar uses icon-only language/search/account affordances with accessible names. Use Sheet navigation and horizontal overflow inside tables, never at document level.

### Reusable controls and page composition
- `packages/ui/src/styles.css` owns the tokens. `packages/ui/src/components` owns Button/Input/Select/Label/Card/Badge/Table/Dialog/Sheet/Tabs/DropdownMenu/Tooltip/Alert/Skeleton/Toast and official Command/Popover. Modules compose these; they must not implement replacement base controls.
- Use official shadcn/Radix interactions, RHF/Zod forms and TanStack Query/Table. Searchable remote selectors use Command + Popover and cursor loading; labels are human-readable. An identifier belongs in a technical-details disclosure with a copy action.
- Object lists provide search, loading, empty/error/retry and cursor controls. Configuration forms group purpose/help on the left and related fields on the right at desktop widths, then stack on mobile. Use a dirty-aware save bar; saving, testing and enabling are independent actions.
- Role definitions, permission catalog and member authorization remain separate tasks. Protected roles are readable and clonable, not silently editable. Permission changes show added/removed grants before saving.
- Ordinary edits do not require confirmation. Deactivation, suspension, session revocation and access removal explain impact before confirmation. After success invalidate the relevant data; after failure keep the user's input.

### Honest configuration and operational data
- Per the user's P1 scope decision, AI Provider currently collects name, API endpoint, API key and protocol only. V1 protocol is fixed OpenAI-compatible Chat Completions. Key is required on creation and write-only; blank on edit preserves it. Saving leaves the provider disabled. Models, routing, tenant AI processing and actual model execution are deferred to the Kickoff Skill work; do not add fake test/enable successes or require policy fields prematurely.
- OIDC discovery test is separate from sign-in protocol verification and enablement. Changing issuer/client/secret/tenant scope invalidates the saved test state. Unsaved configuration must not be tested or enabled.
- Overview cards show service name/icon, actual availability and client check time only. Do not invent latency, uptime or health scores. Engineering context not yet available is explained as a phase state, with useful current administration actions.
- Audit lists are newest first and use actor/object names where available; immutable IDs remain in technical details. Safe summaries never contain passwords, API keys, session tokens or client secrets. Operational logs preserve actual message/severity/request correlation.

### Acceptance evidence
- Validate business operations in a disposable database: login/change password/logout, tenant creation and boundary checks, role definition/grants, invitations, configuration save/key retention and version conflicts. Existing development data and credentials must remain intact.
- Review 1920×1080, 1440×900, 1280×800 and 390×844; both languages, keyboard focus, error recovery and no document-level horizontal overflow. Screenshots are internal evidence, not a substitute for deployed interaction acceptance.

## 17. Project/Deployment interaction baseline — P2

- Retain the P1 visual system. Project list is a searchable engineering index with status, owner, membership and server-side sort/cursor controls; creation is a focused dialog. No extra dashboard metrics or wizard.
- Project workspace has Overview / Deployments / Members / Settings tabs, a stable name/code/owner header and explicit read-only archive state. Project code is immutable after creation. Owner transfer explains the effect on both users' access.
- The topbar exposes Tenant → Project → Deployment. Selecting another tenant clears both lower contexts. Project/deployment changes remove stale engineering queries while preserving global Admin data and the newly selected project's already-valid data; do not flash the entire page back to a skeleton.
- At narrow widths the engineering selectors move into the project workspace, while the global topbar remains compact. Tables scroll internally and dialogs fit the viewport.
- Delivery Overview uses compact source rows with actual status, revision, freshness and source link; no repeated large empty cards. Show one explanation for unavailable source modules. Recent activity uses readable action names; technical IDs are not the headline.
- Save, archive, member removal and context selection are real operations. Archive/remove dialogs explain impact; owner removal requires transfer. Source aggregation is read-only and never fabricates release, blocker or readiness data.


### Shared categorical chart palette — 2026-11-15

Approved ECharts statistical visualizations consume shared CSS variables `--chart-1` through `--chart-6` from `packages/ui/src/styles.css` (blue, light blue, indigo, teal and neutral tones). These encode categories only, never health, acceptance or lifecycle status. Use labels, exact values, keyboard-accessible equivalent links and progressive tooltips. Charts remain in the existing light workspace/card hierarchy; no second theme or handcrafted chart renderer. CMDB overview uses at most two charts, with explicit denominators and real project aggregates.
