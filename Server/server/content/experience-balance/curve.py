"""Author/replay the current EXP curve from exact per-level costs."""
from fractions import Fraction
from pathlib import Path
import argparse
import json
import zipfile
from scale_requirements_20261029 import decode, encode

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
POLICY = HERE / 'curve-policy.json'
CELLS = HERE / 'curve-cells.json'


def multiplier(level, policy):
    anchors = policy['anchors']
    for first, last in zip(anchors, anchors[1:]):
        if level <= last['level']:
            t = Fraction(level - first['level'], last['level'] - first['level'])
            smooth = 3 * t * t - 2 * t * t * t
            return Fraction(first['multiplier']) + (Fraction(last['multiplier']) - Fraction(first['multiplier'])) * smooth
    return Fraction(anchors[-1]['multiplier'])


def target_costs(costs, policy):
    opening = policy.get('opening_thresholds', [])
    result = [b - a for a, b in zip([0] + opening, opening)]
    result.extend(nearest(costs[level-1] * multiplier(level, policy))
                  for level in range(len(opening) + 1, len(costs) + 1))
    if 'resume_cumulative' in policy:
        join = policy['resume_cumulative']
        index = join['level'] - 2
        result[index] = join['experience'] - sum(result[:index])
    return result


def nearest(value):
    return (2 * value.numerator + value.denominator) // (2 * value.denominator)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--capture', action='store_true')
    parser.add_argument('--restore', action='store_true')
    args = parser.parse_args()
    policy = json.loads(POLICY.read_text('utf-8'))
    path = ROOT / 'script' / policy['source']
    before = path.read_bytes()
    current = decode(before)
    if args.capture:
        costs = [current[0]] + [b - a for a, b in zip(current, current[1:])]
        adjusted = target_costs(costs, policy)
        target, total = [], 0
        for value in adjusted:
            total += value
            target.append(total)
        plan = dict(revision=policy['revision'], policy=policy, before=current, after=target,
                    before_costs=costs, after_costs=adjusted)
        with CELLS.open('x', encoding='utf-8') as stream:
            json.dump(plan, stream, ensure_ascii=False, indent=2)
            stream.write('\n')
    else:
        plan = json.loads(CELLS.read_text('utf-8'))
    if plan['policy'] != policy or current not in (plan['before'], plan['after'], plan.get('previous_after')):
        raise ValueError('Current EXP source changed outside the captured curve author')
    target = plan['before'] if args.restore else plan['after']
    args.work.mkdir(parents=True, exist_ok=True)
    if current != target:
        with zipfile.ZipFile(args.work / 'before-exp.zip', 'x', zipfile.ZIP_DEFLATED) as saved:
            saved.writestr('script/' + policy['source'], before)
        if path.read_bytes() != before:
            raise ValueError('EXP source changed before write')
        path.write_bytes(encode(target, before))
    (args.work / 'paths.txt').write_text(policy['source'] + '\n', 'utf-8')
    print(json.dumps(dict(revision=policy['revision'], modified=int(current != target),
                          threshold_count=len(target), level_cap=policy['level_cap'],
                          samples=[dict(level=level, before=plan['before_costs'][level-1],
                                        after=plan['after_costs'][level-1])
                                   for level in (1, 10, 20, 30, 40, 50, 60, 70, 90, 99)],
                          cumulative_to_100=target[98]), ensure_ascii=False))


if __name__ == '__main__':
    main()
