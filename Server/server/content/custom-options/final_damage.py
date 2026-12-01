"""Author native fixed pursuits and the four unique destruction options."""
from pathlib import Path
from fractions import Fraction
import argparse
import json
import re
import zipfile

from skill_catalog import ROOT, SCRIPT, registry, read, field
from author import skill_damage
from growth import render, policy_source, header_source

HERE = Path(__file__).parent
POLICY = json.loads((HERE / 'final-damage-policy.json').read_text(encoding='utf8'))


def rounded(value):
    value = Fraction(value)
    return (2 * value.numerator + value.denominator) // (2 * value.denominator)


def curve(anchors, level):
    for (lo, first), (hi, last) in zip(anchors, anchors[1:]):
        if level <= hi:
            return rounded(Fraction(first) + Fraction(level - lo, hi - lo) * (last - first))
    return anchors[-1][1]


def fixed_amount(kind, element, level):
    value = curve(POLICY['fixed'][kind], level)
    return rounded(value * Fraction(POLICY['neutral_multiplier'])) if element == 'none' else value


def unique_amount(family, level):
    return curve(POLICY['unique'][family]['anchors'], level)


def category_weights(design):
    return design['category_weights'] if design.get('defensive_affix_policy') else dict(
        general=7000, skill=2000, rare=1000)


def destruction_draw_sources(design, groups):
    specs = design['growth']['families']
    defensive = design.get('defensive_affix_policy')
    for family, rule in POLICY['unique'].items():
        spec = specs[family]
        spec.update(category='general' if defensive else 'rare',
                    weight=25 if defensive else rule['family_weight'])
        for row in design['definitions']:
            if row['family'] == family:
                row.update(category=spec['category'], weight=spec['weight'])
    design['category_weights'] = category_weights(design)
    weights = {str(specs[family]['ids'][0]): specs[family]['weight'] for family in POLICY['unique']}
    pattern = r'(\[random option type group\]\s+10(?:0[1-9]|1[012])\s+)(.*?)(\[/random option type group\])'
    def reweight(match):
        rows = match[2]
        for ident, weight in weights.items():
            rows = re.sub(r'(?<!\S)'+ident+r'(\s+)\d+(?!\S)',
                          lambda token: ident+token[1]+str(weight), rows)
        return match[1]+rows+match[3]
    return re.sub(pattern, reweight, groups, flags=re.S)


def write_fixed(design, selected, work):
    """Update the existing fixed families without reauthoring other effects."""
    specs = design['growth']['families']
    for anchor in design['definitions']:
        if anchor['family'] in selected:
            spec = specs[anchor['family']]
            anchor.update(spec['levels'][spec['ids'].index(anchor['id'])])
            anchor.pop('description_source', None)
    target = ROOT / '补丁合集/tooltip90/final_hit_data.h'
    previous = target.read_text(encoding='utf8')
    awakenings = re.search(r'inline constexpr std::array<unsigned,\d+> Awakenings=\{.*?\};', previous, re.S)
    if not awakenings:
        raise ValueError('missing current awakening classification')
    rules = [(ident, rule['kind'], 5, unique_amount(family, level))
             for family, rule in POLICY['unique'].items()
             for level, ident in enumerate(specs[family]['ids'], 1)]
    header = ['#pragma once', '#include <array>', '#include <cstdint>', 'namespace final_hit {',
              'struct Rule { unsigned short id; unsigned char kind, element; int amount; };',
              f'inline constexpr std::array<Rule,{len(rules)}> Rules={{{{']
    header += ['{'+','.join(map(str, row))+'},' for row in sorted(rules)]
    header += ['}};', awakenings[0], '}']
    writes = {SCRIPT / f'etc/newrandomoption/local/option_{ident}.etc': text.encode('utf-8-sig')
              for ident, family, level, body, desc, text in render(design, selected)}
    writes[target] = ('\n'.join(header)+'\n').encode('utf8')
    writes[HERE / 'design.json'] = (json.dumps(design, ensure_ascii=False, indent=2)+'\n').encode('utf8')
    pending = [(path, path.read_bytes(), data) for path, data in writes.items()]
    with zipfile.ZipFile(work / 'before-content.zip', 'x', zipfile.ZIP_DEFLATED) as saved:
        for path, before, data in pending:
            saved.writestr(path.relative_to(ROOT).as_posix(), before)
    for path, before, data in pending:
        if path.read_bytes() != before:
            raise RuntimeError(f'source changed: {path}')
    for path, before, data in pending:
        if before != data:
            path.write_bytes(data)
    paths = [path.relative_to(SCRIPT).as_posix() for path, before, data in pending
             if path.is_relative_to(SCRIPT) and before != data]
    (work / 'paths.txt').write_text(''.join(path+'\n' for path in paths), encoding='utf8')
    from option_text import generate
    generate(work / 'text')
    print(json.dumps(dict(families=len(selected), identities=sum(len(specs[f]['ids']) for f in selected),
                         changed_scripts=len(paths), runtime_rules=len(rules), mode='native-fixed-pursuit'),
                     ensure_ascii=False))


def apply(work, fixed_only=False):
    work = Path(work)
    work.mkdir(parents=True, exist_ok=True)
    path = HERE / 'design.json'
    before = path.read_bytes()
    design = json.loads(before)
    copy = json.loads((HERE / 'final-damage-copy.json').read_text(encoding='utf8'))
    specs = design['growth']['families']
    selected = set()
    rules = []
    from fixed_pursuit import fixed_body
    from gbf import attack_catalog
    active_skills = attack_catalog()[0]
    elements = {'fire': 0, 'water': 1, 'dark': 2, 'light': 3, 'none': 4}
    for kind in POLICY['fixed']:
        for element, index in elements.items():
            family = f'gbf_fixed_{kind}_{element}'
            spec = specs[family]
            spec['domain'] = 'native-fixed-pursuit'
            selected.add(family)
            for level, (ident, row) in enumerate(zip(spec['ids'], spec['levels']), 1):
                body = row['body']
                # The fixed effect occupies its own passive block. Combined
                # refinement retains the independent skill-damage block.
                pos = body.find('[add absolute damage buff]')
                if pos >= 0:
                    body = body[:body.rfind('[if]', 0, pos)]
                elif '[final hit addition]' not in body and body.strip() and kind != 'skill':
                    raise ValueError(f'{family}: unrecognized previous effect')
                amount = fixed_amount(kind, element, level)
                desc = copy['fixed_damage']['descriptions'][kind].format(
                    attribute=copy['fixed_damage']['attribute_labels'][element], amount=amount, level=level)
                body += fixed_body(kind, element, amount, active_skills)
                row.update(body=body, description=desc)
                row.pop('description_source', None)
    if fixed_only:
        write_fixed(design, selected, work)
        return
    # Current fixed metadata is owned by this author, not by a replay of an
    # older 15-level linear recipe.
    awakenings = []
    old_hero = json.loads(json.dumps(specs['gbf_hero']['levels']))
    ougi_body = specs['gbf_ougi']['levels'][0]['body']
    jobs = {}
    for jobid, rel in registry(SCRIPT / 'list/character.lst', 'chr'):
        jobs[field(read(SCRIPT / rel), 'job').strip('[]')] = jobid
    for token, ident in re.findall(r'\[skill index attack data rate\]\s*([^\n]+)\s*\n\s*(\d+)\s+[-\d.]+', ougi_body):
        awakenings.append((jobs[token.strip()], int(ident)))
    from gbf import attack_catalog
    native_awakenings = attack_catalog()[2]
    selected.add('gbf_hero')
    specs['gbf_hero']['domain']='awakening-skill-damage'
    for level, row in enumerate(specs['gbf_hero']['levels'], 1):
        value = POLICY['hero_awakening_damage_per_level'] * level
        row.update(body=''.join(skill_damage(j, i, value) for j, i in native_awakenings),
                   description=copy['awakening']['英杰'].format(awakening_bonus=value))
        row.pop('description_source', None)
    used = {i for i, _ in registry(SCRIPT / 'etc/newrandomoption/newrandomoption.lst', 'etc')}
    used.update(i for spec in specs.values() for i in spec['ids'])
    used.update(int(i) for i in design['growth'].get('legacy_aliases', {}))
    free = iter(i for i in range(10000, 65535) if i not in used)
    def new_family(family, name, category, levels):
        if family in specs:
            ids = specs[family]['ids']
        else:
            ids = [next(free) for _ in range(25)]
        old = specs.get(family, {})
        category = old.get('category', 'general' if design.get('defensive_affix_policy') else category)
        specs[family] = dict(old, name=name, ids=ids, weight=100, job='all', growtypes=255,
                             category=category, draw_enabled=True, levels=levels)
        selected.add(family)
        return ids
    # Preserve the already-authored once-per-enemy reduction as 极奥, while
    # existing 英杰 instances now use ordinary awakening damage.
    extreme = []
    if 'gbf_extreme_ougi' in specs:
        old_hero = specs['gbf_extreme_ougi']['levels']
    for level, row in enumerate(old_hero, 1):
        amount = float(Fraction(POLICY['extreme_ougi_max_hp_per_level']) * level)
        extreme.append(dict(body=row['body'], description=copy['awakening']['极奥'].format(max_hp_reduction=f'{amount:g}')))
    new_family('gbf_extreme_ougi', '极奥', 'rare', extreme)
    specs['gbf_extreme_ougi']['domain']='target-maximum-hp'
    for family, spec in POLICY['unique'].items():
        levels = [dict(body='', description=copy['destruction'][spec['name']]['description'].format(
            bonus=unique_amount(family, level))) for level in range(1, 26)]
        ids = new_family(family, spec['name'], 'rare', levels)
        specs[family]['weight'] = spec['family_weight']
        for level, ident in enumerate(ids, 1):
            rules.append((ident, spec['kind'], 5, unique_amount(family, level)))
    design['category_weights'] = category_weights(design)
    for family in selected:
        spec = specs[family]
        anchors = [d for d in design['definitions'] if d['family'] == family]
        if not anchors:
            anchors = [dict(family=family, name=spec['name'], id=spec['ids'][n], tier=tier,
                            weight=100, job='all', growtypes=255, category=spec['category'],
                            sources=[], capability='final-hit-policy') for tier,n in enumerate((0,7,14),1)]
            design['definitions'].extend(anchors)
        for anchor in anchors:
            anchor.update(spec['levels'][spec['ids'].index(anchor['id'])])
            anchor.pop('description_source', None)
    changes = {f'etc/newrandomoption/local/option_{ident}.etc': text.encode('utf-8-sig')
               for ident, family, level, body, desc, text in render(design, selected)}
    reg = 'etc/newrandomoption/newrandomoption.lst'
    registered = {i for i,_ in registry(SCRIPT / reg, 'etc')}
    new_ids = [i for f in selected for i in specs[f]['ids'] if i not in registered]
    changes[reg] = (read(SCRIPT/reg).rstrip()+'\n'+''.join(f'\t{i}\n\tlocal/option_{i}.etc\n' for i in new_ids)).encode('utf-8-sig')
    groups = read(SCRIPT / 'etc/newrandomoption/randomoptiondropgroup.etc')
    new_choices = [i for f in selected for i in [specs[f]['ids'][0]] if i in new_ids]
    for group in range(1001,1013):
        pattern = r'(\[random option type group\]\s+'+str(group)+r'\s+)(.*?)(\[/random option type group\])'
        def extend(m):
            cells = m[2].split()
            present = set(map(int,cells[::2]))
            return m[1]+m[2].rstrip()+''.join(f'\t{i}\t100' for i in new_choices if i not in present)+'\n'+m[3]
        groups, count = re.subn(pattern, extend, groups, flags=re.S)
        if count != 1: raise ValueError(f'missing normal option group {group}')
    groups = destruction_draw_sources(design, groups)
    changes['etc/newrandomoption/localcustomoptions.cos'] = policy_source(design).encode('utf-8-sig')
    changes['etc/newrandomoption/randomoptiondropgroup.etc'] = groups.encode('utf-8-sig')
    runtime = ['#pragma once','#include <array>','#include <cstdint>','namespace final_hit {',
               'struct Rule { unsigned short id; unsigned char kind, element; int amount; };',
               f'inline constexpr std::array<Rule,{len(rules)}> Rules={{{{']
    runtime += ['{'+','.join(map(str,row))+'},' for row in sorted(rules)]
    runtime += ['}};',f'inline constexpr std::array<unsigned,{len(awakenings)}> Awakenings={{']
    runtime += [str((job<<16)|ident)+',' for job,ident in sorted(set(awakenings))]
    runtime += ['};','}']
    owned = {ROOT/'补丁合集/tooltip90/final_hit_data.h': ('\n'.join(runtime)+'\n').encode('utf8'),
             ROOT/'补丁合集/tooltip90/custom_option_data.h': header_source(design).encode('utf8'),
             path:(json.dumps(design,ensure_ascii=False,indent=2)+'\n').encode('utf8')}
    writes = {SCRIPT/rel:data for rel,data in changes.items()}
    writes.update(owned)
    pending = [(p, p.read_bytes() if p.exists() else None, data) for p,data in writes.items()]
    with zipfile.ZipFile(work/'before-content.zip','x',zipfile.ZIP_DEFLATED) as archive:
        for p, old, data in pending:
            if old is not None: archive.writestr(p.relative_to(ROOT).as_posix(),old)
    for p, old, data in pending:
        if old is not None and p.read_bytes()!=old: raise RuntimeError(f'source changed: {p}')
    for p, old, data in pending:
        p.parent.mkdir(parents=True,exist_ok=True);p.write_bytes(data)
    (work/'paths.txt').write_text(''.join(p.relative_to(SCRIPT).as_posix()+'\n' for p,old,data in pending if p.is_relative_to(SCRIPT) and old!=data),encoding='utf8')
    from option_text import generate
    generate()
    print(json.dumps(dict(families=len(selected), identities=sum(len(specs[f]['ids']) for f in selected),
                         new_identities=len(new_ids), runtime_rules=len(rules), awakening_pairs=len(awakenings),
                         test_options={s['name']:specs[f]['ids'][0] for f,s in POLICY['unique'].items()}),ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--work', required=True)
    parser.add_argument('--fixed-only', action='store_true')
    args = parser.parse_args()
    apply(args.work, args.fixed_only)
