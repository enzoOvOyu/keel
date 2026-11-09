# GPU Data Center Coverage Matrix — Keel V2

## 1. 设计结论

Keel 面向完整 GPU 数据中心，不是只管理 GPU 计算节点。所有设备通过统一 Asset/Device/Model/Component/Interface/Relationship 模型表达；设备角色、网络用途和型号变体是不同维度，不通过增加 Server 特殊字段解决。

## 2. 设备类型与角色分离

### Asset / Device Type（设备是什么）
- `server`
- `switch`
- `router`
- `storage_appliance`
- `storage_server`
- `management_server`
- `control_plane_server`
- `login_server`
- `compute_tray`
- `switch_tray`
- `rack_scale_system`
- `power_shelf`
- `pdu`
- `ups`
- `patch_panel`
- `cdu`
- `other`

实际实现中可将 storage/management/control/login server 作为 `server` 的 `device_role`，不必强制独立数据库子类型。推荐：
`device_type=server`, `device_role=storage|management|control_plane|login|compute|utility`.
同理交换机统一 `device_type=switch`，以 `switch_role` 和 `network_purpose` 表达用途。

### Role（设备承担什么职责）
Server roles:
- compute
- storage
- management
- control_plane
- login
- provisioning
- monitoring
- utility
- general_purpose

Switch roles:
- spine
- leaf
- border
- core
- management
- oob_management
- inband_management
- storage_fabric
- compute_fabric
- service
- tor
- other

角色必须来自工程规划/已审核配置/设备配置，不根据 hostname 猜测。

## 3. Network purpose 与 technology 分离

`network_purpose` 表示用途：
- compute
- storage
- inband_management
- out_of_band_management
- provisioning
- tenant_access
- service
- monitoring
- cluster_interconnect
- other

`network_technology` 表示技术：
- ethernet
- infiniband
- nvlink
- proprietary
- other

协议/能力作为独立属性：
- roce
- bgp
- evpn
- vxlan
- pfc
- ecn
- adaptive_routing

关键规则：
- Ethernet 与 RoCE 不是互斥值；RoCE 是运行于 Ethernet 的网络技术/协议属性。
- In-band 和 OOB 是用途/隔离域，不等于特定物理设备类型。
- OOB 交换机通常连接 BMC、PDU、设备管理口和网络设备管理口；实际连接按现场设计。
- In-band 管理网络通常承载集群管理服务、管理节点和计算节点管理流量；它不等同于 OOB。
- 同一交换机可能承载多个逻辑网络，但必须有明确 VLAN/VRF/物理隔离事实，不可由名称推断。
- Compute、Storage、In-band Management、Out-of-Band Management 可为独立 Fabric，也可能在具体架构中共享物理设备但逻辑隔离。模型必须表达物理设备与逻辑网络多对多关系。

## 4. GPU 平台覆盖

| Platform family | Required modeling |
|---|---|
| H100 | PCIe/SXM variants, HGX/DGX/certified system distinction |
| H200 | SXM vs NVL; HGX 4/8 GPU; DGX H200; OEM-certified servers |
| B200 | HGX B200 and DGX B200; GPU/NIC/DPU/CPU/Memory/PCIe/NVLink structure |
| B300 | HGX B300 and GB300 NVL systems; exact variant/template |
| GB200 | Rack Scale, Compute Tray, NVLink Switch Tray, power shelves, management TOR, liquid cooling references |
| GB300 | Rack Scale, Compute Tray, NVLink Switch Tray, power shelves, management TOR, liquid cooling references |

Do not infer exact components, quantities, port mapping, power or cooling from product family alone. Each template is scoped to exact manufacturer/model/variant/revision and source.

## 5. Ordinary server and storage coverage

A rack-mount server must be modeled independently from GPU servers. It may act as:
- storage node;
- management node;
- control-plane node;
- login node;
- provisioning node;
- monitoring node;
- utility/general-purpose node.

Model template may include CPU, DIMM, NIC/HCA, RAID/HBA, NVMe/SAS/SATA drives, boot devices, PSU, BMC, fans and slots. GPU is optional, not required.

Storage-specific properties should be attached through a storage capability/profile or storage system integration, not forced onto all Server records:
- storage role/protocol (NFS, SMB, NVMe-oF, iSCSI, FC, vendor-specific);
- capacity and media inventory;
- controller/node membership;
- storage network interfaces;
- multipath relationships where known.
Do not build a full storage management product in CMDB; CMDB records hardware and identity, storage platform owns pools/volumes/protocol configuration.

## 6. In-band / Out-of-band network coverage

A device can have multiple management/network interfaces:
- BMC dedicated port.
- Host OS in-band NIC.
- DPU management/data ports.
- Switch management interface.
- Console/serial reference (not necessarily Ethernet interface).

Interface records should include:
- `interface_role` / `network_purpose`
- `owner_asset_id`
- `component_id`
- `mac_address`
- `management_plane`
- capability/state facts

OOB network devices are still ordinary switch assets with role `oob_management`; they are not a special unrelated entity. They require model, ports, rack placement, physical cable connections and optional redundant uplinks exactly like other switches.

## 7. Data-center supporting infrastructure

Model as needed:
- rack, PDU, UPS, power shelf, power feed, outlet and PSU connections;
- patch panel and explicit patch-through mapping;
- CDU/manifold/cooling references when the project provides real data;
- storage appliances and storage servers;
- management/control plane servers;
- console servers and management switches.

V1 should support identity, placement, basic hardware and physical relationships. Full electrical load-flow, cooling simulation, storage pool management and facility DCIM are out of scope unless a real consumer is approved.

## 8. End-to-end deployment coverage

### H200/B200/B300 conventional HGX/DGX
- compute server identity and exact platform variant;
- GPU/CPU/memory/NIC/HCA/DPU/PSU components;
- compute fabric and storage interfaces;
- in-band management interface;
- BMC/OOB interface;
- switch assets for compute/storage/in-band/OOB;
- rack placement and physical cabling;
- IP assignment for required interfaces;
- Provision profile compatibility.

### GB200/GB300 Rack Scale
- rack-scale system and tray-level assets;
- Compute Tray, NVLink Switch Tray, Power Shelf;
- management TOR and OOB/in-band interfaces as specified;
- CIN/TAN/SMN/NVLink domain distinctions where applicable;
- tray-to-switch internal interconnect references;
- power and cooling references where source data exists;
- external rack cabling and IP plan;
- exact model/firmware compatibility.

### Storage and management expansion
- storage server/appliance assets and roles;
- management/control/login servers;
- storage network interfaces and switch connections;
- in-band management network connections;
- OOB BMC connections;
- rack position and power facts;
- Provision profiles appropriate to server role.

## 9. Common omissions to prevent

- Treating all servers as GPU servers.
- Treating all switches as compute fabric switches.
- Mixing in-band and OOB into one generic management IP field.
- Confusing network purpose with technology or protocol.
- Assuming every H200 has NVSwitch.
- Treating GB200/GB300 rack as one server.
- Ignoring storage nodes and management servers in network topology.
- Ignoring BMC MAC/IP and OOB physical ports.
- Assuming every network is Ethernet; NVLink and InfiniBand have different models.
- Assuming every switch port has a MAC.
- Assuming every cable has optical transceivers.
- Treating planned topology as observed/verified.
- Treating storage pool/volume or Kubernetes services as CMDB hardware facts.
