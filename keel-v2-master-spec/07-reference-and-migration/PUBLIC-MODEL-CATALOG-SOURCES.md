# Public Model Catalog Source Register

These sources support initial Global Catalog templates. Only explicitly documented fields may be imported. Exact OEM server BOMs require OEM-specific official documentation.

| Scope | Official source | What may be imported | What must not be inferred |
|---|---|---|---|
| H200 SXM / H200 NVL | https://resources.nvidia.com/en-us-gpu-resources/hpc-datasheet-sc23 | GPU form factor, memory, bandwidth, TDP range, interconnect and supported system families | Exact server BOM, motherboard, NIC count, slot mapping |
| H200 product family | https://www.nvidia.com/en-in/data-center/h200/ | Product-level SXM/NVL differences and official product options | Exact third-party OEM server configuration |
| GB200 Rack Scale | https://docs.nvidia.com/dgx/dgxgb200-user-guide/hardware.html | Rack composition, compute tray, NVLink switch tray, power shelf and management TOR facts for the documented system | Other OEM rack configurations |
| GB200/GB300 architecture | https://docs.nvidia.com/dsx/ncp/software-reference-guide/data-center-architecture | Official reference network domains and GB200/GB300 component-level facts | Universal network plan for all projects |
| GB300 NVL72 | https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/components.html | Documented compute tray, GPU/CPU/NIC/storage and rack components | Unspecified OEM variants |
| NVIDIA GB200/GB300 deployment | https://docs.nvidia.com/mission-control/docs/rack-bring-up-install/latest/introduction.html | Real deployment prerequisites, control plane, storage and rack setup stages | Keel-specific implementation behavior |
| Automated rack import | https://docs.nvidia.com/mission-control/docs/rack-bring-up-install/2.1.0/config-for-provisioning/automated-rack-import-process.html | Factory inventory + P2P + site info import pattern | Keel's exact import schema without mapping |
| DMTF Redfish | https://redfish.dmtf.org/schemas/v1/ | Resource schema mappings for hardware discovery | Exact product SKU data |

## Import policy
1. Import source-backed facts only.
2. Preserve source URL, title, revision/date, applicable model variant and field path.
3. Use `unknown` when the source does not specify a field.
4. Separate GPU product, baseboard, server system and rack-scale assembly templates.
5. A public GPU datasheet does not create a complete server template.
6. A Kickoff candidate requires user confirmation before Tenant Catalog publication.


Additional B200 official references:
- NVIDIA HGX H100/H200/B200 AI Factory Components: https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory-h100-h200-b200/latest/components.html
- NVIDIA DGX B200 User Guide: https://docs.nvidia.com/dgx/dgxb200-user-guide/introduction-to-dgxb200.html
These support separate HGX B200 baseboard and DGX B200 system templates. DGX B200 system-specific CPU, storage, network and power values must not be generalized to all OEM HGX B200 servers.

- The same NVIDIA HGX AI Factory Components reference supports an HGX H200 8-GPU baseboard template (8 H200 SXM GPUs, documented aggregate GPU memory and NVLink/NVSwitch generation). Keep it separate from H200 NVL PCIe and DGX H200 system templates.

- NVIDIA DGX H100/H200 User Guide — Hardware Overview: https://docs.nvidia.com/dgx/dgxh100-user-guide/introduction-to-dgxh100.html . Supports a DGX H200 system-specific template including 8 H200 GPUs, 2 Xeon CPUs, NVSwitch, local storage, ConnectX networking, BMC and PSU. Do not generalize these system-specific facts to third-party HGX H200 OEM servers.


**Knowledge Pack note:** This register provides source metadata/citation URLs only. It does not include the vendor document bytes. Before an official reference can be used as Skill evidence, Platform Admin must upload the document into the existing Admin AI Knowledge Sources tab, pass ClamAV scan, extract text, review applicability/license and approve it into a Knowledge Pack revision.
