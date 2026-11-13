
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

## Topology 契约与后续开发基线（2026-11-13）

本节固定后续开发入口，不取代权威设计/API，也不意味着全部五视图、三周期或已记录缺项均已交付。当前是**已落地的 Planning 稳定基线**，尚未声明整个 Topology 正式冻结。不得凭历史聊天重新设计或擅自改变其语义。

### 权威文件与代码入口

- 正式 HTTP 源：`contracts/openapi/topology.yaml` **v1.5.0**（OpenAPI3.1；兼容机柜/布线/追踪基线，新增Global/Network专用轻量投影）；由`contracts/openapi/openapi.yaml`聚合。生成产物：`packages/contracts/openapi.json`、`packages/api-client/src/schema.d.ts`、`services/api/internal/platform/httpapi/generated.go`。修改契约后按已有工具生成，禁止手改生成代码或新增平行DTO/API。
- 五视图范围、统计、分页和查询条件：`keel-v2-master-spec/06-shared-contracts/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md` **§12–§17**。§14是已落实的v1.3机柜查询基线，§15是v1.4布线/追踪查询、执行及路由基线，§16纠正BioFabric唯一Cable列/固定标签与精确成员查询，§17固定Global/Network专用查询、角色骨架、范围与成员语义；旧章节示例不能覆盖当前OpenAPI。
- 机柜最高密度消费规范：`keel-v2-master-spec/10-topology/RACK-CONSUMPTION-CONTRACT.md` **v0.2.0，§12缺项、§14实施、§14.1 Demo画布/端接**；字段字典`RACK-CONSUMPTION-FIELDS.csv`（571行：543现有/嵌套/Release字段+28明确缺项）。字典是映射清单，不是第二套CMDB模型。
- 产品/交互：`10-topology/topology.md`、`rack-visualization.md`及当前适用专业设计；以上路径均相对设计包`keel-v2-master-spec/`。当前未找到单独归档的`topology(1).md`，不得声称已读该缺失文件或猜测其内容。
- 交付/实际差异：`docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md` **§17–§19**（机柜/布线/追踪及Global/Network验收与缺项）、`HANDOFF.md`。视觉同时遵循全局`KEEL-GLOBAL-DESIGN-SYSTEM.md`和`COMPONENT-STACK-AND-REUSE.md`。
- 后端读侧：`services/api/internal/cmdb/topology_query.go`、`topology_projection.go`、`topology_mapping.go`、`topology_overview*.go`与`topology_network_overview.go`；前端：`apps/web/src/features/topology/query.ts`、`Workspace.tsx`及专用视图。当前机柜：`QueryRacks.tsx`、`RackCanvas.tsx`、`RackInformation.tsx`、`RackRoom.tsx`、`rack-canvas.css`。

### 必须保持的数据和查询语义

1. CMDB是唯一工程事实源；Topology只作授权查询、只读适配和展示，不创建资产/关系主库，不推断未登记关系。工程路由沿`/projects/:projectId/topology/...`，稳定CI/Port/Connection/Cable/Rack ID跨视图传递，不按名称近似关联。无Pod就消费已有DC/Rack层级，位置缺失进入未分组，不能猜Pod。
2. 每次消费绑定同一项目授权、CMDB Revision/Snapshot与适用Release。Query Key/cursor/member ref隔离授权、项目、版本、筛选及窗口；旧请求不能覆盖新范围。当前准备态Planning可直接绘制，不能要求Fabric/Provision先完成或伪造已发布Release。
3. 查询职责固定：`GET /api/v1/topology/context`一次读取生命周期/范围目录；Global使用`/topology/global`独立位置摘要/目录/按需关系投影，Network使用`/topology/network`独立角色/机柜展开/目录投影；这两个首屏不再走旧Q1全图链。Q1`subgraph`保留其他视图兼容及机柜摘要；Q2`matrix`承担明确双轴及独立行列分页；Q3`connections`承担精确成员、双端和`view=ports`；Trace沿现有正式operation；Q5`racks/{rack_id}/detail`承担单柜落位及typed组件分区。具体参数/Schema以OpenAPI为准，不另造全量图接口。
4. Gallery/Room仅加载分页摘要；单柜仅加载本柜落位；Port/Component/Expected/Cable/证据按所选设备、端口或成员分页。摘要总量独立于预览/当前页，端口连接数来自完整匹配集合。不得用取前50条、丢设备/线缆或浏览器全量下载来“优化性能”。
5. 模型固有规格、项目Planning、实际工程事实分开；Expected Component不算Physical Component，型号额定功率不算实际负载，both安装面不等于full_depth。线缆不要求机柜落位；有明确双端的Planning Connection不因缺型号、尺寸或未来观测而被额外门禁阻断。
6. 已有SQL改进包括窄列/适用CTE内联、页后明细、精确计数、避免每个响应重复计算网络目录；迁移00048仅增加Revision/section相关统计。继续优化需保持完整成员/总量，不重建CMDB。现有1120连接样本验证不等于万级生产SLO。

### 五视图与三周期边界

- 五个视图保留各自方法论：Global为Cluster Map/Hybrid组织与局部矩阵；Network为类型驱动Fabric Flow/语义束/Bipartite；Cabling为精确双端/矩阵；Trace为证据支持的路径；Rack为独立空间/立面/端接语法。禁止退化成同一通用Graph或资产卡片列表。
- 当前开发重点是Planning。Fabric Network Implementation和Provision Installed在同一事实源逐阶段富化，未来生产者未交付仅作明确记录，不擅自扩开发，也不把它们计成当前Planning的未完成页面。不得把planned伪装as-built或上周期伪装下周期完成。
- 机柜画布以本地8080 Demo的用户确认样式/交互为基准；真实数据仍由正式API读取，不复制合成设备、42U常量、虚构端口/现场坐标。Spatial/Dual/Front/Rear/Section共享选择；端接引导线必须还原精确Connection/Cable双端，柜外入口传真实Rack/Asset/Port ID。示意锚点不是实际面板坐标，线条不是实体走线路径。
- 机柜阅读比例基线：保持Demo柜体/设备宽高比，默认等比放大至约16px/U，空间不足滚动；“适配”是整柜概览。禁止只增加U高却不匹配宽度，禁止缩小文字强塞。草稿/平移/布局/示意3D均不写CMDB事实。
- 保留缺项在Rack契约§12：实测几何/导轨与Room坐标、full_depth/0U、实际Breakout/面板锚点、供电Outlet端接、完整MIG/安装固定读侧、通用Freshness及正式Release reader装配等。按所属领域兼容补齐；不要造字段、隐式fallback latest或把缺项变成已有事实的展示/入库门槛。

### 后续修改纪律

先读本节、最近HANDOFF和当前任务涉及章节，复用已完成验证，不重复通读全包或全库检查。先区分字段/领域能力缺失、项目未录数据、消费者适配缺陷，再做最小相关修改。API变更必须同步现有OpenAPI/映射、生成客户端并验证受影响真实消费；纯样式改动不重生成契约、不修改冻结CMDB核心。稳定基线提交：`774df48`查询/机柜基础、`ae58c3e`Demo画布与端接、`512cf73`等比可读尺寸。提交是定位依据，不授权reset、整版回退或覆盖用户改动。
