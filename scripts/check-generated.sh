#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
node scripts/sync-openapi-entries.mjs --check
paths=(services/api/internal/fabric/configuration-result-schema.json services/api/internal/fabric/collection-result-schema.json services/api/internal/flows/configuration-input-schema.json services/api/internal/flows/configuration-output-schema.json services/api/internal/fabric/configuration-profile-schema.json services/api/internal/fabric/configuration-preview-schema.json services/api/internal/flows/collect-input-schema.json services/api/internal/flows/collect-output-schema.json packages/contracts/fabric.json services/api/internal/fabricclient/generated.go services/api/internal/kickoff/skill/interactive-proposal.schema.json packages/contracts/flows.json services/api/internal/flowsclient/generated.go packages/contracts/kickoff.json services/api/internal/kickoffclient/generated.go services/api/internal/cmdb/observation-schema.json packages/contracts/cmdb.json services/api/internal/cmdbclient/generated.go packages/contracts/openapi.json packages/api-client/src/schema.d.ts services/api/internal/platform/httpapi/generated.go services/api/internal/platform/database)
before=$(find "${paths[@]}" -type f -exec sha256sum {} + | sort)
./scripts/generate.sh
after=$(find "${paths[@]}" -type f -exec sha256sum {} + | sort)
if [[ "$before" != "$after" ]]; then echo 'Generated contract/SQL drift detected'; exit 1; fi
