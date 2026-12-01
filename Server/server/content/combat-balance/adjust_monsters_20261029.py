"""Author/replay the 2026-10-29 HP ramp and Named/Boss attack adjustment.

The first invocation captures exact current cells to WORK/monster-cells.json.
Later invocations replay that plan, never multiply the already adjusted data.
This only edits script sources; the caller must pack the emitted paths.txt.
"""
import argparse
from collections import Counter
from fractions import Fraction
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[4]
SCRIPT = ROOT / 'script'
VERSION = 'monster-balance-20261029-v1'
RANKS = ('common', 'named', 'boss')
PATHS = {rank: f'monster/{rank}monsterbaseparameter.tbl' for rank in RANKS}


def nearest(value):
    return (value.numerator * 2 + value.denominator) // (2 * value.denominator)


def decode(raw):
    source = raw.decode('utf-8-sig')
    offset = source.index('\n') + 1
    spans = list(re.finditer(r'-?\d+', source[offset:]))
    if len(spans) != 5000:
        raise ValueError(f'expected 200 x 25 integer cells, got {len(spans)}')
    values = [int(m[0]) for m in spans]
    if [values[row * 25] for row in range(200)] != list(range(1, 201)):
        raise ValueError('level column is not 1..200')
    return source, offset, spans, values


def factor(level, full_level):
    if level <= 20:
        t = Fraction(max(0, level - 1), 19)
        return 1 + 3 * t * t - 2 * t * t * t
    t = Fraction(min(level, full_level) - 20, full_level - 20)
    return 2 + 2 * (3 * t * t - 2 * t * t * t)


def author(raws, full_level):
    values = {rank: decode(raw)[3] for rank, raw in raws.items()}
    edits = []
    for rank in RANKS:
        for level in range(1, 201):
            base = (level - 1) * 25
            targets = {}
            multiplier = factor(min(level, 100), full_level)
            hp = nearest(values[rank][base + 5] * multiplier)
            if rank == 'boss':
                hp = nearest(values['common'][base + 5] * multiplier) * 4
            targets[5] = hp
            if rank != 'common':
                for column in (7, 9):
                    targets[column] = nearest(Fraction(values[rank][base + column] * 3, 4))
            for column, after in targets.items():
                before = values[rank][base + column]
                if before != after:
                    edits.append(dict(path=PATHS[rank], level=level, column=column,
                                      index=base + column, before=before, after=after))
    return dict(version=VERSION, full_level=full_level,
                hp_multiplier='L1..20: 1+smoothstep((L-1)/19); L20..100: 2+2*smoothstep((L-20)/80); L100+: 4',
                boss_hp='adjusted Common HP * 4', attack_multiplier='3/4',
                rounding='nearest integer; positive half up', edits=edits)


def rewrite(raw, edits, restore):
    source, offset, spans, values = decode(raw)
    for edit in edits:
        actual = values[edit['index']]
        if actual not in (edit['before'], edit['after']):
            raise ValueError(f"cell changed outside plan: {edit['path']} L{edit['level']} col{edit['column']}: {actual}")
    for edit in sorted(edits, key=lambda e: e['index'], reverse=True):
        match = spans[edit['index']]
        value = edit['before'] if restore else edit['after']
        source = source[:offset + match.start()] + str(value) + source[offset + match.end():]
    prefix = b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b''
    return prefix + source.encode('utf-8')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--full-level', type=int, required=True,
                        help='HP reaches 4x at this level; current user ruling is 100')
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument('--apply', action='store_true')
    mode.add_argument('--restore', action='store_true')
    args = parser.parse_args()
    if args.full_level != 100:
        parser.error('the confirmed 2026-10-29 curve requires --full-level 100')
    args.work.mkdir(parents=True, exist_ok=True)
    plan_path = args.work / 'monster-cells.json'
    raws = {rank: (SCRIPT / path).read_bytes() for rank, path in PATHS.items()}
    if plan_path.exists():
        plan = json.loads(plan_path.read_text('utf-8'))
        if (plan['version'], plan['full_level']) != (VERSION, args.full_level):
            raise ValueError('existing plan version/endpoint differs; use its original arguments')
    else:
        if args.restore:
            raise ValueError('restore requires the original captured monster-cells.json')
        plan = author(raws, args.full_level)
        with plan_path.open('x', encoding='utf-8', newline='\n') as output:
            json.dump(plan, output, ensure_ascii=False, indent=2)
            output.write('\n')
    grouped = {path: [] for path in PATHS.values()}
    for edit in plan['edits']:
        if edit['path'] not in grouped or edit['column'] not in (5, 7, 9):
            raise ValueError('unexpected target in captured plan')
        if edit['index'] != (edit['level'] - 1) * 25 + edit['column']:
            raise ValueError('captured plan cell coordinates disagree')
        grouped[edit['path']].append(edit)
    changes = {}
    for rank, raw in raws.items():
        path = PATHS[rank]
        after = rewrite(raw, grouped[path], args.restore)
        if after != raw:
            changes[path] = (raw, after)
    # Read every target before any write so a stale plan never partially applies.
    for path, (before, _) in changes.items():
        if (SCRIPT / path).read_bytes() != before:
            raise ValueError('source changed during preparation: ' + path)
    if args.apply or args.restore:
        for path, (before, after) in changes.items():
            target = SCRIPT / path
            if target.read_bytes() != before:
                raise ValueError('source changed before write: ' + path)
            target.write_bytes(after)
        manifest = args.work / 'paths.txt'
        old_paths = set(manifest.read_text('utf-8').splitlines()) if manifest.exists() else set()
        manifest.write_text('\n'.join(sorted(old_paths | set(changes))) + '\n', encoding='utf-8')
    result = dict(version=VERSION, applied=args.apply, restored=args.restore,
                  full_level=args.full_level, changed_paths=list(changes),
                  authored_cells=len(plan['edits']),
                  cells_by_path=dict(Counter(e['path'] for e in plan['edits'])),
                  cells_by_column=dict(Counter(str(e['column']) for e in plan['edits'])))
    (args.work / 'monster-result.json').write_text(
        json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    main()
