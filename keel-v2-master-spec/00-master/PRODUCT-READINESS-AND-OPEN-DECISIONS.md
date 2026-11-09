# Product Readiness & Dependency Gates — Keel V2.1.7

**Single authority for upstream/downstream dependencies, runtime services and phase gates.**

## 1. Frozen delivery sequence

0. Foundation.
1. Login / Admin / RBAC (SecretStore integration, AI Provider/Gateway configuration and tenant AI policy).
2. Project / Deployment.
3. CMDB (canonical CI, GPU identity, temporal graph, IPAM and model catalog).
4. Kickoff (file ingestion, Knowledge Pack, EngineeringSkillRunner and three scenario releases).
5. Topology (five workspaces; Planning, Network Implementation and Installed views).
6. Kestra execution integration.
7. Fabric interactive network engineering implementation.
8. Provision real-hardware discovery and installation.
9. Later Acceptance/Validation and operations products.

Phases 7 (Fabric) and 8 (Provision) are listed as separate acceptance workstreams, not a mandatory serial dependency: both may be developed in parallel after the shared Phase 6 Kestra integration foundation, provided each has its own real-device gate. Fabric does not require Provision completion; Provision does not require Fabric completion.

A later-phase dependency must not block unrelated earlier work. A phase is not complete until its own dependency and acceptance gates pass.

## 2. Frozen runtime dependencies

| Capability | V1 choice | Phase | Failure behavior |
|---|---|---|---|
| Backend/frontend | Go modular monolith; React/TypeScript/Vite; shadcn/ui/Radix | 0 | No alternative stack without ADR |
| Database | PostgreSQL 16+; `btree_gist`, `pg_trgm` | 0/3 | Migration fails if required extensions unavailable |
| Go DB access | `pgx/v5` + `sqlc`; SQL-first, no general ORM | 0 | Generated query code must match SQL |
| Migrations | `pressly/goose` SQL migrations | 0 | Must migrate from empty DB |
| Object storage | S3 API; MinIO development backend; AWS SDK for Go v2 | 0 | Upload/import unavailable; no local filesystem fallback |
| Secrets | SecretStore V1: AES-256-GCM encrypted PostgreSQL records; `KEEL_SECRET_MASTER_KEY` injected | 0/1 | Secret writes disabled if key absent; no plaintext |
| Logs | OpenTelemetry Collector -> Loki in development | 0 | Admin Logs shows backend unavailable, not empty |
| API toolchain | OpenAPI 3.1; Redocly CLI; `oapi-codegen`; `openapi-typescript` + `openapi-fetch` | 0 | CI fails on lint/generated type drift |
| JSON Schema | `github.com/santhosh-tekuri/jsonschema/v6` Draft 2020-12 | 0/4 | Invalid Skill output rejected |
| File scan | ClamAV daemon through FileScanner | 4 | Scan fail/unavailable => quarantine; no bypass |
| XLSX parsing | Excelize | 4 | Corrupt/unsupported workbook isolated as file error |
| PDF extraction | Poppler `pdftotext` for text PDFs | 4 | Scanned/image-only PDF unsupported; no OCR V1 |
| CSV/JSON/YAML | Go standard library + `yaml.v3` | 4 | Invalid input rejected with locator |
| AI provider | OpenAI-compatible Chat Completions through Go AIGateway | 1/4 | AI disabled; deterministic/manual path continues |
| Knowledge retrieval | PostgreSQL full-text + `pg_trgm`; no vector DB | 4 | Knowledge-dependent Skill tasks remain manual |
| Import jobs | Bounded PostgreSQL-backed Go worker | 0/4 | Resume by checkpoint/idempotency; not infrastructure execution |
| Infrastructure execution | Kestra | 6+ | Fabric/Provision execution unavailable; design/planning remains usable |
| Device adapters | Redfish/DCGM/NVML/LLDP/vendor APIs | 3/5/7/8 | Enable only after target capability/lab verification |

V1 file formats: `.xlsx`, `.csv`, text `.pdf`, `.json`, `.yaml`. Legacy `.xls` must be converted to `.xlsx`. Scanned/image-only PDFs require manual structured entry; no OCR service. Knowledge-source files: PDF/Markdown/TXT; HTML pages must be exported to one of these formats. No crawler or arbitrary URL fetch.

## 3. End-to-end dependency graph

| Consumer | Required upstream | Produced result | Gate/fallback |
|---|---|---|---|
| Login/Admin | PostgreSQL, SecretStore, secure session; OIDC/SMTP optional | identity, tenant context, RBAC, audit, settings | Local password login works without OIDC/SMTP; controlled invitation link without SMTP |
| AI Provider/Gateway | SecretStore, outbound HTTPS/DNS, provider data-policy review, tested model | structured response, usage trace, task routing | No provider/policy => no model call |
| Project | Login/RBAC and Tenant context | Project/Deployment context and read-only delivery projection | Missing module status = UNKNOWN, not fabricated |
| CMDB | Tenant/Project contracts, PostgreSQL extensions, S3 evidence | canonical CI, model, facts, relationships, IPAM and revisions | Unknown model fields remain unknown; public facts require source evidence |
| Kickoff deterministic pipeline | CMDB schemas/APIs, S3, ClamAV, parsers, PostgreSQL worker | normalized candidates and source evidence | Scanner failure quarantines; unsupported file formats explicit |
| Kickoff Skill | Phase 1 AIGateway, tenant AI opt-in, tested task profile; Knowledge Pack for tasks that require it | schema-valid candidates and evidence refs | Missing required dependency => skip only affected semantic task, continue deterministic/manual workflow |
| Topology A | Kickoff Topology Release + CMDB planned/expected facts | Planning/Logical snapshot | Never fabricate actual data |
| Topology B | Fabric observations + CMDB revisions; LLDP/FIB sources when required | Network Implementation snapshot | No FIB source => forwarding trace UNSUPPORTED |
| Topology C | Provision observations + CMDB revisions | Installed snapshot | No real observations => unavailable/partial |
| Kestra adapter | Kestra version/deployment, service account, worker network, SecretStore refs | execution reference, logs/results | No target reachability => no execution |
| Fabric | CMDB + Kickoff Network Input Release + discovered device/NOS capabilities + Kestra for long tasks | Blueprint/Intent/ConfigBuild/ChangeSet and observed network facts | Unsupported capability blocks only affected action |
| Provision | CMDB + Kickoff Provision Input Release + real hardware/BMC/boot/image path + Kestra | discovery/install results and observed hardware/software facts | No real lab path => data-contract/discovery design only; no installation claim |

## 4. Kickoff Skill and AI — explicit dependency closure

### Provider
- V1 protocol: OpenAI-compatible Chat Completions; text + structured JSON only; no model tool calling, vision or file upload.
- Admin configures provider/model/task profile at `/admin/ai/providers` in Phase 1.
- Provider key uses SecretStore. Provider data-processing terms (region, retention, training use) must be reviewed before tenant data is enabled.
- Backend outbound HTTPS/DNS to configured provider is required.
- Tenant AI processing defaults off; Tenant Admin must opt in. Gateway checks on every call.

### Domain knowledge
- Keel canonical schemas/rules are code-owned and loaded by exact revision.
- Official vendor docs are explicitly uploaded by Platform Admin to the Knowledge Sources tab in the existing AI Admin page, scanned, extracted, reviewed and approved.
- Existing source-register Markdown files contain URLs/metadata, not the source document bytes. Actual official PDFs/Markdown/TXT must be uploaded before use.
- Project files remain ImportJob evidence and are never global Knowledge Pack sources. Human corrections remain tenant/project scoped.
- Knowledge Pack uses PostgreSQL full-text + pg_trgm. No vector DB, crawler or external RAG service in V1.

### Skill runtime
- Go EngineeringSkillRunner orchestrates context, retrieval, schema composition, AIGateway calls, evidence validation and deterministic Go services.
- Model returns structured candidate content only. It does not call tools, browse, execute SQL, write CMDB or publish releases.
- `project_evidence_ref` and `knowledge_evidence_ref` are server-issued; backend resolves exact locators and rejects fabricated/stale/cross-tenant refs.
- Phase 1 provides Provider/Gateway. Phase 4 provides Knowledge Source ingestion/Pack and SkillRunner.
- Kickoff deterministic/manual path may be used without AI, but Phase 4 is not fully accepted until required provider, tenant opt-in, source pack, ClamAV and representative file tests pass.

## 5. External inputs by phase

### Phase 0
- Development PostgreSQL/MinIO endpoints and credentials.
- Generate `KEEL_SECRET_MASTER_KEY` and store it outside source control.
- Container runtime for PostgreSQL, MinIO, OpenTelemetry Collector and Loki.

### Phase 1
- OIDC IdP only if SSO is enabled; local login works without it.
- SMTP only if email invitations/password reset are required; one-time controlled invitation link is fallback.
- AI provider base URL/model/API key and outbound egress when AI is to be enabled. No provider is hardcoded.

### Phase 3 CMDB
- OEM/model documents for private server variants; unsupported fields remain unknown.
- PostgreSQL extension availability.

### Phase 4 Kickoff
- Sanitized representative H200/HGX, B200/B300, GB200/GB300 and mixed storage/management/OOB files.
- Official source document bytes uploaded/approved into Knowledge Pack.
- Tested provider/model, tenant AI opt-in and outbound egress for full Skill acceptance.
- ClamAV reachable from Kickoff worker; Poppler installed in worker image.

### Phase 5 Topology
- Actual cable/port/rack data from Kickoff/CMDB.
- LLDP/FDB/ARP/DDM sources for corresponding actual views.
- FIB/forwarding source before claiming forwarding trace.
- `rack-visualization.md` was referenced by source material but not supplied; only its rack-specific details are gated.

### Phase 6 Kestra
- Kestra version/deployment, namespace, service account/API auth, worker placement, target network reachability, secret injection and Flow revision policy.

### Phase 7 Fabric
- Actual switch model/ASIC/NOS and API/NVUE/DMS versions per adapter.
- DHCP/bootstrap/certificate/DNS/NTP/management network conditions for ZTP where used.
- Safe lab/dry-run target and project-specific protocols/features. Not global mandatory fields.

### Phase 8 Provision
- Real server/tray/OEM model, BMC access, OS/image source, boot/PXE path, hardware/firmware/driver discovery and post-install checks.
- These remain intentionally unfrozen until real hardware is available.

## 6. Explicit V1 non-goals

No OCR, no autonomous web crawler, no vector DB, no separate Knowledge Center, no Agent Chat, no prompt editor, no visual rule editor, no general Agent framework, no model tool-calling loop, no Redis/Kafka/Neo4j/Temporal without measured need and ADR, no custom scheduler/worker/SSH executor, no CMDB metrics store or scheduler write path.

## 7. Phase readiness rule

A phase is ready only when its upstream contracts and phase-specific external inputs are available. Missing later-phase dependencies do not block unrelated work. Codex must never replace a missing dependency with fake success, mock hardware success or an unapproved alternative.
