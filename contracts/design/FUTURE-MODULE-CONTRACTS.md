# Future Product Contracts — Approved Roadmap Boundaries

These contracts preserve the responsibility boundaries for products that follow the current foundation/CMDB/Kickoff/Topology delivery. They do not mean the products are undecided or permanently route-only.

## 1. Approved next products after Topology

### Kestra-based Auto Jobs foundation
- Adopt Kestra as the execution platform.
- Keel implements integration adapters, task catalog/contracts, RBAC mapping, invocation and result mapping.
- Do not build a custom scheduler, worker, SSH executor, generic Flow runtime or competing execution engine.

### Fabric
- Already has a detailed approved design in `09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md` and preserved technical requirements in `FABRIC-DETAILED-REQUIREMENTS-REFERENCE.md`.
- Begins implementation after Topology and Kestra execution integration foundation.
- It is an interactive network engineering workbench, not a fixed wizard or one-click push.

### Provision
- Approved next product direction; full real-hardware implementation is discovery-driven.
- Kickoff's Provision Input Release is its upstream contract.
- Actual BMC, hardware, OS, firmware, driver and boot support is confirmed against the real lab/hardware environment.
- Do not freeze unsupported compatibility matrices before hardware is available.

## 2. Later products

Validation, Fleet, Monitor, Issues and Flows are separate future products. Their responsibility boundaries are listed below; they are not part of the current foundation/CMDB/Kickoff/Topology implementation.

| Module | Future responsibility | Authoritative inputs | Must not own |
|---|---|---|---|
| Validation / Acceptance | Formal cross-stage comparison, discrepancy adjudication, approval, remediation tracking and sign-off | Kickoff planned releases, CMDB facts, Topology evidence, Fabric/Provision results | Asset identity or source facts |
| Fleet | Device fleet inventory and operational drilldown | CMDB asset IDs/components/interfaces; Monitor status | Duplicate asset catalog |
| Monitor | Metrics, telemetry, alerting, collection policies | asset_id/component_id/interface_id labels | CMDB inventory |
| Issues | Fault/request tickets linked to project/deployment/asset/release/job/alert | Stable cross-module references | Asset identity and execution engine |
| Flows | Business workflow UX/templates where needed | Typed service/task references and project context | Kestra runtime or duplicate execution engine |

## 3. Shared integration envelope

All future cross-module requests/events carry as applicable:
- tenant_id
- project_id
- deployment_id
- asset_id / component_id / interface_id
- schema_version
- source_revision_id / release_id
- request_id / event_id

Use stable IDs, not device names. Consumers must handle stale revisions and idempotent event delivery.
