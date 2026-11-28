"""Epic Tyrant. The legendary Tyrant's items and appendages remain separate."""
import argparse
import importlib.util
from pathlib import Path

from dragon_pieces import MEMBERS, SLOTS, piece_path, replace_array
from dragon_series import SET_PATH, absent, own, skill_used
from native import (ROOT, Changes, ailment, appendage, attack, block, change_status, damage_reduction, equipment,
                    extra_damage, fixed_buff, on_dash_hit, periodic, resource_above, restore,
                    set_tier, stat_effect, status_marker, tag, three_attacks)

STACK, TIMER, SET_TWO, SET_FOUR, SET_SIX = range(964240, 964245)
SHIELD, DASH_SPEED, RING_CRIT, RING_LATCH, NORMAL_SLOW = range(964245, 964250)
HIT = tag('hit', 1)
DASH = tag('set my state', 1) + tag('my state', 'dash')


def skill_event_author():
    path = Path(__file__).resolve().parents[1] / 'tyrant_sun/equipment.py'
    spec = importlib.util.spec_from_file_location('tyrant_skill_events', path)
    source = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(source)
    return source


def counter_payload(maximum):
    return ('#PVF_File\n' + tag('type', 'check count') + tag('duration', 0) + tag('buff', 0)
            + tag('max overlap', 1) + tag('create limit count', 1) + tag('renewal appendage', 1)
            + tag('int data', f'0\t{maximum}') + '[/int data]\n')


def count(comparison, value):
    return tag('check count appendage', STACK, comparison, value)


def adjust(value):
    return tag('add check count', STACK, '+', value)


def grant(trigger, amount, chance=100, extra=''):
    return block(trigger, tag('probability', chance) + adjust(amount) + appendage(TIMER, 10000) + extra)


def upkeep():
    effects = block(periodic(100) + absent(STACK), appendage(STACK, 0))
    for step in (16, 8, 4, 2, 1):
        effects += block(periodic(100) + absent(TIMER) + count('>=', step), adjust(-step))
    limits = (
        (10, absent(SET_TWO)),
        (12, own(SET_TWO) + absent(SET_FOUR)),
        (15, own(SET_FOUR) + absent(SET_SIX)),
    )
    for maximum, gate in limits:
        for step in (8, 4, 2, 1):
            effects += block(periodic(100) + gate + count('>=', maximum + step), adjust(-step))
    return effects


def shield_payload(changes, amount, duration):
    path = 'appendage/equipment/100lv_epic/equip_mix/dimension/100lv_epic_destroyer_dimension_barrier1.apd'
    source = changes.read(path)
    return (source.replace('\n\t20000\n', f'\n\t{duration}\n')
                  .replace('[int data]\n\t15\n', f'[int data]\n\t{amount}\n')
                  .replace('../../../../animation/', '../../animation/'))


def prepare_set(changes):
    authored = skill_event_author()
    awake, cube = authored.awakening(), authored.cube_skill()
    normal = attack() + tag('my attack state', 'attack')
    shoe = on_dash_hit()
    coat = stat_effect((('skill attack bonus rate', 22),)) + grant(attack(), 1, 20)
    coat += block(attack() + tag('cooltime', 20000), appendage(SHIELD, 5000))
    pants = stat_effect((('add increase damage', 22),))
    pants += grant(DASH + tag('cooltime', 500), 2, extra=appendage(DASH_SPEED, 5000))
    shoulder = stat_effect((('add increase critical damage', 22),)) + grant(HIT, 3)
    shoulder += block(HIT + tag('cooltime', 5000), ailment('hold', 2000, ()), 'all enemy', 300)
    belt = stat_effect(three_attacks(23)) + grant(awake, 5)
    belt += block(periodic(1000) + resource_above('hp', '<', 50), restore('hp', 1.5))
    wrist = block(periodic(100), tag('equipment duration', 0) + tag('unique increase damage', 0, '%', 23))
    wrist += grant(normal, 1, 20) + block(normal, appendage(NORMAL_SLOW, 3000), 'enemy')
    ring = stat_effect((('all attack bonus rate', 22),))
    for direction in ('counter', 'back attack'):
        ring += grant(attack() + tag('attack condition', f'`{direction}`') + absent(RING_LATCH), 3,
                      extra=appendage(RING_CRIT, 5000) + appendage(RING_LATCH, 100))
    after = tag('after attack', 1)
    support = stat_effect(three_attacks(23)) + grant(after + tag('combo', 2000000020), 2)
    support += block(after + tag('combo', 2000000100) + tag('cooltime', 15000), fixed_buff('superarmor', 5000))
    stone = stat_effect((('skill attack bonus rate', 22), ('equipment physical defense', 25),
                         ('equipment magical defense', 25))) + grant(cube, 2)
    pieces = (
        ('技能攻击力+22%\n攻击命中时，有20%的几率获得1层太阳之力\n攻击命中时，获得相当于最大HP 12%的保护罩，持续5秒（冷却时间20秒）', coat),
        ('攻击时，额外增加22%的伤害增加量\n前冲时获得2层太阳之力（冷却时间0.5秒），攻击速度和移动速度+10%、施放速度+15%，持续5秒', pants),
        ('暴击时，额外增加22%的伤害增加量\n受到攻击时获得3层太阳之力，并使300px内的敌人进入束缚状态2秒（束缚冷却时间5秒）', shoulder),
        ('物理、魔法、独立攻击力+23%\n施放觉醒技能时，获得5层太阳之力\nHP低于50%时，每秒恢复1.5%的最大HP', belt),
        ('攻击时，附加15%的伤害\n前冲攻击的攻击力+350%，命中时获得2层太阳之力',
         extra_damage('all', 15) + grant(shoe, 2)),
        ('技能攻击力+20%\n施放技能时，有8%的几率获得1层太阳之力',
         stat_effect((('skill attack bonus rate', 20),)) + grant(skill_used(), 1, 8)),
        ('攻击时，伤害增加23%\n普通攻击命中时，有20%的几率获得1层太阳之力，并使敌人的移动速度-20%，持续3秒', wrist),
        ('最终伤害+22%\n破招攻击或背击命中时，获得3层太阳之力，物理、魔法暴击率+10%，持续5秒', ring),
        ('物理、魔法、独立攻击力+23%\n连击数每达到20的倍数，获得2层太阳之力\n连击数达到100时，获得5秒霸体（冷却时间15秒）', support),
        ('技能攻击力+22%，物理、魔法防御力+25%\n施放消耗无色小晶块的技能时，获得2层太阳之力', stone),
        ('攻击时，附加13%的火属性伤害', extra_damage('fire', 13)),
    )
    common = '获得的太阳之力持续10秒，可刷新持续时间。初始上限10层，每层使最终伤害+1.2%'
    maintenance = upkeep()
    members, excluded = [], []
    for slot, (copy, effects) in zip(SLOTS, pieces):
        root, ids = MEMBERS['16063'][slot]
        for index, identity in enumerate(ids):
            path = piece_path(slot, index, identity)
            changes.put(path, equipment(changes.read(path), f'{copy}\n{common}',
                                        maintenance + effects if identity == root else '', remove_buff=True))
        members.extend(ids)
        if len(ids) > 1:
            excluded.extend(ids[:-1])

    two, four, six = (block(periodic(100), appendage(marker, 150)) for marker in (SET_TWO, SET_FOUR, SET_SIX))
    for number in range(1, 21):
        condition = periodic(100) + own(TIMER) + count('=', number)
        two += stat_effect((('hp max', 5 * number), ('mp max', 5 * number)), condition, 100)
        four += stat_effect(damage_reduction(2 * number), condition, 100)
    four += block(periodic(100) + own(TIMER) + count('>=', 10), fixed_buff('superarmor', 150))
    six += extra_damage('fire', 28, attack() + own(TIMER) + count('=', 20))
    spec = (
        (2, '太阳之力上限增加至12层。每层使最大HP、MP各增加5%，出战的怪兽宠物攻击力+8%', two),
        (4, '太阳之力上限增加至15层。每层使所受伤害-2%，达到10层时进入霸体状态', four),
        (6, '太阳之力上限增加至20层。达到20层时，攻击额外附加28%的火属性伤害\n'
            '出战的怪兽宠物所受伤害-45%，自主攻击伤害+210%', six),
    )
    body = '#PVF_File\n' + ''.join(set_tier(*tier) for tier in spec)
    changes.put(SET_PATH + '16063_set_item.equ', body)
    changes.put(SET_PATH + 'partset5_kdnf/16063_set_item_kdnf.equ', body)
    changes.register_appendages('local_set_renovation', {
        STACK: counter_payload(20), TIMER: status_marker(10000),
        SET_TWO: status_marker(150), SET_FOUR: status_marker(150), SET_SIX: status_marker(150),
        SHIELD: shield_payload(changes, 12, 5000),
        DASH_SPEED: change_status(5000, (('attack speed', 0, 100), ('move speed', 0, 100), ('cast speed', 0, 150))),
        RING_CRIT: change_status(5000, (('physical critical hit rate', 0, 10), ('magical critical hit rate', 0, 10))),
        RING_LATCH: status_marker(100),
        NORMAL_SLOW: change_status(3000, (('move speed', 1, -20),)),
    })
    pet = {'set': 16063, 'ids': members, 'tiers': [
        {'pieces': 2, 'attack_per_stack': 8, 'counter': STACK, 'timer': TIMER},
        {'pieces': 6, 'auto': 210, 'reduction': 45},
    ]}
    return pet, excluded


def render():
    path = ROOT / '补丁合集/equipment-conditions/epic_tyrant_data.h'
    path.write_text('#pragma once\n\nnamespace epic_tyrant_data {\n' +
                    ''.join(f'inline constexpr int {name} = {value};\n' for name, value in (
                        ('Stack', STACK), ('Timer', TIMER), ('Two', SET_TWO), ('Four', SET_FOUR), ('Six', SET_SIX))) +
                    '}\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    changes = Changes()
    pet, excluded = prepare_set(changes)
    changes.apply(parser.parse_args().work)
    owner = ROOT / 'Server/server/content'
    replace_array(owner / 'monster-companions/renovation.json', 'sets', [pet], 'set')
    replace_array(owner / 'world-loot/material-drop-exclusions.json', 'groups', [
        {'key': 'epic-tyrant-plate', 'set_ids': [16063],
         'reason': '史诗暴君普通随机掉落保留板甲。', 'ids': excluded},
    ], 'key')
    render()
