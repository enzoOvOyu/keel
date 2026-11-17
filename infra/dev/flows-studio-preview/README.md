# Flows script Studio preview

This serves the worktree production build as a separate frontend for the `fix/flows-studio-usability` worktree. It does not recreate Keel's main frontend/backend or alter port 5174.

```sh
npm run build -w @keel/web
docker compose -f infra/dev/flows-studio-preview/compose.yaml up -d --no-deps frontend
```

Open http://localhost:5185 and sign in with the existing Keel account. The preview uses the existing API at `backend:8080` and the same project authorization. Saved definitions therefore go to that project's real Kestra namespace; use the explicit Flows QA project for acceptance. No device execution is required to verify authoring.

The container is `keel-v2-dev-flows-studio-preview`, connected to the external `keel-v2-dev-net`. Installed frontend dependencies are mounted read-only; The preview serves only `apps/web/dist`; rebuilding this worktree updates it. Vite's writable cache lives only in the preview container's `/tmp`. The main database, volumes, services and ports are not reconfigured. An existing `keel-v2-dev-frontend:development` image and dependency volumes are required.

Only stop/remove this preview service with the above Compose file. Do not run the main development stack's lifecycle commands to manage the preview.
