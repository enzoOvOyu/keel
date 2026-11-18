#!/usr/bin/env python3
"""Opt-in direct-script acceptance; uses existing authorized session and isolated SSH targets.
Environment: workbench_e2e.py auth + KEEL_SCRIPT_TARGETS_JSON (3 project asset/SSH target objects).
No Job registration/Flow binding; no device or CMDB modifications.
"""
import base64
import hashlib
import json
import os
import pathlib
import time
import uuid
import workbench_e2e as api


def await_batch(batch_id):
    for _ in range(90):
        detail, _ = api.call('GET', '/flows/script-batches/' + batch_id)
        if detail['summary']['dispatch_state'] == 'failed':
            raise AssertionError(detail)
        progress = detail.get('progress')
        if progress and progress['counts']['completed'] == progress['counts']['total']:
            return detail
        time.sleep(2)
    raise AssertionError(('batch did not finish', detail))


def run():
    targets = json.loads(os.environ['KEEL_SCRIPT_TARGETS_JSON'])
    assert len(targets) == 3
    profiles, _ = api.call('GET', '/flows/script-batches/options')
    credential = os.environ.get('KEEL_SCRIPT_CREDENTIAL_REF', 'dev-ssh')
    assert any(p['credential_ref'] == credential for p in profiles['profiles'])
    script = ('printf "node=%s batch=%s\\n" "$KEEL_TARGET_ID" "$KEEL_BATCH_ID"\n'
              'printf "param=%s arg=%s literal={{ intact }}\\n" "$MESSAGE" "$1"\n'
              'echo diagnostic >&2\nsleep 2\n'
              'if [ "$KEEL_TARGET_ID" = "' + targets[1]['asset_id'] + '" ]; then exit 7; fi\n')
    body = dict(name='Direct scripts · real SSH acceptance', credential_ref=credential,
                script=dict(language='shell', content=script), targets=targets,
                parameters={'MESSAGE': 'a b; $(literal)'}, arguments=['quoted value'],
                concurrency=2, timeout_seconds=30, business_ref='qa:script-batch')
    key = str(uuid.uuid4())
    receipt, _ = api.call('POST', '/flows/script-batches', body, expected=202,
                          headers={'Idempotency-Key': key})
    repeated, _ = api.call('POST', '/flows/script-batches', body, expected=202,
                           headers={'Idempotency-Key': key})
    assert repeated['batch_id'] == receipt['batch_id']
    assert repeated['execution_id'] == receipt['execution_id']
    api.call('POST', '/flows/script-batches', dict(body, name='different'), expected=409,
             headers={'Idempotency-Key': key})
    api.call('POST', '/flows/script-batches', dict(body, caller_module='fabric'), expected=400)
    api.call('POST', '/flows/script-batches', dict(body, credential_ref='unauthorized'), expected=403)
    api.call('POST', '/flows/script-batches', dict(body, targets=[dict(targets[0], asset_id=str(uuid.uuid4()))]), expected=403)
    detail = await_batch(receipt['batch_id'])
    counts = detail['progress']['counts']
    assert counts['total'] == counts['completed'] == 3 and counts['success'] == 2 and counts['failed'] == 1, detail
    assert sorted(row['exit_code'] for row in detail['progress']['items']) == [0, 0, 7]
    outputs = []
    for row in detail['progress']['items']:
        endpoint = '/flows/workbench/executions/' + row['execution_id']
        tasks, _ = api.call('GET', endpoint + '/task-runs?limit=10')
        task = next(t for t in tasks['items'] if t['task_id'] == 'run_script')
        log, _ = api.call('GET', endpoint + '/logs?task_run_id=' + task['task_run_id'] + '&limit=100')
        assert any('diagnostic' in x['message'] for x in log['items']), log
        files, _ = api.call('GET', endpoint + '/files?task_run_id=' + task['task_run_id'])
        by_name = {x['name']: x for x in files['items']}
        stdout, _ = api.call('GET', endpoint + '/file?' + __import__('urllib.parse', fromlist=['urlencode']).urlencode({'file_ref': by_name['stdout.txt']['file_ref']}))
        assert 'param=a b; $(literal) arg=quoted value literal={{ intact }}' in stdout, stdout
        assert row['target_id'] in stdout
        outputs.append({'target_id': row['target_id'], 'exit_code': row['exit_code'], 'stdout': stdout})
    single, _ = api.call('GET', '/flows/script-batches/' + receipt['batch_id'] + '?limit=1')
    assert len(single['progress']['items']) == 1 and single['progress']['counts'] == counts
    api.call('GET', '/flows/script-batches/' + receipt['batch_id'], expected=404,
             headers={'X-Project-ID': os.environ.get('KEEL_FOREIGN_PROJECT_ID', 'e17c492b-7bfb-4448-a5f9-2c1d9d4a1ecc')})
    # A signed, immutable namespace revision must survive a later edit.
    path = '/scripts/direct-python-' + uuid.uuid4().hex[:10] + '.py'
    python = 'import os,sys\nprint("PINNED_PYTHON",os.environ["MESSAGE"],sys.argv[1])\n'
    uploaded, _ = api.call('PUT', '/flows/workbench/namespace-files',
        {'path': path, 'directory': False, 'content_base64': base64.b64encode(python.encode()).decode()})
    api.call('PUT', '/flows/workbench/namespace-files',
        {'path': path, 'directory': False, 'expected_etag': uploaded['etag'], 'content_base64': base64.b64encode(b'raise Exception("WRONG_LATEST")').decode()})
    pinned_body = dict(body, name='Fixed Python script revision', targets=targets[:1],
                       script={'language': 'python', 'file_ref': uploaded['file_ref']})
    pinned, _ = api.call('POST', '/flows/script-batches', pinned_body, expected=202)
    pinned_detail = await_batch(pinned['batch_id'])
    assert pinned['script_sha256'] == hashlib.sha256(python.encode()).hexdigest()
    assert pinned_detail['progress']['counts']['success'] == 1, pinned_detail
    page, _ = api.call('GET', '/flows/script-batches?q=Direct%20scripts&limit=1')
    assert any(x['batch_id'] == receipt['batch_id'] for x in page['items'])
    result = dict(batch_id=receipt['batch_id'], execution_id=receipt['execution_id'], counts=counts,
        targets=outputs, fixed_python_batch_id=pinned['batch_id'], script_revision=uploaded['revision'],
        idempotent=True, conflicting_payload_rejected=True, spoofed_caller_rejected=True,
        project_isolation=True, unauthorized_credential_rejected=True, fixed_script_revision=True,
        whole_batch_counts_before_pagination=True, validated_responses=api.REPORT['validated_responses'])
    destination = pathlib.Path(os.environ.get('KEEL_EVIDENCE_PATH', 'docs/qa/flows/script-batches/api-result.json'))
    destination.parent.mkdir(parents=True, exist_ok=True)
    destination.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    run()
