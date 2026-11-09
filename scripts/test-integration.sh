#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
# 仅在当前项目 PostgreSQL 新建随机测试库，不清理或重建开发库。
database="keel_integration_test_$(date +%s)_$RANDOM"
docker exec keel-v2-dev-postgres sh -c 'exec createdb -U "$POSTGRES_USER" "$1"' sh "$database"
cleanup() { docker exec keel-v2-dev-postgres sh -c 'exec dropdb -U "$POSTGRES_USER" "$1"' sh "$database"; }
trap cleanup EXIT
export KEEL_TEST_DATABASE="$database"
(cd services/api && ../../scripts/with-dev-env.py go run ./cmd/migrate)
(cd services/api && INTEGRATION=1 ../../scripts/with-dev-env.py go test -race -p 1 ./...)
