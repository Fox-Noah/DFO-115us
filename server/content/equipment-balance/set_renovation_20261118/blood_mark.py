"""Scarlet Blood Mark armor and its Time and Space coat."""
import argparse
import json
from pathlib import Path

from native import (COMMON, SET4, Changes, ailment, attack, block, defense, equipment, periodic,
                    resource_above, restore, set_tier, skill_attack_condition, stat_effect, tag)

BLEEDING_ENEMIES = -964120
PANTS_ATTACK = 15
SET_BLEED = json.loads((Path(__file__).resolve().parents[1] / "status_effects/rules.json")
                       .read_text(encoding="utf-8"))["scarlet_blood_set_bleed"]


def prepare(changes):
    bleeding = tag('target active status', 'bleeding')
    coat = tag('all activestatus resistance', -150) + skill_attack_condition(0, 16, 'target active status', 'bleeding')
    coat_copy = '攻击出血状态的敌人时，技能攻击力+16%'
    pants = block(attack(), ailment('bleeding', 6000, (60,), 20), 'enemy')
    shoulder = stat_effect((('add increase critical damage', 16),))
    shoulder += block(attack(), ailment('bleeding', 5000, (100,), 10))
    shoes = stat_effect((('attack speed', 200, '+'), ('move speed', 200, '+'),
                         ('all attack bonus rate', 14)), periodic(100) + resource_above('hp', '<', 70), 150)
    pieces = (
        ('jacket/leather/100060751.equ', coat_copy, coat),
        ('jacket/leather/100060816.equ', coat_copy, coat),
        ('pants/leather/100110738.equ', ('攻击时，有20%的几率使敌人进入出血状态6秒\n'
                                       f'攻击出血状态的敌人时，物理、魔法、独立攻击力+{PANTS_ATTACK}%'), pants),
        ('shoulder/leather/100160678.equ', ('暴击时，额外增加16%的伤害增加量\n'
                                          '攻击时，有10%的几率使自身进入出血状态5秒'), shoulder),
        ('belt/leather/100210702.equ', '物理、魔法防御力-15%',
         tag('all elemental attack', 26) + stat_effect(defense(-15))),
        ('shoes/leather/100260718.equ', 'HP低于70%时，攻击速度、移动速度+20%，最终伤害+14%', shoes),
    )
    for path, copy, effects in pieces:
        relative = COMMON + path
        changes.put(relative, equipment(changes.read(relative), copy, effects))

    three = block(attack(), ailment('bleeding', 5000, (SET_BLEED['marker'],)), 'enemy')
    three += block(tag('enemy death', 1) + bleeding, restore('hp', 5))
    five = ''.join(stat_effect((('skill attack bonus rate', 6 * count),),
                              periodic(100) + tag('my appendage', BLEEDING_ENEMIES + count - 1), 100)
                   for count in range(1, 5))
    five += block(attack() + resource_above('hp', '<', 50) + tag('cooltime', 3000), restore('hp', 3))
    copy3 = (f'攻击时，使敌人进入出血状态5秒，出血伤害为攻击力的{SET_BLEED["percent"]:g}%\n'
             '消灭出血状态的敌人时，恢复5%的HP\n'
             '出战的怪兽宠物攻击力+120%，普通技能和终结技能的蓄力时间减少20%')
    copy5 = ('500px范围内每有1名出血状态的敌人，技能攻击力+6%，最多增加24%\n'
             'HP低于50%时，攻击命中敌人恢复3%的HP（冷却时间3秒）\n'
             '出战的怪兽宠物自主攻击伤害+150%，攻击出血状态的敌人时额外造成80%的暗属性伤害')
    armor_set = '#PVF_File\n' + set_tier(3, copy3, three) + set_tier(5, copy5, five)
    for identity in (12774, 12786):
        changes.put(SET4 + f'{identity}_set_item.equ', armor_set)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    changes = Changes()
    prepare(changes)
    parser.add_argument('--work', type=Path, required=True)
    changes.apply(parser.parse_args().work)
