# Provision 配置拉齐验收 · 2026-12-01

本轮使用三个已有项目。Kickoff 按已确认的规划生成独立模拟装机 Release 和批次。Fabric 与 Provision 分别接收各自的 Release，引用同一参数版本。通过固定 CMDB 查询独立核对装机目标的全部规划端接，逐行记录如下。

| 项目 | 装机目标 | 规划端接 | Flows 执行及复采 | 装机批次 |
|---|---:|---:|---|---|
| B300 | 3 | 31 | 2 台，其中 1 台首次变更失败，单台重新预览、重试后成功 | 01a2326a-dc2b-7df2-9427-9ef38a80242c |
| H200 | 4 | 27 | 2 台，原生 IB 与带外目标未套用存储 RoCE | 01a2326a-e43c-7786-910e-dd9c258b9f27 |
| GB300 | 3 | 23 | 2 台，单设备时区例外与项目默认分别读回 | 01a2326a-ea6b-7b0c-8b6a-9e546155602a |

- [逐端口对账](port-reconciliation.csv)包含项目、固定规划、两份 Release、参数修订、批次、目标及设备 CI。核对集合相等，并逐连接比较两端设备与端口、Fabric、用途、SU、Plane、Rail、Bond 和 bit/s。空白保留源记录的空值。
- [执行后再预览](simulated-readback.json)保留每次采集的时间、目标、运行记录和回读值。六台的已选时区均与目标相符。模拟机缺少的 GPU、驱动和物理端口绑定仍记录在差异里，整机交付保持待核对。
- SSH 会话、Flows／Kestra 任务、批次和签名首启回报走真实服务。两台隔离 SSH 容器提供按 CI 区分的设备行为，模拟执行的变更为时区。未用这些数据签收现场设备。
- B300 现场包回放覆盖八张 GPU 的 UUID 和加载驱动、16 个报告 400 Gb/s 的端口、active-backup 两成员和 VLAN 3310，并保留 DCGM discovery 失败。该回放验证解析和状态区分。
- 浏览器检查三个项目的工作台和项目参数编辑器。可从设备的网络行查看真实规划口与交换机对端。参数版本固定后，已创建批次保留原值。[工作台](workspace.png) · [参数编辑器](parameters.png)
- 定向回归覆盖 DSCP 分类命令在交换机和主机侧的编译、主机 DCB 映射复采、PFC／ECN 以及同一设备收到冲突网络组的处理。驱动升级、重启、生产网 Netplan 变更、真实 NIC 的 PFC／ECN、真实交换机生效与持久性留待现场设备验证。映射命令参考 [Cumulus Linux QoS](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-59/Layer-1-and-Switch-Ports/Quality-of-Service/) 与 [iproute2 dcb-app](https://www.man7.org/linux/man-pages/man8/dcb-app.8.html)。

## 上游数据边界

当前正式 CMDB 持有地址域和前缀，规划快照的 ip_plan_revision_ids 由服务初始化为空。Fabric 已确认的交换机地址由其方案固定。三份输入没有已发布的服务器逐接口 IPAM 分配集。统一参数保留已有 Fabric 档案及其 IP 规划版本引用。逐机静态 IP 自动配置需要由权威 IPAM 提供带稳定接口、前缀与版本的分配；本轮未从交换机地址、PXE 租约或现场样本推算主机目标地址。见 [CMDB 生命周期地址投影](../../../services/api/internal/cmdb/lifecycle_addressing.go)。

### 2026-12-02 · 分阶段实施工作台

在 8999 打开 B300、H200、GB300 原项目，分别从批次目标进入方案、命令脚本、实施结果。三组各两台隔离 SSH 模拟节点完成预览、选择时区变更、同批下发及回读。六个目标在 Flows 节点记录返回退出码 0、各自的结束时间与结果。B300 对应工程任务 6253302f-744d-4dd9-9a0d-2c9bbcb20fa1，H200 为 592d1781-b48d-4821-a223-bf7b6fc8487f，GB300 为 f801dc75-5e42-45a9-8557-6749c9dbbb72。AI Gateway 对 B300 的预览返回一项有对应服务器命令的建议。

B300 原装机批次 01a2326a-dc2b-7df2-9427-9ef38a80242c 采用同一 CMDB 快照的新发布 037faaf7-58a3-40c5-b715-a9d0e4e2fb7b。三台设备中，只有绑定的主机和连接收到测试地址 192.0.2.51/24、网关、路由表 151 和优先级 151。B300 现场采集包回放校验了 16 个计算网口的地址、独立路由表、网关及源网段规则，并在临时根目录调用系统 Netplan 编译。生产网络的实际切换、重启持久性和现场 GPU 通信仍待真机验证。

[桌面实施结果](implementation-result.png)

### Provision 0.15.0 实施工作台首版

- B300 现有模拟装机批次保存 GPU 和管理两个独立实施组。两台设备通过同一 Flows 批次 90c68fb5-baf4-46f5-8d76-8dd899c70803 使用同一核验脚本和不同逐机参数，分别回读包版本 1.0.0 和 1.0.1 及服务状态。Kestra、SSH 交付和输出回传使用真实链路，包管理与 systemd 命令在隔离 SSH 模拟器内回放。
- 8999 浏览器打开旧入口，核对重定向到方案编制、逐机命令以及实施结果。保留一份 [命令实施截图](implementation-workbench-v1.png)。
- 首版网络适配覆盖现有 Netplan 上的独立 Ethernet 静态 IP 与默认网关。已用系统 Netplan 在临时目录编译 IPv4 与默认路由，地址和网关回读使用模拟记录。源策略路由、Bond/VLAN 与 RoCEv2 新编译步骤、型号专用基线模板、可采纳的 AI 结构化操作草稿及新实施结果的 CMDB 正式事实写回仍需后续实现。保留原装机交付能力和历史证据。生产网切换与重启持久性仍待真机试验。
