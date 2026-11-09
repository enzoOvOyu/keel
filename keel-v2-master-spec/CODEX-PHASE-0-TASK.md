
# Codex Task — Phase 0 Foundation

Read `CODEX-START-HERE.md`, `00-master/PHASE-EXECUTION-AND-ACCEPTANCE.md`, 01-platform-foundation/TECHNICAL-FOUNDATION.md
01-platform-foundation/TECH-STACK-DECISIONS.md
01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md
01-platform-foundation/COMPONENT-STACK-AND-REUSE.md
01-platform-foundation/OBJECT-STORAGE-S3-CONTRACT.md
01-platform-foundation/PLATFORM-LOGGING-AND-AUDIT-CONTRACT.md

Implement Phase 0 only:

1. Create the clean repo structure from the technical foundation.
2. Bootstrap Go modular monolith and React/TypeScript/Vite app.
3. Install selected shadcn/ui components/official Blocks and shared UI package.
4. Implement global design tokens, AppShell, Sidebar, Topbar, Tenant/Project context shell and zh-CN/en-US switch.
5. Create OpenAPI 3.1 root and module specs for `platform`, `project`, `cmdb`, `kickoff`, `topology`; configure lint and generated TypeScript client/drift check. Do not implement all business endpoints yet.
6. Configure PostgreSQL migration runner and empty-database bootstrap.
7. Configure S3 storage adapter and MinIO development profile; test put/get/head/delete.
8. Configure structured JSON logs, request ID, trace ID fields, health/readiness and OpenTelemetry Collector -> Loki development log pipeline.
9. Implement SecretStore V1: AES-256-GCM encrypted PostgreSQL secret records, `KEEL_SECRET_MASTER_KEY` environment injection, key-version metadata and no secret read-back API.
10. Configure bounded PostgreSQL-backed job worker skeleton for Kickoff import/projection tasks only. Do not create generic workflow runtime.
11. Add CI checks for formatting, lint, tests, migrations, OpenAPI lint and generated-client consistency.

Do not implement Login/Admin/Project/CMDB/Kickoff business features in this task. Do not inspect old code.

Acceptance:
- Fresh checkout starts using documented commands.
- Migrations run from empty PostgreSQL.
- Frontend shell renders at 1440px and 1280px.
- Language switch works.
- OpenAPI lint and type generation are reproducible.
- MinIO integration test passes; SecretStore encryption/decryption and missing-key behavior pass; log pipeline health is visible.
- Health/readiness and structured logs work.
- CI passes.

Stop after reporting the Phase 0 result. Include exact commands run, key files, test outcomes and unresolved deployment values.

