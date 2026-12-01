"""Author the compact skill tree from current native SKL/CHR data."""
from pathlib import Path
from collections import Counter
import re, json, argparse, math, zipfile
import sp_anchor
import awakening_levels
import awakening_growth

ROOT = Path(__file__).resolve().parents[4]
SCRIPT = ROOT / 'script'
WORK = ROOT / '任务区/全职业天赋技能重构_20261022'
DESIGN = Path(__file__).with_name('design.json')
TAG = re.compile(r'`(?:\\.|[^`\\])*`|(?m:^\[([^\]\r\n]+)\][ \t]*\r?$)')
NUM = re.compile(r'(?<![\w.])-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?')
SKILL_TEXT=None
INITIAL_SKILL_POINTS=3
POINTS_PER_LEVEL=2
POLICY_VERSION=sp_anchor.load()['talent_policy_version']
# Explicitly reviewed defensive/escape functions, not a name-only classifier.
FUNCTIONAL_KEYS={(0,1),(0,7),(1,8),(2,10),(3,3),(5,10),(6,25),(7,8),
                 (11,4),(11,6),(11,10),(12,3),(13,6),(14,5)}
SINGLE_COST_FUNCTIONS={'强化 - 后跳','防御姿态','自动防御','迅步闪避'}

def read(path): return path.read_text(encoding='utf-8-sig')
def load_design():return json.loads(DESIGN.read_text(encoding='utf8'))
def registry(path, suffix):
    return [(int(i), p.lower()) for i,p in re.findall(r'(?m)^\s*(\d+)\s*\n\s*(\S+\.'+suffix+r')', read(path))]

def blocks(text):
    tags=[m for m in TAG.finditer(text) if m[1] is not None]
    return [(m[1], m.start(), m.end(), tags[i+1].start() if i+1<len(tags) else len(text)) for i,m in enumerate(tags)]

def meta(text):
    out={}; skip=set()
    for tag,start,end,stop in blocks(text):
        if tag.startswith('/'):
            skip.discard(tag[1:]); continue
        if tag in ('vp explain','explain group','preset info','variation point','dungeon','pvp','skill option tooltip'):
            skip.add(tag); continue
        if not skip and tag not in out:
            out[tag]=(start,end,stop,text[end:stop].strip())
    return out

def ints(fields,tag):
    return [int(v) for v in re.findall(r'-?\d+',fields.get(tag,(0,0,0,''))[3])]
def tables(text,tag='level info'):
    return [(a,b,c,[float(x) for x in NUM.findall(text[b:c])]) for t,a,b,c in blocks(text) if t==tag]
def label(fields,tag): return fields.get(tag,(0,0,0,''))[3].strip('`')

def native_grant_cells(body,tag,managed):
    """Retain native free ranks; awakening attacks remain paid talents."""
    values=[int(v) for v in NUM.findall(body)];width=3 if tag=='skill' else 2;out=[]
    for i in range(0,len(values),width):
        row=values[i:i+width];p=managed.get(row[0])
        if p:
            if p['kind']=='awakening':continue
            row[1]=1
            if width==3:row[2]=min(row[2],p['new_required'])
        out.extend(row)
    return out

def learning_caps(row,cap,fields=None):
    """Rescale rank limits within the original profession/stage channels."""
    caps=row['caps'];aw=row['awakening']
    oldcap=max(caps+aw+[row['maximum'][0] if not any(caps+aw) else 1])
    def converted(values):
        return [min(cap,max(1,round(v*cap/oldcap))) if v>0 else 0 for v in values]
    base=converted(caps)
    # A wholly unused cap table delegates ownership to the fitness fields.
    # Give those same professions the new paid-rank limit; never use this
    # fallback for a skill with any live awakening-stage cap.
    if not any(caps+aw) and fields is not None:
        fit=ints(fields,'skill fitness growtype')+ints(fields,'skill fitness second growtype')
        if fit:base=[cap if i in fit else 0 for i in range(max(6,max(fit)+1))]
    return base,converted(aw)

def properties(text):
    global SKILL_TEXT
    if SKILL_TEXT is None:
        SKILL_TEXT=dict(s.split('>',1) for s in (SCRIPT/'string/skill.uv.str').read_bytes().decode('utf-16-le').splitlines() if '>' in s and not s.lstrip().startswith('//'))
    out={}
    for t,a,b,e in blocks(text):
        if t!='tooltip data': continue
        # Tooltip blocks end explicitly; selectors after the text bind columns.
        end=text.find('[/tooltip data]',e)
        body=text[b:end] if end>=0 else ''
        m=re.search(r'(?:\{S08\})?<12::([^>]+)>|`(?:\\.|[^`\\])*`',body)
        if not m: continue
        template=(SKILL_TEXT.get(m[1],'') if m[1] else m[0][1:-1]).replace('\\n','\n')
        slots=list(re.finditer(r'<(?:quorum|int|float|decimal|integer)[^>]*>',template))
        args=re.findall(r'(?m)^\s*(level|static|damage)\s*\n\s*(\d+)\s+([-\d.]+)',body[m.end():])
        if len(slots)!=len(args):continue
        for slot,(selector,index,scale) in zip(slots,args):
            if selector!='level':continue
            name=template[:slot.start()].split('\n')[-1].strip(' :：-')
            out[int(index)]=name
    return out

def plan_skill(row,text):
    f=meta(text)
    if row['id']>=451 or row['name'] in ('基础精通','物品分解') or not row['maximum'] or row['maximum'][0]<=0 or not row['required'] or not row['cost'] or row['feature']:
        return None
    if not row['name'] or re.search(r'不使用|未使用|废弃|임시|unused',row['name'],re.I):return None
    # Legacy TP rows use another currency and are not ordinary SP nodes.
    if 'special purchase cost' in f:return None
    caps=row['caps']; aw=row['awakening']; oldcap=max(caps+aw+[row['maximum'][0] if not any(caps+aw) else 1])
    oldstep=(row['interval'] or [1])[0] or 1
    normal=max(1,min(oldcap,1+(100-row['required'][0])//oldstep))
    prop=properties(text)
    shapes={i:n for i,n in prop.items() if re.search('数量|次数|发射数|弹数|范围|半径|大小|蓄气|蓄力|攻击间隔|发射间隔',n) and not re.search('攻击力|增加率|减少率|最大.*目标',n)}
    tab=tables(text)
    varying=[]
    if tab and tab[0][3] and tab[0][3][0]>0:
        vals=tab[0][3];width=int(vals[0]);matrix=[vals[1+i*width:1+(i+1)*width] for i in range((len(vals)-1)//width)]
        for i,n in shapes.items():
            if i<width and len({r[i] for r in matrix[:normal]})>1:varying.append(i)
    passive=row['type']=='[passive]'
    buff='buff skill' in f and 'normal attack skill' not in f
    awakening=not passive and row['required'][0] in (50,85,100)
    cooldown=(row['cooldown'][0][0] if row['cooldown'] and row['cooldown'][0] else 0)/1000
    functional=(row['job'],row['id']) in FUNCTIONAL_KEYS
    if functional:kind='utility';interval=10;cap=1;reason='格挡、防护或被击脱身功能：1SP一次精通'
    elif awakening:kind='awakening';interval=15;cap=1;reason='觉醒：一次投入，按冷却与施放形态保留爆发定位'
    elif (passive or buff) and not varying:
        kind='numeric_passive' if passive else 'numeric_buff';interval=10;cap=1;reason='纯数值被动或增益：合并原可学成长为一次投入'
    elif normal==1:
        kind='utility';interval=10;cap=1;reason='单点解锁动作或职业机制'
    else:
        summon=bool(re.search('召唤|契约|精灵|召唤兽',row['name']))
        control=bool(re.search('抓取|束缚|眩晕|聚集',label(f,'basic explain')))
        interval=15 if cooldown>=25 or summon or (control and cooldown>=12) or (passive and varying) else 10
        cap=1+99//interval
        kind='mechanical_passive' if passive else 'summon' if summon else 'burst' if cooldown>=25 else 'control' if control else 'rotation'
        reason=('形态成长：保留可识别的次数、范围或蓄力变化' if varying else '长循环爆发或召唤，投入更稀疏' if interval==15 else '常用循环技能，保留持续投入空间')
    cost=[sp_anchor.cost_for(row,kind=kind,buff=buff)]
    maximum=1 if row['maximum']==[1] else 10 if cap==1 else cap*2
    newcaps,newaw=learning_caps(row,cap,f)
    # First rank preserves the current low-rank identity. Full investment spans
    # the old realistically learnable curve; extra ranks continue that curve.
    sample_start=normal if cap==1 else 1
    sample_end=normal
    if cap==1:
        samples=[min(row['maximum'][0],normal+(r-1)) for r in range(1,maximum+1)]
    else:
        samples=[min(row['maximum'][0],1+(r-1)*(normal-1)/(cap-1)) for r in range(1,maximum+1)]
    # Modern damage info does not universally read level-info column zero.
    # Give every invested rank a clear gain through the native damage consumer.
    per_rank=0.40 if kind=='rotation' else 0.55 if kind=='burst' else 0.30 if kind in ('summon','control','mechanical_passive') else 0.25
    cls=(row['skillclass'] or [1])[0]; native={2:8,3:12,5:17}.get(cls,1)
    oldfactor=1+(native-1)*(normal-1)/69
    if awakening:
        # Long, committed awakenings buy burst rather than strictly superior DPS.
        efficiency=(max(cooldown,30)/135)**0.75
        start=oldfactor*efficiency
        curve=[start*(1+0.08*(r-1)) for r in range(1,maximum+1)]
    elif cap==1:curve=[oldfactor*(1+0.10*(r-1)) for r in range(1,maximum+1)]
    else:curve=[1+per_rank*(r-1) for r in range(1,maximum+1)]
    result = dict(**row,kind=kind,reason=reason,new_cost=cost,new_required=awakening_levels.required_level(row['required'][0]) if awakening else 1,
        new_interval=interval,new_cap=cap,new_maximum=maximum,new_caps=newcaps,new_awakening=newaw,
        old_learnable=normal,samples=samples,damage_curve=curve,mechanical_columns=varying,properties=prop,
        cooldown_seconds=cooldown)
    import g_series
    return g_series.plan(awakening_growth.plan(result))

def replace_meta(text,updates,remove=()):
    f=meta(text); edits=[]
    for tag,value in updates.items():
        if tag in f:
            a,b,e,_=f[tag];edits.append((b,e,'\n\t'+'\t'.join(map(str,value))+'\n'))
        else:
            # Keep learning fields beside the existing required-level field.
            # An unindented empty line is an S03 token, not presentation space.
            insertion=f['required level'][2] if 'required level' in f else next(
                (a for t,a,_,_ in blocks(text) if t in ('dungeon','pvp')),len(text))
            edits.append((insertion,insertion,'['+tag+']\n\t'+'\t'.join(map(str,value))+'\n'))
    for tag in remove:
        if tag in f:
            a,b,e,_=f[tag]
            if tag=='fixed level skill':
                close=text.find('[/fixed level skill]',b)
                if close>=0:e=close+len('[/fixed level skill]')+1
            edits.append((a,e,''))
    for a,b,value in sorted(edits,reverse=True):text=text[:a]+value+text[b:]
    return clean_blank_records(text)

def clean_blank_records(text):
    """Drop empty S03 records, preserving quoted newlines and TAB-only S06."""
    out=[];quoted=False;escaped=False
    for line in text.splitlines(keepends=True):
        if not quoted and not line.rstrip('\r\n'):continue
        out.append(line)
        for char in line:
            if escaped:escaped=False
            elif char=='\\':escaped=True
            elif char=='`':quoted=not quoted
    return ''.join(out)

def relocate_added_learning_fields(text,original):
    """Repair existing output without replaying damage/MP curve authoring."""
    old=meta(original);current=meta(text);edits=[];added=[]
    for tag in ('required level range','growtype maximum level'):
        if tag not in old and tag in current:
            start,begin,end,_=current[tag]
            added.append('['+tag+']\n'+text[begin:end].lstrip('\r\n'))
            edits.append((start,end,''))
    for start,end,value in sorted(edits,reverse=True):text=text[:start]+value+text[end:]
    if added:
        insertion=meta(text)['required level'][2]
        text=text[:insertion]+''.join(added)+text[insertion:]
    return clean_blank_records(text)

def restore_learning_eligibility(text,original,plan):
    """Restore stage/replacement gates without replaying numeric growth."""
    updates={};remove=[]
    for tag,key in (('growtype maximum level','new_caps'),('awakening maximum level','new_awakening')):
        if plan[key]:updates[tag]=plan[key]
        else:remove.append(tag)
    text=replace_meta(text,updates,remove)
    tags={'awakening','enable by third awakening quest'}
    gate_tags=tags|{'/'+t for t in tags}
    # Restore every occurrence, including repeated declarations and declarations
    # inside native mode blocks. Anchor by tag occurrence, not a top-level map.
    spans=[(a,e) for t,a,_,e in blocks(text) if t in gate_tags]
    for a,e in sorted(spans,reverse=True):text=text[:a]+text[e:]
    anchors={};seen=Counter()
    for t,a,_,_ in blocks(text):
        anchors[t,seen[t]]=a;seen[t]+=1
    old=blocks(original);occurrences=[];seen=Counter()
    for t,_,_,_ in old:
        occurrences.append(seen[t]);seen[t]+=1
    edits=[]
    for i,(tag,start,_,end) in enumerate(old):
        if tag not in tags:continue
        nextindex=i+1
        if nextindex<len(old) and old[nextindex][0]=='/'+tag:
            end=old[nextindex][3];nextindex+=1
        insertion=next((anchors[t,occurrences[j]] for j in range(nextindex,len(old))
            if (t:=old[j][0]) not in gate_tags and (t,occurrences[j]) in anchors),len(text))
        edits.append((insertion,i,original[start:end]))
    for a,_,value in sorted(edits,reverse=True):text=text[:a]+value+text[a:]
    return clean_blank_records(text)

def fmt(v):
    return str(int(round(v))) if abs(v-round(v))<0.00001 else format(v,'.7g')

def complete_level_rows(text,maximum):
    """Keep constant native parameters available at every allowed bonus rank."""
    edits=[];completed=[]
    for ordinal,(_,start,stop,values)in enumerate(tables(text)):
        if not values or values[0]<=0:continue
        width=int(values[0]);tokens=NUM.findall(text[start:stop])
        if len(tokens)!=1+width or maximum<=1:continue
        row=tokens[1:]
        edits.append((start,stop,'\n\t'+tokens[0]+'\t'+'\t'.join(row*maximum)+'\n'))
        completed.append(dict(ordinal=ordinal,width=width,from_rows=1,to_rows=maximum,values=row))
    for start,stop,value in reversed(edits):text=text[:start]+value+text[stop:]
    return text,completed

def remap_tables(text,p):
    edits=[]
    native_tables=tables(text)
    for a,b,e,values in native_tables:
        if not values or values[0]<=0:continue
        width=int(values[0]);count=(len(values)-1)//width
        if len(values)!=1+width*count:
            other={int(v[0]) for _,_,_,v in native_tables if v and v[0]>0 and (len(values)-1)%int(v[0])==0}
            if len(other)!=1:raise ValueError((p['path'],'ambiguous table shape',width,len(values)))
            width=other.pop();count=(len(values)-1)//width
            p.setdefault('table_repairs',[]).append(dict(old_width=int(values[0]),width=width))
        matrix=[values[1+i*width:1+(i+1)*width] for i in range(count)]
        if count<2:continue
        out=[]
        for sample in p['samples']:
            pos=min(count-1,max(0,sample-1));lo=int(pos);hi=min(count-1,lo+1);f=pos-lo
            for col in range(width):
                # Unknown columns can contain enums or asset IDs. Keep a real
                # source row for them; only named numeric properties interpolate.
                name=p['properties'].get(col,p['properties'].get(str(col),''))
                if name and not re.search('种类|类型|索引|编号|模式',name):
                    val=matrix[lo][col]*(1-f)+matrix[hi][col]*f
                else:val=matrix[round(pos)][col]
                # Native integer columns (counts/flags/indices) remain integers.
                if all(row[col]==int(row[col]) for row in matrix):val=round(val)
                out.append(val)
        edits.append((b,e,'\n\t'+str(width)+'\t'+'\t'.join(fmt(v) for v in out)+'\n'))
    for a,b,value in sorted(edits,reverse=True):text=text[:a]+value+text[b:]
    # The native MP endpoints interpolate across maximum level. Compress both
    # endpoints with the same rank mapping, including inherited zero-MP skills.
    edits=[]
    for a,b,e,vals in tables(text,'consume MP'):
        if len(vals)!=2:continue
        last=max(1,p['maximum'][0]-1)
        remapped=[vals[0]+(vals[1]-vals[0])*(s-1)/last for s in (p['samples'][0],p['samples'][-1])]
        edits.append((b,e,'\n\t'+'\t'.join(str(round(x)) for x in remapped)+'\n'))
    for a,b,value in sorted(edits,reverse=True):text=text[:a]+value+text[b:]
    return complete_level_rows(text,p['new_maximum'])[0]

def survey():
    rows=[]; jobs=[]
    for job,rel in registry(SCRIPT/'list/character.lst','chr'):
        chrtext=read(SCRIPT/rel); stem=Path(rel).stem
        lst=SCRIPT/'skill'/(stem+'skill.lst')
        if not lst.exists(): lst=SCRIPT/'skill'/(stem+'.lst')
        jobs.append(dict(job=job,stem=stem,path=rel))
        for sid,p in registry(lst,'skl'):
            text=read(SCRIPT/'skill'/p); f=meta(text)
            tabs=tables(text)
            typ=label(f,'type')
            if typ not in ('[active]','[passive]'):
                # [active]/[passive] itself is a tag token in native notation.
                m=re.search(r'(?m)^\[type\]\s*\n\s*\[(active|passive)\]',text)
                typ='['+m[1]+']' if m else typ
            rows.append(dict(job=job,stem=stem,id=sid,path='skill/'+p,name=label(f,'name'),type=typ,
                required=ints(f,'required level'),interval=ints(f,'required level range'),
                maximum=ints(f,'maximum level'),caps=ints(f,'growtype maximum level'),
                awakening=ints(f,'awakening maximum level'),cost=ints(f,'purchase cost'),
                auto=ints(f,'fixed level skill'),skillclass=ints(f,'skill class'),
                feature=ints(f,'feature skill type'),prerequisites=ints(f,'pre required skill'),
                cooldown=[v[3] for v in tables(text,'cool time')],
                table_shapes=[(int(v[0]),(len(v)-1)//int(v[0])) if v and v[0]>0 else (0,0) for _,_,_,v in tabs]))
    return jobs,rows

def main():
    ap=argparse.ArgumentParser();ap.add_argument('--apply',action='store_true');args=ap.parse_args()
    WORK.mkdir(parents=True,exist_ok=True)
    if DESIGN.exists():
        data=load_design();jobs=data['jobs'];plans=data['skills']
    else:
        if (WORK/'survey.json').exists():data=json.loads((WORK/'survey.json').read_text(encoding='utf8'));jobs=data['jobs'];rows=data['skills']
        else:jobs,rows=survey()
        plans=[]
        for row in rows:
            p=plan_skill(row,read(SCRIPT/row['path']))
            if p:plans.append(p)
        DESIGN.write_text(json.dumps(dict(jobs=jobs,skills=plans),ensure_ascii=False,separators=(',',':')),encoding='utf8')
    print(json.dumps(dict(jobs=len(jobs),managed=len(plans),kinds=dict(Counter(p['kind'] for p in plans)),
        interval=dict(Counter(p['new_interval'] for p in plans)),unique=len({p['path'] for p in plans})),ensure_ascii=False),flush=True)
    if not args.apply:return
    managed={(p['job'],p['id']):p for p in plans};by_path={p['path']:p for p in plans};changes={}
    for path,p in by_path.items():
        if p.get('mechanic_support_internal'):
            continue
        old=read(SCRIPT/path)
        updated=remap_tables(old,p)
        f=meta(updated)
        pre=ints(f,'pre required skill');newpre=[]
        for sid,rank in zip(pre[::2],pre[1::2]):
            target=managed.get((p['job'],sid));newrank=rank
            if target:
                newrank=min(target['new_cap'],max(1,math.ceil(rank*target['new_cap']/target['old_learnable'])))
            newpre.extend([sid,newrank])
        updates={'purchase cost':p['new_cost'],'required level':[p['new_required']],
            'required level range':[p['new_interval']],'maximum level':[p['new_maximum']]}
        if p['new_caps']:updates['growtype maximum level']=p['new_caps']
        if p['new_awakening']:updates['awakening maximum level']=p['new_awakening']
        if pre:updates['pre required skill']=newpre
        updated=replace_meta(updated,updates,['fixed level skill'])
        if updated!=old:changes[path]=updated
    for job in jobs:
        path=job['path'];old=read(SCRIPT/path);edits=[]
        native={p['id']:p for p in plans if p['job']==job['job']}
        for tag,a,b,e in blocks(old):
            if tag not in ('skill','awakening skill','pvp awakening skill'):continue
            out=native_grant_cells(old[b:e],tag,native)
            edits.append((b,e,'\n\t'+'\t'.join(map(str,out))+'\n' if out else '\n'))
        updated=old
        for a,b,value in sorted(edits,reverse=True):updated=updated[:a]+value+updated[b:]
        if updated!=old:changes[path]=updated
    path='etc/sptable.etc';old=read(SCRIPT/path)
    changes[path]=replace_meta(old,{'sp table':[v for l in range(1,201) for v in (l,INITIAL_SKILL_POINTS if l == 1 else POINTS_PER_LEVEL)]})
    changes['etc/talentskillpolicy.etc']=policy_script(plans)
    before=WORK/'before-sources.zip'
    archived_before=ROOT/'知识区/归档/任务区必要原证/全职业天赋技能重构_20261022/before-sources.zip'
    if before.exists() or archived_before.exists():raise RuntimeError('Before-source bundle exists: do not replay the authoring transform')
    with zipfile.ZipFile(before,'w',zipfile.ZIP_DEFLATED) as z:
        for path in changes:
            if (SCRIPT/path).exists():z.writestr(path,(SCRIPT/path).read_bytes())
    for path,value in changes.items():
        target=SCRIPT/path;was=target.read_bytes() if target.exists() else b''
        ending='\r\n' if b'\r\n' in was else '\n'
        target.parent.mkdir(parents=True,exist_ok=True)
        target.write_bytes(value.replace('\n',ending).encode('utf8'))
    (WORK/'paths.txt').write_text('\n'.join(changes)+'\n',encoding='utf8')
    generate_header(plans)
    print('applied',len(changes),'source files; before zip bytes',before.stat().st_size)

def generate_header(plans):
    out=['#pragma once','#include <cstdint>','namespace talent_native {',
         'struct Curve { unsigned key; unsigned count; float values[20]; };','inline constexpr Curve Curves[]{']
    for p in sorted(plans,key=lambda x:(x['job'],x['id'])):
        vals=','.join(format(v,'.7f')+'f' for v in p['damage_curve'])
        out.append('{%d,%d,{%s}},'%((p['job']<<16)|p['id'],len(p['damage_curve']),vals))
    out+=['};','}']
    target = next(root / 'tooltip90/talent_curve_data.h'
                  for root in (ROOT / '补丁合集', ROOT / 'Server' / 'client-patchs')
                  if (root / 'tooltip90/talent_curve_data.h').exists())
    target.write_text('\n'.join(out)+'\n',encoding='utf8')

def policy_script(plans):
    revision=load_design().get('learning_revision',{})
    out='#PVF_File\n[version]\n\t%d\n[initial skill points]\n\t%d\n[skill points per level]\n\t%d\n' % (POLICY_VERSION,INITIAL_SKILL_POINTS,POINTS_PER_LEVEL)
    records=revision.get('revisions',[])
    if records:
        out+='[skill revisions]\n'
        for r in records:
            costs=r['old_cost']
            out+='\t%d\t%d\t%d\t%d\t%s\n' % (r['job'],r['skill'],r['new_cap'],len(costs),'\t'.join(map(str,costs)))
        out+='[/skill revisions]\n'
    out+='[managed skills]\n'
    out+=''.join('\t%d\t%d\n'%(p['job'],p['id']) for p in sorted(plans,key=lambda p:(p['job'],p['id'])))
    return out+'[/managed skills]\n'

if __name__=='__main__': main()
