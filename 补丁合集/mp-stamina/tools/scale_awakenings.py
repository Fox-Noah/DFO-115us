#!/usr/bin/env python3
"""Author the one-time current-MP / 3 awakening recipe, then apply its values.

Selection follows the active job registries: compact-design awakening identities
plus native [awakening] markers. Both consume and maintain MP, in every existing
mode/reference context, use their current endpoints. Repeated apply does not
divide again. This author does not pack PVF or start any process.
"""
from __future__ import annotations

import argparse
from collections import Counter
from decimal import Decimal, ROUND_HALF_UP
import json
from pathlib import Path
import sys
import zipfile

import skill_mp as source

PACKAGE = Path(__file__).resolve().parents[1]
ROOT = PACKAGE.parents[1]
sys.path.insert(0, str(ROOT / 'Server/server/content/talent-skills'))
import content

RECIPE = PACKAGE / 'data/awakening_mp_20261101.json'
MP_FIELDS = {'consume mp', 'maintain mp'}


def third(token):
    places = len(token.split('.', 1)[1]) if '.' in token else 0
    value = Decimal(token)
    if value < 0:
        raise ValueError('Negative MP endpoint: ' + token)
    rounded = (value / Decimal(3)).quantize(Decimal(1).scaleb(-places), rounding=ROUND_HALF_UP)
    return f'{rounded:.{places}f}' if places else str(int(rounded))


def plan(recipe):
    if recipe.exists():
        raise FileExistsError('Retained current-value recipe already exists: ' + str(recipe))
    design = content.load_design()
    designed = {row['path'] for row in design['skills'] if row['kind'] == 'awakening'}
    registry = {}
    for job in design['jobs']:
        path = content.SCRIPT / 'skill' / (job['stem'] + 'skill.lst')
        if not path.exists():
            path = content.SCRIPT / 'skill' / (job['stem'] + '.lst')
        for ident, rel in content.registry(path, 'skl'):
            registry.setdefault('skill/' + rel, []).append({'job': job['stem'], 'id': ident})
    selected, changes = [], []
    counts, modes = Counter(), Counter()
    for rel, identities in sorted(registry.items()):
        doc = (content.SCRIPT / rel).read_bytes().decode('utf-8-sig')
        fields = source.parse_fields(doc)
        native = any(f.name == 'awakening' and any(v > 0 for v in f.values) for f in fields)
        if rel not in designed and not native:
            continue
        selected.append({'file': rel, 'identities': identities, 'compact_design': rel in designed,
                         'native_awakening': native})
        clean = source.masked(doc)
        records = []
        for field in fields:
            if field.name not in MP_FIELDS:
                continue
            if len(field.tokens) != 2 or source.NUM_RE.sub('', clean[field.start:field.end]).strip():
                raise ValueError('Unexpected MP endpoint shape: ' + rel)
            before = [t.group() for t in field.tokens]
            after = [third(token) for token in before]
            records.append({'field': field.name, 'occurrence': field.occurrence,
                            'mode': field.mode, 'context_path': field.context_path,
                            'before': before, 'after': after})
            counts[field.name] += 1
            counts['nonzero_fields' if any(Decimal(v) for v in before) else 'zero_fields'] += 1
            modes[field.mode] += 1
        if records:
            changes.append({'file': rel, 'fields': records})
    result = {'schema': 1, 'policy': 'current endpoints / 3; half-up at original precision; zero preserved',
              'registered_files': len(registry), 'selected_files': selected,
              'counts': dict(counts), 'modes': dict(modes), 'changes': changes}
    recipe.parent.mkdir(parents=True, exist_ok=True)
    recipe.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    return {'action': 'plan', 'registered_files': len(registry), 'selected_files': len(selected),
            'mp_files': len(changes), 'counts': dict(counts), 'modes': dict(modes)}


def apply(recipe, work, restore):
    data = json.loads(recipe.read_text(encoding='utf8'))
    changes = {}
    modified_fields = 0
    for entry in data['changes']:
        rel = entry['file']
        path = content.SCRIPT / rel
        before = path.read_bytes()
        encoding = 'utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf8'
        doc = before.decode(encoding)
        fields = {(f.name, f.occurrence): f for f in source.parse_fields(doc)}
        replacements = []
        for record in entry['fields']:
            field = fields[(record['field'], record['occurrence'])]
            current = [t.group() for t in field.tokens]
            if (field.mode != record['mode'] or
                    [list(pair) for pair in field.context_path] != record['context_path'] or
                    current not in (record['before'], record['after'])):
                raise ValueError('Retained MP baseline differs: ' + rel)
            target = record['before' if restore else 'after']
            if current != target:
                modified_fields += 1
                replacements.extend((t.start(), t.end(), t.group(), value)
                                    for t, value in zip(field.tokens, target))
        after = source.replace_tokens(doc, replacements).encode(encoding)
        if after != before:
            changes[rel] = (before, after)

    # Finish all field/baseline guards before mutating any source. Keep only
    # the targeted text originals, never a PVF or sk.dat volume copy.
    work.mkdir(parents=True, exist_ok=True)
    baseline = work / 'before-awakening-mp-sources.zip'
    with zipfile.ZipFile(baseline, 'a' if baseline.exists() else 'w', zipfile.ZIP_DEFLATED) as archive:
        known = set(archive.namelist())
        for rel, (before, _) in changes.items():
            if rel not in known:
                archive.writestr(rel, before)
    for rel, (before, after) in changes.items():
        path = content.SCRIPT / rel
        if path.read_bytes() != before:
            raise RuntimeError('Source changed during authoring: ' + rel)
        path.write_bytes(after)
    manifest = work / 'paths.txt'
    previous = manifest.read_text(encoding='utf8').splitlines() if manifest.exists() else []
    manifest.write_text('\n'.join(dict.fromkeys(previous + list(changes))) + '\n', encoding='utf8')
    result = {'action': 'restore' if restore else 'apply',
              'selected_files': len(data['selected_files']), 'modified_files': len(changes),
              'modified_fields': modified_fields, 'counts': data['counts']}
    (work / 'awakening-mp-result.json').write_text(json.dumps(result, indent=2) + '\n', encoding='utf8')
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=('plan', 'apply', 'restore'))
    parser.add_argument('--recipe', type=Path, default=RECIPE)
    parser.add_argument('--work', type=Path)
    args = parser.parse_args()
    if args.action == 'plan':
        result = plan(args.recipe)
    else:
        if args.work is None:
            parser.error('apply/restore requires --work')
        result = apply(args.recipe, args.work, args.action == 'restore')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    sys.stdout.reconfigure(encoding='utf8')
    main()
