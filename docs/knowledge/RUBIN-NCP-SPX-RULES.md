# Vera Rubin NVL72 NCP Spectrum-X

Rule input revision 2026-08-12. Reference identifier NVIDIA NVOnline 1151654. The approved original is supplied by the project owner. Its SHA-256 is `3edb9de1146b001471a245f59e0167258312feb14592821640400b656c413cb8`. Treat this file as an index of the covered engineering rules and their applicability. Keep original slide text and diagrams within the authorized local document store.

| Search topic | PDF pages | Use |
| --- | --- | --- |
| Product identity and exact reference tracks | 4–10 | Hardware family, NCP Spectrum-X and XDR document IDs, separately applicable Enterprise and DGX references, small dual-plane versus octal-plane design points. |
| Rack NVLink 6 and compute tray | 12–17 | NVLink L1 72 GPU scale-up domain. Tray GPU, CPU, CX9 and BF4 inventory. Separate Host BMC, DPU BMC, NVSwitch management and power shelf links. |
| Compute scalable unit and leaf/spine radix | 23–31, 34–37 | The octal-plane NCP variant uses a 14-rack SU. The single-ASIC implementation uses eight physical plane groups, while the SN6800-LD uses two chassis groups for eight logical planes. Derive leaf/spine counts from the implemented lane budget. |
| Access lane mapping and optical shuffling | 29–33 | Octal-plane access uses eight logical planes and four rails per plane. The legacy B300 optical shuffle example describes the method. Validate actual Rubin tray, module, fiber and panel mappings against the selected configuration. |
| Uplink options and external shuffle | 23, 34–37 | 252 uplink lanes per leaf ASIC for the standard design. The 16 SU alternative has a 256-lane uplink. Use the external uplink shuffle starting at 33 SU for the single-ASIC implementation. |
| Rack elevations and facility | 38–39 | Separate compute and network rack elevations, occupancy and service clearances. Use actual project routes for cable lengths. |
| In-band, HPS, CMX and control-plane fabric | 41–51 | Use the actual DPU and storage product evidence. Dimension the converged fabric independently, with quality limits on shared physical tiers. |
| Multitenancy and implementation handoff | 53–58 | Astra VPC or switch-level EVPN as project decisions. Treat HBN, DOCA and Kubernetes Operators as applicable implementation dependencies. |

Match physical variants against exact orderable part numbers. The CPO switch models are labeled by connector and present 200G logical interfaces that must match the vendor port map. SN6800-LD has no software breakout. Treat a group of four 200 GbE channels as a bundle across ASICs rather than a native 800 GbE end port. Public NVIDIA interconnect documents provide the MMC/MPO adapter pinout and keep APC and UPC distinct. They do not identify the installed customer tray connector numbers or the selected third-party panel.

The implemented reference budget covers one SU through 128 SU. Smaller requests remain on the separately matched dual-plane references. Keep the XDR lookup separate by its exact NVOnline document identifier, 1154094. These are engineering evidence boundaries, rather than capability inference from a shared product name.

PDF 第 16 页的柜内管理分工绑定已发布整柜装配模板。Host BMC 和 NVLink 托盘的三个 1 Gb/s 端口进入第二台柜内 ToR，BF4 BMC 进入第一台。两台 ToR 使用 SN2201_M 的 MGX 直流版 `920-9N110-00R1-NC0`，各规划两条 100 Gb/s 柜外上联。独立故障对端按本期约束核验。每柜四个电源架按发布修订各生成一条 1 GbE BMC 到行尾管理交换机的规划端接。随柜的 power-brake 铜线在整柜物料中单列。第 39 页的 227 kW 按整柜建设参考值进入功耗核算，型号最大功耗仍待 OEM 证据。

在 14 柜和 28 柜的已发布配置实跑中，计算网直接引用第 23、29–32、34–35、37 页共八页。知识检索响应命中用于编制该结构化规则的 NCP 索引。第 16、39 页通过已发布型号驱动 OOB 与供电字段。原始 PDF 的全文检索命中率未测得。第 9 页的小规模双平面设计独立于八平面的 Lane 表。

[SN2201_M 订货信息](https://networking-docs.nvidia.com/sn2201hw/ordering-information) · [Ordering information](https://networking-docs.nvidia.com/sn6000hw/1.3/ordering-information) · [Spectrum-6 interconnect](https://networking-docs.nvidia.com/sn6000hw/nvidia-interconnect-for-spectrum-6-based-ethernet-switches) · [MMC-MPO pinout](https://networking-docs.nvidia.com/sn6000hw/management-interface-specifications#mmc-mpo-pinout-mapping) · [NVOnline 1151654](https://partners.nvidia.com/DocumentDetails?DocID=1151654)

## NVLink 6 rack scale-up, pages 12–14

Each rack is one L1 NVLink 6 domain of 72 Rubin GPU packages. A reference rack contains 18 compute trays, with four Rubin GPU packages and two Vera CPUs per tray. Nine NVLink Switch Trays each contain four NVSwitch ASICs, for 36 ASICs in the rack. A passive copper backplane connects the GPU NVLink ports to the NVSwitch fabric. This is a rack-scale NVLink domain. Switch information and link speeds for Spectrum-X refer to scale-out Ethernet.

## Spectrum-X scale-out evidence, pages 23 and 29–37

The octal-plane Spectrum-X reference uses 14 racks per SU, eight logical planes, four rails per plane, and 200 Gb/s per lane. Each compute tray contributes 32 planned access lanes. Derive the resulting single-direction access sum from that mapping and keep it separate from NVLink bandwidth. The SN6800-LD accesses four logical planes per chassis group. The single-ASIC SN6600-LD and SN6810-LD separate planes physically. Standard uplink budget is 252 lanes per leaf ASIC, with dedicated alternate wiring at 16 SU. Reference wiring, shuffle and compatibility are separate from project-verified installation.

## Southbound BF4 and converged network, pages 40–51

The reference BlueField-4 I/O module offers two 400G QSFP112 interfaces. The NCP converged design identifies Compute In-band and optional CMX, HPS storage, and Control Plane or Data Lake. Its reference covers two tiers through 4 SU and a design range through 32 SU. Dedicated OOB uses a separate management fabric. Project BIM/BOM, actual switch and appliance ports, and the selected storage product determine supported connections. The document supplies no evidence that the project ordered CMX or qualified a third-party storage internal fabric.

## Tray network exits

计算托盘正面分出三类出口。CX9 接计算网；BF4 承载 400 GbE 存储和带内融合网；BF4 BMC 与 Server BMC 接 1 GbE 带外网。图中的 XDR-800 是计算出口示例。Spectrum-X 的 Plane 和 Lane 取自对应的接线章节。
PDF p. 15 · Compute tray front view. CX9 compute, BF4 converged Ethernet and dedicated BMC management are separate endpoint roles.

## Rack external connections

第 16 页的每柜示例有 18 个托盘。柜外 MPO-12 共 184 条，其中 CX9 到 IB 计算交换机 144 条、存储以太网 18 条、带内以太网 18 条、两台柜内管理 ToR 各上联 2 条。另有 4 条铜缆从电源架接行尾管理交换机。IB 示例中的 144 条光纤不能作为八平面 Spectrum-X 的 Lane 数。
PDF p. 16 · Rack networking map. The illustrated inter-rack cable schedule separates compute, storage, in-band, OOB uplinks and end-of-row power shelf management.

## NIC and DPU capabilities

CX9 标称 2 × 800 Gb/s，采用 200G PAM4 SerDes；BF4 的 DPU 能力为 800 Gb/s。设备能力用于核对接口上限。项目使用的端口模式和链路速率由相应架构与两端设备共同确定。
PDF p. 17 · ConnectX-9 and BlueField-4 capabilities. SerDes rate, NIC aggregate capability and the operating rate of a project link have distinct meanings.


## Small-scale Spectrum-X

Vera Rubin NVL72 的 NCP 规格矩阵给出最多 14 柜、两层、双平面的 Spectrum-X 计算网。两层为 Leaf 和 Spine。第 9 页支持架构选择；具体托盘出口、Leaf／Spine 物理端口和光路按适用的项目接线表确认。
PDF p. 9 · Vera Rubin NVL72 two-tier dual-plane Spectrum-X for up to 14 racks. Its scale limit is distinct from the 14-rack octal-plane SU.
