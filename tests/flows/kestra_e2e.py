#!/usr/bin/env python3
"""Safe real-runtime acceptance. Requires an authorized project session; never prints credentials.
KEEL_BASE_URL=http://127.0.0.1:8082 KEEL_PROJECT_ID=... KEEL_SESSION_TOKEN=... KEEL_CSRF_TOKEN=... python3 tests/flows/kestra_e2e.py
Creates versioned log-only Flows and binds the two diagnostic Jobs. No device or CMDB writes.
"""
import json
import os
import pathlib
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

base = os.environ.get('KEEL_BASE_URL', 'http://127.0.0.1:8082').rstrip('/') + '/api/v1'
project = os.environ['KEEL_PROJECT_ID']
token, csrf = os.environ['KEEL_SESSION_TOKEN'], os.environ['KEEL_CSRF_TOKEN']


def call(method, path, value=None, headers=None, expected=200):
    request_headers = {'Cookie': 'keel_session=' + token, 'X-CSRF-Token': csrf,
                       'X-Project-ID': project, 'Content-Type': 'application/json', 'Idempotency-Key': str(uuid.uuid4())}
    request_headers.update(headers or {})
    data = value if isinstance(value, bytes) else json.dumps(value).encode() if value is not None else None
    started = time.monotonic()
    request = urllib.request.Request(base + path, data=data, method=method, headers=request_headers)
    try:
        with urllib.request.urlopen(request, timeout=40) as response:
            raw = response.read()
            content_type = response.headers.get('Content-Type', '')
            status = response.status
    except urllib.error.HTTPError as error:
        status, raw, content_type = error.code, error.read(), error.headers.get('Content-Type', '')
    result = json.loads(raw) if 'json' in content_type and raw else raw.decode()
    if status != expected:
        raise AssertionError((method, path, status, result))
    return result, {'elapsed_ms': round((time.monotonic() - started) * 1000, 2), 'bytes': len(raw), 'status': status}


def run():
    context, _ = call('GET', '/flows/context')
    assert context['authenticated'] and context['version'] == '2.0.7'
    ns, native = context['namespace'], '/flows/native/' + project + '/api/v1/main/'
    catalog, _ = call('GET', '/auto-jobs/definitions')
    assets, _ = call('GET', '/cmdb/assets?' + urllib.parse.urlencode({'project_id': project, 'asset_type': 'server', 'limit': 1}))
    targets = [assets['items'][0]['asset_id']] if assets['items'] else []
    results = []
    for job in catalog['items']:
        domain = job['domain']
        field = 'message' if domain == 'fabric' else 'note'
        flow_id = 'keel_' + domain + '_acceptance_' + uuid.uuid4().hex[:10]
        source = f'''id: {flow_id}
namespace: {ns}
description: Safe adapter acceptance - no device changes
inputs:
  - id: keel_request
    type: JSON
tasks:
  - id: received
    type: io.kestra.plugin.core.log.Log
    message: Keel {domain} envelope received
  - id: checked
    type: io.kestra.plugin.core.log.Log
    message: Keel {domain} adapter checked - no device changes
outputs:
  - id: domain
    type: STRING
    value: {domain}
  - id: {field}
    type: STRING
    value: "{{{{ inputs.keel_request.parameters.{field} }}}}"
'''
        created, _ = call('POST', native + 'flows', source.encode(), {'Content-Type': 'application/x-yaml'})
        previous, _ = call('GET', '/flows/bindings')
        binding_revision = next((b['binding_revision'] for b in previous['items'] if b['task_key'] == job['task_key']), 0)
        binding, _ = call('PUT', '/flows/bindings', {'task_key': job['task_key'], 'flow_id': flow_id, 'flow_revision': created['revision']}, {'If-Match': str(binding_revision)})
        edited, _ = call('PUT', native + 'flows/' + ns + '/' + flow_id, source.replace('Safe adapter acceptance', 'Edited after immutable binding').encode(), {'Content-Type': 'application/x-yaml'})
        assert edited['revision'] > binding['flow_revision']
        key = str(uuid.uuid4())
        request = {'request_id': str(uuid.uuid4()), 'task_key': job['task_key'], 'input_schema_version': job['input_schema_version'],
                   'target_assets': targets, 'parameters': {field: 'Keel real-runtime acceptance'}, 'dry_run': True}
        execution, timing = call('POST', '/auto-jobs/executions', request, {'Idempotency-Key': key})
        replay, _ = call('POST', '/auto-jobs/executions', request, {'Idempotency-Key': key})
        assert replay['keel_execution_id'] == execution['keel_execution_id']
        changed = {**request, 'parameters': {field: 'Different valid payload'}}
        call('POST', '/auto-jobs/executions', changed, {'Idempotency-Key': key}, expected=409)
        for _ in range(30):
            execution, _ = call('GET', '/auto-jobs/executions/' + execution['keel_execution_id'])
            if execution['status'] in ('success', 'failed', 'cancelled'):
                break
            time.sleep(.5)
        assert execution['status'] == 'success' and execution['result_valid'] is True, execution
        assert execution['business_status'] == 'not_evaluated'
        assert execution['flow_revision'] == binding['flow_revision'] < edited['revision']
        log_page, _ = call('GET', '/auto-jobs/executions/' + execution['keel_execution_id'] + '/logs?limit=1')
        assert len(log_page['items']) == 1 and log_page['has_more'], log_page
        log_next, _ = call('GET', '/auto-jobs/executions/' + execution['keel_execution_id'] + '/logs?' + urllib.parse.urlencode({'limit': 1, 'cursor': log_page['next_cursor']}))
        assert log_next['items'][0]['task_id'] != log_page['items'][0]['task_id']
        call('GET', '/auto-jobs/executions/' + execution['keel_execution_id'] + '/logs?' + urllib.parse.urlencode({'limit': 2, 'cursor': log_page['next_cursor']}), expected=400)
        bad = {**request, 'request_id': str(uuid.uuid4()), 'parameters': {'wrong_domain_field': 'invalid'}}
        call('POST', '/auto-jobs/executions', bad, expected=422)
        foreign_target = {**request, 'request_id': str(uuid.uuid4()), 'target_assets': [str(uuid.uuid4())]}
        call('POST', '/auto-jobs/executions', foreign_target, expected=403)
        results.append({'execution': execution, 'binding': binding, 'native_latest_revision': edited['revision'],
                        'submission': timing, 'logs_first_page': log_page, 'logs_second_page': log_next,
                        'idempotent_replay': True, 'different_payload_conflict': True, 'fixed_revision_verified': True})
    call('GET', '/flows/context', headers={'X-Project-ID': ''}, expected=400)
    call('GET', '/flows/native/' + project + '/api/v1/configs', headers={'Cookie': 'kestraBasicAuthenticated=true'}, expected=401)
    call('POST', native + 'flows', b'id: foreign\nnamespace: another.project\ntasks: []', {'Content-Type': 'application/x-yaml'}, expected=403)
    call('PUT', native + 'flows/' + ns + '/' + results[0]['binding']['flow_id'], b'id: foreign\nnamespace: another.project\ntasks: []', {'Content-Type': 'application/x-yaml'}, expected=403)
    listed, list_timing = call('GET', '/auto-jobs/executions?limit=25')
    assert listed['items'] and all('request' not in item and 'outputs' not in item and 'target_count' in item for item in listed['items'])
    report = {'context': context, 'results': results, 'project_required': True, 'native_flag_is_not_authentication': True,
              'foreign_namespace_writes_rejected': True, 'foreign_targets_rejected': True, 'thin_execution_list': list_timing}
    destination = pathlib.Path(os.environ.get('KEEL_EVIDENCE_PATH', 'docs/qa/flows/api-evidence.json'))
    destination.parent.mkdir(parents=True, exist_ok=True)
    destination.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps({'domains': [x['execution']['task_key'] for x in results], 'fixed_revision': True,
                      'result_schema': True, 'logs_pagination': True, 'target_count': len(targets), 'evidence': str(destination)}))


if __name__ == '__main__':
    run()
