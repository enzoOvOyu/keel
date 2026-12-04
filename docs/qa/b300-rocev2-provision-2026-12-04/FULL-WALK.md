# B300 RoCEv2 全链路复查

本次在两个既有模拟项目操作。小型项目固定规划 `d354897a-6b99-4456-b5a1-fff1de7fd27e`，大型项目固定规划 `a10deb73-767a-4f23-b89c-d625eb42ae02`。仅包括 GPU 计算网和影响计算网实施的依赖，CPU、存储和带外工作台不在本轮验收范围。

## 逐端接核对

| 核对项 | 小型 | 大型 |
|---|---:|---:|
| GPU 主机 | 8 | 128 |
| 固定端接、本端口、交换机端口、Plane、Rail、RoCEv2 一致 | 128 / 128 | 2,048 / 2,048 |
| 两端 /31、对端网关、交换机端口地址命令一致 | 128 / 128 | 2,048 / 2,048 |
| Provision 计算口 MAC 与端接匹配 | 128 / 128 | 2,048 / 2,048 |
| 确认后 network 脚本无编译缺项 | 8 / 8 | 128 / 128 |
| Fabric 命令下发及正式交付 | 0 / 2 台 | 0 / 48 台 |

小型 `B300-GPU-00007` 的 16 条原报错端接均通过模拟 LLDP 回采绑定。大型 128 台主机均完成签名首启回报，计算口按该回报中的模拟 LLDP 对端绑定。Provision 确认版本分别为 `872d8203-cdca-5b54-bd7d-5e9f7df0d763`、`a71aa413-30b3-5bad-a561-1a45674f9beb`，配套 CMDB IPAM 版本分别为 `80bc50f1-60bd-4fcd-962d-2d6547cd8148`、`1118c4d4-bc23-42b0-9e12-e4bccae1e9e0`。

四个 Fabric ChangeSet 已保存命令 Revision 1，每个平面一台隔离交换机的只读预演回执成功。四份变更仍处于高风险预览，发起账号审批返回 HTTP 422。两个工作空间的 `ip_plan_revision_id` 均为空，交换机接口地址由 Fabric 方案持有，CMDB IPAM 版本来自 Provision 主机配址。

## 独立数据面结果

- 小型用已确认的 /31、源地址规则、路由表号和网关，在 10 个临时 Linux 网络命名空间搭建 128 对虚拟端口。A/B 每面网关探测 64/64，Rail 1 的 8 台主机双向有序配对 56/56。断开 A 后，A 64 条探测均失败，B 64/64 继续通过。实验结束已移除命名空间。
- 两台小型 Leaf 的预览给出了地址，未输出显式的 `ipv4 forward enabled`。隔离对照中关闭 Leaf 转发时每面 56/56 个主机配对失败，开启后全部通过。真实设备需编制并回读这些三层计算口的转发状态。[NVUE 接口命令](https://docs.nvidia.com/networking-ethernet-software/nvue-reference/Set-and-Unset-Commands/Interface/)
- 大型每面生成 2,048 条有向 eBGP 邻居、1,048 个宣告网段，对照无差异。现有方案为每台 Spine 分配独立 ASN，命令未显式允许跨 ASN 多路径。独立 FRR 用方案中的两台 Leaf、两台 Spine 和 `198.19.0.2/31` 验证，默认只选 `64514 64516`，允许等长 AS 路径后 `64514 64516` 与 `64518 64516` 同时标记为多路径。该证据来自 BGP RIB，交换机 ASIC FIB 尚未核验。[Cumulus Linux 5.16 ECMP](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-3/Border-Gateway-Protocol-BGP/Optional-BGP-Configuration/#ecmp)
- 两侧样本脚本的网卡 RoCE 参数只指定 version 2，交换机使用 NVUE 无损预设。尚无真实 DSCP、PFC、ECN 和 RDMA 流量回采。软件 RXE 双面 `rping` 超时，复测时本机内核创建 RXE 接口发生页分配失败，未得到 RDMA 通过证据。[Cumulus Linux 5.16 RoCE 无损配置](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-1-and-Switch-Ports/Quality-of-Service/RDMA-over-Converged-Ethernet-RoCE/)

## Provision 执行回执

- 小型 Run `2f1c6df2-b20e-51ef-ad14-e20f4a81fb8c`，8 台均完成模拟 network 阶段及重启后复核。
- 大型全量任务按每批 64 台提交到既有 Flows 工程执行路径。Run `b36e56e3-4bd9-556f-a6c9-f4d5b6a35d40`、`45a9a4e4-52e4-56b8-8c74-163eda1b79f8` 均完成，累计 128 台通过模拟 network 阶段及重启后复核，失败 0 台。

模拟的服务器执行回执、独立 Linux/FRR 数据面与正式 Fabric 交付各自记录。整条链路尚未通过验收。

## 转发和多路径修复后

同一 B300 大小项目通过新版 API 异步任务生成下列预览。逐交换机按 CI ID 比较旧、新工件，IPv4 地址、BGP 邻居、宣告和其余命令全部一致。设备选择与固定版范围一致，四份预览均无编译缺项。

| 项目 | 平面 | 交换机 | 新增 IPv4 转发 | 新增跨 ASN 多路径 | 新预览 ID |
|---|---|---:|---:|---:|---|
| 小型 | A | 1 | 64 | 0 | `cef82892-627b-5d34-8f55-3e34cf9f821b` |
| 小型 | B | 1 | 64 | 0 | `cb43f120-c0c8-5d56-b100-455902f24d4e` |
| 大型 | A | 24 | 3,072 | 16 | `f9c697f5-ad8a-5b4e-a678-fd936f729ffd` |
| 大型 | B | 24 | 3,072 | 16 | `85ee0016-c68a-5824-9155-f214c697750e` |

大型每个平面的 16 条多路径命令均落在 Leaf。小型没有需要跨 ASN 多路径的上联。Fabric 0.42.0、CMDB 1.27.0，迁移 00134。回读测试确认设备返回关闭时保留 `false`，既有地址、路由和固定 Planning Revision 保持原值。预览通过独立临时新版实例生成，原前后端服务保持在线。

四个新版预览各一台模拟 Leaf 的只读预演均由 Fabric 收到成功回执。对应 Flows 批次为 `214f02d9-3025-4ddf-930b-d614c7a6ce98`、`f8b520e9-10f9-49fb-912f-792475f18fcc`、`a76f4913-46fd-4f31-b2c5-b81fcd5711fd`、`a745c57a-668c-4760-bfb9-70e0396a3bcb`。本轮无正式交换机变更。正式下发仍需独立审批，数据面验收仍需真实交换机和 RDMA 网卡。

## 移除独立审批后的实际模拟下发

两项目沿原 Planning Revision 和方案版本执行。四台交换机都是经容器 ID、项目标签、模拟镜像、内部地址和序列号核对的隔离 Docker 目标。发起人在四份工件上直接提交，重复提交后每份只有一条实际执行调度。

| 项目范围 | 新版工件 | Flows 批次 | 执行与回读 |
|---|---|---|---|
| 小型 B | `cb43f120-c0c8-5d56-b100-455902f24d4e` | `3ad7b4f3-a90d-4d3d-85d5-469829ed86cd` | 323 条命令，64 个转发口 |
| 小型 A | `cef82892-627b-5d34-8f55-3e34cf9f821b` | `c1ae9736-3fb3-4237-adff-e2a9e1eb9327` | 323 条命令，64 个转发口 |
| 大型 B 代表 Leaf | `a6ca5d46-ddf2-5c8c-80fc-177db84ee5d3` | `d16383e8-a51a-4201-8b4b-0019703fe554` | 780 条命令，128 个转发口，65 个 BGP 宣告，跨 ASN 多路径已启用 |
| 大型 A 代表 Leaf | `24a67e12-7bd7-567f-92e7-b1476ba13bdd` | `4675517f-f187-426d-a3b8-a7cd4ff35fca` | 780 条命令，128 个转发口，65 个 BGP 宣告，跨 ASN 多路径已启用 |

小型首次交付因两个交换机各 64 个业务口均回报 Down 而驳回。按服务器模拟采集的永久 MAC、对端设备和规划 Port ID 逐一配对后，两个 Docker 模拟器补充各自的对端信息和链路状态，再从 Fabric 只读回采。两台叶交换机各为 64/64，配置差异均为 0。Fabric Delivery `ef6b3390-1a2a-5d7b-a89f-f271fff17079` 固定 CMDB Revision `1521c33c-fe79-4f27-91e2-086515a8b79b`，CMDB 的网络实施完成数为 2，Topology 可打开该编号的网络实施阶段。

大型首轮的两台代表 Leaf 都已写入 IPv4 转发和跨 ASN 多路径。旧 Docker 模拟器每次设置 BGP network 会覆盖上一条，且其接口读取漏掉配置生成的 Loopback。两个目标换用仓库当前模拟器，并修复多前缀存储后，两个新工件均为 `verified`，逐机实读 65 个宣告，无配置差异。尚未核验大型项目所有 48 台的完整交付和真实 BGP 邻居收敛。

Topology 的网络实施端接仍为 0。固定交付快照采集于 LLDP 独立发现前，随后通过同一 Planning Revision 打开工作事实仍为 0。新增独立发现任务 `b60729d8-d5a8-4f59-98a5-9f86f5793139` 的原生输入包含 2 台目标，Kestra 返回父流程成功，最初检查的父任务明细只列出 `devices`。在子执行列表中进一步确认两个 SSH 子任务均收到 `Auth fail for methods publickey`，Fabric 正确标记两台发现失败。另按 CMDB 当前事实查询，8 台服务器均有实际接口，0 台有已观测的物理端口，现有 Fabric LLDP 对端解析要求资产内存在唯一的观测 Port。配置交付成功不能证明这两个端接条件已经具备。

复查现有 Provision 网络阶段回执，小型 8 台、大型两批各 64 台均为完成。现场交换机、真实 BGP、RDMA、PFC 与 ECN 本轮未参与。

## 发现、公钥与服务器物理端口复查

Kestra SSH 子执行存在，失败原因是已配置采集私钥的公钥没有登记到模拟交换机实际读取的授权文件。补录只限小型 B300 项目的模拟环境，且公钥仅允许来自本地 Kestra 的连接。通过正常 Fabric 发现入口复验，两台交换机均为已采集。父流程与子执行各有独立记录。 [Kestra Loop 子执行与输出](https://kestra.io/docs/migration-guide/v2.0.0/foreach-loop)

Provision 基线回写复用装机工作台的网卡绑定。以本次回采的永久 MAC 与可核对的端口证据绑定同一规划 Port CI，只在固定 Planning Revision 中查询同一服务器下的 Port；实际接口使用回采名称，Bond/VLAN 仍保留逻辑接口语义。原小型项目 8 台服务器重新采集并记录基线，装机工作 Revision `22181af3-46fd-4e95-a8a2-4712f6e9984b` 逐台查回 16 个计算口的实际接口、Port 绑定和状态，共 128 个。

末次发现任务 `e87d61d7-9fb7-4200-b216-56e1f18479f4` 两台均成功且无未解析邻居。新版 Fabric Delivery `fe3d8af5-7501-5ba8-ad4d-5367e9fb94e9` 对应 CMDB Revision `47b7c4fc-42d6-41e1-95ce-ae2d62d2e89a`。Topology 的实际工程查询逐页读回 A/B 各 64 条 LLDP 邻接，本端与对端的稳定 Port ID 及对端 CI 与原方案逐项一致。旧交付仍读回 0 条邻接。LLDP 保留在发现邻接视图，物理布线的实际 Cable 仍引用独立登记的物理事实。此次未新增交付验收通过或真实 RDMA 声明。

## 大型 B300 全量计算网走查

项目 `d420bd89-9e46-4cf6-ba31-846d16da53d6`，Planning Revision `a10deb73-767a-4f23-b89c-d625eb42ae02`，Fabric 方案第 13 版，装机批次 `01a23f21-f527-7891-a360-de9317c3cd8d`。两组 SU 各 64 台服务器。确认端接为 2,048 条服务器到交换机连接和 2,048 条交换机互连。逐连接核对本端及对端 CI、Port、Plane 和 Rail，每台服务器的 A/B 平面各有 8 个不同的稳定端口。

| 计算网 | 交换机 | 新下发成功 | 复用已验证回执 | 有配置差异 |
|---|---:|---:|---:|---:|
| A 面 | 24 | 23 | 1 | 0 |
| B 面 | 24 | 23 | 1 | 0 |

正式下发工件为 A 面 `922c6ade-913c-5f3e-9ec4-bfe9ff23c908`、B 面 `69f3e676-a384-5711-aa13-0d5ee977f683`。Flows 批次分别为 `e749924e-795b-403a-a7ed-cbc804707e26`、`4f138491-3e02-4862-b25e-c62fdb4cf2ea`。每面核对 3,072 个 IPv4 转发端口和 16 台 Leaf 的跨 ASN 多路径配置。将模拟交换机的只读回查与状态写入分离后，读取 NVUE 状态不再重写模拟器文件。

Provision 用同一规划的 2,048 个端口核对签名首启回报中的 MAC、近端 Port、对端设备和对端 Port。128 台基线全部通过正常入口回写。Topology 装机工作 Revision `1573d499-c701-4d1a-b7d3-702a30a9f2dd` 逐项恢复 2,048 个已观测 Port、接口绑定和 Up 状态。全量固定成员对账后，另外通过工程查询 API 抽查 5 台，每台 16/16。

首次分成多个独立发现任务时，先回来的任务无法解析部分交换机对端。改用一个包含 48 台交换机的发现任务，任务内部每批 8 台，等所有批次登记设备端口后再解析邻接。任务 `2369d10d-9d1e-4da1-837e-6da55d447464` 的 48 台全部完成且无未解析邻居。

Fabric Delivery `b30a4ff5-cf0d-56e5-a222-0071f26ae3cf` 固定 CMDB Revision `41d4ba15-f5fe-45db-b0d6-4526b7b7c237`。用该 Delivery 逐交换机查询工程邻接，A/B 面各 3,072 条，共 6,144 条，逐条匹配本端和对端稳定 Port ID 及对端 CI，无额外或重复记录。物理 Cable 保留独立事实。装机工作版本已生成，一次并行取证期间的重复创建请求在约 35.6 秒返回 500。复用已生成的同一规划工作版本完成核对。

本轮模拟交付范围为 A/B 计算网。项目另有 10 台带外、4 台带内、6 台存储交换机，当前方案中这些范围没有保存逐端口接口地址目标，本轮未执行其配置交付。真机 BGP 收敛、RDMA、PFC 和 ECN 流量未验证。
