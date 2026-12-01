"""Hero's Proof: Gale, Search and Reconnaissance."""
import argparse
import json
from pathlib import Path

from native import (COMMON, ROOT, Changes, ailment, appendage, attack, block, change_status, description,
                    defense, enchant, equipment, extra_damage, fixed_buff, on_dash_end,
                    periodic, set_tier, skill_attack_condition, stat_effect, status_marker, tag,
                    three_attacks, units)

SET2 = 'equipment/character/partset2/'
SKILL_READY = 964018
SCOUT_DEFENSE = 964019
SCOUT_COOLDOWN = 964020
GALE_RECOVERY = 964021
GALE_BELT = 964022
FIRE_RESISTANCE = 964023
GALE_FIRST = -964110
SCOUT_CROSS = -964105

MATERIALS = ('cloth', 'leather', 'larmor', 'harmor', 'plate')
GALE_ARMOR = {
    'jacket': (100050801, 100060659, 100070612, 100080635, 100090439),
    'pants': (100100702, 100110645, 100120604, 100130616, 100140434),
    'shoulder': (100150671, 100160586, 100170579, 100180584, 100190405),
    'belt': (100200646, 100210610, 100220579, 100230584, 100240412),
    'shoes': (100250665, 100260626, 100270576, 100280579, 100290425),
}
SCOUT_SUPPORT = 100344903
SCOUT_EARRING = 100390026


def edit(changes, relative, copy, effects):
    path = COMMON + relative
    changes.put(path, equipment(changes.read(path), copy, effects))


def edit_armor(changes, slot, copy, effects):
    for material, identity in zip(MATERIALS, GALE_ARMOR[slot]):
        relative = f'{slot}/{material}/{identity}.equ'
        if material == 'plate':
            edit(changes, relative, copy, effects)
            continue
        path = COMMON + relative
        source = changes.read(path)
        parts = units(source)
        prefix = source[:parts[0][2]]
        changes.put(path, prefix + ''.join(description(field, copy) if field in ('basic explain', 'detail explain')
                                           else body for field, body, _, _ in parts))


def tier(changes, identity, copy, effects):
    changes.put(SET2 + f'set_item_{identity}.equ', '#PVF_File\n' + set_tier(3, copy, effects))


def is_stat(name, comparison, value):
    return tag('is stat', 'myself', -1, f'`{name}`', comparison, value)


def skill_used():
    return tag('event use skill', 'common', -1) + '[/event use skill]\n'


def cooldown_payload(amount, milliseconds):
    rate = amount / 100
    return ('#PVF_File\n' + tag('type', 'add skill data opposite') + tag('duration', milliseconds)
            + tag('int data') + '[/int data]\n'
            + tag('float data', f'{rate}\t{rate}') + '[/float data]\n'
            + tag('string data', 'cooltime', 'use skill item') + '[/string data]\n'
            + tag('etc data', 1, 'except awakening skill') + '[/etc data]\n'
            + tag('max overlap', 1) + tag('renewal appendage', 1) + tag('create limit count', 1))


def recovery_payload(amount, milliseconds):
    return ('#PVF_File\n' + tag('type', 'skill data up') + tag('duration', milliseconds)
            + tag('buff', 0) + tag('max overlap', 1) + tag('renewal appendage', 1)
            + tag('create limit count', 1)
            + tag('string data', '[all]', '`-1`', '[all]', '[cooltime recovery]', '`0`', '+', f'`{amount}`')
            + '[/string data]\n' + tag('int data', '-1\t-1\t1') + '[/int data]\n'
            + tag('float data') + '[/float data]\n')


def gale(changes):
    dash = tag('set my state', 1) + tag('my state', 'dash')
    shoulder = block(skill_used(), appendage(SKILL_READY, 5000))
    shoulder += block(dash + tag('my appendage', SKILL_READY),
                      tag('remove appendage', SKILL_READY) + fixed_buff('superarmor', 5000)
                      + ''.join(tag('stat by condition', name, '%', value)
                                for name, value in three_attacks(15)))
    jacket = tag('attack speed', 150)
    jacket += stat_effect((('skill attack bonus rate', 15),),
                          periodic(100) + is_stat('attack speed', '=>', 400), 150)
    pants = tag('move speed', 150) + stat_effect((('all attack bonus rate', 12),))
    belt = tag('all elemental attack', 22) + block(on_dash_end(), appendage(GALE_BELT, 3000))
    shoes = stat_effect((('move speed', 250, '+'),), periodic(100) + tag('my state', 'dash'), 150)
    three = ''
    for count in range(1, 6):
        present = tag('my appendage', GALE_FIRST + count - 1)
        shoes += stat_effect((('attack speed', 30 * count, '+'), ('all attack bonus rate', 3 * count)),
                             periodic(100) + present, 100)
        three += extra_damage('all', 4 * count, attack() + present)
    three += block(periodic(100) + tag('my appendage', GALE_FIRST + 4), appendage(GALE_RECOVERY, 150))

    pieces = {
        'jacket': ('攻击速度+15%\n攻击速度达到40%时，技能攻击力+15%', jacket),
        'pants': ('移动速度+15%\n前冲攻击的攻击力+150%\n最终伤害+12%', pants),
        'shoulder': ('施放技能后5秒内首次前冲时，获得5秒霸体，期间物理、魔法、独立攻击力+15%', shoulder),
        'belt': ('前冲结束后的3秒内，非觉醒技能冷却时间-10%', belt),
        'shoes': ('前冲时，移动速度+25%\n前冲或移动每累计1秒，获得1层疾风印记，最多5层。静止3秒后清除印记。'
                  '\n每层疾风印记使攻击速度和最终伤害各增加3%', shoes),
    }
    for slot, (copy, effects) in pieces.items():
        edit_armor(changes, slot, copy, effects)
    tier(changes, 12687, ('前冲或移动每累计1秒，获得1层疾风印记，最多5层。静止3秒后清除印记。'
                          '\n与疾风之迅的鞋共享疾风印记\n每层疾风印记使攻击时附加4%的伤害，最多附加20%'
                          '\n疾风印记达到5层时，技能冷却时间恢复速度+15%（觉醒技能除外）'), three)


def search(changes):
    edit(changes, 'amulet/100300952.equ', '火属性攻击命中时，使敌人的火属性抗性-15，持续10秒',
         tag('fire attack', 24) + block(attack() + tag('element', 'fire'),
                                        appendage(FIRE_RESISTANCE, 10000), 'enemy'))
    edit(changes, 'wrist/100312646.equ', '攻击时，附加10%的火属性伤害',
         tag('fire resistance', -25) + extra_damage('fire', 10))
    edit(changes, 'ring/100322539.equ', ('物理、魔法、独立攻击力+15%\n'
         '攻击时，有10%的几率使敌人进入灼伤状态5秒，灼伤伤害为攻击力的4%'),
         block(attack(), ailment('burn', 5000, (4, 0, 1, 0), 10), 'enemy') + stat_effect(three_attacks(15)))
    tier(changes, 12688, '赋予武器火属性攻击\n攻击灼伤状态的敌人时，技能攻击力+20%',
         enchant('fire') + skill_attack_condition(0, 20, 'target active status', 'burn'))


def scout(changes):
    back = attack() + tag('attack condition', '`back attack`')
    counter = attack() + tag('attack condition', '`counter`')
    edit(changes, f'support/{SCOUT_SUPPORT}.equ', '背击攻击力+22%\n背击命中时，物理、魔法暴击率+15%，持续5秒',
         stat_effect((('physical critical hit', 15, '+'), ('magical critical hit', 15, '+')), back, 5000))
    edit(changes, 'magicstone/100353086.equ',
         '背击或破招攻击命中时，使敌人的物理、魔法防御力-15%，持续10秒',
         block(back, appendage(SCOUT_DEFENSE, 10000), 'enemy')
         + block(counter, appendage(SCOUT_DEFENSE, 10000), 'enemy'))
    edit(changes, f'earring/{SCOUT_EARRING}.equ',
         '背击敌人或攻击防御力降低的敌人时，最终伤害+10%', tag('all elemental attack', 18))

    not_cooling = tag('not my appendage', SCOUT_COOLDOWN)
    conceal = fixed_buff('camoflage', 3000) + appendage(SCOUT_COOLDOWN, 10000)
    three = extra_damage('all', 18, back)
    three += block(back + not_cooling, conceal)
    three += block(periodic(50) + tag('my appendage', SCOUT_CROSS) + not_cooling, conceal)
    tier(changes, 12689, ('背击时，附加18%的伤害\n'
                          '前冲时从敌人正面越过敌人，或背击命中敌人时，进入伪装状态3秒（冷却时间10秒）'), three)


def prepare(changes):
    gale(changes)
    search(changes)
    scout(changes)
    changes.register_appendages('local_set_renovation', {
        SKILL_READY: status_marker(5000),
        SCOUT_DEFENSE: change_status(10000, tuple((name, 1, value) for name, value in defense(-15))),
        SCOUT_COOLDOWN: status_marker(10000),
        GALE_RECOVERY: recovery_payload(15, 150),
        GALE_BELT: cooldown_payload(-10, 3000),
        FIRE_RESISTANCE: change_status(10000, (('fire resistance', 0, -15),)),
    })


def render():
    data = ('#pragma once\n\n'
            '// Author: Server/server/content/equipment-balance/set_renovation_20261118/hero_proof.py\n'
            'namespace hero_proof_data {\n'
            f'inline constexpr unsigned ScoutSupport = {SCOUT_SUPPORT};\n'
            f'inline constexpr unsigned ScoutEarring = {SCOUT_EARRING};\n'
            f'inline constexpr unsigned ScoutDefense = {SCOUT_DEFENSE};\n'
            f'inline constexpr int GaleFirst = {GALE_FIRST};\n'
            f'inline constexpr int ScoutCross = {SCOUT_CROSS};\n'
            '}\n')
    (ROOT / '补丁合集/equipment-conditions/hero_proof_data.h').write_text(data, encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    changes = Changes()
    prepare(changes)
    changes.apply(parser.parse_args().work)
    render()
