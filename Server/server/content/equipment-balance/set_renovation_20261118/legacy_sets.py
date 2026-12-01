"""Produce the renewed classic, raid and event equipment."""
import argparse
import json
from pathlib import Path

from dragon_series import own, pet_request
from epic_jewelry import SET_PATH, TAKE_HIT, clock
from native import (COMMON, ROOT, Changes, ailment, appendage, attack, block, change_status,
                    damage_reduction, defense, enchant, equipment, extra_damage, fixed_buff, on_dash_hit,
                    periodic, resource_above, set_tier,
                    stat_effect, status_marker, tag, three_attacks, units)
from supplements import append_effects, copy_for, replace_units

CONDITION = {
    'BurnReady': -964609,
    'ShockReady': -964610,
    'AntonWrist': -964611,
    'SilenceAlternate': -964612,
    'WarGodWindow': -964613,
    'GhostShoe': -964614,
    'OlympiaShoe': -964615,
    'GoldBeltFirst': -964621,
}
SHOCK_RECENT, BURN_RECENT = 964612, 964613
GREED_REQUEST, TOMB_RAIN, TOMB_STONE = 964614, 964615, 964616
BREAK_GOLD = 964623
OLYMPIA = range(31371, 31376)
GOLD = range(40020, 40025)


def gated(name, condition=None):
    return (periodic(100) if condition is None else condition) + own(CONDITION[name])


def stats(name, *rows):
    return stat_effect(rows, gated(name), 150)


def skill(name, amount):
    return stats(name, ('skill attack bonus rate', amount))


def elemental_resistance(amount):
    return tuple((f'{name} resistance', amount, '+') for name in ('fire', 'water', 'dark', 'light'))


def element_strength(amount):
    return tuple((f'{name} attack', amount, '+') for name in ('fire', 'water', 'dark', 'light'))


def final(name, amount):
    return stats(name, ('all attack bonus rate', amount))


def cast():
    return tag('event use skill', 'common', -1) + '[/event use skill]\n'


def proc_status(kind, duration, rate, conditions=None, chance=100):
    parameters = (rate, 0, 1, 0) if kind == 'burn' else (rate,)
    return block(attack() if conditions is None else conditions, ailment(kind, duration, parameters, chance), 'enemy')


def put_set(changes, identity, *tiers):
    changes.put(SET_PATH + f'set_item_{identity}.equ', '#PVF_File\n' + ''.join(set_tier(*tier) for tier in tiers))


def tier_body(changes, identity, count):
    prefix = f'[piece set ability]\n\t{count}\n'
    original = changes.read(SET_PATH + f'set_item_{identity}.equ')
    unit = next(body for name, body, _, _ in units(original)
                if name == 'piece set ability' and body.startswith(prefix))
    return unit[len(prefix):].split('[/piece set ability]', 1)[0]


def revise_tier(changes, identity, count, copy, effects, allowed):
    native = ''.join(value for field, value, _, _ in units(tier_body(changes, identity, count))
                     if field in allowed)
    put_set(changes, identity, (count, copy, native + effects))


def ghost(changes, members):
    for path, _ in members[11293]:
        slot = path.split('/')[3]
        source = changes.read(path)
        if slot == 'jacket':
            copy = '暗属性强化 +24。\n已学会[死亡墓碑]时，该技能等级 +1。'
            if '\t44\t1\n' not in source:
                source = replace_units(source, lambda field, value: value.replace(
                    '[/skill levelup]', '\t44\t1\n[/skill levelup]') if field == 'skill levelup' else value)
            effects = tag('dark attack', 24)
        elif slot == 'pants':
            copy = '受到攻击后，所受伤害 -15%、暗属性抗性 +20，持续5秒。（冷却时间10秒）'
            effects = stat_effect((*damage_reduction(15), ('dark resistance', 20, '+')), TAKE_HIT + clock(10000), 5000)
        elif slot == 'belt':
            copy = '暗属性攻击命中敌人时，技能攻击力 +14%，持续6秒。'
            effects = stat_effect((('skill attack bonus rate', 14),), attack() + tag('element', 'dark'), 6000)
        else:
            copy = '前冲结束后的5秒内，攻击附加8%暗属性伤害。'
            effects = extra_damage('dark', 8, gated('GhostShoe', attack()))
        changes.put(path, append_effects(copy_for(source, copy), effects))
    revise_tier(changes, 11293, 4, '受到攻击时有2%的几率在攻击者位置落下[死亡墓碑]。'
        '\n暗属性攻击命中敌人时有10%的几率在目标位置落下[死亡墓碑]。'
        '\n每块墓碑造成武器魔法攻击力150%的暗属性伤害，同一敌人每次最多被命中4次。'
        '\n[死亡墓碑]持续时间 +0.5秒。（两种触发共用20秒冷却时间）', '', {'skill data up'})
    folder = 'passiveobject/equipmentpassiveobject/equip_ancient_weapon/swordman/'
    rain, stone = folder + 'renovation_tomb_rain.obj', folder + 'renovation_tomb_stone.obj'
    for name, path in (('tombstone_rain_item.obj', rain), ('tombstone_item.obj', stone)):
        source = changes.read(folder + name).replace('Action/Tombstonerain_item.act', 'Action/renovation_tomb_rain.act')
        changes.put(path, source.replace('AttackInfo/TombStone_item.atk', 'AttackInfo/renovation_tomb.atk'))
    action = changes.read(folder + 'action/tombstonerain_item.act')
    action = action.replace('../Animation/TombStonerain.ani', '../Animation/renovation_tomb_rain.ani')
    action = action.replace('\t48634\n', f'\t{TOMB_STONE}\n').replace('[TRIGGER]\n', '[TRIGGER]\n[LIMIT]\n\t1\n')
    changes.put(folder + 'action/renovation_tomb_rain.act', action)
    timing = changes.read(folder + 'animation/tombstonerain.ani')
    changes.put(folder + 'animation/renovation_tomb_rain.ani', timing.replace('\t250\n', '\t375\n'))
    hit = changes.read(folder + 'attackinfo/tombstone_item.atk').replace('[damage bouns]\n\t500', '[damage bonus new]\n\t150')
    changes.put(folder + 'attackinfo/renovation_tomb.atk', hit.replace('[water element]', '[dark element]'))
    listing = 'list/passiveobject.lst'
    source = changes.read(listing)
    for identity, obj in ((TOMB_RAIN, rain), (TOMB_STONE, stone)):
        if f'\n\t{identity}\n' not in source:
            source = source.rstrip() + f'\n\t{identity}\n\t{obj}\n'
    changes.put(listing, source)


def raid(changes):
    sky85 = periodic(100) + resource_above('hp', '>', 85)
    fire = attack() + tag('element', 'fire') + own(CONDITION['BurnReady'])
    armor = block(TAKE_HIT + clock(10000), fixed_buff('superarmor', 5000))
    rows = (
        ('amulet/100300210.equ', '火属性攻击命中时，使敌人进入灼伤状态5秒，灼伤伤害为攻击力的3%。（同一目标冷却时间6秒）'
         '\n攻击处于灼伤状态的敌人时，技能攻击力 +14%。', proc_status('burn', 5000, 3, fire) +
         block(fire, appendage(BURN_RECENT, 6000), 'enemy')),
        ('amulet/100300211.equ', 'HP高于85%时，物理、魔法、独立攻击力 +14%，所受伤害 -8%。',
         stat_effect(three_attacks(14), sky85, 150)),
        ('wrist/100312093.equ', '施放消耗无色小晶块的技能后，最终伤害 +15%，持续8秒。', final('AntonWrist', 15)),
        ('wrist/100312094.equ', '受到攻击后，获得霸体且物理、魔法、独立攻击力 +15%，持续5秒。（冷却时间10秒）',
         armor + stat_effect(three_attacks(15), TAKE_HIT + clock(10000), 5000)),
        ('ring/100321948.equ', '攻击精英、稀有或领主敌人时，附加15%伤害。', ''),
        ('ring/100321949.equ', '所受物理、魔法伤害 -10%。\nHP不低于90%时，攻击附加12%伤害。',
         extra_damage('all', 12, attack() + resource_above('hp', '>=', 90))),
        ('support/100344513.equ', '施放技能后，赋予武器光属性攻击6秒。\n光属性攻击命中时，本次攻击的最终伤害 +14%。', ''),
        ('magicstone/100352817.equ', '施放消耗无色小晶块的技能后，赋予武器暗属性攻击8秒。'
         '\n攻击时，附加8%暗属性伤害。\n施放技能时，后触发的属性覆盖先触发的属性。同次施放消耗无色时优先赋予暗属性。',
         extra_damage('dark', 8)),
        ('earring/100390005.equ', '光属性和暗属性攻击交替命中时，技能攻击力 +15%，持续8秒。（冷却时间5秒）',
         skill('SilenceAlternate', 15)),
    )
    for relative, copy, effects in rows:
        path = COMMON + relative
        changes.put(path, equipment(changes.read(path), copy, effects))
    put_set(changes, 12386, (3, '单次命中将造成超过自身最大HP 30%的HP损失时，免除该次伤害。（冷却时间45秒）', ''))
    put_set(changes, 12604, (3, '施放技能时，额外消耗2个无色小晶块。'
        '\n寂静爆发持续60秒，期间技能攻击力 +18%、最大HP +2,500。（冷却时间60秒）',
        block(cast() + clock(60000), tag('consume item', 3037, 2) + tag('probability', 100) +
              tag('equipment duration', 60000) + tag('stat', 'hp max', '+', 2500) +
              tag('stat', 'skill attack bonus rate', '%', 18))))


def event_armor(changes, members):
    shock = attack() + own(CONDITION['ShockReady'])
    olympia = {
        'pants': ('攻击时，使敌人进入感电状态6秒，感电伤害为攻击力的3%。（同一目标冷却时间6秒）'
                  '\n攻击处于感电状态的敌人时，技能攻击力 +14%。',
                  proc_status('lightning', 6000, 3, shock) + block(shock, appendage(SHOCK_RECENT, 6000), 'enemy')),
        'belt': ('所有属性强化 +24。\n攻击感电状态的敌人时，恢复最大MP的3%。（冷却时间5秒）', stat_effect(element_strength(24))),
        'shoes': ('前冲结束后的6秒内，攻击附加8%光属性伤害。',
                  extra_damage('light', 8, gated('OlympiaShoe', attack()))),
    }
    gold = {
        'jacket': ('最大HP +15%。\nHP不低于70%时，技能攻击力 +18%。',
                   stat_effect((('hp max', 15),)) + stat_effect((('skill attack bonus rate', 18),),
                   periodic(100) + resource_above('hp', '>=', 70), 150)),
        'pants': ('光属性攻击命中时，使敌人的物理、魔法防御力 -15%，持续8秒。',
                  block(attack() + tag('element', 'light'), appendage(BREAK_GOLD, 8000), 'enemy')),
        'shoulder': ('受到攻击后，所受伤害 -15%、物理、魔法、独立攻击力 +15%，持续6秒。（冷却时间10秒）',
                     stat_effect((*damage_reduction(15), *three_attacks(15)), TAKE_HIT + clock(10000), 6000)),
        'belt': ('最大MP +10%。\n体力和精神中较高的一项每有500点，光属性强化 +5，最多 +30。',
                 stat_effect((('mp max', 10),)) + ''.join(
                     stat_effect((('light attack', index * 5, '+'),),
                                 periodic(100) + own(CONDITION['GoldBeltFirst'] - index + 1), 150)
                     for index in range(1, 7))),
        'shoes': ('前冲攻击命中时，获得3秒霸体，最终伤害 +15%，持续6秒。（冷却时间8秒）',
                  block(on_dash_hit() + clock(8000), fixed_buff('superarmor', 3000)) +
                  stat_effect((('all attack bonus rate', 15),), on_dash_hit() + clock(8000), 6000)),
    }
    for group, pieces in ((OLYMPIA, olympia), (GOLD, gold)):
        for set_id in group:
            for path, _ in members[set_id]:
                slot = path.split('/')[3]
                if slot in pieces:
                    copy, effects = pieces[slot]
                    changes.put(path, equipment(changes.read(path), copy, effects))
    for identity in OLYMPIA:
        revise_tier(changes, identity, 3,
                    '赋予武器光属性攻击。\n攻击感电状态的敌人时，附加16%光属性伤害。'
                    '\n连续命中同一感电敌人8次后，技能攻击力 +16%，持续6秒。（冷却时间10秒）', enchant('light'),
                    {'physical attack', 'magical attack', 'stuck', 'stuck resistance'})
    for identity in GOLD:
        put_set(changes, identity, (3, '最大HP、MP各 +1,200，所有属性抗性 +20，赋予武器光属性攻击。'
            '\nHP不低于70%时，光属性攻击命中后获得龙威8秒，技能攻击力 +18%、攻击附加10%光属性伤害。（冷却时间12秒）',
            tag('HP MAX', 1200) + tag('MP MAX', 1200) +
            stat_effect(elemental_resistance(20)) + enchant('light')))


def old_jewelry(changes, members):
    speed = tuple((name + ' speed', 100, '+') for name in ('attack', 'move', 'cast'))
    put_set(changes, 11167, (3, '连击数首次达到50时，攻击速度、移动速度、施放速度 +10%，'
        '攻击附加12%伤害，持续20秒。（冷却时间20秒）',
        stats('WarGodWindow', *speed) + extra_damage('all', 12, gated('WarGodWindow', attack()))))
    poison = proc_status('poison', 6000, 3, attack() + clock(5000), 10)
    revise_tier(changes, 11625, 3, '赋予武器暗属性攻击。\n攻击时有10%的几率使敌人进入中毒状态6秒，'
        '中毒伤害为攻击力的3%。（冷却时间5秒）\n暗属性攻击命中中毒敌人时，附加8%暗属性伤害。', enchant('dark') + poison,
        {'physical attack', 'add physical attack', 'magical attack', 'add magical attack',
         'attack speed', 'move speed', 'cast speed', 'equipment physical defense', 'dark attack'})
    for identity, resist, seconds, heal, mana in ((11175, 12, 8, 4, 3), (11176, 15, 10, 5, 4)):
        revise_tier(changes, identity, 3, f'每施放3次技能，下一次命中使目标所有属性抗性 -{resist}，持续{seconds}秒。'
                    f'\n消灭该状态下的敌人时，恢复最大HP的{heal}%和最大MP的{mana}%。', '', {'HP regen speed', 'MP regen speed'})
    greed = '出战的怪兽宠物攻击力 +90%。\n主人攻击命中时，有25%的几率使出战的怪兽宠物施放可用的普通技能。（冷却时间5秒）'
    put_set(changes, 40000, (3, greed, pet_request(GREED_REQUEST, attack(), 25)))
    put_set(changes, 40001, (3, '消灭普通敌人时，恢复最大HP的3%和最大MP的4%。'
        '\n消灭稀有、精英或领主敌人时，恢复最大HP的6%和最大MP的8%。（共用3秒冷却时间）', ''))
    config = ROOT / 'Server/server/content/monster-companions/renovation.json'
    gear = json.loads(config.read_text(encoding='utf-8'))
    ids = sorted(identity for _, identity in members[40000])
    gear['sets'] = [row for row in gear['sets'] if sorted(row['ids']) != ids]
    gear['sets'].append(dict(ids=ids, tiers=[dict(pieces=3, attack=90, request=dict(id=GREED_REQUEST, cooldown=5000))]))
    return config, gear


def data_header(members):
    families = {
        'Ghost': (11293,), 'Anton': (12386,), 'Silence': (12604,),
        'Olympia': OLYMPIA, 'Gold': GOLD,
        'WarGod': (11167,), 'BlackSteel': (11625,), 'Scream': (11175,),
        'ScreamUpgrade': (11176,), 'Treasure': (40001,),
    }
    rows = ['#pragma once\nnamespace legacy_data {\n']
    rows.extend(f'inline constexpr int {name} = {identity};\n' for name, identity in CONDITION.items())
    rows.append(f'inline constexpr int LastSelector = {CONDITION["GoldBeltFirst"] - 5};\n')
    for name in ('SHOCK_RECENT', 'BURN_RECENT', 'TOMB_RAIN', 'TOMB_STONE'):
        rows.append(f'inline constexpr int {name} = {globals()[name]};\n')
    for family, sets in families.items():
        ids = sorted({identity for set_id in sets for _, identity in members[set_id]})
        rows.append(f'inline constexpr unsigned {family}[]{{\n')
        rows.extend('    ' + ', '.join(map(str, ids[index:index + 8])) + ',\n' for index in range(0, len(ids), 8))
        rows.append('};\n')
    path = ROOT / '补丁合集/equipment-conditions/legacy_sets_data.h'
    path.write_text(''.join(rows) + '}\n', encoding='utf-8')


def render(work):
    changes = Changes()
    members = {int(key): rows for key, rows in json.loads(Path(__file__).with_name('legacy-members.json').read_text(encoding='utf-8')).items()}
    ghost(changes, members)
    raid(changes)
    event_armor(changes, members)
    config, gear = old_jewelry(changes, members)
    changes.register_appendages('renovation_20261118', {
        SHOCK_RECENT: status_marker(6000), BURN_RECENT: status_marker(6000),
        BREAK_GOLD: change_status(8000, tuple((name, 1, value) for name, value in defense(-15))),
    })
    data_header(members)
    changes.apply(work)
    config.write_text(json.dumps(gear, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    render(parser.parse_args().work)
