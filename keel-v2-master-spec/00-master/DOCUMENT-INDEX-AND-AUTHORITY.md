
# Document Index & Authority Rules

## 1. Read order for Codex

Always read first:
1. `CODEX-START-HERE.md` — execution entrypoint and non-negotiables.
2. `00-master/FINAL-ENGINEERING-IMPLEMENTATION-BASELINE.md` — concise product/technical baseline.
3. `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` — data lifecycle and ownership.
4. `00-master/PHASE-EXECUTION-AND-ACCEPTANCE.md` — active phase and exit criteria.
5. `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md` and `COMPONENT-STACK-AND-REUSE.md` — UI authority.
6. Only the active module documents linked from this index.

Do not read the entire package for every task. Read historical source/reference documents only when implementing the specific capability they evidence.

## 2. Authority precedence

If two documents conflict, use this order:
1. Accepted ADRs (`ADR-KEEL-V2-*`).
2. `FINAL-ENGINEERING-IMPLEMENTATION-BASELINE.md`.
3. `PLATFORM-WIDE-ENGINEERING-CONTEXT.md`.
4. `PHASE-EXECUTION-AND-ACCEPTANCE.md`.
5. `API-CONTRACT-GOVERNANCE.md` and `ACTIVE-MODULE-API-INVENTORY.md`.
6. Global Design System / component stack.
7. Current module detailed specification.
8. Preserved reference/source documents.

A lower-priority document cannot override an accepted decision. If a real requirement is missing, create an ADR; do not silently reinterpret.

## 3. Current implementation modules

- Foundation/Login/Admin/RBAC: `01-platform-foundation/`, `02-login-admin-rbac/`.
- Project: `03-project/`.
- CMDB: `04-cmdb/` including GPU identity/temporal graph/database contract.
- Kickoff: `05-kickoff/`.
- Topology: `10-topology/`.

## 4. Next implementation modules

- Kestra integration: `09-future-modules/KESTRA-ADOPTION-AND-INTEGRATION.md`.
- Fabric: `09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md` plus `FABRIC-DETAILED-REQUIREMENTS-REFERENCE.md`. The first defines current interaction model; the second preserves detailed technical requirements.
- Provision: `09-future-modules/PROVISION-PRODUCT-DESIGN-BRIEF.md`; detailed vendor procedures wait for real hardware.

## 5. Reference-only documents

- `07-reference-and-migration/source-topology-v3.md`: preserved user-supplied design evidence; historical routes/paths are not implementation authority.
- `07-reference-and-migration/INDUSTRY-*`: industry benchmark and official references; patterns only, not feature requirements.
- `04-cmdb/references/legacy-field-mapping.csv`, Kickoff legacy field inventory CSVs: field/consumer evidence only; do not infer old code architecture.
- `FABRIC-DETAILED-REQUIREMENTS-REFERENCE.md`: technical requirements preserved; newer Fabric workbench spec wins on UX/interaction and avoids universal mandatory parameters.

## 6. Superseded/duplicate documents

- `README.md`, module README files and `CMDB-DOMAIN-AND-BACKEND-SUMMARY.md` are navigation aids only.
- `05-kickoff/01-domain-model/ASSET-AND-MODEL-RULES.md` is a pointer; the sole authoritative asset rules are `04-cmdb/01-domain-model/ASSET-AND-MODEL-RULES.md`.
- `CANONICAL-CMDB-MODEL.md` defines domain semantics; `CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md` defines persistence keys/constraints; GPU identity/temporal graph docs refine GPU-specific behavior. Do not create duplicate tables for overlapping concepts.
- `FINAL-ENGINEERING-REVIEW.md` records prior review findings; this index and `FINAL-ENGINEERING-IMPLEMENTATION-BASELINE.md` govern current implementation.
- `FABRIC-DETAILED-REQUIREMENTS-REFERENCE.md` is preserved technical evidence; `FABRIC-PRODUCT-AND-INTEGRATION.md` governs product UX and iterative workbench behavior.
- Historical/source/industry documents are evidence only and never override accepted ADRs or current module specifications.




## 7. Platform runtime dependencies
- S3/MinIO: `contracts/design/platform/OBJECT-STORAGE-S3-CONTRACT.md`.
- Operational logs and audit: `contracts/design/platform/PLATFORM-LOGGING-AND-AUDIT-CONTRACT.md`.
- Machine-readable API: `contracts/governance/API-CONTRACT-GOVERNANCE.md` and `ACTIVE-MODULE-API-INVENTORY.md`.

## 8. Repository-level Codex files
- `AGENTS.md`: automatically discovered project-wide coding constraints.
- `CODEX-START-HERE.md`: manual execution entrypoint.
- `CODEX-PHASE-0-TASK.md`: first task prompt; execute only Phase 0.


## 9. Minimal read path by task

- Every task: `AGENTS.md` → `CODEX-START-HERE.md` → active phase in `PHASE-EXECUTION-AND-ACCEPTANCE.md`.
- Cross-module task: also read `PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `KEEL-UNIFIED-PRODUCT-EXPERIENCE.md`.
- UI task: read `KEEL-GLOBAL-DESIGN-SYSTEM.md` + `COMPONENT-STACK-AND-REUSE.md` + that module's UI spec.
- API task: read `API-CONTRACT-GOVERNANCE.md` + `ACTIVE-MODULE-API-INVENTORY.md` + that module's API contract.
- CMDB task: read `CANONICAL-CMDB-MODEL.md`, `ASSET-AND-MODEL-RULES.md`, `CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md`, and only the relevant GPU/temporal/authority/query documents.
- Do not read all 92 Markdown files for a single task.

## 10. AI Skill dependencies (authoritative)
- Provider/model/task routing, SecretStore use, tenant AI policy and AIGateway: `01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md`.
- Global source registry, source ingestion, Knowledge Pack revision and retrieval: `05-kickoff/04-agent-skill/SKILL-KNOWLEDGE-SOURCES-AND-GOVERNANCE.md`.
- SkillRunner behavior and internal service allowlist: `05-kickoff/04-agent-skill/ENGINEERING-AGENT-SKILL.md` and `SKILL-INVOCATION-MATRIX.md`.
- Candidate wire/persistence contract: `contracts/schemas/kickoff/extraction-candidate.schema.json`.
- Phase order: Phase 1 Provider/Gateway; Phase 4 Knowledge Pack + SkillRunner. Do not implement these as separate products.


## 11. Platform dependency authority
`01-platform-foundation/TECHNICAL-FOUNDATION.md` freezes PostgreSQL extensions, SecretStore, log pipeline, parser/scanner dependencies and API toolchain. `00-master/PRODUCT-READINESS-AND-OPEN-DECISIONS.md` is the single consolidated external dependency/phase gate register.


## Executable API contracts
- CMDB/IPAM HTTP wire contract: `contracts/openapi/cmdb.yaml` (OpenAPI 3.1). It includes CMDB-owned fact APIs and read-only Topology/Fabric/Provision consumer projections. Kickoff Release APIs remain Kickoff-owned.


## 契约归档位置（2026-11-16）

契约唯一导航为仓库根目录`contracts/README.md`。旧设计目录中的契约Markdown已改为迁移指引；Schema/CSV/OpenAPI兼容入口不是第二份可编辑正文。产品与领域设计仍在设计包，权威优先级不变。本次只更改归档路径，未改变冻结语义、接口版本或实现状态。迁移、当前版本与实际验证分别见`contracts/RELOCATION-MAP.json`及`contracts/BASELINE-VERIFICATION.json`。
