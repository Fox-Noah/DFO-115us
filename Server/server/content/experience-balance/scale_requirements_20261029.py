"""Smooth character EXP costs with cumulative 3/2 budget anchors once.

The captured source and plan belong to --work. Replays accept only the captured
before/after source, so an already applied curve is never multiplied again.
This edits the script source only; pack the emitted paths.txt separately.
"""
import argparse
import json
from pathlib import Path
import re
import struct

ROOT = Path(__file__).resolve().parents[4]
SOURCE = ROOT / 'script/character/exptable.tbl'
VERSION = 'experience-requirements-20261029-v2'


def decode(raw):
    cells = []
    lines = raw.decode('utf-8-sig').splitlines()
    if not lines or lines[0] != '#PVF_File':
        raise ValueError('unexpected EXP source header')
    for line in lines[1:]:
        if not line.strip():
            continue
        if line.startswith('RAW\t'):
            cell = bytes.fromhex(line[4:])
            if len(cell) != 5 or cell[0] != 9:
                raise ValueError('EXP RAW cell must be a single type-9 cell')
            cells.append((9, struct.unpack('<I', cell[1:])[0]))
        else:
            if not line.startswith('\t'):
                raise ValueError('EXP value lines must begin with tab')
            parts = line[1:].split('\t')
            if any(not re.fullmatch(r'\d+', part) for part in parts):
                raise ValueError('unexpected EXP value token')
            for part in parts:
                value = int(part)
                if not 0 < value <= 0x7fffffff:
                    raise ValueError('type-0 EXP threshold is outside positive I32')
                cells.append((0, value))
    result = []
    i = 0
    while i < len(cells):
        kind, value = cells[i]
        if kind == 9:
            if i + 1 >= len(cells) or cells[i + 1][0] != 9:
                raise ValueError('unpaired type-9 EXP threshold')
            value = (value << 32) | cells[i + 1][1]
            i += 1
        result.append(value)
        i += 1
    if len(result) != 150 or any(a >= b for a, b in zip([0] + result, result)):
        raise ValueError('expected 150 strictly increasing positive thresholds')
    return result


def encode(thresholds, before):
    newline = '\r\n' if b'\r\n' in before else '\n'
    lines = ['#PVF_File']
    small = []
    for value in thresholds:
        if value <= 0x7fffffff:
            small.append(str(value))
        else:
            if small:
                lines.append('\t' + '\t'.join(small))
                small = []
            for word in (value >> 32, value & 0xffffffff):
                lines.append('RAW\t' + (b'\x09' + struct.pack('<I', word)).hex().upper())
    if small:
        lines.append('\t' + '\t'.join(small))
    prefix = b'\xef\xbb\xbf' if before.startswith(b'\xef\xbb\xbf') else b''
    return prefix + (newline.join(lines) + newline).encode('utf8')


def author(original):
    # SciPy is used only when authoring the first captured plan. Replays and
    # restoration consume its exact integers without rerunning the optimizer.
    import numpy as np
    from scipy.optimize import minimize

    targets = [(value * 3 + 1) // 2 for value in original]
    target = np.asarray(targets, dtype=float)
    log_target = np.log(target)
    costs = np.diff(np.r_[0, target])
    second = np.diff(np.eye(len(original)), n=2, axis=0)
    anchor_indices = np.asarray([26, 98, 149])
    indices = np.arange(len(original))
    smoothing = 20.0

    def objective(log_costs):
        cumulative = np.cumsum(np.exp(log_costs))
        residual = np.log(cumulative) - log_target
        roughness = second @ log_costs
        return residual @ residual + smoothing * (roughness @ roughness)

    def gradient(log_costs):
        values = np.exp(log_costs)
        cumulative = np.cumsum(values)
        residual = np.log(cumulative) - log_target
        return (2 * values * np.cumsum((residual / cumulative)[::-1])[::-1]
                + 2 * smoothing * second.T @ (second @ log_costs))

    def constraints(log_costs):
        cumulative = np.cumsum(np.exp(log_costs))
        return np.r_[np.log(cumulative[anchor_indices]) - log_target[anchor_indices],
                     log_costs[0] - log_target[0]]

    def constraint_gradient(log_costs):
        values = np.exp(log_costs)
        cumulative = np.cumsum(values)
        rows = np.asarray([(indices <= n) * values / cumulative[n]
                           for n in anchor_indices])
        return np.vstack([rows, np.eye(len(original))[0]])

    solution = minimize(objective, np.log(costs), jac=gradient, method='SLSQP',
                        constraints=[dict(type='eq', fun=constraints,
                                          jac=constraint_gradient)],
                        options=dict(maxiter=500, ftol=1e-11))
    if not solution.success or max(abs(constraints(solution.x))) > 1e-8:
        raise ValueError('EXP smoothing did not converge: ' + solution.message)
    rounded = [int(value) for value in np.floor(np.exp(solution.x) + .5)]
    # Remove only integer-rounding residuals, at each cumulative budget anchor.
    corrections = []
    for index in (0, 26, 98, 149):
        correction = targets[index] - sum(rounded[:index + 1])
        if abs(correction) > 150:
            raise ValueError('unexpected EXP rounding correction')
        rounded[index] += correction
        corrections.append(dict(threshold_index=index, adjustment=correction))
    after = []
    for cost in rounded:
        if cost <= 0:
            raise ValueError('smoothed EXP cost is not positive')
        after.append(cost + (after[-1] if after else 0))
    old_costs = [original[0]] + [b - a for a, b in zip(original, original[1:])]
    return dict(version=VERSION, numerator=3, denominator=2,
                smoothing='log cumulative fidelity plus second difference of log marginal cost',
                smoothing_weight=smoothing, solver='SLSQP with analytic gradients',
                iterations=int(solution.nit), objective=float(solution.fun),
                anchor_indices=[0, 26, 98, 149],
                rounding='nearest positive integer, half up; exact cumulative anchor correction',
                rounding_corrections=corrections, before=original, after=after,
                before_costs=old_costs, after_costs=rounded,
                costs=[dict(from_level=i + 1, to_level=i + 2,
                            before=old_costs[i], after=rounded[i])
                       for i in range(len(original))])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', required=True, type=Path)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument('--apply', action='store_true')
    mode.add_argument('--restore', action='store_true')
    args = parser.parse_args()
    args.work.mkdir(parents=True, exist_ok=True)
    saved = args.work / 'exptable-before.tbl'
    plan_path = args.work / 'thresholds.json'
    current = SOURCE.read_bytes()
    if saved.exists():
        before = saved.read_bytes()
        plan = json.loads(plan_path.read_text('utf8'))
        if plan['version'] != VERSION or plan['before'] != decode(before):
            raise ValueError('captured plan does not match its original source')
    else:
        if args.restore:
            raise ValueError('restore requires the original captured source')
        before = current
        original = decode(before)
        plan = author(original)
        saved.write_bytes(before)
        plan_path.write_text(json.dumps(plan, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    after = encode(plan['after'], before)
    if current not in (before, after):
        raise ValueError('EXP source changed outside this captured plan')
    target = before if args.restore else after
    if args.apply or args.restore:
        if SOURCE.read_bytes() != current:
            raise ValueError('EXP source changed before write')
        SOURCE.write_bytes(target)
        (args.work / 'paths.txt').write_text('character/exptable.tbl\n', encoding='utf8')
    result = dict(applied=args.apply, restored=args.restore, path='character/exptable.tbl',
                  thresholds=len(plan['after']), type0=sum(v <= 0x7fffffff for v in plan['after']),
                  type9_pairs=sum(v > 0x7fffffff for v in plan['after']),
                  level28_floor=plan['after'][26], level29_floor=plan['after'][27],
                  level100_floor=plan['after'][98], maximum=plan['after'][-1],
                  old_99_to_100=plan['before_costs'][98],
                  new_99_to_100=plan['after_costs'][98],
                  minimum_cost_ratio_after20=min(b / a for a, b in
                      zip(plan['after_costs'][18:-1], plan['after_costs'][19:])),
                  maximum_cost_ratio_after20=max(b / a for a, b in
                      zip(plan['after_costs'][18:-1], plan['after_costs'][19:])))
    (args.work / 'result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    main()
