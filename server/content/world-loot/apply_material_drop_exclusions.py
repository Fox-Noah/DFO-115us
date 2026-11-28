"""Apply a registered material restriction to random loot and its preview."""
import argparse
import json
import re
from pathlib import Path

from purge_restricted_drops import BROWSE, COS, LOCAL, PVF, prune, read_cos, write_cos
from generate import native_data

HERE = Path(__file__).resolve().parent


def apply(group, work, remove_featured=False, preserve_specific=False):
    groups = json.loads((HERE / 'material-drop-exclusions.json').read_text('utf8'))['groups']
    banned = set(next(item['ids'] for item in groups if item['key'] == group))
    prefix, before, suffix = read_cos()
    if not remove_featured:
        banned.difference_update(ident for dungeon in before['dungeons'] for ident in dungeon['items'])
    after, removed_world, removed_featured = prune(before, banned)
    preview = BROWSE.read_text('utf8')
    body = re.search(r'(inline constexpr Metadata Items\[\]\{\n)(.*?)(\n\};)', preview, re.S)
    rows = body[2].splitlines()
    kept = [row for row in rows if int(re.match(r'\{(\d+),', row)[1]) not in banned]
    BROWSE.write_text(preview[:body.start(2)] + '\n'.join(kept) + preview[body.end(2):], encoding='utf8')
    write_cos(prefix, after, suffix)
    native_data(after)
    additions = {}
    policies = [(LOCAL, 'excluded_equipment_ids')]
    if not preserve_specific:
        policies.append((PVF, 'excluded_loot_ids'))
    for path, key in policies:
        data = json.loads(path.read_text('utf-8-sig'))
        added = sorted(banned - set(data[key]))
        data[key].extend(added)
        additions[path.name] = len(added)
        path.write_text(json.dumps(data, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    work.mkdir(parents=True, exist_ok=True)
    (work / 'loot-paths.txt').write_text('etc/localworldequipment.cos\n', encoding='utf8')
    result = dict(group=group, excluded_ids=len(banned), removed_world=removed_world,
                  removed_featured=removed_featured, removed_preview=len(rows)-len(kept), legacy_additions=additions)
    (work / 'loot-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--group', required=True)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--remove-featured', action='store_true')
    parser.add_argument('--preserve-specific', action='store_true')
    args = parser.parse_args()
    apply(args.group, args.work, args.remove_featured, args.preserve_specific)
