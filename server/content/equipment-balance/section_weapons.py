"""Retire the obsolete attack-stage gates of 74 explicitly reviewed weapons.

The 115US reader supports triggers in level sections. This is a deliberate
conversion to an immediately usable base affix for the current 1..100 loot,
not a claim that native level sections are invalid. Support sections stay put.
"""
from pathlib import Path
import argparse,json,re,zipfile
from pvf_text import units,payload,numbers,leaves
from nominal import collect,gain

ROOT=Path(__file__).resolve().parents[4]
DESIGN=Path(__file__).with_name('growth-weapon-design.json')
PRIMARY=('physical attack','magical attack')
TRI=('equipment physical attack','equipment magical attack','separate attack')
CORE=(*PRIMARY,*TRI,'all attack bonus rate')

def explanation(profile):
    p=profile
    return f"力量、 智力 +{p['primary_percent']}%%\\n物理、 魔法、 独立攻击力 +{p['attack_percent']}%%\\n最终伤害 +{p['final_percent']}%%"

def validate_converted(text,profile):
    root=units(text)
    expected={k:profile['primary_percent'] if k in PRIMARY else profile['attack_percent'] if k in TRI else profile['final_percent'] for k in CORE}
    assert trigger_values(text)==expected
    assert sum(k=='if' for k,u,a,b in root)==1
    assert not any(k=='level section explain' for k,u,a,b in root)
    for k,u,a,b in root:
        if k=='level section ability':assert not any(tag=='if' for tag,*_ in units(stage_body(u)))
    for tag in ('basic explain','detail explain'):
        found=[re.search(r'`([^`]*)`',u)[1] for k,u,a,b in root if k==tag]
        assert found==[explanation(profile)]
    for k,u,a,b,lla in leaves(text):
        if k in PRIMARY:
            assert lla and max(numbers(payload(u)))<=profile['primary_cap']
    score=gain(collect(text,True)[0]);assert 45<=score<=55

def stage_body(unit):
    start=unit.find('\n')+1;stop=unit.rfind('[/level section ability]')
    return unit[start:stop]

def trigger_values(unit):
    result={}
    for tag,v,a,b in units(unit):
        if tag=='if':
            then=v.split('[/if]',1)[1]
            for kind,w,c,d in units(then):
                if kind!='then':continue
                for k,s,e,f in units(w[w.find('\n')+1:w.rfind('[/then]')]):
                    if k=='stat by condition':
                        m=re.fullmatch(r'\s*`?([^`\n]+?)`?\s+`?%`?\s+(-?\d+)\s*',payload(s))
                        assert m,s
                        result[m[1].strip()]=int(m[2])
    return result

def repair(text,profile):
    root=units(text)
    # The exact scope has no independent root attack trigger to merge with.
    assert not any(k in ('if','basic explain','detail explain') for k,u,a,b in root)
    stages=[(u,a,b) for k,u,a,b in root if k=='level section ability']
    assert [int(numbers(stage_body(u).split('[',1)[0])[0]) for u,a,b in stages]==[0,20,30,40,50,60,70,80,90,100]
    terminal=stage_body(stages[-1][0]);expected={k:22 if k in PRIMARY else 23 if k in TRI else profile['source_final'] for k in CORE}
    assert trigger_values(terminal)==expected
    original_trigger=next(u for k,u,a,b in units(terminal) if k=='if')
    edits=[];support=0
    for u,a,b in stages:
        body=stage_body(u);children=units(body);kept=[]
        level=int(numbers(body.split('[',1)[0])[0])
        for k,v,c,d in children:
            assert k in ('if','level section explain','buff option'),k
            if k=='buff option':kept.append(v);support+=1
            elif k=='level section explain' and '- 辅助职业专属属性' in v:
                value=re.search(r'`([^`]*)`',v)[1]
                suffix=value[value.index('- 辅助职业专属属性'):]
                kept.append('[level section explain]\n\t`'+suffix+'`\n')
        replacement='[level section ability]\n\t'+str(level)+'\n'+''.join(kept)+'[/level section ability]\n' if kept else ''
        edits.append((a,b,replacement))
    # Every member also had an orphaned level-60 attack explanation at root.
    for k,u,a,b in root:
        if k=='level section explain':edits.append((a,b,''))
    flat=[]
    for k,u,a,b,lla in leaves(text):
        if k not in PRIMARY:continue
        assert lla,(k,'unexpected fixed root primary field')
        n=numbers(payload(u));assert len(n)==2
        flat.append((k,n,a,b))
    endpoint=max(n[-1] for k,n,a,b in flat);assert endpoint>0
    factor=profile['primary_cap']/endpoint
    for k,n,a,b in flat:
        vals=[max(1,round(v*factor)) if v>0 else v for v in n]
        edits.append((a,b,'['+k+']\n\t'+'\t'.join(f'{v:g}' for v in vals)+'\n'))
    for a,b,value in sorted(edits,reverse=True):text=text[:a]+value+text[b:]
    amounts={k:profile['primary_percent'] if k in PRIMARY else profile['attack_percent'] if k in TRI else profile['final_percent'] for k in CORE}
    pattern=r'(\[stat by condition\]\s*\n\s*(`?[^`\n]+`?)\s*\n\s*%\s*\n\s*)\d+'
    # Capturing the label separately keeps IDs, timers and condition values out
    # of the replacement set. Values here come from the inspected source unit.
    changed=0
    def replace(m):
        nonlocal changed
        key=m[2].strip('` \t');assert key in amounts,key
        changed+=1;return m[1]+str(amounts[key])
    trigger=re.sub(pattern,replace,original_trigger);assert changed==6
    p=profile
    prose=explanation(profile)
    text+='[basic explain]\n\t`'+prose+'`\n[detail explain]\n\t`'+prose+'`\n'+trigger
    score=gain(collect(text,True)[0]);assert 45<=score<=55,score
    validate_converted(text,profile)
    return text,dict(known_level100=score,core_gain=(1+p['primary_percent']/100)*(1+p['attack_percent']/100)*(1+p['final_percent']/100)*100-100,support_sections=support)

def main():
    ap=argparse.ArgumentParser();ap.add_argument('--work',type=Path,required=True);ap.add_argument('--apply',action='store_true');a=ap.parse_args()
    design=json.loads(DESIGN.read_text('utf8'));pending=[];report=[]
    for row in design['equipment']:
        file=ROOT/'script'/row['path'];raw=file.read_bytes();text=raw.decode('utf-8-sig').replace('\r\n','\n')
        profile=design['profiles'][row['profile']]
        if not any(k=='level section explain' for k,u,c,d in units(text)):
            # A completed conversion is uniquely identified by its root effect
            # and complete bound prose; do not overwrite a changed definition.
            validate_converted(text,profile)
            continue
        after,stats=repair(text,profile)
        pending.append((row['path'],raw,(b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b'')+after.encode('utf8')))
        report.append(dict(row,**stats))
    a.work.mkdir(parents=True,exist_ok=True)
    if not pending:
        print(json.dumps(dict(paths=0,noop=True,receipts_preserved=True)))
        return
    if a.apply:
        with zipfile.ZipFile(a.work/'sections-before.zip','x',zipfile.ZIP_DEFLATED) as z:
            for path,raw,new in pending:z.writestr(path,raw)
        for path,raw,new in pending:
            file=ROOT/'script'/path;assert file.read_bytes()==raw;file.write_bytes(new)
    (a.work/'section-changes.json').write_text(json.dumps(report,ensure_ascii=False,indent=2),'utf8')
    (a.work/'paths.txt').write_text('\n'.join(path for path,raw,new in pending)+'\n','utf8')
    print(json.dumps(dict(paths=len(pending),applied=a.apply,min_gain=min((r['known_level100'] for r in report),default=0),max_gain=max((r['known_level100'] for r in report),default=0),support=sum(r['support_sections'] for r in report))))

if __name__=='__main__':main()
