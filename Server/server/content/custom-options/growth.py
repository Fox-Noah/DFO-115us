"""Fifteen authored effect levels; stable legacy IDs remain level anchors."""
from collections import defaultdict
from pathlib import Path
import json
import re
import sys
import zipfile
from skill_catalog import ROOT, SCRIPT, TASK, read, registry
from presentation import prose, quoted, skill_titles, cooldown_prose, without_final_period
from precision import half, polish
from integer_effects import design_policy

HERE = Path(__file__).parent
sys.path.insert(0,str(HERE.parent/'talent-skills'))
from sp_anchor_effects import default_engine as sp_effect_engine
WORK = TASK / '词条十五级成长'
THRESHOLDS = [0,10,26,48,76,111,156,211,276,356,466,616,816,1066,1386,
              1786,2286,2936,3736,4736,5936,7336,9136,11536,15536]
NUMBER = re.compile(r'[-+]?\d+(?:\.\d+)?')
MAX_LEVEL = 25
BT = chr(96)

_PERMANENT_STATS = {
    'fire attack': 'fire attack', 'water attack': 'water attack',
    'light attack': 'light attack', 'dark attack': 'dark attack',
    'attack speed': 'attack speed', 'move speed': 'move speed',
    'physical critical hit rate': 'physical critical hit',
    'magical critical hit rate': 'magical critical hit',
    'physical attack': 'physical attack', 'magical attack': 'magical attack',
    'physical defense': 'physical defense', 'magical defense': 'magical defense',
}
_PERMANENT_BLOCK = re.compile(
    r'\[if\]\s*\[time\]\s*500\s+1\s+0\s*\[/if\]\s*'
    r'\[then\]\s*\[target\]\s*myself\s+-1\s*\[equipment duration\]\s*0\s*'
    r'((?:\[stat by condition\]\s*[^\n]+\s*[%+]\s*[-\d.]+\s*)+)\[/then\]\n?')
_PERMANENT_ENTRY = re.compile(
    r'\[stat by condition\]\s*([^\n]+)\s*([%+])\s*([-\d.]+)\s*')


def direct_permanent_stats(body):
    """Move unconditional panel stats to native direct option parameters."""
    def convert(block):
        direct, remaining = [], []
        for entry in _PERMANENT_ENTRY.finditer(block[1]):
            name, unit, value = entry[1].strip(), entry[2], entry[3]
            if unit == '+' and name in _PERMANENT_STATS:
                direct.append(f'[{_PERMANENT_STATS[name]}]\n\t{value}\n')
            elif unit == '+' and name in ('equipment physical attack', 'equipment magical attack', 'separate attack') and re.fullmatch(r'-?\d+', value):
                direct.append(f'[{name}]\n\t{value}\t{value}\n')
            elif unit == '%' and name in ('hp max', 'mp max'):
                direct.append(f'[{name.upper()} rate]\n\t{value}\n')
            else:
                remaining.append(entry[0])
        if not direct:
            return block[0]
        if remaining:
            original = block[0]
            start, end = block.start(1) - block.start(), block.end(1) - block.start()
            return ''.join(direct) + original[:start] + ''.join(remaining) + original[end:]
        return ''.join(direct)
    return _PERMANENT_BLOCK.sub(convert, body)


def numeric_text(anchors, level):
    texts = [x for x in anchors]
    shapes = [NUMBER.sub('#', x) for x in texts]
    assert len(set(shapes)) == 1
    values = [[m.group() for m in NUMBER.finditer(x)] for x in texts]
    left, right, fraction = (0, 1, (level-1)/7) if level <= 8 else (1, 2, (level-8)/7)
    output = []
    for column in zip(*values):
        if len(set(column)) == 1:
            output.append(column[0])
            continue
        value = float(column[left]) + (float(column[right])-float(column[left]))*fraction
        decimal = any('.' in x for x in column)
        value = half(value) if decimal else int(value+0.5) if value >= 0 else -int(-value+0.5)
        token = str(float(value)) if decimal else str(value)
        if column[left].startswith('+') and value >= 0:
            token = '+' + token
        output.append(token)
    it = iter(output)
    return NUMBER.sub(lambda _: next(it), texts[0])


def native_level(option, level):
    """Explicit growth channels; skill/item/APD IDs and condition flags never scale."""
    body, desc = option['body'], prose(option)
    code = int(option['family'].split('_')[1])
    # 1..15 keeps the original ramp; 16..25 continues from the L15 slope.
    factor = 0.5+(level-1)/14 if level <= 15 else 0.5+(15-1)/14+((level-15)/14)*((15-1)/14)/6
    n = lambda value: max(1, int(value*factor+0.5))
    def scalar(tag, value):
        nonlocal body
        body, count = re.subn(r'(\['+re.escape(tag)+r'\]\s+)'+str(value)+r'(?=\s|$)',
                             lambda m: m[1]+str(n(value) if value >= 0 else -n(-value)), body)
        assert count, (code, tag)
    def replace_desc(old, new):
        nonlocal desc
        assert old in desc, (code, old, desc)
        desc = desc.replace(old, new)
    if code in (50005, 50006, 50181, 50311, 50312):
        amount = 5 if code < 50010 else 30 if code == 50181 else 500
        body, count = re.subn(r'(\[restore\]\s+(?:hp|mp)\s+(?:%|\+)\s+)'+str(amount)+r'(?=\s)',
                             lambda m:m[1]+str(n(amount)), body)
        assert count == 1
        replace_desc('恢复'+str(amount), '恢复'+str(n(amount)))
        if code in (50311,50312):
            scalar('all elemental attack',25)
            replace_desc('+25', '+'+str(n(25)))
    elif code in (50011,50012,50023,50024,50135,50136,50137,50138,50180):
        amount = 20 if code < 50100 else 30 if code < 50140 else 14
        body, count = re.subn(r'((?:poison|burn|lightning|bleeding)\s+)'+str(amount)+r'(?=\s)',
                             lambda m:m[1]+str(n(amount)),body)
        assert count
        replace_desc('+'+str(amount)+'%', '+'+str(n(amount))+'%')
    elif code in (50030,50035,50039,50040,50041,50042):
        tags = {50030:('move speed',300),50035:('all activestatus resistance',200),
                50039:('fire attack',35),50040:('water attack',35),
                50041:('light attack',35),50042:('dark attack',35)}
        tag, amount = tags[code];scalar(tag,amount)
        before = amount//10 if code in (50030,50035) else amount
        after = n(amount)/10 if code in (50030,50035) else n(amount)
        replace_desc('+'+str(before), '+'+format(after,'g'))
    elif code in (50043,50044,50045,50046):
        body, count = re.subn(r'(\[active status convert\]\s+\w+\s+)10(?=\s)',
                             lambda m:m[1]+str(n(10)),body)
        assert count == 1
        replace_desc('10%伤害转换', str(n(10))+'%伤害转换')
    elif code == 50104:
        body = body.replace('\tall\n\t20\n','\tall\n\t'+str(n(20))+'\n')
        replace_desc('+20%', '+'+str(n(20))+'%')
    elif code in (50107,50130,50217):
        body, count = re.subn(r'(\[unique stat by condition\]\s+\d+\s+[^\n]+\s+[%+]\s+)(\d+)',
                             lambda m:m[1]+str(n(int(m[2]))),body)
        assert count
        if code == 50130: replace_desc('-10%', '-'+str(n(10))+'%')
        else:
            for value in ([30,45,10] if code == 50217 else [10]):
                replace_desc('+'+str(value)+'%', '+'+format(n(value*10)/10,'g')+'%')
    elif code in (50124,50216,50247,50286):
        original = {50124:30000,50216:15000,50247:5000,50286:10000}[code]
        multiplier = 1.5-(level-1)/14 if level <= 8 else 1-(level-8)/21
        cooldown = int(original*multiplier+0.5)
        body = body.replace('[cooltime]\n\t'+str(original)+'\n','[cooltime]\n\t'+str(cooldown)+'\n')
        desc = re.sub(r'冷却(?:时间)?\d+(?:\.\d+)?秒', '冷却'+format(cooldown/1000,'g')+'秒', desc)
    elif code in (50193,50194):
        body = re.sub(r'(\[skill attack bonus rate\]\s+\d+\s+)8(?=\s)',lambda m:m[1]+str(n(8)),body)
        replace_desc('8%', str(n(8))+'%')
    elif code == 50246:
        scalar('skill cooltime recovery',30)
        replace_desc('恢复速度增加30%', '恢复速度增加'+str(n(30))+'%')
    elif code == 50254:
        body = body.replace('\tall\n\t10\n','\tall\n\t'+str(n(10))+'\n')
        replace_desc('-10%', '-'+str(n(10))+'%')
    elif code == 50271:
        # The native appendage retains its per-status bonus; grow the matching
        # status-damage channel instead of changing shared appendage 44018.
        body += '[active status damage]\n'+''.join('\t'+s+'\n\t'+str(level)+'\n' for s in ('poison','burn','lightning','bleeding'))+'[/active status damage]\n'
        desc += '\n出血/中毒/灼伤/感电伤害 +'+str(level)+'%'
    elif code == 50281:
        scalar('skill cooltime reduce',-6)
        replace_desc('-6%', '-'+str(n(6))+'%')
    elif code == 50290:
        body += '[fire attack]\n\t'+str(level)+'\n[water attack]\n\t'+str(level)+'\n'
        desc += '\n火/冰属性强化 +'+str(level)
    elif code == 50325:
        duration = 15000+int((level-1)*30000/14)
        body = body.replace('\t30000\n','\t'+str(duration)+'\n')
        replace_desc('30秒', format(duration/1000,'g')+'秒')
    else:
        raise ValueError(('unplanned native family',code))
    return body, desc


def name_for(option):
    family = option['family']
    plain = re.sub(r'·(?:初阶|精良|极致|原生)$','',option['name'])
    fixed = {'yellow_conflict':'攻刃','yellow_additive':'攻刃',
             'critical_conflict':'暴威','critical_additive':'刹那',
             'white':'无之袭刃','combo_damage':'连刃','combo_speed':'乱舞',
             'low_hp':'背水','high_hp':'浑身','low_mp':'枯竭','sun_projectile':'日轮'}
    if family in fixed:return fixed[family]
    if family.startswith('element_white_'):
        return {'fire':'红莲','water':'冰晶','light':'天光','dark':'幽暗'}[family.removeprefix('element_white_')]+'袭刃'
    if family.startswith('skill_levels_'):
        return '博识·'+family.removeprefix('skill_levels_').replace('_','～')
    prefixes = {'charge':'刚刃','flow':'迅回','area':'雄伟','focus':'凝心',
                'duration':'长歌','tempo':'疾驱','volley':'乱射','legacy':'异技',
                'power':'刚毅','quick':'迅捷'}
    key = family.split('_')[0]
    if key in prefixes:
        return prefixes[key]+'·'+(plain.split('·',1)[1] if '·' in plain else plain)
    if family.startswith('native_'):
        code=int(family.split('_')[1])
        names={50005:'吸生',50006:'泉涌',50011:'血刃',50012:'雷刃',50023:'焰刃',50024:'毒刃',
               50030:'韦驮天',50035:'坚守',50039:'红莲神威',50040:'冰晶神威',
               50041:'天光神威',50042:'幽暗神威',50043:'毒契',50044:'炎契',
               50045:'雷契',50046:'血契',50104:'灾变',50107:'清净乱舞',
               50124:'不屈',50130:'金刚',50135:'血祭',50136:'雷祭',50137:'炎祭',
               50138:'毒祭',50180:'灾厄连理',50181:'灵泉',50193:'正道',50194:'影袭',
               50216:'壁垒',50217:'三手',50246:'超越',50247:'反攻',
               50254:'稳守',50271:'祸福',50281:'回归',50286:'守护',
               50290:'冰炎共鸣',50311:'神威·汲血',50312:'神威·汲灵',50325:'霸道'}
        return names[code]
    raise ValueError(family)


def render(design, selected_families=None):
    families=defaultdict(list)
    for option in design['definitions']:
        authored=dict(option,description=option.get('description_source',option['description']))
        families[option['family']].append(authored)
    for options in families.values():options.sort(key=lambda d:d['tier'])
    for family, spec in design['growth']['families'].items():
        if selected_families is not None and family not in selected_families:
            continue
        anchors=families[family]
        for level, ident in enumerate(spec['ids'],1):
            body,desc = ((spec['levels'][level-1]['body'],spec['levels'][level-1].get('description_source',spec['levels'][level-1]['description'])) if 'levels' in spec else
                        native_level(anchors[0],level) if len(anchors)==1 else
                         (numeric_text([d['body'] for d in anchors],level),
                          numeric_text([prose(d) for d in anchors],level)))
            name=spec['name']
            if '·' in name:
                target='「'+name.split('·',1)[1]+'」'
                lines=[]
                for line in desc.splitlines():
                    leading=re.match(r'(?:「[^」]+」[、,， ]*)+',line)
                    if leading and target in leading[0]:
                        line=line[leading.end():].removeprefix('的').lstrip()
                    lines.append(line.replace('该技能','技能'))
                desc='\n'.join(lines)
            from attack_procs import FAMILIES as ATTACK_PROCS, revise_level
            if family in ATTACK_PROCS:
                # These authored integer-ms cooldowns are retained exactly.
                # Their prose now comes from the real event data, rather than
                # feeding a rounded seconds label back into the event timer.
                body, desc = revise_level(family, level, body, desc)
            else:
                body, desc = polish(body, desc)
            body = direct_permanent_stats(body)
            engine=sp_effect_engine()
            desc=re.sub(r"(?:在)?地下城中[，,]\s*", "", desc)
            if spec.get("description_owner") != "defensive-affixes":
                desc=cooldown_prose(desc)
            desc=without_final_period(desc)
            text=quoted(desc.replace('%','%%'))
            desc=engine.description(desc)
            yield ident, family, level, body, desc, engine.source(
                '#PVF_File\n[is all random option]\n\t1\n[parameter]\n'+body+
                '[basic explain]\n\t'+text+'\n[detail explain]\n\t'+text+
                '\n[/parameter]\n[random option level info index]\n\t-1\t-1\t-1\t-1\n',f'etc/newrandomoption/local/option_{ident}.etc')


def with_full_hp(design):
    if 'high_hp' in design['growth']['families']:return design
    from author import conditional, tag, unique
    used={i for i,_ in registry(SCRIPT/'etc/newrandomoption/newrandomoption.lst','etc')}
    used.update(i for spec in design['growth']['families'].values() for i in spec['ids'])
    free=iter(i for i in range(10000,65535) if i not in used)
    ids=[next(free) for _ in range(MAX_LEVEL)]
    base=next(d for d in design['definitions'] if d['family']=='low_hp')
    for tier,(level,values) in enumerate(zip((1,8,15),((2,4,7),(3,6,10),(4,8,14))),1):
        d=dict(base)
        d.update(id=ids[level-1],family='high_hp',name='浑身',tier=tier,weight=(120,40,8)[tier-1],
            description='\n'.join(f'生命值高于{hp}%：技能攻击力 +{value}%' for hp,value in zip((70,85,95),values)),
            body=''.join(conditional(tag('stat change','hp','>','%',hp),
                unique('skill attack bonus rate',value),600) for hp,value in zip((70,85,95),values)))
        design['definitions'].append(d)
    design['growth']['families']['high_hp']=dict(name='浑身',ids=ids,weight=168,job='all',
                                                growtypes=255,category='mechanic')
    return design


def plan():
    design=json.loads(read(HERE/'design.json'))
    if design.get('growth'):
        from attack_procs import FAMILIES as ATTACK_PROCS
        for family, spec in design['growth']['families'].items():
            if family in ATTACK_PROCS:
                continue
            for row in spec.get('levels', []):
                row['body'], row['description'] = polish(row['body'], row['description'])
        for row in design['definitions']:
            row['body'], row['description'] = polish(row['body'], prose(row))
        return design_policy(draw_policy(skill_titles(with_full_hp(design))))
    families=defaultdict(list)
    for option in design['definitions']:
        option['name']=name_for(option)
        families[option['family']].append(option)
    used={i for i,_ in registry(SCRIPT/'etc/newrandomoption/newrandomoption.lst','etc')}
    used.update(map(int, design.get('growth', {}).get('legacy_aliases', {})))
    free=iter(i for i in range(10000,65535) if i not in used)
    specs={}
    for family, options in families.items():
        options.sort(key=lambda d:d['tier'])
        ids=[None]*MAX_LEVEL
        for level,old in zip((1,8,15) if len(options)==3 else (8,),options):ids[level-1]=old['id']
        ids=[next(free) if i is None else i for i in ids]
        assert all(d['name']==options[0]['name'] for d in options)
        specs[family]=dict(name=options[0]['name'],ids=ids,weight=sum(d['weight'] for d in options),
                          job=options[0]['job'],growtypes=options[0]['growtypes'],
                          category=options[0].get('category','mechanic'))
    design['growth']=dict(version=2,maximum_level=MAX_LEVEL,thresholds=THRESHOLDS,clear_experience=40,
                          difficulty_experience=10,families=specs)
    return design_policy(draw_policy(skill_titles(with_full_hp(design))))


def draw_policy(design):
    if design.get('pool_revision',0)>=3:
        return design
    design['category_weights'] = {'general':40, 'mechanic':35, 'skill_levels':20, 'skill':5}
    for option in design['definitions']:
        if option['family'].startswith('skill_levels_'):
            option['category'] = 'skill_levels'
            design['growth']['families'][option['family']]['category'] = 'skill_levels'
    return design


def retire_registry_entries(source, retired):
    # A LST row is an integer ID followed by its path. Do not let the
    # deletion consume the next row's TAB: unindented IDs compile as text.
    for ident in retired:
        source = re.sub(r'(?m)^[ \t]*'+str(ident)+r'[ \t]*\r?\n[ \t]*\S+\.etc[ \t]*(?:\r?\n|$)', '', source)
    return source


def policy_source(design):
    policy = '#PVF_File\n'
    from native_custom_epics import policy_rows
    policy += policy_rows()
    for category, weight in design['category_weights'].items():
        policy += '[option category weight]\n\t' + BT + category + BT + '\t' + str(weight) + '\n[/option category weight]\n'
    g = design['growth']
    policy += '[custom growth thresholds]\n\t' + '\t'.join(map(str, g['thresholds'])) + '\n[/custom growth thresholds]\n'
    policy += '[custom growth clear experience]\n\t' + str(g['clear_experience']) + '\t' + str(g['difficulty_experience']) + '\n[/custom growth clear experience]\n'
    for old, new in g.get('legacy_aliases', {}).items():
        policy += '[custom growth legacy alias]\n\t' + str(old) + '\t' + str(new) + '\n[/custom growth legacy alias]\n'
    for ident, amount in g.get('soul_experience', {}).items():
        policy += '[custom growth soul experience]\n\t' + str(ident) + '\t' + str(amount) + '\n[/custom growth soul experience]\n'
    for family, spec in g['families'].items():
        policy += '[option policy]\n\t' + str(spec['ids'][0]) + '\t' + BT + spec['job'] + BT + '\t' + str(spec['growtypes']) + '\t' + BT + family + BT + '\t' + BT + spec['category'] + BT + '\n[/option policy]\n'
        policy += '[option growth family]\n\t' + BT + family + BT + '\t' + '\t'.join(map(str, spec['ids'])) + '\n[/option growth family]\n'
    return policy


def header_source(design):
    g = design['growth']
    names = list(g['families'])
    options = {ident: (family, level) for family, spec in g['families'].items()
               for level, ident in enumerate(spec['ids'], 1)}
    # Retired IDs can still be displayed before their owner is opened and saved.
    for old, new in g.get('legacy_aliases', {}).items():
        options[int(old)] = options[new]
    index = {f: i for i, f in enumerate(names)}
    header = ['#pragma once', '#include <array>', '#include <cstdint>', 'namespace custom_growth {',
              'struct Option { std::uint16_t id, family; std::uint8_t level; };',
              'inline constexpr std::array<unsigned,' + str(len(g['thresholds'])) + '> Thresholds={' + ','.join(map(str, g['thresholds'])) + '};',
              'inline constexpr std::array<const wchar_t*,' + str(len(names)) + '> Names={']
    header += ['L' + json.dumps(g['families'][f]['name'], ensure_ascii=False) + ',' for f in names]
    header += ['};', 'inline constexpr std::array<Option,' + str(len(options)) + '> Options={{']
    header += ['{' + f'{ident},{index[family]},{level}' + '},' for ident, (family, level) in sorted(options.items())]
    header += ['}};', 'struct Soul { std::uint32_t id, experience; };',
               'inline constexpr std::array<Soul,' + str(len(g.get('soul_experience', {}))) + '> Souls={{']
    header += ['{' + str(ident) + ',' + str(amount) + '},' for ident, amount in g.get('soul_experience', {}).items()]
    return '\n'.join(header + ['}};', '}']) + '\n'


def run(apply=False, work=None):
    work = Path(work) if work is not None else WORK
    design=plan()
    options=list(render(design))
    assert len(options)==len(design['growth']['families'])*MAX_LEVEL and len({d[0] for d in options})==len(options)
    assert all(0<a<65535 for a,*_ in options)
    changes={f'etc/newrandomoption/local/option_{i}.etc':text.encode('utf-8-sig') for i,_,_,_,_,text in options}
    registry_path='etc/newrandomoption/newrandomoption.lst'
    retired=set(map(int,design['growth'].get('legacy_aliases',{})))
    existing=retire_registry_entries(read(SCRIPT/registry_path),retired)
    registered={i for i,_ in registry(SCRIPT/registry_path,'etc')}-retired
    changes[registry_path]=(existing.rstrip()+'\n'+''.join(
        f'\t{i}\n\tlocal/option_{i}.etc\n' for i,*_ in options if i not in registered)).encode('utf-8-sig')
    g=design['growth']
    choices=[v for spec in g['families'].values() if spec.get('draw_enabled',True) for v in (spec['ids'][0],spec['weight'])]
    changes['etc/newrandomoption/localcustomoptions.cos']=policy_source(design).encode('utf-8-sig')
    if design.get('appendages'):
        appendage_registry='list/appendage.lst'
        source=read(SCRIPT/appendage_registry)
        registered=set(map(int,re.findall(r'(?m)^\s*(\d+)\s*$',source)))
        additions=[]
        for entry in design['appendages'].values():
            changes[entry['path']]=entry['source'].encode('utf-8-sig')
            if entry['id'] not in registered:
                additions.append(f"\t{entry['id']}\n\t{entry['path']}\n")
        changes[appendage_registry]=(source.rstrip()+'\n'+''.join(additions)).encode('utf-8-sig')
    from attack_procs import object_changes
    changes.update(object_changes())
    groups=read(SCRIPT/'etc/newrandomoption/randomoptiondropgroup.etc')
    for group in range(1001,1013):
        pattern=r'\[random option type group\]\s+'+str(group)+r'\s+.*?\[/random option type group\]'
        groups,count=re.subn(pattern,'[random option type group]\n\t'+str(group)+'\t'+'\t'.join(map(str,choices))+'\n[/random option type group]',groups,flags=re.S)
        assert count==1
    changes['etc/newrandomoption/randomoptiondropgroup.etc']=groups.encode('utf-8-sig')
    names=list(g['families'])
    header=header_source(design).rstrip('\n').splitlines()
    work.mkdir(exist_ok=True)
    before={p:(SCRIPT/p).read_bytes() for p in changes if (SCRIPT/p).exists() and (SCRIPT/p).read_bytes()!=changes[p]}
    changed={p:b for p,b in changes.items() if not (SCRIPT/p).exists() or (SCRIPT/p).read_bytes()!=b}
    report=dict(families=len(names),levels=MAX_LEVEL,options=len(options),modified=len(before),
                added=sum(not (SCRIPT/p).exists() for p in changed),paths=len(changed),apply=apply)
    bodies=defaultdict(set)
    for _,family,_,body,_,_ in options:bodies[family].add(body)
    assert all(len(v)>=3 for v in bodies.values()), [(k,len(v)) for k,v in bodies.items() if len(v)<3]
    if apply:
        backup=work/'before-scripts.zip'
        if before:
            with zipfile.ZipFile(backup,'a' if backup.exists() else 'w',zipfile.ZIP_DEFLATED) as z:
                saved=set(z.namelist())
                for path,data in before.items():
                    if path not in saved:z.writestr(path,data)
        for path,data in changed.items():
            target=SCRIPT/path;target.parent.mkdir(parents=True,exist_ok=True);target.write_bytes(data)
        (HERE/'design.json').write_text(json.dumps(design,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
        sp_effect_engine().save_recipes()
        from option_text import generate as generate_option_text
        generate_option_text()
        (ROOT/'补丁合集/tooltip90/custom_option_data.h').write_text('\n'.join(header)+'\n',encoding='utf8')
        if design.get('native_rules'):
            (ROOT/'补丁合集/tooltip90/gbf_rule_data.h').write_text(native_rule_header(design),encoding='utf8')
        manifest=work/'paths.txt'
        previous=set(manifest.read_text('utf8').splitlines()) if manifest.exists() else set()
        manifest.write_text('\n'.join(sorted(previous|set(changed)))+'\n',encoding='utf8')
        (work/'changed-paths.txt').write_text('\n'.join(sorted(changed))+'\n',encoding='utf8')
    (work/'plan.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(json.dumps(report,ensure_ascii=False))


def native_rule_header(design):
    rules = sorted(design['native_rules'].values(), key=lambda rule: rule['id'])
    lines = ['#pragma once', '#include <array>', '#include <cstdint>', 'namespace gbf_native {',
             'enum class Kind { critical_multiplier, counter_multiplier, double_mp };',
             'struct Rule { unsigned id; Kind kind; float amount; };',
             f'inline constexpr std::array<Rule,{len(rules)}> Rules={{{{']
    lines += [f'{{{rule["id"]},Kind::{rule["kind"]},{float(rule["amount"])}f}},' for rule in rules]
    lines += ['}};', 'struct Guard { std::uintptr_t rva; std::array<unsigned char,32> bytes; };']
    guards = json.loads(read(HERE/'gbf_native_guards.json'))
    lines.append(f'inline constexpr std::array<Guard,{len(guards)}> Guards={{{{')
    for guard in guards:
        data = ','.join(f'0x{byte:02x}' for byte in bytes.fromhex(guard['hex']))
        lines.append('{' + guard['rva'] + ',{' + data + '}},')
    return '\n'.join(lines + ['}};', '}']) + '\n'


if __name__=='__main__':
    run('--apply' in sys.argv)
