# Vera Rubin NVL72 NCP Reference Design

https://partners.nvidia.com/DocumentDetails?DocID=1151654 · 2026-08-12
Original SHA-256: 3edb9de1146b001471a245f59e0167258312feb14592821640400b656c413cb8

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":9,"domain":"compute","scope":"Vera Rubin NVL72 NCP small-scale Spectrum-X architecture","strength":"capability","statement":"The NCP specification matrix supports a dual-plane Spectrum-X compute network with two tiers, Leaf and Spine, for up to 14 racks. This is an architecture scale limit, not a project operating rate, and is distinct from the 14-rack octal-plane SU.","anchor":"two-tier dual-plane Spectrum-X"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":9,"domain":"implementation","scope":"Vera Rubin NVL72 NCP small-scale Spectrum-X project wiring","strength":"required","statement":"Use page 9 for architecture selection; confirm the specific tray exits, Leaf and Spine physical ports, and optical paths against the applicable project wiring tables.","anchor":"项目接线表确认"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":12,"domain":"compute","scope":"Vera Rubin NVL72 rack-scale NVLink 6 domain","strength":"required","statement":"Each rack forms one L1 NVLink 6 domain containing 72 Rubin GPU packages.","anchor":"one L1 NVLink 6 domain"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":12,"domain":"assembly","scope":"Vera Rubin NVL72 reference-rack compute-tray population","strength":"example","statement":"The reference rack contains 18 compute trays; each compute tray contains four Rubin GPU packages and two Vera CPUs.","anchor":"18 compute trays"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":12,"domain":"assembly","scope":"Vera Rubin NVL72 reference-rack NVLink switch-tray population","strength":"example","statement":"The reference rack contains nine NVLink Switch Trays, each containing four NVSwitch ASICs, for 36 NVSwitch ASICs per rack.","anchor":"Nine NVLink Switch Trays"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":12,"domain":"cabling","scope":"Vera Rubin NVL72 rack-internal NVLink fabric","strength":"required","statement":"A passive copper backplane connects the GPU NVLink ports to the NVSwitch fabric within the rack-scale NVLink domain.","anchor":"passive copper backplane"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":12,"domain":"compute","scope":"Interpretation of Vera Rubin NVL72 Spectrum-X switch information and link speeds","strength":"required","statement":"Treat Spectrum-X switch information and link speeds as applying to scale-out Ethernet, not to the rack-scale NVLink 6 fabric.","anchor":"scale-out Ethernet"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":15,"domain":"assembly","scope":"Vera Rubin NVL72 compute-tray front network exits","strength":"required","statement":"The compute-tray front separates three endpoint roles: CX9 for compute networking, BF4 for converged storage and in-band Ethernet, and dedicated BF4 BMC and Server BMC management endpoints.","anchor":"三类出口"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":15,"domain":"compute","scope":"Vera Rubin NVL72 compute-tray CX9 endpoint","strength":"required","statement":"Connect CX9 to the compute network.","anchor":"CX9 接计算网"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":15,"domain":"storage","scope":"Vera Rubin NVL72 compute-tray BF4 converged Ethernet exit","strength":"required","statement":"BF4 carries storage traffic over the 400 GbE converged network shared with in-band traffic; this is one shared physical network, not separate storage and in-band connections.","anchor":"400 GbE"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":15,"domain":"inband","scope":"Vera Rubin NVL72 compute-tray BF4 converged Ethernet purpose","strength":"required","statement":"The same BF4 400 GbE converged network used for storage also carries in-band traffic.","anchor":"存储和带内融合网"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":15,"domain":"oob","scope":"Vera Rubin NVL72 compute-tray BMC endpoints","strength":"required","statement":"Connect both the BF4 BMC and the Server BMC to the 1 GbE out-of-band network, separately from the BF4 converged Ethernet endpoint role.","anchor":"1 GbE"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":15,"domain":"compute","scope":"Vera Rubin NVL72 illustrated compute-tray exit","strength":"example","statement":"The figure shows XDR-800 as an example compute exit; it does not establish the Spectrum-X plane or lane assignment.","anchor":"XDR-800"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":15,"domain":"implementation","scope":"Vera Rubin NVL72 Spectrum-X compute-tray plane and lane assignments","strength":"required","statement":"Obtain Spectrum-X Plane and Lane assignments from the corresponding wiring chapter.","anchor":"对应的接线章节"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":16,"domain":"assembly","scope":"Illustrated Vera Rubin NVL72 rack","strength":"example","statement":"The illustrated rack contains 18 trays; this is the basis of the page's per-rack external cable schedule.","anchor":"每柜示例有 18 个托盘"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":16,"domain":"cabling","scope":"Illustrated rack external optical cable assembly","strength":"example","statement":"Each illustrated rack has 184 external MPO-12 cables: 144 for CX9-to-InfiniBand compute-switch connections, 18 for storage Ethernet, 18 for in-band Ethernet, and four management ToR uplinks.","anchor":"柜外 MPO-12 共 184 条"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":16,"domain":"compute","scope":"Illustrated rack CX9-to-InfiniBand compute connections","strength":"example","statement":"The illustrated rack uses 144 external MPO-12 cables between CX9 adapters and InfiniBand compute switches. This is an InfiniBand cable count, not the lane count for an eight-plane Spectrum-X design.","anchor":"CX9 到 IB 计算交换机"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":16,"domain":"storage","scope":"Illustrated rack storage Ethernet connections","strength":"example","statement":"The illustrated per-rack external cable schedule allocates 18 MPO-12 cables to storage Ethernet.","anchor":"存储以太网 18 条"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":16,"domain":"inband","scope":"Illustrated rack in-band Ethernet connections","strength":"example","statement":"The illustrated per-rack external cable schedule allocates 18 MPO-12 cables to in-band Ethernet, separately from storage and compute connections.","anchor":"带内以太网 18 条"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":16,"domain":"oob","scope":"Illustrated rack management ToR uplinks","strength":"example","statement":"The rack contains two management ToR switches, each with two external MPO-12 uplinks, for four management uplink cables per rack.","anchor":"两台柜内管理 ToR 各上联"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":16,"domain":"oob","scope":"Illustrated rack power-shelf management","strength":"example","statement":"Four additional copper cables connect the rack's power shelves to an end-of-row management switch. These copper connections are separate from the 184 external MPO-12 cables.","anchor":"4 条铜缆从电源架接行尾管理交换机"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":17,"domain":"assembly","scope":"ConnectX-9 adapter capability","strength":"capability","statement":"ConnectX-9 has a nominal capability of 2 × 800 Gb/s. This interface capability does not establish the operating rate of a project link.","anchor":"CX9 标称 2 × 800"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":17,"domain":"assembly","scope":"ConnectX-9 SerDes","strength":"capability","statement":"ConnectX-9 uses 200G PAM4 SerDes; the SerDes rate is distinct from adapter aggregate capability and project link operating rate.","anchor":"200G PAM4 SerDes"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":17,"domain":"assembly","scope":"BlueField-4 DPU capability","strength":"capability","statement":"BlueField-4 has an 800 Gb/s DPU capability. This capability is an interface-limit check, not an assigned project link operating rate.","anchor":"DPU 能力为 800 Gb/s"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":17,"domain":"implementation","scope":"Project port-mode and link-rate selection","strength":"required","statement":"Determine project port modes and link operating rates from the applicable architecture and the equipment at both ends; use device capability figures only to check interface limits.","anchor":"由相应架构与两端设备共同确定"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":23,"domain":"compute","scope":"Octal-plane Spectrum-X reference scale-out topology","strength":"required","statement":"The octal-plane Spectrum-X reference design uses 14 racks per scalable unit (SU).","anchor":"14 racks per SU"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":23,"domain":"compute","scope":"Octal-plane Spectrum-X reference lane mapping","strength":"required","statement":"The reference compute network has eight logical planes, with four rails per plane and a planned rate of 200 Gb/s per lane.","anchor":"four rails per plane"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":23,"domain":"compute","scope":"Octal-plane Spectrum-X compute-tray access","strength":"required","statement":"Each compute tray contributes 32 planned access lanes, corresponding to eight logical planes with four rails per plane.","anchor":"32 planned access lanes"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":23,"domain":"compute","scope":"Octal-plane Spectrum-X per-tray single-direction access bandwidth","strength":"required","statement":"The planned single-direction access sum per compute tray is 32 lanes × 200 Gb/s = 6,400 Gb/s, or 6.4 Tb/s. This is Spectrum-X access bandwidth, not NVLink bandwidth.","anchor":"single-direction access sum"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":23,"domain":"compute","scope":"SN6800-LD in the Spectrum-X reference design","strength":"required","statement":"The SN6800-LD accesses four logical planes per chassis group; logical planes must not be assumed to occupy separate physical chassis in this variant.","anchor":"four logical planes"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":23,"domain":"compute","scope":"SN6600-LD and SN6810-LD Spectrum-X alternatives","strength":"required","statement":"The single-ASIC SN6600-LD and SN6810-LD variants physically separate planes, unlike the SN6800-LD four-logical-plane-per-chassis-group arrangement.","anchor":"separate planes physically"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":23,"domain":"compute","scope":"Standard Spectrum-X reference leaf uplink budget","strength":"required","statement":"The standard uplink budget is 252 lanes per leaf ASIC. Treat this as a per-ASIC lane budget, not a per-chassis cable count.","anchor":"252 lanes per leaf ASIC"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":23,"domain":"cabling","scope":"Spectrum-X reference wiring at 16 SU","strength":"required","statement":"At a scale of 16 SU, the reference design uses dedicated alternate wiring rather than assuming the standard wiring applies unchanged.","anchor":"alternate wiring at 16 SU"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":23,"domain":"implementation","scope":"Spectrum-X reference wiring, optical shuffle and compatibility","strength":"required","statement":"Treat reference wiring, shuffle and compatibility evidence separately from project-verified installation; the reference evidence alone does not establish a verified project installation.","anchor":"project-verified installation"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":40,"domain":"assembly","scope":"Vera Rubin NVL72 NCP reference BlueField-4 I/O module","strength":"capability","statement":"The reference BlueField-4 I/O module provides two 400G QSFP112 interfaces per module.","anchor":"two 400G QSFP112 interfaces"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":40,"domain":"inband","scope":"Vera Rubin NVL72 NCP converged reference network","strength":"required","statement":"The converged reference design includes Compute In-band access; this purpose is distinct from GPU east-west compute traffic.","anchor":"Compute In-band"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":40,"domain":"assembly","scope":"Vera Rubin NVL72 NCP converged reference network, CMX option","strength":"optional","statement":"CMX is an optional element of the converged design, not evidence of equipment ordered for the project.","anchor":"optional CMX"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":40,"domain":"storage","scope":"Vera Rubin NVL72 NCP converged reference network, HPS storage","strength":"required","statement":"The converged reference design includes HPS storage connectivity; supported project connections depend on the selected storage product and actual ports.","anchor":"HPS storage"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":40,"domain":"assembly","scope":"Vera Rubin NVL72 NCP converged reference network, Control Plane or Data Lake role","strength":"capability","statement":"The converged design identifies Control Plane or Data Lake as alternative roles; this page does not establish that both are installed.","anchor":"Control Plane or Data Lake"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":40,"domain":"assembly","scope":"Vera Rubin NVL72 NCP converged reference topology and scale","strength":"capability","statement":"The reference covers a two-tier topology through 4 SU and states a design range through 32 SU. Do not treat the 32-SU range as evidence that the two-tier topology extends to that scale or as a project operating rate.","anchor":"two tiers through 4 SU"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":40,"domain":"oob","scope":"Vera Rubin NVL72 NCP dedicated out-of-band network","strength":"required","statement":"Provide dedicated OOB connectivity on a separate management fabric rather than treating it as part of the converged fabric.","anchor":"separate management fabric"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":40,"domain":"implementation","scope":"Vera Rubin NVL72 NCP project connection validation","strength":"required","statement":"Determine supported connections from the project BIM/BOM, actual switch and appliance ports, and selected storage product; the reference alone does not establish project port assignments or supported attachments.","anchor":"determine supported connections"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"fact":{"page":40,"domain":"implementation","scope":"Vera Rubin NVL72 NCP project procurement and storage qualification","strength":"required","statement":"Do not infer that the project ordered CMX or qualified a third-party storage internal fabric; neither is evidenced by the document.","anchor":"supplies no evidence"}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":1,"cx9":1,"gpu":1,"lane":1,"mpo":1,"plane":1,"rail":1}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":1,"cx9":1,"gpu":1,"lane":2,"mpo":1,"plane":2,"rail":1}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":1,"cx9":1,"gpu":1,"lane":3,"mpo":1,"plane":3,"rail":1}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":1,"cx9":1,"gpu":1,"lane":4,"mpo":1,"plane":4,"rail":1}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":3,"cx9":3,"gpu":1,"lane":1,"mpo":3,"plane":5,"rail":1}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":3,"cx9":3,"gpu":1,"lane":2,"mpo":3,"plane":6,"rail":1}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":3,"cx9":3,"gpu":1,"lane":3,"mpo":3,"plane":7,"rail":1}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":3,"cx9":3,"gpu":1,"lane":4,"mpo":3,"plane":8,"rail":1}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":1,"cx9":2,"gpu":2,"lane":5,"mpo":2,"plane":1,"rail":2}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":1,"cx9":2,"gpu":2,"lane":6,"mpo":2,"plane":2,"rail":2}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":1,"cx9":2,"gpu":2,"lane":7,"mpo":2,"plane":3,"rail":2}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":1,"cx9":2,"gpu":2,"lane":8,"mpo":2,"plane":4,"rail":2}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":3,"cx9":4,"gpu":2,"lane":5,"mpo":4,"plane":5,"rail":2}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":3,"cx9":4,"gpu":2,"lane":6,"mpo":4,"plane":6,"rail":2}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":3,"cx9":4,"gpu":2,"lane":7,"mpo":4,"plane":7,"rail":2}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":3,"cx9":4,"gpu":2,"lane":8,"mpo":4,"plane":8,"rail":2}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":5,"cx9":5,"gpu":3,"lane":1,"mpo":5,"plane":1,"rail":3}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":5,"cx9":5,"gpu":3,"lane":2,"mpo":5,"plane":2,"rail":3}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":5,"cx9":5,"gpu":3,"lane":3,"mpo":5,"plane":3,"rail":3}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":5,"cx9":5,"gpu":3,"lane":4,"mpo":5,"plane":4,"rail":3}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":7,"cx9":7,"gpu":3,"lane":1,"mpo":7,"plane":5,"rail":3}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":7,"cx9":7,"gpu":3,"lane":2,"mpo":7,"plane":6,"rail":3}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":7,"cx9":7,"gpu":3,"lane":3,"mpo":7,"plane":7,"rail":3}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":7,"cx9":7,"gpu":3,"lane":4,"mpo":7,"plane":8,"rail":3}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":5,"cx9":6,"gpu":4,"lane":5,"mpo":6,"plane":1,"rail":4}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":5,"cx9":6,"gpu":4,"lane":6,"mpo":6,"plane":2,"rail":4}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":5,"cx9":6,"gpu":4,"lane":7,"mpo":6,"plane":3,"rail":4}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":5,"cx9":6,"gpu":4,"lane":8,"mpo":6,"plane":4,"rail":4}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":7,"cx9":8,"gpu":4,"lane":5,"mpo":8,"plane":5,"rail":4}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":7,"cx9":8,"gpu":4,"lane":6,"mpo":8,"plane":6,"rail":4}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":7,"cx9":8,"gpu":4,"lane":7,"mpo":8,"plane":7,"rail":4}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"lane":{"cage":7,"cx9":8,"gpu":4,"lane":8,"mpo":8,"plane":8,"rail":4}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"switch":{"optics":"pluggable","racks_per_su":14,"maximum_su":128,"trays_per_rack":18,"planes":8,"rails":4,"lane_gbps":200,"lane_positions_per_plane":512,"uplinks_per_plane":252,"name":"SN6600-LD","part_number":"920-9N62F-00LI-GC1","planes_per_chassis":1,"access_shuffle":true,"pages":[23,29,30,32,34,35]}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"switch":{"optics":"single_asic_cpo","racks_per_su":14,"maximum_su":128,"trays_per_rack":18,"planes":8,"rails":4,"lane_gbps":200,"lane_positions_per_plane":512,"uplinks_per_plane":252,"name":"SN6810-LD","part_number":"920-9N64K-00LI-GC0","planes_per_chassis":1,"access_shuffle":true,"pages":[23,29,30,32,34,35]}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"switch":{"optics":"multi_asic_cpo","racks_per_su":14,"maximum_su":128,"trays_per_rack":18,"planes":8,"rails":4,"lane_gbps":200,"lane_positions_per_plane":512,"uplinks_per_plane":252,"name":"SN6800-LD","part_number":"920-9N67K-00LA-GC0","planes_per_chassis":4,"access_shuffle":false,"pages":[23,29,31,37]}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"page":16,"wire":{"member_label":"BF4 BMC","peer_label":"第一台柜内 ToR","member":"compute-trays","port":"oob/bf4-bmc","peer":"oob/bf4-tor","rate_bps":1000000000}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"page":16,"wire":{"member_label":"Host BMC","peer_label":"第二台柜内 ToR","member":"compute-trays","port":"oob/host-bmc","peer":"oob/host-tor","rate_bps":1000000000}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"page":16,"wire":{"member_label":"NVLink COMe management 1","peer_label":"第二台柜内 ToR","member":"nvlink-switch-trays","port":"oob/mgmt-1","peer":"oob/host-tor","rate_bps":1000000000}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"page":16,"wire":{"member_label":"NVLink COMe management 2","peer_label":"第二台柜内 ToR","member":"nvlink-switch-trays","port":"oob/mgmt-2","peer":"oob/host-tor","rate_bps":1000000000}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"page":16,"wire":{"member_label":"NVLink switch BMC","peer_label":"第二台柜内 ToR","member":"nvlink-switch-trays","port":"oob/service","peer":"oob/host-tor","rate_bps":1000000000}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"page":16,"wire":{"member":"power-shelves","port":"oob/row-bmc","peer":"@row","rate_bps":1000000000}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"page":16,"wire":{"member_label":"第一台柜内 ToR","member":"oob/bf4-tor","peer":"@aggregation","count":2,"rate_bps":100000000000}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"page":16,"wire":{"member_label":"第二台柜内 ToR","member":"oob/host-tor","peer":"@aggregation","count":2,"rate_bps":100000000000}}

## Keel architecture program 5fc7485b-96cd-4be0-9f3f-e3eb97f290c5
{"page":16,"material":{"component":"power-shelves/inter-shelf/power-brake-cable","label":"Power brake · CAT6 / CAT5e"}}
