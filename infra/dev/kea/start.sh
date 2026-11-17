#!/bin/sh
set -eu
mkdir -p /run/kea /var/lib/kea
chmod 750 /run/kea
kea-dhcp4 -c /config/dhcp4.json &
dhcp_pid=$!
kea-ctrl-agent -c /config/control.json &
control_pid=$!
trap 'kill "$dhcp_pid" "$control_pid" 2>/dev/null || true' INT TERM EXIT
while kill -0 "$dhcp_pid" 2>/dev/null && kill -0 "$control_pid" 2>/dev/null; do sleep 2; done
exit 1
