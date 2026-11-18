# 已发布型号功耗核查 · 2026-11-18

按现行开发环境每个变体最新已发布配置盘点。6 个服务器配置均已有最大功耗。4 个交换机配置和 3 个整柜计算配置仍缺厂商明确的整机最大功耗。无源线缆、空机柜等不作为设备最大功耗缺项。PDU、UPS 的输出容量按其专用字段读取。

| 型号 | 本次已发布事实 | 新 Revision | 资料 |
| --- | --- | --- | --- |
| H100 SXM 80GB | GPU 最大可配置 TDP 700 W | `80b2bea6-e37e-452f-a950-3c3677373d5a` | [NVIDIA H100 规格](https://www.nvidia.com/en-us/data-center/h100/) |
| BlueField-3 B3240，OPN 900-9D3B6-00CN-AB0 | 板卡最大 150 W，使用 PCIe 和辅助 ATX 供电 | `4f9aef9a-3989-4860-ae48-454a8445d1de` | [NVIDIA BlueField-3 指南](https://docs.nvidia.com/networking/display/nvidia-bluefield-3-networking-platform-user-guide.pdf) |
| MMS4X00-NM-FLT | 平顶模块标准功率模式最大 17 W | `4372e9e0-9a8a-49a5-a00d-c9f6fbc14507` | [NVIDIA 2xDR4 光模块规格](https://docs.nvidia.com/networking/display/mms4x00-nm-800gbps-twin-port-osfp-2x400gb-s-infiniband-and-ethernet-single-mode-2xdr4-500m.pdf) |
| SN5610 | 功耗适用条件增加满配 64 光模块时典型 2,080 W。保留无源线缆典型 900 W，最大功耗未知 | `bdfc5490-969d-47d9-a502-1659008fdf04` | [NVIDIA SN5610 规格](https://networking-docs.nvidia.com/sn5000hw/specifications) |
| SN2201 AC，OPN 920-9N110-00F1-0C0 | 功耗适用条件增加 H100 SuperPOD 设计预期峰值 135 W。保留无源线缆典型 98 W，最大功耗未知 | `f2fe5f35-dfcb-47eb-a7fc-66f20f83610f` | [NVIDIA SN2201 规格](https://networking-docs.nvidia.com/sn2201hw/specifications) · [NVIDIA SuperPOD 设计](https://docs.nvidia.com/dgx-superpod/design-guides/dgx-superpod-data-center-design-h100/latest/planning.html#power-and-heat-dissipation) |

另外，SN5400 和 SN5600 的厂商规格提供无源线缆条件下的典型功耗。DGX GB200 NVL72、GB300 NVL72 参考柜及 NVIDIA DGX GB300 NVL72 的最大功耗仍待精确配置的厂商保证值。B300 GPU SXM 与 MFM1T02A-LR、MFM1T02A-LR-F 的最大值仍缺本次可确认的精确资料。

以上 5 条已通过 CMDB 创建、送审、发布接口和发布后精确 Revision 回读。已发布旧版本和项目绑定保留。Kickoff 按最大功耗核算时，缺少整机最大值的原有告警仍成立。
