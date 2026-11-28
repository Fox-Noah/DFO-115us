"""Scarlet Defender's Vow and its personal shield and super-armor effects."""
import argparse
import re
from pathlib import Path

from dragon_pieces import personal_abilities, piece_path, replace_array
from dragon_series import absent, own
from epic_tyrant import shield_payload, skill_event_author
from native import (ROOT, SET4, Changes, appendage, attack, block, damage_reduction,
                    equipment, extra_damage, fixed_buff, periodic, remaining_cooldown,
                    set_tier, stat_effect, status_marker, tag, three_attacks)

COAT_SHIELD, BOOK_SHIELD, AWAKENING_FIRST, SHOULDER_ACTIVE, SHOULDER_COOLDOWN, AWAKENED = (
    964280, 964281, 964282, 964285, 964286, 964287
)
ARMOR, SHIELD, GUARD_WINDOW = -964175, -964174, -964173
DEFENSE_FIRST = -964172
HIT = tag('hit', 1)
PARTS = {
    'jacket': (100070982, (100051183, 100061058, 100070982, 100081008, 100090798)),
    'pants': (100120958, (100101068, 100111028, 100120958, 100130972, 100140777)),
    'shoulder': (100170904, (100151009, 100160939, 100170904, 100180911, 100190720)),
    'belt': (100220903, (100200981, 100210962, 100220903, 100230912, 100240724)),
    'shoes': (100270921, (100251020, 100261000, 100270921, 100280925, 100290760)),
    'support': (100345744, (100345744,)),
    'magicstone': (100353884, (100353884,)),
    'earring': (100390796, (100390796,)),
}


def awakening_payload(level):
    return ('#PVF_File\n' + tag('type', 'skill attack bonus rate') + tag('duration', 250) + tag('buff', 0)
            + tag('max overlap', 1) + tag('create limit count', 1) + tag('renewal appendage', 1)
            + tag('string data', 'all', f'`{level}`', f'`{level}`') + '[/string data]\n'
            + tag('int data', 25) + '[/int data]\n')


def prior_copy(source):
    match = re.search(r'\[basic explain\]\n[ \t]*`([^`]+)`', source)
    if not match:
        return ''
    return match[1].replace('%%', '%').replace(r'\n', '\n').replace('生命值', 'HP').replace('魔法值', 'MP')


def prepare(changes):
    awakening = skill_event_author().awakening()
    armored = periodic(100) + own(ARMOR)
    shielded = periodic(100) + own(SHIELD)
    coat = block(HIT + tag('cooltime', 20000), appendage(COAT_SHIELD, 5000))
    coat += stat_effect((('all attack bonus rate', 24),), shielded, 150)
    pants = ''.join(stat_effect(three_attacks(step), periodic(100) + own(DEFENSE_FIRST + step - 1), 100)
                    for step in range(1, 25))
    entry = periodic(50) + own(ARMOR) + absent(SHOULDER_ACTIVE)
    shoulder = block(entry + absent(SHOULDER_COOLDOWN), tag('equipment duration', 8000)
                     + appendage(SHOULDER_COOLDOWN, 10000)
                     + tag('stat by condition', 'add increase damage', '%', 23))
    shoulder += block(entry, appendage(SHOULDER_ACTIVE, 0))
    shoulder += block(periodic(50) + absent(ARMOR) + own(SHOULDER_ACTIVE), tag('remove appendage', SHOULDER_ACTIVE))
    belt = stat_effect(three_attacks(22), HIT + own(ARMOR) + tag('cooltime', 10000), 6000)
    shoes = block(tag('set my state', 1) + tag('my state', 'dash') + tag('cooltime', 8000),
                  fixed_buff('superarmor', 3000))
    shoes += stat_effect((('skill attack bonus rate', 22),), armored, 150)
    book = block(awakening + tag('cooltime', 25000), appendage(BOOK_SHIELD, 6000) +
                 remaining_cooldown('longest cool time skill', -100, limit=20000))
    stone = extra_damage('all', 22, attack() + own(GUARD_WINDOW))
    earring = stat_effect((('all attack bonus rate', 24),), awakening + tag('cooltime', 15000), 8000)
    values = (
        ('被攻击时，获得相当于最大HP 12%的保护罩，持续5秒（冷却时间20秒）\n持有保护罩时，最终伤害+24%', coat),
        ('物理、魔法防御力中较低的一项每有1,000点，物理、魔法、独立攻击力+1%，最多增加24%', pants),
        ('进入霸体状态后的8秒内，攻击时额外增加23%的伤害增加量（冷却时间10秒）', shoulder),
        ('处于霸体状态时被攻击，所受伤害-15%，随后6秒内物理、魔法、独立攻击力+22%（后者冷却时间10秒）', belt),
        ('前冲时，获得3秒霸体（冷却时间8秒）\n处于霸体状态时，技能攻击力+22%', shoes),
        ('施放觉醒技能时，获得相当于最大HP 15%的保护罩，持续6秒，'
         '并立即冷却剩余冷却时间最长且不超过20秒的一项非觉醒技能（冷却时间25秒）', book),
        ('处于霸体状态或持有保护罩时，攻击附加22%的伤害', stone),
        ('施放觉醒技能后，最终伤害+24%，持续8秒（冷却时间15秒）', earring),
    )
    excluded = []
    for (slot, (root, ids)), (label, effects) in zip(PARTS.items(), values):
        if len(ids) > 1:
            excluded.extend(ids[:-1])
        root_source = changes.read(piece_path(slot, ids.index(root), root))
        inherited = prior_copy(root_source)
        if label in inherited:
            inherited = inherited[:inherited.index(label)].rstrip()
        text = '\n'.join(filter(None, (inherited, label)))
        for index, identity in enumerate(ids):
            path = piece_path(slot, index, identity)
            source = changes.read(path)
            old = personal_abilities(source)
            if effects in old:
                old = old.replace(effects, '')
            changes.put(path, equipment(source, text, old + effects if identity == root else old, remove_buff=True))

    two = tag('skill cooltime recovery', 25)
    two += stat_effect((('equipment physical defense', 20), ('equipment magical defense', 20)), armored, 150)
    four = ''.join(block(periodic(100), appendage(AWAKENING_FIRST + index, 250)) for index in range(3))
    four += stat_effect((('skill attack bonus rate', 18),), armored, 150)
    six = block(awakening + tag('cooltime', 35000), appendage(AWAKENED, 30000))
    six += extra_damage('all', 25, attack() + own(AWAKENED))
    six += stat_effect(damage_reduction(20), periodic(100) + own(AWAKENED), 150)
    tiers = (
        (2, '技能冷却时间恢复速度+25%（觉醒技能除外）\n处于霸体状态时，物理、魔法防御力+20%', two),
        (4, '一觉、二觉、三觉技能攻击力+25%\n处于霸体状态时，技能攻击力+18%', four),
        (6, '施放觉醒技能后的30秒内，攻击附加25%的伤害，所受伤害-20%（冷却时间35秒）', six),
    )
    changes.put(SET4 + '16071_set_item.equ', '#PVF_File\n' + ''.join(set_tier(*tier) for tier in tiers))
    payloads = {
        COAT_SHIELD: shield_payload(changes, 12, 5000),
        BOOK_SHIELD: shield_payload(changes, 15, 6000),
        SHOULDER_ACTIVE: status_marker(0),
        SHOULDER_COOLDOWN: status_marker(10000),
        AWAKENED: status_marker(30000),
    }
    for index, level in enumerate((50, 85, 100)):
        payloads[AWAKENING_FIRST + index] = awakening_payload(level)
    changes.register_appendages('local_set_renovation', payloads)
    return excluded


def render():
    data = ROOT / '补丁合集/equipment-conditions/vow_data.h'
    belts = ', '.join(map(str, PARTS['belt'][1]))
    lines = ['#pragma once', '#include <array>', '', 'namespace vow_data {',
             f'inline constexpr int Armor = {ARMOR}, Shield = {SHIELD}, GuardWindow = {GUARD_WINDOW};',
             f'inline constexpr int DefenseFirst = {DEFENSE_FIRST};',
             f'inline constexpr std::array<unsigned, 5> Belts{{{belts}}};', '}', '']
    data.write_text('\n'.join(lines), encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    changes = Changes()
    excluded = prepare(changes)
    changes.apply(parser.parse_args().work)
    path = ROOT / 'Server/server/content/world-loot/material-drop-exclusions.json'
    replace_array(path, 'groups', [{'key': 'scarlet-vow-plate', 'set_ids': [16071], 'ids': excluded,
                                    'reason': '赤诚卫士普通随机掉落保留板甲。'}], 'key')
    render()
