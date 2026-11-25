#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
fixture="$ROOT/.keys/script-batch-ssh"
profile="$ROOT/.keys/flows-script-batches.env"
image=keel-flows-ssh-test-target:stage1
targets=(keel-v2-dev-script-target-{1,2,3})
[[ -f "$profile" ]] || { echo 'Keel local SSH execution profile is unavailable.' >&2; exit 1; }
install -d -m 0755 "$fixture"
exec 9>"$fixture/.lock"
flock 9
if [[ ! -s "$fixture/host_key" ]]; then
  ssh-keygen -q -t ed25519 -N '' -f "$fixture/host_key"
fi

# Keep the established client credential. Only its public key is staged.
updated="$(python3 - "$fixture" "$profile" "${targets[@]}" <<'PY'
import base64
import json
import os
import pathlib
import subprocess
import sys
import tempfile

fixture, profile = map(pathlib.Path, sys.argv[1:3])
targets = set(sys.argv[3:])
original = profile.read_text()
variable, sep, value = original.strip().partition("=")
if not sep or variable != "KEEL_FLOWS_SCRIPT_SSH_PROFILES":
    sys.exit("The local SSH configuration has an unexpected format.")
profiles = json.loads(value.strip().strip("'"))
matches = [p for p in profiles if any(
    set(line.split()[0].split(",")) & targets for line in p.get("known_hosts", "").splitlines() if line.strip())]
if len(matches) != 1:
    sys.exit("The three local SSH test targets must belong to one configured profile.")
current = matches[0]
secret_name = "SECRET_" + current["private_key_secret"]
env = json.loads(subprocess.check_output(["docker", "inspect", "--format", "{{json .Config.Env}}", "keel-v2-dev-kestra"]))
encoded = next((line.partition("=")[2] for line in env if line.startswith(secret_name + "=")), "")
if not encoded:
    sys.exit("The running Kestra service has no credential for its local SSH targets.")
with tempfile.NamedTemporaryFile() as key:
    key.write(base64.b64decode(encoded, validate=True))
    key.flush()
    identity = subprocess.check_output(["ssh-keygen", "-y", "-f", key.name], text=True).strip()
authorized = fixture / "authorized_keys"
authorized.write_text(identity + "\n")
authorized.chmod(0o644)

host = " ".join(subprocess.check_output(["ssh-keygen", "-y", "-f", str(fixture / "host_key")], text=True).split()[:2])
lines = current["known_hosts"].splitlines()
retained = [line for line in lines if line.strip() and not set(line.split()[0].split(",")) & targets]
desired = "\n".join(retained + [name + " " + host for name in sorted(targets)])
if current["known_hosts"].strip() != desired:
    current["known_hosts"] = desired
    with tempfile.NamedTemporaryFile("w", dir=profile.parent, delete=False) as new:
        # Compose supports a single-quoted environment value.
        new.write(variable + "='" + json.dumps(profiles, ensure_ascii=False, separators=(",", ":")).replace("'", "\\'") + "'\n")
    os.replace(new.name, profile)

backend = subprocess.run(
    ["docker", "inspect", "--format", "{{json .Config.Env}}", "keel-v2-dev-backend"],
    capture_output=True, text=True,
)
running = json.loads(backend.stdout) if backend.returncode == 0 else []
active = next((line.partition("=")[2] for line in running if line.startswith(variable + "=")), "[]")
if json.loads(active) != profiles:
    print("updated")
PY
)"

if [[ "$updated" == updated ]]; then
  docker compose --project-name keel-v2-dev --project-directory "$ROOT/infra/dev" \
    --env-file "$ROOT/infra/dev/.env" -f "$ROOT/infra/dev/compose.yaml" \
    up -d --no-deps --wait --wait-timeout 300 backend
fi

for target in "${targets[@]}"; do
  if docker container inspect "$target" >/dev/null 2>&1; then
    mount="$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/run/ssh-fixture"}}{{.Source}}{{end}}{{end}}' "$target")"
    if [[ "$mount" == /tmp/keel-script-batch-ssh ]]; then
      # Existing targets may have local state in their writable layer.
      # Rehydrate their original mount after a reboot.
      sudo -n install -d -m 0755 "$mount"
      sudo -n install -m 0600 "$fixture/host_key" "$mount/host_key"
      sudo -n install -m 0644 "$fixture/authorized_keys" "$mount/authorized_keys"
    elif [[ "$mount" != "$fixture" ]]; then
      echo "Unexpected SSH fixture mount on $target." >&2
      exit 1
    fi
    docker start "$target" >/dev/null
  else
    if ! docker image inspect "$image" >/dev/null 2>&1; then
      docker build --target ssh-test-target -t "$image" "$ROOT/infra/dev/kestra/ssh-anchor"
    fi
    docker run -d --name "$target" --restart unless-stopped --network keel-v2-dev-net \
      --label com.keel.project=keel --label com.keel.environment=development \
      --mount "type=bind,source=$fixture,destination=/run/ssh-fixture,readonly" "$image" >/dev/null
  fi
done
printf 'Keel local SSH targets started (%s).\n' "${#targets[@]}"
