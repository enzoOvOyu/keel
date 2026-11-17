#!/usr/bin/env python3
"""Opt-in real Docker trials. Supply existing QA session via environment, never fixtures."""
import json
import os
import pathlib
import time
import urllib.parse
import uuid

import workbench_e2e as api


def launch(environment, script, python=False):
    ns = 'keel.p' + api.PROJECT.replace('-', '')
    task = {'id': 'script', 'type': 'io.kestra.plugin.scripts.python.Script' if python else 'io.kestra.plugin.scripts.shell.Commands'}
    task['script' if python else 'commands'] = script if python else [script]
    body = {'source': json.dumps({'id': 'qa_container_trial', 'namespace': ns, 'tasks': [task]}),
            'task_id': 'script', 'environment_id': environment, 'inputs': {},
            'environment_variables': {}, 'files': {}}
    key = str(uuid.uuid4())
    receipt, _ = api.call('POST', '/flows/workbench/script-trials', body, 202, {'Idempotency-Key': key})
    assert receipt['dispatch_state'] == 'dispatched', receipt
    replay, _ = api.call('POST', '/flows/workbench/script-trials', body, 202, {'Idempotency-Key': key})
    assert replay['execution_id'] == receipt['execution_id']
    changed = dict(body, files={'changed.txt': 'different request'})
    api.call('POST', '/flows/workbench/script-trials', changed, 409, {'Idempotency-Key': key})
    endpoint = '/flows/workbench/executions/' + receipt['execution_id']
    for _ in range(100):
        detail, _ = api.call('GET', endpoint)
        if detail['summary']['native_state'] in ['SUCCESS', 'FAILED', 'KILLED', 'WARNING']:
            break
        time.sleep(1)
    assert detail['summary']['native_state'] == 'SUCCESS', detail
    runs, _ = api.call('GET', endpoint + '/task-runs')
    task_run = next(r for r in runs['items'] if r['task_id'] == 'script_trial')
    outputs, _ = api.call('GET', endpoint + '/outputs?' + urllib.parse.urlencode({'task_run_id': task_run['task_run_id'], 'path': 'outputFiles'}))
    artifacts = {}
    for item in outputs['items']:
        if item['path'].startswith('.keel_'):
            artifacts[item['path']], _ = api.call('GET', endpoint + '/file?' + urllib.parse.urlencode({'file_ref': item['file_ref']}))
    return {'receipt': receipt, 'result': json.loads(artifacts['.keel_result.json']),
            'stdout': artifacts['.keel_stdout.txt'], 'stderr': artifacts['.keel_stderr.txt']}


def run():
    catalog, _ = api.call('GET', '/flows/workbench/execution-environments')
    assert len([x for x in catalog['items'] if x['available']]) >= 2
    nvue = launch('cumulus-nvue-5.18.3-r1', 'nv set system hostname keel-engine-check\nnv config diff')
    assert nvue['result']['exit_code'] == 1 and 'keel-engine-check' in nvue['stdout'], nvue
    invalid = launch('cumulus-nvue-5.18.3-r1', 'nv set made-up-command x')
    assert invalid['result']['exit_code'] == 1 and 'not one of' in invalid['stderr'], invalid
    python = launch('ubuntu-26.10-gpu-r1', 'import sys\nprint("REAL_PYTHON_TRIAL")\nprint("PYTHON_STDERR", file=sys.stderr)\nsys.exit(3)', True)
    assert python['result']['exit_code'] == 3 and 'REAL_PYTHON_TRIAL' in python['stdout'] and 'PYTHON_STDERR' in python['stderr'], python
    invalid_body = {'source': '{}', 'task_id': 'script', 'environment_id': 'missing', 'inputs': {}, 'environment_variables': {}, 'files': {}}
    api.call('POST', '/flows/workbench/script-trials', invalid_body, 422)
    api.call('POST', '/flows/workbench/script-trials', invalid_body, 403, {'X-CSRF-Token': ''})
    report = {'cases': {'nvue_candidate': nvue, 'nvue_invalid_command': invalid, 'python_exit_3': python},
              'idempotency_same_execution': True, 'changed_body_conflict': True,
              'missing_environment_rejected': True, 'missing_csrf_rejected': True,
              'validated_responses': api.REPORT['validated_responses'], 'requests': api.REPORT['requests']}
    out = pathlib.Path(os.environ.get('KEEL_EVIDENCE_PATH', 'docs/qa/flows/container-dry-run/api-result.json'))
    out.write_text(json.dumps(report, indent=2) + '\n')
    print(json.dumps({'passed': list(report['cases']), 'validated_responses': report['validated_responses']}))


if __name__ == '__main__':
    run()
