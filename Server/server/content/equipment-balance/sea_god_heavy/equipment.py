"""Apply the approved five Sea God's Curse heavy-armor individual effects."""
from pathlib import Path
import argparse
import re
import zipfile

ROOT = Path(__file__).resolve().parents[5]
FILES = {
    'coat': 'equipment/character/common/jacket/harmor/100080143.equ',
    'pants': 'equipment/character/common/pants/harmor/100130137.equ',
    'shoulder': 'equipment/character/common/shoulder/harmor/100180127.equ',
    'belt': 'equipment/character/common/belt/harmor/100230127.equ',
    'shoes': 'equipment/character/common/shoes/harmor/100280114.equ',
}
APD = {'coat': 963280, 'pants': 963281, 'shoulder': 963282, 'shoes': 963283}
TEXT = {
    'coat': '攻击时，有10%%的几率使冰属性强化+25，持续10秒（冷却时间5秒）',
    'pants': '攻击诅咒状态的敌人时，冰属性强化+15，持续10秒',
    'shoulder': '攻击诅咒状态的敌人时，物理、魔法暴击率+10%%，持续5秒',
    'belt': '攻击诅咒状态的敌人时，恢复2%%的最大魔法值（冷却时间5秒）',
    'shoes': '攻击诅咒状态的敌人时，攻击速度、施放速度、移动速度+15%%，持续5秒',
}


def tag(name, *values):
    return '[' + name + ']\n' + ''.join('\t' + str(value) + '\n' for value in values)


def effect(key):
    condition = tag('attack success', 1)
    if key != 'coat':
        condition += tag('target active status', 'curse')
    if key in ('coat', 'belt'):
        condition += tag('cooltime', 5000)
    action = tag('target', 'myself', -1)
    if key == 'coat':
        action += tag('probability', 10)
    if key == 'belt':
        action += tag('restore', 'mp', '%', '2\t0')
    else:
        duration = 10000 if key in ('coat', 'pants') else 5000
        action += tag('equipment duration', duration) + tag('appendage', APD[key])
    return '[if]\n' + condition + '[/if]\n[then]\n' + action + '[/then]\n'


def equipment(source, key):
    source = source.replace('\r\n', '\n')
    if '[part set index]\n\t12404\n' not in source:
        raise ValueError('The equipment no longer belongs to the approved heavy set: ' + key)
    new = effect(key)
    old_blocks = list(re.finditer(r'(?ms)^\[if\]\n.*?^\[/then\]\n', source))
    if len(old_blocks) > 1:
        raise ValueError('Unexpected additional equipment effects: ' + key)
    if old_blocks and old_blocks[0][0] != new:
        block = old_blocks[0][0]
        if key == 'pants' or '[attack success]\n\t1\n' not in block:
            raise ValueError('Unexpected previous equipment effect: ' + key)
        source = source[:old_blocks[0].start()] + new + source[old_blocks[0].end():]
    elif not old_blocks:
        marker = '[create random option]\n'
        if source.count(marker) != 3:
            raise ValueError('Unexpected random-option layout: ' + key)
        source = source.replace(marker, new + marker, 1)
    for name in ('basic explain', 'detail explain'):
        pattern = r'(?m)^\[' + name + r'\]\n[ \t]*`[^`]*`\n'
        replacement = '[' + name + ']\n\t`' + TEXT[key] + '`\n'
        if re.search(pattern, source):
            source = re.sub(pattern, lambda _: replacement, source, count=1)
        elif name == 'basic explain':
            raise ValueError('Existing basic explanation is missing: ' + key)
    return source


def status(names, values, flags, duration):
    return ('#PVF_File\n' + tag('type', 'change status') + tag('duration', duration) +
            tag('buff', 1) + tag('max overlap', 1) + tag('create limit count', 1) +
            tag('renewal appendage', 1) + '[string data]\n' +
            ''.join('\t`' + name + '`\n' for name in names) + '[/string data]\n' +
            '[int data]\n\t' + '\t'.join(map(str, flags)) + '\n[/int data]\n' +
            '[float data]\n\t' + '\t'.join(f'{value:.1f}' for value in values) + '\n[/float data]\n')


def payloads():
    return {
        APD['coat']: status(('water attack',), (25,), (0,), 10000),
        APD['pants']: status(('water attack',), (15,), (0,), 10000),
        APD['shoulder']: status(('physical critical hit rate', 'magical critical hit rate'), (10, 10), (0, 0), 5000),
        APD['shoes']: status(('attack speed', 'cast speed', 'move speed'), (150, 150, 150), (0, 0, 0), 5000),
    }


def register(raw, entries):
    text = raw.decode('utf-8-sig').replace('\r\n', '\n')
    known = {int(n): path.strip().replace('\\', '/') for n, path in
             re.findall(r'(?m)^\s*(\d+)\s*\n\s*([^\s\[\]]+)\s*$', text)}
    for identity, path in entries:
        if identity in known and known[identity].lower() != path.lower():
            raise ValueError(f'Appendage {identity} already belongs to {known[identity]}')
        if identity not in known:
            text = text.rstrip('\n') + f'\n\t{identity}\n\t{path}\n'
    return text


def apply(root, work):
    script = root / 'script'
    desired = {rel: equipment((script / rel).read_text(encoding='utf-8-sig'), key) for key, rel in FILES.items()}
    entries = []
    for identity, body in payloads().items():
        rel = f'appendage/equipment/local_sea_god_heavy/{identity}.apd'
        desired[rel] = body
        entries.append((identity, rel))
    desired['list/appendage.lst'] = register((script / 'list/appendage.lst').read_bytes(), entries)
    pending = []
    for rel, value in sorted(desired.items()):
        target = script / rel
        before = target.read_bytes() if target.exists() else None
        if before and b'\r\n' in before:
            value = value.replace('\n', '\r\n')
        after = (b'\xef\xbb\xbf' if before and before.startswith(b'\xef\xbb\xbf') else b'') + value.encode('utf8')
        if '/local_sea_god_heavy/' in rel and before is not None and before != after:
            raise ValueError('Existing private status differs: ' + rel)
        if before != after:
            pending.append((rel, target, before, after))
    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'script-before.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
        for rel, target, before, after in pending:
            if before is not None:
                archive.writestr(rel, before)
            if (target.read_bytes() if target.exists() else None) != before:
                raise ValueError('Concurrent script change: ' + rel)
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(after)
    (work / 'paths.txt').write_text(''.join(rel + '\n' for rel, *_ in pending), encoding='utf8')
    print(f'Applied {len(pending)} Sea God heavy-armor script entries.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
