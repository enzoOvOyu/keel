#!/usr/bin/env bash
set -euo pipefail

tag=v1.0.0
commit=db1cd5929a7885a3074547791f5ecc4d2f891739
target=${KEEL_RAGFLOW_INSTALL_DIR:-"$HOME/.local/share/keel-ragflow/$tag"}

check() {
  docker version --format '{{.Server.Version}}'
  docker compose version
  printf 'CPU cores: '; nproc
  free -h
  df -h "$(dirname "$(docker info --format '{{.DockerRootDir}}')")"
  printf 'vm.max_map_count: '; sysctl -n vm.max_map_count
}

case "${1:-check}" in
  check) check ;;
  prepare)
    if [[ ! -d "$target/.git" ]]; then
      mkdir -p "$(dirname "$target")"
      git clone --depth 1 --branch "$tag" https://github.com/infiniflow/ragflow.git "$target"
    fi
    actual=$(git -C "$target" rev-parse HEAD)
    [[ "$actual" == "$commit" ]] || { printf 'Expected %s, found %s\n' "$commit" "$actual" >&2; exit 1; }
    printf 'Pinned RAGFlow %s at %s\n' "$tag" "$target"
    ;;
  up|ps|logs|stop)
    actual=$(git -C "$target" rev-parse HEAD)
    [[ "$actual" == "$commit" ]] || { printf 'RAGFlow checkout does not match the pinned release\n' >&2; exit 1; }
    cd "$target/docker"
    command=$1
    shift
    export RAGFLOW_IMAGE="infiniflow/ragflow:$tag"
    if [[ "$command" == up ]]; then
      exec docker compose --project-name keel-ragflow up -d "$@"
    fi
    exec docker compose --project-name keel-ragflow "$command" "$@"
    ;;
  *) printf 'Usage: %s {check|prepare|up|ps|logs|stop}\n' "$0" >&2; exit 2 ;;
esac
