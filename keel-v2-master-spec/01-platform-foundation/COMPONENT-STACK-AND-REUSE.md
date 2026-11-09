# Keel V2 UI Component Stack & Reuse Policy

**Decision status: Recommended baseline for the greenfield frontend.**  
**Rule: reuse mature libraries and official blocks; build only Keel-specific domain compositions.**

## 1. Core UI foundation (use directly)

### shadcn/ui + Radix UI + Tailwind CSS

Use the official shadcn/ui component registry and blocks as the default component foundation. Start from ready-made blocks rather than designing equivalent page structures from scratch:
- Login: official `login-03` or `login-04` block; choose one after visual review.
- App shell/sidebar: official `sidebar-07` (collapsible icon sidebar) or `sidebar-03` (submenu pattern); adapt one consistent pattern.
- Dashboard: official `dashboard-01` as a restrained layout reference, not a mandate to add decorative KPI cards.
- Tables: official shadcn Data Table examples paired with TanStack Table.
- Settings/forms: official shadcn form and settings patterns.
Install with the shadcn CLI and bind real Keel API data; do not copy a screenshot and manually recreate it.

- Select the Radix-based shadcn/ui base for this project and keep it consistent. Do not mix Radix and Base UI implementations for the same component family.
- Use the official shadcn/ui components for Button, Input, Select, Combobox, Checkbox, Radio, Tabs, Sheet, Dialog, Dropdown Menu, Popover, Tooltip, Command, Sidebar, Breadcrumb, Table, Skeleton, Alert, Badge, Separator, Calendar and related primitives.
- Use official shadcn/ui Blocks as starting points for Login, Sidebar/App Shell, Dashboard, Settings, Data Table and forms. Adapt the block to Keel data and navigation; do not redraw these patterns from scratch.
- Use shadcn CSS-variable theming and Tailwind semantic tokens. The Keel Global Design System defines token values and semantic variants; it does not reimplement the component behavior.
- Install only the components/blocks actually used. Keep source attribution and license notices where required.

Official references:
- Components: https://ui.shadcn.com/docs/components
- Blocks: https://ui.shadcn.com/blocks
- Theming: https://ui.shadcn.com/docs/theming
- Registry: https://ui.shadcn.com/docs/registry/getting-started
- Radix primitives: https://www.radix-ui.com/primitives/docs/overview/introduction

### Why this choice
shadcn/ui provides reusable, editable components and ready-made page blocks; Radix supplies accessible interaction primitives. Keel only owns tokens, approved variants and product-specific compositions. This is reuse, not a bespoke component library project.

## 2. Data tables

### Default: TanStack Table + shadcn Data Table pattern
Use:
- `@tanstack/react-table` for table state, sorting, filtering, grouping, selection and server-side pagination.
- shadcn Data Table examples/components for rendered markup and controls.
- `@tanstack/react-virtual` only for genuinely large visible row/column sets.

Do not hand-write sorting, selection, pagination and column-state engines.

### Optional alternative: AG Grid
Use AG Grid only if a specific screen demonstrably needs advanced spreadsheet-like features (complex range selection, pivoting, enterprise grouping, very large virtualized grids) that TanStack + shadcn cannot reasonably provide.

Before adopting AG Grid Enterprise, explicitly approve its license and cost. Do not install both AG Grid and TanStack Table for the same screen. Default remains TanStack Table.

References:
- TanStack Table: https://tanstack.com/table/latest/docs/overview
- AG Grid React: https://www.ag-grid.com/react-data-grid/

## 3. Forms and validation
- React Hook Form for form state.
- Zod for shared client-side schema validation.
- `@hookform/resolvers` to connect Zod.
- shadcn Form components for field layout, labels, help text and errors.
- Server-side Go validation remains authoritative; frontend validation is for immediate feedback.

Do not build a generic form builder or custom validation framework.

References:
- https://react-hook-form.com/
- https://zod.dev/

## 4. Server state and routing
- TanStack Query for server state, caching, invalidation, mutation and request lifecycle.
- React Router for route composition unless a platform decision explicitly selects another router.
- URL search params hold shareable list filters, selected project/deployment and topology view state where appropriate.

Do not build a custom API cache or global data-fetching framework.

References:
- https://tanstack.com/query/latest/docs/framework/react/overview
- https://reactrouter.com/

## 5. Visualization libraries

### Charts: Apache ECharts
Use ECharts for real data charts such as asset distribution, capacity summaries and future operational analytics. Prefer built-in chart types and themes. Do not draw charts manually with SVG/Canvas.

Reference: https://echarts.apache.org/en/

### Interactive node/edge diagrams: React Flow / XYFlow
Use `@xyflow/react` for interactive node/edge canvases where pan, zoom, selection, custom nodes and controls are useful. It is appropriate for selected Topology and future Fabric canvas experiences, but not every visualization must be a React Flow graph.

Use server-produced bounded subgraphs and the Topology anti-hairball contract. React Flow is a renderer/interaction layer, not a graph database, graph query engine or source of physical truth.

Reference: https://reactflow.dev/

### Rack 3D: Three.js + React Three Fiber + Drei (optional P2)
Use `three`, `@react-three/fiber` and `@react-three/drei` for the optional 3D rack view. Do not build a 3D engine. Use verified CAD/GLTF/GLB assets where available; otherwise clearly label neutral boxes as schematic. 2D rack elevation remains authoritative and WebGL failure falls back to 2D.

References:
- https://threejs.org/
- https://r3f.docs.pmnd.rs/
- https://github.com/pmndrs/drei

### Advanced config editor (future Fabric)
If a future Fabric screen needs structured raw configuration editing, use Monaco Editor rather than building a code editor. Keep semantic diff as the primary UI and raw YAML/JSON as an advanced view.

Reference: https://microsoft.github.io/monaco-editor/

## 6. File upload
- Use browser file input and `react-dropzone` for accessible drag-and-drop selection.
- Use server-side chunking/resume or Uppy/tus only if real file sizes/network conditions require it.
- File parsing, validation and progress are backend job responsibilities; the UI library does not parse spreadsheets.

## 7. Internationalization
Use `i18next` + `react-i18next` for `zh-CN` and `en-US`. All visible strings are translation keys; no hardcoded page copy. Keep domain enum/API values stable English.

References:
- https://www.i18next.com/
- https://react.i18next.com/

## 8. Icons, feedback and motion
- Icons: `lucide-react`.
- Toasts: `sonner` (aligns with current shadcn guidance; do not build a toast manager).
- Motion: use CSS transitions for normal interactions; add Motion only when a real complex transition needs it.
- Avoid icon packs mixed in the same app.

## 9. What Keel is allowed to build

Keel may build:
- global design tokens and theme;
- shared app shell composition using shadcn blocks;
- thin wrappers that enforce Keel semantics/accessibility/permissions;
- domain-specific components such as AssetIdentityHeader, ComponentTree, IPAssignmentTable, TopologyEvidencePanel and ProvisionDeviceGroupTable;
- the five topology-specific visual grammars and their data binding.

Keel must not build from scratch:
- button/input/select/dialog/sheet/tooltip/combobox primitives;
- generic table state engine;
- generic form state/validation engine;
- chart rendering engine;
- node/edge canvas interaction engine;
- 3D renderer;
- code editor;
- i18n runtime;
- toast/notification primitive.

## 10. Dependency governance
- Pin compatible versions in lockfile; upgrade deliberately.
- Before adding a new UI package, check whether shadcn/Radix/TanStack already covers the need.
- Avoid two libraries doing the same job.
- Review package license, maintenance activity, React compatibility and bundle impact.
- Record chosen version and reason in `TECH-STACK-DECISIONS.md`.

## 8. Product cohesion rule

The component stack is one shared design foundation, not a mandate to make all modules look identical.
- Global Shell, Tenant/Project/Deployment context, breadcrumbs, page headers, dialogs, toasts, forms, tables and empty/error states are shared.
- Module-specific workspaces may use specialized layouts: Kickoff review workspace, CMDB Asset 360, Topology canvas, Fabric engineering workbench and Provision execution view.
- Shared components own behavior/accessibility; modules compose them and add domain-specific presentation.
- Do not copy entire reference-product UI screens or introduce a second UI component library.
