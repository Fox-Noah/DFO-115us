"""Normalize paid mastery limits without replaying skill damage/MP conversion."""
from pathlib import Path
import argparse
import json
import math
import sys
import zipfile

import content as c

sys.path.insert(0, str(c.ROOT / '补丁合集/mp-stamina/tools'))
import skill_mp


def rounded(value):
    return 0 if value <= 0 else max(5, math.ceil(value / 5) * 5)


def apply(work):
    work = Path(work)
    work.mkdir(parents=True, exist_ok=True)
    original_design = c.DESIGN.read_bytes()
    design = json.loads(original_design)
    if design.get('compact_growth_revision'):
        from compact_growth import apply as apply_current
        return apply_current(work)
    changes, reports, seen = {}, [], set()
    fixed = 0
    for row in design['skills']:
        rel = row['path']
        raw = (c.SCRIPT / rel).read_bytes()
        encoding = 'utf-8-sig' if raw.startswith(b'\xef\xbb\xbf') else 'utf8'
        text = raw.decode(encoding)
        fields = skill_mp.parse_fields(text)
        global_fields = {f.name: f for f in reversed(fields) if not f.context_path}
        hard = int(global_fields['maximum level'].values[0])
        is_fixed = row['maximum'] == [1]
        if is_fixed:
            fixed += 1
        target_hard = 1 if is_fixed else rounded(hard)
        updates = {'maximum level': [target_hard]}
        for tag in ('growtype maximum level', 'awakening maximum level'):
            if tag in global_fields:
                updates[tag] = [int(v) if is_fixed else rounded(int(v))
                                for v in global_fields[tag].values]
        cap = row['new_cap'] if is_fixed else rounded(row['new_cap'])
        required = int(global_fields['required level'].values[0])
        interval = int(global_fields['required level range'].values[0]) if 'required level range' in global_fields else 1
        if cap > 1:
            # Keep the cap reachable by level 100, including third awakening at 90.
            interval = min(max(1, interval), 10, max(1, (100 - required) // (cap - 1)))
            updates['required level range'] = [interval]
        replacements = []
        for tag, values in updates.items():
            field = global_fields.get(tag)
            if field is None:
                if tag == 'required level range' and interval == 1:
                    continue
                raise ValueError(f'Missing learning field: {rel} {tag}')
            if len(field.tokens) != len(values):
                raise ValueError(f'Learning field width changed: {rel} {tag}')
            replacements.extend((t.start(), t.end(), t.group(), str(v))
                                for t, v in zip(field.tokens, values) if int(t.group()) != v)
        extended = []
        if not is_fixed:
            for field in fields:
                if field.name != 'level info' or not field.tokens:
                    continue
                width = int(field.values[0])
                if width <= 0:
                    continue
                if (len(field.tokens) - 1) % width:
                    raise ValueError('Malformed level table: ' + rel)
                count = (len(field.tokens) - 1) // width
                if not count or count >= target_hard:
                    continue
                # Only fill newly reachable ranks with the last real parameter row.
                # Resource IDs, enums and timings are never extrapolated.
                tail = '\t'.join(t.group() for t in field.tokens[-width:])
                end = field.tokens[-1].end()
                replacements.append((end, end, '', '\t' + '\t'.join([tail] * (target_hard - count))))
                extended.append({'occurrence': field.occurrence, 'old_rows': count, 'new_rows': target_hard})
        after = skill_mp.replace_tokens(text, replacements).encode(encoding)
        if after != raw:
            if rel in changes and changes[rel] != (raw, after):
                raise ValueError('Shared skill has conflicting mastery: ' + rel)
            changes[rel] = (raw, after)
        row['new_cap'] = cap
        row['new_maximum'] = target_hard
        row['new_interval'] = interval
        for tag, key in (('growtype maximum level', 'new_caps'), ('awakening maximum level', 'new_awakening')):
            if tag in updates:
                row[key] = updates[tag]
        for key in ('samples', 'damage_curve'):
            values = row[key]
            while len(values) < target_hard:
                increment = values[-1] - values[-2] if len(values) > 1 else 0
                value = values[-1] + increment
                values.append(min(row['maximum'][0], value) if key == 'samples' else value)
        if not is_fixed:
            row['learning_policy'] = [p for p in row.get('learning_policy', []) if '1级精通' not in p]
            row['mastery_policy'] = '2026-11-01: positive learning caps use multiples of five; native fixed-one preserved'
        if rel not in seen:
            reports.append({'path': rel, 'name': row['name'], 'native_fixed_one': is_fixed,
                            'old_hard': hard, 'maximum': target_hard, 'mastery': cap,
                            'interval': interval, 'extended_tables': extended})
            seen.add(rel)
    design['mastery_policy'] = {'revision': '20261101', 'minimum': 5, 'step': 5,
                               'fixed_exception': 'original maximum level is 1',
                               'growth': 'existing rank parameters and damage curve retained',
                               'author': 'revise_mastery.py'}
    archive_path = work / 'before-mastery.zip'
    with zipfile.ZipFile(archive_path, 'a' if archive_path.exists() else 'w', zipfile.ZIP_DEFLATED) as archive:
        saved = set(archive.namelist())
        if 'talent-design.json' not in saved:
            archive.writestr('talent-design.json', original_design)
        for rel, (raw, _) in changes.items():
            if rel not in saved:
                archive.writestr(rel, raw)
    for rel, (raw, after) in changes.items():
        path = c.SCRIPT / rel
        if path.read_bytes() != raw:
            raise RuntimeError('Skill changed during authoring: ' + rel)
        path.write_bytes(after)
    c.DESIGN.write_text(json.dumps(design, ensure_ascii=False, separators=(',', ':')) + '\n', encoding='utf8')
    c.generate_header(design['skills'])
    (work / 'mastery-paths.txt').write_text('\n'.join(sorted(changes)) + '\n', encoding='utf8')
    result = {'skill_identities': len(design['skills']), 'fixed_identities': fixed,
              'modified_files': len(changes), 'rows': reports}
    (work / 'mastery-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps({k: v for k, v in result.items() if k != 'rows'}))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    apply(parser.parse_args().work)
