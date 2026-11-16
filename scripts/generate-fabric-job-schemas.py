#!/usr/bin/env python3
"""Generate runtime job schemas from the single Fabric OpenAPI authority."""
import json
from pathlib import Path
root=Path(__file__).resolve().parent.parent
source=json.loads((root/'packages/contracts/fabric.json').read_text())['components']['schemas']
for name,filename in [('FabricCollectParameters','collect-input-schema.json'),('FabricCollectionOutput','collect-output-schema.json'),('FabricConfigJobParameters','configuration-input-schema.json'),('FabricConfigurationOutput','configuration-output-schema.json'),('FabricConfigProfileWrite','../fabric/configuration-profile-schema.json'),('FabricConfigPreview','../fabric/configuration-preview-schema.json'),('FabricConfiguredTarget','../fabric/configuration-result-schema.json'),('FabricCollectedDevice','../fabric/collection-result-schema.json')]:
 selected={}
 def visit(value):
  if isinstance(value,dict):
   if '$ref' in value:
    ref=value['$ref'].split('/')[-1]
    if ref not in selected:
     selected[ref]=source[ref];visit(source[ref])
   for child in value.values():visit(child)
  elif isinstance(value,list):
   for child in value:visit(child)
 selected[name]=source[name];visit(source[name])
 out={'$schema':'https://json-schema.org/draft/2020-12/schema','$ref':'#/components/schemas/'+name,'components':{'schemas':selected}}
 (root/'services/api/internal/flows'/filename).write_text(json.dumps(out,indent=2,sort_keys=True)+'\n')
