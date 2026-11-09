# GPU CMDB — Temporal Relationship Graph & Event Ledger

## 1. Decision

Use PostgreSQL as the initial authoritative store:
- strongly typed CI/domain tables;
- first-class temporal relationship table;
- append-only fact observation/change ledger;
- Transactional Outbox for reliable integration;
- bounded recursive CTE and read projections.

Do not introduce Neo4j or a separate graph database in V1. Do not turn the entire CMDB into pure Event Sourcing. Current canonical state is stored in relational tables/projections; immutable events and observations preserve how it changed.

## 2. First-class CI relationships

Logical schema:

`ci_relationship(relationship_id, tenant_id, project_id, deployment_id, from_ci_id, to_ci_id, relation_type, direction, attributes, fact_state, verification_state, source_system, source_ref, confidence, valid_from, valid_to, recorded_from, recorded_to, revision_id)`

Core fields used for filtering/traversal must be typed columns. `attributes JSONB` is only for sparse relation-specific metadata; do not hide endpoint, relation type, validity, source or state inside JSON.

Relationship categories:
- containment: Rack→Server, Rack Scale→Tray, Server→GPU.
- installation: Slot→Component.
- physical connectivity: Port→Cable→Port, Interface→Port, GPU↔NVSwitch, HCA→IB Port.
- topology: PCIe parent/child, NUMA affinity, NVLink domain membership, IB subnet/fabric membership.
- power: PDU→Outlet→PSU.
- logical network: Interface→Network/VRF/VLAN references.
- dependency: CI depends on CI/service/profile.
- runtime allocation: physical GPU/MIG resource→external ResourceClaim/Pod/Job/Tenant reference.

Do not assume every relationship is symmetric. Keep direction and endpoint roles.

## 3. Bitemporal semantics

Every important relation and fact observation should carry:
- `valid_from`, `valid_to`: when it was true in the real environment.
- `recorded_from`, `recorded_to`: when Keel believed this version.

Queries must support:
- current reality as known now;
- reality valid at a historical time, using latest knowledge;
- what Keel knew at a historical time;
- historical graph at a given valid-time and recorded-time pair.

For example, if an allocation was valid 14:00–15:00 but received at 16:00, the system can answer both “who had the GPU at 14:30?” and “what did Keel know at 14:30?”

Use PostgreSQL `tstzrange`/range indexes and exclusion constraints where they enforce non-overlap (e.g. one active component per exclusive slot). Do not apply blanket non-overlap constraints to relationships that legitimately allow multiple peers/links.

## 4. Event and observation model

Keep three distinct records:

### Fact Observation
A source's candidate assertion about a field or relation:
- observation_id
- ci_id / relationship_id
- field_path
- value / value_state
- source_system / source_instance
- source_sequence / source_revision
- occurred_at / observed_at / received_at
- schema_version
- payload_hash
- evidence_ref
- authority policy result
- reconciliation status

### CI Change Event
A committed canonical domain change:
- event_id
- aggregate_ci_id
- aggregate_revision
- event_type
- changed_fields
- before/after references or compact diff
- actor/source
- occurred_at / recorded_at
- correlation_id

### Transactional Outbox
Reliable publication of committed events to downstream consumers. Consumer processing is idempotent by event_id and aggregate revision.

Do not duplicate every DCGM metric sample as a CMDB event. High-frequency telemetry remains in Monitor/TSDB. Inventory changes, identity changes, topology changes, baseline changes and lifecycle transitions are appropriate CMDB facts/events.

## 5. Event ingestion and ordering

Adapters should support:
- source instance identity;
- source sequence/version (e.g. Kubernetes resourceVersion where applicable);
- idempotency key;
- payload hash;
- occurred/observed/received timestamps;
- checkpoint/cursor;
- replay/retry;
- explicit tombstone only when source semantics confirm deletion.

Out-of-order events must not overwrite newer authoritative state. A stale event may be stored as history but cannot become the current projection.

Source silence or a failed collection is not a delete event. Use a freshness/coverage state.

## 6. Runtime allocation projection

CMDB must answer current/historical ownership questions without owning scheduling writes.

Create a read-only integration projection:
`runtime_allocation(allocation_id, resource_ci_id, external_resource_ref, workload_ref, tenant_ref, cluster_ref, source_system, source_object_uid, valid_from, valid_to, observed_at, received_at, source_sequence, state)`

- Kubernetes DRA / device plugin / scheduler is authoritative for allocation.
- Slurm or another scheduler can be another provider.
- CMDB consumes watch/events/API snapshots and builds current + temporal projections.
- CMDB never allocates, reserves, releases or mutates scheduler claims.
- Runtime projection retention is configurable and tied to troubleshooting/acceptance requirements; it is not a metrics time-series store.
- Pod/Job/Claim are external references unless a separate product explicitly requires them as managed CIs.

## 7. Graph query rules

- Every traversal declares allowed relation types and direction.
- Every traversal has depth, node and time bounds.
- Failure impact traverses dependency/containment/connectivity relations according to a policy; it must not traverse every edge indiscriminately.
- GPU topology queries distinguish PCIe, NVLink, NVSwitch, NIC/HCA, IB/RoCE and network tiers.
- Link weights store observed/declared bandwidth, lane count, technology, latency when available and provenance; do not hardcode a universal NVLink > PCIe > IB cost ranking.
- NCCL/scheduler optimization consumes topology projections and computes workload-specific placement; CMDB records topology facts, not algorithm decisions.

## 8. Materialized views and scaling

Initial read path:
- indexed relational queries for simple lookups;
- recursive CTE for bounded relationship traversal;
- incremental/current projections for expensive multi-hop questions;
- materialized views only when refresh cost and freshness requirements are measured.

Do not rebuild all projections after every single field update. Use changed CI/relation IDs and revision-aware incremental refresh.

A graph database is a later option only if benchmarks show PostgreSQL cannot meet defined query latency/scale after indexing, query design and projection optimization.

## 9. Integrity and acceptance

1. Historical query reconstructs the network attachment of a GPU at a past timestamp.
2. Runtime allocation query returns current owner and source freshness.
3. Out-of-order event cannot roll back current state.
4. Duplicate source event is idempotent.
5. Relation closure preserves history.
6. MIG reconfiguration creates a new temporal subgraph.
7. Failure impact follows approved edge types only.
8. Graph view never infers an unrecorded physical cable.
9. A topology query can be replayed against a named snapshot/revision.

## 10. V1.1 revision query boundary

Current aggregate_revision and immutable CMDB revision_id are distinct. Capture/read APIs and DB §12 define the immutable manifest/member-version transaction. A late observation may update recorded knowledge and future snapshots, but it cannot rewrite a captured revision. Bitemporal queries use explicit valid_at/known_at; current authorization applies even to historical facts. Each consumer section cursor pins the same manifest, scope and Release throughout traversal; invalid binding fails instead of re-reading current rows.
