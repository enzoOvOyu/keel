# Keel V2 Master Specification

**Version 1.6.0 · Greenfield · 2026-11-05**

本包是 Keel V2 唯一总规范。新建代码、新建数据库 Schema、新建前端；不读取、复制或 Review 旧实现代码。旧需求、字段清单、Topology 源文档和 GPU 官方资料只作为业务证据。

## 1. 产品范围与路线

### 当前建设
1. Platform Foundation：Global Design System、技术基础、API 契约、i18n。
2. Login / Authentication。
3. Admin / RBAC。
4. Project / Deployment。
5. CMDB：完整 GPU 数据中心资产与关系底座。
6. Kickoff：低交互工程资料导入、资产规则、拓扑/网络/装机准备和发布。
7. Topology：五个专业工作区，位于 CMDB/Kickoff 之后、Fabric 之前。

### Topology 完成后的下一阶段
1. **Auto Jobs / Kestra Foundation**：先采用 Kestra 建立执行平台基座。Keel 只开发业务任务目录、权限、调用适配、状态/日志/结果映射，不自研 scheduler/worker/SSH/Flow runtime。
2. **Fabric**：Kestra 基础验收后，按已有完整产品设计 `09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md` 实施。
3. **Provision**：Kestra 基础验收后，完成独立详细产品/UI/API 设计，再实施；Kickoff 已有上游输入契约。

Fabric/Provision 的产品设计细化可以在 Topology 阶段提前并行，但执行相关实现以 Kestra 基础完成为前置条件。

### 后续独立阶段
Validation、Fleet、Monitor、Issues、Flows。其职责边界已定义，但不提前实现业务功能。

## 2. 平台级最高规范（所有模块必须遵循）

1. `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md`：完整 GPU 数据中心工程上下文和模块数据所有权。
2. `00-master/MODULE-TRACEABILITY-MATRIX.md`：设备/网络/数据/模块覆盖矩阵。
3. `00-master/PRODUCT-READINESS-AND-OPEN-DECISIONS.md`：实施前置条件和未决决策唯一登记表。
4. `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`：全局 UI/UX 唯一权威。
5. `01-platform-foundation/COMPONENT-STACK-AND-REUSE.md`：成熟组件库选型和禁止重复造轮子。
6. `01-platform-foundation/TECH-STACK-DECISIONS.md`：前后端技术选型。
7. `01-platform-foundation/CODE-STANDARDS.md`：解耦、中文注释、OpenAPI、中英双语和测试规范。
8. `01-platform-foundation/BILINGUAL-GLOSSARY.md`：中英术语。

模块文档只能细化自己的业务内容，不得改变上述全局契约。

## 3. 唯一数据权威

- Login：认证和会话。
- Admin/RBAC：用户、角色、权限与授权。
- Project：项目、Deployment、成员和业务上下文。
- CMDB：资产身份、型号、硬件组成、接口/端口、机柜位置、物理连接的唯一权威。
- Kickoff：文件导入、候选识别、资产规则调用、异常核查、三场景补录和不可变发布。
- Topology：CMDB/Kickoff 数据的专业可视化和查询；不创建第二资产事实库。
- Fabric：网络 Blueprint/Intent、ZTP、配置编译、变更控制和网络 Assurance。
- Provision：OS/PXE/驱动/BIOS/固件安装计划、执行结果和安装验收。
- Kestra：通用执行运行时；Fabric/Provision 通过 Keel Adapter 调用。

CMDB 与 Kickoff 共享唯一 Canonical Engineering Data Model。资产规则只在 CMDB 定义，Kickoff 调用，不维护第二份规则。

## 4. 核心交付原则

- 平台覆盖 GPU Compute、GB200/GB300 Rack Scale、普通存储/管理/控制节点、带内/带外交换机及配套基础设施。
- 设备类型、设备角色、网络用途、网络技术、协议分离建模。
- 规划/预期/实际/验证事实分离。
- Kickoff 网络补录主要是 IP 规划导入和接口匹配；Fabric 拥有网络意图。
- Kickoff 装机补录采用型号/兼容性/项目 Profile 继承和设备例外；Provision 负责实际安装。
- Topology 先范围聚合、再局部展开；所有图形关系可追溯原始事实；布局不写回数据。
- 机柜 2D 是工程主视图；3D 是可选 P2 增强。
- 不引入没有真实消费者的实体、页面、服务、中间件或复杂框架。

## 5. Codex 必读顺序

1. 本 README。
2. `00-master/PRODUCT-READINESS-AND-OPEN-DECISIONS.md`。
3. `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`。
4. `01-platform-foundation/COMPONENT-STACK-AND-REUSE.md`。
5. `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md`。
6. 当前任务对应模块的详细文档。
7. `00-master/GREENFIELD-IMPLEMENTATION-PLAN.md`。

不要求每个任务重复阅读全包。遇到跨模块改动时，必须检查 Traceability Matrix 和 API Contract Governance。

## 6. 核心设计文档索引

- Platform/Login/Admin/Project：`01-platform-foundation/`、`02-login-admin-rbac/`、`03-project/`
- CMDB：`04-cmdb/`
- Kickoff：`05-kickoff/`
- Shared contracts：`06-shared-contracts/`
- Topology：`10-topology/`
- Fabric：`09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md`
- Provision：`09-future-modules/PROVISION-PRODUCT-DESIGN-BRIEF.md`
- Kestra：`09-future-modules/KESTRA-ADOPTION-AND-INTEGRATION.md`
- Source documents and standards：`07-reference-and-migration/`、`references/`

## 7. 实施纪律

- 按 `GREENFIELD-IMPLEMENTATION-PLAN.md` 阶段交付完整垂直切片。
- 所有基础 UI 直接采用 `COMPONENT-STACK-AND-REUSE.md` 中选定的成熟组件；禁止手写基础控件、表格引擎、图形引擎、表单引擎或 3D 引擎。
- OpenAPI 3.1 是 API 唯一契约；契约先于 Handler 和前端 Client。
- zh-CN/en-US 双语；所有用户可见文案使用 i18n。
- 大型复杂模块使用适量中文注释，解释业务约束和关键算法，不逐行注释。
- 不全仓库无差别 Review，不继承旧代码结构，不过度抽象/拆分/测试。
- 所有按钮必须有真实行为；禁止假成功、假业务数据和无消费者页面。
- 未决决策见 `PRODUCT-READINESS-AND-OPEN-DECISIONS.md`；Codex 不得擅自猜测填补。


## Document conflict and supersession rule

This Master Specification has accumulated detailed earlier module documents. The latest platform-wide decisions in:
- `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md`
- `00-master/ADR-KEEL-V2-002-CONTINUOUS-ENGINEERING-DATA.md`
- `00-master/SCOPE-AND-ARCHITECTURE.md`

supersede any older paragraph that conflicts with continuous CMDB enrichment, Topology's three-stage lifecycle, the Kickoff Fabric/IPAM entry, interactive Fabric, discovery-driven Provision, multi-tenant Admin or Kestra adoption.

Do not delete detailed historical module requirements merely because the platform boundary changed; reconcile them with these authoritative decisions. If a specific old requirement cannot be reconciled, record an ADR rather than silently choosing one.


## Additional authoritative clarifications
- IPAM is resolved: CMDB/platform data domain owns the only writable IPAM service; Kickoff Fabric tab is the user-facing import/write entry; Fabric consumes the published release.
- Admin's tenant management, switchable SSO/OIDC, global configuration, audit log, platform log viewer and S3 storage settings are current-phase scope.
- MinIO is the development S3 backend; business modules use S3-compatible storage abstraction only.
- The newer Fabric workbench document defines the interaction model. `09-future-modules/FABRIC-DETAILED-REQUIREMENTS-REFERENCE.md` preserves the detailed original Fabric technical requirements; consult both, with the interactive-workbench document taking precedence on UX and workflow.


## Codex execution entrypoint
Start from `CODEX-START-HERE.md`. All APIs use `/api/v1`; OpenAPI 3.1 is the single source of truth. This file resolves the implementation order and points to the relevant detailed documents.


Machine-readable OpenAPI YAML is a Phase 0 deliverable generated from the Markdown contracts before endpoint implementation. The package intentionally does not pretend that prose examples are already executable OpenAPI specifications.


## GPU CMDB architecture extension (V1.9)
The CMDB is extended from a conventional asset catalog to a GPU-aware federated identity and temporal relationship layer. Read:
- `04-cmdb/08-gpu-identity/GPU-CMDB-IDENTITY-AND-RECONCILIATION.md`
- `04-cmdb/09-temporal-graph/GPU-CMDB-TEMPORAL-GRAPH-AND-EVENTS.md`
- `04-cmdb/10-authority/GPU-CMDB-DATA-AUTHORITY-MATRIX.md`
- `04-cmdb/11-query-model/GPU-CMDB-DECISION-QUERY-CATALOG.md`
- `04-cmdb/12-implementation/GPU-CMDB-IMPLEMENTATION-ROADMAP.md`

These refine the existing CMDB model; they do not move high-frequency telemetry or scheduler control into CMDB.


## Final engineering review (V1.9.2)
Read `00-master/FINAL-ENGINEERING-REVIEW.md` for the final review findings, corrected contradictions, active module readiness and phase acceptance gates. Read `06-shared-contracts/ACTIVE-MODULE-API-INVENTORY.md` and `02-login-admin-rbac/ADMIN-UI-AND-API-DETAILS.md` for endpoint and Admin UI coverage.


## V2.1 final implementation baseline
For Codex, start with `CODEX-START-HERE.md`, then `00-master/DOCUMENT-INDEX-AND-AUTHORITY.md`, `FINAL-ENGINEERING-IMPLEMENTATION-BASELINE.md` and `PHASE-EXECUTION-AND-ACCEPTANCE.md`. The new database, frontend and phase documents turn the architecture into executable work packages without adding product modules.


V2.1 runtime detail: `01-platform-foundation/PLATFORM-LOGGING-AND-AUDIT-CONTRACT.md` defines the development Loki log backend and PostgreSQL audit separation. `04-cmdb/13-database/CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md` defines logical CMDB tables/constraints.


## Final implementation baseline V2.1.5
Use `CODEX-START-HERE.md` and `00-master/DOCUMENT-INDEX-AND-AUTHORITY.md` as the entrypoints. `00-master/FINAL-ENGINEERING-REVIEW.md` is the final gate. Do not treat prior review summaries or reference documents as new feature requirements. No more architecture expansion before Phase 0; use ADRs only for demonstrated gaps.

## Final dependency closure — Kickoff Skill and AI Provider
- Skill knowledge source and Knowledge Pack: `05-kickoff/04-agent-skill/SKILL-KNOWLEDGE-SOURCES-AND-GOVERNANCE.md`.
- Shared provider/model Admin and AI Gateway: `01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md`.
- ADR: `00-master/ADR-KEEL-V2-005-KICKOFF-SKILL-KNOWLEDGE-AND-AI-GATEWAY.md`.
- Build provider configuration/gateway in Phase 1; integrate Skill in Phase 4.


## Final dependency freeze (V2.1.7)
The final dependency register is `00-master/PRODUCT-READINESS-AND-OPEN-DECISIONS.md`. Kickoff AI dependencies are split deliberately: Phase 1 provides SecretStore, Admin Provider/Model routing and AIGateway; Phase 4 provides ClamAV/parser, explicit official-source ingestion, Knowledge Pack and Go EngineeringSkillRunner. No separate Knowledge Center, Agent framework, OCR service or model tool-calling is introduced.


**Final frozen baseline:** V2.1.7. Do not create additional architecture documents. Resolve future changes by editing the relevant authoritative document and recording an ADR only when a real implementation acceptance case requires it.


**Final dependency freeze: V2.1.7.** The only dependency register is `00-master/PRODUCT-READINESS-AND-OPEN-DECISIONS.md`. Provider/Gateway is Phase 1; Knowledge Pack and SkillRunner are Phase 4. No further architecture documents are required.
