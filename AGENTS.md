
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
