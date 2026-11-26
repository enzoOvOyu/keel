# 计划网络、Bond 与实施交接验收

2026-11-26 使用本地 8999 真实 API 创建项目。逐条对账正式 CMDB 和 Fabric 入口中的成员稳定 ID。测试设备、布线距离和启动参数均为验收输入。

| 项目 | 端接生成 / 入库 / Fabric 发布 | 结果 |
| --- | ---: | --- |
| 2 台 B300，带内存储共网 | 90 / 90 / 90 | 每台 2 个 Bond 成员，两组共 4 个成员在 Fabric 方案生成为可选对端 |
| 2 台 B300，存储专网 | 90 / 90 / 90 | 两组共 4 个 Bond 成员，接口用途保持为存储 |
| 2 台 B300，共网独立链路 | 94 / 94 / 94 | CMDB 和 Fabric 均无计划 Bond |
| 2 台 B300 与 2 台独立配置的 CPU 节点 | 94 / 94 / 94 | CPU 共 4 条带内、2 条独立 BMC，两台设备的带内口各自接入不同交换机 |
| 1 柜 GB300 NVL72 双平面 | 310 / 310 / 310 | 18 个托盘，288 条计算和 22 条 OOB。线缆缺项 0，A/B 共用故障域仍明确提示 |

- Bond 对账检查每条连接 ID、本端 Port ID、对端 Port ID 与所属主机 CI。Fabric 候选方案从已接受的 Release 读取。共网的带内范围以精确 Port ID 确认了两台交换机的逐设备目标。浏览器验证了原端口参数面板的计划 Bond 对端选择。交换机侧聚合模式、名称、VLAN 和 RoCE 仍按工作台实际确认。该轮没有执行设备命令。
- Topology 同一快照按明确 Plane 和 Rail 查询，GB300 NVL72 对账产生规划网络范围。旧 Planning 数据保留原用途分类。实际 Fabric 和 Rail 成员仍以实际发布的事实为准。
- 共网项目已正式发布 Provision 输入并建立两设备 PXE 批次。按发布范围读取带 Bond 的固定端接。启动 MAC、目标盘成功随批次传递。建批时目标为 prepared、引导准备排队，未向现场设备执行启动。
- 集中检查在浏览器展示了逐端点的计划 Bond 标识。CPU 验收使用明确声明的 2 带内＋1 BMC 测试配置。通用 H3C 型号仍需使用项目实物网卡配置。GB200 本次保留既有规划入口，其 InfiniBand 线路和内置组件配置没有重跑。
- 端接及其他候选第一笔至最后一笔写入，共网 510 项 22.58 秒、专网 510 项 22.67 秒、CPU 混合 534 项 32.36 秒、NVL72 1,670 项 97.77 秒。本轮未跑同规模的 64 台性能复测。
- 模型库已新增发布 GB300 双平面配置以及 MFA1A00 3／5／10／20／30 m 官方规格。旧型号发布版本继续可读。官方规格与实际项目的故障域、管理地址和现场施工条件独立。

[项目和逐成员回执](projects.json) · [目录发布回执](catalog.json) · [Kickoff 桌面截图](review-1440.png) · [Fabric 桌面截图](fabric-1440.png) · [NVIDIA GB300 参考](https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/network-logical-architecture.html) · [NVIDIA 100 GbE AOC 规格](https://docs.nvidia.com/mfa1a00-xxxx-100gb-s-qsfp28-mmf-active-optical-cable-product-specifications.pdf)
