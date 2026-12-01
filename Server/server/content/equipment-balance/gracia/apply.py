"""Author the approved Gracia family relic effects in the current PVF script."""
from pathlib import Path
import argparse
import re

ROOT = Path(__file__).resolve().parents[5]
MARK = 'local_gracia'
PARTS = {
    'coat': 'equipment/character/common/jacket/larmor/100070506.equ',
    'pants': 'equipment/character/common/pants/larmor/100120499.equ',
    'shoulder': 'equipment/character/common/shoulder/larmor/100170473.equ',
    'belt': 'equipment/character/common/belt/larmor/100220472.equ',
    'shoes': 'equipment/character/common/shoes/larmor/100270470.equ',
    'wrist': 'equipment/character/common/wrist/100312301.equ',
    'amulet': 'equipment/character/common/amulet/100300607.equ',
    'ring': 'equipment/character/common/ring/100322170.equ',
    'support': 'equipment/character/common/support/100344404.equ',
    'stone': 'equipment/character/common/magicstone/100352734.equ',
}
SET = 'equipment/character/partset2/set_item_12535.equ'
RECOVER, BELT_GATE, BELT_SIGNAL, SET_GATE, SET_SIGNAL, SET_TICKET = range(963350, 963356)
OBJECT = 9633000
OBJECT_PATH = 'passiveobject/equipmentpassiveobject/local_gracia/light_explosion.obj'
ATTACK_PATH = 'passiveobject/equipmentpassiveobject/local_gracia/light_explosion.atk'
OLD_OBJECT = 'passiveobject/equipmentpassiveobject/refit_v5/140173/6326e1ae_lightexplosionattack2.obj'
OLD_ATTACK = 'passiveobject/equipmentpassiveobject/refit_v5/140173/28d9084b_lightexplosionattack2.atk'


def tag(name, *values):
    return '[' + name + ']\n' + ''.join('\t' + str(value) + '\n' for value in values)


def block(condition, action, target='myself'):
    return '[if]\n' + condition + '[/if]\n[then]\n' + tag('target', '`' + target + '`', -1) + action + '[/then]\n'


def attack(light=False, cooldown=0):
    result = tag('attack success', 1)
    if light:
        result += tag('element', '`light`')
    if cooldown:
        result += tag('cooltime', cooldown)
    return result


def status(name, operator, amount):
    return tag('stat by condition', '`' + name + '`', '`' + operator + '`', amount)


def effect_duration(ms):
    return tag('equipment duration', ms)


def player_restore(resource, percent):
    return effect_duration(0) + tag('restore', '`' + resource + '`', '`%`', f'{percent}\t0')


def time(ms):
    return tag('time', f'{ms}\t1\t0')


def appendage(identity, duration=0):
    return effect_duration(duration) + tag('appendage', identity)


def count(identity, comparison, amount):
    return tag('check count appendage', identity, comparison, amount)


def change_count(identity, amount):
    return tag('add check count', identity, '+', amount)


def listener(gate, signals):
    setup = ''.join(tag('remove appendage', identity) for identity in (gate,) + signals)
    setup += ''.join(appendage(identity) for identity in signals)
    setup += appendage(gate, 650)
    return (block(time(200) + tag('not my appendage', gate), setup) +
            block(time(200) + tag('my appendage', gate), appendage(gate, 650)))


def counter():
    return ('#PVF_File\n' + tag('type', 'check count') + tag('duration', 0) + tag('buff', 0) +
            tag('max overlap', 1) + tag('create limit count', 1) + tag('renewal appendage', 1) +
            '[int data]\n\t0\t1\n[/int data]\n')


def dummy():
    return ('#PVF_File\n' + tag('type', 'dummy') + tag('duration', 0) + tag('buff', 0) +
            tag('max overlap', 1) + tag('create limit count', 1) + tag('renewal appendage', 1))


def set_effects():
    two = listener(SET_GATE, (SET_SIGNAL, SET_TICKET))
    payment = (tag('consume item', 3034, 1) + appendage(SET_SIGNAL) + appendage(SET_TICKET) +
               appendage(SET_GATE, 650) + change_count(SET_TICKET, 1))
    two += block(time(60000) + tag('cooltime', 60000), payment)
    two += block(time(50) + count(SET_SIGNAL, '>=', 1),
                 effect_duration(60000) + tag('elemental weapon', '`light`') + change_count(SET_SIGNAL, -1))
    two += block(attack(True), tag('duration', 10000) + tag('stat', '`light resistance`', '`+`', -35), 'enemy')
    text2 = '装备后，每60秒消耗1个白色小晶块，使武器获得光属性攻击，持续60秒。\\n光属性攻击命中时，敌人的光属性抗性-35，持续10秒。'
    explosion = (tag('probability', 10) + tag('passive object', OBJECT, 0, 0, 0, 200, 0, '` `') + '[/passive object]\n')
    three = block(attack(False, 500), explosion, 'enemy')
    three += tag('physical attack', 50) + tag('magical attack', 50) + tag('light attack', 24)
    text3 = '攻击时，有10%%的几率向敌人发动闪电爆炸。'
    five = block(attack(), tag('add absolute damage', '`light`', '`%`', 25), 'enemy')
    text5 = '攻击时，附加25%%的光属性伤害。'
    def piece(number, content, copy):
        return (tag('piece set ability', number) + content + tag('parameter basic explain', '`' + copy + '`') +
                tag('parameter detail explain', '`' + copy + '`') + '[/piece set ability]\n')
    return '#PVF_File\n' + piece(2, two, text2) + piece(3, three, text3) + piece(5, five, text5)


def descriptions(text, value):
    for name in ('basic explain', 'detail explain'):
        text = re.sub(r'(?m)^\[' + name + r'\]\n[ \t]*`[^`]*`\n',
                      lambda _: '[' + name + ']\n\t`' + value + '`\n', text, count=1)
    return text


def apply_effect(text, content):
    text = re.sub(r'(?ms)^// ' + MARK + r' begin\n.*?^// ' + MARK + r' end\n', '', text)
    if content:
        body = '// ' + MARK + ' begin\n' + content + '// ' + MARK + ' end\n'
        text = text.replace('[create random option]\n', body + '[create random option]\n', 1)
    return text


def write_script(path, content):
    original = path.read_bytes() if path.exists() else b''
    newline = '\r\n' if b'\r\n' in original else '\n'
    prefix = b'\xef\xbb\xbf' if original.startswith(b'\xef\xbb\xbf') else b''
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(prefix + content.replace('\n', newline).encode('utf-8'))


def common_parts():
    old_armor = '攻击时，有5%%的几率增加80点力量和智力，以及5点光属性强化，持续15秒。（冷却时间20秒，最多叠加3次）'
    old_special = '攻击时，有5%%的几率增加18点光属性强化，持续10秒。（冷却时间12秒，最多叠加2次）'
    return {
        'coat': ('被攻击时，施放Lv25的[圣光守护]。（冷却时间40秒）', ''),
        'pants': ('被攻击时，有50%%的几率施放Lv25的[圣光守护]。（冷却时间40秒）\\n光属性攻击命中时，解除自身1种异常状态。（冷却时间20秒）',
                  block(attack(True, 20000) + tag('my active status', '`any`'),
                        appendage(RECOVER) + change_count(RECOVER, 1) + tag('active status recovery', '`any`'))),
        'shoulder': (old_armor + '\\n光属性攻击命中时，攻击速度和施放速度+20%%，持续10秒。',
                     block(attack(True), effect_duration(10000) + status('attack speed', '+', 200) + status('cast speed', '+', 200))),
        'belt': (old_armor + '\\n消耗白色小晶块时，光属性强化+30，持续60秒。',
                 listener(BELT_GATE, (BELT_SIGNAL,)) +
                 block(time(50) + count(BELT_SIGNAL, '>=', 1),
                       effect_duration(60000) + status('light attack', '+', 30) + change_count(BELT_SIGNAL, -1))),
        'shoes': (old_armor + '\\n前冲时移动速度+25%%，前冲结束后效果持续3秒。',
                  block(tag('time', '100\t1\t0') + tag('my state', '`dash`'), effect_duration(3000) + status('move speed', '+', 250))),
        'wrist': ('光属性攻击命中时，有10%%的几率使敌人进入眩晕状态，持续2秒。（冷却时间5秒）',
                  block(attack(True, 5000), tag('duration', 2000) + tag('probability', 10) + tag('active status', '`stun`', 150), 'enemy')),
        'amulet': ('被攻击时，恢复8%%的HP。（冷却时间15秒）',
                   block(tag('hit', 1) + tag('cooltime', 15000), player_restore('hp', 8))),
        'ring': ('光属性攻击命中时，恢复2%%的MP。（冷却时间5秒）',
                 block(attack(True, 5000), player_restore('mp', 2))),
        'support': (old_special + '\\n攻击命中时，光属性强化+20，持续10秒。',
                    block(attack(), effect_duration(10000) + status('light attack', '+', 20))),
        'stone': (old_special + '\\n光属性攻击命中时，使敌人物理、魔法防御力-15%%，持续10秒。',
                  block(attack(True), tag('duration', 10000) + tag('stat', '`equipment physical defense rate`', '`%`', -15) + tag('stat', '`equipment magical defense rate`', '`%`', -15), 'enemy')),
    }


def apply(root, work):
    script = root / 'script'
    paths = []
    for name, (copy, effect) in common_parts().items():
        rel = PARTS[name]
        file = script / rel
        text = file.read_text('utf-8-sig').replace('\r\n', '\n')
        if name == 'coat':
            text = text.replace('[probability]\n\t50\n[perform skill]', '[perform skill]', 1)
        text = apply_effect(descriptions(text, copy), effect)
        write_script(file, text)
        paths.append(rel)
    payloads = {RECOVER: counter(), BELT_GATE: dummy(), BELT_SIGNAL: counter(),
                SET_GATE: dummy(), SET_SIGNAL: counter(), SET_TICKET: counter()}
    registry = (script / 'list/appendage.lst').read_text('utf-8-sig').replace('\r\n', '\n')
    registered = {int(n) for n in re.findall(r'(?m)^\s*(\d+)\s*$', registry)}
    for identity, payload in payloads.items():
        rel = f'appendage/equipment/{MARK}/{identity}.apd'
        write_script(script / rel, payload)
        paths.append(rel)
        if identity not in registered:
            registry += f'\t{identity}\n\t{rel}\n'
    write_script(script / 'list/appendage.lst', registry)
    paths.append('list/appendage.lst')
    obj = (script / OLD_OBJECT).read_text('utf-8-sig').replace('\r\n', '\n').replace(OLD_ATTACK, ATTACK_PATH)
    atk = (script / OLD_ATTACK).read_text('utf-8-sig').replace('\r\n', '\n').replace('[damage bonus new]\n\t120\n', '[damage bonus new]\n\t1000\n')
    write_script(script / OBJECT_PATH, obj)
    write_script(script / ATTACK_PATH, atk)
    paths.extend((OBJECT_PATH, ATTACK_PATH))
    object_registry = (script / 'list/passiveobject.lst').read_text('utf-8-sig').replace('\r\n', '\n')
    if OBJECT not in {int(n) for n in re.findall(r'(?m)^\s*(\d+)\s*$', object_registry)}:
        object_registry += f'\t{OBJECT}\n\t{OBJECT_PATH}\n'
    write_script(script / 'list/passiveobject.lst', object_registry)
    paths.append('list/passiveobject.lst')
    write_script(script / SET, set_effects())
    paths.append(SET)
    work.mkdir(parents=True, exist_ok=True)
    (work / 'equipment-paths.txt').write_text(''.join(path + '\n' for path in paths), encoding='utf-8')
    print('Prepared', len(paths), 'equipment paths.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
