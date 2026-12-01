"""Author the approved Sealed Scream equipment and its native status data."""
from pathlib import Path
import argparse
import re

ROOT = Path(__file__).resolve().parents[5]
SUPPORT = 'equipment/character/common/support/100341616.equ'
STONE = 'equipment/character/common/magicstone/100350700.equ'
SET = 'equipment/character/partset2/set_item_11850.equ'
MARK = 'local_sealed_scream'

STONE_SIGNAL, STONE_BUFF, SET_SIGNAL, SET_CLOCK, STACK, TIMER, STONE_GATE, SET_GATE = range(963300, 963308)
TIER_FIRST = 963310

SUPPORT_TEXT = '施放技能时，消耗1%%的HP，使敌人的物理、魔法防御力减少15%%，持续10秒'
STONE_TEXT = 'HP减少时，所有属性强化+40，持续10秒'
SET_TEXT = ('每秒消耗1%%的HP\\n击杀敌人时，恢复15%%的HP'
            '\\nHP减少时，技能攻击力+1%%，持续5秒（最多叠加30层）')


def tag(name, *values):
    return '[' + name + ']\n' + ''.join('\t' + str(value) + '\n' for value in values)


def block(condition, action, target='myself', distance=-1):
    return '[if]\n' + condition + '[/if]\n[then]\n' + tag('target', target, distance) + action + '[/then]\n'


def time(ms, initial=0):
    return tag('time', f'{ms}\t1\t{initial}')


def condition(name, *values):
    return tag(name, *values)


def apd(identity, duration=0):
    return tag('equipment duration', duration) + tag('appendage', identity)


def count(identity, comparison, value):
    return tag('check count appendage', identity, comparison, value)


def change_count(identity, amount):
    return tag('add check count', identity, '+', amount)


def remove(*identities):
    return ''.join(tag('remove appendage', identity) for identity in identities)


def skill_cast():
    return '[event use skill]\n\tall\n\t-1\n[/event use skill]\n'


def support_effects():
    result = block(skill_cast(), tag('equipment duration', 0) + tag('restore', 'hp', '%', '-1\t0'))
    debuff = tag('duration', 10000)
    debuff += tag('stat', 'equipment physical defense rate', '%', -15)
    debuff += tag('stat', 'equipment magical defense rate', '%', -15)
    return result + block(skill_cast(), debuff, 'all enemy', -1)


def listener(gate, signals, clear):
    initial = remove(*clear)
    initial += ''.join(apd(identity) for identity in signals)
    initial += apd(gate, 650)
    return (block(time(200) + condition('not my appendage', gate), initial) +
            block(time(200) + condition('my appendage', gate), apd(gate, 650)))


def stone_effects():
    result = listener(STONE_GATE, (STONE_SIGNAL,), (STONE_SIGNAL, STONE_BUFF, STONE_GATE))
    action = apd(STONE_BUFF, 10000) + change_count(STONE_SIGNAL, -1)
    return result + block(time(50) + count(STONE_SIGNAL, '>=', 1), action)


def set_effects():
    tiers = tuple(range(TIER_FIRST, TIER_FIRST + 30))
    result = listener(SET_GATE, (SET_SIGNAL, SET_CLOCK, STACK),
                      (SET_SIGNAL, SET_CLOCK, STACK, TIMER, SET_GATE) + tiers)
    result += block(time(1000, 1000), tag('equipment duration', 0) + tag('restore', 'hp', '%', '-1\t0'))
    result += block(tag('enemy death', 1), tag('equipment duration', 0) + tag('restore', 'hp', '%', '15\t0'))
    result += block(time(50) + count(SET_SIGNAL, '>=', 1),
                    apd(TIMER, 5000) + change_count(STACK, 1) + change_count(SET_SIGNAL, -1))
    for step in (16, 8, 4, 2, 1):
        result += block(time(50) + condition('not my appendage', TIMER) + count(STACK, '>=', step),
                        change_count(STACK, -step))
    for amount, identity in enumerate(tiers, 1):
        gate = condition('my appendage', TIMER) + count(STACK, '=', amount)
        result += block(time(50) + gate + condition('not my appendage', identity),
                        remove(*(other for other in tiers if other != identity)) + apd(identity, 500))
        result += block(time(200) + gate + condition('my appendage', identity), apd(identity, 500))
        result += block(time(50) + condition('not my appendage', TIMER) + condition('my appendage', identity),
                        remove(identity))
    return result


def counter(maximum):
    return ('#PVF_File\n' + tag('type', 'check count') + tag('duration', 0) + tag('buff', 0) +
            tag('max overlap', 1) + tag('create limit count', 1) + tag('renewal appendage', 1) +
            '[int data]\n\t0\t' + str(maximum) + '\n[/int data]\n')


def dummy():
    return ('#PVF_File\n' + tag('type', 'dummy') + tag('duration', 0) + tag('buff', 0) +
            tag('max overlap', 1) + tag('create limit count', 1) + tag('renewal appendage', 1))


def elements():
    return ('#PVF_File\n' + tag('type', 'change status') + tag('duration', 10000) + tag('buff', 1) +
            tag('max overlap', 1) + tag('create limit count', 1) + tag('renewal appendage', 1) +
            '[string data]\n\t`fire attack`\n\t`water attack`\n\t`light attack`\n\t`dark attack`\n[/string data]\n'
            '[int data]\n\t0\t0\t0\t0\n[/int data]\n'
            '[float data]\n\t40.0\t40.0\t40.0\t40.0\n[/float data]\n')


def skill_attack(amount):
    return ('#PVF_File\n' + tag('type', 'skill attack bonus rate') + tag('duration', 0) + tag('buff', 0) +
            tag('max overlap', 1) + tag('create limit count', 1) + tag('renewal appendage', 1) +
            '[string data]\n\tall\n\t`-1`\n\t`-1`\n[/string data]\n'
            '[int data]\n\t' + str(amount) + '\n[/int data]\n')


def descriptions(text, value):
    for name in ('basic explain', 'detail explain'):
        pattern = r'(?m)^\[' + name + r'\]\n[ \t]*`[^`]*`\n'
        replacement = '[' + name + ']\n\t`' + value + '`\n'
        if re.search(pattern, text):
            text = re.sub(pattern, lambda _: replacement, text, count=1)
        else:
            text = text.replace('[flavor text]\n', replacement + '[flavor text]\n', 1)
    return text


def put_effects(text, value):
    text = re.sub(r'(?ms)^// ' + MARK + r' begin\n.*?^// ' + MARK + r' end\n', '', text)
    body = '// ' + MARK + ' begin\n' + value + '// ' + MARK + ' end\n'
    return text.replace('[emancipate]\n', body + '[emancipate]\n', 1)


def write_script(path, text):
    before = path.read_bytes() if path.exists() else b''
    newline = '\r\n' if b'\r\n' in before else '\n'
    prefix = b'\xef\xbb\xbf' if before.startswith(b'\xef\xbb\xbf') else b''
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(prefix + text.replace('\n', newline).encode('utf-8'))


def apply(root, work):
    script = root / 'script'
    support = (script / SUPPORT).read_text('utf-8-sig').replace('\r\n', '\n')
    support = re.sub(r'(?ms)^\[all skill item container\]\n.*?^\[/all skill item container\]\n', '', support)
    support = put_effects(descriptions(support, SUPPORT_TEXT), support_effects())
    stone = (script / STONE).read_text('utf-8-sig').replace('\r\n', '\n')
    stone = re.sub(r'(?ms)^\[if\]\n\[time\]\n\s*20000\s+1\s+500\n.*?^\[/multiple then\]\n', '', stone)
    stone = put_effects(descriptions(stone, STONE_TEXT), stone_effects())
    set_text = ('#PVF_File\n[piece set ability]\n\t2\n' + set_effects() +
                tag('parameter basic explain', '`' + SET_TEXT + '`') +
                tag('parameter detail explain', '`' + SET_TEXT + '`') + '[/piece set ability]\n')
    payloads = {STONE_SIGNAL: counter(1), STONE_BUFF: elements(), SET_SIGNAL: counter(1),
                SET_CLOCK: counter(0), STACK: counter(30), TIMER: dummy(),
                STONE_GATE: dummy(), SET_GATE: dummy()}
    payloads.update({TIER_FIRST + amount - 1: skill_attack(amount) for amount in range(1, 31)})
    paths = {SUPPORT: support, STONE: stone, SET: set_text}
    registrations = []
    for identity, content in sorted(payloads.items()):
        rel = f'appendage/equipment/{MARK}/{identity}.apd'
        paths[rel] = content
        registrations.append((identity, rel))
    list_path = script / 'list/appendage.lst'
    registry = list_path.read_text('utf-8-sig').replace('\r\n', '\n')
    registered = {int(n) for n in re.findall(r'(?m)^\s*(\d+)\s*$', registry)}
    registry = registry.rstrip('\n') + '\n' + ''.join(
        f'\t{identity}\n\t{rel}\n' for identity, rel in registrations if identity not in registered)
    paths['list/appendage.lst'] = registry
    for rel, content in paths.items():
        write_script(script / rel, content)
    data = ('#pragma once\n#include <cstdint>\nnamespace resource_events_data {\n'
            'struct Listener { unsigned gate, signal, clock, cooldown; };\n'
            'inline constexpr Listener HpLoss[] = {\n'
            f'    {{{STONE_GATE}, {STONE_SIGNAL}, 0, 0}},\n'
            f'    {{{SET_GATE}, {SET_SIGNAL}, {SET_CLOCK}, 1000}},\n'
            '};\n}\n')
    (root / '补丁合集/resource-events/data.h').write_text(data, encoding='utf-8')
    work.mkdir(parents=True, exist_ok=True)
    (work / 'paths.txt').write_text(''.join(rel + '\n' for rel in sorted(paths)), encoding='utf-8')
    print(f'Prepared {len(paths)} PVF paths and the resource-event listener table.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
