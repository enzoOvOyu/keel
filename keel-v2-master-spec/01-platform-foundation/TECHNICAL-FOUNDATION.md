# Technical Foundation

## 1. Recommended stack

Backend:
- Go, modular monolith.
- PostgreSQL.
- `pgx/v5` + `sqlc` typed SQL repositories; no general ORM in V1.
- REST JSON API.
- OpenAPI 3.1 contract; Redocly CLI lint/bundle, `oapi-codegen` for Go models/interfaces, `openapi-typescript` + `openapi-fetch` for frontend types/client.
- Kickoff import/projection jobs use a bounded PostgreSQL-backed job queue and worker in the Go deployment. This is a narrow background-job mechanism, not a generic workflow engine. Long-running infrastructure implementation tasks use Kestra in later phases.
- `pressly/goose` manages SQL migrations; AWS SDK for Go v2 implements the S3-compatible storage adapter. All uploaded source files and generated artifacts use the S3-compatible storage abstraction. MinIO is the required development backend; do not add a filesystem storage fallback to business paths.

Frontend:
- React + TypeScript.
- shadcn/ui and Tailwind CSS.
- React Router.
- TanStack Query.
- TanStack Table.
- React Hook Form + Zod.
- Lucide icons.

Do not add Redis, Kafka, Neo4j, Temporal, or microservices in the initial build unless measured requirements justify them.

## 2. Repository structure

```text
keel-v2/
  apps/
    web/
  services/
    api/
      cmd/server/
      internal/
        auth/
        iam/
        project/
        cmdb/
        kickoff/
        platform/
  packages/
    ui/
    api-client/
    contracts/
  db/
    migrations/
    seeds/
  docs/
  tests/
```

Keep domain code cohesive. Do not create excessive one-file-per-field abstractions.

## 3. API conventions

- JSON REST API under `/api/v1` initially; version changes only for breaking contracts.
- Consistent envelope and error codes.
- UUID identifiers.
- ISO-8601 UTC timestamps.
- Server-side pagination and filtering.
- Explicit DTOs; never expose raw database models.
- Request validation at boundary and domain validation in services.
- Idempotency keys for retryable bulk operations.
- Request ID propagated to logs and errors.

## 4. Database conventions

- PostgreSQL is the source of truth.
- Foreign keys and unique constraints enforce core integrity.
- Use JSONB only for source evidence, vendor extensions, and flexible non-core metadata.
- Use normalized tables for assets, components, interfaces, connections, project membership and permissions.
- Use migrations from a clean initial schema.
- Use deterministic seeds for permission catalog and local development.
- No production demo/mock data.

## 5. Performance baseline

Measure before setting absolute SLOs:
- 1k/10k/50k assets.
- Components/interfaces/connections at realistic GPU-server ratios.
- Bulk import and upsert.
- Model template expansion.
- Asset list and asset 360 queries.
- Project switch and permission resolution.
- P50/P95/P99, throughput, slow queries, locks, CPU and memory.

Avoid:
- N+1 queries.
- per-row ORM inserts for large batches.
- loading all assets to browser memory.
- unbounded recursive relationship queries.
- giant JSON responses.
- synchronous long-running import requests.

## 6. Security baseline

- Secure, HttpOnly, SameSite cookies for browser sessions.
- CSRF protection for cookie-authenticated state-changing requests.
- Password hashing with Argon2id or a current vetted equivalent.
- Login rate limiting and generic credential failure messages.
- Server-side RBAC and project-scope checks.
- Audit security-sensitive actions.
- Secrets never stored in ordinary CMDB attributes.


## 7. Global Design System Authority

`KEEL-GLOBAL-DESIGN-SYSTEM.md` is the single visual and interaction authority for every implemented module. Module-level UI docs may only define domain-specific page content and flows. They must not redefine colors, typography, spacing, shell, buttons, tables, sheets, dialogs, status semantics or responsive behavior. Shared components live in `packages/ui` and are consumed by Login, Admin, Project, CMDB and Kickoff.


## 8. Domain context

The module boundaries and data ownership for all GPU data-center domains are defined in `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md`. The current Greenfield sequence includes Topology after CMDB and Kickoff; Fabric and Provision follow it, with Kestra as the execution foundation. The codebase must not encode GPU-only assumptions into generic Server, Switch, Project or Network abstractions.


## 9. Runtime dependency freeze

The following are the V1 runtime dependencies. Do not substitute a new infrastructure component without an ADR.

| Capability | V1 implementation | Phase | Failure behavior |
|---|---|---|---|
| Relational database | PostgreSQL 16+; enable `btree_gist` and `pg_trgm` extensions in migrations | Phase 0 | Application does not start if required extensions are unavailable |
| Object storage | S3-compatible API; MinIO in development | Phase 0 | Upload/import unavailable; existing metadata remains readable |
| Operational log pipeline | OpenTelemetry Collector -> Loki in development; no Alloy alternative in V1 | Phase 0 | Admin Logs shows backend unavailable, not empty |
| Application secrets | `SecretStore` interface; V1 encrypted PostgreSQL records using AES-256-GCM; master key injected as `KEEL_SECRET_MASTER_KEY` | Phase 0 foundation, Phase 1 Admin integration | Secret writes disabled if master key is absent; never store plaintext |
| File malware scan | ClamAV daemon (`clamd`) through `FileScanner` adapter | Phase 4 | File remains quarantined and cannot be parsed if scan is unavailable or fails |
| XLSX parsing | Excelize Go library | Phase 4 | Unsupported/corrupt workbook is isolated as a file error |
| PDF text extraction | Poppler `pdftotext` with layout preservation and page delimiters | Phase 4 | Image-only/scanned PDF is marked unsupported; no OCR in V1 |
| CSV/JSON/YAML parsing | Go standard library for CSV/JSON; `yaml.v3` for YAML | Phase 4 | Invalid file is rejected with source locator |
| AI model calls | OpenAI-compatible Chat Completions adapter through Keel AI Gateway | Phase 1/4 | Semantic enhancement disabled; deterministic/manual path continues |
| Knowledge retrieval | PostgreSQL full-text search + `pg_trgm` for CJK matching; no vector DB | Phase 4 | Skill does not make unsupported vendor assertions; manual review |
| Infrastructure execution | Kestra, introduced only after Topology | Phase 6 | Fabric/Provision execution unavailable; planning/design remains usable |

Legacy `.xls` binary workbooks are not supported in V1; convert to `.xlsx` before upload. Scanned/image-only PDFs are not supported for automatic extraction in V1; use manual structured entry. Do not add OCR or LibreOffice conversion services in this release.

## 10. SecretStore V1 contract

All runtime secrets (S3 credentials, OIDC client secrets, SMTP credentials, AI provider API keys, and future device credentials) use one `SecretStore` interface.
- V1 persistence: PostgreSQL `platform.secret_record` stores ciphertext, nonce, key_version, metadata and timestamps; encryption/decryption uses AES-256-GCM in the Go service.
- `KEEL_SECRET_MASTER_KEY` is a 32-byte key supplied through deployment environment/secret injection. It is never stored in PostgreSQL, source control, logs or API responses.
- Admin writes a secret once; APIs return only `secret_ref`, configured state and masked metadata. There is no read-back endpoint.
- Each secret has purpose, scope, owner and rotation timestamp. Access is service-side and permission-checked.
- Key rotation supports old/new key versions during migration; an operator supplies the new key and runs a controlled re-encryption job.
- Development bootstrap may read initial MinIO credentials from ignored `.env` variables and migrate them into SecretStore. No committed default secret is allowed.
- External Vault/KMS can replace the V1 storage implementation behind the same interface later; it is not a V1 deployment dependency.

## 11. OpenAPI toolchain freeze

- Redocly CLI: OpenAPI 3.1 lint and bundle.
- `oapi-codegen`: generated Go request/response models and server interfaces where applicable.
- `github.com/santhosh-tekuri/jsonschema/v6`: Draft 2020-12 validation for runtime Skill output schemas and persisted extraction envelopes.
- `openapi-typescript` + `openapi-fetch`: generated TypeScript types/client.
- CI fails on lint errors or generated-client drift. Markdown API examples are not executable contracts.


## 9. Runtime dependency freeze

The following are the V1 runtime dependencies. Do not substitute a new infrastructure component without an ADR.

| Capability | V1 implementation | Phase | Failure behavior |
|---|---|---|---|
| Relational database | PostgreSQL 16+; enable `btree_gist` and `pg_trgm` extensions in migrations | Phase 0 | Application does not start if required extensions are unavailable |
| Object storage | S3-compatible API; MinIO in development | Phase 0 | Upload/import unavailable; existing metadata remains readable |
| Operational log pipeline | OpenTelemetry Collector -> Loki in development; no Alloy alternative in V1 | Phase 0 | Admin Logs shows backend unavailable, not empty |
| Application secrets | `SecretStore` interface; V1 encrypted PostgreSQL records using AES-256-GCM; master key injected as `KEEL_SECRET_MASTER_KEY` | Phase 0 foundation, Phase 1 Admin integration | Secret writes disabled if master key is absent; never store plaintext |
| File malware scan | ClamAV daemon (`clamd`) through `FileScanner` adapter | Phase 4 | File remains quarantined and cannot be parsed if scan is unavailable or fails |
| XLSX parsing | Excelize Go library | Phase 4 | Unsupported/corrupt workbook is isolated as a file error |
| PDF text extraction | Poppler `pdftotext` with layout preservation and page delimiters | Phase 4 | Image-only/scanned PDF is marked unsupported; no OCR in V1 |
| CSV/JSON/YAML parsing | Go standard library for CSV/JSON; `yaml.v3` for YAML | Phase 4 | Invalid file is rejected with source locator |
| AI model calls | OpenAI-compatible Chat Completions adapter through Keel AI Gateway | Phase 1/4 | Semantic enhancement disabled; deterministic/manual path continues |
| Knowledge retrieval | PostgreSQL full-text search + `pg_trgm` for CJK matching; no vector DB | Phase 4 | Skill does not make unsupported vendor assertions; manual review |
| Infrastructure execution | Kestra, introduced only after Topology | Phase 6 | Fabric/Provision execution unavailable; planning/design remains usable |

Legacy `.xls` binary workbooks are not supported in V1; convert to `.xlsx` before upload. Scanned/image-only PDFs are not supported for automatic extraction in V1; use manual structured entry. Do not add OCR or LibreOffice conversion services in this release.

## 10. SecretStore V1 contract

All runtime secrets (S3 credentials, OIDC client secrets, SMTP credentials, AI provider API keys, and future device credentials) use one `SecretStore` interface.
- V1 persistence: PostgreSQL `platform.secret_record` stores ciphertext, nonce, key_version, metadata and timestamps; encryption/decryption uses AES-256-GCM in the Go service.
- `KEEL_SECRET_MASTER_KEY` is a 32-byte key supplied through deployment environment/secret injection. It is never stored in PostgreSQL, source control, logs or API responses.
- Admin writes a secret once; APIs return only `secret_ref`, configured state and masked metadata. There is no read-back endpoint.
- Each secret has purpose, scope, owner and rotation timestamp. Access is service-side and permission-checked.
- Key rotation supports old/new key versions during migration; an operator supplies the new key and runs a controlled re-encryption job.
- Development bootstrap may read initial MinIO credentials from ignored `.env` variables and migrate them into SecretStore. No committed default secret is allowed.
- External Vault/KMS can replace the V1 storage implementation behind the same interface later; it is not a V1 deployment dependency.

## 11. OpenAPI toolchain freeze

- Redocly CLI: OpenAPI 3.1 lint and bundle.
- `oapi-codegen`: generated Go request/response models and server interfaces where applicable.
- `openapi-typescript` + `openapi-fetch`: generated TypeScript types/client.
- CI fails on lint errors or generated-client drift. Markdown API examples are not executable contracts.
