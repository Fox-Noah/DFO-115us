"""Add the approved HP-scaled, independently growing adrenaline affix."""
from pathlib import Path
import argparse
import json
import re
import zipfile

from author import tag
from gbf import Author, trigger
from growth import header_source, render
from precision import half
from skill_catalog import ROOT, SCRIPT, registry, text_cell

HERE = Path(__file__).resolve().parent
DESIGN = HERE / 'design.json'
FAMILY = 'adrenaline'
REGISTRY = 'etc/newrandomoption/newrandomoption.lst'
GROUPS = 'etc/newrandomoption/randomoptiondropgroup.etc'
POLICY = 'etc/newrandomoption/localcustomoptions.cos'
APPENDAGES = 'list/appendage.lst'
TOOLTIP = ROOT / '补丁合集/tooltip90'


def hp(op, value):
    return tag('stat change', 'hp', op, '%', value)


def build(author, level):
    maximum = level + 10
    ids = []
    for stage in range(10):
        speed = half(maximum * (9 - stage) / 9) * 10
        identity = author.apd(f'{FAMILY}_l{level}_hp{stage}', 'change status',
                              ('attack speed', 'cast speed', 'move speed'), (0, 0, 0),
                              (speed, speed, speed), duration=650,
                              extra='[new random option appendage]\n')
        ids.append(identity)
    body = ''
    for stage, identity in enumerate(ids):
        condition = tag('time', '200\t1\t0') + hp('>', stage * 10) + hp('<=', (stage + 1) * 10)
        action = ''.join(tag('remove appendage', other) for other in ids if other != identity)
        body += trigger(condition, action + tag('equipment duration', 650) + tag('appendage', identity))
    description = ('生命值越低，攻击速度、施放速度、移动速度越快\n'
                   f'生命值为10%时达到最大效果，攻击速度、施放速度、移动速度+{maximum}%')
    return dict(body=body, description=description)


def groups_with_family(source, identity):
    for group in range(1001, 1013):
        pattern = (r'(\[random option type group\]\s*\n[ \t]*' + str(group) +
                   r')([^\r\n]*)(\r?\n\[/random option type group\])')
        def add(match):
            tokens = match[2].split()
            if len(tokens) % 2:
                raise ValueError('Unexpected random-option group structure')
            if str(identity) not in tokens[::2]:
                return match[1] + match[2] + '\t' + str(identity) + '\t100' + match[3]
            return match[0]
        source, count = re.subn(pattern, add, source)
        if count != 1:
            raise ValueError('Missing random-option group ' + str(group))
    return source


def text_header(source, additions):
    match = re.search(r'(inline constexpr std::array<Entry,)(\d+)(> Entries=\{\{\n)(.*?)(\n\}\};)', source, re.S)
    if not match:
        raise ValueError('Missing custom-option text table')
    rows = match[4].splitlines()
    indexed = {}
    for row in rows:
        identity = re.match(r'^\{(\d+),L', row)
        if not identity:
            raise ValueError('Unexpected custom-option text row')
        indexed[int(identity[1])] = row
    for identity, description in additions:
        indexed[identity] = '{' + str(identity) + ',L' + json.dumps(description, ensure_ascii=False) + '},'
    body = '\n'.join(indexed[i] for i in sorted(indexed))
    return source[:match.start()] + match[1] + str(len(indexed)) + match[3] + body + match[5] + source[match.end():]


def encoded(text, before, new_bom=False):
    text = text.replace('\r\n', '\n')
    if before and b'\r\n' in before:
        text = text.replace('\n', '\r\n')
    return (b'\xef\xbb\xbf' if (before and before.startswith(b'\xef\xbb\xbf')) or (before is None and new_bom) else b'') + text.encode('utf8')


def apply(work):
    design_before = DESIGN.read_bytes()
    design = json.loads(design_before)
    author = Author(design)
    specs = design['growth']['families']
    ids = specs[FAMILY]['ids'] if FAMILY in specs else [next(author.free) for _ in range(25)]
    if len(ids) != 25:
        raise ValueError('Unexpected adrenaline growth length')
    levels = [build(author, level) for level in range(1, 26)]
    specs[FAMILY] = dict(name='肾上腺素', ids=ids, weight=100, job='all', growtypes=255,
                         category='utility', draw_enabled=True, levels=levels,
                         allowed_costs=[], domain='hp-speed')
    design['definitions'] = [row for row in design['definitions'] if row['family'] != FAMILY]
    for tier, level in enumerate((1, 8, 15), 1):
        design['definitions'].append(dict(family=FAMILY, name='肾上腺素', id=ids[level-1], tier=tier,
                                           weight=100, job='all', growtypes=255, category='utility',
                                           body=levels[level-1]['body'], description=levels[level-1]['description'],
                                           sources=[], capability='native-combination'))
    if 'growth_family_count' in design:
        design['growth_family_count'] = len(specs)
    rendered = list(render(design, {FAMILY}))
    changes = {f'etc/newrandomoption/local/option_{identity}.etc': source
               for identity, _, _, _, _, source in rendered}
    entries = [(entry['id'], entry['path']) for key, entry in design['appendages'].items()
               if key.startswith(FAMILY + '_l')]
    for key, entry in design['appendages'].items():
        if key.startswith(FAMILY + '_l'):
            changes[entry['path']] = entry['source']
    registered = {i for i, _ in registry(SCRIPT / REGISTRY, 'etc')}
    source = (SCRIPT / REGISTRY).read_text('utf-8-sig').rstrip() + '\n'
    source += ''.join(f'\t{i}\n\tlocal/option_{i}.etc\n' for i in ids if i not in registered)
    changes[REGISTRY] = source
    registered_apds = dict(registry(SCRIPT / APPENDAGES, 'apd'))
    source = (SCRIPT / APPENDAGES).read_text('utf-8-sig').rstrip() + '\n'
    for identity, path in sorted(entries):
        if identity in registered_apds and registered_apds[identity] != path.lower():
            raise ValueError(f'Appendage {identity} is already owned by {registered_apds[identity]}')
        if identity not in registered_apds:
            source += f'\t{identity}\n\t{path}\n'
    changes[APPENDAGES] = source
    changes[GROUPS] = groups_with_family((SCRIPT / GROUPS).read_text('utf-8-sig'), ids[0])
    source = (SCRIPT / POLICY).read_text('utf-8-sig').rstrip() + '\n'
    if '`' + FAMILY + '`' not in source:
        source += ('[option policy]\n\t' + str(ids[0]) + '\t`all`\t255\t`' + FAMILY + '`\t`utility`\n[/option policy]\n'
                   '[option growth family]\n\t`' + FAMILY + '`\t' + '\t'.join(map(str, ids)) + '\n[/option growth family]\n')
    changes[POLICY] = source
    descriptions = []
    for identity, _, _, _, _, source in rendered:
        cell = re.search(r'\[basic explain\]\s*(`(?:\\.|[^`\\])*`)', source)
        if not cell:
            raise ValueError('Missing adrenaline explanation')
        descriptions.append((identity, text_cell(cell[1], {}, 12).replace('%%', '%')))
    text_path = TOOLTIP / 'custom_option_text_data.h'
    text_before = text_path.read_bytes()
    text_after = text_header(text_before.decode('utf-8-sig').replace('\r\n', '\n'), descriptions)
    writes = {SCRIPT / rel: content for rel, content in changes.items()}
    writes[DESIGN] = json.dumps(design, ensure_ascii=False, indent=2) + '\n'
    writes[TOOLTIP / 'custom_option_data.h'] = header_source(design)
    writes[text_path] = text_after
    pending = []
    for path, value in writes.items():
        before = path.read_bytes() if path.is_file() else None
        after = encoded(value, before, new_bom=path.is_relative_to(SCRIPT))
        if before != after:
            pending.append((path, before, after))
    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'before-content.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
        for path, before, _ in pending:
            if before is not None:
                archive.writestr(path.relative_to(ROOT).as_posix(), before)
    if DESIGN.read_bytes() != design_before:
        raise RuntimeError('Shared custom-option design changed during generation')
    for path, before, _ in pending:
        if (path.read_bytes() if path.is_file() else None) != before:
            raise RuntimeError('Shared source changed during generation: ' + str(path))
    for path, _, after in pending:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(after)
    paths = [path.relative_to(SCRIPT).as_posix() for path, _, _ in pending if path.is_relative_to(SCRIPT)]
    (work / 'paths.txt').write_text(''.join(path + '\n' for path in paths), encoding='utf8')
    print(json.dumps(dict(family=FAMILY, ids=ids, appendages=len(entries), script_paths=len(paths)), ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.work.resolve())
