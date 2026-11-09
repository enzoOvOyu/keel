#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
INFRA="$ROOT/infra/dev"
docker compose --project-name keel-v2-dev --project-directory "$INFRA" --env-file "$INFRA/.env" -f "$INFRA/compose.yaml" ps -a
docker volume ls --filter label=com.keel.project=keel
