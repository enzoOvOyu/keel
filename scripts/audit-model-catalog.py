#!/usr/bin/env python3
"""Read-only catalog data review against the existing CMDB API and curated seeds.
Unknown fields are coverage gaps, never invented values or new publication gates.
"""
import argparse, concurrent.futures, json, pathlib, urllib.parse, urllib.request

parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument('--session-file',type=pathlib.Path,required=True)
parser.add_argument('--project-id',required=True)
parser.add_argument('--base-url',default='http://127.0.0.1:8082')
parser.add_argument('--catalog-scope',choices=['global','tenant'],default='global')
parser.add_argument('--output',type=pathlib.Path,required=True)
a=parser.parse_args();session=json.loads(a.session_file.read_text())
def get(path):
 req=urllib.request.Request(a.base_url+'/api/v1'+path,headers={'Cookie':'keel_session='+session['token'],'X-Project-ID':a.project_id})
 with urllib.request.urlopen(req,timeout=60) as res:p=json.load(res)
 return p.get('data',p)
def collect(path):
 out=[];cursor=None
 while True:
  q={'limit':100,'catalog_scope':a.catalog_scope}
  if cursor:q['cursor']=cursor
  p=get(path+'?'+urllib.parse.urlencode(q));out+=p['items'];cursor=p.get('next_cursor')
  if not cursor:return out
entries=collect('/cmdb/catalog')
# Review fields, not requirements for accepting a partial model. Detailed values
# continue to live solely in the original Model Revision/extension schema.
fields={
 'server':['u_height','width_mm','depth_mm','extensions.system_memory_bytes'],
 'switch':['u_height','infrastructure.switch_asic','infrastructure.switch_capacity_bps','infrastructure.airflow|extensions.airflow'],
 'rack':['infrastructure.rack_height_u','width_mm','depth_mm','infrastructure.mounting_width_inches','infrastructure.usable_depth_mm'],
 'gpu':['gpu_form_factor','gpu_memory_bytes'],
 'baseboard':['width_mm','depth_mm'],
 'rack_scale_system':['width_mm','depth_mm'],
 'cable':['extensions.connector_a','extensions.connector_b','extensions.length_m','extensions.cable_construction'],
 'optic':['extensions.electrical_connector','extensions.optical_connector','extensions.aggregate_speed_bps','extensions.wavelength_nm','extensions.reach_m'],
 'adapter':['extensions.electrical_connector'],
 'dpu':['extensions.electrical_connector','extensions.aggregate_speed_bps','extensions.manufacturer_part_number'],
 'pdu':['infrastructure.input_voltage_min_v','infrastructure.input_voltage_max_v','infrastructure.outlet_count','infrastructure.outlet_type'],
 'ups':['infrastructure.rated_power_va','infrastructure.output_power_w'],
}
def value(obj,path):
 for part in path.split('.'):
  if not isinstance(obj,dict):return None
  obj=obj.get(part)
 return obj
# Source seeds are evidence-backed expected snapshots, not assumptions from names.
seed=pathlib.Path(__file__).resolve().parents[1]/'keel-v2-master-spec/04-cmdb/catalog-seed'
expected={}
for f in ['official-model-configurations.json','implementation-model-configurations.json','planning-model-enrichment.json','official-interconnect-configurations.json','generic-rack-capacity-configurations.json']:
 if not (seed/f).exists():continue
 for row in json.loads((seed/f).read_text()):
  key=row.get('model_revision_id')
  if key:expected[key]=row

def audit(e):
 model=e['model'];r=e.get('revision');kind=model['model_type'];spec=r['specification'] if r else {}
 out=dict(model_name=model['model_name'],model_id=model['model_id'],model_type=kind,manufacturer=e['manufacturer_name'],configuration=e.get('variant',{}).get('name') if e.get('variant') else None,revision_id=r['model_revision_id'] if r else None,state=r['state'] if r else None,issues=[],unknown_key_fields=[path for path in fields.get(kind,[]) if all(value(spec,option) is None for option in path.split('|'))])
 if not r:return out
 full=get('/cmdb/models/'+model['model_id']+'/revisions/'+r['model_revision_id'])
 if full['specification']!=spec:out['issues'].append('Catalog summary differs from exact revision')
 ext=spec.get('extensions') or {}
 if ext.get('product_kind') in ['cable','optic'] and ext['product_kind']!=kind:out['issues'].append('Interconnect category differs from explicit product kind')
 for field in ['length_m','aggregate_speed_bps','wavelength_nm','reach_m']:
  if ext.get(field) is not None and (not isinstance(ext[field],(int,float)) or ext[field]<=0):out['issues'].append('Invalid positive specification: '+field)
 for pair in [('typical_power_w','maximum_power_w'),('input_voltage_min_v','input_voltage_max_v'),('rail_depth_min_mm','rail_depth_max_mm')]:
  ip=spec.get('infrastructure') or {};lo,hi=ip.get(pair[0]),ip.get(pair[1])
  if lo is not None and hi is not None and lo>hi:out['issues'].append('Reversed profile bounds: '+str(pair))
 if all(ext.get(f) is not None for f in ['aggregate_speed_bps','per_optical_port_speed_bps','optical_port_count']):
  if ext['aggregate_speed_bps']!=ext['per_optical_port_speed_bps']*ext['optical_port_count']:out['issues'].append('Optical aggregate differs from declared branch sum')
 if kind=='rack' and (full.get('port_templates') or full.get('component_templates')):out['notes']=['Rack template has expected structure; do not interpret it as actual installed equipment']
 out['expected_components']={}
 for c in full.get('component_templates',[]):out['expected_components'][c['component_type']]=out['expected_components'].get(c['component_type'],0)+c['quantity']
 out['expected_ports']=len(full.get('port_templates',[]));out['source_evidence_count']=len(full['source_evidence'])
 if r['state']=='published':
  covered={x['field_path'] for x in full['source_evidence'] if x['review_state']=='approved' and x['applicable_variant_id']==full['variant_id']}
  populated=[]
  for field,v in spec.items():
   if field=='extension_schema_id':continue
   if field in ['infrastructure','extensions']:
    populated += ['specification.'+field+'.'+key for key in (v or {}) if key!='schema_version']
   else:populated.append('specification.'+field)
  for template in ['component_templates','slot_templates','interface_templates','port_templates']:
   populated += [template+'.'+v['template_path'] for v in full.get(template,[])]
  missing=[path for path in populated if path not in covered]
  if missing:out['issues'].append('Missing approved field-level evidence: '+', '.join(missing))
  if not full['source_evidence'] or any(v['review_state']!='approved' for v in full['source_evidence']):out['issues'].append('Published revision lacks approved source evidence')
 known=expected.get(r['model_revision_id'])
 if known:
  diffs=[]
  def compare(expected,actual,path='specification'):
   for k,v in expected.items():
    if isinstance(v,dict):compare(v,actual.get(k,{}) if isinstance(actual,dict) else {},path+'.'+k)
    elif not isinstance(actual,dict) or actual.get(k)!=v:diffs.append(path+'.'+k)
  compare(known['specification'],spec)
  if diffs:out['issues'].append('Curated source snapshot differs: '+', '.join(diffs))
  out['curated_snapshot_checked']=True
 return out
with concurrent.futures.ThreadPoolExecutor(max_workers=4) as pool:records=list(pool.map(audit,entries))
counts={}
for r in records:counts[r['model_type']]=counts.get(r['model_type'],0)+1
result=dict(read_only=True,api_version='CMDB 1.2.0',scope='authorized '+a.catalog_scope+' catalog; one row per configuration and exact latest revision',configurations=len(records),type_counts=counts,records_with_issues=sum(bool(r['issues']) for r in records),published_with_issues=sum(bool(r['issues']) and r['state']=='published' for r in records),curated_snapshots_checked=sum(r.get('curated_snapshot_checked',False) for r in records),unknown_semantics='Unknown key fields are documented coverage gaps, not proof of erroneous data, not a new admission gate. Future producer enrichment remains separate.',records=records)
a.output.parent.mkdir(parents=True,exist_ok=True);a.output.write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n')
print(json.dumps({k:v for k,v in result.items() if k not in ['records','unknown_semantics']}))
for r in records:
 if r['issues']:print(r['model_name'],r['state'],r['issues'])
