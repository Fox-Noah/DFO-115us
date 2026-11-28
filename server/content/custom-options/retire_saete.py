"""Archive Saete sources, then retire its five families into native extra damage."""
from pathlib import Path
import argparse
import json
import re
import zipfile

import growth

ROOT = growth.ROOT
HERE = Path(__file__).resolve().parent
ARCHIVE = ROOT / 'Server/archive/saete-20261101'
FAMILIES = {'gbf_lightning_none': 'white', 'gbf_lightning_fire': 'element_white_fire',
            'gbf_lightning_water': 'element_white_water', 'gbf_lightning': 'element_white_light',
            'gbf_lightning_dark': 'element_white_dark'}
PRIVATE = 'passiveobject/equipmentpassiveobject/local_custom_options/saete_effects/'


def archive():
    target = ARCHIVE / 'sources.zip'
    if target.exists():
        raise FileExistsError('Saete archive already retained: ' + str(target))
    design = json.loads((HERE / 'design.json').read_text('utf8'))
    g = design['growth']
    ids = {i for f in FAMILIES for i in g['families'][f]['ids']}
    files = set()
    for directory in (ROOT / '补丁合集/saete-dynamic', ROOT / 'script' / PRIVATE):
        files.update(p for p in directory.rglob('*') if p.is_file() and
                     not any(v in p.parts for v in ('__pycache__', 'build', 'dist')) and
                     p.suffix.lower() not in ('.exe', '.dll', '.obj', '.pdb', '.pyc'))
    # OBJ here is a text passive-object script, not a compiler object file.
    files.update((ROOT / 'script' / PRIVATE).rglob('*.obj'))
    files.update(p for p in HERE.glob('*saete*') if p.is_file() and p != Path(__file__))
    files.update(HERE / p for p in ('growth.py', 'gbf.py', 'integer_effects.py', 'upgrade_25.py', 'README.md'))
    files.update(ROOT / p for p in ('补丁合集/tooltip90/Tooltip90.cpp',
                                  '补丁合集/tooltip90/epic_snowwolf_object.h',
                                  '补丁合集/gbf-damagefont/element_bridge.cpp',
                                  '知识区/维护记录/冴手动态特效_20261030/设计与状态.md'))
    files.update(ROOT / f'script/etc/newrandomoption/local/option_{i}.etc' for i in ids)
    metadata = {'date': '2026-11-01', 'reason': '用户因卡顿要求撤下，保留源码以供未来优化后使用',
                'families': {f: g['families'][f] for f in FAMILIES},
                'definitions': [d for d in design['definitions'] if d['family'] in FAMILIES],
                'damage_policy': g['saete_damage_policy'], 'legacy_aliases': g.get('legacy_aliases', {}),
                'replacement_families': FAMILIES, 'private_script_root': 'script/' + PRIVATE}
    ARCHIVE.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(target, 'w', zipfile.ZIP_DEFLATED) as z:
        manifest = []
        for path in sorted(files):
            data = path.read_bytes()
            rel = path.relative_to(ROOT).as_posix()
            z.writestr(rel, data)
            manifest.append({'path': rel, 'bytes': len(data)})
        for rel, selected in (('script/list/passiveobject.lst', set(range(9102010, 9102020))),
                              ('script/etc/newrandomoption/newrandomoption.lst', ids)):
            text = (ROOT / rel).read_text('utf-8-sig')
            chunks = [m[0] for m in re.finditer(r'(?m)^[ \t]*(\d+)[ \t]*\r?\n[^\r\n]+(?:\r?\n|$)', text)
                      if int(m[1]) in selected]
            z.writestr(rel + '.entries.txt', ''.join(chunks))
        z.writestr('design-saete.json', json.dumps(metadata, ensure_ascii=False, indent=2) + '\n')
        z.writestr('manifest.json', json.dumps(manifest, ensure_ascii=False, indent=2) + '\n')
    # This is archive content readback, not a program/runtime test.
    with zipfile.ZipFile(target) as z:
        for item in manifest:
            if z.read(item['path']) != (ROOT / item['path']).read_bytes():
                raise ValueError('Archive content differs: ' + item['path'])
    result = {'archive': str(target), 'files': len(files), 'bytes': target.stat().st_size,
              'private_scripts': sum(str(p).startswith(str(ROOT / 'script' / PRIVATE)) for p in files),
              'retained_options': len(ids)}
    (ARCHIVE / 'archive-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps(result, ensure_ascii=False))


def retire(work):
    if not (ARCHIVE / 'sources.zip').exists():
        raise FileNotFoundError('Archive Saete before retiring it')
    work = Path(work)
    work.mkdir(parents=True, exist_ok=True)
    path = HERE / 'design.json'
    original = path.read_bytes()
    design = json.loads(original)
    g = design['growth']
    replacements = {}
    for old, new in FAMILIES.items():
        if old in g['families']:
            replacements.update(zip(g['families'][old]['ids'], g['families'][new]['ids']))
    if not replacements:
        raise ValueError('Saete has already been retired; use the existing output manifest')
    aliases = {int(old): replacements.get(new, new) for old, new in g.get('legacy_aliases', {}).items()}
    aliases.update(replacements)
    g['legacy_aliases'] = {str(old): new for old, new in aliases.items()}
    for family in FAMILIES:
        del g['families'][family]
    g.pop('saete_damage_policy', None)
    g['families']['white']['name'] = '无之袭刃'
    design['definitions'] = [d for d in design['definitions'] if d['family'] not in FAMILIES]
    for row in design['definitions']:
        if row['family'] == 'white':
            row['name'] = '无之袭刃'
    design['retired_saete'] = {'date': '2026-11-01', 'archive': 'Server/archive/saete-20261101/sources.zip',
                               'replacements': FAMILIES, 'reason': 'performance; native extra damage replaces private objects'}
    changes = {}
    for old, new in replacements.items():
        changes[f'etc/newrandomoption/local/option_{old}.etc'] = (growth.SCRIPT / f'etc/newrandomoption/local/option_{new}.etc').read_bytes()
    registry = 'etc/newrandomoption/newrandomoption.lst'
    changes[registry] = growth.retire_registry_entries(growth.read(growth.SCRIPT / registry), set(aliases)).encode('utf-8-sig')
    objects = 'list/passiveobject.lst'
    text = growth.read(growth.SCRIPT / objects)
    text = re.sub(r'(?m)^[ \t]*(910201[0-9])[ \t]*\r?\n[ \t]*\S+\.obj[ \t]*(?:\r?\n|$)', '', text)
    changes[objects] = text.encode('utf-8-sig')
    changes['etc/newrandomoption/localcustomoptions.cos'] = growth.policy_source(design).encode('utf-8-sig')
    groups = growth.read(growth.SCRIPT / 'etc/newrandomoption/randomoptiondropgroup.etc')
    retired_heads = {metadata['ids'][0] for metadata in json.loads(zipfile.ZipFile(ARCHIVE / 'sources.zip').read('design-saete.json'))['families'].values()}
    for group in range(1001, 1013):
        pattern = r'(\[random option type group\]\s+' + str(group) + r'\s+)(.*?)(\[/random option type group\])'
        def trim(match):
            values = [int(v) for v in re.findall(r'\d+', match[2])]
            if len(values) % 2:
                raise ValueError('Unexpected random group pairs')
            kept = [(i, w) for i, w in zip(values[::2], values[1::2]) if i not in retired_heads]
            return match[1] + '\t'.join(str(v) for pair in kept for v in pair) + '\n' + match[3]
        groups, count = re.subn(pattern, trim, groups, flags=re.S)
        if count != 1:
            raise ValueError('Missing random option group')
    changes['etc/newrandomoption/randomoptiondropgroup.etc'] = groups.encode('utf-8-sig')
    changed = {p: b for p, b in changes.items() if (growth.SCRIPT / p).read_bytes() != b}
    baseline = work / 'before-retire-saete.zip'
    with zipfile.ZipFile(baseline, 'w', zipfile.ZIP_DEFLATED) as z:
        z.writestr('custom-option-design.json', original)
        for rel in changed:
            z.writestr(rel, (growth.SCRIPT / rel).read_bytes())
    for rel, data in changed.items():
        (growth.SCRIPT / rel).write_bytes(data)
    path.write_text(json.dumps(design, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    (ROOT / '补丁合集/tooltip90/custom_option_data.h').write_text(growth.header_source(design), encoding='utf8')
    (work / 'saete-paths.txt').write_text('\n'.join(sorted(changed)) + '\n', encoding='utf8')
    result = {'removed_families': 5, 'converted_identities': len(replacements), 'aliases': len(aliases),
              'remaining_families': len(g['families']), 'modified_scripts': len(changed)}
    (work / 'saete-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('action', choices=('archive', 'retire'))
    p.add_argument('--work', type=Path)
    args = p.parse_args()
    if args.action == 'archive':
        archive()
    else:
        if args.work is None:
            p.error('retire requires --work')
        retire(args.work)
