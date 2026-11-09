# Kickoff → Fabric Network Input Contract

**Purpose:** Freeze the agreed low-interaction handoff. This contract is shared by Kickoff V2 now and the future Fabric module later.

## 1. The key decision

Kickoff network preparation is primarily an IP planning import and interface binding task after base asset/physical connectivity data is ready.

It is not a full Fabric configuration designer.

Fabric can begin work once Kickoff publishes the minimum accepted network input package. This enables Fabric workspace/Blueprint preparation; it does not mean the network is already compiled, deployed or operationally ready.

## 2. Required input from Kickoff

### Required core
- `project_id`
- `kickoff_publish_id`
- `cmdb_revision_id`
- `connectivity_plan_revision_id`
- `network_plan_revision_id`
- `device_set_hash`
- `schema_version`
- stable device IDs
- device type/model variant and known role facts
- interface/port stable IDs and names
- MAC when known (nullable if not yet discovered)
- physical connection endpoints and connection fact state
- IP assignments with interface binding, when required by selected network scope
- provenance/evidence references

### IP plan import minimum columns

Required logical information:
- device identity key: Asset ID, SN, or project-unique device name;
- interface identity key: Interface ID or interface name/port reference;
- IP address;
- prefix length or CIDR;
- network identifier/name or an explicit mapping to the project's network domain.

Optional columns:
- MAC (matching evidence, not authoritative overwrite);
- gateway;
- VLAN/VRF reference;
- hostname;
- DNS;
- MTU;
- role/plane/tier;
- ASN/BGP peer or other network design facts, only when already present in source engineering plans.

Do not require every optional column for every network. Requirements are conditional on the selected Fabric architecture/profile.

## 3. MAC and IP semantics

- MAC is interface identity/observed fact, not a mandatory manual planning field for every row.
- If MAC is known from BOM/device discovery, Kickoff matches and validates it.
- If MAC is absent because hardware is not onsite, allow IP assignment to a Planned Interface.
- IP is assigned to an Interface/Planned Interface within a Network/address domain, never directly to the root Server Asset.
- IP uniqueness is checked within the applicable VRF/address domain, with explicit modeling for legal shared/anycast cases.
- Duplicate/invalid IP is a deterministic blocking error.
- Device-name fuzzy matching may suggest candidates but must not silently bind ambiguous devices.

## 4. Fabric-owned intent

Fabric owns the actual Blueprint and operational network intent:
- Fabric architecture and Plane/Tier composition (unless explicitly fixed as reviewed upstream facts).
- Spine/Leaf role mapping and device groups.
- Underlay/Overlay.
- BGP/BFD, route policies, ECMP/WECMP.
- EVPN/VXLAN, VLAN/VRF/VNI intent.
- QoS/RoCE, PFC/ECN, Adaptive Routing.
- Switch/Host/Multiplane Profiles.
- NOS/NVUE/DMS/DOCA capability selection.
- Config compilation and deployment.

If upstream source documents already contain ASN, BGP neighbor, VLAN, VRF, VNI, QoS or role information, Kickoff publishes those as source-backed engineering inputs. Fabric imports them; users must not re-enter them. If absent, Fabric fills them in its own Blueprint/Intent flow.

## 5. Snapshot and readiness

Fabric Input Snapshot fields:
- `id`
- `project_id`
- `kickoff_publish_id`
- `cmdb_revision_id`
- `connectivity_plan_revision_id`
- `network_plan_revision_id`
- `device_set_hash`
- `source_snapshot_hash`
- `published_at`
- `freshness_state`

Input state:
- `READY`: core device/connectivity/address inputs accepted; Fabric workspace can start.
- `NEEDS_INPUT`: workspace may start, but a required upstream fact is missing; missing data must be resolved in its owning module or a Fabric-owned intent field.
- `BLOCKED`: contradictory identity, invalid physical endpoints, unresolved blocking IP conflict, or incompatible source revisions.
- `STALE`: a referenced upstream revision changed after snapshot creation.

Fabric workspace creation must not be blocked merely because Fabric-owned BGP/QoS/EVPN intent has not yet been authored. ConfigBuild/deployment must be blocked until relevant Blueprint/Intent and device capability checks pass.

## 6. Data flow

`CMDB base facts + reviewed physical connectivity + IP plan import -> Kickoff validation -> Kickoff Network Input Release -> Fabric Input Snapshot -> Fabric Blueprint/Intent -> ConfigBuild -> Validation/ChangeSet -> Auto Jobs -> Network Assurance`

## 7. Version and stale behavior

- Kickoff release is immutable.
- Fabric Input Snapshot references exact release/revision IDs and hashes.
- New IP/connection/asset release creates a new input snapshot; it never mutates an old Blueprint or ConfigBuild.
- Fabric calculates impact and marks only dependent artifacts STALE.
- A successful Kickoff publish means data is available to Fabric; it does not mean Fabric configuration is complete.
- A successful Auto Job does not mean Network Assurance passed.

## 8. Acceptance scenarios

1. Base asset and physical connections are ready; user imports IP plan; Kickoff matches interfaces and publishes; Fabric workspace can be created.
2. MAC is absent for planned server NIC; IP may bind Planned Interface; Fabric can start with identity caveat; later discovered MAC binds to the planned interface.
3. IP conflict exists; Kickoff blocks Network Input Release and shows grouped conflict resolution.
4. ASN/BGP/QoS are absent; Kickoff does not force user to fill them; Fabric Blueprint remains editable and ConfigBuild stays blocked until its own required intent is complete.
5. ASN/BGP/VLAN/VRF are already in approved source documents; Kickoff carries them with provenance; Fabric imports them without duplicate manual entry.
6. IP plan changes after Fabric Blueprint exists; new input snapshot is created; dependent build/validation becomes STALE, old versions remain immutable.
