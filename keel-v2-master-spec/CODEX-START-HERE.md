# Codex 接手指引

Keel 已有可运行的工程驾驶舱及账号／项目工作区，涵盖 CMDB、Kickoff、Topology、Fabric、Provision、Fleet、Flows 和交付验收。各模块当前能力、已验收场景和现场依赖见 [HANDOFF](../HANDOFF.md)。

## 开工前

1. 从用户当前任务确定模块和交付结果，检查 `git status --short --branch` 和最近相关提交。开发约定见 [根目录 AGENTS.md](../AGENTS.md)。
2. 读 [HANDOFF](../HANDOFF.md) 的对应模块和已知边界。从 [模块实现地图](../docs/quality-review/MODULE-IMPLEMENTATION-MAP.md) 定位前后端入口与验收记录。
3. 按下面的路径读取当前改动所需的契约与设计章节。碰到跨模块依赖或文档冲突时打开 [文档权威索引](00-master/DOCUMENT-INDEX-AND-AUTHORITY.md)。

## 按任务定位

| 任务 | 继续阅读 |
| --- | --- |
| 前端页面 | [全局 Design System](01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md)、[Component Stack](01-platform-foundation/COMPONENT-STACK-AND-REUSE.md)、模块设计及实际 API |
| 后端与数据库 | [契约总表](../contracts/README.md)、相关领域设计、[当前迁移](../db/migrations/) 与对应查询 |
| 账号、权限和工作空间 | [项目作用域 ADR](00-master/ADR-PROJECT-WORKSPACE-REQUEST-CONTEXT.md)、[Admin／RBAC](02-login-admin-rbac/ADMIN-UI-AND-API-DETAILS.md)、[身份契约](../contracts/openapi/identity.yaml) |
| CMDB、Fleet 和 Topology | [CMDB 领域模型](04-cmdb/01-domain-model/CANONICAL-CMDB-MODEL.md)、[CMDB 清单](04-cmdb/MANIFEST.json) 与 [Topology 消费和查询](../contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md)。图形交互看 [五工作区设计](10-topology/TOPOLOGY-FIVE-WORKSPACES.md) |
| Kickoff 与 AI 辅助 | [场景设计](05-kickoff/03-scenarios/SCENARIO-SPECIFICATIONS.md)、[Kickoff 契约](../contracts/openapi/kickoff.yaml) 及本任务涉及的领域、识别、规划或 [AI 路由设计](01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md) |
| Fabric、Provision 和 Flows | [Fabric 任务书](Keel-Fabric-Implementation-Taskbook-v2.1.8-complete.md)、[Provision 任务书](Keel-ProvisionTaskbook.md)或 [Flows 执行基线](../contracts/FLOWS-API-BASELINE.md)，结合对应模块的正式契约 |
| 交付验收 | [生命周期比较契约](../contracts/consumption/LIFECYCLE-COMPARISON-CONTRACT.md)、[Validation HTTP](../contracts/openapi/validation.yaml)、[工作台设计](../contracts/design/validation/DELIVERY-WORKBENCH-UX-PROPOSAL.md) |
| 跨模块与质量治理 | [平台工程上下文](00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md)、[工程总览](../docs/quality-review/ENGINEERING-OVERVIEW.md)及 [逐操作契约清单](../docs/quality-review/API-AND-DATA-CONTRACT-INVENTORY.md) |
| 本地运行与验收 | [仓库 README](../README.md)、[开发环境](../infra/dev/README.md)及 HANDOFF 中与当前任务对应的验收链接 |
| 文档维护 | [文档权威索引](00-master/DOCUMENT-INDEX-AND-AUTHORITY.md)、[契约总表](../contracts/README.md)和本模块的入口 |

任务完成后按影响范围核对调用、契约与验收证据，并把当前结果记入 HANDOFF。早期阶段顺序和启动任务供历史查阅。 [Phase 执行与验收](00-master/PHASE-EXECUTION-AND-ACCEPTANCE.md) · [历史 Phase 0 任务](CODEX-PHASE-0-TASK.md)
