#!/bin/sh
set -e
mkdir -p /var/lib/keel-mock
chown keeltest:keeltest /var/lib/keel-mock
runuser -u keeltest -- /usr/local/bin/mock-state >/dev/null
ln -sf /run/ssh-fixture/host_key /etc/ssh/ssh_host_ed25519_key
ln -sf /run/ssh-fixture/host_key.pub /etc/ssh/ssh_host_ed25519_key.pub
exec /usr/sbin/sshd -D -e -h /run/ssh-fixture/host_key \
  -o 'AuthorizedKeysFile=/run/ssh-fixture/authorized_keys .ssh/authorized_keys' \
  -o PasswordAuthentication=no -o KbdInteractiveAuthentication=no -o PermitRootLogin=no \
  -o AllowUsers=keeltest -o AcceptEnv=MOCK_INDEX
