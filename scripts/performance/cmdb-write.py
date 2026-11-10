#!/usr/bin/env python3
"""Measure real bulk-update commands on isolated synthetic CMDB assets only."""
import argparse,concurrent.futures,json,pathlib,re,subprocess,time,urllib.request,uuid
p=argparse.ArgumentParser();p.add_argument('--fixture',required=True);p.add_argument('--base',default='http://127.0.0.1:18082');p.add_argument('--output',required=True);args=p.parse_args()
f=json.loads(pathlib.Path(args.fixture).read_text())
if not re.fullmatch(r'keel_cmdb_ui_[a-f0-9]+',f['database']):raise SystemExit('isolated fixture required')
sql="SELECT jsonb_agg(row_to_json(v)) FROM (SELECT c.ci_id asset_id,c.revision,c.display_name FROM cmdb.ci c JOIN cmdb.asset a USING(tenant_id,ci_id) WHERE a.planned_asset_key LIKE 'perf-%' ORDER BY c.ci_id LIMIT 9600) v;"
r=subprocess.run(['docker','exec','-i','keel-v2-dev-postgres','sh','-c','exec psql -X -q -U "$POSTGRES_USER" -d "$1" -At -v ON_ERROR_STOP=1','sh',f['database']],input=sql,text=True,capture_output=True,check=True)
assets=json.loads(r.stdout)
if len(assets)!=9600:raise SystemExit('requires at least 9600 synthetic assets')
def run(items):
 data={'items':[{'asset_id':a['asset_id'],'revision':a['revision'],'patch':{'display_name':a['display_name']}} for a in items]}
 req=urllib.request.Request(args.base+'/api/v1/cmdb/assets/bulk-update',data=json.dumps(data).encode(),headers={'Cookie':'keel_session='+f['token'],'X-CSRF-Token':f['csrf'],'Idempotency-Key':str(uuid.uuid4()),'Content-Type':'application/json'})
 start=time.perf_counter()
 try:
  with urllib.request.urlopen(req,timeout=60) as response: result=json.load(response)
  return (time.perf_counter()-start)*1000,result['succeeded_count'],result['failed_count']
 except Exception:return (time.perf_counter()-start)*1000,0,len(items)
def percentile(values,fraction):return round(sorted(values)[int((len(values)-1)*fraction)],2)
rows=[];offset=0
for concurrency in [5,20,50]:
 groups=[assets[offset+i*64:offset+(i+1)*64] for i in range(concurrency*2)];offset+=concurrency*2*64;start=time.perf_counter()
 with concurrent.futures.ThreadPoolExecutor(max_workers=concurrency) as pool:results=list(pool.map(run,groups))
 latency=[r[0] for r in results];elapsed=time.perf_counter()-start;failed=sum(r[2] for r in results)
 row={'concurrency':concurrency,'batches':len(groups),'items_per_batch':64,'p50_ms':percentile(latency,.5),'p95_ms':percentile(latency,.95),'p99_ms':percentile(latency,.99),'succeeded':sum(r[1] for r in results),'failed':failed,'assets_per_second':round(sum(r[1] for r in results)/elapsed,2)}
 rows.append(row);print(json.dumps(row),flush=True);pathlib.Path(args.output).write_text(json.dumps({'workload':'real versioned updates to disjoint synthetic asset groups; audit/outbox/version writes enabled','results':rows},indent=2))
 if failed:raise SystemExit('failed workload; inspect before continuing')
