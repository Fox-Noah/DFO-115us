"""Replace fixed APD cooldown tiers with the equipment's rollable stat effect."""
import argparse
import gzip
import json
import re
from correct_equipment_effects import BASE, DESIGN
from generate import HERE, SCRIPT, TASK, read, line, tag, endpoints, TIME

WORK = TASK / '数值随机与显示纠正'
RECIPE = WORK / 'before.jsonl.gz'
SOURCE = 'equipment/character/common/jacket/plate/100090074.equ'


def prepare():
    WORK.mkdir(parents=True, exist_ok=True)
    if RECIPE.exists():
        raise RuntimeError('Use the saved exact recipe instead of preparing again.')
    design = json.loads(read(DESIGN))
    assert re.search(r'\[stat by condition\]\s*`?skill cool time`?\s*`?%`?\s*-12\b', read(SCRIPT / SOURCE))
    retired = [a for a in design['affixes'] if a['id'] in (178, 179, 180)]
    assert len(retired) == 3
    registry_path = BASE + 'randomoption.lst'
    registry = read(SCRIPT / registry_path)
    ids = {int(x) for x in re.findall(r'^\t(\d+)\s*$', registry, re.M)}
    option = next(i for i in range(1, 256) if i not in ids)
    path = BASE + f'options/local_seal_{option}.etc'
    assert not (SCRIPT / path).exists()
    def effect(value):
        return tag('stat by condition', 'skill cool time') + line('%') + line(value)
    text = '#PVF_File\n[dungeon]\n' + tag('option', option)
    for level in (1, 5, *range(10, 201, 5)):
        text += tag('level', level) + endpoints(TIME, effect(-1), effect(-6)) + '[/level]\n'
    edits = {path: text, registry_path: registry + line(option) + line(path[len(BASE):])}
    group_path = BASE + 'optiongrouping.etc'
    groups, removed = re.subn(r'^\t(?:178|179|180)\t\d+\r?\n', '', read(SCRIPT / group_path), flags=re.M)
    assert removed == 6 and groups.count('[/option group]') == 2
    edits[group_path] = groups.replace('[/option group]', line(option, 75) + '[/option group]')
    overall_path = BASE + 'randomizedoptionoverall2.etc'
    overall = read(SCRIPT / overall_path)
    postfix = line(option) + ''.join(line(f'`[技能冷却缩短 : {q}]`') for q in ['C', 'B', 'A', 'S'] * 2)
    overall = overall.replace('[/postfix]', postfix + '[/postfix]')
    for name in ('unable to modify postfix grade', 'gradeless postfix'):
        m = re.search(r'(\[' + name + r'\])(.*?)(\[/' + name + r'\])', overall, re.S)
        assert m
        values = [int(x) for x in re.findall(r'-?\d+', m[2])]
        overall = overall[:m.start(2)] + '\n' + line(*(v for v in values if v != option)) + overall[m.end(2):]
    edits[overall_path] = overall
    explain_path = BASE + 'optiontext.etc'
    explain = read(SCRIPT / explain_path)
    fallback = line(option) + line('`技能冷却缩短（数值随品质变化，按原生装备规则生效）`') * 2
    edits[explain_path] = explain.replace('[/option text]', fallback + '[/option text]')
    design['affixes'] = [a for a in design['affixes'] if a['id'] not in (178, 179, 180)]
    design['retired_affixes'] = retired
    design['affixes'].append(dict(id=option, name='技能冷却缩短', weight=75, weapon_only=False,
                                path=path, note='原生装备stat by condition / skill cool time；端点-1%至-6%，按实际插值显示；旧三档退出新池'))
    design['equipment_effect_contracts'].append(dict(id=option, effect='技能冷却缩短', source=SOURCE,
        payload='[stat by condition] skill cool time % amount', bounds=[-1, -6]))
    records = [dict(path=p, before=read(SCRIPT / p) if (SCRIPT / p).exists() else None, after=s) for p, s in edits.items()]
    with gzip.open(RECIPE, 'wt', encoding='utf-8') as f:
        for r in records:
            f.write(json.dumps(r, ensure_ascii=False) + '\n')
    (WORK / 'paths.txt').write_text(''.join(r['path'] + '\n' for r in records), encoding='utf-8')
    (WORK / 'design.before.json').write_bytes(DESIGN.read_bytes())
    (WORK / 'design.after.json').write_text(json.dumps(design, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(dict(files=len(records), added=1, affixes=len(design['affixes']), cooldown_id=option)))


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
    print('Applied native rollable cooldown; old three APD ids retained for saved gear only.')


if __name__ == '__main__':
    p = argparse.ArgumentParser()
    p.add_argument('mode', choices=('prepare', 'apply'))
    args = p.parse_args()
    prepare() if args.mode == 'prepare' else apply()
