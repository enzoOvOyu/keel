# Keel 文档权威索引

从 [根目录 AGENTS.md](../../AGENTS.md) 和 [当前 HANDOFF](../../HANDOFF.md) 的相关章节接手。按任务使用 [START HERE](../CODEX-START-HERE.md) 的最小阅读路径。做跨模块工作时先确认实际入口、依赖与验收证据。 [工程总览](../../docs/quality-review/ENGINEERING-OVERVIEW.md) · [模块实现地图](../../docs/quality-review/MODULE-IMPLEMENTATION-MAP.md)

## 权威与状态

| 用途 | 依据 |
| --- | --- |
| 固定产品和架构决策 | 已接受的 ADR 界定工作空间、项目和作用域等决策。总体边界见 [工程基线](FINAL-ENGINEERING-IMPLEMENTATION-BASELINE.md) 与 [平台工程上下文](PLATFORM-WIDE-ENGINEERING-CONTEXT.md) |
| 正式协议、字段与数据约束 | [契约总表](../../contracts/README.md) 定位唯一正文。HTTP 路径、字段和版本以对应 [OpenAPI](../../contracts/openapi/) 为准。跨模块兼容、权限、Revision 和 Release 见 [API 治理](../../contracts/governance/API-CONTRACT-GOVERNANCE.md)。实现覆盖可从 [操作清单](../../contracts/governance/ACTIVE-MODULE-API-INVENTORY.md) 和 [实测及差异](../../docs/quality-review/API-AND-DATA-CONTRACT-INVENTORY.md) 核对 |
| 全局视觉、各模块专业交互 | [全局 Design System](../01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md) 管理共享交互与视觉，[Component Stack](../01-platform-foundation/COMPONENT-STACK-AND-REUSE.md) 管理组件复用。领域设计明确任务、信息密度与专业表达。实际数据与动作取自当前 API、Schema 和权限 |
| 当前交付、已知缺口与可复现证据 | [HANDOFF](../../HANDOFF.md) 记录当前状态。按模块使用 [QA](../../docs/qa/) 与 [质量治理](../../docs/quality-review/) 中对应范围的证据 |
| 本地运行 | [根目录 README](../../README.md) 和 [开发环境](../../infra/dev/README.md) 提供启动、代理和专项环境入口 |

遇到历史设计与冻结契约的差异时，先定位两边的约束范围及当前实现，再用受影响的实际消费者和验收证据核对。现有依据不足以确定设计或契约上的新决策时，将具体冲突提交给维护者确认。

以下模块为当前实施入口。各模块的已实现操作、外部服务能力与待现场范围随 HANDOFF 更新。

| 领域 | 当前产品或领域设计及维护范围 | 代码、契约与主要消费者 |
| --- | --- | --- |
| 平台 | [技术基础](../01-platform-foundation/TECHNICAL-FOUNDATION.md) 与 [代码约定](../01-platform-foundation/CODE-STANDARDS.md) 界定基础环境和实现方式 | [Go 平台服务](../../services/api/internal/platform/)、[基础 HTTP](../../contracts/openapi/platform.yaml)、[对象存储](../../contracts/design/platform/OBJECT-STORAGE-S3-CONTRACT.md) 与 [日志审计](../../contracts/design/platform/PLATFORM-LOGGING-AND-AUDIT-CONTRACT.md)。为全工作台和领域模块提供运行支撑 |
| 账号、项目及权限 | [工作空间 ADR](ADR-PROJECT-WORKSPACE-REQUEST-CONTEXT.md)、[Admin 与 RBAC](../02-login-admin-rbac/ADMIN-UI-AND-API-DETAILS.md)、[角色规则](../02-login-admin-rbac/ROLE-PERMISSION-BASELINE.md) 与 [项目设计](../03-project/PROJECT-MODULE.md) 覆盖账号、作用域及交付组织 | [工程路由](../../apps/web/src/App.tsx)、[IAM](../../services/api/internal/iam/)、[Project](../../services/api/internal/project/)、[身份 HTTP](../../contracts/openapi/identity.yaml) 与 [项目 HTTP](../../contracts/openapi/project.yaml)。所有工程消费者沿项目授权 |
| CMDB 与 Fleet | [CMDB 清单](../04-cmdb/MANIFEST.json) 定位 Canonical Model、GPU 身份、时态、查询及前端规范。[资产规则](../04-cmdb/01-domain-model/ASSET-AND-MODEL-RULES.md) 统一定义型号与资产边界 | [CMDB 服务](../../services/api/internal/cmdb/)、[CMDB UI](../../apps/web/src/features/cmdb/)、[Fleet](../../apps/web/src/features/fleet/)、[事实 HTTP 正文](../../contracts/openapi/cmdb-facts.yaml) 与 [数据库约束](../../contracts/data/cmdb/CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md)。服务 Kickoff、Topology、Fabric、Provision 与验收 |
| Kickoff | [场景规格](../05-kickoff/03-scenarios/SCENARIO-SPECIFICATIONS.md) 与 [交互规格](../05-kickoff/06-ux/INTERACTION-FLOWS-DETAILED.md) 描述两类开局、工程确认与场景交接。[交互规划任务书](../../Keel-Kickoff-Interactive-Engineering-Taskbook.md) 细化工程输入和生成 | [Kickoff 服务](../../services/api/internal/kickoff/) · [Kickoff UI](../../apps/web/src/features/kickoff/) · [Kickoff HTTP](../../contracts/openapi/kickoff.yaml) · [候选 Schema](../../contracts/schemas/kickoff/) · [交接载荷](../../contracts/schemas/cmdb-consumer-release.schema.json)。场景消费者为 Topology、Fabric、Provision |
| AI 与知识 | [AI Provider 与模型路由](../01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md)、[知识治理](../05-kickoff/04-agent-skill/SKILL-KNOWLEDGE-SOURCES-AND-GOVERNANCE.md) 与 [Skill 编排](../05-kickoff/04-agent-skill/ENGINEERING-AGENT-SKILL.md)。当前授权边界沿 [已接受的项目 ADR](ADR-PROJECT-WORKSPACE-REQUEST-CONTEXT.md#2026-11-12--ai-execution-follows-userproject-permissions) | [平台服务](../../services/api/internal/platform/)、[Kickoff Skill](../../services/api/internal/kickoff/skill/)、[RAGFlow 环境](../../infra/ragflow/README.md) 与 [候选约束](../../contracts/schemas/kickoff/extraction-candidate.schema.json)。模型辅助产出由模块确认 |
| Topology | [五工作区与视觉语义](../10-topology/TOPOLOGY-FIVE-WORKSPACES.md) 和 [实现条款](../10-topology/IMPLEMENTATION-PLAN.md) | [Topology UI](../../apps/web/src/features/topology/) · [CMDB 投影](../../services/api/internal/cmdb/topology_projection.go) · [Topology HTTP](../../contracts/openapi/topology.yaml) · [固定快照和查询](../../contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md) · [机柜消费](../../contracts/consumption/RACK-CONSUMPTION-CONTRACT.md)。读取规划、网络及装机证据 |
| Fabric | [Fabric 任务书](../Keel-Fabric-Implementation-Taskbook-v2.1.8-complete.md) 与 [工作台设计](../09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md) 覆盖网络纳管、编制、执行与交付 | [Fabric 服务](../../services/api/internal/fabric/) · [Fabric UI](../../apps/web/src/features/fabric/) · [Fabric HTTP](../../contracts/openapi/fabric.yaml) · [网络输入](../../contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md) · [实施基线](../../contracts/FABRIC-API-BASELINE.md)。消费 Kickoff 发布，使用 Flows 并向 CMDB 回写实际事实 |
| Provision | [Provision 任务书](../Keel-ProvisionTaskbook.md) 涵盖固定装机输入、PXE、回采及硬件能力验证 | [Provision 服务](../../services/api/internal/provision/) · [Provision UI](../../apps/web/src/features/provision/) · [Provision HTTP](../../contracts/openapi/provision.yaml) · [现场启动配置](../../infra/dev/README.md#provision-pxe-与实际回采)。回写 CMDB，提供实际 Revision 供 Topology、Fleet、验收读取 |
| Flows / Kestra | [Flows 当前基线](../../contracts/FLOWS-API-BASELINE.md) 记录工作台、脚本及逐目标执行记录边界 | [Flows 服务](../../services/api/internal/flows/) · [Flows UI](../../apps/web/src/features/flows/) · [Flows HTTP](../../contracts/openapi/flows.yaml) · [运行环境](../../infra/dev/flows-runtime/README.md)。Fabric、Provision 与验收调用共享执行面 |
| 交付验收 | [工作台设计](../../contracts/design/validation/DELIVERY-WORKBENCH-UX-PROPOSAL.md) 界定比较、测量、复检及签收 | [生命周期服务](../../services/api/internal/lifecycle/) · [Validation UI](../../apps/web/src/features/validation/) · [Validation HTTP](../../contracts/openapi/validation.yaml) · [比较消费契约](../../contracts/consumption/LIFECYCLE-COMPARISON-CONTRACT.md)。按固定范围消费 CMDB 与交付证据 |

## 历史、参考与兼容入口

- **HISTORICAL**　[原阶段验收顺序](PHASE-EXECUTION-AND-ACCEPTANCE.md)、[Phase 0 初始任务](../CODEX-PHASE-0-TASK.md)、[早期实施计划](GREENFIELD-IMPLEMENTATION-PLAN.md) 与 [设计审查记录](FINAL-ENGINEERING-REVIEW.md) 保留当时的约束、里程碑和依赖来源。当前后续开发沿 [HANDOFF](../../HANDOFF.md)。
- **REFERENCE**　原 [Kestra 接入设计](../09-future-modules/KESTRA-ADOPTION-AND-INTEGRATION.md)、[Provision 产品简述](../09-future-modules/PROVISION-PRODUCT-DESIGN-BRIEF.md) 与 [Fabric 详细技术参考](../09-future-modules/FABRIC-DETAILED-REQUIREMENTS-REFERENCE.md) 保存原设计边界和工程资料。当前实现范围见上表。
- **REFERENCE**　[行业与迁移参考](../07-reference-and-migration/) 及各模块原始字段、旧原型和来源样本供追溯。现有测试中使用的模拟证据与现场证据分别标记。
- **SUPERSEDED**　[早期 UI/UX 导航](../01-platform-foundation/DESIGN-SYSTEM-AND-UIUX.md) 指向全局 Design System。[Kickoff 资产规则旧入口](../05-kickoff/01-domain-model/ASSET-AND-MODEL-RULES.md) 指向 CMDB。
- **COMPATIBILITY**　[原契约目录入口](../contracts/openapi/README.md) 与其他旧路径按 [迁移对照表](../../contracts/RELOCATION-MAP.json) 指向根目录 `contracts/`。正式契约在根目录维护，兼容入口和生成产物由生成脚本同步。
