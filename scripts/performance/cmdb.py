#!/usr/bin/env python3
"""Opt-in HTTP benchmark against an existing isolated CMDB browser fixture.
Synthetic data only; all database constraints remain enabled. Never accepts keel_dev.
The fixture API must point at the same database. Output contains no session secrets.
"""
import argparse, concurrent.futures, hashlib, json, pathlib, re, statistics, subprocess, time, urllib.request
p=argparse.ArgumentParser();p.add_argument('--fixture',required=True);p.add_argument('--base',default='http://127.0.0.1:18082');p.add_argument('--sizes',default='1000,10000,50000');p.add_argument('--concurrency',default='5,20,50');p.add_argument('--routes',default='');p.add_argument('--output',required=True);args=p.parse_args()
f=json.loads(pathlib.Path(args.fixture).read_text());db=f['database']
if not re.fullmatch(r'keel_cmdb_ui_[a-f0-9]+',db):raise SystemExit('isolated fixture required')
for key in ['tenant','project','user']:
 if not re.fullmatch(r'[0-9a-f-]{36}',f[key]):raise SystemExit('invalid fixture scope')
def pg(sql):
 r=subprocess.run(['docker','exec','-i','keel-v2-dev-postgres','sh','-c','exec psql -X -U "$POSTGRES_USER" -d "$1" -v ON_ERROR_STOP=1 -At','sh',db],input=sql,text=True,capture_output=True)
 if r.returncode:raise RuntimeError(r.stderr[-2000:])
 return r.stdout.strip()
def ident(label):return str(__import__('uuid').UUID(hashlib.md5(('cmdb-perf-'+label).encode()).hexdigest()))
def seed(start,end):
 t=f['tenant'];project=f['project']
 sql=f"""BEGIN;
 CREATE TEMP TABLE bench_assets AS SELECT i,md5('cmdb-perf-asset-'||i)::uuid id FROM generate_series({start},{end}) i;
 CREATE TEMP TABLE bench_provenance AS SELECT jsonb_build_array(jsonb_build_object('source_system','manual','source_revision_id','synthetic-perf-v1','evidence_ref','fixture:synthetic-performance','observed_at',now(),'received_at',now(),'authority_policy_revision','14ec8826-7a61-5f34-8d75-d6847ed5d260')) value;
 INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) SELECT id,'{t}'::uuid,'server','Perf server '||lpad(i::text,6,'0') FROM bench_assets;
 INSERT INTO cmdb.asset(ci_id,tenant_id,asset_type,fact_state,planned_asset_key,provenance) SELECT id,'{t}'::uuid,'server','planned','perf-'||i,value FROM bench_assets CROSS JOIN bench_provenance;
 INSERT INTO cmdb.project_ci_assignment(assignment_id,tenant_id,ci_id,project_id,valid_from) SELECT gen_random_uuid(),'{t}'::uuid,id,'{project}',now() FROM bench_assets;
 INSERT INTO cmdb.asset_version SELECT c.tenant_id,c.ci_id,c.revision,c.ci_type,c.display_name,c.lifecycle_state,a.asset_type,a.device_subtype,a.fact_state,a.planned_asset_key,a.provenance,a.attributes,c.created_at,c.updated_at FROM cmdb.ci c JOIN cmdb.asset a USING(tenant_id,ci_id) JOIN bench_assets b ON b.id=c.ci_id;
 CREATE TEMP TABLE bench_components AS SELECT a.id root,md5('cmdb-perf-gpu-'||a.i||'-'||n)::uuid id,n FROM bench_assets a CROSS JOIN generate_series(1,8) n;
 INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) SELECT id,'{t}'::uuid,'gpu','Synthetic GPU '||n FROM bench_components;
 INSERT INTO cmdb.hardware_component(tenant_id,ci_id,component_type) SELECT '{t}'::uuid,id,'gpu' FROM bench_components;
 INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,fact_state,provenance,valid_from) SELECT gen_random_uuid(),'{t}'::uuid,id,root,root,'observed',value,now() FROM bench_components CROSS JOIN bench_provenance;
 CREATE TEMP TABLE bench_endpoints AS SELECT a.id root,md5('cmdb-perf-port-'||a.i||'-'||n)::uuid port,md5('cmdb-perf-interface-'||a.i||'-'||n)::uuid interface,n FROM bench_assets a CROSS JOIN generate_series(1,2) n;
 INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) SELECT port,'{t}'::uuid,'port','Port '||n FROM bench_endpoints UNION ALL SELECT interface,'{t}'::uuid,'interface','Interface '||n FROM bench_endpoints;
 INSERT INTO cmdb.termination_point(tenant_id,ci_id,asset_id,endpoint_kind) SELECT '{t}'::uuid,port,root,'port' FROM bench_endpoints UNION ALL SELECT '{t}'::uuid,interface,root,'interface' FROM bench_endpoints;
 INSERT INTO cmdb.network_port_period(period_id,tenant_id,ci_id,owner_asset_id,name,port_kind,supported_speed_bps,fact_state,revision,valid_from,recorded_from,provenance) SELECT gen_random_uuid(),'{t}'::uuid,port,root,'Port '||n,'ethernet',ARRAY[100000000000::bigint],'observed',1,now(),now(),value FROM bench_endpoints CROSS JOIN bench_provenance;
 INSERT INTO cmdb.network_interface_period(period_id,tenant_id,ci_id,owner_asset_id,name,interface_kind,network_purpose,port_id,fact_state,revision,valid_from,recorded_from,provenance) SELECT gen_random_uuid(),'{t}'::uuid,interface,root,'Interface '||n,'ethernet','data',port,'observed',1,now(),now(),value FROM bench_endpoints CROSS JOIN bench_provenance;
 COMMIT; ANALYZE;"""
 pg(sql)
def request(path):
 start=time.perf_counter();req=urllib.request.Request(args.base+'/api/v1'+path,headers={'Cookie':'keel_session='+f['token']})
 try:
  with urllib.request.urlopen(req,timeout=60) as r:body=r.read();status=r.status
  data=json.loads(body)
  return (time.perf_counter()-start)*1000,status,len(body),data
 except Exception as e:return (time.perf_counter()-start)*1000,getattr(e,'code',0),0,{'error':type(e).__name__}
def quantile(v,p):return round(sorted(v)[min(len(v)-1,int((len(v)-1)*p))],2)
report={'fixture':'synthetic: 8 GPU components + 2 ports + 2 interfaces per server; no model binding, cables, placements, or historical churn','environment':{'cpu':subprocess.check_output(['nproc'],text=True).strip(),'postgres':pg('select version()'),'memory':pathlib.Path('/proc/meminfo').read_text().splitlines()[0]},'results':[]}
if pathlib.Path(args.output).exists(): report=json.loads(pathlib.Path(args.output).read_text())
existing=int(pg("SELECT count(*) FROM cmdb.asset WHERE planned_asset_key LIKE 'perf-%'"))
for size in [int(x) for x in args.sizes.split(',')]:
 if size<existing:raise SystemExit('sizes must not be below existing synthetic count')
 if size>existing:
  started=time.perf_counter()
  for begin in range(existing+1,size+1,1000):
   seed(begin,min(begin+999,size));print(json.dumps({'seeded_assets':min(begin+999,size),'seconds':round(time.perf_counter()-started,2)}),flush=True)
  existing=size
 asset=ident('asset-'+str(size//2))
 routes={'assets':f'/cmdb/assets?project_id={f["project"]}&limit=50','overview_recent':f'/cmdb/assets?project_id={f["project"]}&sort=updated_at&order=desc&limit=8','search':f'/cmdb/assets?project_id={f["project"]}&q=Perf%20server%20{size//2:06d}&limit=50','asset360':f'/cmdb/assets/{asset}/360','relationships':f'/cmdb/ci/{asset}/relationships?limit=50','catalog':'/cmdb/catalog?catalog_scope=global&limit=50'}
 for concurrency in [int(x) for x in args.concurrency.split(',')]:
  for name,path in routes.items():
   if args.routes and name not in args.routes.split(','):continue
   if any(v['assets']==size and v['concurrency']==concurrency and v['route']==name for v in report['results']):continue
   warm=request(path)
   if warm[1]!=200:raise RuntimeError(f'{name}: HTTP {warm[1]} {warm[3]}')
   started=time.perf_counter()
   with concurrent.futures.ThreadPoolExecutor(max_workers=concurrency) as pool:values=list(pool.map(lambda _:request(path),range(max(30,concurrency*2))))
   lat=[v[0] for v in values];errors=sum(v[1]!=200 for v in values)
   row={'assets':size,'concurrency':concurrency,'route':name,'samples':len(values),'p50_ms':quantile(lat,.5),'p95_ms':quantile(lat,.95),'p99_ms':quantile(lat,.99),'errors':errors,'requests_per_second':round(len(values)/(time.perf_counter()-started),2)}
   report['results'].append(row);print(json.dumps(row),flush=True)
   pathlib.Path(args.output).write_text(json.dumps(report,indent=2))
   if errors:raise SystemExit('Stop on failed workload; inspect before retrying')
