#!/usr/bin/env bash
# Verify the unimplemented candidate without touching live clients or frozen contracts.
set -euo pipefail
cd "$(dirname "$0")/.."
proposal_check_dir=$(mktemp -d /tmp/keel-flows-proposal.XXXXXX)
trap 'rm -rf "$proposal_check_dir"' EXIT
node_modules/.bin/redocly lint contracts/openapi/proposals/flows-workbench.yaml
node_modules/.bin/redocly bundle contracts/openapi/proposals/flows-workbench.yaml -o "$proposal_check_dir/contract.json"
node_modules/.bin/openapi-typescript "$proposal_check_dir/contract.json" -o "$proposal_check_dir/client.d.ts"
node_modules/.bin/tsc --noEmit --skipLibCheck --lib ES2022,DOM "$proposal_check_dir/client.d.ts"
(
 cd services/api
 go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2 -generate types,client -package workbenchproposal -o "$proposal_check_dir/generated.go" "$proposal_check_dir/contract.json"
 go test "$proposal_check_dir/generated.go"
)
echo 'Proposal lint, bundle, TypeScript generation/typecheck and Go client generation/compile passed. No live clients modified.'
