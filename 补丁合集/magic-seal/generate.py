"""Magic seals remain native PVF content; server owns rolls and payments.

Only reads the existing script tree. Archive operations use pvf-sync separately.
"""
from pathlib import Path
import argparse
import gzip
import json
import re
import sys

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
TASK = ROOT/'任务区/魔法封印长期随机化_20261020'
SCRIPT = ROOT/'script'
RARITIES = (0, 1, 2, 3, 4, 6, 7, 8)
BASE = 'etc/randomoption/'
sys.path.insert(0, str(HERE.parent/'mp-stamina/tools'))
from script_cells import canonical_cells as raw_cells


def canonical_cells(text):
    # A tab-only line is an actual empty S06 cell, not layout whitespace.
    return raw_cells('\n'.join(s for s in text.splitlines() if s != '')+'\n')


def read(p): return p.read_bytes().decode('utf-8')
def line(*xs): return '\t'+'\t'.join(map(str, xs))+'\n'
def section(tag, body): return f'[{tag}]\n'+body+f'[/{tag}]\n'
def tag(tag, *xs): return f'[{tag}]\n'+line(*xs)


def endpoints(trigger, low, high, target='myself', duration=5000):
    """Same paired condition/effect grammar used by native options1/64/202."""
    def effect(body):
        return tag('target', target)+line(-1)+tag('equipment duration', duration)+body
    return '[if]\n'+trigger+'[/if]\n'+trigger+'[/if]\n[then]\n'+effect(low)+'[/then]\n'+effect(high)+'[/then]\n'


TIME = tag('time', 1000, 1, 0)


def stat_effect(stats, unit, values):
    return ''.join(tag('stat', stat)+line(unit)+line(value) for stat, value in zip(stats, values))


def prepare():
    if (TASK/'before.jsonl.gz').exists():
        raise RuntimeError('Prepared already; apply the saved exact recipe instead of rescaling.')
    TASK.mkdir(parents=True, exist_ok=True)
    audit = json.loads(read(TASK/'equipment_audit.json'))
    equipment = [r for r in audit['rows'] if r['group']]
    registry_path = BASE+'randomoption.lst'
    registry = read(SCRIPT/registry_path)
    old_ids = set(int(x) for x in re.findall(r'^\t(\d+)\s*$', registry, re.M))
    free = iter(i for i in range(1, 256) if i not in old_ids)
    old_paths = {int(i): BASE+p.lower() for i, p in re.findall(r'^\t(\d+)\r?\n\t([^\r\n]+)', registry, re.M)}
    definitions = []
    edits = {}
    def add(name, weight, build, id=None, weapon=False, note=''):
        id = next(free) if id is None else id
        path = old_paths.get(id, BASE+f'options/local_seal_{id}.etc')
        definitions.append(dict(id=id, name=name, weight=weight, weapon_only=weapon, path=path, note=note))
        out = '#PVF_File\n[dungeon]\n'+tag('option', id)
        for level in (1, 5, *range(10, 201, 5)):
            out += tag('level', level)+build(level)+'[/level]\n'
        edits[path] = out
        return id
    def fixed(stats, low, high):
        def build(level):
            bounds = [max(1, round(v*(0.2+0.8*min(level, 100)/100))) for v in (low, high)]
            return ''.join(tag(stat, *bounds) for stat in stats)
        return build
    def percent(stats, low, high):
        return lambda level: endpoints(TIME, stat_effect(stats, '%', [low]*len(stats)), stat_effect(stats, '%', [high]*len(stats)))
    # 14 individual stat axes: four attributes and three attack pools, flat/%.
    for id, name, stat in [(15,'力量','physical attack'),(16,'智力','magical attack'),(17,'体力','physical defense'),(18,'精神','magical defense')]:
        add(name, 110, fixed([stat], 4, 35), id)
        add(name+'百分比', 85, percent([stat], 2, 8))
    for name, stat in [('物理攻击力','equipment physical attack'),('魔法攻击力','equipment magical attack')]:
        add(name, 100, fixed([stat], 4, 24))
        add(name+'百分比', 80, percent([stat], 2, 7))
    # Native separate-attack entry has dungeon/PvP pairs at both endpoints.
    add('独立攻击力', 100, lambda level: tag('separate attack', max(1,round(8*(0.2+0.8*min(level,100)/100))), max(1,round(8*(0.2+0.8*min(level,100)/100))), max(2,round(55*(0.2+0.8*min(level,100)/100))), max(2,round(55*(0.2+0.8*min(level,100)/100)))))
    add('独立攻击力百分比', 80, percent(['separate attack'], 2, 7))
    four = ['physical attack','magical attack','physical defense','magical defense']
    three = ['equipment physical attack','equipment magical attack','separate attack']
    add('全能四维', 45, fixed(four, 2, 16))
    add('全能四维百分比', 35, percent(four, 1, 4))
    add('全能三攻', 45, lambda level: endpoints(TIME, stat_effect(three, '+', [max(1,round(2*(0.2+0.8*min(level,100)/100)))]*3), stat_effect(three, '+', [max(2,round(15*(0.2+0.8*min(level,100)/100)))]*3)))
    add('全能三攻百分比', 35, percent(three, 1, 4))
    for name, stat, id in [('攻击速度','attack speed',41),('施放速度','cast speed',42),('移动速度','move speed',None)]:
        add(name, 85, lambda level, s=stat: tag(s, 10, 60), id)
    add('三速', 25, lambda level: ''.join(tag(s, 5, 30) for s in ['attack speed','cast speed','move speed']))
    for id, name, element, stat in [(240,'火','fire','fire attack'),(241,'冰','water','water attack'),(242,'暗','dark','dark attack'),(243,'光','light','light attack')]:
        add(name+'属性强化', 85, fixed([stat], 2, 15), id)
        elemental = '[elemental property]\n'+f'[{element} element]\n'+'[/elemental property]\n'+f'[{element} element]\n'+'[/elemental property]\n'
        add(name+'属性攻击', 60, lambda level, e=elemental: e, id+4, weapon=True)
        add(name+'属性攻击与强化', 30, lambda level, e=elemental, s=stat: e+tag(s, 1, max(4,round(10*(0.2+0.8*min(level,100)/100)))), weapon=True)
    def damage(kind, low, high, condition=''):
        def body(value):
            if kind == 'white': out = tag('add absolute damage buff', -1)+line('all')+line('%')+line(value)
            elif kind == 'critical': out = tag('unique increase critical damage', -1)+line('%')+line(value)
            else: out = tag('unique increase damage', 0)+line('%')+line(value)
            return out+condition
        return lambda level: endpoints(TIME, body(low), body(high))
    def condition(kind, value):
        return tag('appendage control', 'add condition add absolute damage')+line('string')+line(3)+line('`-1`')+line(kind)+line(value)
    add('破招追击', 60, damage('white', 3, 10, condition('attack condition','counter')), 202)
    add('背击追击', 60, damage('white', 4, 12, condition('attack condition','back attack')), 203)
    add('伤害增加', 55, damage('yellow', 1, 5), 64)
    add('附加伤害', 55, damage('white', 1, 5), 66)
    add('暴击伤害增加', 55, damage('critical', 2, 7), 204)
    for name, species in [('人型','human'),('野兽','beast'),('植物','plant'),('昆虫','insect'),('不死族','undead'),('恶魔','devil'),('龙族','dragon'),('精灵','spirit')]:
        add(name+'特攻', 45, damage('white', 5, 18, condition('target type',species)))
    # Reuse actual native active-status implementations, correcting the old
    # self-target templates to enemy. No aura is added by any generated entry.
    statuses = [(1,'失明','blind'),(2,'冰冻','freeze'),(3,'眩晕','stun'),(4,'睡眠','sleep'),(5,'束缚','hold'),(6,'混乱','confuse'),(7,'石化','stone'),(8,'中毒','poison'),(9,'出血','bleeding'),(10,'感电','lightning'),(11,'灼伤','burn'),(12,'减速','slow'),(13,'诅咒','curse')]
    for id, name, status in statuses:
        original = read(SCRIPT/old_paths[id])
        # Keep the native parameter arity for this particular status.
        args = re.search(r'\[active status\]\r?\n\t[^\r\n]+\r?\n\t([^\r\n]+)', original)[1].split('\t')
        def build(level, status=status, argc=len(args)):
            def body(prob, duration):
                values = [min(200, level+10)]
                if argc > 1: values.append(max(10, round((20+level)*0.6)) if status in ['poison','bleeding','lightning','burn'] else 10)
                if argc > 2: values += [10]*(argc-2)
                return tag('duration', duration)+tag('probability', prob)+tag('active status', status)+line(*values)
            trigger = tag('cooltime', 1000)+tag('attack success', 1)
            return endpoints(trigger, body(5,1000), body(15,2500), target='enemy', duration=2500)
        add('攻击附加'+name, 75, build, id)
    # Remove aura effects from already-owned legacy IDs as well. They remain
    # registered for saved-instance compatibility, but are not new roll candidates.
    replacements = {}
    for id, path in old_paths.items():
        if path in edits: continue
        old = read(SCRIPT/path)
        if '[item aura]' in old:
            source = next(d for d in definitions if d['id'] == 15)
            edits[path] = edits[source['path']].replace(tag('option',15),tag('option',id),1)
            replacements[id] = '旧光环转为自身力量'
    # New entries extend the existing registry, keeping every saved old ID valid.
    for d in definitions:
        if d['id'] not in old_ids:
            registry += line(d['id'])+line(d['path'][len(BASE):])
    edits[registry_path] = registry
    # Client postfix text uses four quality names, each duplicated for its
    # two display contexts. Keep its original first count and full old IDs.
    overall2_path = BASE+'randomizedoptionoverall2.etc'
    overall2 = read(SCRIPT/overall2_path)
    postfix = re.search(r'\[postfix\](.*?)\[/postfix\]', overall2, re.S)
    assert postfix
    postfix_cells = list(canonical_cells('[postfix]\n'+postfix[1]+'[/postfix]\n'))
    content = postfix_cells[1:-1]
    assert content[0] == (0,4)
    old_postfix = {}
    i = 1
    while i < len(content):
        id = content[i][1]; assert content[i][0] == 0
        old_postfix[id] = content[i+1:i+9]; i += 9
    for d in definitions:
        old_postfix[d['id']] = [(6, f'[{d["name"]} : {q}]') for q in ['C','B','A','S']*2]
    for id, name in replacements.items(): old_postfix[id] = [(6,f'[{name} : {q}]') for q in ['C','B','A','S']*2]
    body = line(4)
    for id, names in sorted(old_postfix.items()):
        body += line(id)
        for typ, text in names:
            body += line(text if typ==8 else '`'+text.replace('`','\\`')+'`')
    def replace_block(text, name, body):
        pattern = r'\['+re.escape(name)+r'\].*?\[/'+re.escape(name)+r'\]'
        assert len(re.findall(pattern,text,re.S))==1, name
        return re.sub(pattern, lambda m: section(name,body).rstrip(), text, flags=re.S)
    overall2 = replace_block(overall2,'postfix',body)
    overall2 = replace_block(overall2,'break seal cost',''.join(line(r,l,p,100) for r in RARITIES for l in range(1,201) for p in (1,2,3)))
    overall2 = replace_block(overall2,'different weight',''.join(line(r,t,0,100) for r in RARITIES for t in (1,2,3)))
    overall2 = replace_block(overall2,'option modification',''.join(line(l,50000,50000) for l in range(1,201)))
    overall2 = replace_block(overall2,'postfix grade modification',''.join(line(r,g,a,b,1) for r in RARITIES for g,a,b in [(1,0,25),(2,25,60),(3,60,85),(4,85,101)]))
    edits[overall2_path] = overall2
    overall1_path = BASE+'randomizedoptionoverall1.etc'
    overall1 = read(SCRIPT/overall1_path)
    for name in ('option type','modified option type'):
        overall1 = replace_block(overall1,name,''.join(line(r,-1,l,1,1,1) for r in RARITIES for l in range(1,201)))
    for name in ('random application','level limit'):
        overall1 = replace_block(overall1,name,''.join(line(r,l,10000,0) for r in RARITIES for l in range(1,201)))
    edits[overall1_path] = overall1
    edits[BASE+'optionnumbering.etc'] = '#PVF_File\n'+section('option value ratio',line('0.0','0.24',4000)+line('0.25','0.59',3500)+line('0.60','0.84',2000)+line('0.85','1.0',500))
    quantity = '[quantity ratio]\n'+section('common',line(1,60,2,30,3,10))+section('unique',line(1,60,2,30,3,10))+'[/quantity ratio]\n'
    quantity += section('option quantity',''.join(line(r,-1,t,l,1,3) for r in RARITIES for t in (1,2,3) for l in range(1,201)))
    edits[BASE+'optionquantity.etc'] = '#PVF_File\n'+quantity
    groups = sorted(set(r['group'] for r in equipment))
    weapons = set(r['group'] for r in equipment if r['type'].splitlines()[0]=='[weapon]')
    pool = ''.join(section('option group',line(group)+''.join(line(d['id'],d['weight']) for d in definitions if group==9000 or not d['weapon_only'])) for group in (9000,9001))
    edits[BASE+'optiongrouping.etc'] = '#PVF_File\n'+pool
    selections = ''.join(line(r,-1)+line(g)+line(q,3,*([9000 if g in weapons else 9001]*3),0,0,1000) for r in RARITIES for g in groups for q in (1,2,3))
    selection_path = BASE+'optiongroupselection.etc'
    selections_text = read(SCRIPT/selection_path)
    selections_text = replace_block(selections_text,'choose option group',selections)
    # The same pools apply to native conversion previews.
    if '[modified option selection]' in selections_text:
        # Preserve this different native table's grammar; server CMD429 uses
        # the authoritative choose-option-group row above.
        pass
    edits[selection_path] = selections_text
    # Avoid phantom auctions referencing new ids: native equipment tooltips
    # take the postfix table, ordinary affix effects take randomoption.lst.
    for row in equipment:
        if row['random'] == '1':
            continue
        p = SCRIPT/row['path']; before = read(p)
        pattern = r'(?m)^\[random option\]\r?\n\t\d+'
        if re.search(pattern,before): after = re.sub(pattern,'[random option]\n\t1',before)
        else: after = before.rstrip()+'\n[random option]\n\t1\n'
        if before != after: edits[row['path']] = after
    records = []
    for path, after in edits.items():
        p = SCRIPT/path
        before = read(p) if p.exists() else None
        if before == after: continue
        records.append(dict(path=path, before=before, after=after))
    with gzip.open(TASK/'before.jsonl.gz','wt',encoding='utf-8') as f:
        for record in records: f.write(json.dumps(record,ensure_ascii=False)+'\n')
    (TASK/'paths.txt').write_text(''.join(r['path']+'\n' for r in records),encoding='utf-8')
    design = dict(affixes=definitions, eligible_equipment=len(equipment), excluded_no_group=[r['path'] for r in audit['rows'] if not r['group']],
                  rarity_counts={str(r):sum(x['rarity']==r for x in equipment) for r in RARITIES}, modified_files=len(records),
                  added_files=sum(r['before'] is None for r in records), legacy_aura_replacements=replacements,
                  unsupported=['骰子：已找到原生资源，但没有闭合可复用的触发/结果模板', '连击伤害与专属收窄判定：独立判定窗口消费者尚未闭合'])
    (HERE/'design.json').write_text(json.dumps(design,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
    print(json.dumps({k:v for k,v in design.items() if k not in ('affixes','legacy_aura_replacements')},ensure_ascii=False),flush=True)


def apply():
    with gzip.open(TASK/'before.jsonl.gz','rt',encoding='utf-8') as f:
        for line in f:
            r = json.loads(line); p = SCRIPT/r['path']
            assert (read(p) if p.exists() else None) in (r['before'],r['after']), r['path']
    with gzip.open(TASK/'before.jsonl.gz','rt',encoding='utf-8') as f:
        for line in f:
            r=json.loads(line);p=SCRIPT/r['path'];p.parent.mkdir(parents=True,exist_ok=True);p.write_bytes(r['after'].encode('utf-8'))


if __name__ == '__main__':
    parser=argparse.ArgumentParser();parser.add_argument('mode',choices=['prepare','apply']);args=parser.parse_args()
    prepare() if args.mode=='prepare' else apply()
