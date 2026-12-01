"""Common-derived Boss HP and defense, including the authored level ramp."""
from fractions import Fraction


def boss_multiplier(policy, level, column):
    column = str(column)
    finish = Fraction(str(policy['column_multipliers'][column]))
    ramp = policy.get('level_ramp')
    if ramp is None:
        return finish
    first, last = ramp['start_level'], ramp['full_level']
    if not 1 <= first < last <= policy['levels']:
        raise ValueError('Boss ramp levels are outside the authored table')
    if ramp['interpolation'] != 'smoothstep':
        raise ValueError('Unsupported Boss level interpolation')
    start = Fraction(str(ramp['start_column_multipliers'][column]))
    t = Fraction(max(first, min(level, last)) - first, last - first)
    smooth = 3 * t * t - 2 * t * t * t
    return start + (finish - start) * smooth


def boss_cell(common, policy, level, column):
    """Round once after multiplying the current Common cell by an exact ratio."""
    value = common * boss_multiplier(policy, level, column)
    result = (2 * value.numerator + value.denominator) // (2 * value.denominator)
    if not 0 < result < 2**31:
        raise ValueError(f'Boss cell is outside the positive I32 range: L{level} col{column}')
    return result
