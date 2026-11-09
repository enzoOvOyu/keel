# Keel CMDB V2 — GPU Infrastructure Engineering CMDB

**版本：1.0.0 | 日期：2026-11-05 | 状态：实施设计基线**

## 目标

将 CMDB 升级为 Keel 全平台统一的 GPU 工程资产和关系数据底座。后端重点解决资产身份、型号继承、GPU 硬件组成、接口/端口、物理连接、位置关系、数据来源、读写性能和稳定 API；前端提供高密度、可理解、低操作成本的资产管理体验。

CMDB 是独立产品能力，不是 Kickoff 的子页面。Kickoff 负责导入、识别、补录、场景准备；CMDB 负责正式资产事实和关系的权威管理；Topology 负责本次建设的五个拓扑专业视图；Fabric 在 Topology 后建设并负责网络意图和实施；Provision 在 Topology 后建设并负责装机配置与实施；Kestra 是共享执行基座。

## 产品边界（必须遵守）

CMDB 应建设：
- 统一资产身份与资产生命周期。
- 厂商/型号/变体/型号修订和规格模板。
- 服务器、GPU、CPU、内存、NIC、DPU、HCA、NVSwitch、存储、电源等硬件组成。
- Interface、Port、Transceiver、Cable、Connection 等工程关系。
- Rack/Placement 的权威数据服务；机柜图形编辑和专业拓扑视图继续由既有 Topology 提供。
- 资产 360 视图、资产查询、型号目录、组件和关系管理。
- 来源、历史、审计、受控批量导入/更新 API。

CMDB 不重建：
- Kickoff 的智能资料导入与三场景补录。
- 独立数据质量中心。
- 独立变更管理中心。
- Agent 聊天工作台和 Engineering Skill。
- 可视化规则编辑器。
- 复杂工作流编排器。
- 已完成的 Global Topology、Network Architecture、Physical Cabling、Link Tracing、Rack Detail 页面及其图形编辑器。
- Fabric 网络配置编排和 ZTP。
- Provision 装机执行。
- Auto Jobs 执行引擎。
- Monitor 遥测和告警中心。

CMDB 可以提供必要的资产规则和数据校验服务，但不因此建设独立规则产品。

## 关键设计原则

1. **一个资产身份**：内部 UUID 稳定；SN、hostname、MAC、IP、Rack/U 均不是内部主键。
2. **一个权威数据所有者**：每个业务事实只有一个权威写入域；其他模块引用。
3. **型号继承而非复制**：型号模板提供 expected 结构，实例记录 observed 结构。
4. **事实状态分离**：planned / expected / observed / verified 不覆盖。
5. **关系是一等数据**：设备、组件、接口、端口、线缆、位置和电源关系必须结构化。
6. **前端不是 CRUD 堆砌**：以资产列表、资产 360、型号目录、关系管理为主，图形拓扑继续复用既有 Topology。
7. **性能从模型开始**：避免 N+1、逐行 ORM、全量关系装载和无边界 JSONB。
8. **模块化单体优先**：Go + PostgreSQL；不因“先进”而拆微服务或引入图数据库。
9. **兼容优先于推倒**：新模型通过适配层兼容现有五个 Topology 消费页面。
10. **真实闭环**：资产创建/导入→型号绑定→结构展开→关系→查询→下游消费→变更可追溯。

## 文档索引

| 文件 | 内容 |
|---|---|
| `00-overview/PRODUCT-AND-SCOPE.md` | 产品定位、模块边界、信息架构 |
| `01-domain-model/CANONICAL-CMDB-MODEL.md` | 核心实体、关系、GPU 资产建模 |
| `02-backend/BACKEND-ARCHITECTURE.md` | Go、PostgreSQL、读写、性能、安全 |
| `03-frontend/CMDB-UI-UX-SPEC.md` | IA、视觉规范、页面、交互、状态 |
| `04-api/API-CONTRACTS.md` | API、分页、批量、查询和集成契约 |
| `05-migration/MIGRATION-AND-COMPATIBILITY.md` | 旧字段映射、兼容、迁移、回滚 |
| `06-implementation/IMPLEMENTATION-PLAN.md` | 分阶段开发和验收 |
| `references/STANDARDS-AND-SOURCES.md` | 公开标准与 GPU 厂商资料 |
| `references/legacy-field-mapping.csv` | 现有 Topology 字段初步映射 |

## Codex 开始方式

本项目是 Greenfield CMDB V2：新建代码、新建数据库 Schema 和新前端，不读取或 Review 旧实现代码。旧 CSV/字段清单和已确认业务需求只作为业务证据；如需保留历史资产数据，后续通过受控数据导出/导入迁移，不复用旧代码结构。先冻结 Canonical Model、API Contract 和 UI 契约，再按 `06-implementation/IMPLEMENTATION-PLAN.md` 实施。

本设计是目标标准；具体数据库迁移和 API 路径必须先对照当前代码确认。禁止假定旧字段的真实存储位置与消费投影完全一致。
