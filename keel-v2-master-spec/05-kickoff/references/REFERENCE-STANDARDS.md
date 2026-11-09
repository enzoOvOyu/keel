# 11. 公开标准与厂商资料参考库

本文件记录设计依据和适用边界。标准用于指导抽象，不代表 Keel 自动获得该标准的完整符合性认证。购买/会员标准只能引用公开范围说明，实施时应由企业持有的正式版本核对。

## 1. NVIDIA GPU 产品与部署

| 资料 | 用途 | 注意事项 |
|---|---|---|
| H200 Product Page: https://www.nvidia.com/en-us/data-center/h200/ | H200 SXM/NVL 形态、显存、功耗和系统选项 | 参数可能更新；以具体型号 revision/厂商 BOM 为准 |
| HGX H100/H200/B200 AI Factory: https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory-h100-h200-b200/latest/ | HGX H200/B200 节点、GPU、NIC、DPU、PCIe 参考架构 | 参考架构不是所有 OEM 配置的固定 BOM |
| HGX Platforms: https://docs.nvidia.com/hgx-platforms/ | HGX 平台、Fabric Manager、NVSwitch 软件资料 | 需按具体平台版本核对 |
| DGX GB Rack Scale User Guide: https://docs.nvidia.com/dgx/dgxgb200-user-guide/ | GB200/GB300 NVL72 Rack Scale、Tray、NVLink domain、多机柜 | 不能将 Rack Scale 当作普通单服务器 |
| Mission Control GB200/GB300 Rack Bring-up: https://docs.nvidia.com/mission-control/docs/rack-bring-up-install/latest/ | 预部署、自动/手动 Rack Import、Compute Tray、NVLink Switch、Power Shelf、验证 | 是具体 NVIDIA 平台流程，不应硬编码为所有 GPU 厂商通用流程 |
| GB200/GB300 North-South Network Planning: https://docs.nvidia.com/mission-control/docs/ext-north-south-network-gb200-deploy-guide/2.3.0/ext-north-south-net-plan-design.html | 网络域、CIDR、VRF、P2P 地址规划 | 示例网段/ASN 不可复制为 Keel 全局默认值 |
| NVIDIA Enterprise Reference Architecture: https://docs.nvidia.com/enterprise-reference-architectures/ | H100/H200/B200/B300 和网络架构 | 需按产品和发布日期选择对应版本 |

## 2. DMTF Redfish

- Redfish 标准入口：https://www.dmtf.org/standards/redfish
- Schema v1：https://redfish.dmtf.org/schemas/v1/
- Resource and Schema Guide：https://redfish.dmtf.org/schemas/DSP2046_2025.1.html

适用：ComputerSystem、Chassis、Processor、Memory、PCIeDevice、PCIeSlots、NetworkAdapter、EthernetInterface、Port、Drive、Storage、PowerSupply、ThermalSubsystem、Manager、FirmwareInventory 等硬件/管理资源。

边界：Redfish 是带 Schema 的管理 API/资源模型，不是完整项目 CMDB、机柜工程拓扑、IPAM 或客户项目模型。保留 Redfish URI、Resource ID、原始 payload/version 和 OEM 扩展映射；不要把所有 Redfish 属性无差别复制到 CMDB。

## 3. IETF 网络拓扑

- RFC 8345：https://www.rfc-editor.org/rfc/rfc8345
- RFC 8346（L3 Topology）：https://www.rfc-editor.org/rfc/rfc8346
- RFC 8347（L2 Topology）：https://www.rfc-editor.org/rfc/rfc8347
- YANG 1.1 RFC 7950：https://www.rfc-editor.org/rfc/rfc7950

适用：Network、Node、Link、Termination Point、网络层级、Supporting Network/Link/Termination Point 映射。Keel 可使用关系数据库实现其概念，不必照搬 YANG 树结构。

边界：RFC 8345 是通用抽象拓扑模型；技术特定属性应由 Ethernet、IB、NVLink 等扩展表达。它不定义机柜 U 位、GPU 组件或线缆采购 BOM。

## 4. OpenConfig

- 官方模型仓库：https://github.com/openconfig/public
- 官方文档入口：https://openconfig.net/projects/models/

适用：Interfaces、Ethernet、Network Instance、VLAN、BGP、LAG 等网络配置/状态模型。Fabric 若使用 OpenConfig，可通过适配器映射至 Keel 的网络消费投影。

边界：OpenConfig 主要面向网络设备配置与状态，不替代 CMDB Asset/Facility/Hardware Model。

## 5. 物理数据中心、机柜、电力和布线

- ANSI/TIA-942：https://tiaonline.org/standard/tia-942/ （数据中心设施、通信、电力、机械/冷却、安全和韧性范围；正式条文需合法取得）
- TIA Standards：https://tiaonline.org/our-work/standards/ （TIA-568、569、606、607 等标准族）
- OCP Rack & Power：https://www.opencompute.org/projects/rack-and-power/ （Open Rack、IT Gear、Power Shelf、48V/高功率电力、液冷相关开放规范）

适用：设施层级、结构化布线、标签/管理、电力输入输出、PDU/Power Shelf、机柜空间和供电关系。

边界：客户现场可能采用非 OCP 机柜/电力系统；模型应能描述通用 Rack/PDU/PowerFeed，并通过 profile 扩展 OCP 或厂商特定接口。

## 6. PCIe、InfiniBand 与其他互联

- PCI-SIG specifications：https://pcisig.com/specifications
- PCIe Base overview：https://pcisig.com/specification-overview/pci-express-base
- InfiniBand Trade Association：https://www.infinibandta.org/
- NVIDIA HGX Platforms：https://docs.nvidia.com/hgx-platforms/

适用：PCIe generation/width/path、设备枚举和互联能力；InfiniBand HCA、Subnet、Fabric 和端口语义；NVLink/NVSwitch 使用 NVIDIA 对应平台资料。

边界：不要从 PCIe Gen、端口速率或产品名称推断实际布线/拓扑；Observed topology 必须来自设备发现、厂商 BOM 或经过审核的工程资料。

## 7. H200 / B200 / B300 / GB200 / GB300 适配要求

- H200 SXM、H200 NVL 是不同 GPU form factor/product model；HGX/MGX/DGX 是平台/系统形态，不等于 GPU 芯片型号。
- H200 SXM 服务器可能是 4-GPU/8-GPU 平台；实际组件数、NVSwitch、NIC/DPU/PCIe 结构由 OEM 具体配置决定。
- H200 NVL 是 PCIe 形态，NVLink Bridge 连接模式需按实际系统支持情况描述。
- B200/B300 SXM 通过具体 HGX Baseboard、NIC/DPU 和平台配置描述。
- GB200/GB300 NVL72 是 Rack Scale：至少支持 rack/system、compute tray、NVLink switch tray、power shelf、管理交换机和相关连接/供电层级。
- 同一 GPU 芯片可出现在不同服务器/系统形态；不得通过 GPU 型号反推唯一整机 BOM。
- 型号规格、功耗、端口速率、互联带宽、组件数量都应保存来源、发布日期、适用 SKU/配置 revision。

## 8. 设计采用矩阵

| 领域 | 主参考 | Keel 自有模型 |
|---|---|---|
| 服务器硬件资源 | Redfish | Asset/Component/Slot/Observed Inventory |
| GPU 平台结构 | NVIDIA HGX/DGX/GB Rack Scale | Model Variant/Hardware Composition/Interconnect |
| 网络拓扑 | RFC 8345/8346/8347 | Network/Node/Link/TP + technology extensions |
| 网络配置 | OpenConfig + Fabric 既有模型 | Network Profile Reference/IPAM |
| 机柜/设施 | TIA-942/OCP | Facility/Rack/Placement/Power |
| 布线 | TIA-568/606 + NVIDIA P2P | Cable/Connector/TerminationPoint/Connection |
| PCIe | PCI-SIG + Redfish | PCIe device/path/interconnect graph |
| 电力/冷却 | TIA-942/OCP/厂商规格 | PowerDomain/Feed/PDU/PowerSupply/ThermalProfile |

## 9. 资料治理

外部型号/标准数据必须记录：source_uri、document_title、publisher、version/revision、published_at（如可知）、retrieved_at、applicable_model、evidence_locator、license/access_note。若资料无法公开验证，标记 `unverified_source`，不得把推测写成官方事实。
