#!/usr/bin/env python3
"""Read only this project's ignored env; never print credentials."""
import os
import pathlib
import sys
from urllib.parse import quote
root = pathlib.Path(__file__).resolve().parent.parent
values = {}
for line in (root / 'infra/dev/.env').read_text().splitlines():
    if line.strip() and not line.lstrip().startswith('#'):
        key, value = line.split('=', 1)
        values[key] = value.strip().strip('"').strip("'")
env = os.environ.copy()
env.update(values)
env.update({
 'DATABASE_URL': 'postgresql://%s:%s@127.0.0.1:%s/%s?sslmode=disable' % (quote(values['POSTGRES_USER'], safe=''), quote(values['POSTGRES_PASSWORD'], safe=''), values.get('POSTGRES_HOST_PORT','5432'), os.environ.get('KEEL_TEST_DATABASE','keel_dev')),
 'S3_ENDPOINT': 'http://127.0.0.1:'+values.get('MINIO_API_HOST_PORT','9000'),
 'S3_REGION':'us-east-1', 'S3_BUCKET':'keel-artifacts',
 'S3_ACCESS_KEY':values['MINIO_ROOT_USER'], 'S3_SECRET_KEY':values['MINIO_ROOT_PASSWORD'],
})
os.execvpe(sys.argv[1], sys.argv[1:], env)
