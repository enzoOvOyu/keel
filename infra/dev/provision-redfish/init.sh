#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
umask 077
mkdir -p .keys
if [[ ! -s .keys/ca.pem || ! -s .keys/server.pem || ! -s .keys/server.key ]]; then
  openssl req -x509 -newkey rsa:2048 -nodes -sha256 -days 30 \
    -subj '/CN=Keel Provision SIM CA' -addext 'basicConstraints=critical,CA:true' \
    -keyout .keys/ca.key -out .keys/ca.pem 2>/dev/null
  openssl req -new -newkey rsa:2048 -nodes -sha256 -subj '/CN=localhost' \
    -keyout .keys/server.key -out .keys/server.csr 2>/dev/null
  openssl x509 -req -sha256 -days 30 -in .keys/server.csr \
    -CA .keys/ca.pem -CAkey .keys/ca.key -CAcreateserial -out .keys/server.pem \
    -extfile <(printf "%s\n" 'subjectAltName=IP:127.0.0.1,DNS:localhost,DNS:provision-redfish-sim' 'extendedKeyUsage=serverAuth') 2>/dev/null
  rm -f .keys/server.csr .keys/ca.srl .keys/ca.key
fi
if [[ ! -s .env.sim ]]; then
  {
    printf 'SIM_PASSWORD_1=%s\n' "$(openssl rand -hex 18)"
    printf 'SIM_PASSWORD_2=%s\n' "$(openssl rand -hex 18)"
    printf 'SIM_PASSWORD_3=%s\n' "$(openssl rand -hex 18)"
    printf 'SIM_CONTROL_TOKEN=%s\n' "$(openssl rand -hex 24)"
  } > .env.sim
fi
