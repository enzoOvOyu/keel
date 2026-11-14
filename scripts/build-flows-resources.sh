#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
revision=8dc29343076f5f672ad3ab827c1b6d5643691d94
resource_cache="$PWD/.cache/kestra-workbench/blueprints"
if [[ ! -d "$resource_cache/.git" ]]; then
 mkdir -p "$(dirname "$resource_cache")"
 git clone --no-checkout https://github.com/kestra-io/blueprints.git "$resource_cache"
fi
if ! git -C "$resource_cache" cat-file -e "$revision^{commit}" 2>/dev/null; then
 git -C "$resource_cache" fetch --depth 1 origin "$revision"
fi
resource_tmp=$(mktemp -d /tmp/keel-flows-resources.XXXXXX)
trap 'rm -rf "$resource_tmp"' EXIT
git -C "$resource_cache" archive "$revision" | tar -x -C "$resource_tmp"
python3 integrations/kestra-workbench/resources.py "$resource_tmp" apps/web/public/flows-resources "$revision"
cp integrations/kestra-workbench/LICENSE apps/web/public/flows-resources/LICENSE
