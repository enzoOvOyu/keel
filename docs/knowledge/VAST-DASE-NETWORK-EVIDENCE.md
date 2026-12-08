# VAST DASE storage network evidence

Source: VAST Data, [The VAST AI Operating System White Paper, Networking in DASE](https://www.vastdata.com/whitepaper). Reviewed 2026-12-08.

DASE defines four logical networks: NVMe backend between CNodes and DNodes, host front-end for client requests, cluster management and IPMI. Customer requirements determine whether the networks use dedicated ports or VLAN separation. The backend uses NVMe over RDMA, with 100 Gb/s Ethernet or InfiniBand described in this paper. That rate applies to the backend example and does not specify client link speed. VAST DASE cabling must retain the distinction between a client front-end port and an internal storage endpoint.

Source: VAST Data, [Architecting the AI Data Center with VAST AI OS for NVIDIA DGX B300 SuperPOD](https://www.vastdata.com/resources/forms/white-papers/architecting-the-ai-data-center-with-vast-ai-os-for-nvidia-dgx-b300-superpod).

The public B300 reference summary describes Spectrum-X and Quantum InfiniBand integration and lists NFS over RDMA, S3 and NVMe/TCP. This demonstrates architectural choices; the selected appliances, switches, interface purposes and exact port modes establish which choice is applicable to a project. The summary does not establish a particular bond, number of client ports, rate or cable SKU for a selected model revision.
