"""Apply authored crafted-equipment exclusions to random drops and preview."""
import argparse
import json
import re
import zipfile
from pathlib import Path

from generate import native_data
from purge_restricted_drops import ROOT, COS, HEADER, BROWSE, LOCAL, PVF, prune, write_cos


def apply(work):
    groups = json.loads(Path(__file__).with_name('craft-drop-exclusions.json').read_text('utf-8'))['groups']
    banned = {ident for group in groups for ident in group['ids']}
    group_banned = {ident for group in groups if group['exclude_random_groups'] for ident in group['ids']}
    paths = (COS, HEADER, BROWSE, LOCAL, PVF)
    original = {p: p.read_bytes() for p in paths}
    source = original[COS].decode('utf-8-sig')
    start, end = source.index(chr(96)) + 1, source.rindex(chr(96))
    before = json.loads(source[start:end])
    after, removed_world, removed_featured = prune(before, banned)
    existing_world = {row['id'] for row in before['equipment']}
    result = {
        'registered': {g['key']: len(g['ids']) for g in groups},
        'world_removed_by_group': {g['key']: len(existing_world & set(g['ids'])) for g in groups},
        'removed_world': removed_world,
        'removed_global': sum(row['global'] for row in before['equipment'] if row['id'] in banned),
        'removed_featured_references': removed_featured,
        'affected_dungeons': sum(bool(set(d['items']) & banned) for d in before['dungeons']),
    }
    policies = []
    for path, key, ids in ((LOCAL, 'excluded_equipment_ids', banned),
                           (PVF, 'excluded_loot_ids', group_banned)):
        data = json.loads(original[path].decode('utf-8-sig'))
        added = sorted(ids - set(data[key]))
        data[key] += added
        policies.append((path, data))
        result[path.name + '_added'] = len(added)
    preview = original[BROWSE].decode('utf-8').replace('\r\n', '\n')
    match = re.search(r'(inline constexpr Metadata Items\[\]\{\n)(.*?)(\n\};)', preview, re.S)
    lines = match[2].splitlines()
    kept = [line for line in lines if int(re.match(r'\{(\d+),', line)[1]) not in banned]
    result['removed_preview'] = len(lines) - len(kept)
    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'apply-before.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
        for path, raw in original.items():
            archive.writestr(path.relative_to(ROOT).as_posix(), raw)
    if any(path.read_bytes() != raw for path, raw in original.items()):
        raise RuntimeError('共享掉落文件在制作期间发生变化')
    write_cos(source[:start], after, source[end:])
    native_data(after)
    BROWSE.write_text(preview[:match.start(2)] + '\n'.join(kept) + preview[match.end(2):], encoding='utf-8')
    for path, data in policies:
        path.write_text(json.dumps(data, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    (work / 'paths.txt').write_text('etc/localworldequipment.cos\n', encoding='utf-8')
    (work / 'result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False), flush=True)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    apply(parser.parse_args().work)