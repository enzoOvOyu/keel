#!/usr/bin/env python3
"""Extract the unchanged Observation schema and its references for runtime validation."""
import json
from pathlib import Path
root = Path(__file__).resolve().parent.parent
source = json.loads((root / 'packages/contracts/cmdb.json').read_text())['components']['schemas']
selected = {}
def include(name):
    if name in selected:
        return
    selected[name] = source[name]
    def visit(value):
        if isinstance(value, dict):
            if '$ref' in value:
                prefix = '#/components/schemas/'
                assert value['$ref'].startswith(prefix), value['$ref']
                include(value['$ref'][len(prefix):])
            for child in value.values():
                visit(child)
        elif isinstance(value, list):
            for child in value:
                visit(child)
    visit(source[name])
include('CmdbObservationBulkCreate')
result = {'$schema': 'https://json-schema.org/draft/2020-12/schema', '$ref': '#/components/schemas/CmdbObservationBulkCreate', 'components': {'schemas': selected}}
(root / 'services/api/internal/cmdb/observation-schema.json').write_text(json.dumps(result, sort_keys=True, indent=2) + '\n')
