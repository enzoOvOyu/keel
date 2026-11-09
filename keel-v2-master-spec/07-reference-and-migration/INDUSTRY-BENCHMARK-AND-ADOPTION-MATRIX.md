# Keel Industry Benchmark & Adoption Matrix

**Scope:** Extract proven design patterns from mature products without importing their entire product scope.

| Reference | Proven strength | Keel should adopt | Keel should not copy |
|---|---|---|---|
| NVIDIA DSX OS | Modular AI Factory portfolio across infrastructure, runtime, health and workload operations | One coherent platform with clear domain modules and incremental adoption | DSX's entire software portfolio or its full runtime/scheduler scope |
| NVIDIA Mission Control | Integrated AI Factory control plane and partner ecosystem | Unified project context, tested integrations and operational lifecycle | Assume Mission Control's internal architecture or license model is reusable |
| NVIDIA NICo | Day 0/1/2 bare-metal lifecycle, Redfish discovery, SKU validation, firmware/DPU and tenant lifecycle | Discovery-first Provision, hardware evidence, expected-vs-observed SKU validation | Full NICo microservice/control-plane stack unless an explicit integration case justifies it |
| NVIDIA RMS | Rack-level stateless hardware management API; asynchronous long-running hardware actions | Adapter pattern for rack inventory, power, firmware and switch operations | Reimplement rack hardware protocol orchestration if RMS supports the actual target hardware |
| NVIDIA Switch Config Manager | Network config automation and switch-specific management | Fabric adapter/capability evaluation and device-specific config handling | Force all networks/NOS into one universal config format |
| NVIDIA Topograph | Physical topology discovery and topology-aware consumers | Evaluate discovery adapter and topology evidence inputs | Replace Keel's five engineering views or its planned-vs-actual contract |
| Infrahub | Versioned schema, graph relationships, branches/proposals, checks and API | Model/revision governance, controlled change proposals and validation | Add a separate graph DB or a full branch/merge product without proven need |
| NetBox | Real-world DCIM/IPAM data model, interface-bound IPs, human-reviewed source of truth, simple scope | Rack/device/interface/cable/IP data semantics and simple canonical modeling | Copy all NetBox models or its entire network source-of-truth product |
| Nautobot + Golden Config | Jobs and Git-backed data/templates; intended config vs actual backup/compliance | Fabric's desired/rendered/applied comparison and configuration provenance | Build a second job engine or duplicate Kestra |
| Sunbird DCIM | Rack elevation, cable/port and power-chain visual UX | Rack and physical connection visualization quality | Build a separate DCIM/facilities product inside Keel |
| Kestra | Separated control plane/data plane, workers execute infrastructure tasks | Keep execution workers close to target devices; central control plane; task contracts | Use Kestra as CMDB event bus, source of truth or user-facing business workflow model |

## 1. Recommended adoption by Keel product

### CMDB
- NetBox: device/interface/IP/cable/rack object semantics.
- Infrahub: schema versioning, reviewable changes and validation patterns.
- NVIDIA NICo/RMS: actual hardware inventory source adapters.
- DCGM/Kubernetes: scoped identity and runtime references.
Keel retains its own GPU-aware CI identity, IRE, temporal relationships and source authority.

### Kickoff
- Infrahub: candidate → validation → proposal/review → publish concept.
- NetBox: intended IP/interface and physical connection modeling.
- Keel-specific differentiator: multi-source engineering import, identity resolution, expected model expansion and three-scenario preparation.
Do not create a generic low-code import designer.

### Topology
- NetBox/Sunbird: rack, port, cable and physical relationship semantics.
- NVIDIA Topograph: evaluate physical discovery/topology evidence.
- Keel-specific differentiator: three-stage planning/network implementation/installed views and project-wide provenance.
Do not copy a general network graph editor.

### Fabric
- NVIDIA Switch Config Manager/RMS: evaluate actual device operation adapters.
- Nautobot Golden Config: desired/rendered/applied/compliance pattern.
- Kestra: long-running rollout and auditable execution.
Keel owns interactive engineering design, capability discovery, ConfigBuild, ChangeSet and result interpretation.

### Provision
- NICo/RMS: evaluate Redfish discovery, SKU validation, firmware, rack and host operations.
- Kestra: long-running install workflows.
Keel owns the Provision business plan and continuous CMDB enrichment; actual hardware support is validated in the lab.

## 2. Adoption priority

1. **Adopt now:** S3-compatible storage (MinIO dev), Kestra execution foundation when phase begins, mature UI component libraries.
2. **Evaluate as adapters:** NICo, RMS, Switch Config Manager, Topograph; no commitment before HCL/API/license/security evaluation.
3. **Borrow design patterns:** NetBox, Infrahub, Nautobot Golden Config, Sunbird.
4. **Do not add:** another CMDB, another IPAM writer, another scheduler, another generic workflow engine, another graph database before scale evidence.
