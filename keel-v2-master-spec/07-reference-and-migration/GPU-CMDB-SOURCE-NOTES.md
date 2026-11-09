# GPU CMDB Source Notes — Official References

These references support the identity, MIG, runtime allocation and topology design. They are modeling inputs, not a requirement to copy external schemas verbatim.

## NVIDIA DCGM
- Entities and Groups: https://docs.nvidia.com/datacenter/dcgm/latest/learn/core-services/entities-and-groups.html
  - Entity identity is entity family + numeric ID.
  - DCGM runtime IDs are host-engine scoped; GPU UUID is the durable cross-system correlation value.
  - MIG GI/CI hierarchy must be re-read after MIG configuration changes.
  - NVLink ports have parent device/port structure.
- DCGM Exporter Metrics: https://docs.nvidia.com/datacenter/dcgm/latest/reference/dcgm-exporter-metrics.html
  - Exposes GPU UUID, PCI bus ID, model, MIG profile/instance labels, NVSwitch/NVLink entities and optional Kubernetes mapping.
  - Metrics belong in the monitoring pipeline; labels are useful correlation references.
- DCGM Structure Definitions: https://docs.nvidia.com/datacenter/dcgm/latest/dcgm-api/dcgm-api-structs.html
  - MIG hierarchy exposes entity, parent, GPU UUID, NVML index, GI and CI IDs/profile.

## NVIDIA MIG
- MIG Device Names: https://docs.nvidia.com/datacenter/tesla/mig-user-guide/mig-device-names.html
- MIG Device Nodes and Capabilities: https://docs.nvidia.com/datacenter/tesla/mig-user-guide/device-nodes-and-capabilities.html
  - MIG is a parent-child resource hierarchy; instance identifiers must be interpreted with parent GPU and entity type.
  - MIG UUIDs are resource identifiers, not physical GPU serial identity.

## Kubernetes
- Dynamic Resource Allocation: https://kubernetes.io/docs/concepts/resource-management/dynamic-resource-allocation/
- DRA API Objects: https://kubernetes.io/docs/concepts/resource-management/dynamic-resource-allocation/dra-api/
- Device Plugins: https://kubernetes.io/docs/concepts/extend-kubernetes/compute-storage-net/device-plugins/
  - DRA uses DeviceClass, ResourceClaim, ResourceClaimTemplate and ResourceSlice to request and allocate devices.
  - Kubernetes remains the authority for Kubernetes resource allocation; CMDB consumes references/events.

## NCCL
- NCCL User Guide: https://docs.nvidia.com/deeplearning/nccl/user-guide/docs/
- NCCL Environment Variables / Topology files: https://docs.nvidia.com/deeplearning/nccl/user-guide/docs/env.html
- GPU troubleshooting / topology detection: https://docs.nvidia.com/deeplearning/nccl/user-guide/docs/troubleshooting/gpu_troubleshooting.html
  - NCCL detects hardware/network topology and selects algorithms based on topology and architecture. Keel should record topology facts; do not hardcode a universal ring/leaf preference into CMDB.

## NetBox design reference
- Introduction / Design Philosophy: https://netbox.readthedocs.io/en/stable/introduction/
  - Useful ideas: model the real world, keep intended state distinct from operational state, and avoid overbuilding.
  - Keel extends this with GPU identity federation, dynamic resource hierarchy and temporal runtime relations; it should not clone NetBox wholesale.
