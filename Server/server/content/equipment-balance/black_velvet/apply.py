"""Author the approved Black Velvet set without replacing its native auras."""
from decimal import Decimal, ROUND_HALF_UP
from pathlib import Path
import argparse
import re
import zipfile

ROOT = Path(__file__).resolve().parents[5]
FILES = {
    'coat': 'equipment/character/common/jacket/cloth/100050207.equ',
    'pants': 'equipment/character/common/pants/cloth/100100139.equ',
    'shoes': 'equipment/character/common/shoes/cloth/100250114.equ',
}
SET = 'equipment/character/partset2/set_item_11200.equ'
FIRST = {'coat': 963240, 'pants': 963250, 'shoes': 963260}
MARKER = 963270
TEXT = {
    'coat': '生命值越低，物理、魔法、独立攻击力越高\\n生命值为10%%时达到最大效果，物理、魔法、独立攻击力+25%%',
    'pants': '生命值越低，受到的伤害越少\\n生命值为10%%时达到最大效果，受到的伤害-50%%',
    'shoes': '生命值越低，攻击速度、施放速度、移动速度越快\\n生命值为10%%时达到最大效果，攻击速度、施放速度、移动速度+35%%',
}
SET_TEXT = ('生命值在30%%及以下时，本套装备中随生命值降低而增强的效果达到最大值\\n'
            '生命值高于30%%时，每秒消耗3%%的最大生命值，恢复3%%的最大魔法值\\n'
            '生命值在30%%及以下时，每秒恢复1%%的最大生命值')


def half_up(value, places=1):
    return float((Decimal(str(value)) * places).quantize(Decimal('1'), rounding=ROUND_HALF_UP) / places)


def tag(name, *values):
    return '[' + name + ']\n' + ''.join('\t' + str(v) + '\n' for v in values)


def block(condition, action):
    return '[if]\n' + condition + '[/if]\n[then]\n' + tag('target', 'myself', -1) + action + '[/then]\n'


def hp(op, value):
    return tag('stat change', 'hp', op, '%', value)


def apply_stage(ids, stage):
    return (''.join(tag('remove appendage', ident) for ident in ids if ident != ids[stage]) +
            tag('equipment duration', 650) + tag('appendage', ids[stage]))


def effects(key):
    ids = list(range(FIRST[key], FIRST[key] + 10))
    result = ''
    for stage in range(10):
        condition = tag('time', '200\t1\t0') + hp('>', stage * 10) + hp('<=', (stage + 1) * 10)
        if stage < 3:
            condition += tag('not my appendage', MARKER)
        result += block(condition, apply_stage(ids, stage))
    # At exactly 30% the complete three-piece set supplies the maximum tier.
    condition = tag('time', '200\t1\t0') + hp('>', 0) + hp('<=', 30) + tag('my appendage', MARKER)
    return result + block(condition, apply_stage(ids, 0))


def equipment(source, key):
    text = source.replace('\r\n', '\n')
    old = '[basic explain]\n\t``\n'
    new = '[basic explain]\n\t`' + TEXT[key] + '`\n'
    if old in text:
        text = text.replace(old, new, 1)
    elif new not in text:
        raise ValueError('Unexpected existing equipment description: ' + key)
    effect = effects(key)
    if effect not in text:
        if '[if]\n' in text or text.count('[create random option]\n') != 3:
            raise ValueError('Unexpected existing equipment effects: ' + key)
        text = text.replace('[create random option]\n', effect + '[create random option]\n', 1)
    return text


def set_item(source):
    out = '#PVF_File\n[piece set ability]\n\t3\n'
    out += block(tag('time', '200\t1\t0'), tag('equipment duration', 650) + tag('appendage', MARKER))
    out += block(tag('time', '1000\t1\t1000') + hp('>', 30),
                 tag('restore', 'hp', '%', '-3\t0') + tag('restore', 'mp', '%', '3\t0'))
    out += block(tag('time', '1000\t1\t1000') + hp('<=', 30), tag('restore', 'hp', '%', '1\t0'))
    out += tag('parameter basic explain', '`' + SET_TEXT + '`')
    out += tag('parameter detail explain', '`' + SET_TEXT + '`') + '[/piece set ability]\n'
    normalized = source.replace('\r\n', '\n')
    if normalized != out and not all(x in normalized for x in ('[piece set ability]\n\t3\n', '[consume item]\n\t3033\t1\n', '[appendage]\n\t294\n')):
        raise ValueError('Unexpected existing three-piece effect')
    return out


def status(names, values, flags):
    return ('#PVF_File\n' + tag('type', 'change status') + tag('duration', 650) + tag('buff', 0) +
            tag('max overlap', 1) + tag('create limit count', 1) + tag('renewal appendage', 1) +
            '[string data]\n' + ''.join('\t`' + name + '`\n' for name in names) + '[/string data]\n' +
            '[int data]\n\t' + '\t'.join(map(str, flags)) + '\n[/int data]\n' +
            '[float data]\n\t' + '\t'.join(f'{v:.1f}' for v in values) + '\n[/float data]\n')


def payloads():
    result = {MARKER: ('#PVF_File\n' + tag('type', 'dummy') + tag('duration', 650) + tag('buff', 0) +
                       tag('max overlap', 1) + tag('create limit count', 1) + tag('renewal appendage', 1))}
    specs = {
        'coat': (('equipment physical attack', 'equipment magical attack', 'separate attack'), 25, (1, 1, 1)),
        'pants': (('physical damage reduce percent', 'magical damage reduce percent'), 50, (1, 1)),
        'shoes': (('attack speed', 'cast speed', 'move speed'), 35, (0, 0, 0)),
    }
    for key, (names, maximum, flags) in specs.items():
        for stage in range(10):
            value = maximum * (9 - stage) / 9
            value = half_up(value, 2) * 10 if key == 'shoes' else half_up(value)
            result[FIRST[key] + stage] = status(names, [value] * len(names), flags)
    return result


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
    desired[SET] = set_item((script / SET).read_text(encoding='utf-8-sig'))
    entries = []
    for identity, body in payloads().items():
        rel = f'appendage/equipment/local_black_velvet/{identity}.apd'
        entries.append((identity, rel))
        desired[rel] = body
    desired['list/appendage.lst'] = register((script / 'list/appendage.lst').read_bytes(), entries)
    pending = []
    for rel, text in sorted(desired.items()):
        target = script / rel
        before = target.read_bytes() if target.exists() else None
        if before is not None and b'\r\n' in before:
            text = text.replace('\n', '\r\n')
        after = (b'\xef\xbb\xbf' if before is not None and before.startswith(b'\xef\xbb\xbf') else b'') + text.encode('utf8')
        if '/local_black_velvet/' in rel and before is not None and before != after:
            raise ValueError('Existing private payload differs: ' + rel)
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
    print(f'Applied {len(pending)} script entries.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
