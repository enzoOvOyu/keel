# Execution Center worktree preview

Worktree `/tmp/keel-flows-execution-center`, branch `feat/flows-execution-center`. Open **http://localhost:5190** → Flows → Execution Center. API is **127.0.0.1:8088**. Uses normal Keel sessions and route-scoped project authorization, existing DB and Kestra; no new login or execution engine.

Build web assets with `npm run build -w @keel/web`. From `services/api`, build `CGO_ENABLED=0 go build -o /tmp/keel-flows-execution-center-server ./cmd/server`. Supply an untracked mode-0600 `/tmp/keel-flows-execution-center-backend.env` using existing secret injection, with `KEEL_ENVIRONMENT=development`, `KEEL_DISABLE_BACKGROUND_WORKERS=true`, `KEEL_AI_ENABLED=false`, `KEEL_PUBLIC_URL=http://localhost:5190`, `KEEL_HTTP_ADDR=:8080` and `KEEL_FLOWS_EXECUTION_ENVIRONMENTS_FILE=/run/keel/execution-environments.json`.

Start only this preview: `docker compose -f infra/dev/flows-execution-center-preview/compose.yaml up -d`. It runs the binary directly without migrations. Bootstrap/background consumers are disabled, so the older clean worktree cannot claim shared Fabric/Kickoff jobs or overwrite newer job definitions. Compose service names and proxy address are unique (`flows-execution-center-api`), avoiding the shared `backend` DNS alias problem recorded by the concurrent Fabric work.

Main 5174/8082, Kestra, DB and other containers are unchanged. Preview actions still act on real authorized projects; development code is not merged into main. Update only the preview backend when replacing its binary; rebuild web assets for this static Vite preview.
