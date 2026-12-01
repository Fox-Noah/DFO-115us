"""Remove the explicitly authored non-leather Death Shadow IDs from normal loot."""
import argparse
import json
import zipfile
from pathlib import Path

from eligibility import DEATH_SHADOW_NONLEATHER
from archive_skill_talismans import prune_archived_browse
from purge_restricted_drops import BROWSE, COS, HEADER, LOCAL, PVF, ROOT, prune, read_cos, write_cos
from generate import native_data


def apply(work):
    banned = DEATH_SHADOW_NONLEATHER
    originals = {p: p.read_bytes() for p in (COS, HEADER, BROWSE, LOCAL, PVF)}
    prefix, before, suffix = read_cos()
    after, removed_world, removed_featured = prune(before, banned)
    if removed_featured:
        raise ValueError('Death Shadow non-leather appeared in featured loot; review required')

    configs = {}
    additions = {}
    for path, key in ((LOCAL, 'excluded_equipment_ids'), (PVF, 'excluded_loot_ids')):
        data = json.loads(originals[path].decode('utf-8-sig'))
        added = sorted(banned - set(data[key]))
        data[key].extend(added)
        additions[path.name] = len(added)
        configs[path] = json.dumps(data, ensure_ascii=False, indent=2) + '\n'

    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'loot-before.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
        for path, raw in originals.items():
            archive.writestr(path.relative_to(ROOT).as_posix(), raw)
    for path, raw in originals.items():
        if path.read_bytes() != raw:
            raise ValueError('Concurrent source change: ' + str(path))

    removed_preview = prune_archived_browse(banned)
    if after != before:
        write_cos(prefix, after, suffix)
        native_data(after)
    for path, value in configs.items():
        path.write_text(value, encoding='utf-8')
    (work / 'loot-paths.txt').write_text('etc/localworldequipment.cos\n' if after != before else '', encoding='utf-8')
    result = dict(excluded_ids=len(banned), removed_world=removed_world,
                  removed_featured=removed_featured, removed_preview=removed_preview,
                  legacy_additions=additions)
    (work / 'loot-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    apply(parser.parse_args().work)
