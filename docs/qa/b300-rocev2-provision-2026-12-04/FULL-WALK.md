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
