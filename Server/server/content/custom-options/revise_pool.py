"""One bounded revision: native mechanic selection, category budgets and prose.

Never replans installed IDs or rerolls saved equipment. Pack paths explicitly.
"""
from skill_catalog import ROOT, SCRIPT, TASK, read, registry, strings
from pathlib import Path
import json, re, gzip, base64, hashlib, sys
from presentation import revise, value as display_value, explain_sections

HERE=Path(__file__).parent
WORK=TASK/'文字与词池修订'

def category(d):
    if d['job']!='all' or d['family'].startswith('skill_levels_'):return 'skill'
    if d['family'].startswith(('power_cooldown_','quick_cooldown_','combo_','low_','sun_')):return 'mechanic'
    return 'general'

def prose(d):
    text=d['description'].replace('\\n','\n')
    if d['family'].startswith('charge_'):
        m=re.search(r'攻击力\+(\d+)%，该技能冷却时间\+(\d+)%',text)
        if m:return f'技能攻击力 +{m[1]}%\n冷却时间 +{m[2]}%'
    if d['family'].startswith('flow_'):
        m=re.search(r'冷却时间-(\d+)%，该技能攻击力-(\d+)%',text)
        if m:return f'冷却时间 -{m[1]}%\n技能攻击力 -{m[2]}%'
    return text.replace('[','「').replace(']','」').replace('；','；\n')

def plan():
    design=json.loads(read(HERE/'design.json'))
    recipe=json.loads(read(HERE/'native_curated.json'))
    assert len(design['definitions'])==4200,'Revision already applied or design changed'
    source_map=dict(registry(SCRIPT/'etc/newrandomoption/newrandomoption.lst','etc'))
    text_map=strings(SCRIPT/'string/newrandomoption.uv.str')
    changes={};audit=[]
    for d in design['definitions']:
        d['category']=category(d);d['description']=prose(d)
    used=set(source_map)
    for n,(source_id,name,kind) in enumerate(recipe['native_options']):
        ident=60216+n;assert ident not in used
        source='etc/newrandomoption/'+source_map[source_id]
        s=read(SCRIPT/source)
        body=re.search(r'\[parameter\](.*?)\[/parameter\]',s,re.S)[1]
        body=re.sub(r'\[buff option\].*?\[/buff option\]','',body,flags=re.S)
        ref=re.search(r'\[basic explain\]\s+\{S08\}<33::([^>]+)>',body)[1]
        description=recipe['description_overrides'].get(str(source_id),text_map[ref].replace('%%','%'))
        assert not re.search(r'%\.[0-9]|#+|攻击强化|需穿戴|需要穿戴',description),(source_id,description)
        body=re.sub(r'\[(?:basic|detail) explain\]\s+\{S08\}<33::[^>]+>','',body).strip()+'\n'
        cooldown=recipe.get('cooldown_overrides_ms',{}).get(str(source_id))
        if cooldown is not None:
            body,count=re.subn(r'(\[cooltime\]\s+)\d+',lambda m:m[1]+str(cooldown),body)
            assert count==1,(source_id,'cooltime')
        assert re.search(r'\[[a-z]',body) and len(body)>8,('description-only',source_id)
        d=dict(id=ident,family='native_'+str(source_id),name=name,description=description,
               body=body,tier=1,weight=120,job='all',growtypes=255,category=kind,
               sources=[source],capability='native-existing-package')
        revise(d)
        design['definitions'].append(d)
        key='local_custom_'+str(ident)
        path=f'etc/newrandomoption/local/option_{ident}.etc'
        changes[path]=('#PVF_File\n[is all random option]\n\t1\n[parameter]\n'+body+
            explain_sections(d)+'[/parameter]\n[random option level info index]\n\t-1\t-1\t-1\t-1\n').encode('utf-8-sig')
        audit.append(dict(id=ident,native_id=source_id,name=d['name'],category=kind,source=source,body=body,description=description))
    for d in design['definitions']:revise(d)
    # Rewrite only our stable localized keys. Short semantic lines avoid
    # embedding a second skill name inside the value paragraph.
    path='string/newrandomoption.uv.str';s=(SCRIPT/path).read_bytes().decode('utf-16-le')
    replacement={}
    for d in design['definitions']:
        key='local_custom_'+str(d['id'])
        text_value=display_value(d).replace('\n','\\n')
        replacement[key]=key+'>'+text_value
    lines=[]
    for line in s.splitlines(keepends=True):
        key=line.split('>',1)[0]
        if key in replacement:line=replacement.pop(key)+'\r\n'
        lines.append(line)
    s=''.join(lines)+'\r\n'+'\r\n'.join(replacement.values())+'\r\n'
    changes[path]=s.encode('utf-16-le')
    path='etc/newrandomoption/newrandomoption.lst'
    changes[path]=(read(SCRIPT/path).rstrip()+'\n'+''.join(f'\t{d["id"]}\n\tlocal/option_{d["id"]}.etc\n' for d in audit)).encode('utf-8-sig')
    path='etc/newrandomoption/randomoptiondropgroup.etc';s=read(SCRIPT/path)
    choices='\t'.join(f'{d["id"]}\t{d["weight"]}' for d in design['definitions'])
    for group in range(1001,1013):
        s,n=re.subn(r'\[random option type group\]\s+'+str(group)+r'\s+.*?\[/random option type group\]',
            lambda m:f'[random option type group]\n\t{group}\t{choices}\n[/random option type group]',s,flags=re.S)
        assert n==1
    changes[path]=s.encode('utf-8-sig')
    policy='#PVF_File\n'+''.join(f'[option category weight]\n\t`{k}`\t{v}\n[/option category weight]\n' for k,v in recipe['category_weights'].items())
    for d in design['definitions']:
        policy+=f'[option policy]\n\t{d["id"]}\t`{d["job"]}`\t{d["growtypes"]}\t`{d["family"]}`\t`{d["category"]}`\n[/option policy]\n'
    changes['etc/newrandomoption/localcustomoptions.cos']=policy.encode('utf-8-sig')
    # Native missing-name fallback uses postfix_<id>_<grade>. Existing tables
    # contain postfix102_1, whereas the screenshot exposed postfix_102_1.
    path='string/randomoption.uv.str';s=(SCRIPT/path).read_bytes().decode('utf-16-le')
    seal=json.loads(read(ROOT/'补丁合集/magic-seal/design.json'))
    names={a['id']:a['name'] for a in seal['affixes']+seal.get('retired_affixes',[])}
    for ident in seal['legacy_aura_replacements']:names[int(ident)]='力量'
    existing=dict(l.split('>',1) for l in s.splitlines() if '>' in l and not l.startswith('//'))
    aliases=[]
    for key,value in existing.items():
        m=re.fullmatch(r'postfix(\d+)_(\d+)',key)
        if not m:continue
        ident,grade=map(int,m.groups())
        if ident in names:value=f'[{names[ident]}：'+['C','B','A','S'][(grade-1)%4]+']'
        for alias in dict.fromkeys([f'postfix_{ident}_{grade}',f'postfix_{ident:03d}_{grade}']):
            if alias not in existing:aliases.append(alias+'>'+value)
    for ident,name in names.items():
        for grade in range(1,9):
            key=f'postfix_{ident}_{grade}'
            if key not in existing and not any(l.startswith(key+'>') for l in aliases):
                aliases.append(key+'>['+name+'：'+['C','B','A','S'][(grade-1)%4]+']')
    changes[path]=(s+'\r\n'+'\r\n'.join(aliases)+'\r\n').encode('utf-16-le')
    return design,changes,audit,len(aliases)

if __name__=='__main__':
    design,changes,audit,aliases=plan();WORK.mkdir(exist_ok=True)
    result=dict(options=len(design['definitions']),native_added=len(audit),paths=len(changes),postfix_aliases=aliases,category_weights={'general':40,'mechanic':35,'skill':25})
    (WORK/'native_selected.json').write_text(json.dumps(audit,ensure_ascii=False,indent=2),encoding='utf-8')
    (WORK/'plan.json').write_text(json.dumps(result,ensure_ascii=False,indent=2),encoding='utf-8')
    print(json.dumps(result),flush=True)
    if '--apply' in sys.argv:
        backup=WORK/'before.jsonl.gz';assert not backup.exists(),'Revision recipe already exists'
        with gzip.open(backup,'wt',encoding='utf-8') as f:
            for path,after in changes.items():
                p=SCRIPT/path;before=p.read_bytes() if p.exists() else None
                f.write(json.dumps(dict(path=path,before=base64.b64encode(before).decode() if before is not None else None,after_sha256=hashlib.sha256(after).hexdigest()))+'\n')
        for path,after in changes.items():(SCRIPT/path).write_bytes(after)
        (HERE/'design.json').write_text(json.dumps(design,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
        (WORK/'paths.txt').write_text('\n'.join(changes)+'\n',encoding='utf-8')
        print('Text revision applied; explicit PVF packing still required',flush=True)
