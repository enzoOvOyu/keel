# 公开标准与 GPU 厂商参考资料

本设计采用组合式参考，不将任何一个外部标准直接当作 Keel 数据库 Schema。

## 1. NVIDIA GPU 产品与 Rack Scale

### H200
- NVIDIA H200 产品规格：https://www.nvidia.com/en-eu/data-center/h200/
- 官方明确区分 H200 SXM 与 H200 NVL 的形态、功耗、互联和系统选项。型号目录必须将形态作为 Variant 维度，不能只用 H200 一个字符串。

### GB200 / GB300 Rack Scale
- NVIDIA DGX GB Rack Scale Hardware：https://docs.nvidia.com/dgx/dgxgb200-user-guide/hardware.html
- NVIDIA GB300 NVL72 System Hardware：https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/components.html
- NVIDIA DSX Data Center Architecture：https://docs.nvidia.com/dsx/ncp/software-reference-guide/data-center-architecture
- GB300 NVL72 由 Compute Tray、NVLink Switch Tray、Power Shelf、管理网络和液冷系统构成；应采用 Rack Scale/Tray 层级表达，而非单一 Server。
- NVIDIA DSX 文档区分 TAN、SMN、CIN、NVLink 网络用途；Keel 应能区分不同网络域，不强制所有网络使用相同属性。

## 2. DMTF Redfish
- Redfish 标准：https://www.dmtf.org/standards/redfish
- Redfish Schema：https://redfish.dmtf.org/schemas/v1/
- Redfish Resource Guide（官方资料入口）：https://www.dmtf.org/standards/redfish
- 用途：参考 ComputerSystem、Chassis、Processor、Memory、PCIeDevice、NetworkAdapter、EthernetInterface、Port、PowerSupply、ThermalSubsystem 等硬件对象。
- 原则：Redfish 是发现/管理接口和 Schema，不直接等于 Keel Canonical Model；厂商 OEM 扩展通过 Adapter 映射。

## 3. IETF 网络拓扑
- RFC 8345：https://www.rfc-editor.org/rfc/rfc8345
- 用途：Network、Node、Link、Termination Point、多层拓扑和 supporting-link 映射。
- 原则：网络逻辑拓扑和物理连接应可映射，但不强制所有硬件关系都变成网络 Link。

## 4. OpenConfig
- 模型入口：https://openconfig.net/projects/models/
- GitHub：https://github.com/openconfig/public
- 用途：参考接口、子接口、网络实例、VLAN、BGP 等厂商中立网络配置模型。
- 原则：Fabric 是网络配置意图权威；CMDB 不复制配置编排。

## 5. OCP Rack & Power
- OCP Rack & Power：https://www.opencompute.org/projects/rack-and-power/
- 用途：参考开放机柜、48V/高功率电源架构、Power Shelf、PDU 等。
- 原则：V1 建立基本电力资产和关系即可；复杂电力/液冷仿真不属于 CMDB 首期范围。

## 6. 标准使用约束

- 产品型号、功耗、组件数量等具体数值必须来自对应产品官方资料或现场数据。
- 不同 OEM 的 GB200/GB300 配置可能有差异，不能把某一家系统 BOM 当作所有 Rack Scale 系统通用模板。
- 未确认字段保留 unknown，不由 AI 补造。
- 所有型号模板记录来源 URL、文档版本/日期、适用 SKU 和审核状态。
