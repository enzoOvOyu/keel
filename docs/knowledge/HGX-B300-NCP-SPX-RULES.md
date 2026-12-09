# HGX B300 NVL8 NCP Spectrum-X

Approved original presented by the project owner. NVIDIA reference NVIS138-NCPRA-B300, version 2. SHA-256 beba7d82556c155be1662c3744b13691ecd5e5b80a6d10ee2b7c11841c7696ee. The approved original is retained locally. The summaries below can be used for recommendation queries.

| PDF pages | Reference rule |
| --- | --- |
| 7–8, 13, 47 | Eight B300 GPUs with dedicated CX-8 SuperNICs. Each compute adapter has an OSFP presenting two 400G optical interfaces for dual-plane. Quad-plane splits the electrical lanes into four logical 200G links. The BF3240 has two 400 GbE interfaces for the north–south fabric. |
| 13–16, 51–53 | Spectrum-4 SN5600 or SN5610. Grouped SU sizes are 32 nodes with 2 × 400G planes and 64 nodes with 4 × 200G planes. Rail isolation provides 64 or 128 nodes per SU respectively. Size each plane independently. Two-tier limits are 1,024 dual-plane nodes and 4,096 quad-plane nodes. Two-tier quad-plane needs access shuffle, and also uplink shuffle starting at 2,048 nodes. |
| 16–17, 53 | Three tiers use four planes, access shuffle, direct uplinks and 512 hosts per 4K Rail SU Group. The grouped reference reaches 16,384 nodes. The rail-isolated alternative is documented to 8,192 nodes. |
| 18–30 | Compute in-band, HPS and control/data lake retain distinct access tiers. Their two-tier architecture shares the spine and supports up to 1,024 compute nodes. The three-tier design shares four isolated core groups. OOB separately serves Host BMC, DPU management and switch management. |
| 31–35, 48 | Quad-plane access shuffle follows two MPO exits per rail. Physical implementations include intra-rack and inter-rack shuffle assemblies, direct multifiber shuffle assemblies and a shuffle box. Reference sublinks, optical exits, physical cables and panels carry different counts. |

Apply these rules only to a revision bound to the NCP node and exact port profile. The reference configuration establishes network interfaces and contains no OEM rack geometry or purchase SKU.
