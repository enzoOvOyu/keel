# RA-11859-001 V3 · Spectrum-X HGX network

Keel project adoption: HGX H100, HGX H200 and HGX B200 reference Ethernet profiles. Original PDF: NVIDIA HGX H100 Based Servers. SHA-256 1f5e3478af521d83e1c4856380b13bf8c535c52116e72bd360b2e71f89c4619c

## PDF page 7 · Node network adapters
B3140H. Eight dedicated B3140H east-west adapters; B3220 has two 200G ports for storage and in-band.

## PDF page 9 · Compute fabric and SU groups
four super-spine groups. 32 servers per SU. Each server reaches four leaves with two 400G rails per leaf. Four SUs form a pod with rail-local spines; four super-spine groups interconnect pods.

## PDF page 10 · Compute fabric sizing and converged network
Compute fabric component count. Table 1 lists 128, 256, 512 and 4096 nodes. Each compute and management node has two 200 GbE ports to separate converged switches for in-band and HPS.

## PDF page 11 · Out-of-band management
BMC ports of the Bluefield-3. SN2201 serves 1G host BMC, DPU BMC and switch management. OOB spine uplinks use 25G or 100G.

## PDF page 12 · Storage architecture
high-performance. Provider object storage and partner HPS serve separate storage services.

## Keel architecture program 598f4266-a449-425b-af1a-41d2f278ca0b
{"node_fabric":{"revision":"RA-11859-001 V3","rules":[{"page":10,"table":1,"nodes_per_su":32,"tiers":3,"planes":1,"rails_per_leaf":2,"lane_gbps":400,"maximum_nodes":4096,"published_nodes":[128,256,512,4096]}]}}

## Keel architecture program 91797489-3628-4274-86c6-be637be726e5
{"node_fabric":{"revision":"RA-11859-001 V3","rules":[{"page":10,"table":1,"nodes_per_su":32,"tiers":3,"planes":1,"rails_per_leaf":2,"lane_gbps":400,"maximum_nodes":4096,"published_nodes":[128,256,512,4096]}]}}

## Keel architecture program 06d1354e-962c-41df-abfd-0b6d7b80a00d
{"node_fabric":{"revision":"RA-11859-001 V3","rules":[{"page":10,"table":1,"nodes_per_su":32,"tiers":3,"planes":1,"rails_per_leaf":2,"lane_gbps":400,"maximum_nodes":4096,"published_nodes":[128,256,512,4096]}]}}

## Keel architecture program 743936bd-fc5f-4b07-b9cb-a7b50dfb87b3
{"node_fabric":{"revision":"RA-11859-001 V3","rules":[{"page":10,"table":1,"nodes_per_su":32,"tiers":3,"planes":1,"rails_per_leaf":2,"lane_gbps":400,"maximum_nodes":4096,"published_nodes":[128,256,512,4096]}]}}

## Keel architecture program 93881ff0-ba0e-4b6d-adcb-4fdd1126d23d
{"node_fabric":{"revision":"RA-11859-001 V3","rules":[{"page":10,"table":1,"nodes_per_su":32,"tiers":3,"planes":1,"rails_per_leaf":2,"lane_gbps":400,"maximum_nodes":4096,"published_nodes":[128,256,512,4096]}]}}

## Keel architecture program 270b0699-57f7-4313-a8f3-ff8218fc5e98
{"node_fabric":{"revision":"RA-11859-001 V3","rules":[{"page":10,"table":1,"nodes_per_su":32,"tiers":3,"planes":1,"rails_per_leaf":2,"lane_gbps":400,"maximum_nodes":4096,"published_nodes":[128,256,512,4096]}]}}
