# Independent Flows container-trial preview

This worktree preview serves **http://localhost:5188**, with its own API on **127.0.0.1:8087**. It uses existing Keel authentication/project authorization, PostgreSQL and Kestra. Source changes stay in this worktree; main frontend 5174 and API 8082 are not restarted. Actions are real writes within the selected authorized project, not a mock or a separate database.

Build images/catalog first using `../flows-runtime/README.md`, then build `npm run build -w @keel/web` and compile `services/api/cmd/server` to `/tmp/keel-flows-dry-run-server` (`CGO_ENABLED=0 go build -o /tmp/keel-flows-dry-run-server ./cmd/server`, from `services/api`). Compose uses the existing development dependency volumes/network.

Supply a mode-0600, untracked environment file at `/tmp/keel-flows-dry-run-backend.env` (or `KEEL_FLOWS_PREVIEW_ENV`). Inject existing DB/IAM/Kestra credentials using the local environment's established secret mechanism; never copy them into the repository. Required preview overrides:

```dotenv
KEEL_ENVIRONMENT=development
KEEL_DISABLE_BACKGROUND_WORKERS=true
KEEL_FLOWS_EXECUTION_ENVIRONMENTS_FILE=/run/keel/execution-environments.json
KEEL_PUBLIC_URL=http://localhost:5188
KEEL_AI_ENABLED=false
KEEL_HTTP_ADDR=:8080
```

Use `docker compose -f infra/dev/flows-dry-run-preview/compose.yaml up -d`. The backend command runs the compiled API directly, without migrations. Development preview mode disables Kickoff/Fabric background consumers and Flows bootstrap, preventing this older worktree from claiming shared background jobs or rewriting the running application's definitions. The default application startup remains unchanged.

Stop only these two preview containers when updating their binary or closing the preview. Do not stop shared Kestra or the normal application. The catalog is bind-mounted and reread per request, so verified image updates do not require a main-service restart.
