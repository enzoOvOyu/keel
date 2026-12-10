"""Publish the reviewed switch portfolio into CMDB using its catalog lifecycle API."""
import copy
import hashlib
import json
import os
from http.cookiejar import CookieJar
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import HTTPCookieProcessor, Request, build_opener

ROOT = Path(__file__).resolve().parent
SOURCE = 'https://partners.nvidia.com/DocumentDetails?DocID=1151654'
CAPTURED = '2026-12-09T00:00:00Z'
LABEL = 'Spectrum 平台与参考端口 · 2026.12'
TEMPLATES = ['port_templates', 'interface_templates', 'assembly_templates', 'component_templates', 'slot_templates']
FIELDS = {'switch_optics': {'enum': ['pluggable', 'single_asic_cpo', 'multi_asic_cpo', 'front_pluggable_with_backplane']},
          'switch_asic_count': {'type': 'integer', 'minimum': 1},
          'asic_capacity_bps': {'type': 'integer', 'minimum': 1},
          'reference_ga_month': {'type': 'string', 'pattern': '^[0-9]{4}-(0[1-9]|1[0-2])$'},
          'reference_network_use': {'type': 'array', 'uniqueItems': True, 'items': {'type': 'string'}}}
for field in ('reference_portfolio_ports', 'reference_platform_ports', 'hardware_port_inventory', 'cooling', 'supply_kind', 'manufacturer_part_number'):
    FIELDS[field] = {'type': 'string', 'minLength': 1}


class Catalog:
    def __init__(self):
        self.origin = os.environ.get('KEEL_ORIGIN', 'http://localhost:8999').rstrip('/')
        self.http = build_opener(HTTPCookieProcessor(CookieJar()))
        self.csrf = ''
        self.csrf = self.call('POST', '/auth/login', {'username': os.environ['KEEL_BOOTSTRAP_USERNAME'],
                                                     'password': os.environ['KEEL_BOOTSTRAP_PASSWORD']})[0]['csrf_token']

    def call(self, method, path, body=None, etag=None):
        raw = json.dumps(body, sort_keys=True).encode() if body is not None else None
        headers = {'Origin': self.origin, 'Content-Type': 'application/json', 'X-CSRF-Token': self.csrf}
        if etag:
            headers['If-Match'] = etag
        if method in ('POST', 'PUT') and path != '/auth/login':
            headers['Idempotency-Key'] = 'spectrum-' + hashlib.sha256(path.encode() + raw).hexdigest()
        try:
            with self.http.open(Request(self.origin + '/api/v1' + path, raw, headers, method=method), timeout=90) as r:
                reply = json.load(r)
                return reply.get('data', reply), r.headers.get('ETag')
        except HTTPError as e:
            raise RuntimeError(f'{method} {path} {e.code}: {e.read().decode()[:850]}') from None

    def items(self, path, **params):
        while True:
            page, _ = self.call('GET', path + '?' + urlencode(dict(limit=200, **params)))
            yield from page['items']
            if not page.get('next_cursor'):
                break
            params['cursor'] = page['next_cursor']


def publish(api, row, vendor, schemas):
    label = 'Spectrum-6 ASIC 与端口规格 · 2026.12' if 'switch_asic_count' in row['extensions'] else LABEL
    if row.get('management_port'):
        label = 'Spectrum 平台、数据口与带外以太网口 · 2026.12'
    model = next((m for m in api.items('/cmdb/models', q=row['model'], catalog_scope='global') if
                  m['manufacturer_id'] == vendor and m['model_name'] == row['model'] and m['model_type'] == 'switch'), None)
    if not model:
        if not row.get('new_variant'):
            raise ValueError('Publish the existing exact hardware configuration first: ' + row['model'])
        model = api.call('POST', '/cmdb/models', dict(manufacturer_id=vendor, model_name=row['model'],
                         model_type='switch', catalog_scope='global', product_family=row['family']))[0]
    path = '/cmdb/models/' + model['model_id']
    variants = list(api.items(path + '/variants'))
    if not variants and row.get('new_variant'):
        variants = [api.call('POST', path + '/variants', dict(name=row['new_variant'], entity_scope='switch_system',
                   configuration_key=row['model'].lower().replace(' ', '-') + '-reference'))[0]]
    if not variants:
        raise ValueError('Missing hardware configuration for ' + row['model'])
    entries = {r['variant']['variant_id']: r['revision']['model_revision_id'] for r in
               api.items('/cmdb/catalog', model_id=model['model_id'], state='published') if r.get('revision')}
    for variant in variants:
        vid = variant['variant_id']
        base = entries.get(vid)
        previous = api.call('GET', path + '/revisions/' + base)[0] if base else {}
        if previous.get('revision_label') == label:
            assert all(previous['specification']['extensions'].get(k) == v for k,v in row['extensions'].items())
            print(row['model'], variant['name'], base, flush=True)
            continue
        if not previous and variant['name'] != row.get('new_variant'):
            continue
        spec = copy.deepcopy(previous.get('specification', {}))
        prior_schema = schemas.get(spec.get('extension_schema_id'), {})
        definition = copy.deepcopy(prior_schema.get('definition', {'type': 'object', 'additionalProperties': False, 'properties': {}}))
        for key, rule in FIELDS.items():
            if key == 'switch_optics':
                definition['properties'][key] = rule
            else:
                definition['properties'].setdefault(key, rule)
        schema = next((s for s in schemas.values() if s['definition'] == definition and s['catalog_scope'] == 'global'), None)
        if not schema:
            version = hashlib.sha256(json.dumps(definition, sort_keys=True).encode()).hexdigest()[:12]
            schema = api.call('POST', '/cmdb/model-extension-schemas', dict(name='Spectrum Ethernet switch portfolio',
                              version='2026.12.' + version, catalog_scope='global', definition=definition, source_ref=SOURCE))[0]
            schemas[schema['schema_id']] = schema
        spec['extension_schema_id'] = schema['schema_id']
        ext = spec.setdefault('extensions', {})
        infra = spec.setdefault('infrastructure', dict(category='switch', schema_version='cmdb.infrastructure.v1'))
        templates = {k: previous[k] for k in TEMPLATES if previous.get(k)}
        allowed = {'field_path','source_url','source_title','source_revision','applicable_variant_id','captured_at','review_state','unit','conditions'}
        evidence = [{k:v for k,v in item.items() if k in allowed} for item in previous.get('source_evidence', [])]

        def cite(field, page=None, url=SOURCE):
            evidence.append(dict(field_path=field, source_url=url, applicable_variant_id=vid, captured_at=CAPTURED,
                source_title='Vera Rubin NVL72 NCP Reference Design' if url == SOURCE else 'NVIDIA switch hardware specifications',
                source_revision=f'1151654 / 2026-08-12 / p. {page}' if url == SOURCE else 'Reviewed 2026-12-09', review_state='pending_review'))

        for key, value in row['extensions'].items():
            ext[key] = value
            if key == 'switch_optics' and value == 'front_pluggable_with_backplane':
                cite('specification.extensions.' + key, url=row['hardware'])
                continue
            cite('specification.extensions.' + key, 20 if key == 'reference_platform_ports' and row['page'] == 19 else row['page'])
        if infra.get('switch_asic') != row['family']:
            infra['switch_asic'] = row['family']
            cite('specification.infrastructure.switch_asic', row['page'])
        if not previous:
            infra['switch_capacity_bps'] = row['capacity_bps']
            spec['u_height'] = row['u_height']
            cite('specification.infrastructure.category', row['page'])
            cite('specification.infrastructure.switch_capacity_bps', row['page'])
            cite('specification.u_height', url=row['hardware'])
            for key, value in row.get('hardware_spec', {}).items():
                if key == 'typical_power_w':
                    infra[key] = value
                    cite('specification.infrastructure.' + key, url=row['hardware'])
                    infra['power_condition'] = 'ATIS, passive cables'
                    cite('specification.infrastructure.power_condition', url=row['hardware'])
                else:
                    spec[key] = value
                    cite('specification.' + key, url=row['hardware'])
            if row.get('hardware_inventory'):
                ext['hardware_port_inventory'] = row['hardware_inventory']
                cite('specification.extensions.hardware_port_inventory', url=row['hardware'])
            if row.get('ordering'):
                ext['manufacturer_part_number'] = row['new_variant']
                cite('specification.extensions.manufacturer_part_number', url=row['ordering'])
            if ports := row.get('ports'):
                templates['port_templates'] = []
                for n in range(1, ports['count'] + 1):
                    key = f'ports/{n}'
                    templates['port_templates'].append(dict(template_path=key, name=f'{ports["connector"]} {n}',
                        port_kind='ethernet', connector=ports['connector'], supported_speed_bps=ports['speeds_bps']))
                    cite('port_templates.' + key, url=row['hardware'])
        if management := row.get('management_port'):
            ports = templates.setdefault('port_templates', [])
            templates['port_templates'] = [p for p in ports if p['template_path'] != management['template_path']]
            templates['port_templates'].append(dict(component_template_ref=None, **management))
            cite('port_templates.' + management['template_path'], url=row['hardware'])
        body = dict(**templates, variant_id=vid, revision_label=label, specification=spec, source_evidence=evidence, initial_state='candidate')
        if base:
            body['based_on_revision_id'] = base
        draft = next((r for r in api.items(path + '/revisions') if r['variant_id'] == vid and r['revision_label'] == label and r['state'] in ('draft','candidate','pending_review')), None)
        if draft:
            rev = draft['model_revision_id']
            if draft['state'] in ('candidate','draft'):
                edit_path = path + '/revisions/' + rev
                _, etag = api.call('GET', edit_path)
                api.call('PUT', edit_path, body, etag)
        else:
            rev = api.call('POST', path + '/revisions', body)[0]['model_revision_id']
        endpoint = path + '/revisions/' + rev
        for action, states in [('submit_review', ('candidate','draft')), ('publish', ('pending_review',))]:
            current, etag = api.call('GET', endpoint)
            if current['state'] in states:
                api.call('POST', endpoint+'/transitions', dict(action=action, confirmed=True, approve_evidence=True,
                         reason='Reviewed Spectrum platform, hardware inventory and document-specific port views'), etag)
        actual = api.call('GET', endpoint)[0]
        assert actual['state'] == 'published' and actual['specification'] == spec
        for key in TEMPLATES:
            if previous:
                normalize = lambda rows: sorted(json.dumps(item, sort_keys=True) for item in rows)
                assert normalize(actual.get(key, [])) == normalize(templates.get(key, [])), key
        print(row['model'], variant['name'], rev, flush=True)


if __name__ == '__main__':
    api = Catalog()
    vendor = next(m['manufacturer_id'] for m in api.items('/cmdb/manufacturers') if m['name'] == 'NVIDIA')
    schemas = {s['schema_id']:s for s in api.items('/cmdb/model-extension-schemas')}
    for row in json.loads((ROOT / 'spectrum-switch-platforms.json').read_text()):
        publish(api, row, vendor, schemas)
