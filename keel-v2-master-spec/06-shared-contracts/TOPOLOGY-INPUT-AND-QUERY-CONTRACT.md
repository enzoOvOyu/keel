# CMDB / Kickoff / Topology / Fabric / Provision Shared Engineering Data Contracts

## 1. Ownership

- CMDB: asset identity, model catalog, component/slot/interface/port, rack placement, physical cable/connection facts.
- Kickoff: source files, extracted candidates, review decisions, scenario readiness, immutable releases.
- Topology: read-only visualization/query projections over CMDB/Kickoff releases; no second asset store.
- Fabric (future): network Blueprint/Intent/configuration; consumes Kickoff Network Input Release and CMDB facts.
- Provision (future): installation execution; consumes Kickoff Provision Input Release.
- Auto Jobs (future): task execution engine.

## 2. Kickoff → Topology

Topology Input Release references:
- kickoff_publish_id
- cmdb_revision_id
- asset_set_hash
- placement_revision_id
- connectivity_plan_revision_id
- source_snapshot_hash
- schema_version

Contains/references:
- stable asset IDs and model variants;
- Data Center/Region/Pod/Rack hierarchy;
- planned/observed RackPlacement;
- Hardware Components and slots;
- Interface/Port/TerminationPoint identities;
- physical Cable/Connection endpoint IDs;
- fact state and verification state;
- provenance/evidence references.

Topology may build projections but may not write visual groupings/edges back as facts.

## 3. Kickoff → Fabric

Use `06-shared-contracts/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md`.
Network scenario's main user action is IP plan import and interface mapping. Fabric workspace may start after accepted release; config compilation requires Fabric-owned Blueprint/Intent and capability validation.

## 4. Kickoff → Provision

Use `05-kickoff/03-scenarios/PROVISIONING-CONSUMPTION-SCENARIO.md`.
Kickoff publishes resolved target configuration references, not job execution.

## 5. Topology query semantics

- Subgraph, Matrix, Connections, Physical Trace and Rack Detail are separate query types.
- All outputs use stable IDs and explicit typed relations.
- All responses carry source snapshot/revision fingerprint and scope.
- Every aggregate has a member query reference and counts.
- Every query can return partial/truncated status.
- Logical Trace is unsupported without actual forwarding evidence.
- 3D geometry is optional display metadata, not a physical source of truth.


## 6. Three-stage topology input contract

Every Topology response must identify its lifecycle stage:
- `planning`: Kickoff release + CMDB planned/expected facts.
- `network_implementation`: adds Fabric observations and implementation revisions.
- `installed`: adds Provision hardware/software observations.

Every response includes:
- `stage`
- `project_id`, `deployment_id`
- `kickoff_release_id`
- `cmdb_revision_id`
- `fabric_revision_id` when applicable
- `provision_revision_id` when applicable
- `snapshot_hash`
- `generated_at`
- `fact_state` on each relevant node/edge
- evidence/provenance references

A stage can be requested before its producer exists. In that case the view remains unavailable/not-yet-populated; it must not fill missing actual data from planned data while labeling it actual.

## 7. Planned vs actual visual semantics

- Planning/Logical view renders planned/expected design facts.
- Actual/Physical view renders observed/verified facts only.
- Overlay view shows both as separate layers with different visual semantics.
- An observed edge must never visually overwrite a planned edge.
- Missing actual evidence is “not observed”, not “disconnected”.
- A mismatch is a discrepancy indicator with evidence links, not an automatic acceptance decision.
- Topology can expose filters for source stage, fact state, collection time and stale status.
- Future Acceptance/Validation consumes these facts to perform formal adjudication and sign-off.

## 8. Topology stage readiness
- Stage A is available when Kickoff Topology Input Release passes its gate.
- Stage B becomes available as Fabric publishes device/network observations and CMDB revisions.
- Stage C becomes available as Provision publishes actual host hardware/software observations and CMDB revisions.
- New CMDB/Fabric/Provision revisions produce new snapshots. Historical snapshots remain reproducible.

## 9. Snapshot consistency and stage selection
Every Topology query requires `project_id`, explicit `stage` (`planning`, `network_implementation`, `installed`) and either an explicit `snapshot_id` or `latest_accepted_snapshot=true` for initial page entry. A long-running trace/detail interaction pins the snapshot ID. The response includes Kickoff release, CMDB revision, Fabric revision and Provision revision as applicable. If a dependency changes, return `STALE_SNAPSHOT`/409 or a visibly stale response; never mix revisions silently.

## 10. V1.1 executable CMDB fact mapping (overrides earlier wire shorthand)

The CMDB fact input endpoint is `/cmdb/projects/{projectId}/topology-input` in the CMDB OpenAPI. It requires published kickoff_release_id, cmdb_revision_id and section; stage/snapshot aggregation remains the Topology API's job. Old kickoff_publish_id means the same Kickoff release_id, not another identity. Response cmdb_revision.revision_id is the requested CMDB revision; source_snapshot_hash equals its snapshot_hash. asset_set_hash fixes membership. Placement/connectivity versions are pinned members of that manifest, not separately chosen latest versions.

Section → canonical items:
- assets → CmdbAsset; hierarchy → CmdbRackHierarchyNode; model_revisions → CmdbModelRevision.
- expected_components → CmdbTopologyExpectedComponent (expectation_id, never a physical GPU CI); components → CmdbHardwareComponent; realizations → CmdbComponentRealization; slots → CmdbTopologySlot.
- interfaces → CmdbInterface; ports → CmdbPort; termination_points → CmdbTopologyTerminationPoint.
- placements → CmdbPlacement; cables → CmdbCable; connections → CmdbConnection; relationships → CmdbRelationship.
- external_refs → CmdbExternalRef; observed_facts → CmdbEngineeringFact.

Each response is a discriminated section page (items/next_cursor/has_more). Same identities and values are used by Fabric/Provision; endpoint_a_id/endpoint_b_id reference typed TerminationPoints and cannot be rewritten as interface-only IDs. Per-fact provenance/verification and valid+recorded times remain present. UI layout/coordinates cannot change these facts. Pagination never silently truncates a component graph.

Topology's own stage-aware query contract (§5–9) remains distinct: planning versus observed overlays, stage readiness, aggregate-member queries and trace evidence are produced by Topology. An absent stage is unavailable; do not add fabricated actual facts to make the CMDB input look complete.

## 11. Topology v1.2 network scopes and aggregate member summaries

The executable authority is `contracts/openapi/topology.yaml`. Existing Q1/Q3 paths remain unchanged; no second asset/relationship store or writer is introduced.

`TopologyNetworkScope` carries `plane_type`, `classification_basis`, `support`, nullable canonical `fabric_id`, independent `technology` / `protocol` / `purpose`, `source_refs` and `missing_fields`. Plane types cover Ethernet, InfiniBand, NVLink, OOB, in-band management, storage, project-defined and unknown contexts. Interface purpose and actual connection technology are classified separately. Explicit stored OOB roles may produce a **partial role context**, never a fabricated Fabric CI or proof of logical reachability. No classification uses hostname/model-name heuristics. Multi-purpose connections without explicit plane membership remain separate per-Connection sets, selectable as unresolved scope. Multiple interface purposes alone do not establish an invalid Cable or a conflict verdict.

Q1 `group_by=device` returns individual server and switch CIs. Q1 `group_by=role` can return `parent_ci_id` (actual rack CI), canonical `CmdbAsset` `member_preview` summaries and `members_has_more`. Each group preview is at most 16 assets; response groups plus previews share a fair 200-object budget. Exact aggregate counts never come from preview length. A larger group expands through the existing `group_id` and cursor contract. Full selected-asset provenance is fetched at the same Revision. Presentation groups have no fabricated CI identity.

The default Network Overview renders the role skeleton, actual rack/server markers and exact compatible connection bundles. Device Connections is a local drilldown over those same facts. Matrix/Connections/Trace contracts remain separate. Counts near bundle anchors mean Connection records, not bandwidth; member selectors retain all Cable/Relationship identities and their original undirected A/B semantics. Roles in one plane do not determine their roles in another: a business Leaf connected through its management port is a managed endpoint in OOB context.

NVLink consumes the existing fixed-revision CMDB engineering `components` and `relationships` pages, preserving GPU/NVSwitch CI identity and `nvlink_connected_to` relationship IDs; it never substitutes Ethernet Cable adjacency or invents a Domain. IB endpoint detail retains captured component names and port GUIDs. Logical and operational layers require their own registered facts; no VLAN/VRF/VNI/FIB or health is inferred from physical Cable records. Missing producer sources remain unavailable for later lifecycle stages, not fabricated from Planning.

All scopes, member cursors, labels and previews are authorized against the project and pinned Revision. Query caches include projection contract version as well as authorization/project/filter/snapshot context. Scope changes clear bound cursors and selections. Layout, member ordering, anchors and routing are pure presentation operations and cannot write CMDB facts.
