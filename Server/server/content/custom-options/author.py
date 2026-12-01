"""Authored native equipment effects. Values are content, not a new damage formula."""
from skill_catalog import ROOT,SCRIPT,TASK,read,registry
from pathlib import Path
from collections import Counter
import json,re,sys,gzip
from presentation import revise, value as display_value, explain_sections

def tag(name,*values):
 return '['+name+']\n'+(''.join('\t'+str(v)+'\n' for v in values) if values else '')
def stat(name,value):return tag('stat by condition',name,'%',value)
def passive(effect):
 return tag('if')+tag('time','500\t1\t0')+'[/if]\n'+tag('then')+tag('target','myself',-1)+tag('equipment duration',0)+effect+'[/then]\n'
def conditional(condition,effect,duration=1500):
 return tag('if')+tag('time','200\t1\t0')+condition+'[/if]\n'+tag('then')+tag('target','myself',-1)+tag('equipment duration',duration)+tag('temporary type buff')+effect+'[/then]\n'
def unique(name,value):return tag('unique stat by condition',0,name,'%',value)
def combat(rows):return '[combat info]\n'+rows+'[/combat info]\n'
def damage_range(lo,hi,value):return tag('skill attack data rate',f'{lo}\t{hi}\t{value}')+'[/skill attack data rate]\n'
def cooldown_range(lo,hi,value):return tag('skill cooltime reduce rate',f'{lo}\t{hi}\t{value}')+'[/skill cooltime reduce rate]\n'
def skill_damage(job,id,value):return combat(tag('skill index attack data rate',job,f'{id}\t{value}')+'[/skill index attack data rate]\n')
def skill_cooldown(job,id,value):return combat(tag('skill index cooltime reduce rate',job,f'{id}\t{float(value)}')+'[/skill index cooltime reduce rate]\n')
def skill_edit(job,id,props,operator,value):
 return '[skill data up]\n'+''.join(tagpart(job,id,p,operator,value) for p in props)+'[/skill data up]\n'
def tagpart(job,id,p,operator,value):
 return '\t'+job+'\n\t'+str(id)+'\n\t[all]\n\t['+p['selector']+']\n\t'+str(p['index'])+'\n\t'+operator+'\n\t'+str(value)+'\n'

def make_design():
 definitions=[]
 def add(family,name,description,body,tier,source,job='all',growtypes=255,weight=None,capability='native'):
  definitions.append(dict(family=family,name=name,description=description,body=body,tier=tier,weight=weight or [120,40,8][tier-1],job=job,growtypes=growtypes,sources=source,capability=capability))
 def tiers(family,name,values,description,body,source,**kwargs):
  for n,value in enumerate(values,1):add(family,name+['·初阶','·精良','·极致'][n-1],description(value),body(value),n,source,**kwargs)
 # Conflicting yellow/critical modifiers deliberately pay for their conflict
 # with a larger number than the native additive versions.
 tiers('yellow_conflict','霸道',[10,16,24],lambda v:f'伤害增加{v}%',lambda v:passive(tag('unique increase damage',0,'%',v)),['equipment/character/common/title/100330105.equ'])
 tiers('yellow_additive','锋锐',[4,7,11],lambda v:f'额外伤害增加{v}%',lambda v:passive(stat('add increase damage',v)),['equipment/character/common/earring/100390013.equ'])
 tiers('critical_conflict','断罪',[12,19,28],lambda v:f'暴击伤害增加{v}%',lambda v:passive(tag('unique increase critical damage',0,'%',v)),['equipment/character/common/title/100331464.equ'])
 tiers('critical_additive','精密',[5,8,12],lambda v:f'额外暴击伤害增加{v}%',lambda v:passive(stat('add increase critical damage',v)),['equipment/character/common/dfo/snorkel_2.equ'])
 tiers('white','余响',[5,8,12],lambda v:f'攻击时附加{v}%无属性伤害。',lambda v:passive(tag('add absolute damage buff',-1,'all','%',v)),['equipment/character/common/dfo/snorkel_1.equ'])
 for element,name in [('fire','炎蚀'),('water','霜痕'),('light','雷印'),('dark','蚀影')]:
  tiers('element_white_'+element,name,[3,5,8],lambda v,e=name:f'攻击时附加{v}%'+{'炎蚀':'火','霜痕':'冰','雷印':'光','蚀影':'暗'}[e]+'属性伤害。',lambda v,e=element:passive(tag('add absolute damage buff',0,e,'%',v)),['equipment/character/common/amulet/100301226.equ'])
 for lo,hi,title in [(1,100,'蓄能'),(15,45,'磨砺'),(60,80,'重铸')]:
  tiers(f'power_cooldown_{lo}_{hi}',title,[(18,15),(25,20),(32,25)],lambda v,l=lo,h=hi:f'{l}~{h}级技能攻击力+{v[0]}%，冷却时间+{v[1]}%。',lambda v,l=lo,h=hi:combat(damage_range(l,h,v[0])+cooldown_range(l,h,-v[1])),['etc/newrandomoption/newrandomoption/weapon/newrandomoption_p_1301.etc'],capability='native-combination')
  tiers(f'quick_cooldown_{lo}_{hi}','迅转'+title,[(8,6),(13,10),(18,14)],lambda v,l=lo,h=hi:f'{l}~{h}级技能冷却时间-{v[0]}%，攻击力-{v[1]}%。',lambda v,l=lo,h=hi:combat(damage_range(l,h,-v[1])+cooldown_range(l,h,v[0])),['etc/newrandomoption/newrandomoption/weapon/newrandomoption_p_1301.etc'],capability='native-combination')
 for lo,hi in [(1,15),(16,30),(31,45),(46,60),(61,75),(76,90),(91,100),(1,30),(1,50)]:
  def levels(v,l=lo,h=hi):
   return '[all skill item container]\n[all skill item]\n'+tag('item growtype','[all]',0)+'[skill apply condition]\n'+tag('skill group','[all]')+tag('lower bound level',l)+tag('upper bound level',h)+tag('value',v)+'[extra condition]\n\t[except for ex skill]\n[/extra condition]\n[/skill apply condition]\n'+tag('skill phase','[all]')+'[/all skill item]\n[/all skill item container]\n'
  for value in (1,2,3):
   broad=hi-lo>20
   add(f'skill_levels_{lo}_{hi}',f'博学·{lo}~{hi}·+{value}',f'{lo}~{hi}级技能等级+{value}（不包括TP技能）。',levels(value),value,['etc/newrandomoption/newrandomoption/weapon/newrandomoption_p_1269.etc'],weight=([45,12,2] if broad else [120,35,7])[value-1])
 # Each threshold grants only its additional stage. Duration makes the buff
 # expire when the player breaks the combo rather than preserving it forever.
 tiers('combo_damage','乘胜',[(2,4,7),(3,6,10),(4,8,14)],lambda v:f'连击达到10/30/60次时，技能攻击力提高{v[0]}/{v[1]}/{v[2]}%。',lambda v:''.join(conditional(tag('combo',n),unique('skill attack bonus rate',a)) for n,a in zip((10,30,60),v)),['etc/newrandomoption/newrandomoption/amulet/newrandomoption_p_281.etc'],capability='native-combination')
 tiers('combo_speed','疾风',[(20,4),(30,6),(50,9)],lambda v:f'连击达到{v[0]}次时，攻击速度和移动速度+{v[1]}%，持续1.5秒。',lambda v:conditional(tag('combo',v[0]),unique('attack speed',v[1])+unique('move speed',v[1])),['etc/newrandomoption/newrandomoption/amulet/newrandomoption_p_281.etc'],capability='native-combination')
 for resource,theme in [('hp','背水'),('mp','枯竭')]:
  tiers('low_'+resource,theme,[8,12,18],lambda v,r=resource:f'{"生命" if r=="hp" else "魔法"}值低于35%时，技能攻击力+{v}%。',lambda v,r=resource:conditional(tag('stat change',r,'<','%',35),unique('skill attack bonus rate',v),600),['etc/newrandomoption/newrandomoption/amulet/newrandomoption_p_481.etc'],capability='native-combination')
 tiers('sun_projectile','逐日',[(8,3000),(12,2500),(18,2000)],lambda v:f'命中时有{v[0]}%概率释放烈日火球，冷却{v[1]/1000:g}秒。',lambda v:'[if]\n'+tag('attack success',1)+tag('cooltime',v[1])+'[/if]\n[then]\n'+tag('target','myself',-1)+tag('probability',v[0])+tag('passive object','8085\t0\t0\t50\t55\t0','DragonHeadEnergyBall.ptl')+'[/passive object]\n[/then]\n',['equipment/character/swordman/weapon/beamsword/beamswd_sunslasher.equ'],capability='native-combination')
 # Skill-specific specialization is generated from actual SKL bindings. The
 # native job token and numeric skill ID are retained; masks drive the server.
 catalog=json.loads((TASK/'skill_catalog.json').read_text(encoding='utf8'))
 for skill in catalog['skills']:
  job,id,name=skill['job'],skill['skill'],skill['name']; token=skill['job_token']; mask=sum(1<<g for g in skill['growtypes'])
  source=[skill['path'],'etc/newrandomoption/newrandomoption/shoulder/newrandomoption_p_93.etc']
  if skill['damaging']:
   tiers(f'charge_{job}_{id}','重击·'+name,[(18,12),(27,18),(38,25)],lambda v,n=name:f'[{n}]攻击力+{v[0]}%，该技能冷却时间+{v[1]}%。',lambda v,j=token,i=id:skill_damage(j.strip('[]'),i,v[0])+skill_cooldown(j.strip('[]'),i,-v[1]),source+['native:147187090/16909 -> job,skill,float -> parameter+240'],job=job,growtypes=mask,capability='native-combination')
   tiers(f'flow_{job}_{id}','流转·'+name,[(12,8),(18,12),(25,18)],lambda v,n=name:f'[{n}]冷却时间-{v[0]}%，该技能攻击力-{v[1]}%。',lambda v,j=token,i=id:skill_damage(j.strip('[]'),i,-v[1])+skill_cooldown(j.strip('[]'),i,v[0]),source+['native:147187090/16909 -> job,skill,float -> parameter+240'],job=job,growtypes=mask,capability='native-combination')
  for category in ('volley','area','duration','tempo'):
   props=[p for p in skill['properties'] if p['category']==category]
   if not props:continue
   labels='、'.join(dict.fromkeys(p['label'] for p in props))
   if category=='volley':
    minimum=min(p['base_min'] for p in props)
    variants=[(1,40 if minimum<=2 else 18),(2,54 if minimum<=2 else 30),(3,62 if minimum<=2 else 38)]
    title='散射·';description=lambda v,n=name,l=labels:f'[{n}]的{l}+{v[0]}，该技能攻击力-{v[1]}%。'
    body=lambda v,j=token,i=id,p=props:skill_edit(j,i,p,'+',v[0])+skill_damage(j.strip('[]'),i,-v[1])
   elif category=='area':
    variants=[(20,5),(35,9),(50,13)];title='扩张·';description=lambda v,n=name,l=labels:f'[{n}]的{l}+{v[0]}%，该技能攻击力-{v[1]}%。'
    body=lambda v,j=token,i=id,p=props:skill_edit(j,i,p,'%',v[0])+skill_damage(j.strip('[]'),i,-v[1])
   elif category=='duration':
    variants=[(20,5),(35,9),(50,13)];title='绵延·';description=lambda v,n=name,l=labels:f'[{n}]的{l}+{v[0]}%，该技能攻击力-{v[1]}%。'
    body=lambda v,j=token,i=id,p=props:skill_edit(j,i,p,'%',v[0])+skill_damage(j.strip('[]'),i,-v[1])
   else:
    variants=[(10,4),(16,7),(22,10)];title='疾施·';description=lambda v,n=name,l=labels:f'[{n}]的{l}-{v[0]}%，该技能攻击力-{v[1]}%。'
    body=lambda v,j=token,i=id,p=props:skill_edit(j,i,p,'%',-v[0])+skill_damage(j.strip('[]'),i,-v[1])
   tiers(f'{category}_{job}_{id}',title+name,variants,description,body,source+['equipment/character/swordman/weapon/beamsword/101040019.equ'],job=job,growtypes=mask,capability='native-combination')
 # Three focus tiers provide an alternative use of the same range bindings.
   if category=='area':
    tiers(f'focus_{job}_{id}','聚焦·'+name,[(15,12),(25,20),(35,30)],lambda v,n=name,l=labels:f'[{n}]的{l}-{v[0]}%，该技能攻击力+{v[1]}%。',lambda v,j=token,i=id,p=props:skill_edit(j,i,p,'%',-v[0])+skill_damage(j.strip('[]'),i,v[1]),source,job=job,growtypes=mask,capability='native-combination')
 # Reuse complete, existing equipment specialization packages, rather than
 # guessing what an unlabelled static slot does. Select only descriptions
 # explicitly naming the skill and describing a count/shape change.
 skill_index={(s['job_token'],s['skill']):s for s in catalog['skills']}
 package_path=TASK/'native_skill_packages.json'
 if not package_path.exists():package_path=ROOT/'知识区/归档/任务区必要原证/普通装备追加定制词条探查/native_skill_packages.json'
 packages=json.loads(package_path.read_text(encoding='utf8'))
 seen_packages=set()
 for package in packages:
  token,id=package['job'],package['skill'];skill=skill_index.get((token,id))
  if not skill:continue
  lines=[s for s in package['description'].split('\\n') if '['+skill['name']+']' in s and re.search('次数|发射|子弹|数量|范围|大小|持续时间|移动速度',s) and not re.search('施放.*时|概率|使自身|叠加|无法|攻击力',s)]
  if not lines or not any(re.search('次数|发射|子弹|数量',s) for s in lines):continue
  source=read(ROOT/package['path']).split('[pvp]',1)[0]
  edits=[]
  for block in re.findall(r'\[skill data up\](.*?)\[/skill data up\]',source,re.S):
   for m in re.finditer(r'(?m)^\s*`?(\[[^\]]+\])`?\s*\n\s*(\d+)\s*\n\s*`?(\[[^\]]+\])`?\s*\n\s*`?\[(static|level)\]`?\s*\n\s*(\d+)\s*\n\s*`?([+%])`?\s*\n\s*(-?[\d.]+)',block):
    job,sk,phase,selector,index,operator,value=m.groups()
    if job!=token or int(sk)!=id:continue
    if phase not in ('[all]','[dungeon type]'):continue
    text=read(SCRIPT/skill['path']).split('[pvp]',1)[0]
    values=re.search(r'\['+('static data' if selector=='static' else 'level info')+r'\]([^\[]*)\[/',text,re.S)
    if not values:continue
    values=values[1].split();limit=len(values) if selector=='static' else int(values[0])
    if int(index)>=limit:continue
    record=tagpart(token,id,dict(selector=selector,index=int(index)),operator,value)
    if record not in edits:edits.append(record)
  signature=(token,id,tuple(edits))
  if not edits or signature in seen_packages:continue
  seen_packages.add(signature)
  body='[skill data up]\n'+''.join(edits)+'[/skill data up]\n'
  description='\\n'.join(lines).replace('%%','%')
  tiers(f'legacy_shape_{skill["job"]}_{id}_{len(seen_packages)}','异化·'+skill['name'],[22,15,8],lambda v,d=description,n=skill['name']:d+f'\\n代价：[{n}]攻击力-{v}%。',lambda v,b=body,j=token,i=id:b+skill_damage(j.strip('[]'),i,-v),[package['path'].replace('\\','/'),skill['path']],job=skill['job'],growtypes=sum(1<<g for g in skill['growtypes']),capability='native-equipment-package')
 used={i for i,_ in registry(SCRIPT/'etc/newrandomoption/newrandomoption.lst','etc')}
 candidates=(i for lo,hi in [(56000,65535),(41000,56000)] for i in range(lo,hi) if i not in used)
 for option in definitions:
  option['id']=next(candidates);option['body']=option['body'].replace('{KEY}',str(option['id']))
  option['body']=re.sub(r'\{KEY_(\d+)\}',lambda m:str(option['id']*100+int(m[1])),option['body'])
 definitions=[revise(d) for d in definitions]
 result={'version':1,'purpose':'机制、代价与技能特化；基础数值不作为主体','definitions':definitions,'sources':'current 115US equipment / newrandomoption / SKL; no SKL baselines edited'}
 target=Path(__file__).parent/'design.json';target.write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
 print('AUTHORED',len(definitions),'families',len({a['family'] for a in definitions}),'job options',dict(Counter(a['job'] for a in definitions)),flush=True)
 return result

def apply(design):
 if design.get('growth'):
  from growth import run
  return run(True)
 manifest=TASK/'authored_paths.txt'
 archived_manifest=ROOT/'知识区/归档/任务区必要原证/普通装备追加定制词条探查/authored_paths.txt'
 if manifest.exists() or archived_manifest.exists():raise RuntimeError('Use the existing design and explicit owned paths for a revision; do not duplicate registry rows.')
 options=design['definitions']; paths=[]
 registry_path=SCRIPT/'etc/newrandomoption/newrandomoption.lst'
 with gzip.open(TASK/'option_registry_before.txt.gz','wb') as f:f.write(registry_path.read_bytes())
 newregistry='';policy='#PVF_File\n';stringrows=[]
 if any(a.get('category') for a in options):
  budgets=json.loads(read(Path(__file__).parent/'native_curated.json'))['category_weights']
  policy+=''.join(f'[option category weight]\n\t`{k}`\t{v}\n[/option category weight]\n' for k,v in budgets.items())
 for option in options:
  id=option['id'];rel=f'etc/newrandomoption/local/option_{id}.etc';p=SCRIPT/rel
  if p.exists():raise RuntimeError(('option already exists',rel))
  p.parent.mkdir(exist_ok=True)
  key=f'local_custom_{id}'
  # Native lookup uses (type,column) pairs. No native growth table has -1:
  # these authored mechanics retain their parameter body without growth stats.
  text='#PVF_File\n[is all random option]\n\t1\n[parameter]\n'+option['body']+explain_sections(option)+'[/parameter]\n'+tag('random option level info index','-1\t-1\t-1\t-1')
  p.write_bytes(text.encode('utf-8-sig'));paths.append(rel)
  newregistry+=f'\t{id}\n\tlocal/option_{id}.etc\n'
  policy+='[option policy]\n\t'+str(id)+'\t`'+option['job']+'`\t'+str(option['growtypes'])+'\t`'+option['family']+'`'+('\t`'+option['category']+'`' if option.get('category') else '')+'\n[/option policy]\n'
  stringrows.append(key+'>'+display_value(option).replace('\n','\\n')+'\r\n')
 # A blank unindented line becomes an empty type-3 tag in the native writer.
 # Keep the list as uninterrupted ID/path pairs.
 registry_path.write_bytes(registry_path.read_bytes().rstrip()+b'\n'+newregistry.encode('utf8'))
 paths.append('etc/newrandomoption/newrandomoption.lst')
 p=SCRIPT/'etc/newrandomoption/localcustomoptions.cos'
 if p.exists():raise RuntimeError('custom policy already exists')
 p.write_bytes(policy.encode('utf-8-sig'));paths.append('etc/newrandomoption/localcustomoptions.cos')
 groups=SCRIPT/'etc/newrandomoption/randomoptiondropgroup.etc';s=read(groups)
 choices='\t'.join(f'{a["id"]}\t{a["weight"]}' for a in options)
 for group in range(1001,1013):
  pattern=r'\[random option type group\]\s+'+str(group)+r'\s+.*?\[/random option type group\]'
  s,n=re.subn(pattern,f'[random option type group]\n\t{group}\t{choices}\n[/random option type group]',s,flags=re.S)
  if n!=1:raise RuntimeError(('missing authored group',group,n))
 groups.write_bytes(s.encode('utf-8-sig'));paths.append('etc/newrandomoption/randomoptiondropgroup.etc')
 uv=SCRIPT/'string/newrandomoption.uv.str';start=uv.stat().st_size
 with uv.open('ab') as f:f.write(('\r\n'+''.join(stringrows)).encode('utf-16-le'))
 paths.append('string/newrandomoption.uv.str')
 manifest.write_text('\n'.join(paths)+'\n',encoding='utf8')
 (TASK/'authored_state.json').write_text(json.dumps({'options':len(options),'string_original_bytes':start,'phase':'text-written-not-packed'},indent=2),encoding='utf8')
 print('NATIVE CONTENT WRITTEN',len(paths),'paths',flush=True)
if __name__=='__main__':
 target=Path(__file__).parent/'design.json'
 if '--replan' in sys.argv:
  archived_manifest=ROOT/'知识区/归档/任务区必要原证/普通装备追加定制词条探查/authored_paths.txt'
  if (TASK/'authored_paths.txt').exists() or archived_manifest.exists():raise RuntimeError('An applied design owns stable IDs. Revise design.json and its explicit paths instead of reallocating.')
  design=make_design()
 else:
  design=json.loads(target.read_text(encoding='utf8')) if target.exists() else make_design()
 if '--apply' in sys.argv:apply(design)
 else:print('Current authored design:',len(design['definitions']),'variants; use --apply only for a first installation.')
