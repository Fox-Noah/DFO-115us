"""Refresh drop-only profession templates from registered combat EQU sources."""
import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import sys

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / 'script'
AUTHOR = HERE / 'profession-template-exclusions.json'
sys.path.insert(0, str(HERE.parent / 'custom-options'))
from skill_catalog import field, registry  # noqa: E402
from eligibility import profession_names, profession_template  # noqa: E402


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    args.work.mkdir(parents=True, exist_ok=True)
    before = AUTHOR.read_bytes()
    design = json.loads(before)
    existing = {row['id']: row for row in design['equipment']}
    # Avatar/creature/title definitions do not belong to ordinary combat
    # equipment pools. Do not read hundreds of thousands of cosmetic files.
    index = [(ident, path) for ident, path in registry(SCRIPT / 'list/equipment.lst', 'equ')
             if path.startswith('equipment/character/')
             and not any(part in path.split('/') for part in
                         ('avatar', 'at_avatar', 'title', 'creature'))]
    profession_names()  # Initialize once before worker reads.

    def collect(pair):
        ident, path = pair
        source = (SCRIPT / path).read_text('utf-8-sig')
        template = profession_template(source)
        if not template:
            return None
        rarity = field(source, 'rarity')
        return dict(id=ident, path=path, name=field(source, 'name'), **template,
                    rarity=int(rarity) if rarity.isdigit() else -1,
                    skill_reference=any(tag in source for tag in
                                        ('[skill levelup]', '[skill data up]', '[change status on skill]')),
                    set_id=field(source, 'part set index'))

    with ThreadPoolExecutor(max_workers=16) as pool:
        matched = [row for row in pool.map(collect, index) if row]
    # Drop exclusions are monotonic here. Preserve previous explicit decisions
    # and their metadata; this command does not authorize re-enabling anything.
    added = [row for row in matched if row['id'] not in existing]
    merged = {**{row['id']: row for row in matched}, **existing}
    design['schema'] = 2
    design['identification'] = (
        'Complete native profession suffix after a standardized prefix; normalize '
        'gender/element/build brackets and whitespace; require combat equipment '
        'and native usable-job restriction. No rarity, weapon or minimum-family-size exception.'
    )
    design['equipment'] = [merged[ident] for ident in sorted(merged)]
    report = dict(applied=args.apply, scanned=len(index), matched=len(matched),
                  before=len(existing), after=len(merged), added=added,
                  added_by_family=dict(sorted(Counter(row['family'] for row in added).items())),
                  added_by_rarity=dict(sorted(Counter(row['rarity'] for row in added).items())))
    (args.work / 'classification.json').write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    if args.apply:
        before_path = args.work / 'profession-template-exclusions.before.json'
        if not before_path.exists():
            before_path.write_bytes(before)
        if AUTHOR.read_bytes() != before:
            raise RuntimeError('profession template author changed during classification')
        AUTHOR.write_text(json.dumps(design, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps({key: value for key, value in report.items()
                      if key not in ('added', 'added_by_family')}, ensure_ascii=False))


if __name__ == '__main__':
    main()
