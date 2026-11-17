#!/usr/bin/env python3
"""Real Kestra lifecycle/log acceptance; only dedicated local QA flows, never device commands."""
import datetime
import json
import os
import pathlib
import time
import urllib.request
import uuid
import workbench_e2e as api

OUT=pathlib.Path('docs/qa/flows/execution-lifecycle')
OUT.mkdir(parents=True,exist_ok=True)
REPORT={'flows':{},'device_commands':False}
IDS=[]

def create(name,tasks):
    flow='qa_lifecycle_'+name+'_'+uuid.uuid4().hex[:8]
    source=json.dumps({'id':flow,'namespace':'keel.p'+api.PROJECT.replace('-',''),'tasks':tasks})
    valid,_=api.call('POST','/flows/workbench/validate',{'source':source})
    assert valid['valid'],valid
    saved,_=api.call('POST','/flows/workbench/flows',{'source':source},201)
    receipt,_=api.call('POST','/flows/workbench/executions',{'flow_id':flow,'flow_revision':saved['revision'],'inputs':{}},202)
    assert receipt['dispatch_state']=='dispatched',receipt
    IDS.append(receipt['execution_id'])
    return receipt['execution_id'],saved['revision']

def detail(ex):return api.call('GET','/flows/workbench/executions/'+ex)[0]
def wait(ex,state,timeout=80):
    until=time.monotonic()+timeout
    while time.monotonic()<until:
        row=detail(ex)
        if row['summary']['native_state']==state:return row
        time.sleep(1)
    raise AssertionError(('state timeout',ex,state,row['summary']['native_state']))
def action(ex,name,revision=None):
    body={'action':name}
    if revision:body['flow_revision']=revision
    row,_=api.call('POST','/flows/workbench/executions/'+ex+'/actions',body,202)
    assert row['dispatch_state']=='dispatched',row
    target=row.get('result_execution_id') or ex
    if target not in IDS:IDS.append(target)
    return target

def run():
    ctx,_=api.call('GET','/flows/workbench/context');assert ctx['api_version']=='2.6.0'
    paused,revision=create('pause',[{'id':'before','type':'io.kestra.plugin.core.log.Log','message':'KEEL_LIFECYCLE_BEFORE'}, {'id':'wait','type':'io.kestra.plugin.core.flow.Pause','pauseDuration':'PT3M'}, {'id':'after','type':'io.kestra.plugin.core.log.Log','message':'KEEL_LIFECYCLE_AFTER'}])
    p=wait(paused,'PAUSED');assert any(h['state']=='PAUSED' for h in p['histories'])
    REPORT['flows']['paused']={'execution_id':paused,'revision':revision,'histories':p['histories']}
    resumed=action(paused,'resume');done=wait(resumed,'SUCCESS')
    assert any(h['state']=='PAUSED' for h in done['histories'])
    replay=action(resumed,'replay',revision)
    wait(replay,'PAUSED');action(replay,'resume');replayed=wait(replay,'SUCCESS')
    REPORT['flows']['resumed']={'execution_id':resumed,'histories':done['histories']}
    REPORT['flows']['replayed']={'execution_id':replay,'original_execution_id':replayed.get('original_execution_id'),'histories':replayed['histories']}
    envs,_=api.call('GET','/flows/workbench/execution-environments');image=next(e['image_ref'] for e in envs['items'] if e['environment_id'].startswith('ubuntu-') and e['available'])
    runner={'type':'io.kestra.plugin.scripts.runner.docker.Docker','pullPolicy':'NEVER','networkMode':'none','cpu':{'cpus':1},'memory':{'memory':'512MB'}}
    running,_=create('running',[{'id':'script','type':'io.kestra.plugin.scripts.shell.Commands','containerImage':image,'taskRunner':runner,'commands':["echo KEEL_LIVE_FIRST; sleep 3; echo KEEL_LIVE_SECOND; printf 'KEEL_LIVE_ERROR\\n' >&2; sleep 60"]}])
    wait(running,'RUNNING')
    req=urllib.request.Request(api.BASE+'/flows/workbench/executions/'+running+'/logs/follow?min_level=INFO',headers={'Cookie':'keel_session='+api.TOKEN,'X-Project-ID':api.PROJECT})
    events=[]
    with urllib.request.urlopen(req,timeout=20) as stream:
        assert 'text/event-stream' in stream.headers.get('Content-Type','')
        while len(events)<30:
            line=stream.readline().decode()
            if line.startswith('data: '):
                events.append(json.loads(line[6:]))
                if any('KEEL_LIVE_SECOND' in x['message'] for x in events):break
    assert any('KEEL_LIVE_FIRST' in x['message'] for x in events) and any('KEEL_LIVE_SECOND' in x['message'] for x in events),events
    REPORT['stream_events']=events
    killed=action(running,'kill');k=wait(killed,'KILLED');REPORT['flows']['killed']={'execution_id':killed,'histories':k['histories']}
    logs,_=api.call('GET','/flows/workbench/executions/'+running+'/logs?min_level=INFO')
    error,_=api.call('GET','/flows/workbench/executions/'+running+'/logs?level=ERROR')
    assert error['items'] and all(l['level']=='ERROR' for l in error['items']),error
    search,_=api.call('GET','/flows/workbench/executions/'+running+'/logs?q=KEEL_LIVE_SECOND&min_level=INFO')
    assert search['items'] and all('KEEL_LIVE_SECOND' in l['message'] for l in search['items']),search
    exported,_=api.call('GET','/flows/workbench/executions/'+running+'/logs/download?level=ERROR')
    assert 'KEEL_LIVE_ERROR' in exported and 'KEEL_LIVE_FIRST' not in exported
    failed,rev=create('retry',[{'id':'fail','type':'io.kestra.plugin.scripts.shell.Commands','containerImage':image,'taskRunner':runner,'commands':["printf 'KEEL_RETRY_ERROR\\n' >&2; exit 7"],'retry':{'type':'constant','interval':'PT1S','maxAttempts':2}}])
    wait(failed,'FAILED');runs,_=api.call('GET','/flows/workbench/executions/'+failed+'/task-runs');assert len(runs['items'][0]['attempts'])>=2,runs
    previous=detail(failed)['histories']
    restarted=action(failed,'restart',rev)
    until=time.monotonic()+80
    while time.monotonic()<until:
        f=detail(restarted)
        if f['summary']['native_state']=='FAILED' and len(f['histories'])>len(previous) and any(h['state']=='RESTARTED' for h in f['histories']):break
        time.sleep(1)
    else:raise AssertionError(('Restart did not produce a new lifecycle',f))
    REPORT['flows']['failed']={'execution_id':failed,'attempts':runs['items'][0]['attempts']}
    REPORT['flows']['restarted']={'execution_id':restarted,'histories':f['histories']}
    REPORT.update(log_selection_verified=True,filtered_download_verified=True,validated_responses=api.REPORT['validated_responses'])
    (OUT/'api-result.json').write_text(json.dumps(REPORT,indent=2)+'\n')
    print('Real lifecycle, SSE, search, level and filtered export passed.')

if __name__=='__main__':
    try:run()
    finally:
        (OUT/'partial-result.json').write_text(json.dumps(REPORT,indent=2)+'\n')
        for ex in IDS:
            try:
                if detail(ex)['summary']['native_state'] in ['RUNNING','PAUSED','QUEUED','CREATED']:
                    action(ex,'kill')
            except Exception:pass
