#!/usr/bin/env bash
# Flows plus its actual aggregate clients only; no unrelated sqlc/CMDB regeneration.
set -euo pipefail
cd "$(dirname "$0")/.."
flows_check_dir=$(mktemp -d /tmp/keel-flows-contract.XXXXXX)
trap 'rm -rf "$flows_check_dir"' EXIT
node_modules/.bin/redocly lint contracts/openapi/flows.yaml
node_modules/.bin/redocly bundle contracts/openapi/flows.yaml -o "$flows_check_dir/flows.json"
node_modules/.bin/redocly bundle contracts/openapi/openapi.yaml -o "$flows_check_dir/openapi.json"
python3 - "$flows_check_dir" <<'PY'
import json,pathlib,sys
root=pathlib.Path(sys.argv[1])
for name in ['flows.json','openapi.json']:
 assert json.loads((root/name).read_text())==json.loads((pathlib.Path('packages/contracts')/name).read_text()), name+' bundle drift'
PY
node_modules/.bin/openapi-typescript "$flows_check_dir/openapi.json" -o "$flows_check_dir/schema.d.ts"
cmp packages/api-client/src/schema.d.ts "$flows_check_dir/schema.d.ts"
(
 cd services/api
 go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2 -generate types,client -package flowsclient -o "$flows_check_dir/flows.go" "$flows_check_dir/flows.json"
 go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2 -generate types,std-http -package httpapi -o "$flows_check_dir/http.go" "$flows_check_dir/openapi.json"
 cmp internal/flowsclient/generated.go "$flows_check_dir/flows.go"
 cmp internal/platform/httpapi/generated.go "$flows_check_dir/http.go"
 go test ./internal/flows ./internal/flowsclient ./internal/platform/httpapi
)
echo 'Flows OpenAPI, aggregate bundles and generated Go/TypeScript clients have no drift.'
