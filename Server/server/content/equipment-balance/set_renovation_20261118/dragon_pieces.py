"""Preserve the Dragon pieces' personal abilities and author companion bonuses."""
import argparse
import json
import re
from pathlib import Path

from native import COMMON, ROOT, Changes, equipment, units

HERE = Path(__file__).resolve().parent
MEMBERS = json.loads((HERE / 'dragon-members.json').read_text(encoding='utf-8'))
MATERIALS = ('cloth', 'leather', 'larmor', 'harmor', 'plate')
SLOTS = ('jacket', 'pants', 'shoulder', 'belt', 'shoes', 'amulet', 'wrist', 'ring',
         'support', 'magicstone', 'earring')
KEEP_MATERIAL = ('cloth', 'harmor', 'leather', 'harmor', 'plate', 'larmor', 'leather')
# Positive entries are attack bonuses; negative entries are damage reduction.
NORMAL = (
    (30, -8, 30, -8, -8, 30, -8, 30, 35, -8, 35),
    (35, 25, 35, 35, 25, 30, 30, 30, 40, 40, 30),
    (35, -8, 35, -8, 35, 30, 40, 30, 30, 30, 30),
    (35, -8, 35, -8, -8, 40, -8, 40, 35, 25, 35),
    (25, 25, 25, 25, 25, 35, 35, 35, 40, 40, 40),
    (35, -8, 35, -8, -8, 35, -8, 35, 40, -8, 40),
    (30, 25, 30, 25, 30, 35, 35, 35, 40, 40, 40),
)
EPIC_RATES = {25: 35, 30: 42, 35: 49, 40: 56, -8: -11}
SOLO = re.compile(r'(?m)^\[party count\]\n[ \t]*`?=`?\s+1[ \t]*\n')
PARTY = re.compile(r'(?m)^\[party count\]|^\[target\]\n\s*`?party')
ARENA = re.compile(r'(?mi)^\[reduce probability at pvp module\]\n[^\n]*\n')
STAT_ROW = re.compile(r'\[stat by condition\]\s+([^`\n]+)\s+(%|\+)\s+(\d+(?:\.\d+)?)')
TAIL = {
    'add increase damage': '攻击时，额外增加{}%的伤害增加量',
    'add increase critical damage': '暴击时，额外增加{}%的伤害增加量',
    'add absolute damage': '攻击时，附加{}%的伤害',
    'all attack bonus rate': '最终伤害+{}%',
    'physical attack': '力量、智力+{}%',
    'equipment physical attack': '物理、魔法、独立攻击力+{}%',
}


def piece_path(slot, index, identity):
    part = f'{slot}/{MATERIALS[index]}' if slot in SLOTS[:5] else slot
    return f'{COMMON}{part}/{identity}.equ'


def personal_abilities(source):
    blocks = []
    for field, block, _, _ in units(source):
        if field != 'if':
            continue
        body = SOLO.sub('', block)
        if not PARTY.search(body):
            blocks.append(ARENA.sub('', body))
    return ''.join(blocks)


def personal_copy(effects):
    found = {name.strip(): value for name, _, value in STAT_ROW.findall(effects)}
    lines = [f'所有属性强化+{found["fire attack"]}'] if 'fire attack' in found else []
    lines.extend(TAIL[name].format(found[name]) for name in TAIL if name in found)
    return lines


def piece_copy(value):
    if value < 0:
        return f'出战的怪兽宠物所受伤害-{abs(value)}%'
    return f'出战的怪兽宠物攻击力+{value}%'


def prepare_pieces(changes, identity, epic=False):
    row = identity - (16064 if epic else 16056)
    rates = [EPIC_RATES[rate] for rate in NORMAL[row]] if epic else NORMAL[row]
    material_index = MATERIALS.index(KEEP_MATERIAL[row])
    excluded = []
    pet = {'set': identity, 'ids': [], 'pieces': [], 'tiers': []}
    for slot, value in zip(SLOTS, rates):
        ability, ids = MEMBERS[str(identity)][slot]
        root_path = piece_path(slot, ids.index(ability), ability)
        source = changes.read(root_path)
        effects = personal_abilities(source)
        copy = '\n'.join([*personal_copy(effects), piece_copy(value)])
        for index, item in enumerate(ids):
            path = piece_path(slot, index, item)
            raw = changes.read(path)
            replacement = effects if item == ability else personal_abilities(raw)
            changes.put(path, equipment(raw, copy, replacement, remove_buff=True))
        pet['ids'].extend(ids)
        pet['pieces'].append({'ids': ids, 'reduction' if value < 0 else 'attack': abs(value)})
        if slot in SLOTS[:5]:
            excluded.extend(item for index, item in enumerate(ids) if index != material_index)
    return pet, excluded


def replace_array(path, name, new, key):
    source = path.read_bytes().decode('utf-8')
    newline = '\r\n' if '\r\n' in source else '\n'
    start = re.search(rf'"{name}"\s*:\s*(?=\[)', source).end()
    current, count = json.JSONDecoder().raw_decode(source[start:])
    def object_key(row):
        return row.get(key)
    owned = {object_key(row) for row in new}
    rows = [row for row in current if object_key(row) not in owned] + new
    prefix = json.dumps(rows, ensure_ascii=False, indent=2).replace('\n', newline + '  ')
    path.write_bytes((source[:start] + prefix + source[start + count:]).encode('utf-8'))


def prepare(changes, epic=False):
    companions, excluded = [], []
    first = 16064 if epic else 16056
    for identity in range(first, first + 7):
        pet, removed = prepare_pieces(changes, identity, epic)
        companions.append(pet)
        excluded.extend(removed)
    return companions, excluded


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    task = parser.parse_args().work
    changes = Changes()
    companions, excluded = prepare(changes)
    changes.apply(task)
    (task / 'companion-pieces.json').write_text(json.dumps(companions, ensure_ascii=False, indent=2) + '\n',
                                              encoding='utf-8')
    (task / 'nonpreferred-armor.json').write_text(json.dumps(sorted(excluded)) + '\n', encoding='utf-8')
