"""Fallen Power of Darkness armor, including the Time and Space coat."""
import argparse
from pathlib import Path

from native import (COMMON, SET4, Changes, appendage, attack, block, damage_reduction, enchant,
                    equipment, fixed_buff, periodic, resource_above, restore, set_tier,
                    skill_attack_payload, stat_effect, status_marker, strength, tag, three_attacks)

GHOST, GHOST_CLOAK, WALK_CLOAK, SHOULDER_CLOAK = 964014, 964015, 964016, 964017
# Default stat camouflage and native camouflage APDs from the equipment registry.
CAMOUFLAGE = (44, 59, 470, 757, 3706, 8963, 41241)


def while_camouflaged(stats):
    mark_cloak = ''.join(block(periodic(50) + tag('my appendage', identity), appendage(SHOULDER_CLOAK, 75))
                         for identity in CAMOUFLAGE)
    return mark_cloak + stat_effect(stats, periodic(50) + tag('my appendage', SHOULDER_CLOAK), 75)


def on_camouflage(latch, apply):
    checks = periodic(25) + tag('not my appendage', latch)
    applied = appendage(latch, 0) + apply
    remove = periodic(25) + tag('my appendage', latch) + ''.join(
        tag('not my appendage', identity) for identity in CAMOUFLAGE)
    return ''.join(block(checks + tag('my appendage', identity), applied) for identity in CAMOUFLAGE) + \
        block(remove, tag('remove appendage', latch))


def prepare(changes):
    coat = (stat_effect(three_attacks(17)) +
            block(periodic(1000) + resource_above('hp', '>', 30), restore('hp', -1)))
    coat_copy = '物理、魔法、独立攻击力+17%\nHP高于30%时，每秒消耗1%的HP'
    shoulder = block(attack() + tag('cooltime', 10000), tag('probability', 15) + fixed_buff('camoflage', 5000))
    shoulder += while_camouflaged((('add increase damage', 18),))
    shoe = block(tag('set my state', 1) + tag('my state', 'dash') + tag('cooltime', 8000),
                 fixed_buff('camoflage', 3000))
    shoe += on_camouflage(WALK_CLOAK, tag('equipment duration', 6000) +
                          tag('stat by condition', 'move speed', '+', 200) +
                          tag('stat by condition', 'all attack bonus rate', '%', 14))
    pieces = (
        ('jacket/larmor/100070691.equ', coat_copy, coat),
        ('jacket/larmor/100070751.equ', coat_copy, coat),
        ('pants/larmor/100120683.equ', '力量、智力+16%', tag('dark resistance', -25) + stat_effect(strength(16))),
        ('shoulder/larmor/100170658.equ', ('攻击时，有15%的几率进入伪装状态5秒（冷却时间10秒）\n'
                                         '处于伪装状态时，攻击时额外增加18%的伤害增加量'), shoulder),
        ('belt/larmor/100220658.equ', '', tag('MP MAX rate', '-15.0') + tag('dark attack', 26)),
        ('shoes/larmor/100270655.equ', ('前冲时，进入伪装状态3秒（冷却时间8秒）\n'
                                      '进入伪装状态时，移动速度+20%、最终伤害+14%，持续6秒'), shoe),
    )
    for path, copy, effects in pieces:
        relative = COMMON + path
        changes.put(relative, equipment(changes.read(relative), copy, effects))

    low_hp = periodic(100) + resource_above('hp', '<', 50)
    three = enchant('dark') + stat_effect((('skill attack bonus rate', 15), *damage_reduction(15)), low_hp, 150)
    five = on_camouflage(GHOST_CLOAK, appendage(GHOST, 10000))
    five += block(tag('enemy death', 1) + tag('my appendage', GHOST), restore('hp', 8))
    copy3 = '赋予武器暗属性攻击\nHP低于50%时，技能攻击力+15%，受到的伤害-15%'
    copy5 = ('进入伪装状态时，获得[幽灵缠身]，持续10秒\n'
             '处于[幽灵缠身]状态时，技能攻击力+22%，消灭敌人时恢复8%的HP')
    armor_set = '#PVF_File\n' + set_tier(3, copy3, three) + set_tier(5, copy5, five)
    for identity in (12785, 12795):
        changes.put(SET4 + f'{identity}_set_item.equ', armor_set)
    changes.register_appendages('local_set_renovation', {
        GHOST: skill_attack_payload(22, 10000),
        GHOST_CLOAK: status_marker(0),
        WALK_CLOAK: status_marker(0),
        SHOULDER_CLOAK: status_marker(75),
    })


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    changes = Changes()
    prepare(changes)
    changes.apply(parser.parse_args().work)
