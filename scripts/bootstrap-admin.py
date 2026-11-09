#!/usr/bin/env python3
"""One-time deployment bootstrap; credentials never go to stdout or Git."""
import os
from pathlib import Path
import secrets
import subprocess
root=Path(__file__).resolve().parent.parent
path=root/'infra/dev/.env.bootstrap'
try:
    fd=os.open(path,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
except FileExistsError:
    values=dict(line.split('=',1) for line in path.read_text().splitlines() if '=' in line)
else:
    values={'KEEL_BOOTSTRAP_USERNAME':'admin','KEEL_BOOTSTRAP_PASSWORD':secrets.token_urlsafe(24)}
    with os.fdopen(fd,'w') as f:
        for k,v in values.items(): f.write(k+'='+v+'\n')
result=subprocess.run([str(root/'scripts/with-dev-env.py'),'go','run','./cmd/bootstrap'],cwd=root/'services/api',env={**os.environ,**values})
if result.returncode==0: print('Bootstrap complete. Initial credentials: infra/dev/.env.bootstrap (mode 600); change password after login.')
raise SystemExit(result.returncode)
