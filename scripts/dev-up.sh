#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
INFRA="$ROOT/infra/dev"
main_compose=(docker compose --project-name keel-v2-dev --project-directory "$INFRA"
  --env-file "$INFRA/.env" -f "$INFRA/compose.yaml")

ensure_minio_image() {
  if ! docker image inspect keel-minio:2025-10-15-9e49d5e >/dev/null 2>&1; then
    docker build -t keel-minio:2025-10-15-9e49d5e -f "$INFRA/docker/minio.Dockerfile" "$ROOT"
  fi
}

if [[ ${1:-} != --all ]]; then
  ensure_minio_image
  exec "${main_compose[@]}" up --build -d --wait --wait-timeout 300 "$@"
fi

shift
wait_args=(--wait --wait-timeout 300)
recover_args=(--no-recreate --no-build "${wait_args[@]}")
build_args=("${recover_args[@]}")
case "$#:${1:-}" in
  0:) ;;
  1:--build) build_args=(--build "${wait_args[@]}") ;;
  *) printf 'Usage: %s --all [--build]\n' "$0" >&2; exit 2 ;;
esac

docker info --format '{{.ServerVersion}}' >/dev/null
failures=()
start_stack() {
  local name=$1
  shift
  printf 'Starting Keel %s\n' "$name"
  if ! "$@"; then
    failures+=("$name")
  fi
}

missing_config() {
  local name=$1 container=$2 path=$3
  if docker container inspect "$container" >/dev/null 2>&1; then
    printf 'Keel %s needs its local configuration at %s\n' "$name" "$path" >&2
    failures+=("$name")
  else
    printf 'Skipping unconfigured Keel %s\n' "$name"
  fi
}

# Main establishes the shared network and PostgreSQL database used by Kestra.
if [[ ${1:-} != --build ]] || ensure_minio_image; then
  start_stack 'core' "${main_compose[@]}" up -d "${build_args[@]}"
else
  failures+=('core')
fi

kestra="$INFRA/kestra"
if [[ -s "$kestra/.env" ]]; then
  # Keep deployment-injected Kestra secrets even when local images are rebuilt.
  start_stack 'Kestra' docker compose --project-name keel-v2-dev-kestra \
    --project-directory "$kestra" --env-file "$kestra/.env" -f "$kestra/compose.yaml" \
    up -d "${recover_args[@]}"
else
  missing_config 'Kestra' keel-v2-dev-kestra "$kestra/.env"
fi

kea_config="$ROOT/.keys/kea"
if [[ -s "$kea_config/dhcp4.json" && -s "$kea_config/control.json" && -s "$kea_config/password" ]]; then
  start_stack 'Kea' docker compose --project-name keel-kea -f "$INFRA/kea/compose.yaml" \
    up -d "${build_args[@]}"
else
  missing_config 'Kea' keel-kea "$kea_config"
fi

ragflow_install="${KEEL_RAGFLOW_INSTALL_DIR:-$HOME/.local/share/keel-ragflow/v1.0.0}"
if [[ -s "$ragflow_install/local.env" && -f "$ragflow_install/docker/docker-compose.yml" ]]; then
  start_stack 'RAGFlow' "$ROOT/infra/ragflow/manage.sh" up "${recover_args[@]}"
else
  missing_config 'RAGFlow' keel-ragflow-ragflow-cpu-1 "$ragflow_install"
fi

redfish="$INFRA/provision-redfish"
if [[ -s "$redfish/.env.sim" && -s "$redfish/.keys/server.pem" && -s "$redfish/.keys/server.key" ]]; then
  start_stack 'Redfish SIM' docker compose --project-name keel-provision-redfish-sim -f "$redfish/compose.yaml" \
    up -d "${build_args[@]}"
else
  missing_config 'Redfish SIM' keel-provision-redfish-sim-provision-redfish-sim-1 "$redfish"
fi

fabric="$INFRA/fabric/compose.stateful.yaml"
fabric_containers=$(docker ps --all --filter 'label=com.docker.compose.project=keel-fabric-acceptance' \
  --filter "label=com.docker.compose.project.config_files=$fabric" --format '{{.Label "com.docker.compose.service"}}')
fabric_config="$ROOT/.keys/fabric-acceptance"
if [[ -n "$fabric_containers" ]]; then
  if [[ -s "$fabric_config/host_key" && -s "$fabric_config/authorized_keys" ]]; then
    mapfile -t fabric_services <<< "$fabric_containers"
    start_stack 'Fabric stateful fixtures' docker compose --project-name keel-fabric-acceptance -f "$fabric" \
      up -d "${build_args[@]}" "${fabric_services[@]}"
  else
    printf 'Keel Fabric stateful fixtures need their local configuration at %s\n' "$fabric_config" >&2
    failures+=('Fabric stateful fixtures')
  fi
fi

if [[ -s "$ROOT/.keys/flows-script-batches.env" ]]; then
  for target in keel-v2-dev-script-target-{1,2,3}; do
    if docker container inspect "$target" >/dev/null 2>&1; then
      start_stack 'Flows SSH fixtures' "$ROOT/scripts/dev-script-targets-up.sh"
      break
    fi
  done
fi

if ((${#failures[@]})); then
  printf 'Keel services requiring attention\n' >&2
  printf '  %s\n' "${failures[@]}" >&2
  exit 1
fi
