#!/bin/bash
set -euo pipefail
export USER="$(id -un)"
set -a
source /etc/default/nvued
set +a
mkdir -p /var/lib/nvue /run/nvue /etc/nvue.d
# Use the original NVIDIA initialization; tokens are generated inside this
# disposable container and are never baked into an image or returned to Keel.
bash /usr/lib/nvue/nvued-pre.sh > /tmp/keel-nvue-pre.log 2>&1
/usr/sbin/nvued --notice > /tmp/keel-nvued.log 2>&1 &
keel_nvue_pid=$!
for ((attempt=0;attempt<120;attempt++)); do
    if ! kill -0 "$keel_nvue_pid" 2>/dev/null; then
        tail -n 30 /tmp/keel-nvued.log >&2
        exit 70
    fi
    if [[ -S /run/nvue/nvue.sock ]]; then
        exec "$@"
    fi
    sleep 0.25
done
printf '%s\n' 'NVUE did not become ready; this environment cannot validate commands.' >&2
tail -n 30 /tmp/keel-nvued.log >&2
exit 70
