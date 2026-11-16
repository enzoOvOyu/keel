#!/bin/sh
set -e
mkdir -p /var/lib/keel-mock
chown keeltest:keeltest /var/lib/keel-mock
runuser -u keeltest -- /usr/local/bin/mock-state >/dev/null
exec /usr/sbin/sshd -D -e -h /run/ssh-fixture/host_key -o AuthorizedKeysFile=/run/ssh-fixture/authorized_keys -o PasswordAuthentication=no -o KbdInteractiveAuthentication=no -o PermitRootLogin=no -o AllowUsers=keeltest -o AcceptEnv=MOCK_INDEX
