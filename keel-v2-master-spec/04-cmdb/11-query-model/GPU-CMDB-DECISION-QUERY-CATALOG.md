# GPU CMDB — Decision Queries & Read Projections

## 1. Design from decisions

CMDB only promotes data into canonical/queryable fields when it changes an engineering or operational decision. Raw telemetry and unconsumed source payloads remain in their source systems/object storage.

## 2. Required questions

| Question | Required data | Owner / consumer | CMDB projection |
|---|---|---|---|
| Which physical server contains this GPU UUID? | GPU UUID→GPU CI→Host CI | CMDB identity | `gpu_identity_lookup` |
| What was the GPU's DCGM ID at a specific time? | scoped external_ref history | CMDB identity | `gpu_identity_history` |
| Which PCIe slot/path did it occupy? | host-scoped BDF + PCIe temporal graph | CMDB/Topology | `gpu_topology_as_of` |
| Who currently occupies this GPU/MIG resource? | scheduler/DRA allocation | Scheduler authoritative; CMDB consumer | `runtime_allocation_current` |
| Which Job/Tenant used it last Wednesday? | temporal runtime allocation + external workload refs | Scheduler/Kubernetes/Slurm | `runtime_allocation_history` |
| Which jobs/tenants may be affected by a GPU/NIC/leaf failure? | temporal graph + typed impact traversal | CMDB query + future Issues/Validation | `impact_analysis` |
| Was the deployed baseline compliant? | target profile + observed installed versions + acceptance result | Provision/Fabric/Validation | `baseline_compliance_summary` |
| Is the GPU safe to return to an available pool? | health/incident state, maintenance, baseline, scheduler release | Monitor/operations/scheduler | `eligibility_evidence` (decision reference, not CMDB scheduling command) |
| Should this asset be retired? | lifecycle, active dependencies/allocations, warranty/maintenance, erase evidence | CMDB lifecycle + future Acceptance/Operations | `retirement_readiness` |

A CMDB query may combine source-owned projections, but it must display the owner and freshness of each result. “CMDB can answer” means it can resolve and present the authoritative answer/reference, not that CMDB owns every source.

## 3. Initial read projections

Implement only projections with confirmed consumers:
1. `asset_search`: search by CI/Asset ID, SN, GPU UUID, MAC, IB GUID, scoped PCI BDF, hostname, external reference.
2. `asset_360`: identity, model, lifecycle, placement, hardware summary, interfaces, relationships, source summary.
3. `gpu_360`: physical GPU identity, host, model, slot/BDF, UUID aliases, NVLink/PCIe relations, MIG children and configuration generation.
4. `runtime_allocation_current`: current allocation and source freshness.
5. `relationship_as_of`: graph at valid-time and recorded-time.
6. `impact_analysis`: bounded, policy-controlled traversal.
7. `baseline_compliance_summary`: desired vs observed software/firmware baseline, with source and last observation.
8. `identity_conflicts`: candidate/ambiguous mappings requiring human resolution.

Do not build a universal GraphQL layer solely for fashion. Use versioned REST read endpoints first; GraphQL may be evaluated later if real consumers need flexible cross-domain query composition.

## 4. CMDB UI/UX

### Asset List
- Global search accepts any registered external identity.
- Show result type and scope (e.g. GPU UUID, Host-scoped PCI BDF, DCGM runtime alias).
- Filters: CI type, device role, model variant, lifecycle, tenant/project/deployment, fact state, identity status, source freshness.
- Server-side pagination and URL-persisted filters.

### Asset 360
Tabs:
1. Overview — canonical identity, type, role, lifecycle, placement.
2. Hardware — expected vs observed component tree.
3. Interfaces & Network — interface/port/MAC/IP and physical/logical relationships.
4. Identity & Aliases — all external identifiers with provider/scope/validity.
5. Facts & Provenance — current canonical values, source candidates, authority/freshness and resolution reason.
6. History — lifecycle, component/relationship and field changes with valid/recorded times.
7. Runtime Allocation — read-only current/historical resource claim, Pod/Job/Tenant references when connected.
8. Baseline — target vs observed versions and compliance references.

Tabs are conditional by CI type. A physical GPU page shows MIG children; a server page shows GPUs/NICs; a switch page shows ports/NOS. Do not display empty generic tabs.

### Identity conflict interaction
Do not create a new Data Quality Center. Provide a focused conflict list/filter and a contextual resolution panel:
- candidate CIs;
- conflicting identifier/value;
- source, observed time and authority;
- why auto-match was blocked;
- resolve as same CI / separate CI / reject candidate;
- audit reason and permission.
Bulk resolution only when rule is deterministic and same class.

### Relationship history
Show relation timeline and “as-of” time selector. Topology remains the visual graph canvas; CMDB presents structured relationship facts and evidence.

### No observability duplication
Do not show metric charts, high-frequency power/utilization or full Xid/ECC time series in CMDB. Show a concise current health/incident summary and link to Monitor when it exists.
