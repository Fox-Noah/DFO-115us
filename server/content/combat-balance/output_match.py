"""Current player-output reference and corresponding ordinary-monster HP."""
import json
import math
from fractions import Fraction
from pathlib import Path

HERE = Path(__file__).resolve().parent


def load_policy(hp_policy):
    name = hp_policy.get('output_match_policy')
    return json.loads((HERE / name).read_text('utf-8')) if name else None


def reference(level, policy):
    level = min(max(level, 1), policy['level_cap'])
    source = policy['reference']
    t = (level - 1) / (policy['level_cap'] - 1)
    weapon = source['weapon_endpoints'][0] + t * (
        source['weapon_endpoints'][1] - source['weapon_endpoints'][0])
    stat = source['main_stat_endpoints'][0] + t * (
        source['main_stat_endpoints'][1] - source['main_stat_endpoints'][0])
    rotation = source['ordinary_rotation']
    x, width = level - rotation['junction_level'], rotation['half_width']
    smooth_positive = 0 if x <= -width else x if x >= width else (x + width) ** 2 / (4 * width)
    coefficient = rotation['early'] + rotation['slope'] * smooth_positive
    defense = source['common_defense'][level - 1]
    mitigation = source['defense_denominator'] / (source['defense_denominator'] + defense)
    output = weapon * (1 + stat / 250) * coefficient * mitigation / source['damage_divisor']
    endurance = policy['endurance']
    progress = ((level - 1) / endurance['transition_scale']) ** endurance['transition_power']
    effort = endurance['initial'] + (endurance['plateau'] - endurance['initial']) * (1 - math.exp(-progress))
    adjustment = endurance.get('feedback_adjustment')
    if adjustment:
        # Calibrate the current output/effort model with a smooth, descending
        # early excess. Awakening catch-up below keeps its existing schedule.
        progress = ((level - 1) / adjustment['fade_scale']) ** adjustment['fade_power']
        effort *= adjustment['mature_scale'] + adjustment['early_excess'] * math.exp(-progress)
    catchup = endurance.get('milestone_catchup')
    if catchup:
        for milestone in catchup['levels']:
            t = max(0, min(1, (level - milestone - catchup['grace_levels']) / catchup['recovery_levels']))
            effort *= 1 + catchup['relative_increase'] * (3*t*t - 2*t*t*t)
    return output, effort


def common_hp(level, policy):
    output, effort = reference(level, policy)
    return max(1, math.floor(output * effort + .5))


def target_hp(edit, common_basis, policy):
    # Preserve the actual rank relationship without replaying old arrays or
    # deriving Named/Boss from unrounded historical Common cells.
    value = Fraction(common_hp(edit['level'], policy) * edit['output_match_before'],
                     common_basis[edit['level']])
    rounded = (2 * value.numerator + value.denominator) // (2 * value.denominator)
    # Apply the overall adjustment after the existing per-rank integer HP.
    # Replaying the model therefore preserves the exact previous rounding.
    value = rounded * Fraction(policy.get('final_cell_scale', '1'))
    return max(1, (2 * value.numerator + value.denominator) // (2 * value.denominator))
