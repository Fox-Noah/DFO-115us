"""Apply the approved 115US Radiant Glory set and emit explicit PVF paths."""
from pathlib import Path
import argparse
import re
import zipfile

ROOT = Path(__file__).resolve().parents[5]
NECK = 'equipment/character/common/amulet/100310810.equ'
WRIST = 'equipment/character/common/wrist/100310551.equ'
RING = 'equipment/character/common/ring/100320623.equ'
SET = 'equipment/character/partset2/set_item_11128.equ'
CRITICAL, PULSE, FIRST_STAGE = 963220, 963221, 963222


def value(text, tag, old, new):
    old_part = f'[{tag}]\n\t{old}\n'
    new_part = f'[{tag}]\n\t{new}\n'
    if text.count(new_part) == 1 and old_part != new_part:
        return text
    if text.count(old_part) != 1:
        raise ValueError(f'Unexpected {tag} value; another author may own it')
    return text.replace(old_part, new_part, 1)


def block(condition, action):
    return ('[if]\n' + condition + '[/if]\n[then]\n[target]\n\tmyself\n\t-1\n' +
            action + '[/then]\n')


def appendage(identity, duration):
    return f'[equipment duration]\n\t{duration}\n[appendage]\n\t{identity}\n'


def remove(identity):
    return f'[remove appendage]\n\t{identity}\n'


def stat(name, amount):
    return f'[stat by condition]\n\t{name}\n\t%\n\t{amount}\n'


def neck(source):
    text = value(source, 'all elemental attack', '13', '23')
    return value(text, 'all elemental resistance', '13', '35')


def wrist(source):
    text = value(source, 'add physical critical hit', '2', '5')
    text = value(text, 'add magical critical hit', '2', '5')
    text = value(text, 'basic explain', '``',
                 '`被攻击时，物理、魔法暴击率+15%%，持续30秒（冷却时间30秒）`')
    effect = block('[hit]\n\t1\n[cooltime]\n\t30000\n', appendage(CRITICAL, 30000))
    if effect not in text:
        marker = '[create random option]\n'
        if text.count(marker) != 3 or f'\n\t{CRITICAL}\n' in text:
            raise ValueError('Unexpected wrist effects or random-option structure')
        text = text.replace(marker, effect + marker, 1)
    return text


def ring(source):
    before, sep, tail = source.partition('[level linear ability]\n')
    linear, end, after = tail.partition('[/level linear ability]\n')
    if not sep or not end:
        raise ValueError('The existing linear-ability section is missing')
    linear = value(linear, 'physical attack', '3\t29', '39\t39')
    linear = value(linear, 'magical attack', '3\t29', '39\t39')
    extra = '[physical defense]\n\t39\t39\n[magical defense]\n\t39\t39\n'
    if extra not in linear:
        if '[physical defense]\n' in linear or '[magical defense]\n' in linear:
            raise ValueError('Existing vitality/spirit fields need an explicit decision')
        linear = linear.replace('[equipment magical defense]\n', extra + '[equipment magical defense]\n', 1)
    text = before + sep + linear + end + after
    for tag in ('add equipment physical attack', 'add equipment magical attack', 'add separate attack'):
        text = value(text, tag, '38\t38', '48\t48')
    rates = '[HP MAX rate]\n\t25.0\n[MP MAX rate]\n\t25.0\n'
    if rates not in text:
        if '[HP MAX rate]' in text or '[MP MAX rate]' in text:
            raise ValueError('Existing HP/MP rate fields need an explicit decision')
        text = text.replace('[price]\n', rates + '[price]\n', 1)
    return text


def set_item(source):
    reduction = ('[equipment duration]\n\t0\n' +
                 stat('physical damage reduce percent', 35) +
                 stat('magical damage reduce percent', 35))
    out = '#PVF_File\n[piece set ability]\n\t3\n'
    out += block('[time]\n\t500\t1\t0\n', reduction)
    # One event block owns the shared one-second cooldown. The short pulse is
    # consumed once by the current tier, including at the ten-stack cap.
    out += block('[hit]\n\t1\n[cooltime]\n\t1000\n', appendage(PULSE, 500))
    tick = '[time]\n\t20\t1\t0\n[my appendage]\n\t' + str(PULSE) + '\n'
    absent = ''.join(f'[not my appendage]\n\t{FIRST_STAGE + i}\n' for i in range(10))
    out += block(tick + absent, remove(PULSE) + appendage(FIRST_STAGE, 30000))
    for index in range(10):
        old = FIRST_STAGE + index
        new = FIRST_STAGE + min(index + 1, 9)
        action = remove(PULSE)
        if old != new:
            action += remove(old)
        action += appendage(new, 30000)
        out += block(tick + f'[my appendage]\n\t{old}\n', action)
    description = ('受到的伤害-35%%\\n被攻击时，物理、魔法、独立攻击力提高3%%，'
                   '持续30秒（最多叠加10层）')
    out += ('[parameter basic explain]\n\t`' + description + '`\n'
            '[parameter detail explain]\n\t`' + description + '`\n[/piece set ability]\n')
    if source != out:
        previous = ('[piece set ability]\n\t3\n', '[probability]\n\t20\n',
                    '[appendage]\n\t293\n', '[active status]\n\tstun\n')
        if any(token not in source for token in previous) or source.count('[piece set ability]') != 1:
            raise ValueError('Current set differs from the approved replacement baseline')
    return out


def change_status(names, amounts, flags, duration):
    return ('#PVF_File\n[type]\n\tchange status\n[duration]\n\t' + str(duration) +
            '\n[buff]\n\t1\n[max overlap]\n\t1\n[create limit count]\n\t1\n'
            '[renewal appendage]\n\t1\n[string data]\n' +
            ''.join('\t`' + name + '`\n' for name in names) + '[/string data]\n[int data]\n\t' +
            '\t'.join(map(str, flags)) + '\n[/int data]\n[float data]\n\t' +
            '\t'.join(f'{number:.1f}' for number in amounts) + '\n[/float data]\n')


def payloads():
    result = {CRITICAL: change_status(['physical critical hit rate', 'magical critical hit rate'],
                                      [15, 15], [0, 0], 30000),
              PULSE: ('#PVF_File\n[type]\n\tdummy\n[duration]\n\t500\n[buff]\n\t0\n'
                      '[max overlap]\n\t1\n[create limit count]\n\t1\n[renewal appendage]\n\t1\n')}
    names = ['equipment physical attack', 'equipment magical attack', 'separate attack']
    for index in range(10):
        result[FIRST_STAGE + index] = change_status(names, [3 * (index + 1)] * 3, [1, 1, 1], 30000)
    return result


def register(raw, entries):
    text = raw.decode('utf-8-sig').replace('\r\n', '\n')
    known = {int(number): path.strip().replace('\\', '/') for number, path in
             re.findall(r'(?m)^\s*(\d+)\s*\n\s*([^\s\[\]]+)\s*$', text)}
    for identity, path in entries:
        if identity in known and known[identity].lower() != path.lower():
            raise ValueError(f'Appendage {identity} is already owned by {known[identity]}')
        if identity not in known:
            text = text.rstrip('\n') + f'\n\t{identity}\n\t{path}\n'
    return text


def apply(root, work):
    script = root / 'script'
    desired = {}
    for rel, author in ((NECK, neck), (WRIST, wrist), (RING, ring), (SET, set_item)):
        text = (script / rel).read_text(encoding='utf-8-sig').replace('\r\n', '\n')
        desired[rel] = author(text)
    entries = []
    for identity, text in payloads().items():
        rel = f'appendage/equipment/local_radiant_glory/{identity}.apd'
        desired[rel] = text
        entries.append((identity, rel))
    desired['list/appendage.lst'] = register((script / 'list/appendage.lst').read_bytes(), entries)
    planned = []
    for rel, text in sorted(desired.items()):
        target = script / rel
        before = target.read_bytes() if target.exists() else None
        if before is not None and b'\r\n' in before:
            text = text.replace('\n', '\r\n')
        after = (b'\xef\xbb\xbf' if before is not None and before.startswith(b'\xef\xbb\xbf') else b'') + text.encode('utf8')
        if '/local_radiant_glory/' in rel and before is not None and before != after:
            raise ValueError('Existing private payload differs: ' + rel)
        if before != after:
            planned.append((rel, target, before, after))
    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'script-before.zip', 'a', zipfile.ZIP_DEFLATED) as archive:
        saved = set(archive.namelist())
        for rel, target, before, after in planned:
            if before is not None and rel not in saved:
                archive.writestr(rel, before)
            if (target.read_bytes() if target.exists() else None) != before:
                raise ValueError('Concurrent script change: ' + rel)
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(after)
    (work / 'paths.txt').write_text(''.join(rel + '\n' for rel, *_ in planned), encoding='utf8')
    print(f'Applied {len(planned)} script entries; explicit list: {work / "paths.txt"}')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
