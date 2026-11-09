# Fabric Detailed Requirements — Preserved Source Baseline

**Important precedence note:** This document preserves the detailed Fabric technical requirements and capability catalogue from the previously approved Fabric design baseline. It is retained to avoid losing specific requirements such as Multi-Plane, ZTP, DMS Prepare/Configure, NVUE, Host Networking, RoCE/QoS, BGP/BFD, EVPN/VXLAN, ConfigBuild, ChangeSet, rollout and assurance.

The product interaction model is governed by the newer `FABRIC-PRODUCT-AND-INTEGRATION.md`: Fabric is an interactive engineering workbench with iterative design, inspection, adjustment and staged implementation. Any older wording that implies a fixed wizard, mandatory universal parameter checklist or one-click deployment is superseded by that interactive-workbench decision.

This file is a detailed capability reference, not a command to implement every capability for every project. Feature availability depends on actual device model, NOS, adapter and deployment requirements.

---

# Fabric — Network Infrastructure Provisioning & Configuration Orchestration

**Design source:** User-provided `Keel Fabric Provisioning & Configuration Orchestration` Design Brief v1.0  
**Status:** Approved product design baseline; implementation starts after Topology acceptance.

## 1. Product positioning

Fabric is a network infrastructure automation provisioning and configuration delivery platform for NVIDIA Spectrum-X / RoCE data centers and other supported network environments.

Its purpose is to transform upstream engineering inputs into network intent, compile device-specific configurations, validate, approve, deploy through the Keel Kestra Adapter backed by Kestra, and verify actual operational state.

Lifecycle:

`Kickoff Input -> Fabric Blueprint/Intent -> Device Onboarding/ZTP -> Configuration Compilation -> Validation & Change Control -> Kestra-backed Deployment -> Network Assurance -> Network Ready`

Fabric is not:
- a switch inventory CRUD system;
- an SSH command runner;
- a DHCP/ZTP-only screen;
- an NVUE YAML editor;
- a second Auto Jobs scheduler;
- a single Doublecheck/validation page.

Fabric is an intent-based network delivery product. Its core objects are Fabric, Plane, Blueprint, Intent/Profile, ConfigBuild, ChangeSet, RolloutPlan and Assurance Snapshot.

## 2. Critical ownership boundary: Kickoff vs Fabric

### 2.1 The agreed operating principle

Kickoff should require minimal user interaction. For the network preparation scenario, the primary manual supplement is the IP planning file and its device/interface mapping, provided the base asset and physical connectivity data are already present.

This does **not** mean the entire Fabric input consists only of IP addresses. It means Kickoff should not force users to manually configure every Fabric protocol and policy parameter.

### 2.2 Kickoff owns/publishes

- Stable CMDB asset IDs and model references.
- Device identity and roles already established by engineering data.
- Rack/placement and Plane/Tier facts when supplied by project engineering.
- Physical interface/port inventory and breakout relationships.
- Reviewed physical connectivity plan.
- Interface identity facts, including MAC where known.
- IP assignments and their interface bindings from the imported IP plan.
- Network bootstrap facts explicitly present in source documents (for example ASN, peer information, VLAN/VRF/VNI/QoS values if the engineering plan already specifies them).
- Source evidence, provenance, revision and release references.

Kickoff does not require the user to fill BGP, EVPN, VXLAN, QoS, PFC, ECN, Adaptive Routing or NVUE parameters merely to complete IP assignment.

### 2.3 Fabric owns/configures

- Fabric object and architecture.
- Blueprint revisions.
- Plane topology and network roles where not already fixed by upstream engineering data.
- Spine/Leaf/Tier role mapping and device grouping.
- Underlay/Overlay intent.
- Routing and protocol policy.
- BGP/BFD/EVPN/VXLAN/VRF/VNI intent.
- QoS/RoCE/PFC/ECN/Adaptive Routing policy.
- Switch/Host/Multiplane configuration profiles.
- Device capability and NOS adapter selection.
- ZTP profiles and onboarding policy.
- Config compilation and device artifacts.
- Validation, ChangeSet, approval and rollout orchestration.
- Network assurance and Network Ready evidence.

If Kickoff supplies any of these values as reviewed source facts, Fabric imports them as source-backed inputs. Fabric must not ask the user to re-enter them. Fabric may normalize them into its Blueprint/Intent model with traceable source references.

### 2.4 No duplicated source of truth

| Data | Authority | Fabric behavior |
|---|---|---|
| Asset ID / SN / Model | CMDB | Reference |
| Hardware components | CMDB | Reference |
| Physical interfaces / ports | CMDB | Reference |
| Physical cable/connection plan | CMDB/Kickoff release | Import immutable revision |
| MAC | CMDB Interface identity / discovery | Reference |
| IP assignment | CMDB/platform IPAM Domain Service (single writer, ADR-KEEL-V2-002) | Consume immutable Network Input Release; no second writable IPAM store |
| Network bootstrap facts | Kickoff release if sourced/planned there | Import and preserve provenance |
| Fabric Blueprint / Intent | Fabric | Own and version |
| VLAN/VRF/BGP/QoS operational intent | Fabric, unless an explicit upstream reviewed design is imported | Own normalized intent |
| ZTP/Config/Change/Deployment/Assurance | Fabric + Kestra Adapter + Monitor adapters | Own orchestration state; delegate execution/telemetry |

Important: IPAM ownership is resolved by ADR-KEEL-V2-002: CMDB/platform data domain owns the single writable IPAM Domain Service. Kickoff Fabric scenario is the import/write UI; Fabric consumes the immutable Network Input Release. This decision supersedes the conditional alternatives in the original source brief. Do not create a second writable IP allocation store.

## 3. Fabric start condition after Kickoff

After Kickoff publishes a valid network bootstrap release, Fabric can create/initialize a Fabric Workspace and begin Blueprint work.

This is the key distinction:

- **Fabric workspace can start** once core upstream data is available.
- **Configuration compilation/deployment can start** only after the relevant Blueprint intent, device capability, profiles and validation requirements are satisfied.

Do not block Fabric workspace creation merely because BGP/QoS/EVPN parameters have not yet been configured in Fabric.

### 3.1 Input Snapshot

Retain the user brief's snapshot concept:

```ts
interface FabricInputSnapshot {
  id: string;
  projectId: string;
  kickoffPublishId: string;
  cmdbRevisionId: string;
  connectivityPlanRevisionId: string;
  networkPlanRevisionId: string;
  deviceSetHash: string;
  sourceSnapshotHash: string;
  publishedAt: string;
  freshnessState: "READY" | "NEEDS_INPUT" | "BLOCKED" | "STALE";
}
```

Interpretation:
- `networkPlanRevisionId` is the Kickoff-published **Network Input/Bootstrap Plan**: IP assignment/interface mapping plus any explicit network planning facts already provided.
- It is not a fully compiled Fabric Blueprint and does not imply all Fabric Intent fields are complete.
- `READY` means the upstream data required to create a useful Fabric workspace is accepted.
- `NEEDS_INPUT` means Fabric can open the workspace but has missing upstream facts that need to be supplied in the appropriate owner module.
- `BLOCKED` means identity, topology, addressing or revision contradictions prevent safe use.
- `STALE` means one or more source revisions changed after the snapshot.

The snapshot is immutable. A new Kickoff release creates a new input snapshot; it must not silently mutate an existing Blueprint or generated configuration.

### 3.2 Minimum Kickoff-to-Fabric payload

Required core:
- project_id
- kickoff_publish_id
- cmdb_revision_id
- connectivity_plan_revision_id
- device_set_hash
- devices[] with stable asset_id, device type, model variant/revision, role facts when known
- interfaces/ports[] with stable endpoint IDs, names, MAC when known, capability references
- physical connections[] with endpoint IDs, cable/media/speed facts and planned/observed/verified state
- rack/placement references when relevant
- network_plan_revision_id with IP assignments and network/interface binding
- provenance references and schema version

Optional source-backed network facts:
- ASN
- BGP peer/neighbor candidates
- VLAN / VRF / VNI references or values
- MTU
- QoS/RoCE parameters
- network domain/plane/tier facts
- routing policy references

Missing optional values are not replaced by defaults. Fabric Blueprint/Profile determines what is required for the selected architecture and device capabilities.

## 4. Fabric lifecycle and IA

The source design defines eight capabilities. They may be grouped into a compact workspace rather than eight separate top-level navigation items.

1. Fabric Overview
2. Fabric Blueprint
3. Device Onboarding
4. Configuration Studio
5. Validation & Change Control
6. Deployment Center
7. Network Assurance
8. Platform Settings

Suggested project routes:
- `/projects/:projectId/fabric/overview`
- `/projects/:projectId/fabric/blueprint`
- `/projects/:projectId/fabric/onboarding`
- `/projects/:projectId/fabric/configuration`
- `/projects/:projectId/fabric/validation`
- `/projects/:projectId/fabric/deployments`
- `/projects/:projectId/fabric/assurance`
- `/projects/:projectId/fabric/settings`

These routes remain temporary placeholders during Foundation/CMDB/Kickoff/Topology. Fabric implementation begins after Topology acceptance.

## 5. Fabric Overview

A delivery workbench, not a generic KPI dashboard.

Header:
- Project and Fabric name.
- Architecture type.
- Plane count.
- Blueprint revision.
- Kickoff input snapshot.
- CMDB/connectivity/network input revisions.
- Freshness state.

Lifecycle counts remain separate:
- Planned Devices
- Discovered Devices
- Onboarded
- ZTP Ready
- Config Generated
- Validation Passed
- Deployed
- Verified
- Drifted

Provide next-action/blocker list. Do not combine different lifecycle states into one success percentage.

Topology views:
- Physical View
- Logical View
- Multi-plane View
- Plane/Tier/role filters
- node/edge detail inspector
- status overlays

Use the shared Keel Global Design System. The specialized topology canvas may use React Flow/XYFlow in the future Fabric module.

## 6. Fabric Blueprint

Blueprint is the network architecture and intent workspace.

Must support:
- Spine-Leaf.
- Two-tier and three-tier designs.
- Multi-Plane.
- Project-defined Plane and Tier counts (not hardcoded to two or four).
- Device roles and groups.
- Rack/Plane/Tier grouping.
- Switch-host connections.
- Underlay/Overlay.
- Redundancy/failure domains.
- Device capability constraints.

Physical topology comes from CMDB/Kickoff snapshot; do not ask users to redraw known P2P connections.

Blueprint edits must not overwrite Kickoff/CMDB source facts. Changes to upstream facts require a new source release. Fabric-owned intent is versioned in Blueprint revisions.

Inspector fields:
- Fabric: architecture, plane count, global policy refs.
- Plane: ID, role, address/ASN scope, routing policy refs.
- Device Group: role, model variants, profile, capability.
- Interface: physical endpoint ref, breakout, IP assignment ref, VLAN/VRF/QoS intent refs, LLDP observation.

Plane count and Tier count are data-driven. A Plane is a domain object, not merely a UI tab.

## 7. Device Onboarding and ZTP

ZTP is Day-0 bootstrap, not production Fabric Ready.

Capabilities:
- planned devices from CMDB;
- discovered devices;
- identity matching;
- ZTP Profile;
- DHCP/management network;
- bootstrap artifact and URL;
- initialization script/version;
- NOS image/version where supported;
- device registration;
- execution reference to the Keel Kestra Adapter;
- failure evidence and retry.

Device identity matching must use stable identifiers and explicit confidence/confirmation; never auto-bind based only on fuzzy hostname.

Device-level timeline:
Power On -> DHCP Discovery -> Management IP -> Bootstrap URL -> Script Download -> Bootstrap Execute -> Identity Match -> Registration -> Initial Verification -> ZTP Complete.

Cumulus/NVIDIA ZTP behavior is version/adapter-specific. DHCP Option 239 and bootstrap conventions must not be assumed for every NOS/vendor.

## 8. Configuration Studio

Profiles:
- Fabric Baseline
- Switch Role Profile
- Host Network Profile
- Hardware Multiplane Profile
- QoS/RoCE Policy
- Routing Policy
- Interface Policy

Each Profile has version, applicability, device/NOS constraints, parameter schema, dependencies, validation rules and publication state.

Configuration domains:
### Switch
- system/management
- interface and breakout
- IP/MAC references
- RoCE lossless
- QoS/traffic pools
- PFC/ECN
- Adaptive Routing
- BGP/neighbor/peer group
- route distribution
- BFD
- WECMP
- BGP DC PIC
- BGP-LLDP redistribution
- EVPN
- VXLAN/NVE
- VRF/VNI/RD

Only show parameters supported by the selected device and NOS capability.

### Host
- DOCA
- Spectrum-X NCCL Net Plugin
- NIC firmware
- NIC port split
- port rename
- eSwitch
- PF/VF
- VF representor
- X-Plane
- GDR
- PFC/ECN
- Adaptive Routing
- SPCX-CC
- IPG

Host configuration is separate from switch NVUE model.

### Hardware Multiplane
Support prepare/configure phases and task evidence through DMS adapter where applicable:
- Plan Prepare
- Review Plan
- Install Prepare
- Reboot requirement
- Prepare verification
- Plan Configure
- Review Plan
- Install Configure
- Reboot requirement
- Configure verification

DMS/NVUE/DOCA support must be capability- and version-gated. Never assume all products or NOS versions support all functions.

### Configuration Compiler
Inputs:
- Blueprint Revision
- Kickoff Input Snapshot
- CMDB revision
- Device Capability revision
- Profile revisions
- NOS/NVUE versions

Outputs:
- per-device Config Artifact
- semantic summary
- unsupported/missing fields
- config diff
- dependencies
- expected validation checks
- immutable content hash/reference

Never use one identical rendered config for all devices without role/capability rendering.

Preview defaults to semantic diff; raw NVUE YAML/commands are advanced expandable details, not the main editor.

## 9. Validation & Change Control

Validation layers:
1. Input/revision integrity.
2. Device capability/NOS support.
3. Physical topology and LLDP.
4. Logical network: IP, BGP/BFD, routing, ECMP, EVPN/VXLAN, VRF/VNI.
5. QoS/RoCE: PFC, ECN, traffic class, lossless policy.
6. Operational health.
7. Change safety: impacted devices/links/planes, redundancy, order, concurrency, rollback support.

Statuses:
- PASS
- WARNING
- BLOCKED
- UNSUPPORTED
- STALE
- NOT_RUN

UNSUPPORTED and NOT_RUN must never appear as PASS.

ChangeSet contains purpose, input versions, target devices, config build, validation run, risk, rollout strategy, maintenance window, approval and expected verification conditions.

Creator/approver separation for high-risk changes. Any config change after approval invalidates the approval and requires revalidation.

Diff views:
- Network Intent Diff
- Rendered Config Diff
- Applied Config Diff

Each difference traces to source field, profile revision, target device and ChangeSet.

## 10. Deployment Center

Kestra is the execution runtime, accessed only through the Keel Kestra Adapter. Fabric:
- discovers/selects existing Flow and revision;
- binds target devices and config artifacts;
- validates input schema/capability tags;
- defines rollout grouping and dependencies;
- submits invocation;
- tracks execution refs, status, logs and outputs;
- maps execution result to Fabric delivery state.

No second Flow editor, scheduler, worker, SSH executor or generic retry engine.

Rollout strategies:
- Canary
- Progressive Wave
- Serial
- Parallel

Wave planning must account for Plane, Tier, redundancy domain and dependency. Do not concurrently change all devices in a critical redundancy pair/domain. Retry/pause/cancel/rollback buttons are enabled only if the selected Kestra Flow contract and task support them.

Task binding records provider, namespace, flow ID/revision, input schema version, target kinds, capability tags, dry-run/rollback support, retry and concurrency policy references, output schema.

## 11. Network Assurance

Compare four distinct states:
- Desired: Blueprint/Intent target.
- Rendered: compiled artifact.
- Applied: device configuration after deployment.
- Operational: actual device runtime state.

Assurance checks may include:
- switch interfaces, LLDP, BGP/BFD, routing, ECMP/WECMP, EVPN/VXLAN, QoS/RoCE, Adaptive Routing;
- host NIC, DOCA, PF/VF, X-Plane, GDR, PFC/ECN, counters;
- drift and compliance.

Statuses:
- COMPLIANT
- DRIFTED
- UNKNOWN
- NOT_SUPPORTED

Read telemetry from Monitor/device adapters; do not create a second telemetry store or alerting system. Drift produces a proposed repair ChangeSet; never silently auto-modify a device.

Network Ready evidence includes input revisions, device set, Blueprint revision, ConfigBuild, execution refs, verification results and unresolved issues.

IP connectivity tests, IB Perftest and NCCL belong to later NetworkTest/NCCL acceptance, not switch configuration deployment.

## 12. Version and state model

Separate state machines:

- Input: READY / NEEDS_INPUT / BLOCKED / STALE
- ZTP: DISCOVERED / MATCH_PENDING / QUEUED / RUNNING / SUCCESS / FAILED
- ConfigBuild: NOT_BUILT / BUILDING / BUILT / INVALID / STALE
- Validation: PASS / WARNING / BLOCKED / UNSUPPORTED / NOT_RUN / STALE
- ChangeSet: DRAFT / IN_REVIEW / APPROVED / REJECTED / STALE
- Deployment: QUEUED / RUNNING / PAUSED / PARTIAL / SUCCESS / FAILED / CANCELLED
- Assurance: COMPLIANT / DRIFTED / UNKNOWN / NOT_SUPPORTED

Job SUCCESS is not config correctness. Apply SUCCESS is not Operational SUCCESS. Historical PASS is not current revision PASS.

Any source revision change marks only dependent Blueprint/Build/Validation/ChangeSet artifacts STALE. Do not overwrite prior immutable artifacts.

## 13. Integration providers

### Kickoff Provider (read-only)
Reads published Kickoff release, Network Input Plan, connectivity plan, CMDB revision, device identity, interface/connection and provenance.

### CMDB Provider (read-only for Fabric)
Reads assets, interfaces, physical connections, rack, model and capability facts.

### Automation Provider
Reads task catalog, Flow revision, input schema, capability tags, execution status, logs and outputs. Submits invocation. It does not become a second scheduler.

### Device Adapters
NVUE, NVIDIA ZTP, DMS, Host NIC/DOCA adapters. Capability is determined by model + NOS + version + feature support.

### Observability Provider
Reads Monitor telemetry, health and events; does not duplicate monitoring.

## 14. Permissions

Use platform Admin/RBAC and project scope. Suggested permissions:
- `fabric.read`
- `fabric.blueprint.read/write`
- `fabric.onboarding.read/manage`
- `fabric.config.read/build`
- `fabric.validation.run`
- `fabric.changes.create/approve`
- `fabric.deploy`
- `fabric.assurance.read`
- `fabric.settings.manage`

Viewer is read-only. Network Engineer manages Blueprint/Profiles and validation. Delivery Engineer performs authorized onboarding/deployment. Delivery Lead approves. Admin manages platform-wide adapters/settings. Enforce server-side.

## 15. Future UI/UX direction

Fabric UI must inherit `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`. Its specialized workspace may use:
- React Flow/XYFlow for topology canvas;
- TanStack Table for device/config/validation lists;
- resizable panels for canvas + inspector + findings;
- semantic config diff with expandable raw NVUE;
- timelines for ZTP and deployment;
- evidence drawer for provenance;
- Plane/Tier filters and cross-plane comparison.

Do not implement Fabric during the Foundation/CMDB/Kickoff/Topology phases. After Topology acceptance, implement the full Fabric product using this document; the route placeholder is temporary only until that phase.

## 16. Source brief preservation

This document consolidates the user-provided Fabric Design Brief v1.0. Detailed original requirements retained:
- 7 lifecycle phases.
- 8 capability groups.
- Multi-Plane Blueprint.
- ZTP and onboarding.
- Switch/Host/Multiplane configuration domains.
- DMS Prepare/Configure.
- Validation and Change Control.
- Kestra Adapter integration.
- Four-state Assurance.
- versioned immutable artifacts.
- provider contracts and permission boundaries.

Where the original brief used `NetworkPlan` from Kickoff, this document defines it as the Kickoff-published Network Input/Bootstrap Plan (IP/interface binding plus any source-backed network facts), not a fully completed Fabric Intent. Fabric Blueprint remains Fabric-owned.

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.
