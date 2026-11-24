## 当前后端契约版本

当前模块版本以各正式 OpenAPI 的 `info.version` 和生成的 [契约版本总表](contracts/README.md#1-正式-http-契约) 为准。下方带日期的版本是对应阶段的验收或冻结锚点。修改正式契约后用 `./scripts/generate.sh` 同步 CMDB 兼容入口并生成客户端。

## Topology 快照查看增量（2026-11-16）

当前用户授权基线：CMDB **1.5.0**、Kickoff **1.11.0**、Topology HTTP仍 **1.6.1**。五工作区共用只读快照切换，默认场景绑定版本，可查看授权项目历史/未发布快照并返回当前。新GET /cmdb/revisions只列分页摘要；Release仍归Kickoff，原列表按精确cmdb_revision_id查询。切换清旧Release/member/cursor/对象/组与return_to，按同一新Revision读取，不改场景绑定/工程事实/发布、不重绘画布、不开放未来周期。唯一消费增量在contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md §20及HANDOFF；下方旧版本为历史锚点。

## 交付阶段消费状态冻结（2026-11-16）

当前用户批准兼容基线：CMDB **1.4.1**、Topology **1.6.1**；字段/枚举/操作不变。共享状态规则唯一正文为 `contracts/governance/API-CONTRACT-GOVERNANCE.md` §14，Topology消费§19、Fabric输入§10与当前HANDOFF为入口。生命周期不是采购到投产的交付准入链；Planning可直接消费已确认固定Revision事实，型号Expected独立辅助，Observed/Verified不能覆盖规划。Connection可引用同快照已发现Port身份，保留各自事实层；unverified不等于待审批。消费者按具体操作判断缺项，不新增CMDB总就绪状态。运维变更保留身份与历史，未来生产者未交付不伪造实际周期；本次不授权运维功能或重绘页面。以下旧版本为历史锚点。

## 交互式 NVL72 当前兼容基线（2026-11-16）

当前用户授权增量：CMDB **1.4.0**、Kickoff **1.10.0**、Rack消费 **0.4.0/599字段**；Topology HTTP保持 **1.6.0**。以下旧归档/冻结段落版本是历史锚点，当前增量以本节及HANDOFF置顶为准。

- 先读HANDOFF“交互式开局 NVL72 独立建模整改”，原交互任务书的同名整改节；契约唯一正文仍在contracts/，消费见Topology§18/Rack§14.3。
- 平台每计算组单选，精确Model Revision决定设备类型；rack_scale_system占独立Planning位置，assembly_templates生成子资产，父ID/模板路径固定版本捕获。不得退回普通server U位分配或把根型号绑定每个托盘。
- 外联按明确成员端口和external_network_purposes；内部工厂连接不是现场采购。Expected不等于Physical，父链只提供明确Rack上下文，未知内部U位/几何/最大功耗不能猜；资料开局主体及Topology冻结视觉不因本次整改重写。
- 真正缺少的型号资料、内部端接与未来实际发现沿原契约登记，不扩张为入库门禁；实际发布配置/官方来源和验收回执见04-cmdb/catalog-seed/rack-scale-configurations.json、docs/qa/kickoff-rack-scale/。



## 契约统一入口与当前收口（2026-11-16）

- 这是当前已实施工程的继续开发基线，以当前HANDOFF和本节入口为准；不得因历史Greenfield字样、旧契约路径或旧阶段记录重启Phase 0。
- 所有正式契约正文统一在仓库根目录`contracts/`，从`contracts/README.md`进入；迁移清单`contracts/RELOCATION-MAP.json`。设计包旧Markdown仅指引，机器文件仅兼容引用/链接，不得在旧位置新建正文。
- HTTP从`contracts/openapi/openapi.yaml`聚合。CMDB保留原`contracts/openapi/cmdb.yaml`引用入口，唯一事实正文为`contracts/openapi/cmdb-facts.yaml`；Kickoff1.9.0、Topology1.6.0、Flows2.2.0。此次路径整理没有改变任何wire版本/业务语义。
- 共享消费从`contracts/consumption/`读取；Rack0.3.0及585行字段字典、Topology消费§12–17/Room扩展§14.2；治理/清单在`contracts/governance/`，Schema在`contracts/schemas/`，原API/存储/审计设计契约在`contracts/design/`，数据库约束在`contracts/data/`。
- `scripts/check-contract-layout.py`核对唯一位置/兼容引用/Skill嵌入副本；`scripts/check-generated.sh`沿原工具链生成并核对漂移。具体真实收口结果见`contracts/BASELINE-VERIFICATION.json`和当前HANDOFF。未来生产者、待实施设计与生产SLO不因归档变为已完成。

# Keel V2 — Agent Instructions

1. This is a Greenfield project. Do not inspect, port, copy or review old implementation code.
2. Before work, read `CODEX-START-HERE.md`; then read only the active phase and module documents.
3. Authority order: accepted ADRs -> `FINAL-ENGINEERING-IMPLEMENTATION-BASELINE.md` -> `PLATFORM-WIDE-ENGINEERING-CONTEXT.md` -> `PHASE-EXECUTION-AND-ACCEPTANCE.md` -> API/Design System contracts -> module details -> reference material.
4. Do not reopen frozen decisions or add product modules. Record genuinely new architecture decisions as ADRs.
5. OpenAPI 3.1 is the API source of truth. Use `/api/v1`, snake_case JSON, UTC timestamps and cursor pagination. Generate frontend types/client from OpenAPI.
6. Use Go modular monolith, PostgreSQL, S3-compatible storage (MinIO in development), React/TypeScript/Vite and the selected shadcn/TanStack stack. Do not add competing libraries or infrastructure without an ADR.
7. Enforce tenant/project/deployment authorization server-side. Never trust client-supplied tenant scope.
8. CMDB is canonical for CI identity and engineering facts. Preserve planned/expected/observed/verified; use immutable releases and provenance.
9. Kickoff uses a bounded PostgreSQL worker for import jobs only. Kestra is the later infrastructure execution runtime.
10. Build one vertical slice at a time. Avoid broad reviews, over-abstraction, over-splitting and excessive tests. Test domain invariants and critical paths.
11. Do not fake unsupported hardware behavior. Show unknown/unsupported/stale states honestly.
12. At task end report changed files, contract/schema changes, focused tests, limitations and next step.



13. Follow `PRODUCT-READINESS-AND-OPEN-DECISIONS.md` for all phase dependencies; do not guess or silently replace missing services.
14. SecretStore V1 is encrypted PostgreSQL/AES-256-GCM with injected master key; no required Vault service.
15. Kickoff uses ClamAV before parsing, fixed V1 file-format support and no OCR. AI Provider/Gateway is Phase 1; Knowledge Pack + Go SkillRunner is Phase 4.
16. No model tool calling or autonomous Agent framework. The Go SkillRunner orchestrates internal services; model output is schema-constrained candidate JSON only.
17. Global official knowledge sources require explicit upload/scan/review/approval. Project files stay tenant/project scoped and must never be added to the global Knowledge Pack.

18. For every UI task, follow the three-layer design authority: `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md` (global visual/shared interactions) -> active module UX spec (domain workflow/information density/visual grammar) -> API/schema/permission contract (real fields/actions). Never substitute generic CRUD templates for Kickoff, CMDB or Topology.
19. Before coding a page, map user/task, objects, field categories, actions/preconditions, APIs/permission codes, states, failure recovery and acceptance. If the authoritative contract is missing, report the gap; do not invent UI fields or actions.
20. Kickoff is process-driven and exception-first; CMDB is a high-density identity/data workbench; Topology has five distinct visual grammars. Preserve these differences while sharing global tokens and components.
21. Every UI-bearing phase must pass business correctness, information expression, interaction efficiency and real-browser verification. Screenshots alone or component reuse alone do not count as acceptance.
22. Do not create another global design-system document. `KEEL-GLOBAL-DESIGN-SYSTEM.md` is the sole global UI/UX authority; `DESIGN-SYSTEM-AND-UIUX.md` is navigation-only/superseded.
23. All modules must inherit the global Design System, shared CSS tokens and official shared components. Never define a second visual system or duplicate base controls; preserve module-specific business layouts within that shared foundation.

# Token效率与执行方式
禁止过度防御性编程，禁止重复造轮子
按需读取:先搜索定位，再阅读目标文件、直接依赖和必要调用方。
禁止无目的遍历、通篇读取和反复扫描整个仓库。
优先使用 Git、搜索和静态检查工具定位问题，不优先阅读所有源代码。
复用已确认的上下文、文件位置、接口结论和验证结果。
一个任务优先完成有意义的完整业务闭环，避免过度拆分和重复规划。
不反复输出设计文档、执行日志和过程总结。
不为追求架构完美追加当前任务不需要的工作。
只有影响正确性的关键信息无法确认时才向用户提问。
里程碑事件记录到HAND0FF.md中方便后续开发记录
# Git提交规范
远端仓库地址为htps:lLgithub.con/enzo0yDyu/keel=Y2.
每完成一个可独立验收的功能阶段，必须创建 GitCommit。
使用 Conventional Commits 格式。
每个 Commit只包含当前任务相关文件。
禁止提交.env、密钥、凭证及临时文件。
禁止 git push
--force。
禁止擅自 reset --hard、amend或覆盖已有提交。

24. CMDB API 契约以 Topology/Fabric/Provision 持续共享同一套工程事实为验收目标，不以五个页面能调用为完成标准。固定 Revision 读取、Observation 字段权威、IPAM/Release 恢复、GPU 身份约束和 Go/TypeScript 实际生成/编译必须一起验证。

25. Account → project workspace → engineering module is the user-facing hierarchy. Engineering routes must use `/projects/:projectId/<module>` and the shared project navigation adapter. Derive request scope from that route (`X-Project-ID`, optional `X-Deployment-ID`); never switch the shared login session to select an engineering project. Keep tenant ownership internal, project caches isolated, and background tasks bound to their persisted project. See `00-master/ADR-PROJECT-WORKSPACE-REQUEST-CONTEXT.md`.

## Topology 模块最终冻结基线（2026-11-13）

**状态：FROZEN。用户已明确要求冻结；实现锚点 `a8fe18c`，原冻结HTTP契约Topology OpenAPI `1.5.0`，经用户授权Room扩展后的当前版本为`1.6.0`。** 冻结对象是当前五工作区的 Planning 实现、数据消费/查询语义、已验收交互和视觉；三个生命周期的产品边界同时保持。Fabric/Provision 未来生产者尚未交付、已登记投影缺项及万级生产SLO没有因此变成已完成。

后续入口：先读 `HANDOFF.md` 置顶“Topology 模块最终冻结交接”，再读当前任务涉及的原契约/章节。该记录合并并取代旧Topology阶段交接；不要从早期Mock、`11f90df`回退、旧查询版本或历史“下一步”重新启动开发。本次冻结不自动授权任何新业务开发。

### 冻结权威与代码入口

- HTTP：`contracts/openapi/topology.yaml` **1.6.0**，由 `contracts/openapi/openapi.yaml` 聚合。生成产物：`packages/contracts/openapi.json`、`packages/api-client/src/schema.d.ts`、`services/api/internal/platform/httpapi/generated.go`；禁止手改生成代码、复制DTO或创建平行事实API。
- 消费/查询：`contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md` **§12–§17**；旧示例不能覆盖当前OpenAPI。Rack消费：`contracts/consumption/RACK-CONSUMPTION-CONTRACT.md` **0.3.0，§12/§14/§14.1/§14.2**及`RACK-CONSUMPTION-FIELDS.csv`（585字段行；原缺项仍按各自状态登记，G04规划读取已补、测绘仍缺），不构成第二套CMDB模型。
- 产品：设计包`10-topology/topology.md`、`rack-visualization.md`、`TOPOLOGY-FIVE-WORKSPACES.md`及当前适用实施规范；全局视觉仍遵循`KEEL-GLOBAL-DESIGN-SYSTEM.md`、`COMPONENT-STACK-AND-REUSE.md`。没有单独归档的`topology(1).md`，不得声称已读该缺失文件。
- 实际交付、截图和限制：`docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md` **§17–§19**；`docs/qa/topology-cabling-trace/`、`docs/qa/topology-overviews/`。其早期章节是历史演进，不覆盖最终冻结版本。
- 后端：`services/api/internal/cmdb/topology_{query,projection,mapping,cables}.go`、`topology_overview*.go`、`topology_network_overview.go`。前端：`apps/web/src/features/topology/Workspace.tsx`、`query.ts`、`state.ts`、`QueryGlobal.tsx`、`QueryNetwork.tsx`、`QueryCabling.tsx`、`QueryTrace.tsx`、`QueryRacks.tsx`及专用组件；具体存在路径见HANDOFF，不以示例文件名推断实现。

### 不得破坏的消费语义

1. CMDB是唯一工程事实源；Topology只读，不维护另一套资产/关系库。路由必须是`/projects/:projectId/topology/<workspace>`；请求沿共享项目适配器授权，稳定CI/Asset/Port/Cable/Connection/Rack ID跨视图传递，禁止名称近似匹配。租户所有权保留内部，不增加租户选择交互。
2. 同一次消费绑定同一授权项目、CMDB Revision/Snapshot及适用Release；cache/cursor/member ref隔离授权版本、项目、事实层、筛选和窗口，取消旧请求。Planning准备态可直接绘制；不得要求Fabric/Provision先完成或伪造已发布Release，不fallback latest/Mock。
3. 查询分工：`context?include_networks=false`用于Global/Network轻上下文；`/global`位置摘要/目录/按需关系，`/network`角色骨架/按柜展开/目录。旧`subgraph`保留其他视图兼容和机柜摘要；`matrix`双轴独立分页，`connections`精确成员/`view=ports`/`view=cables`，现有Trace及`racks/{rack_id}/detail`按需读取。禁止两个概览恢复旧全图重查询链。
4. 分组/总量先于分页，成员可完整追溯；Gallery/Room仅摘要、单柜仅本柜、组件/端口/线缆/证据按选择分页。不得取前50条冒充全量，不全量下载再浏览器过滤。保持窄列索引、一次读取、页后富化；迁移00048仅属Revision统计优化，不授权重建CMDB。
5. 模型固有规格、项目Planning和实际工程事实分开；Expected不等于Physical，额定功率不等于实际负载，both不等于full_depth。线缆不是需机柜落位的设备；明确双端Planning连接不因型号/几何/未来观测缺失而被额外门禁阻断。型号辅助富化不能覆盖确认实例事实；不能由模板猜实际端口/Breakout/速率。
6. Global位置与网络关联分开，按实际层级组织，无Pod不能猜Pod，未知位置进未分组；Network保留真实角色/类型、兼容语义束、正交通道与Bipartite，不强套Spine–Leaf，不混Fabric/事实层/介质，不造交汇节点。线宽/标签只表达记录数量，不代表带宽、吞吐或健康。
7. Cabling保持矩阵/唯一Port行—唯一Cable列BioFabric/Port Panel/Inventory；Trace保持有证据的物理Metro/候选/独立端接树/表格。无合格FIB不推导逻辑路径。三周期同事实源逐阶段富化，planned不伪装as-built，不用上周期冒充下周期完成，不代替Acceptance。
8. Rack保留用户确认的8080 Demo画布视觉/交互、Spatial/Dual/Front/Rear/Section与精确端接导航；默认约16px/U且柜体/设备等比放大，空间不足滚动。Room实测坐标与示意坐标分开；展示锚点不是真实面板坐标，关联线不是现场走线路径。草稿/撤销/平移/布局/示意3D不写CMDB。统一选择、最多一个对象/证据面板、Escape/焦点及站内return_to保持。

### 后续变更纪律

冻结后仅按用户的新任务处理缺陷、性能或明确授权的兼容富化；不得自行重绘页面、切换图形技术、重建契约或增加入库/展示门禁。先区分“项目缺数据”“领域/投影缺项”“消费者bug”，记录到原交付/消费契约，不另建规范。契约变更在原OpenAPI中版本化并同步生成客户端，只验证受影响的真实消费；纯文档/样式修改不重生成API，不重复全库/GPU关系审查。已知缺项沿Rack契约§12及交付§19，不作为当前Planning的阻断项。具体API校验、截图、样例和性能边界以置顶HANDOFF为准。

## 型号库 API 与录入基线（2026-11-15）

型号库 HTTP 基线为原CMDB OpenAPI **1.2.0**，规范入口是 `contracts/design/cmdb/API-CONTRACTS.md` 的冻结章节及当前HANDOFF。**既有model_type是唯一正式分类，共28类；禁止另加resource_type等重复字段迁就旧枚举。** 其他模块按记录感知新枚举，不能再把线缆／光模块／转接器统称other。规格仍用原强类型字段、结构模板及不可变受控Schema（当前组件规格1.1.0），Model与Actual/Project事实分开。前端依原CMDB UX类型化章节，完整配置使用内容工作区；预置复用走生成Client的精确已发布Revision API，不从前端静态seed生成资料。数据缺项和历史测试模板停用见 `docs/qa/cmdb-catalog/`；不得虚填未知、覆盖发布内容或静默升级绑定。


## Fabric 当前首族交付基线（2026-11-16）

先读HANDOFF置顶“Fabric 首族配置、实际版本交付与 Docker 闭环”，再读原任务书对应章节与contracts/FABRIC-API-BASELINE.md最终增量。当前Fabric0.5.0/CMDB1.7.0/Topology1.7.0/Flows2.3.0，Kickoff1.11.0。旧阶段记录是历史，不重启开发或将条件缺项变全项目门禁。

Fabric拥有不可变配置/审批/适用实施完成及交付；CMDB仍为唯一正式工程事实源，统一进度只读投影。实际发现关联原CI才实施中；适用配置实际比较和领域落库、显式目标完成才实施完成；Flow成功/端口up/RoCE Mode不等于完成或Acceptance。型号/几何/AI非通用前置，厂商能力限制仅影响相应任务。原生Flows承担执行，模块经owning应用接口协作，不写其他模块私表、不建平行执行引擎。

配置和观测生成类型/Schema来自原OpenAPI。新策略38dc690a-e8b5-4bd8-81e4-8ea92454d510仅扩展可信network.device_configuration；保留原策略、稳定身份、Planning/实际分离和时态历史。快照network_*引用指向强类型期间及其不可变子项，不是JSON事实副本。非关键原始证据形状不能废弃整批正确结果，逐设备规范校验；重接收已有Execution不重发设备命令。

Topology1.7为本次授权的Network Implementation兼容增量，不重开已冻结Planning视觉。消费同项目fabric_delivery_id+精确实际Revision；部分目标报partial，回Planning恢复原版本，Provision无交付不伪造。实际LLDP不转Cable，规划落位仅作Planning参照；原数据缺项继续按契约登记。唯一消费正文contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md §21。

8台独立状态Docker的真实DHCP/SSH/配置/回采/正式事实/完成/固定消费与故障验收，不冒充硬件UAT、所有NOS支持、任意ASIC调参或生产SLO。条件ONIE/NOS安装升级、IP依赖发布及硬件UAT边界见原基线；不能因当前已运行Cumulus样例而宣称这些全部完成。
