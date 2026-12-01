"""Publish the ten-level awakening policy and its native damage curves."""
import argparse
from collections import Counter
import json
from pathlib import Path
import sys
import zipfile

import content as c
import awakening_growth

PATCHES = next(path for path in (c.ROOT / '补丁合集', c.ROOT / 'Server' / 'client-patchs')
               if (path / 'mp-stamina/tools/skill_mp.py').is_file())
sys.path.insert(0, str(PATCHES / 'mp-stamina/tools'))
import skill_mp as source  # noqa: E402


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    args.work.mkdir(parents=True, exist_ok=True)
    before_design = c.DESIGN.read_bytes()
    design = json.loads(before_design)
    changes, handled, rows = {}, set(), []
    for index, row in enumerate(design['skills']):
        if row['kind'] != 'awakening':
            continue
        target = awakening_growth.plan(row)
        design['skills'][index] = target
        spec = awakening_growth.identities()[row['job'], row['id']]
        if row['damage_curve'] not in (spec['before_curve'], target['damage_curve']):
            raise ValueError('Awakening curve changed outside this author: ' + row['path'])
        rows.append(dict(job=row['job'], id=row['id'], name=row['name'],
                         stage=awakening_growth.load()['stages'][str(spec['original_required'])]['stage'],
                         fixed_native_rank=spec['fixed_native_rank'], learnable=target['new_cap'],
                         interval=target['new_interval'], equipment_cap=target['new_maximum'],
                         before_first=spec['before_curve'][0], curve=target['damage_curve']))
        rel = row['path']
        if rel in handled or spec['fixed_native_rank']:
            continue
        handled.add(rel)
        raw = (c.SCRIPT / rel).read_bytes()
        encoding = 'utf-8-sig' if raw.startswith(b'\xef\xbb\xbf') else 'utf8'
        text = raw.decode(encoding)
        fields = {field.name: field for field in reversed(source.parse_fields(text)) if not field.context_path}
        values = {'required level': [target['new_required']],
                  'required level range': [target['new_interval']],
                  'maximum level': [target['new_maximum']],
                  'growtype maximum level': target['new_caps'],
                  'awakening maximum level': target['new_awakening']}
        replacements = []
        for name, desired in values.items():
            if not desired:
                continue
            field = fields.get(name)
            if not field or len(field.tokens) != len(desired):
                raise ValueError('Awakening learning metadata differs: ' + rel + ' ' + name)
            for token, value in zip(field.tokens, desired):
                if int(float(token.group())) != value:
                    replacements.append((token.start(), token.end(), token.group(), str(value)))
        after = source.replace_tokens(text, replacements).encode(encoding)
        if after != raw:
            changes[rel] = (raw, after)
    design['awakening_growth_config'] = awakening_growth.CONFIG.name
    design['awakening_growth_revision'] = awakening_growth.load()['revision']
    baseline = args.work / 'before-sources.zip'
    with zipfile.ZipFile(baseline, 'a', zipfile.ZIP_DEFLATED) as archive:
        saved = set(archive.namelist())
        if 'talent-design.json' not in saved:
            archive.writestr('talent-design.json', before_design)
        for rel, (before, _) in changes.items():
            if rel not in saved:
                archive.writestr(rel, before)
    if c.DESIGN.read_bytes() != before_design or any((c.SCRIPT / rel).read_bytes() != before for rel, (before, _) in changes.items()):
        raise RuntimeError('Shared awakening source changed; no write')
    for rel, (_, after) in changes.items():
        (c.SCRIPT / rel).write_bytes(after)
        if (c.SCRIPT / rel).read_bytes() != after:
            raise OSError('Awakening metadata write differs ' + rel)
    c.DESIGN.write_text(json.dumps(design, ensure_ascii=False, separators=(',', ':')) + '\n', encoding='utf8')
    c.generate_header(design['skills'])
    with zipfile.ZipFile(baseline) as archive:
        paths = sorted(path for path in archive.namelist() if path.startswith('skill/'))
    (args.work / 'paths.txt').write_text('\n'.join(paths) + '\n', encoding='utf8')
    report = dict(modified_scripts=len(changes), awakening_identities=len(rows),
                  learnable_caps=dict(Counter(row['learnable'] for row in rows)), rows=rows)
    (args.work / 'awakening-growth.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps({key: value for key, value in report.items() if key != 'rows'}))


if __name__ == '__main__':
    main()
