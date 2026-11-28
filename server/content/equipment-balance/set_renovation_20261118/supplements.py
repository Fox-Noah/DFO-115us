"""Patch the specifically approved early equipment slots and tier effects."""
import argparse
import json
from pathlib import Path
import re

from dragon_series import own
from epic_jewelry import SET_PATH, TAKE_HIT, clock, tech
from native import (COMMON, ROOT, SET4, Changes, ailment, appendage, attack, block,
                    damage_reduction, description, extra_damage, periodic, restore,
                    stat_effect, status_marker, tag, units)

IVY, COLD_RECENT, STAR_THREE, STANDING_PET = range(964500, 964504)
GHOST_FIRST = 964505
IVY_FIELD = 964510
COLD_READY = -964450

SEASON = (100250657, 100260618, 100270568, 100280571, 100290417)
STARS = (100250658, 100260619, 100270569, 100280572, 100290418)
MATERIALS = ('cloth', 'leather', 'larmor', 'harmor', 'plate')
GHOST_PIECES = (
    ('jacket', (100050802, 100060660, 100070613, 100080636, 100090440), 1060,
     '有20%的几率增加3%攻击速度与5%施放速度', 30, {'normal': 15, 'over': 15},
     '普通技能及终结技能的蓄力时间 -15%'),
    ('pants', (100100703, 100110646, 100120605, 100130617, 100140435), 1061,
     '有20%的几率增加8点暗属性抗性', 30, {'reduction': 12}, '所受伤害 -12%'),
    ('shoulder', (100150672, 100160587, 100170580, 100180585, 100190406), 1062,
     '最大HP +500', 10, {'reduction': 8}, '所受伤害 -8%'),
    ('belt', (100200647, 100210611, 100220580, 100230585, 100240413), 1063,
     '有20%的几率增加500点最大MP', 10, {'over': 20}, '终结技能的额外蓄力时间 -20%'),
    ('shoes', (100250666, 100260627, 100270577, 100280580, 100290426), 1064,
     '有20%的几率使移动速度增加15%', 10, {'attack': 35}, '攻击力 +35%'),
)
PARTY = re.compile(r'(?m)^\[target\]\n\s*`?party`?\s*$')


def replace_units(source, edit):
    for label, unit, start, stop in reversed(units(source)):
        edited = edit(label, unit)
        if edited != unit:
            source = source[:start] + edited + source[stop:]
    return source


def copy_for(source, text):
    fields = {'basic explain', 'detail explain'}
    present = {name for name, _, _, _ in units(source)} & fields
    if not present:
        return source.replace('[grade]\n', description('basic explain', text) + '[grade]\n', 1)
    return replace_units(source, lambda label, unit: description(label, text) if label in fields else unit)


def add_to_tier(changes, path, count, effect='', copy=None, remove_party=False):
    def modify(label, unit):
        if label != 'piece set ability' or int(unit.splitlines()[1]) != count:
            return unit
        head = ''.join(unit.splitlines(keepends=True)[:2])
        body, end = unit[len(head):].split('[/piece set ability]', 1)
        if remove_party:
            body = replace_units(body, lambda field, part: '' if field == 'if' and PARTY.search(part) else part)
        if copy is not None:
            body = replace_units(body, lambda field, part: description(field, copy)
                if field in ('parameter basic explain', 'parameter detail explain') else part)
        if effect and effect not in body:
            body = body.replace('[parameter basic explain]\n', effect + '[parameter basic explain]\n', 1)
        return head + body + '[/piece set ability]' + end
    changes.put(path, replace_units(changes.read(path), modify))


def append_effects(source, effects):
    return source + effects if effects and effects not in source else source


def season_and_stars(changes):
    hit = attack() + own(COLD_READY)
    cold = block(hit, ailment('slow', 4000, (25, 25)), 'enemy')
    cold += block(hit, appendage(COLD_RECENT, 6000), 'enemy')
    swan = stat_effect((('skill attack bonus rate', 22),),
                       attack() + tag('my attack state', 'jump attack') + clock(10000), 8000)
    alternatives = (
        (SEASON, 100260618, cold, '攻击命中时，使敌人进入减速状态4秒，攻击速度、移动速度 -25%。（同一目标冷却时间6秒）\n攻击减速或冰冻状态的敌人时，技能攻击力 +20%，受到这些敌人攻击时，所受伤害 -15%。'),
        (STARS, 100270569, swan, '跳跃攻击命中敌人时，技能攻击力 +22%，持续8秒。（冷却时间10秒）'),
    )
    for variants, root, effects, copy in alternatives:
        for material, identity in zip(MATERIALS, variants, strict=True):
            path = f'{COMMON}shoes/{material}/{identity}.equ'
            source = copy_for(changes.read(path), copy)
            changes.put(path, append_effects(source, effects) if identity == root else source)
    add_to_tier(changes, SET_PATH + 'set_item_12668.equ', 3, extra_damage('all', 40))
    add_to_tier(changes, SET_PATH + 'set_item_12669.equ', 3,
                block(periodic(100), appendage(STAR_THREE, 150)),
                '攻击时，附加30%属性伤害，属性取自身强化最高的一项。')


def ghosts(changes, gear):
    for index, (slot, ids, apd, player, cooldown, pet, pet_copy) in enumerate(GHOST_PIECES):
        marker = GHOST_FIRST + index
        gear['worn_effects'].append(dict(ids=ids, marker=marker, **pet))
        copy = f'施放技能时，{player}，出战的怪兽宠物{pet_copy}，持续60秒。（冷却时间{cooldown}秒）'
        for material, identity in zip(MATERIALS, ids, strict=True):
            path = f'{COMMON}{slot}/{material}/{identity}.equ'
            source = copy_for(changes.read(path), copy)
            if material == 'cloth':
                def move_benefit(label, unit):
                    if label == 'if' and PARTY.search(unit) and f'\n\t{apd}\n' in unit:
                        return re.sub(r'(?m)^(\[target\]\n\s*)`?party`?\s*$', r'\g<1>myself', unit).replace(
                            '[/then]\n', appendage(marker, 60000) + '[/then]\n', 1)
                    return unit
                source = replace_units(source, move_benefit)
            changes.put(path, source)

    path = SET_PATH + 'set_item_12701.equ'
    add_to_tier(changes, path, 2, extra_damage('all', 20))
    source = changes.after[path].decode('utf-8-sig').replace('\r\n', '\n')
    source = source.replace('curse\n\t101\t', 'curse\n\t150\t')
    source = source.replace(' (若敌人高于101级， 则减少进入异常状态的几率； 反之， 则增加几率)', '')
    changes.put(path, source)


def legacy_pieces(changes, gear):
    path = COMMON + 'pants/plate/grv_infinityrequiem.equ'
    source = copy_for(changes.read(path), '持续站立3秒时，每3秒恢复最大HP的5%和最大MP的3%。\n持续站立期间，出战的怪兽宠物普通技能与终结技能蓄力时间 -15%。\n出战的怪兽宠物所受伤害 -25%。')
    source = source.replace('`party`\n', '`myself`\n')
    stand = tag('keep my state', '`stand`', 3000)
    changes.put(path, append_effects(source, block(periodic(100) + stand, appendage(STANDING_PET, 150))))
    gear['worn_effects'] += [dict(ids=[13686], reduction=25),
                             dict(ids=[13686], marker=STANDING_PET, normal=15, over=15)]

    path = COMMON + 'belt/plate/100240004.equ'
    effects = stat_effect((*damage_reduction(15), ('skill attack bonus rate', 15)),
                          TAKE_HIT + clock(12000), 6000)
    changes.put(path, append_effects(copy_for(changes.read(path),
        '受到攻击后，所受伤害 -15%、技能攻击力 +15%，持续6秒。（冷却时间12秒）'), effects))
    gear['sets'].append(dict(ids=[100090004, 100140004, 100190004, 100240004, 100290004],
                             tiers=[dict(pieces=5, attack=150)]))
    add_to_tier(changes, SET_PATH + 'set_item_11718.equ', 5, copy='攻击时，附加30%伤害。\n出战的怪兽宠物攻击力 +150%。', remove_party=True)

    path = COMMON + 'shoes/plate/100290063.equ'
    source = replace_units(changes.read(path), lambda field, part: '' if field == 'if' and PARTY.search(part) else part)
    copy = ('攻击命中时，恢复最大HP的2%。（冷却时间5秒）\n攻击命中时，攻击速度、移动速度 +10%，持续10秒。（冷却时间20秒）'
            '\n出战的怪兽宠物攻击力 +100%、自主攻击伤害 +120%。')
    effects = block(attack() + clock(5000), restore('hp', 2))
    effects += stat_effect((('attack speed', 100, '+'), ('move speed', 100, '+')),
                           attack() + clock(20000), 10000)
    changes.put(path, append_effects(copy_for(source, copy), effects))
    gear['worn_effects'].append(dict(ids=[100290063], attack=100, auto=120))


def sand(changes, gear):
    rec = (
        (16099, 4, [100090875,100090876,100140854,100140855,100190797,100190798,
                    100240801,100240802,100290837,100290838,100313498,100313508],
         {'attack': 140, 'reduction': 25}, '出战的怪兽宠物攻击力 +140%、所受伤害 -25%。'),
        (16100, 3, [100301786,100301796,100323381,100323391,100345932,
                    100345942,100354072,100354082,100390985,100390995],
         {'normal': 25, 'over': 25, 'auto': 150},
         '出战的怪兽宠物普通技能与终结技能蓄力时间 -25%、自主攻击伤害 +150%。'),
    )
    display = re.compile(r'(?ms)^(\[parameter (?:basic|detail) explain\]\n\s*`)[^\n]*?\\n\\n(.*?`\s*)$')
    for identity, count, ids, effects, copy in rec:
        path = SET4 + f'{identity}_set_item.equ'
        add_to_tier(changes, path, count, remove_party=True)
        source = changes.after[path].decode('utf-8-sig').replace('\r\n', '\n')
        def rewrite(label, unit):
            if label != 'piece set ability' or int(unit.splitlines()[1]) != count:
                return unit
            head = ''.join(unit.splitlines(keepends=True)[:2])
            body, end = unit[len(head):].split('[/piece set ability]', 1)
            body = replace_units(body, lambda field, part: display.sub(
                lambda match: match[1] + copy.replace('%', '%%') + r'\n\n' + match[2], part)
                if field in ('parameter basic explain', 'parameter detail explain') else part)
            return head + body + '[/piece set ability]' + end
        changes.put(path, replace_units(source, rewrite))
        gear['sets'].append(dict(ids=ids, tiers=[dict(pieces=count, **effects)]))


def refine(changes):
    path = COMMON + 'wrist/100312425.equ'
    effects = ''
    for grade in range(13):
        compare = '`>=`' if grade == 12 else '`=`'
        condition = periodic(100) + tag('equipment upgrade', '`upgrade`', compare, grade, 0,
                                        '`amplify`', compare, grade, 0) + '[/equipment upgrade]\n'
        effects += tech(8 + grade, condition)
    copy = '技能攻击力 +8%。\n强化或增幅每提升1级，额外增加1%技能攻击力。（最多计入12级）'
    changes.put(path, append_effects(copy_for(changes.read(path), copy), effects))


def bremen(changes):
    path = 'skill/swordman/bremen.skl'
    skill = changes.read(path).split('[dungeon]\n', 1)[1].split('[/dungeon]', 1)[0]
    values = re.search(r'\[level info\]\s+([0-9\s-]+)\[/level info\]', skill)[1].split()
    width = int(values[0])
    resistance, duration, amplification = map(int, values[1 + width * 4:4 + width * 4])
    static = re.search(r'\[static data\]\s+([0-9\s-]+)\[/static data\]', skill)[1].split()
    radius, linger = int(static[1]), int(static[4])
    parent = 'passiveobject/equipmentpassiveobject/title_ozma/'
    definition = changes.read(parent + 'bremen.obj').replace('Action/area_stay.act', 'Action/renovation_bremen.act')
    definition = definition.replace('[time limite]\n\t25000', f'[time limite]\n\t{duration}')
    object_path = parent + 'renovation_bremen.obj'
    changes.put(object_path, definition)
    active = changes.read(parent + 'action/area_stay.act')
    active = re.sub(r'(\[<=\]\n\t)\d+', rf'\g<1>{radius}', active)
    stats = ''.join(f'\t{name} RESISTANCE\n\tPOINT\n\t{-resistance}\n'
                    for name in ('FREEZE', 'STUN', 'STONE', 'SLEEP', 'HOLD', 'CONFUSE', 'SLOW'))
    active = re.sub(r'(?s)\[APPENDAGE\].*?\[/APPENDAGE\]',
                    f'[APPENDAGE]\n\t{linger}\n' + stats + '[/APPENDAGE]', active)
    changes.put(parent + 'action/renovation_bremen.act', active)
    listing = 'list/passiveobject.lst'
    current = changes.read(listing)
    if f'\n\t{IVY_FIELD}\n' not in current:
        changes.put(listing, current.rstrip() + f'\n\t{IVY_FIELD}\n\t{object_path}\n')
    return radius, linger, amplification


def render(work):
    changes = Changes()
    config = ROOT / 'Server/server/content/monster-companions/renovation.json'
    gear = json.loads(config.read_text(encoding='utf-8'))
    entry_ids = [100090004, 100090875, 100301786]
    gear['sets'] = [row for row in gear['sets'] if not any(value in row['ids'] for value in entry_ids)]
    owned = {13686, 100290063, *(identity for piece in GHOST_PIECES for identity in piece[1])}
    gear['worn_effects'] = [row for row in gear.get('worn_effects', ()) if not owned.intersection(row['ids'])]
    season_and_stars(changes)
    ghosts(changes, gear)
    legacy_pieces(changes, gear)
    sand(changes, gear)
    refine(changes)
    radius, linger, amplification = bremen(changes)
    add_to_tier(changes, SET_PATH + 'set_item_12716.equ', 2, copy='最大HP +200。')
    add_to_tier(changes, SET_PATH + 'set_item_11001.equ', 2,
                block(periodic(100), appendage(IVY, 150)),
                '使敌人进入有害异常状态时，有20%的几率召唤5级的[侵蚀之普戾蒙]。')
    payloads = {identity: status_marker(duration) for identity, duration in (
        (IVY, 150), (COLD_RECENT, 6000), (STAR_THREE, 150), (STANDING_PET, 150))}
    payloads.update({GHOST_FIRST + index: status_marker(60000) for index in range(len(GHOST_PIECES))})
    changes.register_appendages('renovation_20261118', payloads)
    header = ROOT / '补丁合集/equipment-conditions/supplements_data.h'
    header.write_text('#pragma once\nnamespace supplements_data {\n' +
                      ''.join(f'inline constexpr int {name} = {globals()[name]};\n' for name in
                              ('IVY', 'IVY_FIELD', 'COLD_RECENT', 'STAR_THREE', 'COLD_READY')) +
                      f'inline constexpr int IVY_RADIUS = {radius}, IVY_LINGER = {linger};\n' +
                      f'inline constexpr float IVY_DAMAGE = {amplification / 1000.0:.3f}f;\n' +
                      'inline constexpr unsigned SeasonShoes[]{' + ', '.join(map(str, SEASON)) + '};\n}\n',
                      encoding='utf-8')
    changes.apply(work)
    config.write_text(json.dumps(gear, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--work', type=Path, required=True)
    render(parser.parse_args().work)
