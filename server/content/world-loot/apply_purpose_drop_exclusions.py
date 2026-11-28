"""Apply registered equipment-purpose exclusions to random loot and preview."""
import argparse
import json
import re
from pathlib import Path

from eligibility import AIKEN_GROUPS, PURPOSE_GROUPS
from generate import native_data
from purge_restricted_drops import BROWSE, COS, LOCAL, PVF, prune, write_cos


def apply(work):
    competition = set(PURPOSE_GROUPS['competition-exclusive']['ids'])
    aiken = {ident for group in AIKEN_GROUPS for ident in group['ids']}
    banned = competition | aiken

    source = COS.read_text('utf-8-sig')
    start, end = source.index('`') + 1, source.rindex('`')
    prefix, before, suffix = source[:start], json.loads(source[start:end]), source[end:]
    affected = sum(bool(set(row['items']) & banned) for row in before['dungeons'])
    after, removed_world, removed_featured = prune(before, banned)

    preview = BROWSE.read_text('utf-8')
    block = re.search(r'(inline constexpr Metadata Items\[\]\{\n)(.*?)(\n\};)', preview, re.S)
    rows = block[2].splitlines()
    kept = [row for row in rows if int(re.match(r'\{(\d+),', row)[1]) not in banned]
    BROWSE.write_text(preview[:block.start(2)] + '\n'.join(kept) + preview[block.end(2):], encoding='utf-8')
    write_cos(prefix, after, suffix)
    native_data(after)

    additions = {}
    for path, key, ids in ((LOCAL, 'excluded_equipment_ids', banned),
                           (PVF, 'excluded_loot_ids', competition)):
        policy = json.loads(path.read_text('utf-8-sig'))
        new = sorted(ids - set(policy[key]))
        policy[key].extend(new)
        path.write_text(json.dumps(policy, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
        additions[path.name] = len(new)

    work.mkdir(parents=True, exist_ok=True)
    (work / 'paths.txt').write_text('etc/localworldequipment.cos\n', encoding='utf-8')
    result = {'competition_ids': len(competition), 'aiken_ids': len(aiken),
              'removed_world': removed_world, 'removed_featured_references': removed_featured,
              'affected_dungeons': affected, 'removed_preview_rows': len(rows) - len(kept),
              'legacy_additions': additions}
    (work / 'result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    apply(parser.parse_args().work)
