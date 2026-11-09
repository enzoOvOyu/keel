#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
npm run api:generate
(cd services/api && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2 -generate types,std-http -package httpapi -o internal/platform/httpapi/generated.go ../../packages/contracts/openapi.json)
(cd services/api && go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.29.0 generate -f ../../sqlc.yaml)
