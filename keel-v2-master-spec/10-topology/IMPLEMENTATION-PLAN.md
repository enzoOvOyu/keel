# Topology Implementation Plan

## Phase T0 — Contract freeze
- Confirm Canonical CMDB IDs/relations and Kickoff release references.
- Freeze Subgraph/Matrix/Connections/Trace/Rack Detail DTOs.
- Confirm scope authorization, snapshot, cursor and partial semantics.
Exit: API schema and fixture cases approved.

## Phase T1 — Query backend
- Implement bounded scope-aware subgraph query.
- Implement Matrix query and member query references.
- Implement paginated Connection member query.
- Implement evidence-constrained physical trace.
- Logical trace returns unsupported until FIB provider exists.
- Implement Rack Detail projection.
Exit: API tests cover exact membership, missing endpoints, stale snapshots and permissions.

## Phase T2 — Four topology workspaces
- Global Cluster Map/Hybrid Graph.
- Network Fabric Flow/semantic bundles.
- Physical Connection Matrix/BioFabric/Port Panel/Inventory.
- Physical Link Trace Metro/Tree/Table.
Exit: all data-driven and stable URL state; no visual mutation.

## Phase T3 — Rack 2D
- Front/rear elevations.
- Exact U occupancy and interval union.
- Component/port/cable/power/mapping sections.
- Draft placement interaction does not write facts.
Exit: 2D engineering correctness.

## Phase T4 — Optional 3D Rack (P2)
- Feature flag and lazy load.
- Verified geometry asset or schematic fallback.
- Selection synchronization with 2D and Asset ID.
- WebGL fallback.
Exit: optional visualization does not block or degrade 2D.

## Phase T5 — Performance and field validation
- Test specified graph size tiers.
- Verify response bytes, query/render/layout, memory.
- Validate with real cable/endpoint samples.
- Record unsupported evidence sources.
Exit: measured results and approved SLO.
