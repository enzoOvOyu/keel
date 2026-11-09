# ADR-CMDB-001：CMDB V2 产品与架构边界

- 状态：Proposed
- 日期：2026-11-05

## 决策
CMDB 升级为 Keel 统一 GPU 工程资产和关系数据底座。采用 Go 模块化单体 + PostgreSQL；核心实体结构化存储；按需提供列表和 360 读取投影；不首期引入图数据库或微服务。

## 产品边界
CMDB 独立建设资产、型号、组件、接口、端口、连接、位置和资产详情管理。Kickoff、Topology、Fabric、Provision、Auto Jobs、Monitor 等保持各自职责。CMDB 不重复实现这些模块的工作流和专业图形界面。

## 前端决策
四个一级入口：资产总览、资产清单、型号目录、关系与位置。资产 360 是核心详情体验。既有五个 Topology 页面继续承担专业拓扑与机柜图形交互。

## 数据决策
内部 Asset UUID 稳定；型号模板生成 expected 结构；设备发现产生 observed；事实状态分离。MAC 属于接口，IP 属于 IPAM 分配关系，位置属于 RackPlacement，物理连接属于 Connection。

## 后果
先做定向审计和数据契约冻结，再做领域服务和前端；旧 API 通过兼容投影逐步迁移。只有性能证据证明 PostgreSQL 关系模型不足时，才评估图数据库。
