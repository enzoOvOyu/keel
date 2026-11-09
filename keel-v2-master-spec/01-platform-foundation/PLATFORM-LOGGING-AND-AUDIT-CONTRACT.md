
# Platform Logging & Audit Contract

## 1. Separate operational logs from audit records

- Operational logs describe service behavior and are emitted as structured JSON to stdout/stderr.
- Audit events record security/business actions and are stored durably in PostgreSQL with immutable application-level behavior.
- Do not use the audit table as a general application log sink.
- Do not use CMDB events as audit logs.

## 2. Development log backend

Use Grafana Loki as the development log query backend and the OpenTelemetry Collector as the only V1 log/telemetry pipeline agent. Do not introduce Grafana Alloy as an alternative in V1. The Keel Admin UI is the log query surface; Grafana UI is not required for Keel users. Production may use a Loki-compatible backend through the same adapter.

The exact container image versions are pinned in the deployment lock/config, not copied as floating `latest` tags. If the log backend is unavailable, Admin Logs shows a backend-unavailable state, not an empty log result.

## 3. Required log fields

- timestamp (UTC)
- severity
- service/module
- environment
- request_id
- trace_id (when tracing is enabled)
- tenant_id/project_id (when safe and relevant)
- actor_user_id (when safe and relevant)
- operation
- entity_type/entity_id (when relevant)
- duration_ms
- result/error_code

Avoid high-cardinality labels in Loki index labels. Keep request_id, trace_id and entity identifiers as structured metadata/query fields rather than unbounded indexed labels.

## 4. Redaction

Never log passwords, cookies, access/refresh tokens, OIDC client secrets, S3 secret keys, BMC/SSH credentials, private keys or raw file content. Redact Authorization/Cookie headers and known secret field names before export.

## 5. Audit event minimum fields

`event_id, tenant_id, actor_user_id, action, target_type, target_id, scope, occurred_at, request_id, outcome, reason, before_summary, after_summary, source_ip` (source_ip only when policy permits).

Audit writes occur in the same transaction as the protected mutation where practical. If audit publication is asynchronous, use a transactional outbox; do not allow successful privileged mutations to silently lose their audit event.

## 6. Retention and access

Retention is configurable by deployment policy. Platform Admin can query logs; Tenant Admin can only query tenant-scoped logs if explicitly granted. Every audit/log query is itself audited.

