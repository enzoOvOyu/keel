# Keel V2 Bilingual Terminology Glossary

| 中文 | Canonical English | Usage |
|---|---|---|
| 资产 | Asset | 统一资产身份 |
| 设备 | Device | 可管理设备实例 |
| 型号 | Product Model | 产品型号 |
| 型号变体 | Model Variant | SXM/PCIe 等形态 |
| 型号修订 | Model Revision | 型号模板版本 |
| 硬件组件 | Hardware Component | GPU/NIC/CPU 等实例 |
| 槽位 | Hardware Slot | 可安装位置 |
| 规划事实 | Planned | 工程规划值 |
| 预期事实 | Expected | 型号模板推导值 |
| 实际观测 | Observed | 设备发现/现场值 |
| 已验证 | Verified | 经验证的事实 |
| 带内管理 | In-band Management | 业务/集群可达管理网络 |
| 带外管理 | Out-of-Band Management (OOB) | 独立管理访问网络 |
| 计算网络 | Compute Fabric | GPU 节点互联网络 |
| 存储网络 | Storage Fabric | 节点与存储互联 |
| 租户接入网络 | Tenant Access Network (TAN) | 北南向/前端接入用途 |
| 集群互联网络 | Cluster Interconnect Network (CIN) | GPU 集群东西向网络 |
| 安全管理网络 | Secure Management Network (SMN) | 参考特定平台的管理网络 |
| 端接点 | Termination Point | 网络拓扑端点 |
| 物理连接 | Physical Connection | 线缆端接事实 |
| 机柜落位 | Rack Placement | 设备在机柜的位置 |
| 场景就绪 | Scenario Readiness | 场景数据门禁状态 |
| 发布快照 | Release Snapshot | 不可变下游消费版本 |
| 例外项 | Exception | 需要人工处理的差异 |
| 设备组 | Device Group | 相同配置继承对象组 |
| 型号继承 | Model Inheritance | 从型号模板解析预期值 |
| 配置继承 | Configuration Inheritance | 从 Profile 解析目标配置 |

注意：TAN、CIN、SMN 是 NVIDIA NCP 参考架构中的网络命名，不能强制所有客户项目使用这些名称。Keel 通用模型以 network_purpose + technology + project-defined label 表达。
