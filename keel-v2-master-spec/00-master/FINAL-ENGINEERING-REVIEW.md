# Final Engineering Review — Keel V2.1.7

**Status: design frozen for phased Greenfield implementation.** This is a static design/dependency review, not runtime certification.

## 1. Two review dimensions

1. Dependency closure: runtime services, credentials, knowledge sources, parsers/scanners, providers, hardware/lab dependencies and phase gates.
2. Engineering consistency: product boundaries, data ownership, API/permission/UI alignment, release/version semantics, failure behavior and Codex authority rules.

## 2. Kickoff Skill dependency chain

`CMDB Canonical Schema/Rules + approved official documents -> source registry -> ClamAV scan -> extraction/chunks -> immutable Knowledge Pack Revision -> Tenant AI opt-in + Admin Provider/Model/Task Profile -> AIGateway -> Go EngineeringSkillRunner -> schema-composed structured candidate + server-issued evidence refs -> deterministic Resolver/Validator -> human review -> CMDB commit -> scenario Release`

Phase ownership:
- Phase 0: SecretStore foundation, S3, logging, OpenAPI and database foundations.
- Phase 1: SecretStore integration, Admin Provider/Model/Task Routing, tenant AI policy and AIGateway.
- Phase 4: ClamAV/parser, Knowledge Sources tab/API, source review, Knowledge Pack retrieval/activation and SkillRunner.

The Knowledge Sources tab is part of `/admin/ai/providers`; no separate Knowledge Center/Agent Chat.

## 3. Defects found and resolved

1. Provider keys had no concrete secret implementation: V1 SecretStore is AES-256-GCM encrypted PostgreSQL with an injected master key; no required Vault.
2. Skill knowledge sources lacked a source lifecycle: explicit upload, scan, extract, review, approve, immutable pack, regression and activation now defined.
3. Source URLs could be mistaken for content: source register is metadata only; actual official docs must be uploaded.
4. Project files could leak into global retrieval: ImportJob evidence stays tenant/project scoped; only approved official sources enter global pack.
5. Provider configuration could imply tenant consent: Tenant AI policy defaults off and is checked per call.
6. Provider tool-calling and internal tools were ambiguous: V1 model has no tool/function calling; Go SkillRunner invokes internal services.
7. Model output and persisted candidate schema were conflated: `#/$defs/model_output` is raw model output; backend hydrates persisted envelope and server-generated IDs.
8. Model-generated locators were untrusted: model echoes server-issued project/knowledge evidence refs; backend resolves exact locator/raw values.
9. Skill attributes/relationships could be invented: Runner composes output schema from exact canonical fields/entity/relationship types and rejects unknown values.
10. Candidate and invocation records could duplicate: one `skill_invocation` records one model call; one-to-many `extraction_record` stores candidates; no parallel `extraction_candidate` table.
11. File scan was implicit: ClamAV is the V1 scanner; failure/unavailable means quarantine.
12. Scanned PDF OCR was implied without a dependency: OCR explicitly excluded; scanned PDFs require manual entry.
13. `.xls` support was unspecified: V1 accepts `.xlsx`; legacy `.xls` must be converted to `.xlsx`.
14. Log pipeline had Collector/Alloy ambiguity: OpenTelemetry Collector -> Loki only.
15. PostgreSQL temporal/CJK indexes lacked prerequisites: `btree_gist` and `pg_trgm` required.
16. API/permission/UI alignment was incomplete: AI provider, knowledge source, tenant AI policy APIs, UI tabs and permission codes are now aligned.
17. Tenant/project role templates differed: Platform Admin, Tenant Admin, DL, DE, NE, SE, OPS, R&D and Observer are aligned.
18. Admin/Project/Kickoff/Topology/Fabric/Provision cross-module dependencies are consolidated in the single readiness matrix.

## 4. Product boundary verification

- Login/Admin: identity, tenant, roles, OIDC, settings, audit, logs, storage, AI provider configuration.
- Project: Project/Deployment context and read-only delivery projection; no second global workflow state machine.
- CMDB: canonical CI identity, model catalog, planned/expected/observed/verified facts, temporal relations, IPAM and read projections.
- Kickoff: import, deterministic parse, optional Skill ambiguity resolution, review, commit and three scenario releases.
- Topology: five engineering workspaces and three lifecycle views; display/check/evidence, not formal acceptance workflow.
- Fabric: interactive network engineering; owns network intent and implementation business state.
- Provision: real-hardware discovery-first installation; no invented compatibility matrix.
- Kestra: generic long-running infrastructure execution; no duplicate Keel executor.
- Monitor/TSDB and scheduler/Kubernetes/DRA remain external future authorities; CMDB consumes summaries/references only.

## 5. Phase dependency verification

| Consumer | Required upstream | Result |
|---|---|---|
| Project Overview | module-owned states/releases | read-only delivery projection |
| CMDB | Tenant/Project, PostgreSQL extensions, S3 evidence | canonical CI and temporal engineering facts |
| Kickoff | CMDB APIs, S3, ClamAV, parsers, worker, AIGateway, Knowledge Pack as task requires | candidates -> review -> commit -> releases |
| Topology A | Kickoff Topology Release + CMDB planned facts | Planning snapshot |
| Topology B | Fabric observations + CMDB revisions | Network Implementation snapshot |
| Topology C | Provision observations + CMDB revisions | Installed snapshot |
| Fabric | CMDB + Kickoff Network Release + discovered capabilities + Kestra for long tasks | interactive intent/change/implementation |
| Provision | CMDB + Kickoff Provision Release + real hardware/BMC/boot + Kestra | discovery/install/enrichment |
| Acceptance (later) | releases, CMDB facts, Topology evidence, Fabric/Provision results | formal discrepancy/sign-off |

Fabric and Provision may be implemented in parallel after the shared Kestra foundation; neither is a hard prerequisite for the other.

## 6. Codex rules

- `DOCUMENT-INDEX-AND-AUTHORITY.md` defines authority and task-specific reading.
- `AGENTS.md` and `CODEX-START-HERE.md` are repository entrypoints.
- `PRODUCT-READINESS-AND-OPEN-DECISIONS.md` is the single dependency register.
- OpenAPI 3.1 and `permission-catalog.json` are machine-readable authorities.
- Missing dependency => explicit unavailable/unknown/manual state; never fake success.
- No new product/module or alternate infrastructure without failed acceptance evidence and ADR.
- Phase acceptance requires actual APIs, migrations, UI, permissions, failure recovery and tests.

## 7. Final status

Phase 0 can start without AI provider, SMTP, OIDC, Kestra, switch lab or Provision hardware. Full Kickoff Skill acceptance requires a tested provider, tenant opt-in, approved Knowledge Pack content, ClamAV/parser and representative sanitized project files. Later hardware-dependent products have separate gates.

No more architecture documents are required. Future changes edit the existing authoritative document and use an ADR only when a real implementation case requires it.
