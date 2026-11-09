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
