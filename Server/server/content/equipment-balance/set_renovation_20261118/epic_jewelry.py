"""Author the six output-oriented sets from the 95 epic renovation."""
import argparse
from pathlib import Path
import re

from dragon_series import absent, command, own, skill_used, spawn
from epic_tyrant import counter_payload, skill_event_author
from native import (COMMON, ROOT, Changes, appendage, attack, block, buff_stat, defense, equipment,
                    extra_damage, fixed_buff, periodic, remaining_cooldown, resource_above,
                    restore, set_tier, stat_effect, status_marker, tag, three_attacks, units)

SET_PATH = 'equipment/character/partset2/'
WORN = {
    12672: (('amulet', 100300946), ('wrist', 100312640), ('ring', 100322533)),
    12674: (('support', 100344897), ('magicstone', 100353080), ('earring', 100390020)),
    12722: (('amulet', 100300953), ('wrist', 100312647), ('ring', 100322540)),
    12723: (('amulet', 100300954), ('wrist', 100312648), ('ring', 100322541)),
    12725: (('support', 100344904), ('magicstone', 100353087), ('earring', 100390027)),
    12726: (('support', 100344905), ('magicstone', 100353088), ('earring', 100390028)),
}
TIPSY, SURFING, MOOD, AMULET_READY, CUBE_ONE, CUBE_TWO, CUBE_THREE, CUBE_ACTIVE, CUBE_REPEAT = range(-964409, -964400)
REINCARNATION_CANDIDATE, JUSTICE_HITS, NOT_DASHING = range(-964400, -964397)
REINCARNATION_COUNTER, JUSTICE_COUNTER, DREAM_SUPPRESSED = range(964400, 964403)
CUBE_REROLL = 964420
TAKE_HIT = tag('hit', 1)
EVADE = tag('hit', 0)


def select(identity, milliseconds=100):
    return periodic(milliseconds) + own(identity)


def tech(amount, condition=None):
    return stat_effect((('skill attack bonus rate', amount),), condition, 150 if condition else 0)


def final_damage(amount, condition=None):
    return stat_effect((('all attack bonus rate', amount),), condition, 150 if condition else 0)


def plus_damage(amount):
    return stat_effect((('add increase damage', amount),))


def crit_damage(amount, condition, milliseconds):
    return stat_effect((('add increase critical damage', amount),), condition, milliseconds)


def grade(name):
    return tag('target grade', f'`{name}`')


def clock(milliseconds):
    return tag('cooltime', milliseconds)


def cooldown_index(skills, amount):
    body = ''.join(f'\t{row["token"]}\n\t{row["id"]}\t{amount}\n'
                   for row in sorted(skills, key=lambda skill: (skill['job'], skill['id'])))
    return '[skill index cooltime reduce rate]\n' + body + '[/skill index cooltime reduce rate]\n'


def ranks(changes, item, selector, amount):
    source = changes.read(item)
    container = next(body for field, body, _, _ in units(source) if field == 'all skill item container')
    for field, value in (('lower bound level', selector), ('upper bound level', selector), ('value', amount)):
        container = re.sub(rf'(\[{field}\]\n\s*)\d+', rf'\g<1>{value}', container)
    return container


def write(changes, set_id, pieces, tier, *, keep=()):
    for (slot, identity), (copy, effects) in zip(WORN[set_id], pieces, strict=True):
        path = f'{COMMON}{slot}/{identity}.equ'
        source = changes.read(path)
        changes.put(path, equipment(source, copy, effects))
    path = f'{SET_PATH}set_item_{set_id}.equ'
    keep = ''.join(keep)
    changes.put(path, '#PVF_File\n' + set_tier(3, tier[0], keep + tier[1]))


def landscape(changes):
    tipsy = select(TIPSY)
    wrist = final_damage(20, select(SURFING)) + stat_effect(defense(20), select(NOT_DASHING), 150)
    ring = extra_damage('all', 10, attack() + resource_above('hp', '>', 70))
    write(changes, 12672, (
        ('连续站立或步行2秒后，进入微醺10秒。微醺时，所有属性强化 +45，攻击时物理、魔法、独立攻击力 +15%。微醺第5秒起，所受伤害 +10%，持续1秒。',
         stat_effect((('all elemental attack', 45, '+'),), tipsy, 150)),
        ('前冲或跳跃时进入踏浪，最终伤害 +20%，最多持续6秒。前冲攻击命中后，踏浪额外持续6秒。未前冲时，物理、魔法防御力 +20%。', wrist),
        ('攻击时，火属性强化、冰属性强化均以两者中较高的一项计算。\nHP高于70%时，攻击附加10%伤害。', ring),
    ), ('所有属性强化 +30。\n微醺或踏浪时，技能攻击力 +22%。交替进入微醺和踏浪时，恢复最大HP、MP的5%。（冷却时间5秒）',
        tag('all elemental attack', 30) + tech(22, select(MOOD))))


def rebirth(changes, regular_cooldown, awakened):
    support = f'{COMMON}support/100344897.equ'
    used = skill_used()
    counter = block(periodic(100) + absent(REINCARNATION_COUNTER), appendage(REINCARNATION_COUNTER, 0))
    counter += block(used, tag('add check count', REINCARNATION_COUNTER, '+', 1))
    counter += block(used + tag('check count appendage', REINCARNATION_COUNTER, '>=', 5) +
                     own(REINCARNATION_CANDIDATE) + clock(12000),
                     remaining_cooldown('random skill', -100, limit=15000) +
                     tag('add check count', REINCARNATION_COUNTER, '+', -5))
    write(changes, 12674, (
        ('非觉醒技能、一觉技能、二觉技能等级 +1（特性技能除外）。\n消耗品冷却时间 +30%。\n施放技能时，恢复最大MP的1%。（冷却时间3秒）',
         ranks(changes, support, 1101, 1) + block(used + clock(3000), restore('mp', 1))),
        ('所有属性强化 +28。\n每施放5次技能，使随机一项剩余冷却时间不超过15秒的非觉醒技能立即冷却。（冷却时间12秒）',
         tag('all elemental attack', 28) + counter),
        ('攻击时，额外增加18%的伤害增加量。\n单次受击损失超过最大HP的15%时，3秒内恢复本次损失HP的50%。（冷却时间20秒）', plus_damage(18)),
    ), ('非觉醒技能冷却时间 -15%。\n攻击时，附加22%伤害。\n施放觉醒技能时，其他非觉醒技能的剩余冷却时间缩短20%。',
        regular_cooldown + extra_damage('all', 22) +
        block(awakened, remaining_cooldown('all skill', -20))))


def sage(changes):
    below = lambda amount: periodic(100) + resource_above('mp', '<', amount)
    element = ''
    for step in range(1, 9):
        bounds = resource_above('mp', '<=', 100 - step * 10)
        if step < 8:
            bounds += resource_above('mp', '>', 90 - step * 10)
        element += stat_effect((('all elemental attack', step * 6, '+'),), periodic(100) + bounds, 150)
    write(changes, 12722, (
        ('技能MP消耗量 +30%。\nMP低于60%时，物理、魔法、独立攻击力 +24%。', stat_effect(three_attacks(24), below(60), 150)),
        ('每秒消耗最大MP的2%，最多消耗至15%。\nMP低于40%时，技能攻击力 +24%。', tech(24, below(40))),
        ('自然MP恢复量 -30%。\n每缺少10% MP，所有属性强化 +6。（最多 +48）', element),
    ), ('MP低于50%时，攻击附加25%伤害，所受伤害 -15%。\nMP为0时，攻击命中恢复最大MP的30%。（冷却时间15秒）',
        extra_damage('all', 25, attack() + resource_above('mp', '<', 50)) +
        block(attack() + resource_above('mp', '=', 0) + clock(15000), restore('mp', 30))))


def dream(changes):
    necklace = tag('stuck resistance', 200) + stat_effect(three_attacks(20), select(AMULET_READY), 150)
    necklace += block(TAKE_HIT, appendage(DREAM_SUPPRESSED, 5000))
    necklace += block(EVADE, tag('remove appendage', DREAM_SUPPRESSED))
    wrist = ''
    for percent in range(1, 31):
        lower = tag('is stat', '`myself`', -1, '`stuck resistance`', '`=>`', 10 * percent)
        upper = tag('is stat', '`myself`', -1, '`stuck resistance`', '`<`', 10 * (percent + 1)) if percent < 30 else ''
        wrist += final_damage(f'{0.8 * percent:.1f}', periodic(100) + lower + upper)
    write(changes, 12723, (
        ('回避率 +20%。\n攻击时，物理、魔法、独立攻击力 +20%。受击后该效果失效5秒，成功回避攻击时立即恢复。',
         necklace),
        ('每有1%回避率，最终伤害 +0.8%。（最多计入30%回避率）', wrist),
        ('成功回避攻击时，暴击伤害 +28%，持续5秒。', crit_damage(28, EVADE, 5000)),
    ), ('最大HP、最大MP各 +1500，命中率、回避率各 +15%。\n攻击时，附加22%伤害。\n成功回避攻击时，进入无敌状态1秒、霸体状态3秒。（冷却时间8秒）',
        tag('HP MAX', 1500) + tag('MP MAX', 1500) + tag('stuck', -15) + tag('stuck resistance', 150) +
        extra_damage('all', 22) + block(EVADE + clock(8000), fixed_buff('invincible', 1000)) +
        block(EVADE + clock(8000), fixed_buff('superarmor', 3000))))


def cube(changes, regular_cooldown):
    phase_stats = stat_effect(three_attacks(25), select(CUBE_ONE), 150)
    phase_stats += stat_effect((('all elemental attack', 60, '+'),), select(CUBE_TWO), 150)
    phase_stats += tech(22, select(CUBE_THREE))
    write(changes, 12725, (
        ('非觉醒技能冷却时间 -15%。\n每施放3次技能，下一次非觉醒技能的攻击力 +30%。', regular_cooldown),
        ('进入地下城时随机进入一种相态，此后每12秒重新选择。\n物理、魔法、独立攻击力 +25%。\n所有属性强化 +60。\n技能攻击力 +22%，所受伤害 -20%。', phase_stats),
        ('最终伤害 +20%。\n输入装备属性指令时，恢复最大HP、MP的10%。装备异次元的魔方时，立即重新转动魔方。（冷却时间15秒）',
         tag('command', 'RAW\t058B000000') + final_damage(20) +
         block(command() + clock(15000), restore('hp', 10) + restore('mp', 10) + spawn(CUBE_REROLL))),
    ), ('魔方相态生效时，攻击附加24%伤害。\n连续两次转出相同相态时，技能攻击力 +15%，持续20秒。', 
        extra_damage('all', 24, attack() + own(CUBE_ACTIVE)) + tech(15, select(CUBE_REPEAT))))


def justice(changes, cooldown):
    support, stone = f'{COMMON}support/100344905.equ', f'{COMMON}magicstone/100353088.equ'
    pursuit = extra_damage('all', 25, attack() + grade('real common'))
    for enemy in ('champion', 'named', 'boss'):
        pursuit += extra_damage('all', 15, attack() + grade(enemy))
    path = f'{SET_PATH}set_item_12726.equ'
    ranks_1_to_80 = next(body for field, body, _, _ in units(changes.read(path))
                         if field == 'piece set ability').split('[all skill item container]\n', 1)[1]
    ranks_1_to_80 = '[all skill item container]\n' + ranks_1_to_80.split('[/all skill item container]\n', 1)[0]
    ranks_1_to_80 += '[/all skill item container]\n'
    tick = periodic(100)
    judgment = block(tick + absent(JUSTICE_COUNTER), appendage(JUSTICE_COUNTER, 0))
    for enemy in ('champion', 'boss'):
        judgment += block(attack() + grade(enemy), tag('add check count', JUSTICE_COUNTER, '+', 1))
    can_judge = tick + tag('check count appendage', JUSTICE_COUNTER, '>=', 20)
    judgment += block(can_judge + clock(15000), tag('equipment duration', 10000) +
                      buff_stat('skill attack bonus rate', 25) +
                      tag('add check count', JUSTICE_COUNTER, '+', -20))
    write(changes, 12726, (
        ('消耗1～4 SP的非觉醒技能等级 +2。\n技能攻击力 +15%。', ranks(changes, support, 1102, 2) + tech(15)),
        ('消耗3 SP的非觉醒技能、一觉与二觉技能等级 +2。\n攻击普通怪物时附加25%伤害，攻击稀有、精英、领主怪物时附加15%伤害。',
         ranks(changes, stone, 1103, 2) + pursuit),
        ('消耗至少4 SP的非觉醒技能及觉醒技能冷却时间 -15%。\n物理、魔法、独立攻击力 +18%。', cooldown + stat_effect(three_attacks(18))),
    ), ('所有职业原1～80级技能等级 +1（特性技能除外）。\n累计命中精英或领主20次时，技能攻击力 +25%，持续10秒。（冷却时间15秒）', judgment),
        keep=(ranks_1_to_80,))


def render(work):
    changes = Changes()
    authored = skill_event_author()
    engine = authored.Engine()
    regular = cooldown_index((row for row in engine.rows if row['awakening_stage'] == 0), -15)
    long = cooldown_index((row for row in engine.rows if row['awakening_stage'] or row['sp'] >= 4), -15)
    landscape(changes)
    rebirth(changes, regular, authored.awakening())
    sage(changes)
    dream(changes)
    cube(changes, regular)
    justice(changes, long)
    changes.register_appendages('renovation_20261118', {
        REINCARNATION_COUNTER: counter_payload(5),
        JUSTICE_COUNTER: counter_payload(20),
        DREAM_SUPPRESSED: status_marker(5000),
    })
    header = ROOT / '补丁合集/equipment-conditions/epic_jewelry_data.h'
    constants = locals_for_header()
    header.write_text('#pragma once\nnamespace epic_jewelry_data {\n' +
                      ''.join(f'inline constexpr int {name} = {value};\n' for name, value in constants.items()) +
                      '}\n', encoding='utf-8')
    changes.apply(work)


def locals_for_header():
    return {name: globals()[name] for name in (
        'TIPSY', 'SURFING', 'MOOD', 'AMULET_READY', 'CUBE_ONE', 'CUBE_TWO', 'CUBE_THREE', 'CUBE_ACTIVE',
        'CUBE_REPEAT', 'REINCARNATION_CANDIDATE', 'NOT_DASHING', 'CUBE_REROLL', 'DREAM_SUPPRESSED')}


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--work', type=Path, required=True)
    render(parser.parse_args().work)
