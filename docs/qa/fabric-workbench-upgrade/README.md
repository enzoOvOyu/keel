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
