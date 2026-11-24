#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
node scripts/sync-openapi-entries.mjs
npm run api:generate
./node_modules/.bin/redocly bundle contracts/openapi/flows.yaml -o packages/contracts/flows.json
./node_modules/.bin/prettier --write packages/contracts/flows.json
mkdir -p services/api/internal/flowsclient
(cd services/api && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2 -generate types,client -package flowsclient -o internal/flowsclient/generated.go ../../packages/contracts/flows.json)
./node_modules/.bin/redocly bundle contracts/openapi/cmdb.yaml -o packages/contracts/cmdb.json
./node_modules/.bin/prettier --write packages/contracts/cmdb.json
./node_modules/.bin/redocly bundle contracts/openapi/kickoff.yaml -o packages/contracts/kickoff.json
./node_modules/.bin/prettier --write packages/contracts/kickoff.json
python3 scripts/generate-interactive-proposal-schema.py
mkdir -p services/api/internal/kickoffclient
(cd services/api && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2 -generate types,client -package kickoffclient -o internal/kickoffclient/generated.go ../../packages/contracts/kickoff.json)
python3 scripts/generate-observation-schema.py
mkdir -p services/api/internal/cmdbclient
(cd services/api && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2 -generate types,client,skip-prune -package cmdbclient -o internal/cmdbclient/generated.go ../../packages/contracts/cmdb.json)
(cd services/api && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2 -generate types,std-http -package httpapi -o internal/platform/httpapi/generated.go ../../packages/contracts/openapi.json)
(cd services/api && go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.29.0 generate -f ../../sqlc.yaml)

./node_modules/.bin/redocly bundle contracts/openapi/fabric.yaml -o packages/contracts/fabric.json
./node_modules/.bin/prettier --write packages/contracts/fabric.json
mkdir -p services/api/internal/fabricclient
(cd services/api && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2 -generate types,client,skip-prune -package fabricclient -o internal/fabricclient/generated.go ../../packages/contracts/fabric.json)

python3 scripts/generate-fabric-job-schemas.py
