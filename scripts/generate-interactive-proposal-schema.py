#!/usr/bin/env python3
"""Derive the internal proposal validator from the authoritative bundled Kickoff API."""
import json
from pathlib import Path
root = Path(__file__).resolve().parent.parent
schema = json.loads((root / 'packages/contracts/kickoff.json').read_text())['components']['schemas']['KickoffEngineeringProposal']
(root / 'services/api/internal/kickoff/skill/interactive-proposal.schema.json').write_text(json.dumps({'$schema': 'https://json-schema.org/draft/2020-12/schema', **schema}, indent=2) + '\n')
