#!/usr/bin/env bash
# Requires the existing keel-v2-dev PostgreSQL, MinIO and ClamAV services.
set -euo pipefail
cd "$(dirname "$0")/.."
database="keel_kickoff_test_$(date +%s)_$RANDOM"
docker exec keel-v2-dev-postgres sh -c 'exec createdb -U "$POSTGRES_USER" "$1"' sh "$database"
cleanup() { docker exec keel-v2-dev-postgres sh -c 'exec dropdb -U "$POSTGRES_USER" "$1"' sh "$database"; }
trap cleanup EXIT
export KEEL_TEST_DATABASE="$database"
(cd services/api && ../../scripts/with-dev-env.py go run ./cmd/migrate)
(cd services/api && INTEGRATION=1 ../../scripts/with-dev-env.py go test -p 1 ./internal/kickoff/... ./internal/kickoffcontract ./internal/platform/aigateway)
docker exec keel-v2-dev-backend go test ./internal/kickoff/ingestion -run TestDigitalPDFAndNoOCR -count=1
