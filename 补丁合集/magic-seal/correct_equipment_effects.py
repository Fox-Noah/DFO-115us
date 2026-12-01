"""Extend the existing seal pool with the equipment's native final-damage effect.

This is a guarded content migration, not a separate damage formula. The source
equipment and native option templates are recorded in the formal design.
"""
import argparse
import gzip
import json
import re
from generate import HERE, ROOT, SCRIPT, TASK, read, line, tag, endpoints, TIME

WORK = TASK / '原生装备效果纠正'
RECIPE = WORK / 'before.jsonl.gz'
DESIGN = HERE / 'design.json'
BASE = 'etc/randomoption/'
SOURCE = 'equipment/character/common/support/100344527.equ'


def prepare():
    WORK.mkdir(parents=True, exist_ok=True)
    if RECIPE.exists():
        raise RuntimeError('Use the saved migration recipe; do not prepare twice.')
    design = json.loads(read(DESIGN))
    assert not any(a['name'] == '最终伤害' for a in design['affixes'])
    # User excludes the default SBR tag. Existing APD-backed skill attack stays
    # in place; this migration must not replace it with either direct tag.
    forbidden = ('[skill bonus rate]', '[skill attack bonus rate]')
    for affix in design['affixes']:
        current = read(SCRIPT / affix['path'])
        assert not any(t in current for t in forbidden), affix['path']
    # Read the actual equipment effect, preserving its native selector/unit.
    source = read(SCRIPT / SOURCE)
    assert re.search(r'\[stat by condition\]\s*`?all attack bonus rate`?\s*`?%`?\s*20\b', source)
    registry_path = BASE + 'randomoption.lst'
    registry = read(SCRIPT / registry_path)
    ids = {int(x) for x in re.findall(r'^\t(\d+)\s*$', registry, re.M)}
    option = next(i for i in range(1, 256) if i not in ids)
    path = BASE + f'options/local_seal_{option}.etc'
    assert not (SCRIPT / path).exists()
    def effect(n):
        return tag('stat by condition', 'all attack bonus rate') + line('%') + line(n)
    text = '#PVF_File\n[dungeon]\n' + tag('option', option)
    for level in (1, 5, *range(10, 201, 5)):
        text += tag('level', level) + endpoints(TIME, effect(1), effect(5)) + '[/level]\n'
    edits = {path: text, registry_path: registry + line(option) + line(path[len(BASE):])}
    group_path = BASE + 'optiongrouping.etc'
    groups = read(SCRIPT / group_path)
    assert groups.count('[/option group]') == 2
    edits[group_path] = groups.replace('[/option group]', line(option, 55) + '[/option group]')
    overall_path = BASE + 'randomizedoptionoverall2.etc'
    overall = read(SCRIPT / overall_path)
    assert overall.count('[/postfix]') == 1
    postfix = line(option) + ''.join(line(f'`[最终伤害 : {q}]`') for q in ['C', 'B', 'A', 'S'] * 2)
    overall = overall.replace('[/postfix]', postfix + '[/postfix]')
    for name in ('unable to modify postfix grade', 'gradeless postfix'):
        pattern = r'(\[' + name + r'\])(.*?)(\[/' + name + r'\])'
        m = re.search(pattern, overall, re.S)
        assert m
        values = [int(x) for x in re.findall(r'-?\d+', m[2])]
        overall = overall[:m.start(2)] + '\n' + line(*(v for v in values if v != option)) + overall[m.end(2):]
    edits[overall_path] = overall
    explain_path = BASE + 'optiontext.etc'
    explain = read(SCRIPT / explain_path)
    assert explain.count('[/option text]') == 1
    fallback = line(option) + line('`最终伤害（数值随品质变化，按原生装备规则生效）`') * 2
    edits[explain_path] = explain.replace('[/option text]', fallback + '[/option text]')
    design['affixes'].append(dict(id=option, name='最终伤害', weight=55, weapon_only=False,
                                path=path, note='现役装备原生stat by condition / all attack bonus rate；1～5%，沿用原生叠加规则'))
    design['unsupported'] = [s for s in design['unsupported'] if '最终伤害' not in s]
    design['excluded_direct_tags'] = list(forbidden)
    design['equipment_effect_contracts'] = [
        dict(id=64, effect='伤害增加（黄字）', source='equipment/character/common/title/100330105.equ',
             payload='[unique increase damage] 0 % amount', bounds=[1, 5]),
        dict(id=66, effect='附加伤害（白字）', source='equipment/character/common/dfo/snorkel_1.equ',
             payload='[add absolute damage buff] -1 all % amount', bounds=[1, 5]),
        dict(id=204, effect='暴击伤害增加（暴伤）', source='native randomoptions_204_critical.etc',
             payload='[unique increase critical damage] -1 % amount', bounds=[2, 7]),
        dict(id=181, effect='技能攻击力（技攻）', source='appendage/creature/creature_1_skillattack_30.apd',
             payload='native skill attack bonus rate appendage with int-data control', bounds=[1, 4]),
        dict(id=option, effect='最终伤害', source=SOURCE,
             payload='[stat by condition] all attack bonus rate % amount', bounds=[1, 5]),
    ]
    records = [dict(path=p, before=read(SCRIPT / p) if (SCRIPT / p).exists() else None, after=s)
               for p, s in edits.items()]
    with gzip.open(RECIPE, 'wt', encoding='utf-8') as f:
        for r in records:
            f.write(json.dumps(r, ensure_ascii=False) + '\n')
    (WORK / 'paths.txt').write_text(''.join(r['path'] + '\n' for r in records), encoding='utf-8')
    (WORK / 'design.before.json').write_bytes(DESIGN.read_bytes())
    (WORK / 'design.after.json').write_text(json.dumps(design, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(dict(files=len(records), added=1, affixes=len(design['affixes']), final_damage_id=option)))


def apply():
    with gzip.open(RECIPE, 'rt', encoding='utf-8') as f:
        records = [json.loads(s) for s in f]
    for r in records:
        p = SCRIPT / r['path']
        assert (read(p) if p.exists() else None) in (r['before'], r['after']), r['path']
    before, after = (WORK / 'design.before.json').read_bytes(), (WORK / 'design.after.json').read_bytes()
    assert DESIGN.read_bytes() in (before, after)
    for r in records:
        p = SCRIPT / r['path']
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_bytes(r['after'].encode('utf-8'))
    DESIGN.write_bytes(after)
    print('Applied native equipment effect migration; pack the explicit paths next.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('mode', choices=('prepare', 'apply'))
    args = parser.parse_args()
    prepare() if args.mode == 'prepare' else apply()
