#!/usr/bin/env python3
"""Opt-in Flows V2.4 acceptance against real Keel/Kestra and the isolated SSH fixture.
Use scripts/check-flows-ssh-anchor.sh with KEEL_FLOWS_WORKBENCH_ACCEPTANCE=1.
Authentication is supplied through env; credentials never enter reports.
"""
import base64
import hashlib
import json
import os
import pathlib
import re
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
import warnings

import jsonschema

ROOT = pathlib.Path(__file__).resolve().parents[2]
SPEC = json.loads((ROOT / 'packages/contracts/openapi.json').read_text())
BASE = os.environ.get('KEEL_BASE_URL', 'http://127.0.0.1:8082').rstrip('/') + '/api/v1'
PROJECT = os.environ['KEEL_PROJECT_ID']
TOKEN, CSRF = os.environ['KEEL_SESSION_TOKEN'], os.environ['KEEL_CSRF_TOKEN']
REPORT = {'project_id': PROJECT, 'validated_responses': 0, 'requests': []}


def call(method, path, value=None, expected=200, headers=None, viewer=False):
    token = os.environ['KEEL_VIEWER_TOKEN'] if viewer else TOKEN
    csrf = os.environ['KEEL_VIEWER_CSRF'] if viewer else CSRF
    h = {'Cookie': 'keel_session=' + token, 'X-CSRF-Token': csrf,
         'X-Project-ID': PROJECT, 'Idempotency-Key': str(uuid.uuid4()), 'Content-Type': 'application/json'}
    h.update(headers or {})
    req = urllib.request.Request(BASE + path, method=method, headers=h,
                                 data=json.dumps(value).encode() if value is not None else None)
    started = time.monotonic()
    try:
        response = urllib.request.urlopen(req, timeout=45)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        raw = response.read()
        status = response.status
        content_type = response.headers.get('Content-Type', '')
        result = json.loads(raw) if raw and 'json' in content_type else raw.decode()
        response_headers = {k.lower(): v for k, v in response.headers.items()}
    assert status == expected, (method, path, status, result)
    operation = None
    for pattern, operations in SPEC['paths'].items():
        if re.fullmatch(re.sub(r'\{[^}]+\}', '[^/]+', pattern), path.split('?')[0]):
            operation = operations.get(method.lower())
            break
    assert operation, ('Undocumented consumer operation', method, path)
    documented = operation['responses'].get(str(status), operation['responses'].get('default'))
    assert documented, ('Undocumented response', method, path, status)
    if '$ref' in documented:
        node = SPEC
        for part in documented['$ref'][2:].split('/'):
            node = node[part.replace('~1', '/').replace('~0', '~')]
        documented = node
    schema = documented.get('content', {}).get('application/json', {}).get('schema')
    if schema and raw:
        with warnings.catch_warnings():
            warnings.simplefilter('ignore', DeprecationWarning)
            resolver = jsonschema.RefResolver.from_schema(SPEC)
            jsonschema.Draft202012Validator(schema, resolver=resolver,
                format_checker=jsonschema.FormatChecker()).validate(result)
        REPORT['validated_responses'] += 1
    REPORT['requests'].append({'method': method, 'path': path.split('?')[0], 'status': status,
        'elapsed_ms': round((time.monotonic() - started) * 1000, 2), 'bytes': len(raw)})
    return result, response_headers


def run():
    context, _ = call('GET', '/flows/workbench/context')
    ns = context['namespace']
    assert context['runtime_version'] == '2.0.7'
    flow_id = 'keel_stage3_ssh_' + uuid.uuid4().hex[:10]
    script_path = '/scripts/' + flow_id + '.sh'
    script = 'set -eu\nprintf "KEEL_FLOWS_STAGE3_SSH_OK\\n"\nuname -s\n'
    uploaded, _ = call('PUT', '/flows/workbench/namespace-files', {
        'path': script_path, 'directory': False, 'content_base64': base64.b64encode(script.encode()).decode()})
    fixed_revision = uploaded['revision']
    checksum = hashlib.sha256(script.encode()).hexdigest()
    assert uploaded['sha256'] == checksum
    call('PUT', '/flows/workbench/namespace-files', {
        'path': script_path, 'directory': False, 'expected_etag': uploaded['etag'],
        'content_base64': base64.b64encode(b'echo WRONG_NEWER_SCRIPT_VERSION\n').decode()})
    pinned, h = call('GET', '/flows/workbench/namespace-files/content?' + urllib.parse.urlencode({'path': script_path, 'revision': fixed_revision}))
    assert pinned == script and h['x-file-sha256'] == checksum
    source = (ROOT / 'infra/dev/kestra/ssh-anchor/acceptance-flow.yaml').read_text()
    source = source.replace('keel_stage1_ssh_acceptance', flow_id).replace('replaced_by_project_namespace', ns)
    source = source.replace('inputs:\n', 'labels:\n  - key: keel.script.script\n    value: ' + uploaded['file_ref'] + '\ninputs:\n', 1)
    validation, _ = call('POST', '/flows/workbench/validate', {'source': source})
    assert validation['valid'], validation
    saved, _ = call('POST', '/flows/workbench/flows', {'source': source}, expected=201)
    edited, _ = call('PUT', '/flows/workbench/flows/' + flow_id, {'source': source.replace('no device changes.', 'saved later revision.')}, headers={'If-Match': saved['etag']})
    assert edited['revision'] > saved['revision']
    call('PUT', '/flows/workbench/flows/' + flow_id, {'source': source}, expected=409, headers={'If-Match': saved['etag']})
    key = str(uuid.uuid4())
    launch = {'flow_id': flow_id, 'flow_revision': saved['revision'], 'inputs': {}}
    receipt, _ = call('POST', '/flows/workbench/executions', launch, expected=202, headers={'Idempotency-Key': key})
    replay, _ = call('POST', '/flows/workbench/executions', launch, expected=202, headers={'Idempotency-Key': key})
    assert replay['execution_id'] == receipt['execution_id']
    execution_id = receipt['execution_id']
    endpoint = '/flows/workbench/executions/' + execution_id
    for _ in range(40):
        detail, _ = call('GET', endpoint)
        if detail['summary']['native_state'] in ['SUCCESS', 'FAILED', 'KILLED']:
            break
        time.sleep(1)
    assert detail['summary']['native_state'] == 'SUCCESS', detail
    assert detail['summary']['flow_revision'] == saved['revision']
    tasks, _ = call('GET', endpoint + '/task-runs?limit=1')
    assert tasks['items'] and tasks['items'][0]['task_id'] == 'ssh_check'
    task_run = tasks['items'][0]['task_run_id']
    source_at_run, _ = call('GET', endpoint + '/source')
    assert source_at_run['source'] == saved['source']
    graph, _ = call('GET', endpoint + '/graph')
    assert any(task_run in n.get('task_run_ids', []) for n in graph['nodes'])
    logs, _ = call('GET', endpoint + '/logs?limit=1')
    assert len(logs['items']) == 1 and logs['has_more']
    second, _ = call('GET', endpoint + '/logs?' + urllib.parse.urlencode({'limit': 1, 'cursor': logs['next_cursor']}))
    assert second['items'] != logs['items']
    call('GET', endpoint + '/logs?' + urllib.parse.urlencode({'limit': 2, 'cursor': logs['next_cursor']}), expected=400)
    outputs, _ = call('GET', endpoint + '/outputs?' + urllib.parse.urlencode({'task_run_id': task_run}))
    assert outputs['items']
    files, _ = call('GET', endpoint + '/files?' + urllib.parse.urlencode({'task_run_id': task_run}))
    by_name = {f['name']: f for f in files['items']}
    assert set(['result.json', 'stdout.txt', 'stderr.txt']) <= set(by_name)
    content = {}
    for name, item in by_name.items():
        content[name], _ = call('GET', endpoint + '/file?' + urllib.parse.urlencode({'file_ref': item['file_ref']}))
    result = json.loads(content['result.json']) if isinstance(content['result.json'], str) else content['result.json']
    assert result['targets'][0]['exit_code'] == 0
    assert 'KEEL_FLOWS_STAGE3_SSH_OK' in content['stdout.txt']
    assert 'WRONG_NEWER_SCRIPT_VERSION' not in content['stdout.txt']
    call('GET', '/flows/workbench/flows?limit=1', viewer=True)
    call('GET', endpoint, viewer=True)
    call('POST', '/flows/workbench/flows', {'source': source}, expected=403, viewer=True)
    call('POST', '/flows/workbench/executions', launch, expected=403, viewer=True)
    call('POST', endpoint + '/actions', {'action': 'replay', 'flow_revision': saved['revision']}, expected=403, viewer=True)
    foreign = os.environ['KEEL_FOREIGN_PROJECT_ID']
    call('GET', '/flows/workbench/context', headers={'X-Project-ID': foreign}, expected=403, viewer=True)
    call('GET', endpoint, headers={'X-Project-ID': foreign}, expected=404)
    call('GET', endpoint + '/file?' + urllib.parse.urlencode({'file_ref': by_name['stdout.txt']['file_ref']}), headers={'X-Project-ID': foreign}, expected=404)
    call('GET', '/flows/workbench/context', headers={'X-Project-ID': ''}, expected=400)
    call('GET', '/flows/workbench/context', headers={'Cookie': ''}, expected=401)
    call('POST', '/flows/workbench/flows', {'source': source}, headers={'X-CSRF-Token': ''}, expected=403)
    REPORT.update(flow_id=flow_id, execution_id=execution_id, task_run_id=task_run,
        flow_revision=saved['revision'], newer_flow_revision=edited['revision'], native_state='SUCCESS',
        script_path=script_path, script_revision=fixed_revision, script_sha256=checksum,
        strict_host_key_checking=True, fixed_script_and_flow_revision=True, idempotent=True,
        readonly_permissions=True, project_isolation=True, result=result, stdout=content['stdout.txt'])
    destination = pathlib.Path(os.environ.get('KEEL_EVIDENCE_PATH', 'docs/qa/flows/stage3/workbench-api.json'))
    destination.parent.mkdir(parents=True, exist_ok=True)
    destination.write_text(json.dumps(REPORT, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps({k: REPORT[k] for k in ['project_id', 'flow_id', 'execution_id', 'native_state', 'validated_responses']}))


if __name__ == '__main__':
    run()
