"""Two-, four- and six-piece bonuses of the legendary Dragon sets."""
import argparse
import json
from pathlib import Path

from dragon_pieces import MEMBERS, prepare, replace_array
from native import (ROOT, Changes, ailment, appendage, attack, block, change_status, damage_reduction,
                    defense, enchant, extra_damage, fixed_buff, periodic, remaining_cooldown,
                    resource_above, restore, set_tier, stat_effect, status_marker,
                    strength, tag, three_attacks)

SET_PATH = 'equipment/character/partset5/'
FIRE_FLOOR = 1090096437
EPIC_FLOOR = FIRE_FLOOR + 1
FIRE_PATH = 'passiveobject/equipmentpassiveobject/ilrustrea/firefloor/'
FIRE_MARK, TRACKING_HITS, PUPPET_MARK, PUPPET_RESET = 964024, 964025, 964026, 964027
DICE_CYCLE, DICE_FIRST = 964029, 964030
WHITE_SIX, QUEEN_100, QUEEN_120 = 964036, 964037, 964038
PUPPET_SIX, GEM_TWO, GEM_SIX = 964039, 964040, 964041
FIRE_FLOOR_NEAR, FIRE_FLOOR_INSIDE = -964104, -964103
WHITE_MASK_FIRST = -964102
DICE_EVEN = -964098
EPIC_FLOOR_INSIDE, EPIC_DICE_EVEN = -964092, -964091
TRACKING_DRAIN = 9109200
TRACKING_PET, PUPPET_PET, GEM_PET = 9109201, 9109202, 9109203
WHITE_PERCENT_MARKER = 4.125
EPIC_WHITE_PERCENT_MARKER = 6.125
GEM_COMMAND_DURATION = 3001
EPIC_SHIFT = 100


def private(identity, epic):
    return identity + EPIC_SHIFT if epic else identity


def own(identity):
    return tag('my appendage', identity)


def absent(identity):
    return tag('not my appendage', identity)


def counter():
    return attack() + tag('attack condition', '`counter`')


def command():
    return tag('use command', 1)


def skill_used():
    return tag('event use skill', 'common', -1) + '[/event use skill]\n'


def spawn(identity):
    return tag('passive object', f'{identity}\t0\t0\t0\t0\t0', '') + '[/passive object]\n'


def pet_request(identity, condition, chance=100):
    return block(condition, tag('probability', chance) + spawn(identity), 'enemy')


def pet_tier(count, **effects):
    return dict(pieces=count, **effects)


def queen(_, epic):
    power, final, taken, dexterity, guard, extra, t1, t2, t3 = (
        (25, 22, 14, 140, 49, 112, 11, 22, 31) if epic else (18, 16, 10, 100, 35, 80, 8, 16, 22)
    )
    q100, q120 = private(QUEEN_100, epic), private(QUEEN_120, epic)
    threshold = lambda total: periodic(100) + tag('check total enchant', total)
    two = stat_effect(strength(power), threshold(40), 150)
    four = stat_effect((('all attack bonus rate', final), *damage_reduction(taken)), threshold(70), 150)
    six = block(threshold(100), appendage(q100, 150))
    six += block(threshold(120), appendage(q120, 150))
    for condition, value in ((threshold(50) + absent(q100), t1),
                             (periodic(100) + own(q100) + absent(q120), t2),
                             (periodic(100) + own(q120), t3)):
        six += stat_effect((('skill attack bonus rate', value),), condition, 100)
    texts = (
        f'穿戴装备的强化、增幅、改造等级之和达到40时，力量、智力+{power}%\n出战的怪兽宠物攻击力+{dexterity}%',
        f'穿戴装备的强化、增幅、改造等级之和达到70时，最终伤害+{final}%，所受伤害-{taken}%\n'
        f'出战的怪兽宠物所受伤害-{guard}%',
        f'穿戴装备的强化、增幅、改造等级之和达到50、100、120时，技能攻击力分别+{t1}%、{t2}%、{t3}%，'
        f'取达到的最高一档\n出战的怪兽宠物攻击时额外造成{extra}%的无属性伤害',
    )
    return texts, (two, four, six), (pet_tier(2, attack=dexterity), pet_tier(4, reduction=guard),
                                     pet_tier(6, extra=extra, element='neutral'))


def dragon(_, epic):
    final, speed, pursuit, charge, pet_attack, pet_extra = (25, 21, 31, 21, 196, 140) if epic else (18, 15, 22, 15, 140, 100)
    floor_id, inside = (EPIC_FLOOR, EPIC_FLOOR_INSIDE) if epic else (FIRE_FLOOR, FIRE_FLOOR_INSIDE)
    mark = private(FIRE_MARK, epic)
    two = enchant('fire') + block(periodic(200) + own(FIRE_FLOOR_NEAR) + tag('cooltime', 10000),
                                  spawn(floor_id), 'all enemy', 600)
    four = block(periodic(100) + own(inside), appendage(mark, 15000))
    four += stat_effect((('all attack bonus rate', final),), periodic(100) + own(mark), 150)
    four += stat_effect((('move speed', speed * 10, '+'),),
                        periodic(100) + own(mark) + tag('my state', 'dash'), 150)
    six = extra_damage('fire', pursuit, attack() + own(mark))
    texts = (
        '赋予武器火属性攻击\n每10秒，在600px内最近的敌人处生成不灭之火，范围300px，持续6秒\n'
        f'出战的怪兽宠物普通技能和终结技能的蓄力时间减少{charge}%',
        f'踏入不灭之火后，附着火焰15秒。附着火焰时，最终伤害+{final}%，前冲时移动速度+{speed}%\n'
        f'出战的怪兽宠物攻击力+{pet_attack}%',
        f'附着不灭之火时，攻击附加{pursuit}%的火属性伤害\n出战的怪兽宠物攻击时额外造成{pet_extra}%的火属性伤害',
    )
    return texts, (two, four, six), (pet_tier(2, normal=charge, over=charge), pet_tier(4, attack=pet_attack),
                                     pet_tier(6, extra=pet_extra, element='fire'))


def tracker(_, epic):
    power, health, final, chance, skill, seconds, pet_attack, auto, charge = (
        (21, 1.7, 25, 42, 28, 1.4, 168, 210, 28) if epic else (15, 1.2, 18, 30, 20, 1, 120, 150, 20)
    )
    counter_id, drain, proc = (private(identity, epic) for identity in (TRACKING_HITS, TRACKING_DRAIN, TRACKING_PET))
    two = stat_effect(strength(power)) + block(periodic(1000), spawn(drain))
    four = block(periodic(100) + absent(counter_id), appendage(counter_id, 0))
    four += block(attack(), tag('add check count', counter_id, '+', 1))
    four += block(attack() + tag('check count appendage', counter_id, '>=', 4),
                  tag('add check count', counter_id, '+', -4) + restore('hp', health))
    four += stat_effect((('all attack bonus rate', final),), periodic(100) + resource_above('hp', '>=', 75), 150)
    four += pet_request(proc, attack(), chance)
    six = stat_effect((('skill attack bonus rate', skill),))
    six += block(skill_used(), remaining_cooldown('random skill', -int(seconds * 1000), mode='+', awakening=True))
    texts = (
        f'每秒消耗0.8%的最大HP，最低保留1点HP\n力量、智力+{power}%\n出战的怪兽宠物攻击力+{pet_attack}%',
        f'每命中敌人4次，恢复{health}%的最大HP\nHP不低于75%时，最终伤害+{final}%\n攻击命中敌人时，有{chance}%的几率'
        '使出战的怪兽宠物施放可用的普通技能（冷却时间5秒）',
        f'技能攻击力+{skill}%\n施放技能时，随机使一项正在冷却的技能的剩余冷却时间减少{seconds:g}秒\n'
        f'出战的怪兽宠物自主攻击伤害+{auto}%，普通技能和终结技能的蓄力时间减少{charge}%',
    )
    return texts, (two, four, six), (pet_tier(2, attack=pet_attack), pet_tier(4, request=dict(id=proc, cooldown=5000)),
                                     pet_tier(6, auto=auto, normal=charge, over=charge))


def puppet(_, epic):
    armor, pursuit, skill, seconds, advance, pet_attack, pet_guard = (
        (21, 25, 31, 6, 4.2, 210, 35) if epic else (15, 18, 22, 8, 3, 150, 25)
    )
    mark_id, reset_id, six_id, proc = (private(identity, epic)
                                       for identity in (PUPPET_MARK, PUPPET_RESET, PUPPET_SIX, PUPPET_PET))
    mark = tag('target appendage', mark_id)
    two = block(attack(), tag('target grade for action', '2\t2\t3') + appendage(mark_id, 8000), 'enemy')
    four = extra_damage('all', pursuit, attack() + mark)
    six = block(periodic(100), appendage(six_id, 150))
    reset = remaining_cooldown('shortest cool time skill', -100, limit=15000) + appendage(reset_id, seconds * 1000)
    six += block(counter() + mark + absent(reset_id), reset)
    six += block(tag('enemy death', 1) + mark + absent(reset_id), reset)
    six += pet_request(proc, counter())
    texts = (
        f'攻击精英或领主时，施加发条标记8秒，使其物理、魔法防御力-{armor}%',
        f'攻击带有发条标记的敌人时附加{pursuit}%的伤害\n出战的怪兽宠物攻击力+{pet_attack}%，所受伤害-{pet_guard}%',
        f'攻击带有发条标记的敌人时，技能攻击力+{skill}%\n'
        f'消灭或破招攻击带有标记的敌人时，使一项非觉醒技能立即冷却，优先选择剩余冷却最短且不超过15秒的技能（冷却时间{seconds}秒）\n'
        f'破招攻击时，出战的怪兽宠物终结技能的剩余蓄力时间减少{advance:g}秒（冷却时间5秒）',
    )
    return texts, (two, four, six), (pet_tier(4, attack=pet_attack, reduction=pet_guard),
                                     pet_tier(6, request=dict(id=proc, cooldown=5000, advance=int(advance * 1000))))


def roll(condition, points, first, cycle):
    dice = '[if]\n' + condition + '[/if]\n[multiple then]\n'
    total = 0.0
    for i, point in enumerate(points):
        weight = round(100 / len(points), 5) if i < len(points) - 1 else 100 - total
        total += weight
        dice += ('[then]\n' + tag('target', 'myself', -1)
                 + ''.join(tag('remove appendage', identity) for identity in range(first, first + 6))
                 + appendage(cycle, 20000) + appendage(first + point - 1, 20000)
                 + tag('then probability', f'{weight:.5f}') + '[/then]\n')
    return dice + '[/multiple then]\n'


def master(payloads, epic):
    skill, pursuit, pet_attack, charge, auto = (21, 31, 154, 35, 252) if epic else (15, 22, 110, 25, 180)
    table = (20, 22, 25, 28, 31, 34) if epic else (14, 16, 18, 20, 22, 24)
    first, cycle = private(DICE_FIRST, epic), private(DICE_CYCLE, epic)
    even = EPIC_DICE_EVEN if epic else DICE_EVEN
    initialize = periodic(250) + absent(cycle)
    two = roll(initialize + absent(even), tuple(range(1, 7)), first, cycle)
    two += roll(initialize + own(even), (2, 4, 6), first, cycle)
    reroll = command() + tag('cooltime', 10000)
    four = roll(reroll + absent(even), tuple(range(1, 7)), first, cycle)
    four += roll(reroll + own(even), (2, 4, 6), first, cycle)
    four += stat_effect((('skill attack bonus rate', skill),), periodic(100) + own(cycle), 150)
    six = extra_damage('all', pursuit, attack() + own(first + 5))
    for point in (1, 3, 5):
        six += roll(periodic(100) + own(first + point - 1), (2, 4, 6), first, cycle)
    six += block(periodic(100) + own(first + 5), fixed_buff('superarmor', 150))
    for index, amount in enumerate(table):
        payloads[first + index] = change_status(
            20000, tuple((name, 1, value) for name, value in three_attacks(amount)))
    values = '、'.join(f'{value}%' for value in table)
    texts = (
        f'进图时掷骰，此后每20秒掷骰一次。点数为1至6时，物理、魔法、独立攻击力分别增加{values}\n'
        f'出战的怪兽宠物攻击力+{pet_attack}%',
        f'使用[装备属性指令]时重新掷骰（冷却时间10秒）\n点数生效期间，技能攻击力+{skill}%\n'
        f'出战的怪兽宠物普通技能和终结技能的蓄力时间减少{charge}%',
        f'骰子只会掷出2、4、6点。掷出6点时进入霸体状态，攻击时附加{pursuit}%的伤害，持续至下次掷骰\n'
        f'出战的怪兽宠物自主攻击伤害+{auto}%',
    )
    return texts, (two, four, six), (pet_tier(2, attack=pet_attack), pet_tier(4, normal=charge, over=charge),
                                     pet_tier(6, auto=auto))


def gem(_, epic):
    atk, armor, skill, chance, pet_guard, pet_attack = (22, 7, 34, 56, 42, 196) if epic else (16, 5, 24, 40, 30, 140)
    slow = 42 if epic else 30
    gem_two, gem_six, request = (private(identity, epic) for identity in (GEM_TWO, GEM_SIX, GEM_PET))
    command_time = GEM_COMMAND_DURATION + int(epic)
    two = block(periodic(100), appendage(gem_two, 150))
    cast = command() + tag('cooltime', 12000)
    four = block(cast, fixed_buff('superarmor', armor * 1000))
    four += block(cast, ailment('stun', command_time, ()), 'all enemy', 600)
    six = block(periodic(100), appendage(gem_six, 150))
    six += pet_request(request, attack(), chance)
    texts = (
        f'攻击处于控制状态或免疫控制的敌人时，物理、魔法、独立攻击力+{atk}%\n'
        f'出战的怪兽宠物所受伤害-{pet_guard}%',
        f'使用[装备属性指令]时，使600px内的敌人进入眩晕状态3秒。无法眩晕的敌人攻击速度和移动速度-{slow}%，持续3秒。'
        f'自身获得{armor}秒霸体（冷却时间12秒）\n出战的怪兽宠物攻击力+{pet_attack}%',
        f'攻击处于控制状态或免疫控制的敌人时，技能攻击力+{skill}%\n攻击命中敌人时，有{chance}%的几率'
        '使出战的怪兽宠物施放可用的普通技能（冷却时间5秒）',
    )
    return texts, (two, four, six), (pet_tier(2, reduction=pet_guard), pet_tier(4, attack=pet_attack),
                                     pet_tier(6, request=dict(id=request, cooldown=5000)))


def white(_, epic):
    chance, base, pursuit, skill, pet_attack, pet_extra, pet_auto = (
        (21, 6, 8.5, 31, 168, 126, 224) if epic else (15, 4, 6, 22, 120, 90, 160)
    )
    six_id = private(WHITE_SIX, epic)
    marker = EPIC_WHITE_PERCENT_MARKER if epic else WHITE_PERCENT_MARKER
    two = block(attack() + absent(six_id), ailment('bleeding', 10000, (marker,), chance), 'enemy')
    four = ''.join(extra_damage('all', pursuit * count, attack() + own(WHITE_MASK_FIRST + count - 1))
                   for count in range(1, 5))
    six = block(periodic(100), appendage(six_id, 150))
    six += block(attack(), ailment('bleeding', 20000, (marker,), 2 * chance), 'enemy')
    texts = (
        f'攻击时，有{chance}%的几率使敌人进入中毒、出血、感电或灼伤状态10秒，优先施加目标尚未进入的异常状态。'
        f'异常伤害为攻击力的{base}%\n出战的怪兽宠物攻击力+{pet_attack}%',
        f'每当敌人同时处于一种中毒、出血、感电或灼伤状态，攻击时附加{pursuit:g}%的伤害，最多附加{4 * pursuit:g}%\n'
        f'出战的怪兽宠物攻击时额外造成{pet_extra}%的暗属性伤害',
        f'施加异常状态的几率提高至{2 * chance}%，持续时间延长至20秒。攻击同时处于至少三种上述异常状态的敌人时，'
        f'技能攻击力+{skill}%\n出战的怪兽宠物自主攻击伤害+{pet_auto}%',
    )
    return texts, (two, four, six), (pet_tier(2, attack=pet_attack), pet_tier(4, extra=pet_extra, element='dark'),
                                     pet_tier(6, auto=pet_auto))


def floor(changes, epic):
    kind = 'epic' if epic else 'legendary'
    identity = EPIC_FLOOR if epic else FIRE_FLOOR
    base = changes.read(FIRE_PATH + f'firefloor_{kind}.obj')
    content = base.replace(f'Action/Loop_{kind.title()}.Act', f'Action/Loop_Renovation_{kind}.act')
    content = content.replace('\n\t10000\n', '\n\t6000\n')
    path = FIRE_PATH + f'firefloor_renovation_{kind}.obj'
    changes.put(path, content)
    act = changes.read(FIRE_PATH + f'action/loop_{kind}.act')
    start = act.index('[TRIGGER]', act.index('[/TRIGGER]') + 1)
    end = act.index('[/TRIGGER]', start) + len('[/TRIGGER]\n')
    changes.put(FIRE_PATH + f'action/loop_renovation_{kind}.act', act[:start] + act[end:])
    registry = 'list/passiveobject.lst'
    current = changes.read(registry)
    if f'\n\t{identity}\n\t{path}\n' not in current:
        changes.put(registry, current.rstrip('\n') + f'\n\t{identity}\n\t{path}\n')


def prepare_sets(changes, epic=False):
    companions, exclusions = prepare(changes, epic)
    payloads = {
        FIRE_MARK: status_marker(15000),
        TRACKING_HITS: ('#PVF_File\n' + tag('type', 'check count') + tag('duration', 0) + tag('buff', 0)
                        + tag('max overlap', 1) + tag('create limit count', 1) + tag('renewal appendage', 1)
                        + tag('int data', '0\t1000') + '[/int data]\n'),
        PUPPET_MARK: change_status(8000, tuple((name, 1, value) for name, value in defense(-21 if epic else -15))),
        PUPPET_RESET: status_marker(6000 if epic else 8000),
        DICE_CYCLE: status_marker(20000),
        WHITE_SIX: status_marker(150),
        PUPPET_SIX: status_marker(150),
        GEM_TWO: status_marker(150),
        GEM_SIX: status_marker(150),
        QUEEN_100: status_marker(150),
        QUEEN_120: status_marker(150),
    }
    payloads = {private(identity, epic): body for identity, body in payloads.items()}
    functions = (queen, dragon, tracker, puppet, master, gem, white)
    first = 16064 if epic else 16056
    for identity, build, pet in zip(range(first, first + 7), functions, companions):
        texts, skills, pet['tiers'] = build(payloads, epic)
        body = '#PVF_File\n' + ''.join(set_tier(count, copy, effect)
                                      for count, copy, effect in zip((2, 4, 6), texts, skills))
        changes.put(SET_PATH + f'{identity}_set_item.equ', body)
        changes.put(SET_PATH + f'partset5_kdnf/{identity}_set_item_kdnf.equ', body)
    changes.register_appendages('local_set_renovation', payloads)
    floor(changes, epic)
    return companions, exclusions


def render():
    declarations = {
        'FireFloor': FIRE_FLOOR, 'EpicFloor': EPIC_FLOOR, 'FireNear': FIRE_FLOOR_NEAR,
        'FireInside': FIRE_FLOOR_INSIDE, 'EpicFireInside': EPIC_FLOOR_INSIDE, 'TrackerDrain': TRACKING_DRAIN,
        'WhiteFirst': WHITE_MASK_FIRST, 'WhiteSix': WHITE_SIX,
        'DiceEven': DICE_EVEN, 'EpicDiceEven': EPIC_DICE_EVEN, 'EpicShift': EPIC_SHIFT,
        'PuppetMark': PUPPET_MARK, 'PuppetSix': PUPPET_SIX,
        'GemTwo': GEM_TWO, 'GemSix': GEM_SIX, 'GemCommandDuration': GEM_COMMAND_DURATION,
    }
    body = ''.join(f'inline constexpr int {name} = {value};\n' for name, value in declarations.items())
    body += f'inline constexpr float WhitePercentMarker = {WHITE_PERCENT_MARKER}f;\n'
    body += f'inline constexpr float EpicWhitePercentMarker = {EPIC_WHITE_PERCENT_MARKER}f;\n'
    for identity, name in (('16060', 'DiceMembers'), ('16068', 'EpicDiceMembers')):
        dice = sorted(item for _, ids in MEMBERS[identity].values() for item in ids)
        body += f'inline constexpr unsigned {name}[]{{{", ".join(map(str, dice))}}};\n'
    (ROOT / '补丁合集/equipment-conditions/dragon_data.h').write_text(
        '#pragma once\n\nnamespace dragon_data {\n' + body + '}\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--epic', action='store_true')
    args = parser.parse_args()
    changes = Changes()
    companions, exclusions = prepare_sets(changes, args.epic)
    changes.apply(args.work)
    owner = ROOT / 'Server/server/content'
    replace_array(owner / 'monster-companions/renovation.json', 'sets', companions, 'set')
    kind = 'epic' if args.epic else 'legendary'
    group = {'key': f'{kind}-dragon-preferred-armor', 'set_ids': [entry['set'] for entry in companions],
             'reason': '巨龙系列按各套指定材质进入普通随机掉落。', 'ids': sorted(exclusions)}
    replace_array(owner / 'world-loot/material-drop-exclusions.json', 'groups', [group], 'key')
    render()
