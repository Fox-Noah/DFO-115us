"""Remove registered unsealed-set equipment from random loot and preview."""
import argparse
import json
import zipfile
from pathlib import Path

from eligibility import UNSEALED_EQUIPMENT_IDS
from archive_skill_talismans import prune_archived_browse
from generate import native_data
from purge_restricted_drops import BROWSE, COS, HEADER, LOCAL, PVF, ROOT, prune, write_cos


def apply(work):
    banned = UNSEALED_EQUIPMENT_IDS
    before_bytes = {path: path.read_bytes() for path in (COS, HEADER, BROWSE, LOCAL, PVF)}
    source = before_bytes[COS].decode('utf-8-sig')
    start, end = source.index('`') + 1, source.rindex('`')
    prefix, before, suffix = source[:start], json.loads(source[start:end]), source[end:]
    after, removed_world, removed_featured = prune(before, banned)
    removed_global = sum(row['global'] for row in before['equipment'] if row['id'] in banned)
    affected_dungeons = sum(bool(set(row['items']) & banned) for row in before['dungeons'])

    changes = {}
    counts = {}
    for path, key in ((LOCAL, 'excluded_equipment_ids'), (PVF, 'excluded_loot_ids')):
        data = json.loads(before_bytes[path].decode('utf-8-sig'))
        new_ids = sorted(banned - set(data[key]))
        data[key].extend(new_ids)
        changes[path] = json.dumps(data, ensure_ascii=False, indent=2) + '\n'
        counts[path.name] = len(new_ids)

    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'loot-source-before.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
        for path, raw in before_bytes.items():
            archive.writestr(path.relative_to(ROOT).as_posix(), raw)
    removed_preview = prune_archived_browse(banned)
    write_cos(prefix, after, suffix)
    native_data(after)
    for path, text in changes.items():
        path.write_text(text, encoding='utf-8')
    (work / 'paths.txt').write_text('etc/localworldequipment.cos\n', encoding='utf-8')
    result = dict(registered_ids=len(banned), removed_world=removed_world,
                  removed_global=removed_global, removed_featured=removed_featured,
                  affected_dungeons=affected_dungeons, removed_preview=removed_preview,
                  legacy_additions=counts)
    (work / 'result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    apply(parser.parse_args().work)
