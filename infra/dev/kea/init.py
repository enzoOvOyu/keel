#!/usr/bin/env python3
"""Create private runtime configuration; do not bind a site interface before operator setup."""
import json, pathlib, secrets
root = pathlib.Path(__file__).resolve().parents[3] / '.keys' / 'kea'
root.mkdir(parents=True, exist_ok=True, mode=0o700)
password = root / 'password'
if not password.exists():
    password.write_text(secrets.token_urlsafe(32))
    password.chmod(0o600)
configs = {
    'dhcp4.json': {'Dhcp4': {
        'interfaces-config': {'interfaces': []},
        'control-socket': {'socket-type': 'unix', 'socket-name': '/run/kea/dhcp4.sock'},
        'lease-database': {'type': 'memfile', 'persist': True, 'name': '/var/lib/kea/leases4.csv'},
        'hooks-libraries': [{'library': '/usr/local/lib/kea-lease-cmds.so'}],
        'valid-lifetime': 3600, 'subnet4': [],
        'option-def': [{'name': 'cumulus-provision-url', 'code': 239, 'type': 'string', 'space': 'dhcp4'}]
    }},
    'control.json': {'Control-agent': {
        'http-host': '0.0.0.0', 'http-port': 18080,
        'control-sockets': {'dhcp4': {'socket-type': 'unix', 'socket-name': '/run/kea/dhcp4.sock'}},
        'authentication': {'type': 'basic', 'realm': 'Keel Kea', 'clients': [{'user': 'keel', 'password': password.read_text().strip()}]}
    }}
}
for name, config in configs.items():
    path = root / name
    if not path.exists():
        path.write_text(json.dumps(config, indent=2) + '\n')
        path.chmod(0o600)

# Add the free native lease command hook to existing installations, preserving site settings.
path=root/'dhcp4.json'
data=json.loads(path.read_text())
hooks=data['Dhcp4'].setdefault('hooks-libraries',[])
if not any('lease_cmds' in x.get('library','') or 'lease-cmds' in x.get('library','') for x in hooks):
    hooks.append({'library':'/usr/local/lib/kea-lease-cmds.so'})
    path.write_text(json.dumps(data,indent=2)+'\n')
