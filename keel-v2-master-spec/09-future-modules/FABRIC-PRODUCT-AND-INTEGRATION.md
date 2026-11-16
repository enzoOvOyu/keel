# Fabric — Interactive Network Engineering & Implementation Workbench

**Approved product design baseline｜Implementation after Topology and Kestra integration foundation**

## 1. Product positioning

Fabric is an interactive network engineering implementation platform. It is not a one-click configuration push flow, not a fixed preconfigured wizard and not a generic SSH executor.

It helps network engineers iteratively:
- understand the actual project inputs;
- design or adjust network architecture;
- inspect device capabilities and constraints;
- create and revise network intent;
- generate device-specific configuration candidates;
- compare, validate and correct;
- plan safe implementation batches;
- execute through Kestra-backed task integration;
- observe actual device state and enrich CMDB.

Core loop:

`Input Snapshot → Explore/Design → Configure Intent → Compile Preview → Inspect/Diff → Validate → Approve → Execute Batch → Observe → Adjust`

This loop is iterative. Users can return to design/configuration after inspection or implementation evidence. The system must preserve revisions and evidence.

## 2. Data ownership and inputs

Fabric consumes:
- CMDB stable asset/device/model/component/interface/port/physical connection facts.
- Kickoff Topology Input Release.
- Kickoff Network Input Release (IP assignments and interface bindings).
- Source-backed network planning facts already present in the engineering documents.
- Device capability and observed inventory collected during Fabric onboarding.

Fabric owns:
- Fabric Workspace.
- Blueprint and revisions.
- Plane/Tier/role/group design.
- Network intent and profiles.
- ConfigBuild and device-specific artifacts.
- Validation runs.
- ChangeSets and approvals.
- Rollout plans and deployment business state.
- Network assurance snapshots.

Fabric does not own asset identity, canonical physical cable records, generic execution engine or raw telemetry store.

## 3. Input readiness vs implementation readiness

A valid Kickoff Network Input Release allows Fabric Workspace creation and engineering work to begin. It does not imply that all network configuration is complete.

States:
- `READY`: core asset/interface/IP/connectivity inputs accepted.
- `NEEDS_INPUT`: workspace can be opened; a known input gap must be resolved in the owning module or Fabric.
- `BLOCKED`: conflicting identity, invalid endpoint or unsafe address conflict prevents the relevant operation.
- `STALE`: source revision changed.

Blueprint design can proceed while some intent values are incomplete. Config compilation and deployment have their own capability/profile/validation gates.

## 4. Interactive engineering workspace

### 4.1 Workspace shell
- Project / Deployment / Fabric context.
- Source snapshot and revision indicators.
- Architecture canvas or structured topology view.
- Device/Plane/Tier navigator.
- Right-side inspector for selected object.
- Findings/validation panel.
- Revision and change history.
- Contextual actions, not a single global “Push All” button.

### 4.2 Blueprint design
Support flexible project architectures:
- Spine-Leaf, two-tier, three-tier and project-specific variants.
- Multi-Plane and custom Plane/Tier counts.
- Device roles/groups and failure domains.
- Rack/Pod/Plane/Tier mapping.
- Underlay/Overlay separation.
- Network purpose and technology separation.
- Redundancy and link constraints.

The system may offer templates as starting points, but users must be able to inspect and modify the design. Do not force every project into a single NVIDIA reference architecture.

Physical topology is imported from CMDB/Kickoff. Fabric edits logical intent and explicit Fabric-owned mappings; it does not redraw known physical cabling as a new fact.

### 4.3 Device capability discovery
Before exposing configuration options, Fabric should collect/consume:
- device model and variant;
- NOS and version;
- hardware/port capability;
- interface breakout capability;
- supported protocol/features;
- firmware and relevant package versions where available.

Capabilities can be unknown until the real device is onboarded. Do not freeze a universal compatibility matrix in the initial schema. Store capability observations with source, collector version and timestamp. Feature availability is evaluated against observed device/NOS capability and selected adapter.

### 4.4 Configuration authoring
Configuration domains are capability-gated:
- management/system;
- interface/breakout;
- IP/VRF/VLAN;
- BGP/BFD/routing;
- EVPN/VXLAN;
- QoS/RoCE/PFC/ECN;
- Adaptive Routing;
- host network settings when Fabric owns the relevant network profile;
- DMS/NVUE/DOCA adapter-specific settings where applicable.

The UI should not expose every possible parameter for every device. Show relevant configuration surfaces for the selected device/role/NOS/capability. Unknown support is clearly marked, not assumed.

### 4.5 Compile preview and inspect
- Compile selected intent/profile into device-specific candidate config.
- Show semantic summary first.
- Show structured diff against previous generated/applied config.
- Raw NVUE/YAML/CLI details are expandable advanced evidence.
- Identify unsupported fields, missing inputs and warnings.
- Allow edit → compile → inspect iteration.
- Generated config is immutable and tied to Blueprint, profile, device capability and source revisions.

### 4.6 Validation and change control
Validation layers:
1. Source snapshot integrity.
2. Device/NOS capability.
3. Physical topology/LLDP evidence.
4. Logical addressing/routing.
5. QoS/RoCE policy where used.
6. Impact and redundancy safety.
7. Execution/rollback capability.

Statuses: PASS / WARNING / BLOCKED / UNSUPPORTED / NOT_RUN / STALE.

ChangeSet records target scope, intent/config revisions, validation evidence, risk, approval and rollout strategy. High-risk changes require approval separation. Changes after approval invalidate prior approval.

### 4.7 Implementation and rollout
Fabric is an interactive implementation workbench:
- choose a subset of devices/ports/planes;
- preview impact;
- run prechecks;
- create a ChangeSet;
- select canary/serial/progressive wave when appropriate;
- invoke Kestra task;
- observe execution and device state;
- pause/continue/adjust only when task supports it;
- update CMDB observations through controlled API.

Do not require a universal “one click push” path. Some tasks are manual-assisted or vendor-specific; the product must represent that accurately.

## 5. ZTP and onboarding

ZTP is one onboarding capability, not the whole Fabric product.
- planned devices from CMDB;
- discovery and identity matching;
- management connectivity;
- bootstrap profile/artifact;
- vendor/NOS-specific ZTP adapter;
- registration and initial verification.

Do not assume DHCP Option 239 or a single ZTP mechanism for all vendors/NOS versions. Capability and workflow are adapter-specific.

## 6. CMDB enrichment contract

Fabric writes observed facts through CMDB APIs:
- actual switch identity and serial;
- actual NOS/version;
- discovered interfaces/ports and capabilities;
- actual MAC/IP assignment observations;
- actual operational/admin states;
- applied configuration reference/hash;
- LLDP observations and timestamp;
- firmware/software versions where collected.

CMDB retains planned/expected values. Fabric does not overwrite them. Each observation includes `source_system=fabric`, collector/adapter version, observed_at, source revision and evidence reference.

Fabric keeps its own Blueprint/Intent/ConfigBuild/ChangeSet/Deployment objects; CMDB stores asset facts and observations.

## 7. Kestra execution integration

Keel invokes Kestra through the shared adapter. Fabric defines task contracts and business result mapping. It does not implement a scheduler, worker, SSH executor or Flow runtime.

Each task declares supported target types, capability requirements, input/output schema, dry-run/cancel/retry/rollback support and version.

A Kestra execution success is not automatically Network Ready. Fabric runs post-execution checks and updates CMDB observations.

## 8. Network Assurance
Compare:
- Desired: Fabric Blueprint/Intent.
- Rendered: ConfigBuild.
- Applied: device configuration observation.
- Operational: live device state/telemetry.

Statuses: COMPLIANT / DRIFTED / UNKNOWN / NOT_SUPPORTED.

Drift creates an actionable finding and optional proposed ChangeSet; never silently modifies device config.

## 9. UX principle
Fabric must feel like a professional engineering workbench, not a form wizard:
- persistent context and source revisions;
- structured topology/architecture workspace;
- object inspector;
- contextual config editor;
- semantic diff;
- findings and evidence;
- iterative revision history;
- selected-scope execution.

The UI inherits Keel Global Design System and reuses shared components. Specialized topology canvas uses the chosen graph library. No bespoke graph engine.

## 10. Future Fabric scope
The existing detailed Fabric requirements remain in scope: multi-plane, ZTP, NVUE, DMS, host networking, QoS/RoCE, BGP/BFD, EVPN/VXLAN, config compilation, validation, ChangeSet, approval, rollout and assurance. Their availability is conditional on actual device/NOS capability and project requirements, not a universal mandatory configuration checklist.


## 11. 用户确认的设备交付进度与开工基线 — 2026-11-16

项目内目标设备由Fabric成功发现并确定关联原稳定CI后，用户可见主进度为“网络实施中”；完成该目标实际实施及必要核查后为“网络实施完成”。无实施记录时显示“规划中”。无歧义结果自动关联/回写，不再要求全量人工确认；实际冲突按对象处理。

这不是CMDB资产生命周期或fact_state的升级：planned/expected/observed/verified可分别存在，运行中/维护/退役仍有自己的业务含义；Flow成功不等于设备完成，更不等于项目Acceptance。

唯一共享状态规则及CMDB读侧投影归属：仓库根目录 `contracts/governance/API-CONTRACT-GOVERNANCE.md` §14.6；原输入消费契约 `contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md` §11记录实际运行时缺口及最小落地动作。该节与本设计§3/§6/§7共同指导首个开发闭环，不表示当前Fabric/Network Implementation已实现，不提前创建无消费者API。
