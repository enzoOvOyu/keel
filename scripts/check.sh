#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
npm run format:check
npm run lint
npm run api:lint
./scripts/check-generated.sh
test -z "$(gofmt -l services/api)"
(cd services/api && go vet ./... && go test -race ./...)
npm run build
