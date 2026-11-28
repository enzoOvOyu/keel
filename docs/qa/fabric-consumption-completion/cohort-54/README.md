# Fabric 54 项目续测

本批沿原 54 条选定生成记录验证。已入库的 8 个项目继续使用原固定版本。其余项目提交原生成方案，经 Kickoff 网络实施准备发布 Release，再按同一 Revision 进入 Fabric。项目没有现场设备时，命令预览保留待发现的具体原因。项目数据与配置预览按各自真实状态记录。

## 当前验收结果

截至 2026-11-28 05:38 UTC，54 个项目均已完整入库，交接到同一 CMDB Revision 的 Fabric 工作区，并完成方案核查与命令预览。8 个项目复用原已确认版本，46 个项目在本轮确认和写入。未选择方案的 QA 项目采用原生成记录里的 Balanced 方案。

- 222 个网络范围均返回候选与审查结果。15 个计算范围和 2 个未知范围未获得配置档案分配。68 个带外范围的配置分配均为基础和端口配置。
- 19,302 条端接从生成记录逐条对应入库回执和固定 CMDB Revision。完整双端、组网用途、平面、Rail、SU、线速、Bond、线缆型号与长度、光学总成及规划 GPU–NIC 亲和的已核对字段差异为 0。
- 1,984 台规划网络设备按稳定 CI 核对了名称、类型、已明确角色、型号修订、组网要求和存储规划，差异为 0。其中 4 台是两个 GB200 项目的柜内管理交换机，固定版本未登记柜外交换机接线或预留交接，故按现有发布范围留在 CMDB，不纳入 Fabric 实施设备。 [范围实现](../../../../services/api/internal/cmdb/fabric_input.go)
- 192 个已保存方案范围中的 20,058 个端口成员按稳定 Port ID 回查固定版本，属主和版本差异为 0。同一个端口可出现在具备合法交集的多个范围中。
- 两组 64 节点 B300 的 A/B 平面均各返回 64 节点 SU。两组 65 节点均按 64＋1 分 SU，A/B 各平面从同版读取每个 SU 的 3,200 Gbps 跨 SU 单向规划上界。 [SU 容量读回](b300-su-capacity.csv)
- 108 个设备清单页面读取 1,980 台实施设备，无重复、无缺准备记录、无版本或预览目标错配。25 个有后续页的项目验证了变更筛选会拒绝旧游标。9 个工作台查询入口在 54 个项目上共 486 次返回 200。
- 835 个命令预览目标均待身份采集，缺可核验的序列号或管理 MAC。这些项目没有现场执行回执。正式下发及回采证据来自独立 Cumulus 模拟项目。

| 入口 | 核对内容 |
| --- | --- |
| 实施设备 | 固定成员、设备准备、Excel 导出和回读预览。 |
| ZTP | 探活环境、配置版本、发现及批次在项目上下文可读。实际 Kea、引导和 SSH 纳管证据来自独立模拟项目。 |
| 网络编制 | 按 Fabric、Plane、SU、存储和带外读取固定范围。保留各域适用目标、已分配配置和审查结果。 |
| 命令与实施 | 对当前项目方案确认后运行正式命令预览，按设备记录状态、配置域和缺项。正式下发和回采由独立模拟闭环提供执行证据。 |
| 任务与交付 | 验证任务和交付入口，区分查询可用、实际执行和正式交付。 |

- [逐项目运行结果](new-54-projects.csv)
- [逐网络范围和配置域](new-54-scopes.csv)
- [原方案和固定版本端接数量](planned-connection-counts.csv)
- [固定版本的网络设备、型号和规划参数对账](planned-network-devices.csv)
- [确认方案的逐范围稳定端口核查](confirmed-fabric-ports.csv)
- [各工作台查询结果](workbench-queries.csv) · [逐设备命令预览](configuration-targets.csv)
- [实施设备全量分页与稳定身份核查](implementation-devices.csv)
- [Excel 与 AI 验证样本](functional-sample.json)
- [真实命令预览页面](configuration-preview-1440.png)
- [独立模拟执行与交付](../new-delivery-readback.json) · [独立模拟 ZTP](../ztp-retry.json)

## 本轮修复

批量发布时，网络实施准备的写事务需要通过另一个连接读取固定 CMDB。多个请求和入库任务一起运行时，连接池被已开启的事务占满。现在先读取固定成员，再在写事务中核对草稿版本。发布复用已绑定的就绪清单并核对设备集合摘要。运行中断后，规划选择入口根据实际 worker 状态从原检查点恢复。 [网络准备](../../../../services/api/internal/kickoff/network_scenario.go) · [入库准备恢复](../../../../services/api/internal/kickoff/planning_workspace.go)

端接写入中的数据库触发器曾选用租户共用时态索引，再按端口 CI 丢弃不相关记录。迁移 111 先取已知端口的版本，再用原有效时间和记录时间条件定位。对同一条实际记录执行通用查询计划，修复前过滤掉 3,754 条行、耗时 28.80 毫秒，修复后先命中该端口、耗时 0.37 毫秒。这是单次查询实测。迁移在线生效，通过隔离数据库中的 CMDB 端接、历史、导入集成测试。 [端口查询迁移](../../../../db/migrations/00111_cmdb_connection_endpoint_validation_lookup.sql)

## Kickoff 字段在各工作台的落点

| 工作台 | 已接入的规划信息 | 通过标准和当前边界 |
| --- | --- | --- |
| 实施设备 | 原项目与固定输入的网络设备 CI、型号修订、角色、管理用途和固定端接；设备详情可查看端口、总成与 GPU–NIC 亲和。管理地址、Loopback、接口地址仍走原编辑表单和 Excel。 | 设备应属于对应实施范围并回到原 CI。计划事实与发现事实分栏。Excel 导出和回读已抽样操作，逐项目查询状态和作用域见表。 |
| ZTP | 使用当前工作区的设备及纳管档案，沿管理网、序列号／管理 MAC、Kea 租约和引导结果确定目标。 | 模拟环境已走通 Cumulus Kea、TFTP、回报和 SSH。新 Kickoff 的计算平面、SU、Rail 配置由实施工作台消费。未逐一对历史项目重跑设备上电及引导。 |
| 方案编制 | 稳定 Fabric／Plane ID、用途、技术、设备角色、SU／Rail／Pod、按平面规划容量与跨 SU 上界；拆分父口和通道，存储前端／后端、速率、Bond 的完整授权成员、OOB 上联。 | 逐网络范围生成并核查，明确区分配置域适用、已分配和仍缺参数。共同故障点的完整设施级核查以及厂商侧外部托管结果没有由这批对账证明。 |
| 命令与实施 | 固定范围内的逐交换机目标和端口，按配置域合并。纯带外、普通 Ethernet 与 RoCE 使用各自适用域。Cumulus 拆分先应用父口，实际通道回采后再生成通道配置。 | 命令预览逐目标核对。正式下发仍以确认的设备身份、实际 NOS、保存的命令和执行回执为准。现有正式命令与回采适配以 Cumulus NVUE 为主，IB／UFM 与可管理 Dell OS10／SFS 的实装适配尚未完成。计划 Bond 成员审查不能代替对 LACP 和跨设备聚合的实际下发、回采。 |
| 实施结果、任务、交付 | 原设备 CI、逐目标 Flows 执行、起止时间、命令结果和回采，交付引用实际 CMDB Revision。 | 逐项目核查入口，隔离场地已验证真实 Flows 运行、回采写入和 Topology 实施读回。其他项目的正式交付逐设备按证据判定。 |

代码入口见 [设备端接](../../../../apps/web/src/features/fabric/DeviceNetworkEvidence.tsx)、[方案与范围](../../../../services/api/internal/fabric/planning_network_scope.go)、[方案审查](../../../../services/api/internal/fabric/planning_review.go)、[设备命令编译](../../../../services/api/internal/fabric/configuration_plan.go)、[下发与回采](../../../../services/api/internal/fabric/configuration_reconcile.go)、[ZTP 纳管](../../../../services/api/internal/fabric/ztp_workflow.go)。
