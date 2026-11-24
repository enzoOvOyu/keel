# DZ 入库项目 Fabric Docker 验收

本页保留首轮结果，修复与验证结果见 [第二轮验收](retest.md)。

2026-11-24 UTC · 项目 **DZ 验证独立入库 QA · 64×B300** · `00189435-b02b-45fa-aa12-2c3a0f58fc01`

用该项目的正式 Planning Revision 做网络补录和 Fabric 接入。Luna 启动并整理本地测试目标，主验收只使用三台模拟交换机，分别绑定原规划中的 Leaf、Spine 和 OOB。Kea、SSH 和 Kestra 使用本地运行实例，NVUE 配置及 RoCE 观测来自 Docker 模拟设备。现场 NOS 安装、实际连线和交换芯片无损行为留给真机验收。

## 流程结果

| 环节 | 实测结果 |
| --- | --- |
| 网络场景补录和接收 | 固定 Planning 复算出 **51 个管理地址、48 个 Loopback** 缺项。Network Input 发布并由 Fabric 接收。只为三台测试目标录入管理地址，其中 Leaf 和 Spine 另录入 Loopback。Input API 精确读取原 Release 和 Revision，支持分页。 |
| 实施设备工程建议 | 使用已配置的 AI Gateway 对工作区第 1 版和三台目标核查，10.2 秒返回结果。确定性缺项列表为空，建议没有新增人工补录事项。项目的配置方案需要在网络规划单独匹配。 |
| ZTP 与身份 | 三台均实际取得 Kea DHCP ACK 和 Option 239，通过 HTTP 下载并执行 Cumulus 引导脚本，回报序列号、MAC 和 Cumulus 5.16.0，关联原 CI。三台 SSH 项目互信均通过，状态进入网络实施中。 |
| 生成、审批和执行 | 项目首次生成有 10 组决策、0 个可选的已发布配置方案。补入仅该项目使用的测试方案后得到 7 个分配。NE 和 DL 以独立账号冻结命令、审批。两台计算网设备有 Loopback、各自 ASN 和 RoCE 目标。OOB 只有管理地址和基础配置。 |
| 带地址的整批回采 | Kestra 实际向三台 SSH 下发。Leaf 和 Spine 在模拟器的 VRF 命令处理处失败。OOB 子执行退出码为 0，Fabric 因缺少 `addressing` 实际值判定回采未通过。整批状态为 `needs_attention`。 |
| 独立 RoCE 测试 | Leaf 和 Spine 实际下发后回采 `lossless`、PFC Priority 3、ECN 启用，两台均 `applied`。CMDB 固定快照写入两条 `observed` RoCE 事实。仅截取这两台的 RoCE 试验结果生成测试交付，OOB 仍为网络实施中。 |
| 二阶段 Topology | Chromium 1440×900 从 Planning 切到 Network Implementation，读到对应 Delivery 和实际 Revision，显示**部分交付**。展开实际配置可见两条 RoCE 回采，返回 Planning 恢复原 Revision。浏览器未发生页面异常。错误搭配 Planning Revision 与实际 Delivery 返回 HTTP 422 `FABRIC_DELIVERY_SNAPSHOT_MISMATCH`。 |
| 后续装机输入 | Provision 工作区 HTTP 200，项目当前没有装机配置，尚未发布 Provision Input。用实际 Revision 调用准备核查返回 HTTP 409 `PROVISION_PREPARATION_REQUIRED`。 |

Planning 和交付 Revision 的 2,160 条线缆及 2,160 条端接的分区哈希均一致。三个 NOS 观测和两个 RoCE 观测写入实际事实。实际物理端接为零，二阶段没有沿用规划线缆，运维证据层当前返回 `unsupported`。

## 能力不足

1. **接口地址回采断链。** 命令生成已经接收管理地址、Loopback 和接口地址目标。NVUE 执行程序未采集 `addressing`，CMDB 实际配置比较也未读入这些字段。补齐接口、VRF、CIDR 和网关回采及比较后，才能验收包含地址的方案。观察到的地址按 CMDB 既有实际事实处理。 [设备程序](../../../services/api/internal/fabric/deviceprogram/fabric-switch-commands.yaml) · [CMDB 实际配置读取](../../../services/api/internal/cmdb/network_configuration.go)
2. **默认 NE 无法生成交付快照。** `fabric.deploy` 可下发，但交付内部还要求 `cmdb.assets.update`，默认项目角色没有同时满足两项权限的角色。原权限下 API 返回 403。验收临时授权仅用于当前 QA 项目，结束后已解绑并清空权限。 [交付操作](../../../contracts/openapi/fabric.yaml) · [快照捕获](../../../services/api/internal/cmdb/revisions.go)
3. **Dry Run 与正式执行的凭据路径不同。** 已有项目 Flows 执行凭据可以正式下发，Dry Run 仍在旧 Auto Jobs 路径因 `ssh_private_key_secret` 为空返回 HTTP 422 `JOB_INPUT_INVALID`。 [Dry Run](../../../services/api/internal/fabric/configuration_readback.go)
4. **Kea 探活会被闲置子网误报。** 新接口应用前需让当前 Kea 进程重新识别网桥。旧测试网桥停止时，全局探活报告未就绪，而 DZ 子网仍能发布预留、分配租约和下发引导。模拟镜像缺少 NVUE 保存、SSH 服务和 VRF 行为，前两项在三台测试容器内临时适配，VRF 缺口保留在失败回执。
5. **整页设备查询偏慢。** 本次 `GET /fabric/devices?limit=100` 超过 35 秒请求预算。同环境按三个稳定 CI 读取约 0.35–0.84 秒。新项目还需要可用的配置方案，装机阶段需要自己的项目配置和目标确认。

## 回执与现场

| 对象 | 标识 |
| --- | --- |
| Planning CMDB Revision | `f29fb32e-7f17-455e-b380-8a5fea2474c8` |
| Network Input Release | `733de318-bef5-47c1-8b98-1729d6acec88` |
| 成功的 ZTP 批次 | `bbaf7a59-878d-41f9-bb55-e10e3c4f3117` |
| 带地址的 ChangeSet / Flows 批次 | `41bd6aa0-c10c-5518-80b6-9a3d00dfc8ee` / `276a960a-57e5-4fd8-9652-366b3132c526` |
| RoCE ChangeSet / Flows 批次 / Kestra 执行 | `dc4195bf-61df-56c6-8e91-57820b40e9ef` / `9b5ef146-c047-4e35-a136-9d04d855e3f7` / `7T0vRhdau3CixKSDXQSwZ6` |
| Fabric Delivery / 实际 CMDB Revision | `7ba16c6c-f36f-5bda-b964-5d329f260760` / `71bc0d75-abc6-4721-903e-23ee53567144` |

保留测试项目、三台 Docker 和项目限定的本地 SSH 执行配置。临时操作账号已停用。本次代码提交仅含验收文档和截图。 [二阶段浏览器验证](topology-network-implementation-1440.png) · [Fabric API 基线](../../../contracts/FABRIC-API-BASELINE.md) · [Topology 消费契约 §21](../../../contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#21-fabric-qualified-network-implementation-consumption-2026-11-16)
