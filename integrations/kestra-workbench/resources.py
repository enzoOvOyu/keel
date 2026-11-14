"""Materialize the pinned official community templates; runtime never downloads them."""
from pathlib import Path
import json,sys,shutil,subprocess,re,yaml
root=Path(sys.argv[1]);out=Path(sys.argv[2]);out.mkdir(parents=True,exist_ok=True)
items=[]
for kind,folder in [('flow','flows'),('dashboard','dashboards'),('app','apps')]:
 for p in sorted((root/folder).glob('*.yaml')):
  source=p.read_text();ident=p.stem
  match=re.search(r'^extend:\s*\n',source,re.M)
  metadata={}
  if match:
   metadata=(yaml.safe_load(source[match.start():]) or {}).get('extend',{})
   source=source[:match.start()]
  target=out/kind;target.mkdir(exist_ok=True)
  (target/(ident+'.yaml')).write_text(source)
  included=sorted(set(re.findall(r'^\s*type:\s*(io\.kestra\.[A-Za-z0-9_.]+)',source,re.M)))
  items.append({'id':ident,'title':metadata.get('title',ident.replace('-',' ').title()),'description':metadata.get('description',''),'shortDescription':metadata.get('shortDescription',''),'includedTasks':included,'tags':metadata.get('tags',[]),'subTags':metadata.get('subTags',[]),'kind':kind})
(out/'index.json').write_text(json.dumps(items,ensure_ascii=False))
(out/'upstream.json').write_text(json.dumps({'repository':'https://github.com/kestra-io/blueprints.git','commit':sys.argv[3] if len(sys.argv)>3 else subprocess.check_output(['git','-C',str(root),'rev-parse','HEAD'],text=True).strip(),'count':len(items)},indent=2))
print('local template sources:',len(items))
