#!/usr/bin/env python3
"""Apply this curated dataset through CMDB lifecycle APIs; never write catalog SQL.

Requires an authorized session JSON file (token, csrf), mode 0600, and explicit
--execute. Source data is reviewed before invoking this script. Published revisions
are immutable and skipped only if their complete engineering content matches.
"""
import argparse
import json
import pathlib
import stat
import urllib.error
import urllib.request
import uuid


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--base-url', required=True, help='Origin, e.g. http://127.0.0.1:8082')
    parser.add_argument('--session-file', required=True, type=pathlib.Path)
    parser.add_argument('--project-id', required=True)
    parser.add_argument('--execute', action='store_true')
    args = parser.parse_args()
    if stat.S_IMODE(args.session_file.stat().st_mode) != 0o600:
        parser.error('Session file must have mode 0600')
    session = json.loads(args.session_file.read_text())
    seed_dir = pathlib.Path(__file__).parent
    rows = json.loads((seed_dir / 'official-model-configurations.json').read_text())
    rack = json.loads((seed_dir / 'infrastructure-model-examples.json').read_text())['rack52u']
    if rack.get('model_revision_id'):
        rows.append(rack)

    def request(method, path, body=None, etag=None):
        headers = {'Content-Type': 'application/json', 'Cookie': 'keel_session=' + session['token'],
                   'X-CSRF-Token': session['csrf'], 'X-Project-ID': args.project_id,
                   'Idempotency-Key': str(uuid.uuid4())}
        if etag:
            headers['If-Match'] = etag
        request = urllib.request.Request(args.base_url.rstrip('/') + '/api/v1' + path,
                                        data=json.dumps(body).encode() if body is not None else None,
                                        method=method, headers=headers)
        try:
            with urllib.request.urlopen(request, timeout=60) as response:
                return json.load(response), response.headers.get('ETag')
        except urllib.error.HTTPError as error:
            raise RuntimeError(f'{error.code}: {error.read().decode()}') from None

    fields = ['specification', 'component_templates', 'port_templates', 'source_evidence']
    def content(value):
        # Ignore lifecycle review state; compare all exact source attribution and facts.
        # API represents omitted optional template attributes as null/empty lists.
        def normalize(v):
            if isinstance(v, dict):
                return {k: normalize(x) for k, x in v.items() if k != 'review_state' and x is not None and x != [] and x != {}}
            if isinstance(v, list):
                return sorted((normalize(x) for x in v), key=lambda x: json.dumps(x, sort_keys=True))
            return v
        return normalize({key: value.get(key, []) for key in fields})

    for row in rows:
        path = f"/cmdb/models/{row['model_id']}/revisions/{row['model_revision_id']}"
        current, etag = request('GET', path)
        current = current['data']
        if not args.execute:
            print(row['key'], current['state'], 'matches' if content(current) == content(row) else 'update required')
            continue
        if current['state'] == 'published':
            if content(current) != content(row):
                raise RuntimeError(row['key'] + ': published content differs; create a new revision')
            print(row['key'], row['model_revision_id'], 'already published')
            continue
        if current['state'] not in ['draft', 'candidate']:
            raise RuntimeError(row['key'] + ': expected editable candidate/draft; review current revision first')
        body = {key: row[key] for key in fields}
        body.update(variant_id=row['variant_id'], revision_label=current['revision_label'],
                    initial_state='candidate', source_evidence=row['source_evidence'],
                    interface_templates=current.get('interface_templates', []),
                    slot_templates=current.get('slot_templates', []))
        request('PUT', path, body, etag)
        _, etag = request('GET', path)
        request('POST', path + '/transitions', {'action': 'submit_review', 'confirmed': True,
                'reason': 'Official source facts checked 2026-11-12; unknown engineering fields omitted'}, etag)
        _, etag = request('GET', path)
        request('POST', path + '/transitions', {'action': 'publish', 'confirmed': True, 'approve_evidence': True,
                'reason': 'User authorized official model catalog publication after source review'}, etag)
        verified, _ = request('GET', path)
        if verified['data']['state'] != 'published' or content(verified['data']) != content(row):
            raise RuntimeError(row['key'] + ': publication readback mismatch')
        print(row['key'], row['model_revision_id'], 'published; content verified')


if __name__ == '__main__':
    main()
