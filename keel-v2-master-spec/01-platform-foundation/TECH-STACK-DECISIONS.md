# Keel V2 Technical Stack Decisions

**This file is the selected implementation baseline. Do not add equivalent competing libraries without an ADR.**

## Frontend
- React + TypeScript + Vite.
- Tailwind CSS.
- shadcn/ui with the Radix primitive base.
- Lucide React icons.
- TanStack Query for server state.
- React Router for routing.
- React Hook Form + Zod for forms.
- i18next + react-i18next for zh-CN/en-US.
- Sonner for toast feedback.
- `react-dropzone` for accessible Kickoff file selection; resumable upload library only if proven necessary.
- TanStack Table + shadcn Data Table for data grids.
- Apache ECharts for charts.
- `@xyflow/react` for selected interactive graph/canvas views.
- Three.js + React Three Fiber + Drei only for optional Rack 3D (P2).
- Monaco Editor only if future Fabric needs an advanced raw config editor.

## Backend
- Go modular monolith.
- PostgreSQL 16+ with required `btree_gist` and `pg_trgm` extensions.
- `pgx/v5` as the Go PostgreSQL driver; SQL-first repositories and `sqlc` for typed query generation. No general ORM in V1.
- `pressly/goose` SQL migrations; every migration must run from an empty database.
- AWS SDK for Go v2 S3 client against MinIO/S3-compatible endpoints.
- OpenAPI 3.1 as API contract source; Redocly CLI lint/bundle, `oapi-codegen` for Go models/interfaces, `openapi-typescript` + `openapi-fetch` for frontend types/client.
- SQL-first repositories / batch SQL for high-volume operations.
- Object storage adapter for files.
- Kestra as external execution platform when Fabric/Provision phases begin.

## Explicit non-selections
- No second component library (e.g. do not mix Ant Design/Mantine/MUI into the same product).
- No custom table engine.
- No custom form state engine.
- No custom charting engine.
- No custom graph interaction engine.
- No custom 3D renderer.
- No custom workflow/scheduler/worker/SSH engine.
- No OCR service in V1; ClamAV and Poppler are the only added Kickoff file-processing runtime services.
- No graph database until query benchmarks prove PostgreSQL insufficient.

## Selection policy
- Use official shadcn/ui blocks as page scaffolds (login, sidebar, dashboard, table, settings) then bind real Keel APIs.
- Reuse upstream components; customize tokens/variants, not interaction internals.
- Use only one implementation for each primitive family.
- Pin exact compatible versions in lockfile and validate React/Tailwind compatibility before initial foundation freeze.
- Any exception requires a short ADR with unmet requirement, alternatives, license and maintenance status.

## 2026-11-11 — Topology canvas renderer activation

- Activate already-selected `@xyflow/react` at pinned version `12.12.1` (MIT) for bounded Global/Network node-edge canvases, pan/zoom, keyboard selection and controls. Follow the upstream [ReactFlow component](https://reactflow.dev/api-reference/react-flow) and [custom node](https://reactflow.dev/learn/customization/custom-nodes) APIs. Disable connecting, reconnecting, node dragging and delete actions for read-only engineering views.
- Lazy-load Topology and its renderer; keep connection matrix/TanStack inventory, BioFabric, evidence trace and rack SVG as their distinct domain expressions. No new competing component library, graph database or custom graph interaction engine.
- Current activation is an explicitly labeled isolated Mock presentation milestone; production query/Release integration remains separate. React/TypeScript build and browser behavior verified in the delivery record.


### Rack 3D implementation pin (2026-11-13)

The already-selected optional Three.js engine is pinned to `three@0.187.0` with matching TypeScript types. RackRoom loads lazily and uses native Three.js/OrbitControls with change-driven rendering and disposal. No additional React 3D abstraction or competing renderer is required for the current schematic room. Layout coordinates remain presentation-only; measured room geometry is a separate canonical input gap.

## 2026-11-14 — Flows V2.4 self-owned workbench

The user-approved `KEEL-FLOWS-Kestra.md` replaces the embedded Vue workbench with Keel React pages. Activate Monaco Editor `0.56.0` with `@monaco-editor/react` `4.7.0` (MIT), loaded locally with its Worker; no CDN loader. Use `yaml` `2.9.0` (ISC) for source-preserving AST patches and ELK.js `0.11.0` (EPL-2.0) for compound task layout in the existing React Flow renderer. Versions are pinned in package-lock.json. YAML remains the engine definition; graph positions are presentation only. This does not authorize another component library, execution engine or script store.

## 2026-11-14 — Flows Copilot response rendering

Use `react-markdown@10.1.0` and `remark-gfm@4.0.1` (MIT, exact versions in the web workspace and lockfile) to render conversational explanations, lists, tables and code blocks. This is a text renderer, not a second UI library or AI framework. Follow the [official React Markdown component API](https://github.com/remarkjs/react-markdown): no raw HTML plugin; Keel renders generated links/images as text so model content does not create external navigation or network image requests. Local shared controls and Monaco Diff remain responsible for proposal review/apply; the existing Gateway owns model calls. No native Vue host, autonomous tool runtime or competing editor is introduced.
