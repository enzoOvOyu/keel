#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
INFRA="$ROOT/infra/dev"
if ! docker image inspect keel-minio:2025-10-15-9e49d5e >/dev/null 2>&1; then
  docker build -t keel-minio:2025-10-15-9e49d5e -f "$INFRA/docker/minio.Dockerfile" "$ROOT"
fi
exec docker compose --project-name keel-v2-dev --project-directory "$INFRA" --env-file "$INFRA/.env" -f "$INFRA/compose.yaml" up --build -d --wait --wait-timeout 300 "$@"
