"""Move the G-2 level-25 option off the native -1/u16 sentinel.

Only this identity, its registry/COS rows and the client growth header are
owned here. Do not regenerate the pool or add a runtime legacy alias.
"""
import argparse
import json
import re
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / 'script'
OLD = 65535
NEW = 49323
FAMILY = 'flow_atgunner_80'


def run(work):
    work.mkdir(parents=True, exist_ok=True)
    design_path = HERE / 'design.json'
    before = {design_path: design_path.read_bytes()}
    design = json.loads(before[design_path].decode('utf-8-sig'))
    family = design['growth']['families'][FAMILY]
    if family['ids'][-1] == NEW:
        print('reserved-native-id: already applied')
        return
    if family['ids'][-1] != OLD:
        raise ValueError('G-2 level-25 identity changed; merge current design first')
    for name in ('newrandomoption.lst', 'localcustomoptions.cos', 'buffswap.cos'):
        text = (SCRIPT / 'etc/newrandomoption' / name).read_text('utf-8-sig')
        if re.search(r'(?<!\d)' + str(NEW) + r'(?!\d)', text):
            raise ValueError(f'{NEW} already occupied in {name}')
    used = {ident for spec in design['growth']['families'].values() for ident in spec['ids']}
    used.update(int(row['id']) for row in design['definitions'])
    used.update(map(int, design['growth'].get('legacy_aliases', {})))
    if NEW in used:
        raise ValueError(f'{NEW} already occupied in design')
    family['ids'][-1] = NEW
    changes = {design_path: (json.dumps(design, ensure_ascii=False, indent=2) + '\n').encode('utf-8')}
    registry = SCRIPT / 'etc/newrandomoption/newrandomoption.lst'
    cos = SCRIPT / 'etc/newrandomoption/localcustomoptions.cos'
    header = ROOT / '补丁合集/tooltip90/custom_option_data.h'
    old_etc = SCRIPT / f'etc/newrandomoption/local/option_{OLD}.etc'
    new_etc = SCRIPT / f'etc/newrandomoption/local/option_{NEW}.etc'
    for path in (registry, cos, header):
        before[path] = path.read_bytes()
    text, n = re.subn(r'(?m)^(\s*)65535[ \t]*\r?\n[ \t]*local/option_65535\.etc[ \t]*$',
                      lambda m: m[1] + f'{NEW}\n\tlocal/option_{NEW}.etc', before[registry].decode('utf-8-sig'))
    if n != 1:
        raise ValueError('expected one reserved registry row')
    changes[registry] = text.encode('utf-8-sig')
    text, n = re.subn(r'(`' + FAMILY + r'`[^\r\n]*\t)65535(?=[ \t]*\r?$)',
                      lambda m: m[1] + str(NEW), before[cos].decode('utf-8-sig'), flags=re.M)
    if n != 1:
        raise ValueError('expected one G-2 growth row')
    changes[cos] = text.encode('utf-8-sig')
    text = before[header].decode('utf-8')
    match = re.search(r'(?m)^\{65535,(\d+),25\},\r?$', text)
    if not match:
        raise ValueError('expected one G-2 growth header row')
    moved = f'{{{NEW},{match[1]},25}},'
    text = text[:match.start()] + text[match.end():]
    rows = list(re.finditer(r'(?m)^\{(\d+),\d+,\d+\},\r?$', text))
    insert = next(row.start() for row in rows if int(row[1]) > NEW)
    changes[header] = (text[:insert] + moved + '\n' + text[insert:]).encode('utf-8')
    if new_etc.exists():
        raise ValueError('target ETC already exists; merge it explicitly')
    changes[new_etc] = old_etc.read_bytes()
    for path, value in changes.items():
        relative = path.relative_to(ROOT)
        if path in before:
            saved = work / 'before' / relative
            saved.parent.mkdir(parents=True, exist_ok=True)
            if not saved.exists():
                saved.write_bytes(before[path])
            if path.read_bytes() != before[path]:
                raise ValueError(f'concurrent change: {relative}')
        elif path.exists():
            raise ValueError(f'concurrent creation: {relative}')
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(value)
    paths = [path.relative_to(SCRIPT).as_posix() for path in changes if path.is_relative_to(SCRIPT)]
    (work / 'paths.txt').write_text('\n'.join(paths) + '\n', encoding='utf-8')
    print(f'reserved-native-id: {OLD} -> {NEW}; PVF modified=2 added=1')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--work', type=Path, required=True)
    run(parser.parse_args().work)
