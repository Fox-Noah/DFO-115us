"""110-level playstyle set tiers and the poison armor command."""
import argparse
import json
import re
from pathlib import Path

from dragon_pieces import replace_array
from dragon_series import absent, command, own, skill_used
from epic_tyrant import skill_event_author
from hero_proof import recovery_payload
from native import (ROOT, SET4, Changes, ailment, appendage, attack, block, change_status,
                    damage_reduction, description, extra_damage, on_dash_end, periodic, resource_above,
                    restore, set_tier, stat_effect, status_marker, tag, units)

SLEEP_CALC = 3105
DONT_SLEEP, DREAM = 2402, 2403
SLEEP_RESIST, MP_CALC, DASH_GRACE, SHOCK_RECOVERY, LOW_HP_RECOVERY, DREAM_RECOVERY = range(964300, 964306)
BLEED_FOUR, SHOCK_SIX, BURN_FOUR, PET_POISON, SHIELD_CAPACITY, SHIELD_MAX = range(964306, 964312)
SHIELD_SIX, SHIELD_SPEED, BURN_SETTLE = range(964312, 964315)
POISON_COUNT = -964145
DREAM_ACTIVE, SAFE_HIT, SHIELD_RECOVER = -964141, -964140, -964139
SHIELDED = -964174
DOT_MARKER = 4.0625
MEMBERS = json.loads(Path(__file__).with_name('flow-members.json').read_text(encoding='utf-8'))


def level_damage(amount):
    return stat_effect((('skill attack bonus rate', amount),))


def status_damage(kind, amount):
    return tag('active status damage', kind, amount) + '[/active status damage]\n'


def scale_status(kind):
    fields = (DOT_MARKER, 0, 1, 0) if kind == 'burn' else (DOT_MARKER,)
    return block(attack(), ailment(kind, 10000, fields), 'enemy')


def keep(identity):
    return block(periodic(100) + absent(identity), appendage(identity, 0))


def compare_equipment(identity, stat, comparison, value):
    return tag('compare sum of stat by appendage', comparison, f'{value}\t{identity}', stat)


def savior(authored):
    engine = authored.Engine()
    skills = engine.members(1, 45)
    indexed = tag('skill index attack data rate')
    indexed += ''.join(f'\t{skill["token"]}\n\t{skill["id"]}\t12\n' for skill in skills)
    indexed += '[/skill index attack data rate]\n'
    size = tag('skill data up')
    for skill in skills:
        size += ''.join(f'\t{value}\n' for value in (
            f'[{skill["token"]}]', skill['id'], '[all]', '[skill scale data]', 0, '%', 10))
    size += '[/skill data up]\n'
    four = tag('skill cooltime reduce', -12)
    four += stat_effect((('move speed', 150, '+'),), authored.awakening(), 10000)
    six = level_damage(18) + block(on_dash_end(), appendage(DASH_GRACE, 5000))
    six += block(tag('hit', 0), appendage(DASH_GRACE, 5000))
    six += extra_damage('all', 15, attack() + own(SAFE_HIT))
    return (
        ('消耗1～2SP的非觉醒技能攻击力+12%，技能范围+10%', indexed + size),
        ('非觉醒技能冷却时间-12%\n施放觉醒技能后的10秒内，移动速度+15%', four),
        ('技能攻击力+18%\n处于无敌状态，或成功回避攻击、结束前冲后的5秒内，攻击附加15%的伤害\n'
         '出战的怪兽宠物所受伤害-25%', six),
    )


def poison():
    two = scale_status('poison') + status_damage('poison', 15)
    four = ''.join(stat_effect((('skill attack bonus rate', 4 * layer),),
                               periodic(100) + own(POISON_COUNT + layer - 1), 100)
                   for layer in range(1, 5))
    six = status_damage('poison', 25)
    six += extra_damage('all', 14, attack() + tag('target active status', 'poison'))
    six += block(periodic(3000) + tag('my active status', 'poison'), restore('hp', 3))
    return (
        ('攻击时，使敌人进入中毒状态10秒。中毒伤害为攻击力的4%\n中毒伤害+15%', two),
        ('500px范围内每有1名中毒状态的敌人，技能攻击力+4%，最多增加16%', four),
        ('中毒伤害额外+25%\n攻击中毒状态的敌人时，附加14%的伤害\n自身处于中毒状态时，每3秒恢复3%的最大HP', six),
    )


def bleed():
    two = scale_status('bleeding') + status_damage('bleeding', 15)
    four = block(periodic(100), appendage(BLEED_FOUR, 150))
    six = status_damage('bleeding', 25)
    six += stat_effect(damage_reduction(15), periodic(100) + tag('my active status', 'bleeding'), 150)
    six += block(periodic(1000) + tag('my active status', 'bleeding'), restore('hp', 1.5))
    return (
        ('攻击时，使敌人进入出血状态10秒。出血伤害为攻击力的4%\n出血伤害+15%', two),
        ('自身或攻击目标处于出血状态时，技能攻击力+16%', four),
        ('出血伤害额外+25%\n自身处于出血状态时，每秒恢复1.5%的最大HP，所受伤害-15%', six),
    )


def shock():
    two = scale_status('lightning') + status_damage('lightning', 15)
    four = block(attack() + tag('target active status', 'lightning'), appendage(SHOCK_RECOVERY, 8000))
    six = status_damage('lightning', 25) + block(periodic(100), appendage(SHOCK_SIX, 150))
    return (
        ('攻击时，使敌人进入感电状态10秒。感电伤害为攻击力的4%\n感电伤害+15%', two),
        ('攻击感电状态的敌人时，非觉醒技能冷却时间恢复速度+15%，持续8秒', four),
        ('感电伤害额外+25%\n技能命中感电状态的敌人时，本次技能攻击力+18%', six),
    )


def burn():
    two = scale_status('burn') + status_damage('burn', 15)
    four = tag('fire resistance', 25) + block(periodic(100), appendage(BURN_FOUR, 150))
    six = status_damage('burn', 25) + level_damage(18)
    six += block(tag('after attack', 1) + tag('combo', 2000000030) + tag('target active status', 'burn'),
                 appendage(BURN_SETTLE, 100), 'enemy')
    return (
        ('攻击时，使敌人进入灼伤状态10秒。灼伤伤害为攻击力的4%\n灼伤伤害+15%', two),
        ('攻击灼伤状态的敌人时，本次攻击的物理、魔法、独立攻击力+15%\n火属性抗性+25', four),
        ('灼伤伤害额外+25%\n技能攻击力+18%\n每轮连击首次达到30时，立即结算本次命中目标身上由你施加的剩余灼伤伤害', six),
    )


def empty_hp():
    two = tag('MP MAX', 1500)
    two += block(periodic(100) + resource_above('hp', '<', 50), appendage(LOW_HP_RECOVERY, 150))
    four = stat_effect((('skill attack bonus rate', 18), ('skill mp cost rate', -15)),
                       periodic(100) + resource_above('mp', '>=', 30), 150)
    six = block(attack() + tag('cooltime', 1000), restore('mp', 2))
    six += extra_damage('all', 16, attack() + resource_above('mp', '>', 50))
    return (
        ('最大MP+1,500\nHP低于50%时，技能冷却时间恢复速度+15%', two),
        ('MP不低于30%时，技能攻击力+18%，技能MP消耗量-15%', four),
        ('攻击时，恢复2%的MP（冷却时间1秒）\nMP高于50%时，攻击附加16%的伤害', six),
    )


def sleep():
    two = keep(SLEEP_CALC) + keep(SLEEP_RESIST) + keep(DONT_SLEEP)
    four = stat_effect((('skill attack bonus rate', 18),),
                       compare_equipment(SLEEP_CALC, 'sleep resistance', '<=', -500), 150)
    six = block(periodic(100) + own(DREAM_ACTIVE), appendage(DREAM_RECOVERY, 150))
    six += extra_damage('all', 15, attack() + own(DREAM_ACTIVE))
    return (
        ('睡眠抗性-20%\n进入睡眠状态时，转换为清醒梦60秒。清醒梦期间可继续行动，再次进入睡眠状态时刷新', two),
        ('装备提供的睡眠抗性总和不高于-50%时，技能攻击力+18%', four),
        ('清醒梦期间，非觉醒技能冷却时间恢复速度+25%，攻击附加15%的伤害', six),
    )


def mp():
    two = stat_effect((('skill mp cost rate', 25),)) + keep(MP_CALC)
    two += block(skill_used() + tag('cooltime', 1000), restore('mp', 1))
    four = stat_effect((('skill attack bonus rate', 18),),
                       periodic(100) + compare_equipment(MP_CALC, 'skill mp cost rate', '>=', 50), 150)
    six = block(attack() + tag('cooltime', 1000), tag('restore', 'mp', '+', '1800\t0'))
    six += extra_damage('all', 16, attack() + resource_above('mp', '<', 80))
    return (
        ('技能MP消耗量+25%\n施放技能时，恢复1%的最大MP（冷却时间1秒）', two),
        ('装备使技能MP消耗量增加至少50%时，技能攻击力+18%', four),
        ('攻击命中时，恢复1,800点MP（冷却时间1秒）\nMP低于80%时，攻击附加16%的伤害', six),
    )


def shield():
    two = keep(SHIELD_CAPACITY) + keep(SHIELD_MAX)
    element = tuple((f'{name} attack', 18, '+') for name in ('fire', 'water', 'light', 'dark'))
    four = stat_effect((('skill attack bonus rate', 16), *element), periodic(100) + own(SHIELDED), 150)
    six = block(periodic(100), appendage(SHIELD_SIX, 150) + appendage(SHIELD_SPEED, 150))
    six += extra_damage('all', 16, attack() + own(SHIELDED))
    six += block(periodic(50) + own(SHIELD_RECOVER), tag('start charging immediately shield'))
    return (
        ('获得相当于最大HP 15%的填充型保护罩\n装备保护罩容量+10%', two),
        ('持有保护罩时，技能攻击力+16%，所有属性强化+18', four),
        ('持有保护罩时，攻击附加16%的伤害\n填充型保护罩被击破时，所受伤害-20%，持续3秒。保护罩在击破5秒后恢复至满值', six),
    )


def appendage_source(changes, identity):
    registry = changes.read('list/appendage.lst')
    relative = re.search(rf'(?m)^\s*{identity}\n\s*(\S+)', registry)[1].replace('\\', '/')
    return changes.read(relative)


def prepare_sets(changes):
    builders = (lambda: savior(skill_event_author()), poison, bleed, shock, burn, empty_hp, sleep, mp, shield)
    for identity, build in zip(range(16080, 16089), builders):
        effects = build()
        body = '#PVF_File\n' + ''.join(set_tier(count, copy, payload)
                                      for count, (copy, payload) in zip((2, 4, 6), effects))
        changes.put(SET4 + f'{identity}_set_item.equ', body)
    recharge = appendage_source(changes, 44009).replace(
        '6090\t2\t6201\t41177', f'6090\t3\t6201\t41177\t{SHIELD_SPEED}')
    changes.register_appendages('local_set_renovation', {
        SLEEP_RESIST: change_status(0, (('sleep resistance', 0, -200),)),
        MP_CALC: appendage_source(changes, SLEEP_CALC).replace('sleep resistance', 'skill mp cost rate'),
        DASH_GRACE: status_marker(5000),
        SHOCK_RECOVERY: recovery_payload(15, 8000),
        LOW_HP_RECOVERY: recovery_payload(15, 150),
        DREAM_RECOVERY: recovery_payload(25, 150),
        BLEED_FOUR: status_marker(150), SHOCK_SIX: status_marker(150), BURN_FOUR: status_marker(150),
        PET_POISON: status_marker(20000),
        SHIELD_CAPACITY: recharge,
        SHIELD_MAX: appendage_source(changes, 44144).replace('\t0.05', '\t0.10'),
        SHIELD_SIX: status_marker(150),
        SHIELD_SPEED: appendage_source(changes, 41177).replace('\t-1000', '\t-4999'),
        BURN_SETTLE: changes.read('appendage/equipment/110lv_equipment/amalgamation/duskyisland/emancipation/oneshot_burn.apd')
                            .replace('100\t-1\t500', '100\t-1\t0'),
    })


def coat(changes, path):
    source = changes.read(path)
    clauses = units(source)
    header = source[:clauses[0][2]]
    effects = block(command() + tag('cooltime', 10000), appendage(PET_POISON, 20000))
    copy = ('输入[装备属性指令]时，出战的怪兽宠物攻击力+100%，持续20秒（冷却时间10秒）\n'
            '期间宠物命中时，使敌人进入中毒状态5秒，中毒伤害为宠物攻击力的4%\n'
            '攻击时，使所有敌人进入中毒状态15秒（冷却时间10秒）')
    new = []
    for field, text, _, _ in clauses:
        if field == 'if' and ('8914' in text or str(PET_POISON) in text):
            continue
        if field in ('basic explain', 'detail explain'):
            new.append(description(field, copy))
        elif field == 'if':
            new.append(re.sub(r'(\[active status\]\n\s*poison\n\s*)111\b', r'\g<1>150', text))
        else:
            new.append(text)
    changes.put(path, header + ''.join(new) + effects)


def render():
    path = ROOT / '补丁合集/equipment-conditions/flow_data.h'
    data = {'DreamStatus': DREAM, 'DashGrace': DASH_GRACE, 'BleedFour': BLEED_FOUR,
            'ShockSix': SHOCK_SIX, 'BurnFour': BURN_FOUR, 'PoisonCount': POISON_COUNT,
            'DreamActive': DREAM_ACTIVE, 'SafeHit': SAFE_HIT, 'ShieldRecover': SHIELD_RECOVER,
            'ShieldSix': SHIELD_SIX, 'PetPoison': PET_POISON}
    declarations = ''.join(f'inline constexpr int {key} = {value};\n' for key, value in data.items())
    path.write_text('#pragma once\n\nnamespace flow_data {\n' + declarations +
                    f'inline constexpr float DotMarker = {DOT_MARKER}f;\n' + '}\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    changes = Changes()
    prepare_sets(changes)
    for relative in MEMBERS['poison_roots']:
        coat(changes, relative)
    changes.apply(parser.parse_args().work)
    path = ROOT / 'Server/server/content/monster-companions/renovation.json'
    replace_array(path, 'sets', [{'set': 16080, 'ids': MEMBERS['16080'],
                                  'tiers': [{'pieces': 6, 'reduction': 25}]}], 'set')
    render()
