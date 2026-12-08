#!/usr/bin/env python3
"""Publish reviewed implementation reference models through authorized CMDB APIs.

Run without --execute to inspect the local dataset. Execution creates exact named
models/configurations and immutable revisions, explicitly reviews evidence, then
verifies content and expansion previews. It never edits asset bindings or old
published revisions. Session credentials are read only from a mode-0600 file.
"""
import argparse
import copy
import datetime
import hashlib
import json
import pathlib
import stat
import urllib.error
import urllib.parse
import urllib.request

DIRECTORY = pathlib.Path(__file__).parent
CONFIGURATIONS = DIRECTORY / 'implementation-model-configurations.json'
EXTENSIONS = DIRECTORY / 'implementation-model-extensions.json'
PUBLICATION = DIRECTORY / 'implementation-model-publication.json'
FIELDS = ['specification', 'component_templates', 'slot_templates',
          'interface_templates', 'port_templates', 'source_evidence']


def write(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + '\n')


def normalized(value):
    # API adds optional nulls and approves reviewed evidence at publication.
    if isinstance(value, dict):
        return {k: (datetime.datetime.fromisoformat(v.replace('Z', '+00:00')).isoformat()
                    if k == 'captured_at' else normalized(v)) for k, v in value.items()
                if k != 'review_state' and v is not None and v != [] and v != {}}
    if isinstance(value, list):
        return sorted((normalized(v) for v in value), key=lambda v: json.dumps(v, sort_keys=True))
    return value


def engineering_content(value, fields=FIELDS):
    return normalized({k: value.get(k, []) for k in fields})


def materialize_ports(row):
    ports = copy.deepcopy(row.get('port_templates', []))
    for item in row.get('port_template_ranges', []):
        for index in range(1, item['count'] + 1):
            ports.append({
                'template_path': item['path_prefix'] + str(index),
                'name': item['name_prefix'] + str(index),
                'component_template_ref': None,
                'port_kind': item['port_kind'],
                'connector': item['connector'],
                'supported_speed_bps': item['supported_speed_bps'],
                'breakout_modes': [
                    {**mode, 'requires_disabled_template_paths': []}
                    for mode in item.get('breakout_modes', [])
                ],
            })
    return ports


def source_evidence(row):
    paths = []
    for name, value in row['specification'].items():
        if name == 'extension_schema_id':
            continue
        if name in ['extensions', 'infrastructure']:
            paths.extend('specification.' + name + '.' + key for key in value if key != 'schema_version')
        else:
            paths.append('specification.' + name)
    for name in (*FIELDS[1:-1], 'assembly_templates'):
        paths.extend(name + '.' + template['template_path'] for template in row.get(name, []))
    evidence = []
    for path in paths:
        urls = [row['source_url']]
        other = row.get('other_source_urls', [])
        if path.startswith('specification.extensions.') and any(x in path for x in ['manufacturer_part_number', 'legacy_opn', 'lifecycle_phase', 'airflow', 'supply_kind']):
            ordering = [u for u in other if 'ordering' in u]
            urls = ordering or urls
        elif path.startswith('port_templates.'):
            urls += [u for u in other if 'introduction' in u or 'interconnect-for' in u]
        elif row['key'].startswith('mfp7e30-') and not path.endswith('length_m'):
            urls = [u for u in other if 'ordering' not in u] or urls
        urls = row.get('field_sources', {}).get(path, urls)
        for url in urls:
            evidence.append({'field_path': path, 'source_url': url,
                             'source_title': row['model_name'] + ' official exact reference facts',
                             'source_revision': row.get('source_revision', 'retrieved-2026-11-12; reviewed field-level reference, not a webpage checksum'),
                             'captured_at': row['captured_at'], 'applicable_variant_id': row['variant_id'],
                             'review_state': 'pending_review', 'unit': None})
    return evidence


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--base-url', default='http://127.0.0.1:8082')
    parser.add_argument('--session-file', type=pathlib.Path)
    parser.add_argument('--project-id')
    parser.add_argument('--configurations', type=pathlib.Path, default=CONFIGURATIONS)
    parser.add_argument('--extensions', type=pathlib.Path, default=EXTENSIONS)
    parser.add_argument('--publication', type=pathlib.Path, default=PUBLICATION)
    parser.add_argument('--execute', action='store_true')
    args = parser.parse_args()
    rows = json.loads(args.configurations.read_text())
    schemas = json.loads(args.extensions.read_text())
    if not args.execute:
        print(json.dumps({'configurations': len(rows), 'extension_schemas': len(schemas),
                          'keys': [r['key'] for r in rows], 'asset_bindings_changed': 0}))
        return
    if not args.session_file or not args.project_id:
        parser.error('--execute requires --session-file and --project-id')
    if stat.S_IMODE(args.session_file.stat().st_mode) != 0o600:
        parser.error('Session file must have mode 0600')
    session = json.loads(args.session_file.read_text())

    def request(method, path, body=None, etag=None):
        raw = json.dumps(body, sort_keys=True).encode() if body is not None else None
        digest = hashlib.sha256((method + ':' + path + ':').encode() + (raw or b'')).hexdigest()
        headers = {'Content-Type': 'application/json', 'Cookie': 'keel_session=' + session['token'],
                   'X-CSRF-Token': session['csrf'], 'X-Project-ID': args.project_id,
                   'Idempotency-Key': 'implementation-models-v1:' + digest}
        if etag:
            headers['If-Match'] = etag
        req = urllib.request.Request(args.base_url.rstrip('/') + '/api/v1' + path,
                                     data=raw, method=method, headers=headers)
        try:
            with urllib.request.urlopen(req, timeout=90) as response:
                payload = json.load(response)
                return payload.get('data', payload), response.headers.get('ETag')
        except urllib.error.HTTPError as error:
            raise RuntimeError(f'{method} {path}: {error.code}: {error.read().decode()}') from None

    def collection(path):
        items, cursor = [], None
        while True:
            query = {'limit': 200}
            if cursor:
                query['cursor'] = cursor
            page, _ = request('GET', path + ('&' if '?' in path else '?') + urllib.parse.urlencode(query))
            items.extend(page['items'])
            cursor = page.get('next_cursor')
            if not cursor:
                return items

    available = collection('/cmdb/model-extension-schemas')
    schema_ids = {}
    for schema in schemas:
        existing = next((s for s in available if s['name'] == schema['name'] and s['version'] == schema['version'] and s['catalog_scope'] == 'global'), None)
        if existing:
            if existing['definition'] != schema['definition']:
                raise RuntimeError('Immutable extension schema differs: ' + schema['key'])
        else:
            existing, _ = request('POST', '/cmdb/model-extension-schemas', {k: v for k, v in schema.items() if k not in ['key', 'schema_id']})
        schema['schema_id'] = existing['schema_id']
        schema_ids[schema['key']] = existing['schema_id']
    write(args.extensions, schemas)
    old = {r['key']: r for r in json.loads((DIRECTORY / 'official-model-configurations.json').read_text())}
    manufacturer = request('GET', '/cmdb/models/' + old['dgx-h200']['model_id'])[0]['manufacturer_id']
    models = collection('/cmdb/models')
    manufacturers = collection('/cmdb/manufacturers')
    published = {key: row['model_revision_id'] for key, row in old.items()}
    baseline = old
    if args.configurations != CONFIGURATIONS:
        # A targeted addition preserves the current catalog. Its verification
        # must not depend on replaying an unrelated historical seed.
        baseline = {
            key: request('GET', f"/cmdb/models/{row['model_id']}/revisions/{row['model_revision_id']}")[0]
            for key, row in old.items()
        }
    report = {'captured_at': rows[0]['captured_at'] if rows else None, 'asset_bindings_changed': 0,
              'old_published_revisions_changed': 0, 'extension_schemas': schema_ids,
              'configurations': [], 'failures': [],
              'limitations': list(dict.fromkeys(r['limitations'] for r in rows)) if args.configurations != CONFIGURATIONS else ['NVL72 component counts remain flat; no nested tray composition is asserted.',
                              'DGX storage/in-band cage speed and connector facts remain unknown.',
                              'MMS1X00-NS400 conflicting official reach omitted; no MFP7E30-N025 SKU invented.',
                              'MFM1T02A-LR is not LR-F; unverified LR reach/wavelength/optical connector omitted.',
                              'GB200 already has exact DGX scope; no duplicate revision created.',
                              'Legacy generic GB300 revision remains published and existing bindings remain pinned.']}
    for row in rows:
        try:
            row_manufacturer = manufacturer
            if row.get('manufacturer_name'):
                vendor = next((v for v in manufacturers if v['name'] == row['manufacturer_name']), None)
                if not vendor:
                    raise RuntimeError('Missing reference manufacturer; apply reviewed catalog manufacturer seed first: ' + row['manufacturer_name'])
                row_manufacturer = vendor['manufacturer_id']
            model = next((m for m in models if m['manufacturer_id'] == row_manufacturer and m['model_name'] == row['model_name'] and m['model_type'] == row['model_type'] and m['catalog_scope'] == 'global'), None)
            if not model:
                model, _ = request('POST', '/cmdb/models', {'manufacturer_id': row_manufacturer,
                    'model_name': row['model_name'], 'model_type': row['model_type'], 'catalog_scope': 'global',
                    'product_family': row.get('product_family', row.get('manufacturer_name', 'NVIDIA') + ' exact implementation reference'), 'description': row['limitations']})
                models.append(model)
            row['model_id'] = model['model_id']
            path = '/cmdb/models/' + row['model_id']
            variants = collection(path + '/variants')
            variant = next((v for v in variants if v['variant_id'] == row.get('variant_id') or v.get('configuration_key') == row['key'] or v['name'] == row['variant_name']), None)
            if not variant:
                variant, _ = request('POST', path + '/variants', {'name': row['variant_name'],
                    'configuration_key': row['key'], 'entity_scope': row['entity_scope']})
            row['variant_id'] = variant['variant_id']
            if row.get('extension_schema_key'):
                row['specification']['extension_schema_id'] = schema_ids[row['extension_schema_key']]
            for component in row['component_templates']:
                if component.get('component_model_key'):
                    component['model_revision_id'] = published[component['component_model_key']]
            materialized = {**row, 'port_templates': materialize_ports(row)}
            members = copy.deepcopy(row.get('assembly_templates', []))
            for member in members:
                if model_key := member.pop('member_model_key', None):
                    member['model_revision_id'] = published[model_key]
            materialized['assembly_templates'] = members
            materialized['source_evidence'] = source_evidence(materialized)
            if not row.get('port_template_ranges'):
                row['source_evidence'] = materialized['source_evidence']
            fields = [*FIELDS, 'assembly_templates'] if 'assembly_templates' in row else FIELDS
            body = {key: copy.deepcopy(materialized.get(key, [])) for key in fields}
            for component in body['component_templates']:
                component.pop('component_model_key', None)
            body.update(variant_id=row['variant_id'], revision_label=row['revision_label'],
                        initial_state='candidate')
            if row.get('based_on_revision_id'):
                body['based_on_revision_id'] = row['based_on_revision_id']
            revision = next((r for r in collection(path + '/revisions') if r['variant_id'] == row['variant_id'] and r['revision_label'] == row['revision_label']), None)
            if not revision:
                revision, _ = request('POST', path + '/revisions', body)
            row['model_revision_id'] = revision['model_revision_id']
            write(args.configurations, rows)
            revision_path = path + '/revisions/' + row['model_revision_id']
            current, etag = request('GET', revision_path)
            if engineering_content(current, fields) != engineering_content(body, fields):
                raise RuntimeError('Content differs; never overwrite an existing revision: ' + row['key'])
            preview, _ = request('GET', revision_path + '/preview')
            if any(issue['blocking'] for issue in preview['issues']):
                raise RuntimeError('Blocking publication preview: ' + json.dumps(preview['issues']))
            if current['state'] in ['candidate', 'draft']:
                request('POST', revision_path + '/transitions', {'action': 'submit_review', 'confirmed': True,
                    'reason': 'Official field-level sources reviewed; exact SKU/scope and unknown engineering facts retained'}, etag)
                current, etag = request('GET', revision_path)
            if current['state'] == 'pending_review':
                request('POST', revision_path + '/transitions', {'action': 'publish', 'confirmed': True,
                    'approve_evidence': True, 'reason': 'User authorized official implementation model publication after source review'}, etag)
            verified, _ = request('GET', revision_path)
            preview, _ = request('GET', revision_path + '/preview')
            if verified['state'] != 'published' or engineering_content(verified, fields) != engineering_content(body, fields) or any(i['blocking'] for i in preview['issues']):
                raise RuntimeError('Publication readback mismatch: ' + row['key'])
            if any(e['review_state'] != 'approved' for e in verified['source_evidence']):
                raise RuntimeError('Evidence approval readback mismatch: ' + row['key'])
            published[row['key']] = row['model_revision_id']
            report['configurations'].append({'key': row['key'], 'model_name': row['model_name'],
                'model_id': row['model_id'], 'variant_id': row['variant_id'], 'model_revision_id': row['model_revision_id'],
                'state': verified['state'], 'port_template_count': len(verified.get('port_templates', [])),
                'component_template_count': len(verified.get('component_templates', [])),
                'expected_preview_items': len(preview['items']), 'blocking_issues': 0,
                'approved_evidence_count': len(verified['source_evidence']), 'content_verified': True,
                'limitations': row['limitations']})
            write(args.publication, report)
            print(row['key'], row['model_revision_id'], 'published; content/evidence/preview verified', flush=True)
        except Exception as error:
            report['failures'].append({'key': row['key'], 'error': str(error)})
            write(args.publication, report)
            raise
    preserved = []
    for key, row in old.items():
        previous, _ = request('GET', '/cmdb/models/' + row['model_id'] + '/revisions/' + row['model_revision_id'])
        unchanged = engineering_content(previous) == engineering_content(baseline[key])
        preserved.append({'key': key, 'model_revision_id': row['model_revision_id'],
                          'state': previous['state'], 'content_unchanged': unchanged})
        expected_state = 'published' if baseline is old else baseline[key]['state']
        if previous['state'] != expected_state or not unchanged:
            raise RuntimeError('Original published revision no longer matches curated content: ' + key)
    report['existing_published_revision_verification'] = preserved
    write(args.publication, report)
    print('Verified', len(report['configurations']), 'published configurations; no asset bindings changed')


if __name__ == '__main__':
    main()
