"""Capture/replay only the approved current-source monster base HP adjustment.

The formal hp-growth-cells.json stores exact before/after HP cells. --capture
creates it once from the actual three source tables. Replays never multiply
already adjusted HP. Pack only WORK/paths.txt after applying or restoring.
"""
import argparse
from fractions import Fraction
import json
from pathlib import Path
import re

from boss_base import boss_cell
from output_match import load_policy, target_hp

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / 'script'
POLICY_PATH = HERE / 'hp-growth-policy.json'
PLAN_PATH = HERE / 'hp-growth-cells.json'
RANKS = ('common', 'named', 'boss')


def read_table(raw, policy):
    offset = raw.index(b'\n') + 1
    cells = list(re.finditer(rb'-?\d+', raw[offset:]))
    values = [int(cell[0]) for cell in cells]
    width, levels = policy['row_width'], policy['levels']
    if len(values) != width * levels:
        raise ValueError(f'expected {levels} x {width} integer cells, got {len(values)}')
    if values[::width] != list(range(1, levels + 1)):
        raise ValueError('table level column does not match the approved 1..200 range')
    return offset, cells, values


def growth_multiplier(level, anchors):
    if level <= anchors[0]['level']:
        return Fraction(anchors[0]['multiplier'])
    for first, last in zip(anchors, anchors[1:]):
        if level <= last['level']:
            t = Fraction(level - first['level'], last['level'] - first['level'])
            smooth = 3 * t * t - 2 * t * t * t
            start, end = Fraction(first['multiplier']), Fraction(last['multiplier'])
            return start + (end - start) * smooth
    return Fraction(anchors[-1]['multiplier'])


def multiplier(level, policy):
    value = growth_multiplier(level, policy['anchors'])
    scale = policy.get('current_scale')
    if scale:
        start, end = scale['from_level'], scale['through_level']
        t = max(Fraction(0), min(Fraction(1), Fraction(level - start, end - start)))
        smooth = 3 * t * t - 2 * t * t * t
        value *= Fraction(scale['from_multiplier']) + (
            Fraction(scale['to_multiplier']) - Fraction(scale['from_multiplier'])) * smooth
    return value * Fraction(policy.get('post_scale', '1'))


def nearest(value):
    return (2 * value.numerator + value.denominator) // (2 * value.denominator)

def previous_release_hp(value, level, policy):
    scaled = nearest(value * Fraction(policy.get('post_cell_scale', '1')))
    return nearest(scaled * growth_multiplier(level, policy['level_growth_bonus']))


def scale_authored_hp(value, level, policy):
    previous = previous_release_hp(value, level, policy)
    authored = nearest(previous * growth_multiplier(level, policy['current_hp_multiplier']))
    return nearest(authored * Fraction(policy.get('final_cell_scale', '1')))

def current_boss_policy(policy):
    boss = json.loads((HERE / 'design.json').read_text('utf-8'))['boss_base']
    if (boss['source'], boss['target'], boss['levels'], boss['row_width']) != (
            policy['paths']['common'], policy['paths']['boss'],
            policy['levels'], policy['row_width']):
        raise ValueError('current Boss author table contract differs from the HP policy')
    return {key: boss[key] for key in (
        'source', 'target', 'levels', 'row_width', 'column_multipliers', 'level_ramp')
        if key in boss}


def capture(raws, policy, boss_policy):
    values = {rank: read_table(raw, policy)[2] for rank, raw in raws.items()}
    edits = []
    for level in range(1, policy['levels'] + 1):
        index = (level - 1) * policy['row_width'] + policy['column']
        factor = multiplier(level, policy)
        common = nearest(values['common'][index] * factor)
        if values['boss'][index] != boss_cell(values['common'][index], boss_policy, level, policy['column']):
            raise ValueError(f'current Boss/Common HP ratio differs at level {level}')
        for rank in RANKS:
            before = values[rank][index]
            after = (boss_cell(common, boss_policy, level, policy['column'])
                     if rank == 'boss' else nearest(before * factor))
            scaled = scale_authored_hp(after, level, policy)
            if not 0 < scaled < 2**31:
                raise ValueError(f'target HP cannot be represented by the current I32 cell: {rank} L{level}')
            edit = dict(path=policy['paths'][rank], rank=rank, level=level,
                              column=policy['column'], index=index,
                              before=before, prior_release_after=previous_release_hp(after, level, policy), after=scaled)
            if 'post_cell_scale' in policy:
                edit['previous_after'] = after
            edits.append(edit)
    return dict(revision=policy['revision'], policy=policy, boss_policy=boss_policy,
                basis='Exact source HP values read before this adjustment; no PVF/sk.dat copy',
                edits=edits)


def rewrite(raw, edits, policy, restore):
    offset, cells, values = read_table(raw, policy)
    for edit in edits:
        actual = values[edit['index']]
        allowed = [edit['before'], edit['after']]
        if 'previous_after' in edit:
            allowed.append(edit['previous_after'])
        if 'prior_release_after' in edit:
            allowed.append(edit['prior_release_after'])
        if 'superseded_after' in edit:
            allowed.append(edit['superseded_after'])
        if 'output_match_before' in edit:
            allowed.append(edit['output_match_before'])
        if actual not in allowed:
            raise ValueError(f"HP changed outside captured plan: {edit['path']} L{edit['level']}: {actual}")
    result = raw
    for edit in sorted(edits, key=lambda entry: entry['index'], reverse=True):
        cell = cells[edit['index']]
        value = edit['before'] if restore else edit['after']
        result = (result[:offset + cell.start()] + str(value).encode('ascii')
                  + result[offset + cell.end():])
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--capture', action='store_true', help='Create the formal exact-current-cell plan once')
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument('--apply', action='store_true')
    mode.add_argument('--restore', action='store_true')
    args = parser.parse_args()
    if args.capture and args.restore:
        parser.error('--restore uses the existing formal plan; it cannot capture a new baseline')
    policy = json.loads(POLICY_PATH.read_text('utf-8'))
    if args.capture and policy.get('output_match_policy'):
        raise ValueError('output-matched HP replays its registered v15 basis; do not recapture adjusted tables')
    boss_policy = current_boss_policy(policy)
    raws = {rank: (SCRIPT / policy['paths'][rank]).read_bytes() for rank in RANKS}
    if args.capture:
        plan = capture(raws, policy, boss_policy)
        # Never recapture an already adjusted source or overwrite the actual preimage.
        with PLAN_PATH.open('x', encoding='utf-8', newline='\n') as output:
            json.dump(plan, output, ensure_ascii=False, indent=2)
            output.write('\n')
    else:
        plan = json.loads(PLAN_PATH.read_text('utf-8'))
    if (plan['revision'], plan['policy'], plan['boss_policy']) != (
            policy['revision'], policy, boss_policy):
        raise ValueError('formal plan and current policy differ; do not replay a superseded baseline')
    grouped = {path: [] for path in policy['paths'].values()}
    seen = set()
    for edit in plan['edits']:
        if (edit['rank'] not in RANKS
                or edit['path'] != policy['paths'][edit['rank']]
                or edit['column'] != policy['column']
                or not 1 <= edit['level'] <= policy['levels']
                or edit['index'] != (edit['level'] - 1) * policy['row_width'] + policy['column']):
            raise ValueError('formal plan contains an unexpected target')
        identity = (edit['rank'], edit['level'])
        if identity in seen:
            raise ValueError('formal plan contains a duplicate HP target')
        seen.add(identity)
        grouped[edit['path']].append(edit)
    if len(seen) != len(RANKS) * policy['levels']:
        raise ValueError('formal plan does not cover all approved HP cells')
    output_policy = load_policy(policy)
    if output_policy:
        common_basis = {edit['level']: edit['output_match_before'] for edit in plan['edits']
                        if edit['rank'] == 'common'}
        for edit in plan['edits']:
            if edit['after'] != target_hp(edit, common_basis, output_policy):
                raise ValueError(f"formal HP does not match the current output model: {edit['rank']} L{edit['level']}")
    else:
        base_key = 'previous_after' if 'post_cell_scale' in policy else 'after'
        common_after = {edit['level']: edit[base_key] for edit in plan['edits'] if edit['rank'] == 'common'}
        for edit in plan['edits']:
            if edit['rank'] == 'boss' and edit['after'] != scale_authored_hp(boss_cell(
                    common_after[edit['level']], boss_policy, edit['level'], policy['column']), edit['level'], policy):
                raise ValueError(f"formal Boss HP does not match the current level curve: L{edit['level']}")
    changes = {}
    for rank, raw in raws.items():
        path = policy['paths'][rank]
        after = rewrite(raw, grouped[path], policy, args.restore)
        if after != raw:
            changes[path] = (raw, after)
    # Read every target before any write; only HP digit spans are replaced.
    for path, (before, _) in changes.items():
        if (SCRIPT / path).read_bytes() != before:
            raise ValueError('source changed during preparation: ' + path)
    for path, (before, after) in changes.items():
        target = SCRIPT / path
        if target.read_bytes() != before:
            raise ValueError('source changed before write: ' + path)
        target.write_bytes(after)
    args.work.mkdir(parents=True, exist_ok=True)
    (args.work / 'paths.txt').write_text(
        '\n'.join(sorted(policy['paths'].values())) + '\n', encoding='utf-8')
    result = dict(revision=policy['revision'], applied=args.apply, restored=args.restore,
                  formal_policy=str(POLICY_PATH), formal_plan=str(PLAN_PATH),
                  changed_paths=list(changes), authored_cells=len(plan['edits']),
                  changed_hp_cells=sum(edit['prior_release_after'] != edit['after'] for edit in plan['edits']),
                  current_boss_policy=boss_policy,
                  active_model=policy.get('output_match_policy', 'legacy level multiplier'),
                  samples=[dict(level=level, multiplier=(str(Fraction(next(edit['after'] for edit in plan['edits']
                                                         if edit['rank']=='common' and edit['level']==level),
                                                     common_basis[level])) if output_policy else
                                                       str(growth_multiplier(level, policy['current_hp_multiplier']))),
                                    hp={rank: dict(before=next(edit.get('output_match_before', edit['prior_release_after']) for edit in plan['edits']
                                                           if edit['rank'] == rank and edit['level'] == level),
                                               after=next(edit['after'] for edit in plan['edits']
                                                          if edit['rank'] == rank and edit['level'] == level))
                                    for rank in RANKS})
                           for level in (1, 5, 10, 15, 20, 25, 29, 30, 50, 100, 200)])
    (args.work / 'hp-result.json').write_text(
        json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    main()
