#!/usr/bin/env python3
"""Real two-target batch using Kestra Loop, Docker runner and the same SSH fixture."""
import json
import os
import pathlib
import time
import urllib.parse
import uuid

import yaml
import workbench_e2e as api


def run():
    previous = json.loads(pathlib.Path('docs/qa/flows/stage3/workbench-api.json').read_text())
    _, headers = api.call('GET', '/flows/workbench/namespace-files/content?' + urllib.parse.urlencode({
        'path': previous['script_path'], 'revision': previous['script_revision']}))
    context, _ = api.call('GET', '/flows/workbench/context')
    source = yaml.safe_load((api.ROOT / 'infra/dev/kestra/ssh-anchor/acceptance-flow.yaml').read_text())
    source['id'] = 'keel_stage3_batch_' + uuid.uuid4().hex[:10]
    source['namespace'] = context['namespace']
    source['labels'] = [{'key': 'keel.script.script', 'value': headers['x-file-ref']}]
    task = source['tasks'][0]
    task['env']['SSH_TARGET_HOST'] = '{{ item.value }}'
    task['commands'][0] = task['commands'][0].replace('keeltest@keel-flows-ssh-test-target', 'keeltest@"$SSH_TARGET_HOST"').replace(
        "'target_id': 'keel-flows-ssh-test-target'", "'target_id': os.environ['SSH_TARGET_HOST']")
    targets = ['keel-flows-ssh-test-target', 'keel-flows-ssh-test-target-2']
    source['tasks'] = [{'id': 'targets', 'type': 'io.kestra.plugin.core.flow.Loop',
        'values': json.dumps(targets), 'concurrencyLimit': 2, 'tasks': [task]}]
    saved, _ = api.call('POST', '/flows/workbench/flows', {'source': yaml.safe_dump(source, sort_keys=False)}, expected=201)
    receipt, _ = api.call('POST', '/flows/workbench/executions', {'flow_id': source['id'],
        'flow_revision': saved['revision'], 'inputs': {}}, expected=202)
    endpoint = '/flows/workbench/executions/' + receipt['execution_id']
    for _ in range(40):
        execution, _ = api.call('GET', endpoint)
        if execution['summary']['native_state'] in ['SUCCESS', 'FAILED', 'KILLED']:
            break
        time.sleep(1)
    assert execution['summary']['native_state'] == 'SUCCESS', execution['summary']
    window = {'parent_execution_id': receipt['execution_id'], 'limit': 1}
    first, _ = api.call('GET', '/flows/workbench/executions?' + urllib.parse.urlencode(window))
    assert len(first['items']) == 1 and first['has_more']
    second, _ = api.call('GET', '/flows/workbench/executions?' + urllib.parse.urlencode({**window, 'cursor': first['next_cursor']}))
    assert len(second['items']) == 1 and not second['has_more']
    children = {'items': first['items'] + second['items']}
    results = []
    for child in children['items']:
        assert child['parent_execution_id'] == receipt['execution_id']
        assert child['native_state'] == 'SUCCESS'
        child_endpoint = '/flows/workbench/executions/' + child['execution_id']
        runs, _ = api.call('GET', child_endpoint + '/task-runs?task_id=ssh_check')
        assert len(runs['items']) == 1
        run = runs['items'][0]
        files, _ = api.call('GET', child_endpoint + '/files?task_run_id=' + run['task_run_id'])
        refs = {f['name']: f['file_ref'] for f in files['items']}
        result, _ = api.call('GET', child_endpoint + '/file?' + urllib.parse.urlencode({'file_ref': refs['result.json']}))
        result = json.loads(result)
        assert result['targets'][0]['exit_code'] == 0
        stdout, _ = api.call('GET', child_endpoint + '/file?' + urllib.parse.urlencode({'file_ref': refs['stdout.txt']}))
        assert 'KEEL_FLOWS_STAGE3_SSH_OK' in stdout
        results.append({'execution_id': child['execution_id'], 'task_run_id': run['task_run_id'], 'value': child['iteration_value'], 'result': result})
    assert {r['result']['targets'][0]['target_id'] for r in results} == set(targets)
    report = {'project_id': api.PROJECT, 'flow_id': source['id'], 'revision': saved['revision'],
        'execution_id': receipt['execution_id'], 'native_state': 'SUCCESS',
        'runner': 'Kestra Loop + Docker Task Runner + OpenSSH',
        'strict_host_key_checking': True, 'results': results, 'validated_responses': api.REPORT['validated_responses']}
    pathlib.Path('docs/qa/flows/stage3/batch.json').write_text(json.dumps(report, indent=2) + '\n')
    print(json.dumps(report))


if __name__ == '__main__':
    run()
