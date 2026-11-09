# GPU CMDB — Implementation Roadmap

**Principle: implement the minimum model that answers real decisions, then add sources and projections incrementally.**

## P0 — Identity and reconciliation first
- CI identity registry and immutable `ci_id`.
- Existing Asset IDs retained as compatibility identifiers during initial migration.
- `external_ref` with provider, entity family, scope, generation and validity.
- Identity policies for Server, GPU, Interface, Switch and MIG.
- Field-level authority/freshness policy.
- Candidate observations and conflict outcomes.
- No graph DB, no telemetry storage, no generic EAV.

Acceptance:
- Input any GPU UUID → correct physical GPU CI → host asset/serial/model.
- Two hosts with DCGM `gpu_id=0` never collide.
- Host-engine restart does not change GPU CI.
- PCI BDF is host-scoped.
- MIG IDs resolve only with parent + entity family + generation.
- ambiguous identity does not auto-merge.

## P1 — Typed GPU domain and temporal graph
- GPU as a component CI under Host CI.
- GI/CI as dynamic resource CIs with generation.
- PCIe/NVLink/NVSwitch/HCA/IB relations.
- temporal relationships with valid and recorded times.
- append-only observations/change ledger and transactional outbox.
- historical as-of query.

Acceptance:
- Reconstruct a GPU's PCIe/NVLink/IB/network attachment at a past time.
- MIG reconfiguration preserves old resource hierarchy and allocation history.
- Out-of-order source events cannot roll back current canonical facts.

## P2 — Runtime federation and operational decision projections
- DCGM inventory discovery adapter (not metrics pipeline).
- Kubernetes Node/DRA/Device Plugin integration.
- optional Slurm/scheduler adapter when the deployment uses it.
- current and temporal allocation projection.
- baseline compliance and impact-analysis read projections.
- Topology consumes graph snapshots; Monitor remains telemetry owner.

Acceptance:
- GPU UUID lookup shows current host and current allocation if source connected.
- Historical job/tenant allocation is queryable for retained period.
- failure impact query traverses approved relation types.
- no CMDB write path mutates Kubernetes or scheduler allocation.

## P3 — Guarded lifecycle and operations handoff
- asset lifecycle state machine.
- independent availability/eligibility, health and baseline compliance dimensions.
- transition guards, approvals, maintenance windows, rollback/repair evidence.
- retirement readiness and erase certificate reference.
- Fleet/Monitor/Issues/Acceptance read projections.

Acceptance:
- asset cannot be retired while active allocation/dependency remains without authorized exception.
- quarantined/unhealthy state is source-attributed and does not silently become available.
- return-to-service requires required checks and evidence.

## Performance and storage gates
Benchmark with realistic cardinalities:
- 1k/10k/50k hosts and associated GPU/component/interface counts.
- 8-GPU, 72-GPU rack-scale and mixed storage/management nodes.
- 100k/1M/10M external refs and relationships as appropriate.
- 10k/100k/1M change/observation events.
Measure identity lookup, batch reconciliation, graph traversal, as-of queries, list/360 projections, lock waits, index size and refresh lag.

Use:
- batch staging/COPY for imports;
- typed indexed columns for hot fields;
- unique scoped external-ref constraints;
- range indexes for temporal relations;
- bounded recursive CTE;
- incremental projections;
- partition/archive append-only events only when measured volume justifies it.

Do not partition every table or add Redis/Kafka/Neo4j before measurement. Current platform already uses Kestra for execution; do not repurpose it as a data event bus.

## Implementation sequence
1. Freeze CI identity and external-ref contract.
2. Freeze field authority and observation semantics.
3. Implement P0 identity.
4. Implement GPU/MIG typed entities.
5. Implement temporal relationships and event ledger.
6. Add source adapters one at a time.
7. Add read projections/UI.
8. Add lifecycle guards.
