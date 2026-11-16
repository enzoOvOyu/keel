#!/usr/bin/env python3
"""Check the canonical contract locations and compatibility entries, without business writes."""
import json
import re
from pathlib import Path

root = Path(__file__).resolve().parent.parent
manifest = json.loads((root / 'contracts/RELOCATION-MAP.json').read_text())
for item in manifest['files']:
    target = root / item['canonical']
    old = root / item['previous']
    assert target.is_file() and not target.is_symlink(), item['canonical']
    assert old.is_file(), item['previous']
    if item['compatibility'] == 'symlink':
        assert old.is_symlink() and old.resolve() == target.resolve(), item['previous']
    elif item['compatibility'] == 'navigation':
        assert '契约已统一归档' in old.read_text(), item['previous']
for source in (root / 'contracts/openapi').rglob('*.yaml'):
    assert not re.search(r'\$ref:\s*[\"\']?[^\n]*keel-v2-master-spec/', source.read_text()), str(source)
for source in (root / 'contracts').rglob('*.md'):
    for target in re.findall(r'\]\(([^\s)]+)\)', source.read_text()):
        if target.startswith(('https:', 'http:', '#', 'mailto:')):
            continue
        file = target.split('#', 1)[0]
        if file:
            assert (source.parent / file).exists(), f'{source}: {target}'
assert (root / 'contracts/schemas/kickoff/extraction-candidate.schema.json').read_bytes() == (root / 'services/api/internal/kickoff/skill/extraction-candidate.schema.json').read_bytes(), 'embedded Skill schema drift'
print(f'Canonical contract layout: {len(manifest["files"])} relocations and local links OK.')
