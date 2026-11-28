"""Reauthor existing families as benefits, using their verified native bindings."""
from collections import defaultdict
from copy import deepcopy
from pathlib import Path
import argparse
import json
import re
from author import combat, damage_range, cooldown_range, skill_damage, skill_cooldown
from growth import run
from skill_catalog import TASK

HERE = Path(__file__).parent
WORK = TASK / '正向词条与原版图标'


def remove_legacy_damage_penalties(body):
    # The source equipment couples extra hits with negative damage columns.
    # Keep the extra-hit bindings, remove those entire parameter records.
    return re.sub(r'\t\[[^\]\n]+\]\n\t\d+\n\t\[all\]\n\t\[(?:static|level)\]\n\t\d+\n\t[%+]\n\t-\d+(?:\.\d+)?\n', '', body)


def shape(option):
    match = re.search(r'\[skill data up\].*?\[/skill data up\]\n', option['body'], re.S)
    assert match, option['family']
    return remove_legacy_damage_penalties(match[0]) if option['family'].startswith('legacy_') else match[0]


def skill_identity(option):
    match = re.search(r'\[skill (?:index attack data rate|data up)\]\n[ \t]*(?:\[([^\]\n]+)\]|([^\n]+))\n[ \t]*(\d+)', option['body'])
    assert match, option['family']
    return (match[1] or match[2]).strip(), int(match[3])


def effect_lines(option):
    return re.sub(r'(?:该技能|「[^」]+」)?攻击力\s*-\d+%[。]?', '', option['description']).rstrip('，。\n')


def reauthor(design):
    if design.get('affix_policy',{}).get('explicit_costs_only'):
        return design
    if design.get('affix_policy', {}).get('bonuses_only'):
        if design['affix_policy']['revision'] < 2:
            for option in design['definitions']:
                if option['family'].startswith(('legacy_', 'flow_')):
                    option['body'] = remove_legacy_damage_penalties(option['body'])
            design['affix_policy']['revision'] = 2
        return design
    original = defaultdict(list)
    for d in design['definitions']:
        original[d['family']].append(deepcopy(d))
    for values in original.values():
        values.sort(key=lambda d: d['tier'])
    count_packages = {}
    for family, values in original.items():
        if family.startswith('legacy_shape_'):
            count_packages.setdefault(skill_identity(values[0]), values)
    for d in design['definitions']:
        family, tier = d['family'], d['tier']-1
        old = original[family][tier]
        kind = family.split('_')[0]
        if kind in ('charge', 'flow', 'area', 'focus', 'duration', 'tempo', 'volley', 'legacy'):
            job, skill = skill_identity(old)
            if kind == 'charge':
                attack = (18, 27, 38)[tier]
                d['body'] = skill_damage(job, skill, attack)
                d['description'] = f'技能攻击力 +{attack}%'
                area = original.get(f'area_{job.replace(" ", "")}_{skill}')
                if area:
                    d['body'] += shape(area[tier])
                    d['description'] += '\n'+effect_lines(area[tier]).rstrip('。')
                    d['sources'] = list(dict.fromkeys(d['sources']+area[tier]['sources']))
                d['name'] = '攻刃·'+design['growth']['families'][family]['name'].split('·', 1)[1]
            elif kind == 'flow':
                cooldown = (12, 18, 25)[tier]
                d['body'] = skill_cooldown(job, skill, cooldown)
                d['description'] = f'冷却时间 -{cooldown}%'
                packages = count_packages.get((job, skill))
                if packages:
                    d['body'] += shape(packages[tier])
                    d['description'] += '\n'+effect_lines(packages[tier])
                    d['sources'] = list(dict.fromkeys(d['sources']+packages[tier]['sources']))
            elif kind == 'focus':
                d['body'] = re.sub(r'(?m)^(\t)-(?=\d)', r'\1', old['body'])
                d['description'] = re.sub(r'-(?=\d+%)', '+', old['description'])
            elif kind in ('area', 'tempo'):
                attack = ((6, 10, 15) if kind == 'area' else (4, 7, 10))[tier]
                d['body'] = shape(old)+skill_damage(job, skill, attack)
                d['description'] = re.sub(r'攻击力\s*-\d+%', f'攻击力+{attack}%', old['description'])
            elif kind in ('duration', 'volley', 'legacy'):
                cooldown = ((3, 5, 8) if kind == 'legacy' else (5, 8, 12))[tier]
                d['body'] = shape(old)+skill_cooldown(job, skill, cooldown)
                # Area/duration use comma-separated prose; legacy packages use lines.
                d['description'] = re.sub(r'(?:该技能|「[^」]+」)?攻击力\s*-\d+%[。]?', '', old['description']).rstrip('，。\n')
                d['description'] += f'\n冷却时间 -{cooldown}%'
        elif kind in ('power', 'quick'):
            lo, hi = map(int, family.rsplit('_', 2)[1:])
            if kind == 'power':
                amount = (18, 27, 38)[tier]
                d['body'] = combat(damage_range(lo, hi, amount))
                d['description'] = f'{lo}～{hi}级技能攻击力 +{amount}%'
                d['name'] = f'攻刃·{lo}～{hi}'
            else:
                amount = (8, 12, 18)[tier]
                d['body'] = combat(cooldown_range(lo, hi, amount))
                d['description'] = f'{lo}～{hi}级技能冷却时间 -{amount}%'
                d['name'] = f'迅回·{lo}～{hi}'
        elif family == 'yellow_additive':
            d['name'] = '攻刃'
        elif family.startswith('native_'):
            code = int(family.split('_')[1])
            if code in (50039, 50040, 50041, 50042):
                d['body'] = d['body'].replace('[all activestatus resistance]\n\t-100\n', '')
                d['description'] = d['description'].split('\n')[0]
            elif code in (50135, 50136, 50137, 50138):
                d['body'] = d['body'][d['body'].index('[active status damage]'):]
                d['description'] = '\n'.join(line for line in d['description'].splitlines() if '所受伤害' not in line)
            elif code == 50104:
                d['body'] = d['body'].replace('[if]\n[time]\n\t500\t1\t0\n[/if]\n[then]\n[target]\n\tmyself\n\t-1\n[equipment duration]\n\t0\n[active status duration rate]\n\tall\n\t20\n[/then]\n', '')
                d['description'] = d['description'].replace('异常状态持续时间', '敌人的异常状态持续时间')
            elif code == 50181:
                d['body'] = d['body'].replace('[consume item]\n\t3037\t10\n', '')
                d['description'] = d['description'].replace('消耗10个无色小晶块， ', '')
        design['growth']['families'][family]['name'] = d['name']
    design['affix_policy'] = {'bonuses_only': True, 'revision': 2}
    return design


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    source = HERE/'design.json'
    before = source.read_text('utf-8')
    design = reauthor(json.loads(before))
    WORK.mkdir(exist_ok=True)
    if args.apply:
        if not (WORK/'design-before.json').exists():
            (WORK/'design-before.json').write_text(before, encoding='utf-8')
        source.write_text(json.dumps(design, ensure_ascii=False, indent=2)+'\n', encoding='utf-8')
        run(True, work=WORK)
    else:
        print(json.dumps({'families': len(design['growth']['families']), 'policy': design['affix_policy']}, ensure_ascii=False))
