# Industry Official Source Register

Checked 2026-11-05. These sources justify design-pattern borrowing and adapter evaluation; they do not imply automatic adoption.

## NVIDIA
- DSX OS product portfolio: https://www.nvidia.com/en-us/data-center/products/dsx/os/
- DSX documentation/component catalog: https://docs.nvidia.com/dsx
- Mission Control docs: https://docs.nvidia.com/nvidia-mission-control/
- NICo overview: https://docs.nvidia.com/infra-controller/documentation/overview/what-is-nico
- NICo Day 0/1/2 lifecycle: https://docs.nvidia.com/infra-controller/documentation/overview/day-0-day-1-day-2-lifecycle
- NICo architecture: https://docs.nvidia.com/infra-controller/documentation/architecture/overview-and-components
- Rack Management Service: https://docs.nvidia.com/rms/documentation/home/

Relevant design learnings:
- DSX OS is modular and designed for incremental adoption.
- NICo separates Day 0 discovery/validation, Day 1 configuration and Day 2 operations.
- RMS provides a rack-level API and models long-running hardware operations asynchronously.
- Topograph provides physical topology discovery for topology-aware consumers.
- Config Manager is a specialized network configuration capability.

## Infrahub
- Documentation: https://docs.infrahub.app/
- Schema: https://docs.infrahub.app/schema/overview
Learning: versioned schema, graph relationships, branches/proposals, validation and API. Do not clone its full product.

## NetBox
- Introduction/design philosophy: https://netbox.readthedocs.io/en/stable/introduction/
- DCIM/IPAM feature catalog: https://netbox.readthedocs.io/en/stable/
- IPAM: https://netbox.readthedocs.io/en/stable/features/ipam/
- Planning: https://netbox.readthedocs.io/en/stable/getting-started/planning/
Learning: model real infrastructure objects, bind IPs to interfaces, preserve intended state, keep scope simple and define one authority per data domain.

## Nautobot
- Git as a data source: https://docs.nautobot.com/projects/core/en/stable/user-guide/feature-guides/git-data-source/
- Golden Configuration: https://docs.nautobot.com/projects/golden-config/en/stable/
Learning: versioned data/templates and intended-vs-actual configuration/compliance. Do not build another execution engine.

## Kestra
- Architecture: https://kestra.io/docs/architecture
Learning: control-plane/data-plane separation and workers placed near infrastructure. Keel keeps business context and task contracts.

## Adoption caution
Before integrating any external project, verify current version, license, security posture, API support, hardware compatibility, deployment dependencies, multi-tenancy and operational ownership.
