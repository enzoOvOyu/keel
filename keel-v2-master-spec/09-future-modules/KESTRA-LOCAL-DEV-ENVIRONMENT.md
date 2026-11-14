# Kestra Local Development Environment

Updated: 2026-11-13

## Running service

- Edition: Kestra Open Source.
- Image: `kestra/kestra:v2.0.7` (pinned; do not replace with floating `latest` without review).
- UI/API: [http://127.0.0.1:8099](http://127.0.0.1:8099), bound to host loopback only.
- Container: `keel-v2-dev-kestra`; Compose file: `infra/dev/kestra/compose.yaml`.
- Compose project: `keel-v2-dev-kestra`; network: existing external `keel-v2-dev-net`.
- Persistent volumes: `keel-v2-dev-kestra-storage`, `keel-v2-dev-kestra-tmp`.
- Kestra is standalone; HTTP management port 8081 is not published.

## Persistence and credentials

- PostgreSQL server: existing `keel-v2-dev-postgres`, reachable internally as `postgres:5432`.
- Dedicated database: `kestra`; dedicated login role: `kestra_app`.
- Keel's `keel_dev` database and application connection remain separate. Kestra migrations run only in `kestra`.
- Locally generated database and UI Basic Auth credentials are in ignored, mode-0600 file `infra/dev/kestra/.env`. Do not copy values into documentation, source control, logs, or screenshots. The UI login name is `admin@keel.local`; read the password locally from that file.
- Local internal file storage uses the Kestra named volume. MinIO and Loki are not configured as Kestra backends in this initial deployment.

## Safe operation

Start/recreate only Kestra:

```sh
docker compose --env-file infra/dev/kestra/.env -f infra/dev/kestra/compose.yaml up -d --no-deps kestra
```

Inspect status/logs:

```sh
docker compose --env-file infra/dev/kestra/.env -f infra/dev/kestra/compose.yaml ps
docker logs --tail 100 keel-v2-dev-kestra
```

Do not run `down -v`; that would delete Kestra's persistent data. Never run the root development Compose `up` to manage Kestra; that may recreate unrelated services. V2.4 stage one now mounts the Docker socket for the existing Docker Task Runner, using its native VOLUME file handling. The container runs as root because the development named volume must be writable for plugin initialization; neither this identity nor the host socket setup constitutes production isolation acceptance.

## Keel integration notes

Keel integration is complete for the shared adapter and project workbench. The backend uses `KESTRA_URL=http://keel-v2-dev-kestra:8080` on `keel-v2-dev-net`; the development backend Compose reads the optional ignored `kestra/.env`. Configure the non-secret URL in the existing development environment file. Copy only blank templates when setting up another environment; do not commit credentials. Production uses `KESTRA_USERNAME` and the existing SecretStore's `KESTRA_PASSWORD_REF` rather than the development password bootstrap.

Enter through `/projects/:projectId/flows/jobs`, `/flows/executions` or `/flows/workbench` under the same project prefix. Native YAML/No-code/canvas and execution UI mount in-page without an iframe. Keel enforces project namespaces and separate read/author/launch/control permissions; no native credentials reach the browser. Fabric/Provision share the typed Auto Jobs API, with independent schemas. Their business workflows are not implemented by this integration; diagnostic success is not business completion. See the original integration specification §11 for the frozen delivery boundary.

## Verification at deployment

- Kestra 2.0.7 reported ready and registered its standalone worker.
- The initial HTTP 307 redirect did not establish usable authentication. Integration found the original development password failed Kestra validation; it was rotated only in the ignored credential file, and real `POST /api/v1/login` returned 204. Kestra 2 uses its authenticated cookie session and CSRF; the Go adapter owns both.
- Kestra initialized its own schema in database `kestra`.
- Integration restarted the backend to load the adapter and recreated only Kestra for the corrected local credential. Existing service ports and other module data were preserved.
- Both domain checks, fixed Flow revision, idempotent replay, native Flow creation/edit/execution, output validation, log paging, cancellation and project/RBAC isolation passed against the actual runtime. Evidence and desktop screenshots: `docs/qa/flows/`. V2.4 stage one additionally verified actual Docker Runner → SSH execution; see below. No production performance SLO is claimed.
- Startup logs include a jOOQ informational warning that PostgreSQL 17.6 is newer than the dialect's stated support matrix. Kestra nevertheless completed its migrations and became ready; monitor compatibility before upgrades.

## References

- `KESTRA-ADOPTION-AND-INTEGRATION.md` — authoritative product/integration boundary.
- Official local Docker Compose guide: https://kestra.io/docs/installation/docker-compose
- Official deployment architecture: https://kestra.io/docs/architecture/deployment-architecture

## V2.4 stage-one Docker / SSH acceptance

Run `scripts/check-flows-ssh-anchor.sh` from the repository root. It builds the pinned-base `ssh-anchor` toolchain, creates a non-production SSH target without publishing a port, bootstraps isolated credentials through the existing Keel SecretStore, and provides the key/Known Hosts through the supported OSS `SECRET_*` runtime mechanism. The existing Go Adapter validates/saves a Flow and launches a pinned Revision with a fixed-version Namespace File as its FILE input. OpenSSH enforces `StrictHostKeyChecking=yes`; Bash executes the remote read-only script, Python produces the device result, and Kestra owns TaskRun/log/output collection.

Evidence: `docs/qa/flows/stage1/ssh-execution.json`. The script removes fixture credentials and target and recreates only Kestra without temporary secrets; the test Flow/file/execution remain for traceability. The fixture is not a Monitoring Agent, SSH Bridge or production credential configuration. Repeat runs require Docker, the current backend container and existing development configuration. Override `KEEL_FLOWS_SSH_PROJECT` only to select another existing non-archived test project; default is `test-b300`.

Stage two remains unimplemented. The existing native workbench is still served; the new React workbench handlers are proposals. Full Media Library catalog/provenance/download integration is not present; current Namespace Files revisioned-script execution must not be described as a complete Media Library. See the original integration document §13 for the exact audit and boundaries.

## 2026-11-14 — V2.4 React workbench development

The current project routes are `/projects/:projectId/flows/studio`, `/flows/studio/:flowId`, `/flows/runs`, `/flows/runs/:executionId`, and `/flows/library` (all under the same project prefix). Existing Auto Jobs and business-execution routes remain supported. The former Vue host is no longer mounted. Node modules provide Monaco, its Worker and ELK locally; there is no browser CDN dependency.

Run `scripts/build-flows-resources.sh` before packaging the frontend. It builds the pinned official template catalog only, without the legacy Vue build. Configure `KEEL_FLOWS_RESOURCES` to the packaged directory in deployments; the development backend defaults to `../../apps/web/public/flows-resources` from services/api. Keep existing Kestra configuration/credentials server-side. Apply goose migrations through 00052: dispatch receipts and Namespace File provenance references. These tables do not store an alternative execution state or file bytes.

Small scripts/tool files reuse native versioned Namespace Files. A Flow's FILE inputs and `keel.script.<inputId>` labels pin signed, project-bound file revisions; the existing Adapter supplies the resolved bytes at launch. Large OS/firmware media streaming via S3 is not implemented by this stage and must not be represented as a completed Media Library.
