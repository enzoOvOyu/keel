# 10. 验收与测试标准

## 1. 验收原则

- 以真实 Schema 和真实 API 为准；Mock 只用于 UI 单测/开发。
- 验收业务正确性、数据一致性和最少人工操作，不只看页面完成度。
- 所有测试必须可重复，数据集脱敏且版本固定。
- 不用单一导入总耗时掩盖慢阶段。

## 2. 产品场景验收

### 场景 A：多源基础资料
给项目导入设备清单、Rack Inventory、P2P、型号资料。验证：
- 非标准表头识别。
- 多 Sheet 多意图。
- 设备名称不同但有 SN/外部 ID 时正确匹配。
- 无 SN 规划资产可建立。
- 型号继承与实例事实分离。
- 端接端点可解析。
- 原始单元格证据可定位。
- 重复文件/重复批次幂等。
- 未出现设备不自动删除。

### 场景 B：IP Plan
导入不同格式 IP 表。验证：
- IPv4/IPv6、CIDR、Subnet。
- SN/资产 ID/设备名/接口名/MAC 匹配。
- 规划接口无 MAC 时可预留。
- 重复 IP、网段外 IP、保留地址、错误网关被识别。
- Anycast/VRRP 等合法共享地址例外可显式表达。
- 并发分配不会产生重复有效分配。

### 场景 C：装机模板
为 H200 HGX、H200 NVL、B200/B300 不同硬件 profile 配置项目模板。验证：
- 型号变体区分。
- 设备组继承。
- 设备例外覆盖。
- Image digest 固定。
- Driver/Firmware/OS 兼容性 unknown 不被自动标成 pass。
- PXE 依赖网络正确引用。
- 目标配置与执行结果分离。

### 场景 D：GPU Rack Scale
GB200/GB300 NVL72：RackScaleSystem、ComputeTray、NVLinkSwitchTray、PowerShelf、OOB、Ethernet/IB 组件。验证不把 NVL72 作为普通单台 Server；组件、连接、供电和身份可分层表达。数量/功耗以具体官方 BOM 和配置 revision 为准。

## 3. 五个拓扑页面验收

- Global Topology：全局统计不受分页/局部加载影响；节点可稳定展开。
- Network Architecture：区分物理和逻辑链路、网络层级和技术类型。
- Physical Cabling：Cable 两端、Connector、Media、Transceiver、Breakout 关系准确。
- Link Tracing：方向、环路、最大深度、断点、路径层级和权限正确。
- Rack Detail：U 位冲突、Front/Rear、实际尺寸、组件和电力摘要正确；UI 坐标不冒充物理坐标。

## 4. 数据一致性

- 同一物理资产在各场景只有一个 Asset ID。
- SN/外部身份冲突不被静默合并。
- Planned/Expected/Observed/Verified 并存。
- 规划端接不被标记为 Verified。
- IP 绑定到接口/规划接口，而非只绑定 Server。
- 删除/退役保留历史和引用完整性。
- 发布 Snapshot 不随后续 CMDB 更新而变化。
- 只使受影响 Release stale。
- 投影可从权威事实重建。

## 5. 性能基准

先在目标部署环境建立当前基线，再设定 SLA。测试数据建议：10k Asset、100k Component、100k TerminationPoint、50k PhysicalConnection、50k IPAssignment、1k Rack；另做 GB200/GB300 Rack Scale 真实结构数据集。

分别测量：文件解析、AI 提取、标准化、身份匹配、关系构建、规则校验、批量 commit、projection refresh、Rack Detail、Global Topology、Link Trace、Network Projection。

报告 P50/P95/P99、吞吐、DB round trip、锁等待、内存峰值、失败率、重试后幂等性。未经测试不得宣称 10k/50k 具体秒数已达标。

## 6. 安全和权限

- Project scope 强制后端授权，不能只靠前端过滤。
- Agent 工具按用户权限执行。
- 文件内容视为不可信数据，防 prompt injection。
- Secret 不进入模型上下文和普通 CMDB 字段。
- 批量操作审计操作者、对象、前后值、原因、来源。
- 发布、资产绑定、身份变更、删除/退役按权限控制。

## 7. 回归与测试范围

- Unit：Normalizer、Resolver、IPAM、Placement、Compatibility、Readiness。
- Contract：JSON Schema、API、事件、消费者兼容。
- Integration：PostgreSQL 约束、事务、Outbox、Projection。
- E2E：上传 -> 核查 -> 入库 -> 场景补录 -> 发布 -> 下游消费。
- Migration：旧数据映射、计数对账、关系完整性、回滚。
- Load：大规模批量导入、并发 IP 分配、链路遍历。

不做无关全仓库测试；每次变更执行受影响模块测试和必要的契约/集成测试。

## 8. 发布阻断条件

出现以下任一情况禁止切换：
- 资产身份重复或无法解释的丢失。
- Cable endpoint 引用断裂。
- IP 有效分配冲突。
- 规划数据被错误迁移为实际/验证数据。
- 下游消费者契约失败。
- Release snapshot 可被后续数据修改。
- 无法恢复失败导入或无法回滚。
- 权限绕过或 Secret 泄漏。


## 9. 低交互验收

- 用脱敏且有人工标注的真实文件集测量每千条记录人工动作数、人工修正率、批量操作比例。
- 分开统计字段/实体/关系准确率和错误自动接受率；不能只报总体识别准确率。
- 成功记录默认不进入逐条审核；冲突/高风险记录必须进入聚合审核。
- 对同一表头映射确认后，后续相似文件可复用 Mapping Profile。
- 64 台同型号服务器的相同装机配置应通过模板/设备组一次应用，而不是逐台填表。
- 网络 IP 表应支持批量匹配、批量分配、异常分组；MAC 缺失不应强制逐条人工补录。

## 10. 任务恢复和故障注入

测试上传中断、解析 worker 重启、AI provider 超时、单 chunk schema 失败、数据库事务失败、提交后 Outbox 暂时不可用、投影刷新失败、SSE 断连、并发修改 revision 冲突、重复提交和消费者重复接收。验证任务状态真实、可恢复、幂等且不丢证据。

## 11. 性能和交互指标

详细性能测试见 `09-performance/PERFORMANCE-ENGINEERING.md`。详细低交互流程及验收指标见 `06-ux/INTERACTION-FLOWS-DETAILED.md`。
