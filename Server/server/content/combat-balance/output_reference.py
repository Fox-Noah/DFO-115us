"""Authoring analysis: current-source output growth, not a live combat test."""
from pathlib import Path
from collections import defaultdict
from concurrent.futures import ThreadPoolExecutor
import json, math, re, statistics, sys

ROOT = Path(__file__).resolve().parents[4]
WORK = None
sys.path.insert(0, str(ROOT/'Server/server/content/custom-options'))
from skill_catalog import registry, read, field

def numbers(text):
    return [float(x) for x in re.findall(r'-?\d+(?:\.\d+)?', text)]

def tag(text, name):
    match = re.search(r'(?m)^\['+re.escape(name)+r'\]\s*\n([^\[]*)', text)
    return numbers(match[1]) if match else []

def linear_panel(pair):
    gear, path = pair
    source = read(ROOT/'script'/path)
    blocks = re.findall(r'(?ms)^\[level linear ability\]\s*\n(.*?)^\[/level linear ability\]', source)
    if not blocks:
        return None
    block = blocks[0]
    endpoints = {}
    for name in ('equipment physical attack','equipment magical attack','physical attack','magical attack'):
        values = tag(block, name)
        if len(values)==4:
            endpoints[name]=[(values[0]+values[1])/2,(values[2]+values[3])/2]
        elif len(values)==2:
            endpoints[name]=values
    return dict(id=gear['id'],path=path,kind=gear['kind'],rarity=gear['rarity'],endpoints=endpoints)

def run():
    world=json.loads((ROOT/'script/etc/localworldequipment.cos').read_text('utf-8').split('`')[1])
    index=dict(registry(ROOT/'script/list/equipment.lst','equ'))
    # Compare a stable ordinary gear tier across levels. Do not price a full
    # epic loadout or a specific pursuit build into every ordinary monster.
    eligible=[(g,index[g['id']]) for g in world['equipment']
              if g['global'] and g['rarity']==2 and g['id'] in index]
    with ThreadPoolExecutor(max_workers=8) as pool:
        panels=[p for p in pool.map(linear_panel,eligible) if p]
    bins=defaultdict(list)
    for panel in panels:
        for name,pair in panel['endpoints'].items():
            if pair[0]>0 and pair[1]>0:
                bins[(panel['kind'],name)].append(pair)
    medians={key:[statistics.median(p[i] for p in values) for i in (0,1)]
             for key,values in bins.items()}
    design=json.loads((ROOT/'Server/server/content/talent-skills/design.json').read_text('utf-8'))
    budgets=json.loads((ROOT/'Server/server/content/talent-skills/damage-budget.json').read_text('utf-8'))
    damage={(s['job'],s['id']):s for s in budgets['skills']}
    skills=defaultdict(list)
    for s in design['skills']:
        b=damage.get((s['job'],s['id']))
        if not b or s['kind'] not in ('rotation','burst','control') or b.get('after',0)<=1:
            continue
        source=read(ROOT/'script'/s['path'])
        fit=tag(source,'skill fitness growtype')
        caps=tag(source,'growtype maximum level')
        costs=tag(source,'purchase cost')
        required=tag(source,'required level')
        interval=tag(source,'required level range')
        curve=s.get('damage_curve',[])
        if not costs or not required or not interval or not curve:
            continue
        cd=b.get('cooldown_seconds') or s.get('cooldown_seconds') or 0
        if cd<1: continue
        for gt in range(1,5):
            if gt not in fit and 0 not in fit:continue
            cap=int(caps[gt]) if len(caps)>gt else int(s.get('learnable_cap',1))
            if cap<=0:continue
            skills[(s['job'],gt)].append(dict(id=s['id'],name=s['name'],cost=int(costs[0]),
                required=int(required[0]),interval=max(1,int(interval[0])),cap=cap,curve=curve,
                scalar=b['after'],cd=cd))
    chars=[]
    for j in design['jobs']:
        stem=j.get('stem')
        if not stem:continue
        p=ROOT/'script/character'/stem/(stem+'.chr')
        if not p.exists():continue
        source=read(p)
        first=source.split('[growtype 1]',1)[0]
        base=max((tag(first,'physical attack') or [0])[0],(tag(first,'magical attack') or [0])[0])
        increments=[]
        for block in re.split(r'\[growtype \d+\]',source)[1:6]:
            a=tag(block,'physical attack');m=tag(block,'magical attack')
            if a or m:increments.append(max((a or [0])[0],(m or [0])[0]))
        if base and increments:chars.append((base,statistics.median(increments)))
    base_stat=statistics.median(p[0] for p in chars)
    stat_step=statistics.median(p[1] for p in chars)

    def line(pair,level):return pair[0]+(pair[1]-pair[0])*(level-1)/99
    def rotation(rows,level):
        remaining=3+2*(level-1);ranks={};used=0
        while remaining>0:
            choices=[]
            for s in rows:
                rank=ranks.get(s['id'],0)
                if (not rank and used>=6) or s['cost']>remaining or s['cost']<=0:continue
                cap=min(s['cap'],len(s['curve']),1+(level-s['required'])//s['interval'])
                if level<s['required'] or rank>=cap:continue
                before=s['curve'][rank-1] if rank else 0
                gain=s['scalar']*(s['curve'][rank]-before)/(100*s['cd']*s['cost'])
                choices.append((gain,s))
            if not choices:break
            _,s=max(choices,key=lambda x:x[0]);old=ranks.get(s['id'],0)
            ranks[s['id']]=old+1;remaining-=s['cost'];used+=not old
        selected=[s for s in rows if s['id'] in ranks]
        cast_rate=sum(1/s['cd'] for s in selected)
        # One second per ordinary cast is an explicit reference assumption;
        # retain ordinary attacks in the unoccupied part of the rotation.
        factor=min(1,.65/cast_rate) if cast_rate else 1
        skill=sum(s['scalar']*s['curve'][ranks[s['id']]-1]/(100*s['cd']) for s in selected)*factor
        basic=2*max(.35,1-cast_rate*factor)
        return skill+basic

    raw=(ROOT/'script/monster/commonmonsterbaseparameter.tbl').read_text('utf-8')
    cells=numbers(raw[raw.index('\n')+1:]);rows=[]
    hp_plan=json.loads((ROOT/'Server/server/content/combat-balance/hp-growth-cells.json').read_text('utf-8'))
    old_hp={e['level']:e['after'] for e in hp_plan['edits'] if e['rank']=='common'}
    for level in range(1,101):
        physical=line(medians[(0,'equipment physical attack')],level)
        magical=line(medians[(0,'equipment magical attack')],level)
        weapon=(physical+magical)/2
        stats=base_stat+stat_step*(level-1)
        for kind in range(1,12):
            axes=[line(medians[(kind,name)],level) for name in ['physical attack','magical attack'] if (kind,name) in medians]
            if axes:stats+=sum(axes)/len(axes)
        coefficient=statistics.median(rotation(sk,level) for sk in skills.values())
        defense=(cells[(level-1)*25+8]+cells[(level-1)*25+10])/2
        mitigation=100000/(100000+defense)
        output=weapon*(1+stats/250)*coefficient*mitigation/10
        rows.append(dict(level=level,weapon=weapon,main_stat=stats,rotation=coefficient,
                         defense=defense,mitigation=mitigation,output=output,hp=old_hp[level],
                         resistance=old_hp[level]/output))
    result=dict(revision='combat-reference-20261111',gear_count=len(panels),
        gear_medians=[dict(kind=k[0],field=k[1],endpoints=v,count=len(bins[k])) for k,v in medians.items()],
        builds=len(skills),character_count=len(chars),base_stat=base_stat,stat_step=stat_step,
        assumptions=['same rare tier with native level-linear panels','6 ordinary active skills, 3+2*(L-1) SP, actual caps/costs/growth',
                     'reference 1s per cast with 35% minimum basic-attack occupancy; no awakening burst',
                     'ordinary damage compression /10 and actual Common physical/magical defense',
                     'no assumed epic set, fixed pursuit, or unobserved player hit damage'],rows=rows)
    (WORK/'output-reference.json').write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
    print(json.dumps({k:result[k] for k in ['gear_count','builds','character_count','base_stat','stat_step']}))
    for r in rows:
        if r['level'] in (1,5,10,20,30,40,50,70,100):print({k:round(v,3) if isinstance(v,float) else v for k,v in r.items()})

if __name__=='__main__':
    import argparse
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work',type=Path,required=True)
    args=parser.parse_args();WORK=args.work;WORK.mkdir(parents=True,exist_ok=True);run()
