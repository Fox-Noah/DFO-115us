"""Add native APD-backed affixes to a prepared, unapplied seal recipe."""
from pathlib import Path
import gzip
import json
import re
from generate import HERE, ROOT, SCRIPT, TASK, BASE, read, line, tag, section, endpoints, TIME


def extend():
    design = json.loads(read(HERE/'design.json'))
    if design.get('native_appendages_extended'):
        return
    configs = {}
    with gzip.open(TASK/'before.jsonl.gz','rt',encoding='utf-8') as f:
        for raw in f:
            r = json.loads(raw)
            if r['path'].startswith('etc/'):
                configs[r['path']] = r
    registry = configs[BASE+'randomoption.lst']['after']
    ids = set(int(x) for x in re.findall(r'^\t(\d+)\s*$',registry,re.M))
    free = iter(i for i in range(1,256) if i not in ids)
    apd_path = 'list/appendage.lst'
    original_apds = read(SCRIPT/apd_path)
    apd_ids = set(int(x) for x in re.findall(r'^\t(\d+)\s*$',original_apds,re.M))
    next_id = 910001
    extra = {}
    apd_after = original_apds
    def apd(name, text):
        nonlocal next_id,apd_after
        while next_id in apd_ids: next_id += 1
        id = next_id;next_id += 1
        path = 'appendage/equipment/local_magic_seal/'+name+'.apd'
        extra[path] = text
        apd_after += line(id)+line(path)
        return id
    def affix(name, weight, build, note):
        nonlocal registry
        id = next(free)
        path = BASE+f'options/local_seal_{id}.etc'
        registry += line(id)+line(path[len(BASE):])
        text = '#PVF_File\n[dungeon]\n'+tag('option',id)
        for level in (1,5,*range(10,201,5)):
            text += tag('level',level)+build(level)+'[/level]\n'
        extra[path] = text
        d=dict(id=id,name=name,weight=weight,weapon_only=False,path=path,note=note)
        design['affixes'].append(d)
        return d
    def payload(tp, duration, strings='', ints='', floats=''):
        return '#PVF_File\n'+tag('type',tp)+tag('duration',duration)+tag('buff',0)+tag('icon image','')+line(0)+tag('max overlap',1)+section('string data',strings)+section('int data',ints)+section('float data',floats)+tag('create limit count',1)+tag('renewal appendage',1)
    armor = apd('temporary_super_armor',payload('super armor',3000))
    permanent = apd('permanent_super_armor',payload('super armor',0))
    affix('攻击触发霸体',30,lambda level:endpoints(tag('cooltime',15000)+tag('attack success',1),tag('probability',5)+tag('appendage',armor),tag('probability',15)+tag('appendage',armor),duration=3000),'命中5～15%，持续3秒，内置冷却15秒')
    affix('常驻霸体',10,lambda level:endpoints(TIME,tag('appendage',permanent),tag('appendage',permanent)), '原生super armor，非无敌，卸下装备清理')
    # Native skill-data-up APD strings are the exact grammar used by the
    # current Creature_cooltimedecrease.apd. Separate ids expose real amounts;
    # they never display an interpolated value the APD does not consume.
    for value,weight in [(2,35),(4,25),(6,15)]:
        strings='[all]\n'+line('`-1`')+'[all]\n[cooltime]\n'+line('`0`')+line('%')+line('`-'+str(value)+'`')
        id=apd(f'cooldown_{value}',payload('skill data up',0,strings,line(1,200,1)))
        affix(f'技能冷却缩短{value}%',weight,lambda level,id=id:endpoints(TIME,tag('appendage',id),tag('appendage',id)),f'固定{value}%的独立随机档；同ID全套最多一层，避免重复叠加')
    skill = apd('skill_attack',payload('skill attack bonus rate',0,line('all')+line('`-1`')+line('`-1`'),line(1),line('1.0')))
    def control(value):
        return tag('appendage',skill)+tag('appendage control','skill attack bonus rate')+line('int')+line(1,value)
    # Native float interpolation precedes conversion to APD int data. An
    # upper control endpoint of 5 makes the actual integer value 4 reachable.
    affix('技能攻击力',45,lambda level:endpoints(TIME,control(1),control(5)),'原生APD逐件int-data实际1～4%；默认SBR标签不使用')
    def multi(level):
        text=''
        for status in ['poison','bleeding','burn']:
            def body(prob,duration):
                return tag('duration',duration)+tag('probability',prob)+tag('active status',status)+line(min(200,level+10),max(5,round((20+level)*0.4)))
            text += endpoints(tag('attack success',1),body(3,1000),body(7,2500),target='enemy',duration=2500)
        return text
    affix('混合异常',45,multi,'中毒／出血／灼伤各自独立判定3～7%，可以同时触发')
    configs[BASE+'randomoption.lst']['after'] = registry
    postfix = configs[BASE+'randomizedoptionoverall2.etc']['after']
    new_defs=[d for d in design['affixes'] if d['path'] in extra]
    addition=''.join(line(d['id'])+''.join(line('`['+d['name']+' : '+q+']`') for q in ['C','B','A','S']*2) for d in new_defs)
    configs[BASE+'randomizedoptionoverall2.etc']['after']=postfix.replace('[/postfix]',addition+'[/postfix]',1)
    grouping=configs[BASE+'optiongrouping.etc']['after']
    insertion=''.join(line(d['id'],d['weight']) for d in new_defs)
    configs[BASE+'optiongrouping.etc']['after']=grouping.replace('[/option group]',insertion+'[/option group]')
    extra[apd_path] = apd_after
    for path,after in extra.items():
        configs[path]=dict(path=path,before=read(SCRIPT/path) if (SCRIPT/path).exists() else None,after=after)
    # Stream the large equipment recipe. Only the changed global tables and
    # new APDs are held in memory here; no script tree or archive copy.
    target=TASK/'before.next.jsonl.gz'
    count=added=0;seen=set()
    with gzip.open(TASK/'before.jsonl.gz','rt',encoding='utf-8') as src,gzip.open(target,'wt',encoding='utf-8') as dst:
        for raw in src:
            r=json.loads(raw)
            if r['path'] in configs: r=configs[r['path']];seen.add(r['path'])
            dst.write(json.dumps(r,ensure_ascii=False)+'\n');count+=1;added+=r['before'] is None
        for path,r in configs.items():
            if path not in seen: dst.write(json.dumps(r,ensure_ascii=False)+'\n');count+=1;added+=r['before'] is None
    target.replace(TASK/'before.jsonl.gz')
    with gzip.open(TASK/'before.jsonl.gz','rt',encoding='utf-8') as src,(TASK/'paths.txt').open('w',encoding='utf-8') as dst:
        for raw in src: dst.write(json.loads(raw)['path']+'\n')
    design.update(native_appendages_extended=True,modified_files=count,added_files=added,native_appendages=list(extra))
    design['unsupported']=['骰子：原生资源存在，未闭合可复用的触发/结果模板，本批不加入','连击增伤与专属收窄判定：独立判定窗口未闭合，本批不以普通连击加成冒充']
    (HERE/'design.json').write_text(json.dumps(design,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
    print(json.dumps(dict(affixes=len(design['affixes']),modified_files=count,added_files=added),ensure_ascii=False))


if __name__=='__main__': extend()
