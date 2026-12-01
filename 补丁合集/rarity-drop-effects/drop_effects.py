"""Install the native rarity fallback in the editable script source.

The archive is read and packed only by the official pvf-sync CLI.
"""
import argparse
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[2]
DATA = Path(__file__).resolve().parent / 'data'
TARGET = Path('etc/itemdropeffect.etc')
BLOCK = re.compile(r'\[item lv group\]\n.*?\[/item lv group\]\n?', re.S)
GROUP = re.compile(r'\[group\]\n.*?\[/group\]\n?', re.S)
EFFECT = re.compile(r'\[effect\]\n\t([^\n]+)\n\t(-?\d+)\n.*?\[/effect\]\n?', re.S)


def effects(text):
    result = {}
    for match in EFFECT.finditer(text):
        key = match[1], int(match[2])
        if key in result:
            raise ValueError(f'duplicate effect key: {key}')
        result[key] = match[0]
    return result


def make_source(before):
    blocks = list(BLOCK.finditer(before))
    if len(blocks) != 15:
        raise ValueError('unexpected item level group layout')
    equipment = [m for m in blocks if '[category]\n\tequipment\n' in m[0]]
    if len(equipment) != 14:
        raise ValueError('unexpected equipment group count')
    normal = equipment[0]
    if '[equipment group list]\n\t51\t52\t53\t54\t60\t61\t62\t63\t64\t69\n' not in normal[0]:
        raise ValueError('ordinary equipment rule differs from the recorded input')
    # Reuse the full 115 rarity sequence already assigned to primer equipment.
    templates = effects(equipment[1][0])
    if set(templates) != {(r, 0) for r in ('rare', 'unique', 'legendary', 'epic', 'primeval')}:
        raise ValueError('native 115 template does not match the recorded rarity set')
    templates['mythology', 0] = (
        '[effect]\n\tmythology\n\t0\n[appear]\n\t1\n'
        '\tCommon/CommonEffect/Animation/ItemdropEffect/Myth/Drop_Start_Lightbar.ani\n'
        '[loop]\n\t1\n'
        '\tCommon/CommonEffect/Animation/ItemdropEffect/Myth/SSRLoop_01.ani\n[/effect]\n'
    )
    order = ('rare', 'unique', 'legendary', 'epic', 'mythology', 'primeval')
    # The native classifier has a second unique selector and journal variants
    # selected from the same underlying rarity (6/4/8 -> 47/48/49).
    aliases = {'unique_lvacc': 'unique',
               'equipment set journal legendary': 'legendary',
               'equipment set journal epic': 'epic',
               'equipment set journal primeval': 'primeval'}
    generic = ('[item lv group]\n[category]\n\tequipment\n'
               '[equipment group list]\n[/equipment group list]\n[group]\n\t-1\t-1\n'
               + ''.join(templates[r, 0] for r in order)
               + ''.join(templates[r, 0].replace(f'\t{r}\n', f'\t{alias}\n', 1)
                         for alias, r in aliases.items())
               + '[/group]\n[/item lv group]\n')
    replacements = {normal.start(): generic}
    # Named equipment keeps its own 2025/2026 animations. Fill absent/empty
    # basic rarity entries, since a matching named group stops fallback search.
    for block in equipment[1:]:
        groups = list(GROUP.finditer(block[0]))
        if len(groups) != 1 or not groups[0][0].startswith('[group]\n\t-1\t-1\n'):
            raise ValueError('unexpected specialized level group')
        group = groups[0][0]
        present = effects(group)
        for rarity in order:
            key = rarity, 0
            if key not in present:
                group = group.replace('[/group]', templates[key] + '[/group]')
            elif not re.search(r'^\[(?:appear|appear normal)\]$', present[key], re.M):
                group = group.replace(present[key], templates[key], 1)
        present = effects(group)
        for alias, rarity in aliases.items():
            if (alias, 0) not in present:
                entry = present[rarity, 0].replace(f'\t{rarity}\n', f'\t{alias}\n', 1)
                group = group.replace('[/group]', entry + '[/group]')
        replacements[block.start()] = block[0].replace(groups[0][0], group, 1)
    result = before
    for block in reversed(blocks):
        if block.start() in replacements:
            result = result[:block.start()] + replacements[block.start()] + result[block.end():]
    # Stackables (currency, materials and the abyss carrier) are outside scope.
    assert list(BLOCK.finditer(result))[0][0] == blocks[0][0]
    return result


def verify_resources(root, source):
    paths = set()
    pending = [p.replace('\\\\', '/').lower() for p in re.findall(r'^\t([^\n]*\.ani)\s*$', source, re.M)]
    while pending:
        logical = pending.pop()
        if logical in paths:
            continue
        paths.add(logical)
        path = root / 'script' / logical
        if not path.is_file():
            raise ValueError(f'missing animation: {logical}')
        als = path.with_name(path.name + '.als')
        if als.is_file():
            text = als.read_text('utf-8-sig')
            for ref in re.findall(r'\[use animation\]\n\t([^\n]+)', text):
                ref = ref.replace('\\\\', '/')
                child = (Path(logical).parent / ref).as_posix().lower()
                pending.append(child)
    return len(paths)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=('apply', 'verify', 'restore'))
    parser.add_argument('--root', type=Path, default=ROOT)
    args = parser.parse_args()
    path = args.root / 'script' / TARGET
    before = (DATA / 'itemdropeffect.before.etc').read_bytes().decode('utf-8-sig').replace('\r\n', '\n')
    after = make_source(before)
    raw = path.read_bytes()
    current = raw.decode('utf-8-sig').replace('\r\n', '\n')
    target = before if args.mode == 'restore' else after
    if current not in (before, after):
        raise ValueError('source has independent edits; refusing to overwrite')
    if args.mode == 'verify' and current != after:
        raise ValueError('source is not installed')
    resources = verify_resources(args.root, target)
    changed = current != target
    if args.mode != 'verify' and changed:
        newline = '\r\n' if b'\r\n' in raw else '\n'
        encoding = 'utf-8-sig' if raw.startswith(b'\xef\xbb\xbf') else 'utf-8'
        path.write_bytes(target.replace('\n', newline).encode(encoding))
    assert path.read_bytes().decode('utf-8-sig').replace('\r\n', '\n') == target
    print(json.dumps({'mode': args.mode, 'changed': changed, 'file': str(path),
                      'equipment_blocks': 14, 'animation_closure_files': resources,
                      'archive_pack_required': args.mode != 'verify' and changed}, ensure_ascii=False))


if __name__ == '__main__':
    main()
