# Kickoff Provisioning Scenario — Installation Data Preparation & Consumer Contract

**Scope:** This is the Provisioning scenario inside Kickoff, not the future standalone Provision product or installation execution engine.

## 1. Purpose

Prepare a complete, versioned and low-interaction target installation configuration for future Provision/Auto Jobs consumers. Kickoff resolves which devices need which OS/image/driver/BIOS/firmware/boot settings, applies compatible templates by device group and exposes only exceptions.

Kickoff does not:
- execute PXE;
- install OS;
- flash BIOS/firmware;
- install GPU drivers;
- execute scripts;
- schedule or retry jobs;
- build the future Provision UI.

## 2. Inputs

Required:
- Project ID and device set.
- CMDB Asset IDs.
- Exact Model Variant/Revision.
- Hardware composition (expected and observed facts separately).
- Interface identities and network dependencies required by chosen boot method.
- Existing references to image/profile catalogs where available.

Optional/conditional:
- GPU driver and CUDA/toolkit target.
- NIC/HCA driver or OFED.
- DPU/DOCA profile.
- BIOS profile.
- BMC/GPU/NIC/DPU firmware baseline.
- Secure Boot/TPM policy.
- Local disk/RAID/NVMe boot policy.
- PXE network/IP reference.
- Post-install validation profile.

Do not require fields irrelevant to the device type or target OS.

## 3. Inheritance model

Resolve configuration in this order:

`Model/Platform Capability -> Compatibility Profile -> Project Provisioning Profile -> Device Group Binding -> Device Exception Override -> Resolved Target Config`

Each resolved value retains source:
- inherited from model/platform;
- inherited from compatibility matrix;
- inherited from project profile;
- overridden at group;
- overridden at device.

Overrides are field-level deltas, not copies of the full profile.

## 4. Compatibility and grouping

Group devices by the attributes that materially affect installation:
- exact model variant/revision;
- GPU platform and hardware composition;
- NIC/HCA/DPU types;
- BIOS/BMC/firmware constraints;
- target OS/architecture;
- boot mode and network dependencies.

A single group may contain dozens/hundreds of devices if compatibility is identical. Apply one profile to the group. Do not ask users to open each device.

Compatibility result:
- compatible: authoritative compatibility evidence exists;
- incompatible: known conflict;
- unknown: evidence missing;
- review_required: ambiguous/exception.
Only deterministic compatibility rules can mark a target ready. Agent may recommend but cannot certify compatibility.

## 5. Profile selection

User chooses an existing Provision-owned profile/image reference, or a project-level target profile if the future catalog is not yet available. Kickoff stores references and immutable versions/digests; it does not copy image binaries or create a duplicate image repository.

Target config includes, as applicable:
- OS family/version/architecture.
- Image catalog ID, version and immutable digest.
- GPU driver version.
- CUDA/toolkit.
- NIC/HCA driver/OFED.
- DPU/DOCA.
- BIOS profile.
- firmware baseline by component type.
- boot/PXE policy.
- install network reference.
- post-install validation profile.

## 6. Low-interaction UI

One scenario workspace with three areas:
1. **Target profile**: select profile/image and project defaults.
2. **Device groups**: auto-generated groups with device counts and compatibility status.
3. **Exceptions**: only devices/fields requiring action.

Workflow:
- select target profile;
- system resolves compatible groups;
- show group summary and inherited values;
- apply to all compatible groups;
- show only exception groups/devices;
- batch resolve safe exceptions;
- preview final resolved configuration;
- run readiness validation;
- publish Provision Input Release.

For a 64-node homogeneous H200 cluster, the user should select/apply one group profile, not edit 64 forms. If two nodes have different NIC/firmware, show only those two exceptions.

## 7. Conditional network dependency

Provisioning does not always depend on Network Release globally.

The boot profile declares dependencies:
- PXE over production network: requires relevant Network Release and IP/interface mapping.
- Separate management/PXE network: requires that specific network reference.
- Out-of-band or pre-provisioned boot method: may not require production Fabric Network Release.
- Unknown boot mode: needs review; do not assume.

Only the dependency actually used by the chosen installation profile blocks release.

## 8. Readiness gates

- every target device has valid asset/model binding;
- hardware facts required by selected compatibility profile exist;
- image reference exists, is available and digest-pinned;
- OS architecture matches hardware;
- driver/firmware/BIOS compatibility is supported or explicitly reviewed;
- boot network dependencies are satisfied;
- device overrides have a reason and are within permission;
- resolved target config is deterministic and revisioned.

Statuses:
- READY
- NEEDS_REVIEW
- BLOCKED
- UNKNOWN_COMPATIBILITY
- STALE
- PUBLISHED

## 9. Release contract for future Provision

`ProvisionInputRelease` contains:
- release_id
- project_id
- kickoff_publish_id
- cmdb_revision_id
- device_set_hash
- profile_catalog_revision
- compatibility_matrix_revision
- per-device resolved config reference
- group membership and override deltas
- network dependency release IDs
- validation summary
- schema version
- source provenance references
- published_at

Future Provision consumes this immutable release and executes installation. Auto Jobs executes tasks. Kickoff never claims installation succeeded.

## 10. Change impact

- Model/hardware change: recompute affected group compatibility and resolved config.
- NIC/HCA/DPU change: recompute driver/firmware and network boot dependency.
- IP/network release change: invalidate only profiles depending on that network.
- Image/profile revision change: invalidate affected devices/groups.
- Unrelated asset notes do not invalidate provisioning release.

## 11. Acceptance

1. 64 same-variant H200 servers resolve into one group and accept one profile application.
2. Two NIC variants split into a separate group or device exceptions.
3. Missing compatibility evidence is UNKNOWN, not silently compatible.
4. PXE profile requires its declared network release; non-PXE profile does not inherit a false dependency.
5. Image digest is immutable and version-pinned.
6. Device override stores only changed fields.
7. Publish contains all resolved per-device configuration references and source revisions.
8. No installation job is executed from Kickoff.

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.

## V1.1 executable CMDB fact mapping

`/cmdb/projects/{projectId}/provision-input` requires exact published kickoff_release_id, cmdb_revision_id and section; response is one discriminated cursor page. Old kickoff_publish_id means the same Release ID. Response cmdb_revision.revision_id equals the pinned input revision; source_snapshot_hash equals cmdb_revision.snapshot_hash. device_set_hash fixes the selected Asset CI set.

Sections: devices→CmdbAsset, model_revisions→CmdbModelRevision, expected_components→CmdbTopologyExpectedComponent, components→CmdbHardwareComponent, realizations→CmdbComponentRealization, slots→CmdbTopologySlot, interfaces→CmdbInterface, ports→CmdbPort, external_refs→CmdbExternalRef, observed_facts→CmdbEngineeringFact, observed_software_facts→CmdbObservedSoftwareFact. Same CI/interface/model/connection facts are shared with Topology/Fabric; expected components remain nonphysical expectations and actual components retain their own CI.

The Kickoff Provision Input Release separately supplies profile_catalog_revision, compatibility_matrix_revision, per-device resolved config references, group/override deltas, image digests and applicable network dependency release IDs. Their absence from CMDB fact pages is intentional ownership separation, not permission to fabricate them. No duplicate target configuration is stored in CMDB.

Provision discoveries append typed ObservationItems (identity, inventory, installed software and observed relationships) through CMDB authority resolution. The producer identity is authenticated, source/evidence/order/policy revision are mandatory; returned candidate/conflict/historical states are not success at canonical acceptance. No observations overwrite planned/expected, model binding, target profiles, verified/locked facts or IPAM. An installation execution success is not an automatic verified fact.
