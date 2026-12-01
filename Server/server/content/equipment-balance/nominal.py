"""Intrinsic affix accounting, not an equipped-character or measured DPS model.

Never compensate saturation, overflow, or another item's additive pools. Native
weapon base attack is a separate panel, not a 50% affix to be filled. Conditions
retain their own payloads; functional/skill/APD effects are explicitly unclosed.
"""
from dataclasses import dataclass
from collections import defaultdict
import re
from pvf_text import units, leaves, payload, numbers, NUM

AXIS={'physical attack':'str','magical attack':'int','equipment physical attack':'patk',
      'equipment magical attack':'matk','separate attack':'ind','all elemental attack':'elem',
      'fire attack':'fire','water attack':'water','light attack':'light','dark attack':'dark',
      'skill attack bonus rate':'skill','add increase damage':'extra_y',
      'all attack bonus rate':'final',
      'add increase damage %':'extra_y','add increase critical damage':'extra_c',
      'add increase critical damage %':'extra_c'}
POOLS={'increase damage':'yellow','unique increase damage':'yellow',
       'critical damage':'crit_damage','unique increase critical damage':'crit_damage',
       'add increase damage':'extra_y','add increase critical damage':'extra_c',
       'add absolute damage':'white','add absolute damage buff':'white','additional damage':'white'}
RATIOS={0:.4,1:.5,2:.6,3:.7,4:1,6:.8,7:1.5,8:1.3}
ATTACK={'patk':1047.,'matk':1024.5,'ind':512.}

def immutable_text(text):
    """Everything except registered root/LLA offensive scalar fields."""
    edits=[]
    for tag,u,a,b,lla in leaves(text):
        key=tag[4:] if tag.startswith('add ') and tag not in AXIS else tag
        if key in AXIS:edits.append((a,b))
    for a,b in reversed(edits):text=text[:a]+text[b:]
    return text

@dataclass
class Affix:
    axis:str
    value:float
    cells:list
    weight:float=1
    mode:str='sum'
    lla:bool=False
    primary:bool=False
    editable:bool=True
    exclusive:str=''

def numeric_cells(unit,offset):
    start=unit.find('\n')+1
    # Registered scalar/endpoint rows only: no IDs embedded in comments/text.
    return [(offset+start+m.start(),offset+start+m.end(),float(m[0]))
            for m in re.finditer(NUM,unit[start:])]

def collect(text,weapon):
    result=[];unknown=set()
    for tag,u,a,b,lla in leaves(text):
        key=tag[4:] if tag.startswith('add ') and tag not in AXIS else tag
        if key in AXIS:
            axis=AXIS[key];cells=numeric_cells(u,a)
            if not cells:continue
            # The unprefixed weapon panel is the weapon itself, not an affix.
            if weapon and axis in ATTACK and not tag.startswith('add '):continue
            value=(cells[-2][2]+cells[-1][2])/2 if len(cells)==4 else cells[-1][2] if lla else cells[0][2]
            result.append(Affix(axis,value,cells,lla=lla,primary=axis in ('str','int')))
        elif tag in ('if','stat','stat by condition','unique stat by condition') or tag in POOLS:
            def action(fragment,offset,weight,exclusive=''):
                for k,v,c,d in units(fragment):
                    base=offset+c;body=payload(v);clean=body.replace('`','')
                    if k in ('then','multiple then'):
                        # Random branches use their declared share. IDs/times
                        # and branch probabilities are never editable cells.
                        p=re.search(r'\[then probability\]\s*('+NUM+')',v)
                        action(body,base+v.find('\n')+1,weight*(float(p[1])/100 if p else 1),exclusive)
                    elif k in ('stat','stat by condition','unique stat by condition'):
                        m=re.search(r'`?(physical attack|magical attack|equipment physical attack|equipment magical attack|separate attack|all elemental attack|fire attack|water attack|light attack|dark attack|skill attack bonus rate|all attack bonus rate)`?\s+`?([+%])`?\s+('+NUM+')',body)
                        if not m:unknown.add('functional stat');continue
                        axis=AXIS[m[1]]+('%' if m[2]=='%' and AXIS[m[1]] in ('str','int','patk','matk','ind') else '')
                        start=base+v.find('\n')+1+m.start(3)
                        unique='unique:'+axis if k=='unique stat by condition' else exclusive
                        result.append(Affix(axis,float(m[3]),[(start,start+len(m[3]),float(m[3]))],weight,editable=False,exclusive=unique))
                    elif k in POOLS:
                        ns=list(re.finditer(NUM,body))
                        if not ns:continue
                        if POOLS[k]=='white' and '%' not in body:
                            unknown.add('flat extra damage');continue
                        n=ns[-1];start=base+v.find('\n')+1+n.start()
                        elemental=POOLS[k]=='white' and bool(re.search(r'`?(?:fire|water|light|dark)`?\s*`?%`?',body))
                        # Elemental additional damage has a distinct design
                        # valuation (user: approximately twice its face value).
                        # Highest-element branches select one result; an on-hit
                        # carrier is not 50% uptime for an always-on extra hit.
                        axis='elemental_white' if elemental else POOLS[k]
                        result.append(Affix(axis,float(n[0]),[(start,start+len(n[0]),float(n[0]))],weight,'max' if POOLS[k] in ('yellow','crit_damage') else 'sum',editable=False,exclusive=exclusive))
                    elif k=='stat change by stat':
                        z=re.search(r'`(all elemental attack|fire attack|water attack|light attack|dark attack)`\s*`\+`\s*('+NUM+r')\s*('+NUM+r')',body)
                        if z:result.append(Affix(AXIS[z[1]],float(z[3]),[],.5))
                        unknown.add('stat conversion condition')
                    elif k in ('appendage','passive object','skill data up','skill levelup','all skill item container','item aura','variable stat','custom ability type','combat specific info'):
                        unknown.add(k)
                    elif k not in ('target','equipment duration','probability','then probability','cooltime'):
                        unknown.add('unmodelled action: '+k)
            if tag=='if':
                cond,sep,act=u.partition('[/if]')
                # Periodic refresh is implementation, not a player condition.
                conditional=any('['+k+']' in cond for k in ('attack condition','my state','keep my state','target state','target active status','my active status','my appendage','not my appendage','my appendage count','check count appendage','party count','equipment upgrade','event use skill','use skill','casting','hit','attack success','attack','item stack','stat change','target type','any body equipped'))
                weight=.5 if conditional else 1.
                p=re.search(r'\[probability\]\s*('+NUM+')',act)
                if p and float(p[1])<100:weight=min(weight,.5)
                # A guaranteed extra hit carried by attack-success is paid on
                # every successful hit, not a separate 50% uptime condition.
                other_gates=('attack condition','my state','keep my state','target state','target active status','my active status','my appendage','not my appendage','my appendage count','check count appendage','party count','equipment upgrade','event use skill','use skill','casting','hit','item stack','stat change','target type','any body equipped','cooltime')
                if '[attack success]' in cond and not any('['+k+']' in cond for k in other_gates) and '[cooltime]' not in act and (not p or float(p[1])>=100):weight=1.
                if '[stat change]' in cond and re.search(r'\bhp\s*>\s*%\s*0(?:\s|$)',cond.replace('`','')) and not any('['+k+']' in cond for k in ('my appendage count','check count appendage','party count','my appendage','equipment upgrade','any body equipped','attack success','attack condition')):weight=1.
                # Mutually exclusive HP/stack/race branches are not asserted
                # as a completed DPS result; retain that limitation in audit.
                if conditional:unknown.add('conditional coverage')
                stack=re.search(r'\[my appendage count\]\s*(\d+)\s+\d+',cond)
                check=re.search(r'\[check count appendage\]\s*(\d+)\s*[=>]',cond)
                exclusive='stack:'+stack[1] if stack else 'check:'+check[1] if check else 'party' if '[party count]' in cond else 'hp' if re.search(r'\[stat change\]\s*`?hp',cond) else ''
                if '[compare target stat]' in cond and '`maximum`' in cond:
                    exclusive='highest-element';weight=1.
                action(act,a+len(cond)+len(sep),weight,exclusive)
            else:action(u,a,1.)
        elif tag in ('skill data up','skill levelup','all skill item container','appendage','passive object','combat specific info','custom ability type','variable stat','item aura'):
            unknown.add(tag)
        elif tag in ('level section ability','buff option','equipment buff','combat info',
                     'equipment awakening option','rumination weapon effect',
                     'custom ability info list','change ability info','synergy ability info list',
                     'physical critical hit','magical critical hit','add physical critical hit',
                     'add magical critical hit','skill cooltime reduce','skill cooltime recovery',
                     'active status damage','special object damage rate'):
            # These have real consumers outside this scalar model. A low known
            # score must never turn an unexamined mechanism into a zero score.
            unknown.add(tag)
    return result,sorted(unknown)

def gain(affixes,factor=1):
    v=defaultdict(float);exclusive=defaultdict(float)
    for f in affixes:
        value=f.value
        if f.editable and f.cells and value>0:
            changed=[max(1,round(n*factor)) if n>0 else n for _,_,n in f.cells]
            value=(changed[-2]+changed[-1])/2 if len(changed)==4 else changed[-1] if f.lla else changed[0]
        value*=f.weight
        if f.exclusive:exclusive[(f.exclusive,f.axis)]=max(exclusive[(f.exclusive,f.axis)],value)
        elif f.mode=='max':v[f.axis]=max(v[f.axis],value)
        else:v[f.axis]+=value
    for (_,axis),value in exclusive.items():v[axis]+=value
    gains=[]
    for main,atk in (('str','patk'),('int','matk'),('str','ind'),('int','ind')):
        m=1+v[main]/250+v[main+'%']/100
        m*=1+v[atk]/ATTACK[atk]+v[atk+'%']/100
        m*=1+(v['elem']+max(v[k] for k in ('fire','water','light','dark')))/220
        for value in (v['yellow']+v['extra_y'],v['crit_damage']+v['extra_c'],v['white']+2*v['elemental_white'],v['skill'],v['final']):m*=1+value/100
        gains.append((m-1)*100)
    return max(gains)

def proposal(text,weapon,rarity):
    immutable=immutable_text(text)
    root_linear=any(k=='level linear ability' for k,_,_,_ in units(text))
    affixes,unknown=collect(text,weapon);before=gain(affixes)
    target=(50 if weapon else 25)*RATIOS[rarity]
    # Preserve reasonable native spread. Outliers return to the target, never
    # raise weak pieces or add a replacement generic damage shell.
    panels=[f for f in affixes if f.editable]
    raw_outlier=any(f.value>target*(250 if f.axis in ('str','int') else 220 if f.axis in ('elem','fire','water','light','dark') else ATTACK.get(f.axis,1))/100 for f in panels if f.axis in ('str','int','elem','fire','water','light','dark',*ATTACK))
    if before<=target+10 and not raw_outlier:return text,dict(before=before,after=before,target=target,unknown=unknown)
    accounting=affixes
    if gain(affixes,0)>target+10:
        unknown+=['immutable feature dominates'];accounting=panels
        if gain(panels)<=target and not raw_outlier:return text,dict(before=before,after=before,target=target,unknown=unknown)
    lo,hi=0.,1.
    for _ in range(24):
        mid=(lo+hi)/2
        if gain(accounting,mid)>target:hi=mid
        else:lo=mid
    factor=lo
    # A large penalty elsewhere is not permission to show four-digit primary
    # stats. Keep individual raw positive axes in a normal intrinsic range.
    for f in panels:
        denominator=250 if f.axis in ('str','int') else 220 if f.axis in ('elem','fire','water','light','dark') else ATTACK.get(f.axis)
        if denominator and f.value>0:factor=min(factor,target*denominator/100/f.value)
    edits=[];migration=[]
    for f in affixes:
        if not f.editable:continue
        for a,b,n in f.cells:
            if n>0:
                value=max(1,round(n*factor))
                if value!=n:edits.append((a,b,str(value)))
        # High fixed primary stats must not grant the level-100 endpoint at
        # level 1. Use the already registered native two-endpoint LLA field.
        if f.primary and not f.lla and f.value>100 and len(f.cells)==1 and root_linear:
            a,b,n=f.cells[0];value=max(1,round(n*factor));tag='physical attack' if f.axis=='str' else 'magical attack'
            # Root and LLA of the same axis cannot be merged by guessing.
            if not any(x.lla and x.axis==f.axis for x in affixes):
                match=next((u for k,u,s,e,lla in leaves(text) if not lla and k==tag and s<a<e),None)
                if match:
                    start=text.rfind('['+tag+']',0,a);end=text.find('\n[',b)
                    end=len(text) if end<0 else end+1
                    edits=[e for e in edits if not start<=e[0]<end]
                    edits.append((start,end,''));migration.append(f'[{tag}]\n\t{max(1,round(value*.08))}\t{value}\n')
    edits=sorted(set(edits))
    assert all(0<=a<b<=len(text) for a,b,_ in edits)
    assert all(x[1]<=y[0] for x,y in zip(edits,edits[1:]))
    for a,b,s in reversed(edits):text=text[:a]+s+text[b:]
    if migration:
        _,block,start,_=next(x for x in units(text) if x[0]=='level linear ability')
        at=start+block.rfind('[/level linear ability]');text=text[:at]+''.join(migration)+text[at:]
    after=gain(collect(text,weapon)[0])
    assert immutable_text(text)==immutable,'immutable definition or effect payload changed'
    return text,dict(before=before,after=after,target=target,factor=factor,unknown=unknown,migrated=len(migration))
