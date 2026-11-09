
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
18. KEEL-GLOBAL-DESIGN-SYSTEM.md 是全项目唯一 UI/UX 权威。模块文档只能定义业务布局、信息架构和交互，不能重新定义全局视觉规范。
# Token效率与执行方式
按需读取:先搜索定位，再阅读目标文件、直接依赖和必要调用方。
禁止无目的遍历、通篇读取和反复扫描整个仓库。
优先使用 Git、搜索和静态检查工具定位问题，不优先阅读所有源代码。
复用已确认的上下文、文件位置、接口结论和验证结果。
一个任务优先完成有意义的完整业务闭环，避免过度拆分和重复规划。
不反复输出设计文档、执行日志和过程总结。
不为追求架构完美追加当前任务不需要的工作。
只有影响正确性的关键信息无法确认时才向用户提问。

里程碑事件记录到HANDOFF.md中方便后续开发记录

## Git 提交规范

- 每完成一个可独立验收的功能阶段，必须创建 Git Commit。
- 使用 Conventional Commits 格式。
- 每个 Commit 只包含当前任务相关文件。
- 禁止提交 .env、密钥、凭证及临时文件。
- 禁止 git push --force。
- 禁止擅自 reset --hard、amend 或覆盖已有提交。

## 全局 UI/UX 强制约束

- 所有模块必须继承 `keel-v2-master-spec/01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`，该文件是唯一视觉与交互规范，不得另建第二套设计体系。
- 统一复用 `packages/ui` 的 CSS Variables、Tokens、shadcn/Radix 基础组件及 AppShell；模块仅组合业务布局，不重写基础控件或自定颜色、字体、间距和状态规则。
- Login、AppShell、Overview 是可运行视觉基准。后续 UI 必须按规范进行中英、桌面/移动、交互状态和截图人工验收，不能仅凭编译通过宣告 UI 完成。
- 视觉重构必须保留现有 API、业务逻辑、RBAC、路由与功能，不借机变更业务架构。
