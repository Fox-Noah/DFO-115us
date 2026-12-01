"""Apply the authored activity equipment restrictions to loot and its preview."""
import argparse
import json
from pathlib import Path
import zipfile

from eligibility import ACTIVITY_DROP_EXCLUSIONS
from archive_skill_talismans import prune_archived_browse as remove_preview_ids
from purge_restricted_drops import (
    BROWSE, COS, HEADER, LOCAL, PVF, ROOT, prune, read_cos,
    refill_featured, write_cos,
)
from generate import native_data


def apply(work):
    banned = set(ACTIVITY_DROP_EXCLUSIONS)
    before_bytes = {path: path.read_bytes() for path in (COS, HEADER, BROWSE, LOCAL, PVF)}
    prefix, before, suffix = read_cos()
    policy, removed_world, removed_featured = prune(before, banned)
    affected = {row['id'] for row in before['dungeons'] if banned.intersection(row['items'])}
    refill = refill_featured(policy, affected)

    configs = {}
    added = {}
    for path, key in ((LOCAL, 'excluded_equipment_ids'), (PVF, 'excluded_loot_ids')):
        data = json.loads(before_bytes[path].decode('utf-8-sig'))
        missing = sorted(banned.difference(data[key]))
        added[path.name] = len(missing)
        if missing:
            data[key].extend(missing)
            configs[path] = json.dumps(data, ensure_ascii=False, indent=2) + '\n'

    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'loot-source-before.zip', 'x', zipfile.ZIP_DEFLATED) as snapshot:
        for path, raw in before_bytes.items():
            snapshot.writestr(path.relative_to(ROOT).as_posix(), raw)
    for path, raw in before_bytes.items():
        if path.read_bytes() != raw:
            raise ValueError(f'Concurrent source change: {path}')

    removed_preview = remove_preview_ids(banned)
    if policy != before:
        write_cos(prefix, policy, suffix)
        native_data(policy)
    for path, text in configs.items():
        path.write_text(text, encoding='utf-8')
    (work / 'paths.txt').write_text('etc/localworldequipment.cos\n' if policy != before else '', encoding='utf-8')
    result = dict(excluded_ids=len(banned), removed_world_rows=removed_world,
                  removed_global=sum(row['global'] for row in before['equipment'] if row['id'] in banned),
                  removed_featured_refs=removed_featured, removed_preview_rows=removed_preview,
                  affected_dungeons=len(affected),
                  added_legacy_exclusions=added, refill=refill)
    (work / 'apply-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n',
                                           encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    apply(parser.parse_args().work)
