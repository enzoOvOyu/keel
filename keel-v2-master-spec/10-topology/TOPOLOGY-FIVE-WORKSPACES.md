# Keel Data Center Topology — Five Workspaces Engineering & Visualization Specification

**Version 1.0.0 · Source: user-provided topology.md (V3, 2026-10-31) · Status: implementation baseline for the phase before Fabric**

## 1. Product positioning

Topology is an engineering visualization and evidence-query product over CMDB facts. It answers:
- Where is the equipment?
- How is the infrastructure organized?
- Which physical endpoints are connected?
- What path can the available evidence actually prove?
- What is installed in a rack, and where?

CMDB owns asset identity and persistent relationships. Kickoff owns engineering data import, review, scenario preparation and release. Topology owns read/query projections and visual interaction. It is not a second asset database and its visual layout never creates or changes physical facts.

Five workspaces:
1. Global Topology.
2. Network Architecture.
3. Physical Cabling.
4. Link Tracing.
5. Rack Visualization (2D primary, optional 3D enhancement).

Topology is implemented after CMDB and the Kickoff data contracts are stable, and before Fabric. Fabric later consumes the same CMDB/Kickoff source snapshots; it does not replace or redefine physical topology.

## 2. Hard engineering truth rules

These rules apply to backend projections, frontend rendering, exports and tests.

1. A registered/planned cable is not proof of field verification.
2. A missing connection record does not mean a port is free, disconnected or healthy.
3. LLDP, FDB, ARP and DDM are observations/evidence, not permanent physical cable records.
4. BGP adjacency is not a forwarding path.
5. A physical trace stops at a switch port unless an explicit, validated patch-through relation proves continuity.
6. Logical trace requires FIB/forwarding-table evidence scoped by VRF, address family, direction and observation time. If unavailable, return `UNSUPPORTED` with reason; do not run ordinary device-neighbor BFS and call it a route.
7. Graph layout, clustering, edge bundling, matrix ordering and 3D geometry are presentation only. They cannot create, delete, infer or mutate CMDB relationships.
8. Every aggregate/bundle/matrix cell must be traceable to exact member Cable/Connection IDs and endpoint IDs.
9. Incomplete, conflicting, stale and unverified records remain queryable; never hide them to make the graph look healthy.
10. Asset identity is stable ID. Do not resolve unknown IDs by fuzzy name matching during navigation.
11. Position and network membership are separate layers. Network communities must not determine rack/Pod placement.
12. Do not sum repeated appearances of the same asset across views/layers as unique asset counts.

## 3. Five workspaces and their visual grammars

These are five different tasks, not five skins of one generic graph.

### 3.1 Global Topology — Cluster Map + Hybrid Graph

**Question:** What is the data-center structure and where is each device?

Main visual:
- Location hierarchy based on actual CMDB hierarchy: Data Center / Region / Pod / Rack.
- Pod-level cluster overview.
- Rack/Leaf local matrix or grouped member view.
- External inter-group connection bundles only where real endpoint references exist.
- Device directory as an accessible alternative to graph interaction.

Do not:
- draw every port in the global view;
- create a fake geographic floorplan when coordinates are absent;
- use a force-directed layout as a substitute for known location hierarchy;
- treat a central Spine backbone glyph as a new physical switch or cable junction.

Interactions:
- Search by hostname, SN or stable asset ID.
- Selecting a search result navigates to the correct Pod/scope and opens the exact object evidence.
- Selecting a Pod expands local Server × Leaf / Rack × Leaf matrix and device list.
- Selecting a matrix cell returns its exact Cable member set.
- Selecting an external bundle opens paginated original cable members.
- URL preserves scope, selected asset, row, column, bundle and query.
- Layout ordering remains deterministic when selection/highlight changes.

Aggregation:
- Only aggregate complete endpoint relationships into healthy-looking bundles.
- Incomplete records stay in a separate exception/inventory surface.
- Unknown location goes to “Unplaced”; never guess a Pod.
- Aggregate counts and member query references are explicit.

### 3.2 Network Architecture — Fabric Flow + Semantic Edge Bundling

**Question:** How are network roles and devices physically interconnected?

Main visual:
- Role skeleton in columns: Spine, Leaf, Compute/Host groups (adapt to actual known roles).
- Group hosts by rack/location where known.
- Fabric and Pod selectors.
- Switch/device directory.
- Edge bundles represent exact cable member sets between compatible groups/device pairs.

Rules:
- Plane/Tier/Fabric membership comes from explicit source facts or reviewed topology data, never device-name heuristics.
- Ethernet is a technology family; RoCE is a protocol/workload attribute. They are not mutually exclusive values.
- IB/NVLink must not appear merely because a device name contains a token.
- Bundle only records compatible in scope: same Fabric, fact layer, media/technology class and endpoint grouping.
- Bundle width may encode bounded record count only; it must not imply bandwidth, throughput, capacity or traffic.
- Bundle label shows exact count.
- Bundle selection highlights both endpoint groups; member expansion is paginated.
- Bipartite view displays exact left/right endpoint pairs; A/B storage order is not traffic direction.
- Crossings and bundle merge points are not graph nodes and do not create adjacency.
- If redundancy/failure-domain evidence is absent, multiple cables do not imply high availability.

### 3.3 Physical Cabling — Connection Matrix First

**Question:** Which physical port connects to which other port?

Default view: Connection Matrix.

Representations:
1. **Connection Matrix (default):** rows and columns are explicit endpoint classes, e.g. Server × Switch, Leaf × Spine, Rack × Leaf, or Port Pair. Cell encodes number of exact physical connection records; exception marker for incomplete/conflicting evidence. Click cell to inspect members.
2. **BioFabric:** each recorded endpoint device CI occupies one horizontal row. Each drawable physical Cable CI occupies one vertical column. Squares mark known terminations, and crossings do not add endpoints. Ports are examined in the exact cable inspector. Device ranks use deterministic degree-ordered BFS. Cable ranks use their endpoint rows. The complete scoped layout precedes viewport slicing. [Current consumption contract](../../contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#27-biofabric-设备行与线缆列topology-http-1150)
3. **Port Panel:** compact numbered view of known ports and their recorded connections. If exact physical port geometry is unknown, label as “numbered schematic”; never invent port count/layout from model name.
4. **Cable Inventory:** paginated exact records, including incomplete, conflict, stale and records excluded from matrix.

Matrix rules:
- Use a bipartite matrix for two endpoint classes; do not force a symmetric N×N adjacency matrix.
- No record (`·`) means no record in the selected data scope, not verified free/disconnected.
- Show included count, scope total and excluded count.
- Keep row/column headers fixed; scroll matrix body.
- Never shrink text to fit all ports.
- Default to one Pod or a bounded equipment group; users narrow scope before expanding port-level detail.
- Cell selection, BioFabric columns and inventory rows must share exact Cable IDs.
- Incomplete cable with one endpoint is shown as a one-ended record with a missing-end marker, not as a complete line.

### 3.4 Link Tracing — Metro Route + Tree/Table

**Question:** From this physical port, what can the evidence prove?

Physical trace:
- Start from a selected physical port/termination point.
- Route grammar: Port endpoint → Cable segment → Port endpoint.
- Continue through patch panels only when explicit, validated patch-through relations exist.
- Stop at a switch port. Do not traverse through a switch using ordinary adjacency.
- Missing endpoint shown as a breakpoint/question mark while retaining Cable ID.
- Multiple possible continuations require explicit candidate selection; never silently take the first.
- Route spacing is reading order, not physical distance or latency.
- Arrow direction is reading direction, not optical direction or traffic direction.
- Keep route height compact; below it show related branch tree and evidence table.
- Tree lists other independent connections from the start device; it does not imply next hop, backup route or failure impact.
- Evidence table lists endpoint references, media/length, source, recorded time, observation gaps, verification and freshness.

Logical trace:
- Only enable when a supported FIB/forwarding source exists with VRF, address family, direction and timestamp/window.
- If no valid source, return `UNSUPPORTED` with explicit missing evidence.
- Do not infer forwarding paths from BGP neighbors, LLDP, FDB or ARP alone.

### 3.5 Rack Visualization — Precision 2D + Optional 3D

2D is the engineering truth view:
- Front / Rear elevation.
- Exact U positions and occupied intervals.
- Rack height, occupied/free U calculated by interval union (no double counting).
- Device model, SN/ID, face, U height and physical dimensions where known.
- Components and ports only where registered.
- Rack device, server, switch, cabling, power and mapping sections.
- Cable highlights on both ends in current rack; remote endpoint links to other rack/device.
- Mapping section remains: identity, component, port, cable, peer and BOM/source mapping.
- PDU/power details only when actual PDU and PowerConnection data exist; otherwise show “not collected”/gap, no fake gauges.
- Dragging is a local draft only; snap to U, show collision/out-of-range, undo. Saving a draft never mutates actual placement. Actual placement changes must use CMDB controlled domain operation and permissions.

Optional 3D:
- A supplemental spatial visualization, not the default or authoritative editing surface.
- Use actual rack dimensions, device U placement, width/depth and mounting face when known.
- Device geometry may use manufacturer CAD/GLTF/GLB asset if its exact model/revision is verified; otherwise use neutral schematic boxes clearly labeled “schematic”.
- Front/rear orientation and depth must be represented consistently.
- Selecting a 3D device highlights the same asset in 2D and opens the same asset identity/360 details.
- 3D camera controls: orbit, pan, zoom, front/rear presets, reset view, isolate selected rack/device.
- 3D may show cable paths only when exact endpoints and physical routing/coordinates exist. Otherwise show endpoint association, not invented cable trajectories.
- No simulated airflow, liquid cooling, power heatmap or collision accuracy unless the corresponding engineering data and validated solver exist.
- 3D is feature-flagged and lazy-loaded. If WebGL is unavailable or performance is poor, fall back to 2D without losing functionality.
- 3D is P2 enhancement. It must not delay the five core topology workspaces or CMDB/Kickoff data contracts.

## 4. Shared interaction and visual behavior

- Use the Keel Global Design System; no module-specific token overrides.
- Four workspaces share the same search, scope, filter, evidence and object identity patterns, but not the same graph layout.
- One right-side evidence/object panel at a time; no nested detail drawers.
- Default panel closed; opens on selection; desktop width around 290px for compact evidence, larger shared asset drawer only when using the canonical asset detail.
- URL state preserves scope, view mode, selection, row/column, cable/port, query and evidence time.
- Refresh/back restores the same stable IDs and scope.
- Search Enter selects exact result; Escape closes panel; keyboard/list alternative exists for every graph action.
- Stale/permission/error state never silently empties the graph.
- A view states scope and count: visible/included/total/excluded.
- Exports preserve scope and filters; export is a representation, not new asset facts.

## 5. Graph anti-hairball contract

This is a mandatory rendering and query contract.

### Progressive disclosure order
1. Choose scope (Data Center / Pod / Rack / Fabric).
2. Choose semantic layer (location / network role / physical connection / trace).
3. Show grouped structure and summaries.
4. Select a group or matrix cell.
5. Expand bounded members.
6. Select exact port/cable to show evidence.

Never start with all assets × all ports × all connections.

### Initial budgets (engineering defaults; tune with measured hardware)
- Global overview: target <= 200 visible nodes and <= 500 visible edges.
- Local expanded graph: target <= 300 nodes and <= 1,000 edges.
- Member list/page: <= 200 records.
- Matrix: bounded row/column counts and server-side cell/member queries; no unbounded N×N port grid.
- BioFabric: read a bounded 2D viewport of the complete scoped layout. The API defaults to 40 device rows and 64 cable columns per request, with a hard cap of 160 on either axis. Exact terminations and exception groups use separate bound cursors.
- Bundle expansion: default <= 24 individual cable edges, then paginate.
These are view budgets, not data limits. All hidden members remain queryable.

### Backend must provide
- scope-aware subgraph query;
- group aggregates with included/excluded/total counts;
- stable member query reference;
- cursor pagination;
- snapshot/revision fingerprint;
- bounded depth and node/edge count;
- authorized endpoints only;
- explicit truncation/partial indicators;
- no frontend full-dataset download.

### Layout stability
- Deterministic grouping and ordering.
- Selection/highlight does not re-run arbitrary layout.
- Layout cache key includes scope, filter, data revision, algorithm version and expanded group set.
- Async layout results carry request sequence; stale results cannot overwrite a newer view.
- Layout never writes back to CMDB.

## 6. Evidence model

Every visual relation should be able to show:
- stable endpoint IDs;
- Cable/Connection ID;
- fact layer: planned / expected / observed / verified;
- source reference and source locator where available;
- observed_at and freshness;
- verification state;
- conflict/incomplete reason.

Completeness, verification and device health are separate dimensions. Do not infer “healthy” from complete record count.

## 7. Backend query/API contract

Extend the existing CMDB domain/query service rather than creating an unrelated topology asset database. Exact route prefix must align with the new greenfield API; suggested semantics:

### Subgraph
`GET /api/v1/topology/subgraph`
Inputs:
- `project_id`
- `root_id` or scope ID
- `view=hierarchy|fabric|physical`
- `fabric_id?`
- `depth=1|2` (bounded)
- `q?`
- `unplaced?`
- `cursor?`
- `limit<=200`
- `snapshot_id?`

Output:
- `snapshot_id`, `revision_fingerprint`
- authorized nodes/edges with stable IDs and typed relations
- group aggregates
- coverage/included/excluded/total
- cursor/limit
- `truncated` / `partial`

### Matrix
`GET /api/v1/topology/matrix`
Inputs:
- `root_id`
- `axes=server_switch|leaf_spine|rack_leaf|port_pair`
- `fabric_id?`
- filters, cursor, limit, snapshot
Output:
- stable row/column IDs
- cells with fact-layer/media/speed categories
- `member_query_ref`
- included/excluded/total counts
- coverage and cursor pagination

### Connection members
`GET /api/v1/topology/connections`
Inputs:
- `asset_id` or `port_id` or `member_query_ref`
- root/scope, q, unplaced, status=all|incomplete, cursor, limit<=200
Output:
- cable and exact authorized endpoints
- evidence, gaps, pagination and scope counts

### Trace
`POST /api/v1/topology/trace`
Input:
- project_id
- mode=physical|logical
- from_port_id
- to_port_id?
- candidate_cable_id?
- snapshot_id?
- for logical: VRF, address_family, direction, observation window/source

Output:
- segments, breakpoints, integrity, verification, coverage, reason, alternatives
- `UNSUPPORTED` or 422 if evidence/capability is unavailable; never fabricate a path.

### Rack detail
`GET /api/v1/topology/racks/{rack_id}/detail`
Output:
- rack physical profile
- placements and fact states
- device summaries
- component/port summaries on demand
- cable endpoint links
- power summary only if actual data exists
- 2D elevation data
- optional 3D geometry refs and coordinate frame

## 8. Authorization, freshness and pagination

- Project scope is intersected with server-authorized projects. Omitted project_id must not mean all projects.
- Cursor binds user/authorization revision/filter/snapshot; reject cross-scope cursor reuse.
- Unauthorized nodes/edges must not leak through aggregate counts or endpoint references.
- Suggested errors: 400 invalid input, 403 forbidden, 404 hidden/not found, 409 snapshot stale, 422 unsupported evidence/capability, 504 query timeout.
- Partial/truncated query results must never be labeled complete.
- Query cache key includes scope + authorization revision + view + filters + snapshot.
- On project switch, cancel old queries and clear stale selection.
- Load detail, matrix members and trace on demand; don't fetch all at page load.

## 9. Performance validation

Do not claim production scale based on a synthetic prototype. Measure:
- 100/300 nodes and 500/2,000 edges.
- 500/2,000.
- 1,000/5,000.
- 5,000/20,000.
- 10,000/50,000.
Record query time, response bytes, layout time, render time, peak memory, visible/total counts and interaction responsiveness.

Initial design targets from the source brief (not yet production SLO): default view <=200 nodes/500 edges; local response p95 <=1s; interactive first view <=2s; worker layout <=1.5s; pan median >=45fps on a specified test workstation. Confirm hardware/browser before accepting these as production targets. If a view exceeds budget, aggregate/page and retain previous canvas while loading.

## 10. Acceptance tests

1. Search a server by SN -> correct Pod -> Rack -> exact NIC port -> Cable -> physical trace.
2. Matrix cell member IDs equal exact underlying Cable IDs.
3. Bundle expansion returns all members across pagination; no cable disappears.
4. Incomplete Cable remains visible in Inventory and never becomes complete edge.
5. LLDP mismatch appears as evidence conflict, not replacement of physical cable.
6. A port with no cable record is “no record”, not “free”.
7. Physical trace stops at switch port without explicit patch-through.
8. Logical trace returns UNSUPPORTED without valid FIB evidence.
9. Stale source snapshot cannot be represented as current/verified.
10. Unauthorized endpoints are not leaked.
11. Layout changes do not mutate CMDB facts.
12. Rack U occupancy uses interval union; overlapping placements are not double-counted.
13. 3D selection maps to same stable Asset ID and 2D placement.
14. WebGL unavailable falls back to 2D.
15. Query truncation is visible and pagination can continue.

## 11. Implementation priority

P0:
- Topology data contract, source facts, evidence, stable IDs.
- Five workspace query semantics.
- Subgraph/matrix/connections/physical trace and rack detail APIs.
- Four core 2D workspaces plus 2D Rack View.
- Anti-hairball query/render budgets.

P1:
- 3D rack enhancement (feature-flagged, optional).
- Additional layout algorithms only if measurable task benefit.
- Logical trace only when FIB data source is implemented and validated.

Do not block Topology release on 3D or logical trace.


## 12. Source-document coverage and known input gap

This specification incorporates the supplied `topology.md` V3 as `07-reference-and-migration/source-topology-v3.md`. The supplied file references a separate `rack-visualization.md` for the later Gallery/Spatial/Dual rack design, but that separate file was not included in the current upload. Therefore this version preserves all rack constraints present in `topology.md` and adds the requested optional 3D enhancement; it does not claim to have incorporated details that only exist in the separate rack document. If that separate document is later supplied, reconcile it against this specification without changing the agreed 2D-as-truth / 3D-as-optional boundary.

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.


## 12. Three-stage topology lifecycle (mandatory)

Topology must not be designed as a single final-state graph. It is a staged engineering evidence product.

### Stage A — Planning Topology
Available after Kickoff's base import and three scenario preparation/review are complete.
Shows:
- planned assets and model expected composition;
- planned rack placements;
- planned ports/interfaces;
- planned physical cable/connection;
- Kickoff scenario release and provenance.
Purpose: review whether the design data is structurally complete enough to proceed.

### Stage B — Network Implementation Topology
After Fabric implementation enriches CMDB:
- discovered switch identities and models;
- actual switch interfaces/ports;
- actual NOS/version/capability;
- observed MAC/IP and interface state;
- LLDP and physical link observations;
- planned vs observed network-side facts.
Purpose: inspect what the network implementation has actually produced.

### Stage C — Installed/Provisioned Topology
After Provision connects to real servers and enriches CMDB:
- actual server/compute tray identities;
- actual CPU/GPU/NIC/HCA/DPU/storage components;
- observed PCIe/NVLink relationships when discoverable;
- OS/driver/firmware facts where relevant;
- actual host interface and link state.
Purpose: inspect the delivered hardware and host topology.

### View modes
- `Planning / Logical`: intended architecture and planned relationships.
- `Actual / Physical`: observed hardware and physical connectivity.
- `Evidence`: sources, timestamps, collector, verification state and missing evidence.
- `Stage overlay`: optional side-by-side or overlay comparison of planning and actual data.

Topology can highlight mismatches and expose evidence, but it does not become the future full Acceptance/Validation workflow. Formal discrepancy adjudication, approval, remediation tracking and sign-off belong to the later dedicated acceptance module.

A view must clearly label stage, source release/revision, observed time and fact state. Never silently combine planned and observed edges into one apparently verified graph.


## 13. Canonical API pagination and route semantics
All Topology collection/member endpoints use the shared cursor contract (`cursor`, `limit`, `next_cursor`, `has_more`). No `page`, `page_size` or deep `offset` parameters. BioFabric row and column parameters are viewport coordinates in one fixed layout. Topology frontend routes are project-scoped; API handlers must derive/validate tenant and project authorization server-side. A project-wide view across deployments must be an explicit scope selection, never an implicit missing deployment filter.
