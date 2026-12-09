# Kickoff 硬件参考与方案识别矩阵

2026-12-08。一级分类沿用户提供的 NVIDIA Hardware Reference Architecture 第 5 页，参考层级沿第 7 页。Keel 按 **NVL72／HGX NVL8／Other → 平台与整机配置 → Enterprise RA／DGX RA／NCP RD／伙伴 RA → 网络技术与设计点** 管理资料。GB200 和 CPU／存储接入是 Keel 为现有项目保留的补充范围。硬件类别、参考层级和网络用途分别记录。

## 原件取得与使用范围

- NVIDIA DSX 公开目录列出 NVOnline #1151654，实际打开进入伙伴登录页。未找到经官网或 OEM 合法公开下载的同一份 PDF。用户提供的 59 页资料标有分发限制，原件留在本地授权范围。公开伙伴设计单独索引，保留发布者和适用设备。 [NVIDIA DSX 目录](https://docs.nvidia.com/dsx/facilities-infra/reference-design-overview/#1-design-with-nvidia-dsx-reference-designs) · [NVOnline 文档入口](https://partners.nvidia.com/DocumentDetails?DocID=1151654)
- Cisco 公开发布了基于 Vera Rubin NVL72 的 NCP 合规 Cloud RA，包含指定 Supermicro 柜体、Cisco 交换机、东西向网络、融合南北向和带外接入及集群 BOM。可用于该组合的架构复核。 [Cisco Cloud RA](https://www.cisco.com/c/en/us/products/collateral/data-center-networking/vr-nvl72-cra.html)
- NVIDIA DSX 软件参考公开说明了 TAN、SMN、CIN 及 NVLink 的职责，端口表适用 GB200／GB300。Vera Rubin 的精确端口、网络设计点和线缆路径应取自该平台适用文档。 [NVIDIA DSX Data Center Architecture](https://docs.nvidia.com/dsx/ncp/software-reference-guide/data-center-architecture)
- DGX Rubin NVL8 SuperPOD 有公开参考，计算网文档为 XDR InfiniBand，SU 是 72 台指定 DGX 系统。它作为独立 DGX RA 保存。用户提供的矩阵将 HGX Rubin NVL8 的两种 NCP 参考标为 WIP，本次沿用“发布待核对”。 [DGX Rubin NVL8 Abstract](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-rubinx86/latest/abstract.html) · [Network Fabrics](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-rubinx86/latest/network-fabrics.html)

## 知识库矩阵

活动知识包 `01a2589a-3607-7c3a-abd0-a3544e261120` 含 72 个来源。Rubin NCP SPX 采用本地授权原件和已发布工程索引，历史草稿沿用创建时的知识包。

| 一级分类 | 平台 | 已有可用证据 | 待纳入或请求授权的证据 |
| --- | --- | --- | --- |
| NVL72 AI Factory | Vera Rubin NVL72 | CMDB 有已发布整柜和计算托盘。Enterprise 的系统硬件、物理网络、逻辑网络、计算节点配置及总览已纳入活动包。 | NCP Spectrum-X #1151654 已绑定本地原件与工程索引。InfiniBand #1154094 需另行提供。Cisco Cloud RA 限于其伙伴配置。 |
| NVL72 AI Factory | GB300 NVL72 | Enterprise 双平面设计及现有型号、接线规则。 | NCP Spectrum-X 与 InfiniBand 分条入库，补受支持的 OEM 配置、设计点和端口表。 [NVIDIA GB300 Enterprise RA](https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory-with-gb300-nvl72-dual-plane-networking-architecture.pdf) |
| NVL72 AI Factory | GB200 NVL72 | DGX GB200 SuperPOD、DSX GB200／GB300 架构、DDN 产品专项各自提供计算、网络职责、存储证据。 | 项目选用 NCP 或 OEM 方案时补该版本的硬件包和精确外联端口。 [DGX GB200 SuperPOD](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-gb200/latest/network-fabrics.html) |
| HGX NVL8 AI Factory | Rubin NVL8 | NVIDIA HGX 产品规格、DGX Rubin NVL8 XDR SuperPOD 公开资料已纳入活动包。当前未查到本地已发布的 HGX／DGX Rubin NVL8 整机配置。 | 分别纳入 HGX OEM 精确配置、DGX 精确配置和 HGX NCP 两种传输的正式发布件。 [NVIDIA HGX 产品规格](https://www.nvidia.com/en-us/data-center/hgx/) |
| HGX NVL8 AI Factory | B300 NVL8 | 活动包有 HGX B300 企业部署和网络资料，以及 DGX B300 的 Spectrum-X、XDR 参考。 | NCP 两条资料和 OEM 接线配置按项目补入。 [HGX 物理网络](https://docs.nvidia.com/reference-architectures/hgx-ai-factory/networking-physical-topologies/) · [DGX B300 Spectrum-X](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html) |
| HGX NVL8 AI Factory | H100／H200／B200 NVL8 | 活动包有 HGX Enterprise、DGX 对应 SuperPOD 和 H100／H200 BasePOD 资料。 | NCP Spectrum-X、NCP InfiniBand 和各 OEM 机型须精确登记。 |
| Other | MGX GH200 | 本地未查到可匹配的已发布整机。公开 AI-RAN 指南的范围笔记已入库。 | 获取所选 OEM 配置与适用的 Spectrum-X／InfiniBand 参考。 [NVIDIA AI-RAN](https://docs.nvidia.com/aerial-resources/2025_AI-RAN_FAQ.pdf#page=9) |
| Other | OVX L40S | 本地未查到可匹配的已发布整机。公开认证清单的范围笔记已入库，可用于定位具体服务器平台。 | 获取适用的 OVX Spectrum-X 接线、端口和规模设计。 [NVIDIA-Certified Systems](https://docs.nvidia.com/ngc/ngc-deploy-on-premises/pdf/nvidia-certified-systems.pdf#page=8) |
| Other | RTX PRO Server | 公开 Enterprise 2-8-5-200 总览及逻辑网络章节已纳入活动包。本地未查到已发布的匹配整机。 | 按 OEM 配置分别核对 Spectrum-X 与普通 Ethernet 设计点。 [RTX PRO AI Factory](https://docs.nvidia.com/reference-architectures/rtx-pro-ai-factory/network-logical-architecture) |
| 跨分类配套 | CPU／带内、带外、独立存储或共网 | 按 CPU／带内与 OOB 分工检索，DDN AI400X3 和 VAST DASE 的存储前端按产品证据、已发布硬件和两侧端口独立定速。 | 按产品、前后端协议、速率与独立路径补齐专项资料。每个项目按设备需求独立匹配。 [现行知识范围](README.md#cpu-与存储组网证据) |

每条资料登记发布者、修订与文档定位、参考层级、适用整机／OEM SKU、传输、设计点、适用章节和获取权限。检索分为硬件组成、SU 与规模、端口及接线、南北向与存储、供电冷却五项。已发布知识包内的来源才进入规划证据引用，OEM 或合作伙伴资料限定到文档列出的产品组合。

## 方案识别矩阵

| 一级分类 | 识别依据 | 当前执行能力与识别规则 |
| --- | --- | --- |
| NVL72／Vera Rubin | 整柜型号及精确修订 → Spectrum-X／XDR → 当前网络设计点 → 计算托盘外联、交换机与光路 | Enterprise 按自己的整柜配置匹配。NCP Spectrum-X 在最多 14 柜时提供第 9 页双平面架构；14 柜 SU 起按八平面四 Rail 和具体型号计算候选及端口映射。实物光路取项目接线和已发布物料。XDR 独立匹配 #1154094。 |
| NVL72／GB200、GB300 | 整柜产品、型号定义的托盘和外联、计算传输、交换机、机柜规模 | 现行精确匹配可执行的 `gb200-nvl72`、`gb300-nvl72`、`dgx-gb300-xdr`。NCP 与伙伴版本单独登记，不借用 DGX 或 Enterprise 的 SU、端口和故障域。 |
| HGX NVL8／Rubin | HGX OEM 整机与 DGX 整机分别识别。查 GPU／NIC 及已发布外联配置 | DGX 的 72 节点 XDR SU 只适用该 DGX 设计。HGX 产品能识别时可提示适用资料，当前缺实际型号与执行规则。 |
| HGX NVL8／B300、H100、H200、B200 | 已发布整机产品、GPU 平台、NIC 和交换机修订与端口模式、实际节点数 | 现行精确型号可走各自已有 HGX／DGX 规则。同一种 GPU 可以属于不同参考，端口和交换机条件决定方案可用性。 |
| Other／MGX GH200、OVX L40S、RTX PRO | 实际服务器的 CMDB 产品、GPU 形态、NIC 数量及速率、网络目标 | 分别识别所属产品线。有公开资料可提示参考，有可执行配置才能生成该厂商设计。其他落回项目显式接线与通用端点规则。 |
| 跨分类配套／CPU、存储、管理、带外 | BOM 设备角色、用途、已发布端口与组内交换机；项目计划的速率、介质、最少对端和外联 | 沿现有接入生成路径。多类硬件可各用匹配的参考，管理和存储只在已知共用资源时联合核算。 |

匹配结果分为 **可直接生成**、**参考可用，缺执行证据**、**未匹配**。首选和可选方案需满足当前型号、端口模式、设计点及实际容量。含多类设备的项目按网络组独立匹配，按同一个工程计划核对跨组共享交换、端口及供电冷却。

## 运行时接入

已发布可执行参考在现有选型、推荐与生成链路中携带 `hardware_family` 和 `reference_track`。计算候选按精确型号、传输、实际端口和现有规则生成。文档参考按矩阵匹配并检索同一行的已发布来源，在缺少工程证据时仅返回有条件建议。明确录入的工程接线表继续沿现有生成入口求解。

Vera Rubin Enterprise 的 3 柜计算 SU、NCP 八平面的 14 柜 SU、第 9 页双平面最多 14 柜的规模上限分别记录。DSX 公开目录用于定位资料。NCP Spectrum-X 使用 #1151654 的规则矩阵和知识证据；XDR 使用独立文档和适用型号。 [运行矩阵](../../services/api/internal/kickoff/skill/hardware_reference_matrix.json) · [DSX 可扩展单元定义](https://docs.nvidia.com/dsx/facilities-infra/reference-design-overview/#scalable-unit)
