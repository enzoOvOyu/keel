#!/usr/bin/env python3
"""Validate Topology projection wire examples, including conditional view obligations."""
import copy
import json
from pathlib import Path
from jsonschema import Draft202012Validator

root = Path(__file__).resolve().parents[1]
bundle = json.loads((root / 'packages/contracts/openapi.json').read_text())
uid = '00000000-0000-4000-8000-000000000001'
context = {
    'cmdb_revision': {'revision_id': uid, 'revision': 1, 'schema_version': 'cmdb.v1',
                     'snapshot_hash': 'a' * 64, 'created_at': '2026-11-12T00:00:00Z'},
    'project_id': uid, 'deployment_id': None, 'valid_at': '2026-11-12T00:00:00Z',
    'known_at': '2026-11-12T00:00:00Z', 'release_id': None,
    'delivery_state': 'preparation', 'network_implementation': 'unavailable', 'installed': 'unavailable',
    'stage': 'planning',
}
coverage = {'total': 0, 'included': 0, 'excluded': 0, 'partial': False}
base = {'context': context, 'coverage': coverage, 'has_more': False, 'next_cursor': None}

def validate(name, value, accepted=True):
    schema = {'$ref': '#/components/schemas/' + name, 'components': bundle['components']}
    errors = list(Draft202012Validator(schema).iter_errors(value))
    assert bool(errors) != accepted, (name, accepted, [e.message for e in errors[:3]])

hierarchy = base | {'view': 'hierarchy', 'nodes': [], 'groups': [], 'boundary_groups': [],
                    'bundles': [], 'connection_coverage': coverage | {'unit': 'connection', 'visible': 0},
                    'bundle_has_more': False, 'bundle_next_cursor': None}
validate('TopologySubgraph', hierarchy)
for field in ['groups', 'boundary_groups', 'bundles', 'connection_coverage', 'bundle_has_more', 'bundle_next_cursor']:
    bad = copy.deepcopy(hierarchy)
    del bad[field]
    validate('TopologySubgraph', bad, False)
validate('TopologySubgraph', base | {'view': 'racks', 'nodes': [], 'rack_summaries': []})
validate('TopologySubgraph', base | {'view': 'racks', 'nodes': []}, False)
axis = {'items': [], 'total': 0, 'has_more': False, 'next_cursor': None}
matrix = base | {'cells': [], 'rows': axis, 'columns': axis, 'window_complete': True}
validate('TopologyMatrix', matrix)
for field in ['columns', 'window_complete']:
    bad = copy.deepcopy(matrix)
    del bad[field]
    validate('TopologyMatrix', bad, False)
gap = {'requirement_ids': ['N02'], 'kind': 'projection_unavailable', 'object_id': None,
       'field_path': None, 'affected_views': ['fabric'], 'affected_capability': 'network grouping',
       'message': 'Source mapping not implemented', 'action': 'implementation', 'count': 1}
validate('TopologyRequirementGap', gap)
validate('TopologyRequirementGap', gap | {'kind': 'anything_missing'}, False)
validate('TopologyRequirementGap', gap | {'action': 'supplement'}, False)
for section in ['components', 'expected_components', 'slots', 'realizations']:
    mapping = {'asset_id': uid, 'section': section, section: []}
    validate('TopologyRackMapping', mapping)
    del mapping[section]
    validate('TopologyRackMapping', mapping, False)
print('Topology projection contract: 23 positive/negative examples passed')
