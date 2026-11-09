# GPU CMDB — Field-level Data Authority Matrix

**Authority is assigned per field, not globally per source.**

| Domain / Field | Authoritative owner | Accepted observation sources | CMDB behavior |
|---|---|---|---|
| Planned asset existence | Kickoff/project engineering approval | Procurement/ERP | Preserve planned CI and source |
| Procurement/order/receipt | Procurement/ERP if integrated | Manual receiving record | Record lifecycle evidence |
| Physical asset identity | CMDB identity service after reconciliation | OEM serial, Redfish, factory inventory, manual | Resolve aliases; never use DCGM index |
| Model/variant/revision | Global/Tenant Model Catalog | Official OEM docs, Kickoff candidate after user confirmation | Versioned binding |
| Expected hardware composition | CMDB Model Revision | Official platform template | Generate expected children |
| Actual CPU/GPU/NIC/DPU/storage inventory | Hardware discovery/Provision adapter | Redfish, NVML/DCGM, OS inventory, vendor APIs | Store observed candidates and resolve |
| GPU UUID | NVIDIA GPU identity observation, mapped to physical GPU CI | DCGM/NVML | Durable external alias for GPU CI |
| DCGM numeric GPU ID | DCGM Host Engine runtime namespace | DCGM | Ephemeral alias scoped to engine generation |
| PCI BDF | Host-local PCI topology | OS/Redfish/DCGM | Scoped locator with observation time |
| MIG GI/CI hierarchy | NVIDIA driver/DCGM discovery | DCGM/NVML | Dynamic child resource CIs with parent/generation |
| Switch actual NOS/version/config | Fabric adapter/device | NVUE, DMS, vendor API, CLI collector | Observed/applied facts; Fabric owns intent |
| Physical cable plan | Kickoff reviewed engineering data | Cable test/LLDP as evidence | Planned and observed remain separate |
| Actual LLDP adjacency | Network device observation | LLDP collector | Evidence, not automatic cable overwrite |
| IP assignment | CMDB/platform IPAM Domain Service | Kickoff IP import, authorized Fabric workflow if later allowed | Single writer, interface-bound, revisioned |
| VLAN/VRF/BGP/QoS intent | Fabric | Approved source design as imported fact | Fabric owns intent; CMDB stores references/observed state |
| Runtime GPU allocation | Kubernetes/DRA/device plugin/Slurm/scheduler | Watch/API/event stream | Read-only current and temporal allocation projection |
| GPU health metrics | Monitor/TSDB | DCGM Exporter/Prometheus | No raw metric storage in CMDB |
| Xid/ECC incident event | Monitor/incident system | DCGM/NVML event source | Store incident reference/summary and relevant evidence, not metric series |
| BIOS/firmware/driver/OS installed state | Provision/discovery adapter | Redfish, OS/NVIDIA/NIC inventory | Store observed version facts |
| Target software baseline | Provision profile/catalog | Approved project configuration | CMDB stores versioned reference and compliance projection |
| Asset lifecycle | CMDB lifecycle service, with controlled source commands | Kickoff, Fabric, Provision, maintenance process | Guarded transition and audit |
| Health condition | Monitor/health provider | DCGM/Prometheus/vendor health | Store summary/reference only |
| Scheduling eligibility/quarantine | Scheduler/operations policy owner | Monitor/Validation/authorized action | CMDB reflects decision and source; does not control scheduler |

## 1. Authority and freshness are independent

For each field, define:
- authority rank/allowed writer;
- freshness TTL;
- auto-accept policy;
- manual lock behavior;
- conflict handling;
- explicit-clear policy.

A recent low-authority source does not overwrite a canonical value. A high-authority but stale observation is marked stale and may require refresh, not blindly accepted.

## 2. Human-maintained fields

Fields such as asset ownership, approved model binding, rack placement, lifecycle disposition and accepted engineering plan may be manually locked. Discovery updates create candidates/conflicts rather than overwrite.

## 3. Unknown, missing and clear

- Missing from payload: no assertion.
- Explicit unknown: source cannot determine.
- Source unavailable: collection failure.
- Explicit clear: authorized clear operation.
- Tombstone: source explicitly asserts deletion, subject to owner policy.

Never interpret absence or source silence as removal.

## V1 executable field groups

The OpenAPI ObservationItem field_path is a group key; value is validated against its named typed Schema. Metadata required for every batch: source_system, collector_id/version, project_id, observed_at, source_revision_id, source_sequence (nullable when unordered), payload_hash, schema_version and authority_policy_revision. Each item requires its own evidence_ref and observation time. Caller-provided source_system never grants authority: the authenticated adapter/actor must be registered for that source and scope.

| field_path | Typed value | Accepted producers | Canonical action / restrictions |
|---|---|---|---|
| identity.external_ref | CmdbIdentityKey | Fabric, Provision, Redfish, DCGM, NVML, authorized manual | IRE candidate; verified physical CIs never silently merge; DCGM/NVML GPU identity cannot overwrite project/model ownership |
| hardware.inventory | CmdbInventoryObservation | Provision, Redfish, DCGM, NVML, authorized manual | Physical component identity required; DCGM/NVML only GPU-family inventory, never unrelated CPU/DIMM ownership |
| gpu.mig_hierarchy | CmdbMIGHierarchyObservation | DCGM, NVML, authorized manual with captured source evidence | Same parent/family/epoch identity; complete new generation closes old hierarchy, partial collection never deletes missing children |
| topology.relationship | CmdbRelationObservation | Fabric, Provision, Redfish, DCGM, NVML, authorized manual | Producer limited to its collected relation types; Fabric network relations, Provision/Redfish host hardware, DCGM/NVML GPU interconnect. New candidate requires typed endpoint validation; never overwrites planning |
| network.adjacency | CmdbAdjacencyObservation | Fabric, LLDP, authorized manual evidence | Observed adjacency only; never synthesizes a cable or rewrites a planned connection |
| network.interface_state | CmdbInterfaceStateObservation | Fabric, Provision, Redfish, authorized manual | Only observed interface state/MAC; IRE checks identity conflict; no IPAM assignments |
| network.switch_software | CmdbSoftwareObservation | Fabric, authorized manual | NOS/device installed software; not target Blueprint or deployment success |
| software.installed | CmdbSoftwareObservation | Provision, Redfish, authorized manual | Actual installed versions with evidence; never target configuration or compatibility approval |
| runtime.allocation | CmdbAllocationObservation | Kubernetes, Slurm | Read-only external allocation assertion; no CMDB scheduling command |
| health.summary | CmdbHealthObservation | No current producer; reserved for later approved Monitor adapter | Reject current writes; no metric samples or invented healthy state |

Kickoff/procurement cannot use this observed-fact endpoint for planned existence or receipt; use their authorized planning/lifecycle domain commands. Manual is evidence-backed correction authority only; cannot fabricate scheduler/health assertions. A generic assets.update grant does not authorize every source/field combination.

Resolution order (versioned policy recorded with each receipt): validate producer/scope/schema → idempotency/hash → retain source assertion → check manual lock and field owner → reject stale source ordering as current winner → accept eligible observation or return candidate/conflict/historical. Same source revision/sequence with changed payload is a conflict. Compare ordering only within the same producer instance; opaque sequences (e.g. Kubernetes resourceVersion) are not compared lexically/numerically across sources. An unordered source uses observed_at plus source revision; equal time with conflicting values requires resolution, not last-writer-wins. Higher freshness does not trump authority.

V1 does not invent TTLs: persistent inventory facts have no automatic expiry unless an approved field policy specifies one; return observed/received times. Runtime source freshness is unavailable until an adapter's polling/retention policy is configured. Disconnect/NOT_OBSERVED/SOURCE_UNAVAILABLE never clears facts. EXPLICIT_CLEAR requires reason, authoritative writer and a clearable field; immutable identity keys are closed temporally by identity commands, not erased. `verified` requires a valid authorized verification record and evidence; self-declaring verified in JSON is insufficient. Locked/manual fields become candidates/conflicts until an authorized explicit resolution command.

Authority policy revision is an immutable service-owned policy record; policy changes create a new revision. Historical observations retain their original policy/result. Replay must return the original receipt even if a newer policy is active.

Discover the active immutable policy with `GET /api/v1/cmdb/authority-policy`; pass its revision in an observation batch. Supplying an obsolete revision returns POLICY_REVISION_MISMATCH/409 before writes (unless replaying a stored idempotency receipt). Historical policy reads accept revision_id. Cursor pins that policy revision; never combine rules from two policy versions.
