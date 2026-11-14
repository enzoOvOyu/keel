#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
node -e 'if(Number(process.versions.node.split(".")[0])<24)throw Error("Kestra source build requires Node 24+")'
cache="$root/.cache/kestra-workbench"
mkdir -p "$cache"
output=$(mktemp -d "$cache/release.XXXXXX")
if [[ ! -d "$cache/upstream/.git" ]]; then git clone --filter=blob:none --no-checkout https://github.com/kestra-io/kestra.git "$cache/upstream"; fi
revision=49b62a2c820d37e98a1c7b63aa35fd83f960d4ec
git -C "$cache/upstream" fetch --depth 1 origin "$revision"
work=$(mktemp -d "$cache/build.XXXXXX")
git -C "$cache/upstream" archive "$revision" ui LICENSE | tar -x -C "$work"
python3 integrations/kestra-workbench/apply.py "$work/ui"
cp packages/api-client/src/schema.d.ts "$work/ui/keel/keel-contracts.d.ts"
(cd "$work/ui" && npm ci --no-audit --no-fund && node scripts/ensure-sdk.mjs && KEEL_WORKBENCH_OUTPUT="$output" node_modules/.bin/vite build --config vite.keel.config.mjs)
node integrations/kestra-workbench/finish-build.mjs "$output"
if [[ ! -d "$cache/blueprints/.git" ]]; then git clone --no-checkout https://github.com/kestra-io/blueprints.git "$cache/blueprints"; fi
blueprints_revision=8dc29343076f5f672ad3ab827c1b6d5643691d94
git -C "$cache/blueprints" fetch --depth 1 origin "$blueprints_revision"
blueprints=$(mktemp -d "$cache/blueprints.XXXXXX")
git -C "$cache/blueprints" archive "$blueprints_revision" | tar -x -C "$blueprints"
python3 integrations/kestra-workbench/resources.py "$blueprints" "$output/offline" "$blueprints_revision"
cp integrations/kestra-workbench/LICENSE "$output/LICENSE"
cp integrations/kestra-workbench/upstream.json "$output/upstream.json"
mkdir -p apps/web/public/flows-workbench
cp -a "$output/." apps/web/public/flows-workbench/
