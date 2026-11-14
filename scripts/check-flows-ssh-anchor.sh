#!/usr/bin/env bash
# Opt-in real, non-production SSH acceptance. No credentials or Docker commands enter the browser.
set -euo pipefail
cd "$(dirname "$0")/.."
fixture_dir="$PWD/.keys/flows-ssh-acceptance"
mkdir -p "$fixture_dir/target" docs/qa/flows/stage1
chmod 700 "$PWD/.keys" "$fixture_dir"
chmod 755 "$fixture_dir/target"
for key in client_key target/host_key; do
 if [[ ! -f "$fixture_dir/$key" ]]; then
  ssh-keygen -q -t ed25519 -N '' -f "$fixture_dir/$key"
 fi
done
cp "$fixture_dir/client_key.pub" "$fixture_dir/target/authorized_keys"
chmod 644 "$fixture_dir/target/authorized_keys"
awk '{print "keel-flows-ssh-test-target " $1 " " $2}' "$fixture_dir/target/host_key.pub" > "$fixture_dir/known_hosts"
compose=(docker compose --env-file infra/dev/kestra/.env -f infra/dev/kestra/compose.yaml)
target=(docker compose -p keel-flows-ssh-acceptance -f infra/dev/kestra/compose.ssh-test.yaml)
fixture_test=(docker exec -e KEEL_FLOWS_SSH_ACCEPTANCE=1 -e KEEL_FLOWS_SSH_FIXTURE=/workspace/.keys/flows-ssh-acceptance keel-v2-dev-backend go test ./internal/flows -count=1)
cleanup() {
 execution_status=$?
 cleanup_status=0
 trap - EXIT
 docker exec -e KEEL_FLOWS_SSH_ACCEPTANCE=1 -e KEEL_FLOWS_SSH_CLEANUP=1 keel-v2-dev-backend go test ./internal/flows -run '^TestSSHAnchorCredentialFixture$' -count=1 >/dev/null 2>&1 || cleanup_status=1
 "${target[@]}" rm -s -f ssh-test-target >/dev/null 2>&1 || cleanup_status=1
 # Recreate only Kestra without the temporary test secrets. Existing flows and volumes remain.
 "${compose[@]}" up -d --no-deps kestra >/dev/null 2>&1 || cleanup_status=1
 rm -f "$fixture_dir/runtime.env" "$fixture_dir/client_key" "$fixture_dir/client_key.pub" \
  "$fixture_dir/target/host_key" "$fixture_dir/target/host_key.pub"
 if ((cleanup_status != 0)); then
  echo 'SSH fixture cleanup failed; inspect the test credentials/target before repeating.' >&2
 fi
 if ((execution_status != 0)); then exit "$execution_status"; fi
 exit "$cleanup_status"
}
trap cleanup EXIT
docker build --target anchor -t keel-flows-ssh-anchor:stage1 infra/dev/kestra/ssh-anchor
"${target[@]}" up -d --build ssh-test-target
"${fixture_test[@]}" -run '^TestSSHAnchorCredentialFixture$'
docker exec keel-v2-dev-backend chown "$(id -u):$(id -g)" /workspace/.keys/flows-ssh-acceptance/runtime.env
docker compose --env-file infra/dev/kestra/.env --env-file "$fixture_dir/runtime.env" -f infra/dev/kestra/compose.yaml up -d --no-deps kestra
for ((attempt=0; attempt<60; attempt++)); do
 # 401 also proves the webserver is ready; authentication belongs to the existing Go Adapter.
 status=$(curl --silent -o /dev/null -w '%{http_code}' http://127.0.0.1:8099/api/v1/configs || true)
 if [[ "$status" == 200 || "$status" == 401 ]]; then break; fi
 sleep 1
done
docker exec -e KEEL_FLOWS_SSH_ACCEPTANCE=1 -e KEEL_FLOWS_SSH_FIXTURE=/workspace/.keys/flows-ssh-acceptance \
 -e KEEL_FLOWS_SSH_PROJECT="${KEEL_FLOWS_SSH_PROJECT:-test-b300}" \
 -e KEEL_FLOWS_SSH_EVIDENCE=/workspace/docs/qa/flows/stage1/ssh-execution.json \
 keel-v2-dev-backend go test ./internal/flows -run '^TestSSHAnchorLive$' -count=1 -v -timeout=3m
