"""Native quality names and description projections from the actual recipe."""
import gzip
import json
import re
from generate import HERE, TASK, SCRIPT, read, line, tag


def polish(descriptions_only=False):
    TASK.mkdir(parents=True,exist_ok=True)
    design=json.loads(read(HERE/'design.json'))
    all_affixes=design['affixes']+design.get('retired_affixes',[])
    selected={a['path'] for a in all_affixes}
    selected.add('etc/randomoption/randomizedoptionoverall2.etc')
    selected.add('etc/randomoption/optiontext.etc')
    records={}
    if descriptions_only:
        for path in selected:
            source=read(SCRIPT/path)
            records[path]=dict(path=path,before=source,after=source)
    else:
        with gzip.open(TASK/'before.jsonl.gz','rt',encoding='utf-8') as src:
            for raw in src:
                r=json.loads(raw)
                if r['path'] in selected: records[r['path']]=r
    path='etc/randomoption/randomizedoptionoverall2.etc';r=records[path];text=r['after']
    pattern=r'\[choose postfix\].*?\[choose postfix\]'
    assert len(re.findall(pattern,text,re.S))==1
    bins=''.join(line(a,b,g) for _ in range(2) for a,b,g in [(0,25,1),(25,60,2),(60,85,3),(85,101,4)])
    text=re.sub(pattern,lambda m:'[choose postfix]\n'+bins+'[choose postfix]',text,flags=re.S)
    ids={a['id'] for a in design['affixes']}
    for name in ['unable to modify postfix grade','gradeless postfix']:
        pattern=r'(\['+name+r'\])(.*?)(\[/'+name+r'\])'
        m=re.search(pattern,text,re.S)
        assert m,name
        values=[int(x) for x in re.findall(r'-?\d+',m[2])]
        body=line(*(x for x in values if x not in ids))
        text=text[:m.start(2)]+'\n'+body+text[m.end(2):]
    r['after']=text
    option_path='etc/randomoption/optiontext.etc'
    option_before=read(SCRIPT/option_path)
    text=option_before
    fallback={a['id']:a['name']+'（数值随装备等级和品质变化）' for a in all_affixes}
    fallback.update({int(id):'仅自身力量加成（旧光环已移除）' for id in design['legacy_aura_replacements']})
    # The existing native function has explicit id-based printf cases. Every
    # replacement string is literal text, so it remains safe outside the
    # construction context as well as when the bridge is disabled.
    entries=re.findall(r'^\t(\d+)\r?\n(.*?)(?=^\t\d+\r?$|^\[/option text\])',text,re.M|re.S)
    original={int(id):body for id,body in entries}
    for id,desc in fallback.items(): original[id]=line('`'+desc+'`')*2
    text='#PVF_File\n[option text]\n'+''.join(line(id)+body for id,body in sorted(original.items()))+'[/option text]\n'
    records[option_path]=dict(path=option_path,before=option_before,after=text)
    def descriptor(a,level):
        src=records[a['path']]['after']
        blocks=list(re.finditer(r'\[level\]\n\t(\d+)\n(.*?)\[/level\]',src,re.S))
        block=next((m[2] for m in reversed(blocks) if int(m[1])<=level),blocks[0][2])
        name=a['name'];kind=0;low=high=0;divisor=1
        if '属性攻击' in name and '强化' not in name or '冷却缩短' in name and '[stat by condition]' not in block or name=='常驻霸体':
            return 0,0,0,1
        simple=re.search(r'^\[(physical attack|magical attack|physical defense|magical defense|equipment physical attack|equipment magical attack|attack speed|cast speed|move speed|fire attack|water attack|dark attack|light attack)\]\n\t(-?\d+)\t(-?\d+)',block,re.M)
        if simple:
            low,high=int(simple[2]),int(simple[3]);kind=1
            if 'speed' in simple[1]:kind=2;divisor=10
        elif '[separate attack]' in block:
            vals=re.search(r'\[separate attack\]\n\t([^\n]+)',block)[1].split('\t');low,high=int(vals[0]),int(vals[2]);kind=1
        elif '[stat]' in block:
            values=re.findall(r'\[stat\]\n\t[^\n]+\n\t([^\n]+)\n\t(-?\d+)',block)
            low,high=int(values[0][1]),int(values[len(values)//2][1]);kind=2 if values[0][0]=='%' else 1
        elif '[stat by condition]' in block:
            values=re.findall(r'\[stat by condition\]\n\t`?(?:all attack bonus rate|skill cool time)`?\n\t`?%`?\n\t(-?\d+)',block)
            assert len(values)==2,(name,block[:160])
            low,high=map(int,values);kind=2
            if 'skill cool time' in block: low,high,kind=abs(low),abs(high),5
        elif '[probability]' in block:
            values=re.findall(r'\[probability\]\n\t(\d+)',block);low,high=int(values[0]),int(values[1]);kind=3 if '异常' in name or name.startswith('攻击附加') else 4
        elif '[appendage control]' in block and name=='技能攻击力':
            values=re.findall(r'\[appendage control\]\n\tskill attack bonus rate\n\tint\n\t1\t(\d+)',block);low,high=map(int,values);kind=2
        else:
            values=re.findall(r'\[(?:unique increase damage|unique increase critical damage|add absolute damage buff)\]\n\t-?\d+\n(?:\tall\n)?\t%\n\t(\d+)',block)
            assert len(values)==2,(name,block[:160])
            low,high=map(int,values);kind=2
        return kind,low,high,divisor
    lines=['#pragma once','#include <cstdint>','namespace magic_seal {','struct Spec { unsigned id; const wchar_t* name; unsigned kind, divisor; int bounds[41][2]; unsigned nativeCode{}, nativeIndex{}, nativeMode{}; };','inline constexpr Spec Specs[] = {']
    levels=(1,5,*range(10,201,5))
    desc_rows=[]
    for a in all_affixes:
        values=[descriptor(a,level) for level in levels]
        kind,_,_,divisor=values[0]
        assert all(x[0]==kind and x[3]==divisor for x in values)
        # Generic THEN payloads interpolate floats in the native builder.
        # Read the resulting operation amount in the formatter, rather than
        # claiming the integer-field interpolation is also their formula.
        native_code=native_index=native_mode=0
        source=records[a['path']]['after']
        for token,code,index in [('stat',13,3),('stat by condition',37,3),
                                 ('unique increase damage',71,3),
                                 ('unique increase critical damage',72,3),
                                 ('add absolute damage buff',76,4)]:
            if '['+token+']' in source:
                native_code,native_index=code,index
                break
        if not native_code and kind in (3,4): native_code,native_index=4,1
        if a['id']==181:
            assert '[appendage control]\n\tskill attack bonus rate\n\tint\n\t1\t' in source
            native_code,native_index,native_mode=64,4,1
        bounds=','.join('{'+str(x[1])+','+str(x[2])+'}' for x in values)
        lines.append('{'+str(a['id'])+',L"'+a['name']+'",'+str(kind)+','+str(divisor)+',{'+bounds+'},'+str(native_code)+','+str(native_index)+','+str(native_mode)+'},')
        desc_rows.append(dict(id=a['id'],kind=kind,divisor=divisor,native_code=native_code,native_index=native_index,native_mode=native_mode,bounds=[[x[1],x[2]] for x in values]))
    # Already-owned aura ids keep the exact self-strength replacement useful
    # and readable; they never return to the new random pool.
    template=next(x for x in desc_rows if x['id']==15)
    for id in design['legacy_aura_replacements']:
        bounds=','.join('{'+str(x[0])+','+str(x[1])+'}' for x in template['bounds'])
        lines.append('{'+str(id)+',L"自身力量",1,1,{'+bounds+'}},')
    lines+=['};','inline const Spec* Find(unsigned id) { for (const auto& s : Specs) if(s.id==id) return &s; return nullptr; }','}']
    (HERE/'descriptions.h').write_text('\n'.join(lines)+'\n',encoding='utf-8')
    (TASK/'description_projection.json').write_text(json.dumps(desc_rows,indent=2)+'\n',encoding='utf-8')
    if descriptions_only:
        print(json.dumps(dict(descriptions=len(desc_rows),active_affixes=len(design['affixes']),retired_affixes=len(design.get('retired_affixes',[])),source='current script tree',archive_modified=False)))
        return
    tmp=TASK/'before.polish.jsonl.gz';seen=set();count=added=0
    with gzip.open(TASK/'before.jsonl.gz','rt',encoding='utf-8') as src,gzip.open(tmp,'wt',encoding='utf-8') as dst:
        for raw in src:
            r=json.loads(raw)
            if r['path'] in records:r=records[r['path']];seen.add(r['path'])
            dst.write(json.dumps(r,ensure_ascii=False)+'\n');count+=1;added+=r['before'] is None
        for path,r in records.items():
            if path not in seen:dst.write(json.dumps(r,ensure_ascii=False)+'\n');count+=1;added+=r['before'] is None
    tmp.replace(TASK/'before.jsonl.gz')
    with gzip.open(TASK/'before.jsonl.gz','rt',encoding='utf-8') as src,(TASK/'paths.txt').open('w',encoding='utf-8') as dst:
        for raw in src:dst.write(json.loads(raw)['path']+'\n')
    design.update(modified_files=count,added_files=added,description_bridge=True)
    (HERE/'design.json').write_text(json.dumps(design,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
    print(json.dumps(dict(files=count,added=added,descriptions=len(desc_rows))))


if __name__=='__main__':
    import argparse
    parser=argparse.ArgumentParser();parser.add_argument('--descriptions-only',action='store_true')
    polish(parser.parse_args().descriptions_only)
