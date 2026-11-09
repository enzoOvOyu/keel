#!/usr/bin/env python3
"""Generate local credentials once; never overwrite the prepared environment."""
from pathlib import Path
import os
import secrets
root=Path(__file__).resolve().parent.parent
path=root/'infra/dev/.env'
values=(root/'infra/dev/.env.example').read_text().replace('replace-with-random-local-password',secrets.token_hex(24),1).replace('replace-with-random-local-password',secrets.token_hex(24),1).replace('replace-with-64-hex-characters',secrets.token_hex(32))
try:
    fd=os.open(path,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
except FileExistsError:
    print('Existing infra/dev/.env preserved')
else:
    with os.fdopen(fd,'w') as f:f.write(values)
    print('Created ignored infra/dev/.env with unique credentials')
