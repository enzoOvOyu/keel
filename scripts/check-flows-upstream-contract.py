#!/usr/bin/env python3
"""Compare current workbench and draft operations to the OpenAPI embedded in the deployed Kestra image.
No credentials, UI SDK or private UI endpoint is used. Requires Docker and PyYAML.
"""
import hashlib
import json
from pathlib import Path
import subprocess
import yaml

ROOT = Path(__file__).resolve().parent.parent
raw = subprocess.check_output([
    'docker', 'exec', 'keel-v2-dev-kestra', 'python3', '-c',
    'import zipfile,sys; sys.stdout.buffer.write(zipfile.ZipFile("/app/kestra").read("META-INF/swagger/kestra.yml"))',
])
upstream = yaml.safe_load(raw)
proposal = yaml.safe_load((ROOT / 'contracts/openapi/proposals/flows-workbench.yaml').read_text())
if upstream['info']['version'] != proposal['x-runtime-version']:
    raise SystemExit('Kestra version changed; review the affected contract before implementation')
digest = hashlib.sha256(raw).hexdigest()
if digest != proposal['x-upstream-openapi-sha256']:
    raise SystemExit('Deployed OpenAPI hash changed; do not silently reuse the previous review')
operations = {
    op['operationId']: {'method': method.upper(), 'path': path}
    for path, methods in upstream['paths'].items()
    for method, op in methods.items()
    if isinstance(op, dict) and 'operationId' in op
}
rows = []
formal = yaml.safe_load((ROOT / 'contracts/openapi/flows.yaml').read_text())
for contract, status in [(formal, 'implemented'), (proposal, 'not_implemented')]:
    for path, methods in contract['paths'].items():
        for method, op in methods.items():
            if not isinstance(op, dict) or 'x-upstream-operation-ids' not in op:
                continue
            native = op['x-upstream-operation-ids']
            if not native and op['operationId'] not in ['listWorkbenchBlueprints', 'getWorkbenchBlueprint']:
                raise SystemExit(f"No public operation mapping: {op['operationId']}")
            rows.append({
                'operation_id': op['operationId'], 'method': method.upper(), 'path': path,
                'consumer': op['x-consumer'], 'keel_handler': status,
                'upstream_operations': [dict(operation_id=n, **operations[n]) for n in native],
            })

result = {
    'kestra_version': upstream['info']['version'], 'edition': 'OSS',
    'source': 'deployed /app/kestra!META-INF/swagger/kestra.yml; also served at /swagger/kestra.yml',
    'openapi_sha256': digest, 'operation_count': len(rows), 'implemented_count': sum(r['keel_handler']=='implemented' for r in rows),
    'remaining_draft_count': sum(r['keel_handler']=='not_implemented' for r in rows), 'operations': rows,
}
output = ROOT / 'docs/qa/flows/stage3/upstream-api-audit.json'
output.parent.mkdir(parents=True, exist_ok=True)
output.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n')
print(f"{len(rows)} formal/draft operations checked against deployed Kestra {upstream['info']['version']}; formal handlers and remaining drafts are distinguished.")
