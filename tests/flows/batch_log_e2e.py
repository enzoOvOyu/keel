#!/usr/bin/env python3
"""Real batch progress acceptance; local Docker only, no device commands."""
import json,os,pathlib,sys,time,uuid
import workbench_e2e as api
OUT=pathlib.Path('docs/qa/flows/batch-log');OUT.mkdir(parents=True,exist_ok=True)

def run():
    original=api.PROJECT
    api.PROJECT='6273789a-1f92-48db-9b45-10402741c46a'
    regression,_=api.call('GET','/flows/workbench/executions/5kXL4XCS3e9XXlI9FeOYCs/batch?limit=1')
    assert regression['counts']['total']==1 and regression['counts']['failed']==1 and regression['counts']['completed']==1
    assert regression['items'][0]['started_at'].startswith('2026-11-17T06:54:18')
    assert regression['items'][0]['native_state']=='SUCCESS' and 'IDENTITY_CONFLICT' in regression['items'][0]['error']
    (OUT/'historical-batch.json').write_text(json.dumps(regression,indent=2))
    api.PROJECT=original
    foreign,_=api.call('GET','/flows/workbench/executions/5kXL4XCS3e9XXlI9FeOYCs/batch',expected=404)
    envs,_=api.call('GET','/flows/workbench/execution-environments');image=next(v['image_ref'] for v in envs['items'] if v['environment_id'].startswith('ubuntu-') and v['available'])
    flow='qa_batch_log_'+uuid.uuid4().hex[:8]
    target=[{'target_id':'qa-node-'+x,'host':'qa-node-'+x} for x in ['a','b','c']]
    command="echo START_{{ fromJson(item.value).target_id }}; sleep 4; echo RETURN_{{ fromJson(item.value).target_id }}; printf 'FILE_RETURN_{{ fromJson(item.value).target_id }}\\n' > return.txt; if [ '{{ fromJson(item.value).target_id }}' = 'qa-node-b' ]; then echo EXPECTED_FAILURE >&2; exit 7; fi"
    source=json.dumps({'id':flow,'namespace':'keel.p'+original.replace('-',''),'inputs':[{'id':'targets','type':'JSON'}],'tasks':[{'id':'devices','type':'io.kestra.plugin.core.flow.Loop','values':'{{ inputs.targets | toJson }}','concurrencyLimit':1,'transmitFailed':False,'tasks':[{'id':'script','type':'io.kestra.plugin.scripts.shell.Commands','containerImage':image,'taskRunner':{'type':'io.kestra.plugin.scripts.runner.docker.Docker','pullPolicy':'NEVER','networkMode':'none','cpu':{'cpus':1},'memory':{'memory':'512MB'}},'commands':[command],'outputFiles':['return.txt']}]}]})
    valid,_=api.call('POST','/flows/workbench/validate',{'source':source});assert valid['valid'],valid
    saved,_=api.call('POST','/flows/workbench/flows',{'source':source},201)
    receipt,_=api.call('POST','/flows/workbench/executions',{'flow_id':flow,'flow_revision':saved['revision'],'inputs':{'targets':target}},202)
    ex=receipt['execution_id'];assert receipt['dispatch_state']=='dispatched'
    (OUT/'live-execution.json').write_text(json.dumps({'execution_id':ex,'project_id':original,'flow_id':flow}))
    samples=[]
    try:
        end=time.monotonic()+100
        while time.monotonic()<end:
            batch,_=api.call('GET','/flows/workbench/executions/'+ex+'/batch?limit=1');samples.append(batch['counts'])
            assert batch['counts']['total']==3 and len(batch['items'])==1
            if batch['counts']['completed']==3:break
            time.sleep(1)
        else:raise AssertionError(('batch timeout',batch))
        assert batch['counts']['success']==2 and batch['counts']['failed']==1,batch
        assert any(0<s['completed']<3 and s['pending']>0 for s in samples),samples
        page2,_=api.call('GET','/flows/workbench/executions/'+ex+'/batch?limit=1&cursor='+batch['next_cursor']);assert page2['counts']==batch['counts'] and page2['items'][0]['label']=='qa-node-b'
        assert page2['items'][0]['started_at']>batch['items'][0]['started_at'],('Queued devices must not inherit batch creation time',batch,page2)
        child=page2['items'][0]['execution_id'];tasks,_=api.call('GET','/flows/workbench/executions/'+child+'/task-runs');assert tasks['items'][0]['native_state']=='FAILED'
        logs,_=api.call('GET','/flows/workbench/executions/'+child+'/logs?min_level=INFO');assert any('EXPECTED_FAILURE' in x['message'] for x in logs['items']),logs
        files,_=api.call('GET','/flows/workbench/executions/'+child+'/files?task_run_id='+tasks['items'][0]['task_run_id']);assert files['items'],files
        content,_=api.call('GET','/flows/workbench/executions/'+child+'/file?file_ref='+files['items'][0]['file_ref']);assert 'FILE_RETURN_qa-node-b' in content
        report={'passed':True,'execution_id':ex,'project_id':original,'flow_id':flow,'counts':batch['counts'],'progress_samples':samples,'failed_child':child,'validated_responses':api.REPORT['validated_responses'],'no_device_commands':True}
        (OUT/'api-result.json').write_text(json.dumps(report,indent=2));print('Real 3-target batch, partial progress, failure, global counts across pages, output and file read passed.')
    finally:
        try:
            d,_=api.call('GET','/flows/workbench/executions/'+ex)
            if d['summary']['native_state'] in ['CREATED','RUNNING','PAUSED','RETRYING']:api.call('POST','/flows/workbench/executions/'+ex+'/actions',{'action':'kill'},202)
        except Exception:pass
if __name__=='__main__':run()
