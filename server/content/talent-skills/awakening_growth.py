"""Shared paid-rank and burst budgets for the existing awakening identities."""
from functools import lru_cache
import json
from pathlib import Path

CONFIG = Path(__file__).with_name('awakening-growth.json')


@lru_cache(maxsize=1)
def load():
    return json.loads(CONFIG.read_text('utf8'))


@lru_cache(maxsize=1)
def identities():
    return {(row['job'], row['id']): row for row in load()['skills']}


def plan(row):
    if row.get('kind') != 'awakening':
        return row
    source = identities().get((row['job'], row['id']))
    if source is None:
        return row
    cfg = load()
    result = dict(row)
    result['awakening_growth_revision'] = cfg['revision']
    if source['fixed_native_rank']:
        # Gates and reference actions are not another independent burst.
        result['new_cap'] = result['learnable_cap'] = 1
        result['damage_curve'] = source['before_curve']
        return result
    stage = cfg['stages'][str(source['original_required'])]
    learn = 1 + (cfg['character_level_cap'] - stage['minimum_level']) // cfg['learning_interval']
    maximum = int(row.get('equipment_cap', row['new_maximum']))
    if maximum < learn:
        raise ValueError('Awakening equipment cap below paid ranks: ' + row['path'])
    first = source['before_curve'][0] * stage['first_rank_multiplier']
    full = first * (1 + stage['learned_rank_step'] * (learn - 1))
    result.update(new_cap=learn, learnable_cap=learn, equipment_cap=maximum,
                  new_required=stage['minimum_level'], new_interval=cfg['learning_interval'],
                  new_maximum=maximum, mastery_policy=cfg['revision'],
                  reason='觉醒大招：每10级投入一次，首级及学习成长按觉醒阶段定价；装备上限独立')
    for key in ('new_caps', 'new_awakening'):
        result[key] = [learn if value > 0 else 0 for value in row[key]]
    result['damage_curve'] = [
        first * (1 + stage['learned_rank_step'] * (rank - 1)) if rank <= learn else
        full * (1 + cfg['extra_rank_step'] * (rank - learn))
        for rank in range(1, maximum + 1)
    ]
    return result
