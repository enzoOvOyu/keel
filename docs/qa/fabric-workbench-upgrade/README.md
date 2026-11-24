# Fabric 0.23.0 工作台验收

2026-11-24，DZ 验证项目 `00189435-b02b-45fa-aa12-2c3a0f58fc01`。编制固定读取 Kickoff Network Input Release `733de318-bef5-47c1-8b98-1729d6acec88` 与 Planning Revision `f29fb32e-7f17-455e-b380-8a5fea2474c8`。

| 项目 | 实测 |
| --- | --- |
| 方案编制 | 51 台交换机、2,160 条双端、3,232 个关联设备端口。基础与端口覆盖 51 台，路由与 RoCE 覆盖 48 台。检查列出 48 台管理地址待录入、48 台待定路由参数。修复快照交叉连接后，同范围关闭 AI 的接口用时从约 26 秒降至 0.62 秒。 |
| AI 后台核查 | 三台设备的任务 `249c9cbb-ceaa-4ee6-afcd-b5e94b3eaf31` 成功，评估 107 条规划连接，返回 10 项建议及 4 个核准知识片段。回执引用 Cumulus 5.16 的 Quick Start、Switch Port Attributes 和 RoCE 配置。 |
| 命令与结果 | 浏览器读取历史已核对的三台设备批次 `5981f64c-d6ea-5d73-bc11-516ac345d40d`，稳定 CI 选择 Leaf，点击命令类别可高亮和取消。结果展示该设备的实际配置与目标核对。针对 128 个端口的回归验证紧凑载荷解压后与冻结命令完全一致。 |
| ZTP 和交付接口 | 隔离 PostgreSQL 从空库应用至迁移 `00089`，`TestNetworkInputWorkspaceAndAdvice` 通过。测试核对了原生纳管版本的保存、批次固定 NOS 版本、既有自定义脚本和回报路径、审批、CMDB 实际回写与交付，并验证 `1G` 实际端口配置正确写回读出。 |
| 检查 | Go 后端测试、TypeScript 类型检查、OpenAPI 生成、设备程序语法通过。Chromium 加载四个工作台页面，未发现浏览器脚本错误。 |

浏览器使用 DZ 的既有模拟数据和账号权限。实际下发仍依赖项目实施权限。真机 ONIE 安装、物理链路、BGP 收敛及端到端无损行为留待现场验收。 [本地第二轮真实 Kea、SSH 及 Kestra 记录](../fabric-dz-sim/retest.md)

[方案编制 1440×900](plan-1440.png) · [命令高亮 1440×900](commands-1440.png) · [实施结果 1920×1080](results-1920.png) · [批量纳管 1920×1080](ztp-1920.png)

## Fabric 0.24.0 方案编制

同一 DZ Release 和 CMDB Revision。关闭 AI 的四配置域编制耗时 600 ms，纳入 51 台交换机、2,160 条唯一端接和 3,232 个关联端口。分组为 32 台 Leaf、16 台 Spine、3 台带外交换机。9 台 Leaf 只有带外端接，逐台列入缺计算上联和缺计算主机端接两项。39 台具备规划 RoCE 端接证据，3 台带外交换机留在独立网组。此项目的固定输入暂无带内和存储交换组，两个用途的混合范围由 Go 测试覆盖。

真实 AI 后台任务 `fb85e250-726f-452e-9cc3-d81b76763f1d` 返回 3 条关联确定性缺项的建议、4 个核准知识片段，覆盖 DGX B300 的 Compute Fabric、Out-of-band Management Network 与 Cumulus 5.16 的 Management interface。 [NVIDIA DGX B300 Network Fabrics](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html) · [Cumulus Linux 5.16 Quick Start Guide](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Quick-Start-Guide/)

浏览器核对网络组、9 台实际受影响设备、Escape 关闭和设备登记名草稿编辑。新草稿与旧方案的复核均返回 HTTP 200，固定 CMDB Revision 一致，正式 Plan 仍为 r2。旧方案地址更新复核收窄了一个缺少 RoCE 端接证据的原成员。没有浏览器脚本错误。隔离 PostgreSQL 从空库迁移至 `00089`，完整 Fabric 集成、TS、Go 和契约生成漂移检查通过。

[方案编制 1440×900](planning-groups-1440.png) · [缺上联设备 1920×1080](planning-finding-1920.png)

## Fabric 0.25.0 分网络编制

DZ 当前固定输入在编制前显示 48 台 GPU 计算交换机及 3 台带外交换机。浏览器单独编制带外，收到任务 `8f6bfa34-7c05-43f1-9d4f-20cdafaf662b`。结果覆盖 112 条端接和 112 个带外实现端口，适用范围为 3 台基础初始化及端口配置。切换 GPU 后返回带外可恢复草稿。用一个固定端口录入 Access VLAN 312，草稿复核 HTTP 200，项目正式 Plan 保持 r2。两个桌面尺寸均无浏览器脚本错误。

隔离 PostgreSQL 核对分别确认 GPU 和 OOB 时保留前一范围和固定版本，确认态保留精确 VLAN 目标。命令预览任务只为所选范围中的设备生成工件目标。Go 用例覆盖带内及存储用途、共享交换机上的不同端口、共用 Trunk 的 Tagged VLAN 合并及冲突定位。设备程序使用模拟回采核对桥成员、Tagged VLAN 和 PVID，现场交换机执行待验收。

[网络范围与带外方案 1440×900](role-planning-oob-1440.png) · [端口 VLAN 草稿 1920×1080](role-planning-vlan-1920.png)
