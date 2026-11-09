# Keel V2 Global Design System
**Version 1.0.0 · Global UI/UX Authority · Applies to every implemented module**

> This is the single authoritative visual and interaction contract for Keel V2. Login, Admin/RBAC, Project, CMDB, Kickoff, Topology and every future module (Fabric, Provision, Auto Jobs, Validation, Fleet, Monitor, Issues, Flows) must use it. Module documents may define content and workflows, but may not independently redefine typography, colors, spacing, navigation, controls, tables, dialogs, drawers, states or responsive behavior.

## 1. Design intent

Keel is a professional GPU infrastructure engineering platform. The UI must feel:
- precise and calm, not decorative;
- information-dense but easy to scan;
- consistent across modules;
- operationally trustworthy;
- fast for repeated engineering tasks;
- modern enterprise SaaS, not a generic admin template.

Avoid:
- excessive gradients, glassmorphism, neon and oversized hero sections;
- large explanatory panels that consume half the viewport;
- excessive KPI cards and nested cards;
- different button styles in each module;
- different drawer, table, filter or form behavior per module;
- decorative charts without a real operational question;
- arbitrary colors or spacing hardcoded inside pages.

## 2. Global application shell

### 2.1 Desktop structure
- Global topbar: 56px high.
- Sidebar expanded: 240px; collapsed: 64–68px.
- Main content: fills remaining width; standard padding 24px; compact 16px.
- Page header: title/description left, primary action right.
- Content should use available width for data tables and engineering details. Do not impose narrow article widths on operational pages.
- Sidebar groups are stable across all modules.
- Topbar contains: Keel logo, environment indicator, global search, notifications only if functional, active Tenant switcher, Project switcher, user menu.

### 2.2 Navigation
- Workspace: Overview, Projects.
- Engineering Data: CMDB, Kickoff.
- Infrastructure: Topology (current implementation); Fabric and Provision (approved next-stage products).
- Automation: Kestra-backed execution integration (introduced with Fabric/Provision; no custom engine).
- Operations: Validation, Fleet, Monitor, Issues, Flows (separate later phases).
- Administration: Admin.

A route displays Planned only until its approved implementation phase begins. Fabric and Provision are not permanently placeholder products; they are the next implementation workstreams after Topology.

### 2.3 Tenant and Project context
- Tenant switcher appears for users with more than one tenant membership; single-tenant users see the active tenant as compact context or no switch control.
- Project switcher is global and consistent, and lists only projects in the active tenant.
- Switching Tenant clears the selected Project/Deployment if they do not belong to the new tenant.
- Switching Tenant and switching Project are distinct operations and both update server-validated context.
- Project switcher is global and consistent.
- Project-scoped pages show selected project context in the page header or breadcrumb.
- Admin/global pages do not silently inherit a project filter.
- Changing project refreshes only project-scoped queries.
- No project selected: show a consistent project-selection empty state.

## 3. Design tokens

All tokens must be centralized as CSS variables / Tailwind theme values. Components must consume semantic tokens, not raw hex values.

### 3.1 Color system
Use a neutral light theme as the default baseline. Dark theme may be added only if implemented consistently across all modules.

Suggested semantic tokens:
- `--background`: #F7F8FA
- `--surface`: #FFFFFF
- `--surface-subtle`: #F1F3F6
- `--surface-muted`: #E9EDF2
- `--foreground`: #17202B
- `--foreground-secondary`: #586575
- `--foreground-muted`: #7C8795
- `--border`: #E2E7ED
- `--border-strong`: #CBD3DD
- `--primary`: #315EAB
- `--primary-hover`: #274F95
- `--primary-foreground`: #FFFFFF
- `--success`: #16835D
- `--warning`: #B7791F
- `--destructive`: #C44747
- `--info`: #3977B8
- `--focus-ring`: #6B9CE5

Semantic status usage:
- Success: completed, verified, active/healthy.
- Warning: pending review, attention, stale.
- Destructive: failed, conflict, retired, destructive action.
- Info: planned, informational, neutral progress.
- Neutral: draft, unknown, inactive.
Never rely on color alone; always pair with text/icon.

### 3.2 Typography
Use one global font stack. Prefer the existing product font if already selected in the new repo; otherwise use a modern system sans stack:
`Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`.

- Page title: 22–24px / 600.
- Section title: 15–17px / 600.
- Body: 13–14px / 400–500.
- Table body: 13px.
- Metadata/helper: 11–12px.
- Button: 13px / 500.
- IDs, SN, MAC, IP, hashes: monospace with tabular numerals.
- Numeric columns: `font-variant-numeric: tabular-nums`.
Do not introduce module-specific font families or arbitrary font sizes.

### 3.3 Spacing scale
Use a 4px base scale:
`4, 8, 12, 16, 20, 24, 32, 40, 48, 64`.

Common rules:
- Inline control gap: 8px.
- Form field gap: 16px.
- Section gap: 24px.
- Page section gap: 24–32px.
- Card padding: 16–20px.
- Page padding: 24px desktop / 16px compact.

### 3.4 Radius, border and shadow
- Small controls: 6px.
- Inputs/buttons: 7–8px.
- Cards/sheets: 10–12px.
- Pills: full radius.
- Border: 1px semantic border.
- Shadow: subtle and only for overlay/elevation; do not put heavy shadows on every card.

### 3.5 Density
- Standard table row: 42px.
- Compact table row: 36–38px.
- Input/button height: 36–40px.
- Icon button: 32–36px.
- Sidebar item height: 36px.
- Avoid oversized controls that waste viewport.

## 4. Global component contract

Directly adopt the official shadcn/ui component registry and page blocks with the Radix primitive base as the component foundation. Do not ask Codex to redraw or hand-code equivalent base controls. Use the exact package choices in `COMPONENT-STACK-AND-REUSE.md`. Build only a thin shared semantic layer in `packages/ui`; do not create a second component library or rebuild primitives. Official blocks should be used as starting points for Login, App Shell, Sidebar, Tables and Settings.

Required shared components:
- `AppShell`, `Topbar`, `Sidebar`, `SidebarGroup`, `NavItem`
- `PageHeader`, `Breadcrumbs`, `SectionHeader`
- `Button`, `IconButton`, `ButtonGroup`
- `Input`, `SearchInput`, `Select`, `Combobox`, `Textarea`
- `FormField`, `FormSection`, `InlineFieldError`
- `DataTable`, `TableToolbar`, `FilterBar`, `ColumnVisibility`
- `StatusBadge`, `FactStateBadge`, `PermissionBadge`
- `Sheet`, `Dialog`, `Popover`, `DropdownMenu`, `Tooltip`
- `EmptyState`, `ErrorState`, `Skeleton`, `InlineNotice`
- `CopyableValue`, `MonospaceValue`, `Timestamp`
- `ConfirmActionDialog`

Rules:
- Shared components own their styling and behavior.
- Modules pass data/configuration, not custom CSS for common patterns.
- Module-specific components are allowed only when they represent domain concepts (e.g. ComponentTree, IPAssignmentTable).
- No duplicate Button, Drawer, DataTable, Badge or Form implementations inside modules.

## 5. Buttons and actions

Variants:
- Primary: one main action per page/section.
- Secondary: normal alternative.
- Outline: low-emphasis action.
- Ghost: table row and toolbar actions.
- Destructive: destructive action only.

Sizes:
- sm: 32px.
- default: 36px.
- lg: 40px.
- icon: 32–36px.

Rules:
- Do not place multiple competing primary buttons together.
- Labels use verbs: Create project, Add asset, Publish release.
- Icon-only buttons require tooltip and accessible label.
- Loading state disables duplicate submission and shows progress.
- Never show success toast before API success.

## 6. Forms and editing

- Use React Hook Form + Zod.
- Inline validation next to the field.
- Server errors map back to field or form-level error.
- Preserve user input after failed submission.
- Required markers are consistent.
- Units are always visible (W, mm, U, bps, GB, °C).
- Auto-inherited values show a subtle “Inherited from model/profile” label and source.
- Read-only observed/verified facts are not silently overwritten.
- Use focused Sheet for simple edits; use a dedicated page only for complex multi-section entity editing.
- Avoid multi-step wizards unless there is a real dependency that cannot be expressed in one form.

## 7. Tables and data-heavy screens

- Server-side pagination, sorting and filtering.
- Search debounce 250–350ms.
- Keep essential columns visible; secondary columns configurable.
- First identity column may be sticky.
- Row click behavior must be consistent: open preview Sheet or navigate, not both unpredictably.
- Selection reveals a contextual batch action bar.
- Row actions go in a menu; do not show many icons in every row.
- Empty state explains why there is no data and gives one next action.
- Loading uses skeleton rows.
- Partial errors do not erase successful rows.
- Long values truncate with copy/full-value affordance.
- Do not load all records to browser memory.

## 8. Sheet, Dialog and detail behavior

### Sheet
Use for:
- quick preview;
- simple edit;
- small contextual operation.

Do not use for:
- complex workflows;
- multi-step engineering configuration;
- huge nested forms.

Width:
- quick view: 480–560px;
- focused edit: 560–680px;
- mobile/tablet: full width.

Sheet structure:
- sticky header with title/identity;
- scrollable body;
- sticky footer for Save/Cancel when editing.

### Dialog
Use for:
- confirmation;
- destructive action;
- concise choice.

Do not put large data tables or full entity details inside dialogs.

## 9. Status and fact presentation

Lifecycle state and fact state are separate concepts.

Lifecycle:
planned, ordered, received, inventoried, installed, commissioned, operational, maintenance, retired, replaced.

Fact state:
planned, expected, observed, verified.

Use consistent badges and labels globally. Do not invent new status colors per module.

## 10. Interaction states

Every interactive control supports:
- default
- hover
- focus-visible
- active
- disabled
- loading (where applicable)

Every data page supports:
- loading
- empty
- no results
- error/retry
- partial success
- permission denied
- stale data
- conflict

Use skeletons for initial loading; inline errors for local failures; toast for completed actions; avoid modal error spam.

## 11. Accessibility and keyboard

- WCAG 2.2 AA target for contrast and keyboard operation.
- Visible focus ring.
- Semantic headings and labels.
- Inputs have accessible names.
- Dialog/Sheet focus trap and focus return.
- Tables support keyboard navigation where applicable.
- Do not encode status by color alone.
- Respect reduced motion.

## 12. Responsive behavior

Desktop-first for engineering workstation use:
- >=1280px: full sidebar and dense tables.
- 1024–1279px: compact sidebar or collapsible.
- 768–1023px: sidebar collapsed, tables prioritize columns.
- <768px: single-column forms, full-width Sheets, horizontal table scrolling or card fallback for simple lists.
Do not attempt to fit complex engineering tables into tiny cards if that harms comparison.

## 13. Motion

- Short transitions: 120–180ms.
- Use motion for state feedback and navigation only.
- No constant animation, parallax, floating decoration or animated gradients.
- Respect reduced-motion preference.

## 14. Module extension rules

A module may define:
- domain-specific page composition;
- domain-specific table columns;
- domain-specific visualization;
- domain-specific validation content.

A module may NOT redefine:
- global colors;
- typography scale;
- spacing scale;
- buttons/inputs/tables/sheets/dialogs;
- navigation shell;
- status semantics;
- loading/empty/error patterns.

All module UI specs must state: “Conforms to Keel V2 Global Design System; this document only defines module-specific information architecture and interactions.”

## 15. Visual QA gate

Before a module is accepted:
- all pages use shared AppShell and PageHeader;
- all buttons/inputs/tables/sheets use shared components;
- spacing and typography follow tokens;
- no giant empty explanatory panels;
- no inconsistent badge colors;
- no dead controls;
- loading/empty/error/permission states are implemented;
- keyboard and focus states work;
- 1440px and 1280px desktop layouts are reviewed;
- 1024px compact layout is checked;
- screenshots of list/detail/form states are reviewed together to ensure cross-module consistency.


## 16. Component reuse authority

`COMPONENT-STACK-AND-REUSE.md` and `TECH-STACK-DECISIONS.md` are the authoritative library selection. This Global Design System defines Keel tokens and behavior; it is not permission to reimplement base components. Use shadcn/ui blocks/components, Radix, TanStack, ECharts, XYFlow and other selected libraries directly. Only domain-specific compositions may be custom.
