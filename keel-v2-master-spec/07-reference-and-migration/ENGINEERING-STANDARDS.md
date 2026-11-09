# Engineering Standards and Sources

These references guide the Canonical Model; they are not copied verbatim into Keel's database schema.

## GPU products
- NVIDIA H200: https://www.nvidia.com/en-us/data-center/h200/
- NVIDIA DGX H200 documentation: https://docs.nvidia.com/dgx/dgxh200-user-guide/
- NVIDIA GB200 Rack Scale: https://docs.nvidia.com/dgx/dgxgb200-user-guide/
- NVIDIA GB300 NVL72 components: https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/components.html

Use exact product-specific datasheets and platform BOMs for model templates. H200 SXM, H200 NVL, HGX H200, DGX H200 and third-party certified servers are different model variants/system configurations. Do not infer a complete system from GPU SKU alone.

## Hardware model
- DMTF Redfish: https://www.dmtf.org/standards/redfish
- Redfish schemas: https://redfish.dmtf.org/schemas/v1/

Use Redfish as a hardware discovery/API reference for ComputerSystem, Chassis, Processor, Memory, PCIeDevice, NetworkAdapter, EthernetInterface, Port, PowerSupply and Thermal resources. Do not make Redfish resource URI the Keel primary key.

## Network topology
- IETF RFC 8345: https://www.rfc-editor.org/rfc/rfc8345
- OpenConfig models: https://openconfig.net/projects/models/
- OpenConfig GitHub: https://github.com/openconfig/public

Use RFC 8345 for Network/Node/Link/Termination Point and layered topology concepts. Use OpenConfig for network interface/configuration semantics. Fabric remains the future authority for network intent/configuration.

## Facility and power
- TIA standards: https://tiaonline.org/what-we-do/standards/
- OCP Rack & Power: https://www.opencompute.org/projects/rack-and-power/

Use these as facility/rack/power references; do not implement full electrical or cooling simulation in initial CMDB.

## Use constraints
- Every model template must record source, revision/date, applicability and review status.
- Unknown values remain unknown.
- Do not hardcode a vendor's complete rack BOM as universal.
- Do not use marketing summaries as exact engineering configuration data.
