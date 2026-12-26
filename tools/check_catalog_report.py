"""Summarize offline reports without printing player or session records."""
import json
import sys
from pathlib import Path

for name in sys.argv[1:]:
    report = json.loads(Path(name).read_bytes())
    print({key: report.get(key) for key in (
        'ready', 'applied', 'already_unified', 'preserve_maldini_cwp',
        'input_sha256', 'source_digest', 'binding_digest', 'existing_versions',
        'expected_active_versions', 'preserved_extensions', 'statistics')})
    print('conflicts:', len(report.get('conflicts') or []))
    for item in report.get('replacements') or []:
        print(item['version_id'], item['source_id'], [d for d in item['differences']
              if d['field'] in ('Position', 'Positions')])
