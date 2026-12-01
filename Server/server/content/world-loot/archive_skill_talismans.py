"""Apply only the archived skill-talisman acquisition exclusion, without rerolling loot."""
from pathlib import Path
import argparse
import hashlib
import json
import re
import zipfile

from eligibility import ARCHIVED_SKILL_TALISMANS
from purge_restricted_drops import (
    ROOT, SCRIPT, COS, HEADER, BROWSE, LOCAL, PVF, collect, load_json,
    read_cos, write_cos, prune, header_gear_ids,
)
from generate import native_data
from skill_catalog import registry


def prune_archived_browse(banned):
    text = BROWSE.read_text('utf-8')
    match = re.search(r'(inline constexpr Metadata Items\[\]\{\n)(.*?)(\n\};)', text, re.S)
    if not match:
        raise ValueError('current preview metadata block is missing')
    rows = match[2].splitlines()
    kept = [line for line in rows if int(re.match(r'\{(\d+),', line)[1]) not in banned]
    after = text[:match.start(2)] + '\n'.join(kept) + text[match.end(2):]
    if after != text:
        BROWSE.write_text(after, encoding='utf-8')
    return len(rows) - len(kept)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    args.work.mkdir(parents=True, exist_ok=True)
    index = dict(registry(SCRIPT / 'list/equipment.lst', 'equ'))
    for ident, row in ARCHIVED_SKILL_TALISMANS.items():
        if index.get(ident) != row['path']:
            raise ValueError(f'archived equipment registry changed: {ident}')
        if hashlib.sha256((SCRIPT / row['path']).read_bytes()).hexdigest() != row['sha256']:
            raise ValueError(f'archived compatibility definition changed: {ident}')
    prefix, before, suffix = read_cos()
    local, pvf = load_json(LOCAL), load_json(PVF)
    scan_ids = {row['id'] for row in before['equipment']} | set(local['selection_ids']) | set(ARCHIVED_SKILL_TALISMANS)
    targets = [row for row in collect(index, scan_ids)
               if row['reasons'] == ['archived-skill-talisman']]
    banned = set(ARCHIVED_SKILL_TALISMANS) | {row['id'] for row in targets}
    after, removed_world, removed_featured = prune(before, banned)
    after['archived_equipment_ids'] = sorted(set(before.get('archived_equipment_ids', [])) | banned)
    if removed_featured:
        raise ValueError('archived family unexpectedly appears in featured targets; inspect before pruning')
    if before['dungeons'] != after['dungeons']:
        raise ValueError('unrelated dungeon content changed')
    for key in before.keys() - {'equipment', 'archived_equipment_ids'}:
        if before[key] != after[key]:
            raise ValueError('unrelated policy content changed: ' + key)
    if [row for row in before['equipment'] if row['id'] not in banned] != after['equipment']:
        raise ValueError('unrelated equipment metadata changed')
    additions = {}
    for path, data, key in ((LOCAL, local, 'excluded_equipment_ids'), (PVF, pvf, 'excluded_loot_ids')):
        add = sorted(banned - set(data[key]))
        data[key] += add
        additions[path.name] = len(add)
    report = dict(applied=args.apply, archived_definitions=len(ARCHIVED_SKILL_TALISMANS),
                  aliases=sorted(banned - set(ARCHIVED_SKILL_TALISMANS)),
                  before_world=len(before['equipment']), after_world=len(after['equipment']),
                  removed_world=removed_world, removed_featured=removed_featured,
                  added_exclusions=additions, existing_definitions_unchanged=True)
    if args.apply:
        paths = (COS, HEADER, BROWSE, LOCAL, PVF)
        originals = {path: path.read_bytes() for path in paths}
        archive = args.work / 'before-acquisition.zip'
        if not archive.exists():
            with zipfile.ZipFile(archive, 'x', zipfile.ZIP_DEFLATED) as output:
                for path, raw in originals.items():
                    output.writestr(path.relative_to(ROOT).as_posix(), raw)
        if any(path.read_bytes() != raw for path, raw in originals.items()):
            raise ValueError('acquisition source changed before write')
        if after != before:
            write_cos(prefix, after, suffix)
        native_data(after)
        report['removed_preview_metadata'] = prune_archived_browse(banned)
        for path, data in ((LOCAL, local), (PVF, pvf)):
            raw = json.dumps(data, ensure_ascii=False, indent=2) + '\n'
            if json.loads(originals[path].decode('utf-8-sig')) != data:
                if path.read_bytes() != originals[path]:
                    raise ValueError('legacy drop configuration changed before write')
                path.write_text(raw, encoding='utf-8')
        _, reread, _ = read_cos()
        if reread != after or set(header_gear_ids(HEADER.read_text('utf-8'))) & banned:
            raise ValueError('world policy/header readback differs')
        for path, key in ((LOCAL, 'excluded_equipment_ids'), (PVF, 'excluded_loot_ids')):
            if not banned <= set(load_json(path)[key]):
                raise ValueError('archived ID missing from legacy exclusions')
        changed = [path.relative_to(ROOT).as_posix() for path in paths if path.read_bytes() != originals[path]]
        report['changed_paths'] = changed
        with zipfile.ZipFile(archive) as source:
            baseline_cos = source.read(COS.relative_to(ROOT).as_posix()).decode('utf-8-sig')
            baseline = json.loads(baseline_cos[baseline_cos.index('`')+1:baseline_cos.rindex('`')])
        report['batch_removed_world'] = sum(row['id'] in banned for row in baseline['equipment'])
        (args.work / 'paths.txt').write_text('etc/localworldequipment.cos\n', encoding='utf-8')
    (args.work / 'acquisition-result.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(report, ensure_ascii=False))


if __name__ == '__main__':
    main()
