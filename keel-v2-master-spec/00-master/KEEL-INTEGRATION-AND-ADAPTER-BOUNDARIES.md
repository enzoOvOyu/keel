# Keel Integration & Adapter Boundaries

**Goal:** Reuse mature infrastructure capabilities where they are proven, while keeping Keel's engineering context and product experience unified.

## 1. Three integration classes

### A. Adopt as an external platform
Use when the external product already provides a complete runtime or specialized control plane.
- Kestra: generic workflow execution runtime.
- Object storage: S3-compatible provider (MinIO in development).

Keel owns business intent, authorization, task contracts, context and result mapping. The external platform owns its native runtime.

### B. Integrate through an adapter
Use when an external system provides specialized device operations or discovery.
- NVIDIA NICo: evaluate Redfish discovery, SKU validation, host lifecycle, firmware/DPU workflows.
- NVIDIA Rack Management Service: evaluate rack/component inventory, power, firmware and switch-management operations.
- NVIDIA Switch Infrastructure Config Manager: evaluate switch configuration management and device adapters.
- NVIDIA Topograph: evaluate physical network topology discovery and scheduler-facing topology output.
- Redfish, DCGM/NVML, Kubernetes DRA, LLDP, vendor APIs: source adapters.

An adapter must expose a Keel-owned typed contract, map external identifiers to Keel CI IDs, preserve source/version/time/evidence, and never leak external primary keys into Keel domain identity.

### C. Learn the product pattern, do not integrate the product
Use when the reference is a design/model inspiration but overlaps Keel's product ownership.
- NetBox: DCIM/IPAM object model and human-reviewed intended-state discipline.
- Infrahub: schema versioning, change proposals, validation and provenance patterns.
- Nautobot Golden Config: intended vs actual configuration, compliance and backup patterns.
- Sunbird DCIM: rack, cable, power and capacity interaction patterns.

Do not embed a second full CMDB/DCIM/IPAM/automation product inside Keel.

## 2. Adapter contract

Every adapter declares:
- `adapter_key`
- `provider`
- `provider_version`
- `capability_set`
- `supported_ci_types`
- `supported_operations`
- `input_schema_version`
- `output_schema_version`
- `auth_mode`
- `network_requirements`
- `timeout/retry/idempotency behavior`
- `evidence_format`
- `health/status`

Every result includes:
- `tenant_id/project_id/deployment_id`
- Keel `ci_id` where resolved
- external provider reference
- source system and instance
- provider/adapter version
- observed/received timestamps
- source revision/sequence where available
- evidence reference and payload hash
- normalized outcome and unsupported/unknown state.

Adapters must distinguish:
- unsupported capability;
- not configured;
- source unavailable;
- permission denied;
- identity unresolved;
- observed empty;
- successful observation.

## 3. Capability discovery, not universal feature assumptions

For Fabric and Provision, capability support is discovered per device/model/firmware/NOS/adapter combination. Do not assume all NVIDIA or OEM systems support the same API, ZTP, firmware or config operations.

Feature UI is enabled only when the adapter/capability contract says it is supported. Unknown support is shown as Unknown/Needs Discovery, not as false or silently available.

## 4. No duplicate execution

- Kestra owns scheduling, workers, task execution and generic workflow runtime.
- Fabric owns network intent, config build, change control and network result interpretation.
- Provision owns hardware discovery, install planning, install business state and post-install evidence.
- NICo/RMS/Config Manager may perform specialized device operations if selected and validated.
- Keel adapters invoke them directly or via Kestra according to operation type; do not wrap every short read-only API call in a Kestra workflow.
- Long-running, auditable, retryable implementation actions may run through Kestra.
- Read-only inventory queries can use synchronous adapter calls or bounded async collection jobs as appropriate.

## 5. Adoption gates

Before adopting an external component:
1. Confirm license and commercial support.
2. Confirm API stability and version policy.
3. Confirm hardware/NOS compatibility.
4. Confirm deployment footprint and dependencies.
5. Confirm tenancy/security model.
6. Confirm source identity mapping.
7. Confirm whether it becomes authoritative for any field.
8. Confirm operational ownership and upgrade path.

Never adopt a component only because it appears in a reference architecture.
