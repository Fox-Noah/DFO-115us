"""Allocate real dungeon targets; distinguish occupational copies from named sets."""
from collections import Counter,defaultdict
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import json,re
from eligibility import restricted_purpose

ROOT=Path(__file__).resolve().parents[4]
DESIGN=json.loads((Path(__file__).parent/'featured-design.json').read_text('utf8'))
RARITIES=DESIGN['featured_rarities']
MIN_SETS,MAX_SETS=DESIGN['set_count_range']
MIN_ITEMS,MAX_ITEMS=DESIGN['item_budget_range']

def field(text,tag):
 m=re.search(r'(?m)^\['+re.escape(tag)+r'\]\s*\n\s*`([^`]*)`',text)
 return m[1] if m else ''

def mix(n):
 n=(n^(n>>30))*0xbf58476d1ce4e5b9&0xffffffffffffffff
 n=(n^(n>>27))*0x94d049bb133111eb&0xffffffffffffffff
 return n^(n>>31)

def map_profile(path):
 text=(ROOT/'script'/path).read_text('utf-8-sig');mazes=[]
 for block in re.split(r'(?m)^\[maze info\]\s*$',text)[1:]:
  coords={(int(x),int(y)) for x,y in re.findall(r'(?m)^\s*(?:map|boss|boss_selection_probability)\s*\n\s*(\d+)\s+(\d+)',block)}
  layers=len(re.findall(r'(?m)^\s*layered\s*$',block))
  if not coords:
   size=re.search(r'(?m)^\[size\]\s*\n\s*(\d+)\s+(\d+)',block)
   greed=re.search(r'(?m)^\[greed\]\s*\n([^\[]*)',block)
   if size and greed:
    width=int(size[1]);tiles=re.sub(r'\\r|\\n|\s|`','',greed[1])
    coords={(i//2%width,i//2//width) for i in range(0,min(len(tiles),int(size[1])*int(size[2])*2)-1,2) if tiles[i:i+2]!='AA'}
  pair=lambda tag:re.search(r'(?m)^\['+tag+r'\]\s*\n\s*(\d+)\s+(\d+)',block)
  start,boss=pair('start map'),pair('boss map')
  span=abs(int(start[1])-int(boss[1]))+abs(int(start[2])-int(boss[2]))+1 if start and boss else 1
  bossrooms=len(set(re.findall(r'(?m)^\s*(?:boss|boss_selection_probability)\s*\n\s*(\d+)\s+(\d+)',block)))
  mazes.append(dict(rooms=max(1,len(coords)),route_steps=span,layers=layers,boss_rooms=max(1,bossrooms),quest=bool(pair('quest connection')) or '[quest connection]' in block))
 normal=[m for m in mazes if not m['quest']]
 candidates=normal or mazes or [dict(rooms=1,route_steps=1,layers=0,boss_rooms=1,quest=False)]
 scale=DESIGN['budget_scale']
 def size(m):return MIN_ITEMS+max(0,m['rooms']-scale['base_rooms'])*scale['per_room']+max(0,m['route_steps']-scale['base_rooms'])*scale['per_route_step']+m['layers']*scale['per_layer']+max(0,m['boss_rooms']-1)*scale['per_extra_boss']
 profile=max(candidates,key=size).copy();profile['maze_variants']=len(mazes)
 profile['budget']=min(MAX_ITEMS,max(MIN_ITEMS,size(profile)))
 profile['sets']=round(MIN_SETS+(profile['budget']-MIN_ITEMS)*(MAX_SETS-MIN_SETS)/(MAX_ITEMS-MIN_ITEMS))
 return profile

def allocate(policy,items,scope,work):
 byid={g['id']:g for g in items};gear={g['id']:g for g in policy['equipment']}
 dungeon_names={d['id']:d['name'] for d in scope['dungeons']}
 source_design=json.loads((Path(__file__).parent/'design.json').read_text('utf8'));themes=list(source_design['themes']);kinds=['weapon','coat','pants','shoulder','waist','shoes','amulet','wrist','ring','support','magic stone','earring']
 for d in policy['dungeons']:
  # The dungeon's own title takes precedence over a broad parent region:
  # e.g. a paradox maze below skyofthousandseas is not an ice-themed map.
  for pattern,theme,kind in source_design['dungeon_focus_rules']:
   local='|'.join(p for p in pattern.split('|') if re.search(r'[\u4e00-\u9fff]',p))
   if re.search(local,dungeon_names[d['id']]):d['theme']=1<<themes.index(theme);d['focus']=kinds.index(kind);break
  for override in DESIGN['dungeon_focus_overrides']:
   if re.search(override['pattern'],dungeon_names[d['id']]):d['theme']=1<<override['theme'];d['focus']=override['focus'];break
 setnames={}
 registry=(ROOT/'script/etc/equipmentpartset.etc').read_text('utf-8-sig')
 for m in re.finditer(r'(?m)^\[equipment part set\]\s*\n\s*(\d+)\s*\n\s*([^\n]+)\n\s*`([^`]*)`',registry):
  setnames[int(m[1])]=m[3].strip() or field((ROOT/'script/equipment'/m[2].strip()).read_text('utf-8-sig'),'name').strip()
 def inspect(g):
  text=(ROOT/'script'/g['path']).read_text('utf-8-sig')
  imp=re.search(r'(?m)^\[import ability script\]\s*\n\s*(\d+)',text)
  suffix=re.search(r'\s[-－]\s([^\n]+)$',g['name'])
  effect=any(t in text for t in ('[if]','[skill data up]','[skill levelup]','[appendage]','[custom ability type]')) or bool(field(text,'basic explain') or field(text,'detail explain'))
  skill=any(t in text for t in ('[skill data up]','[skill levelup]'))
  return g['id'],dict(root=int(imp[1]) if imp else g['id'],suffix=suffix[1] if suffix else '',skill=skill,skill_or_import=skill or bool(imp),all_skill='[all skill item container]' in text,linear='[level linear ability]' in text,effect=effect,expired='[expiration date]' in text,restricted=restricted_purpose(text,g['rarity'],g['id']))
 with ThreadPoolExecutor(max_workers=12) as pool:meta=dict(pool.map(inspect,items))
 jobs={meta[g['id']]['suffix'] for g in items if g['rarity']==3 and any(s in setnames.get(g['set'],'') for s in ('时空旅行者','时之沙碎片')) and meta[g['id']]['suffix']}
 family=lambda s:re.sub(r'\s|首饰|套装|的','',s)
 families=defaultdict(list)
 for g in items:
  if g['set']:families[family(setnames.get(g['set'],''))].append(g)
 batch=set();familyreport=[]
 for name,rows in families.items():
  copies=[g for g in rows if g['rarity']<=6 and meta[g['id']]['suffix'] in jobs and meta[g['id']]['skill']]
  if len({meta[g['id']]['suffix'] for g in copies})<4:continue
  copysets={g['set'] for g in copies}
  # A modern namesake with no profession suffix is a different real set.
  selected=[g for g in rows if g['set'] in copysets and meta[g['id']]['suffix'] in jobs]
  batch.update(g['id'] for g in selected)
  familyreport.append(dict(family=name,items=len(selected),sets=sorted(copysets),examples=[g['name'] for g in selected[:3]]))
 # The same replicated occupational item can also have no part-set index.
 baseitems=defaultdict(list)
 for g in items:
  if meta[g['id']]['suffix'] in jobs and meta[g['id']]['skill'] and g['rarity']<=6:
   baseitems[re.sub(r'\s[-－]\s[^\n]+$','',g['name'])].append(g)
 for rows in baseitems.values():
  if len({meta[g['id']]['suffix'] for g in rows})>=4:batch.update(g['id'] for g in rows)
 for template in DESIGN['background_templates']:
  # Some translated buff-switch pieces no longer share the set's prefix.
  # A matching registered set plus real skill/linear evidence identifies
  # that whole template; localized member spelling must not bypass it.
  template_sets={g['set'] for g in items if g['set'] and 3<=g['rarity']<=6 and re.search(template['pattern'],setnames.get(g['set'],'')) and meta[g['id']][template['evidence']]}
  selected=[g for g in items if 3<=g['rarity']<=6 and (g['set'] in template_sets or re.search(template['pattern'],g['name']) and meta[g['id']][template['evidence']])]
  batch.update(g['id'] for g in selected)
  familyreport.append(dict(family=template['name'],items=len(selected),evidence=template['evidence'],examples=[g['name'] for g in selected[:3]]))
 for g in items:
  root=g['id'];seen=set()
  while meta[root]['root'] in byid and meta[root]['root']!=root:
   if root in seen:raise ValueError(('cyclic ability import',root))
   seen.add(root);root=meta[root]['root']
  if root in batch:batch.add(g['id'])
 for g in policy['equipment']:g['common']=g['rarity']<=2 or g['id'] in batch
 # Material conversions import the same actual equipment ability. Only the
 # defining item is advertised; an alias is not a second chase target.
 canonical={}
 for g in items:
  if gear[g['id']]['common'] or g['rarity']==5 or meta[g['id']]['expired'] or meta[g['id']]['restricted']:continue
  if not g['name'].strip() or re.search(r'(?i)\btest\b|测试|^<|活动|期限|租赁',g['name']):continue
  if any(re.search(t['pattern'],g['name']) for t in DESIGN['background_templates']):continue
  if g['set'] and not setnames.get(g['set'],'').strip():continue
  root=g['id'];seen=set()
  while meta[root]['root'] in byid and meta[root]['root']!=root:
   if root in seen:raise ValueError(('cyclic ability import',root))
   seen.add(root);root=meta[root]['root']
  actual=byid[root]
  if actual['rarity']!=g['rarity'] or actual['kind']!=g['kind'] or gear[root]['common'] or meta[root]['expired'] or not actual['name'].strip():continue
  canonical[root]=gear[root]
 for g in items:
  root=meta[g['id']]['root']
  while root in meta and meta[root]['root']!=root:root=meta[root]['root']
  gear[g['id']]['global']=not meta[g['id']]['expired'] and not meta[root]['expired'] and not meta[g['id']]['restricted'] and not meta[root]['restricted'] and (gear[g['id']]['common'] or root in canonical)
 # An alias with a different name must not reintroduce a hidden template
 # through its ability root. Global eligibility above remains independent.
 canonical={i:g for i,g in canonical.items() if not any(re.search(template['pattern'],byid[i]['name']) for template in DESIGN['background_templates'])}
 # Same-name duplicates of the same slot are one preview target. Material
 # conversions and redundant definitions remain globally obtainable.
 unique={}
 for g in sorted(canonical.values(),key=lambda g:g['id']):
  unique.setdefault((g['rarity'],g['set'],g['kind'],byid[g['id']]['name']),g)
 canonical={g['id']:g for g in unique.values()}
 # One logical set includes all its normal-tier pieces. Mythic and
 # primeval counterparts stay exclusively in the hidden global route.
 groups=defaultdict(list)
 for g in canonical.values():
  if g['rarity'] in RARITIES and g['set']:groups[g['set']].append(g)
 sets=[sorted(v,key=lambda g:g['id']) for v in groups.values() if len({g['kind'] for g in v})>=2]
 singles=[g for g in canonical.values() if g['rarity'] in RARITIES and not g['set']]
 usage=Counter();report=[];setcatalog={str(s[0]['set']):[g['id'] for g in s] for s in sets}
 (work/'curation-set-catalog.json').write_text(json.dumps(setcatalog,separators=(',',':')),encoding='utf8')
 regions={r['id']:r for r in policy['regions']};scope_by_id={d['id']:d for d in scope['dungeons']}
 profiles={d['id']:map_profile(scope_by_id[d['id']]['path']) for d in policy['dungeons']}
 cohorts=defaultdict(list)
 for d in policy['dungeons']:cohorts[(d['region'],d['theme'])].append(d)
 ordinal={d['id']:i for rows in cohorts.values() for i,d in enumerate(sorted(rows,key=lambda d:(scope_by_id[d['id']]['path'],d['id'])))}
 def semantic(d,g):
  region=regions[d['region']]
  affinity=1+int(g['kind'] in policy['continents'][d['continent']])+3*int(bool(g['themes']&region['theme']) or g['kind'] in region['kinds'])+3*int(bool(g['themes']&d['theme']) or g['kind']==d['focus'])
  return (affinity-1)*8+48*int(bool(g['themes']&d['theme']))+4*int(meta[g['id']]['effect'])
 for d in policy['dungeons']:
  profile=profiles[d['id']];budget=profile['budget'];wanted_sets=profile['sets'];chosen=[];localnames=set();parts=Counter();selected_families=set()
  def fits(group):return (not group[0]['set'] or family(setnames[group[0]['set']]) not in selected_families) and all((g['rarity'],g['kind'],byid[g['id']]['name']) not in localnames and g['id'] not in chosen for g in group)
  def take(group):
   for g in group:
    chosen.append(g['id']);usage[g['id']]+=1;parts[g['kind']]+=1;localnames.add((g['rarity'],g['kind'],byid[g['id']]['name']))
  # A region/theme shares a small palette, with overlapping rotations for
  # neighbouring maps. No world-wide usage penalty spreads sets evenly.
  seed=(d['region']<<32)^d['theme']
  ranked=sorted(sets,key=lambda group:(-sum(semantic(d,g) for g in group)/len(group),mix(seed^group[0]['set'])))
  palette=[];palette_families=set()
  for group in ranked:
   key=family(setnames[group[0]['set']])
   if key in palette_families:continue
   palette.append(group);palette_families.add(key)
   if len(palette)==DESIGN['regional_palette_size']:break
  offset=ordinal[d['id']]%len(palette)
  rotated=palette[offset:]+palette[:offset]
  candidates=([ranked[0]] if ordinal[d['id']]%2==0 else [])+rotated+ranked
  selected_sets=[]
  for group in candidates:
   if not fits(group):continue
   left=wanted_sets-len(selected_sets)-1
   # Reserve actual complete-set sizes, including the modern 37-piece sets;
   # a two-piece assumption can leave the last sets impossible to complete.
   other_families={}
   for other in sets:
    key=family(setnames[other[0]['set']])
    if key==family(setnames[group[0]['set']]) or not fits(other):continue
    other_families[key]=min(other_families.get(key,len(other)),len(other))
   other_sizes=sorted(other_families.values())
   if len(other_sizes)<left or len(group)+len(chosen)+sum(other_sizes[:left])+3>budget:continue
   take(group);selected_sets.append(group[0]['set']);selected_families.add(family(setnames[group[0]['set']]))
   if len(selected_sets)==wanted_sets:break
  if len(selected_sets)!=wanted_sets:raise ValueError(('not enough sets in map budget',d['id'],profile,selected_sets))
  ranked_singles=sorted(singles,key=lambda g:(-semantic(d,g),mix((d['id']<<32)^g['id'])))
  for rarity in RARITIES:
   take([next(g for g in ranked_singles if g['rarity']==rarity and fits([g]))])
  # Standalone selection keeps the dungeon's own ranking. Repetition across
  # maps is intentional; no fixed slot or rarity quota flattens the pools.
  for g in ranked_singles:
   if len(chosen)==budget:break
   if fits([g]):take([g])
  if len(chosen)!=budget:raise ValueError(('not enough standalone targets',d['id'],profile))
  d['items']=sorted(chosen);selected=set(chosen)
  for sid in selected_sets:assert set(setcatalog[str(sid)])<=selected,('partial set',d['id'],sid)
  report.append(dict(id=d['id'],name=scope_by_id[d['id']]['name'],path=scope_by_id[d['id']]['path'],profile=profile,sets=selected_sets,theme=d['theme'],focus=d['focus'],items=[dict(id=i,name=byid[i]['name'],rarity=gear[i]['rarity'],set=gear[i]['set'],kind=gear[i]['kind']) for i in chosen]))
 policy['version']=3;policy.pop('common_high_percent',None);policy['global_percent']=DESIGN['global_percent']
 pools=[set(d['items']) for d in policy['dungeons']]
 maximum=max(len(a&b) for i,a in enumerate(pools) for b in pools[i+1:])
 audit=dict(dungeons=len(pools),advertised_per_dungeon=dict(min=min(map(len,pools)),max=max(map(len,pools))),set_count_range=[min(len(r['sets']) for r in report),max(len(r['sets']) for r in report)],budget_histogram=dict(sorted(Counter(len(p) for p in pools).items())),set_histogram=dict(sorted(Counter(len(r['sets']) for r in report).items())),hidden_global_rarities=[7,8],global_percent=DESIGN['global_percent'],complete_sets=True,global_equipment=sum(g['global'] for g in policy['equipment']),occupational_background=len(batch),families=familyreport,canonical_high_equipment=len(canonical),featured_unique=len(usage),exclusive_items=sum(v==1 for v in usage.values()),max_shared_targets=maximum,common_equipment=sum(g['common'] for g in policy['equipment']),common_high_equipment=sum(g['common'] and g['rarity']>=3 for g in policy['equipment']))
 (work/'focused-loot-audit.json').write_text(json.dumps(audit,ensure_ascii=False,indent=2),encoding='utf8')
 (work/'focused-loot-dungeons.json').write_text(json.dumps(sorted(report,key=lambda d:d['id']),ensure_ascii=False,indent=2),encoding='utf8')
 print(json.dumps(audit,ensure_ascii=False),flush=True)

if __name__=='__main__':
 import argparse,zipfile
 ap=argparse.ArgumentParser();ap.add_argument('--work',type=Path,required=True);ap.add_argument('--apply',action='store_true');args=ap.parse_args();work=args.work
 policy=json.loads((work/'policy.json').read_text('utf8'));items=json.loads((work/'equipment.json').read_text('utf8'));scope=json.loads((work/'scope.json').read_text('utf8'))
 allocate(policy,items,scope,work)
 from generate import native_data
 native_data(policy)
 (work/'policy.json').write_text(json.dumps(policy,ensure_ascii=False,separators=(',',':')),encoding='utf8')
 if args.apply:
  path='etc/localworldequipment.cos';target=ROOT/'script'/path
  with zipfile.ZipFile(work/'curation-before.zip','a',zipfile.ZIP_DEFLATED) as z:
   if path not in z.namelist():z.writestr(path,target.read_bytes())
  target.write_text('#PVF_File\n[explain]\n\t`'+json.dumps(policy,ensure_ascii=False,separators=(',',':'))+'`\n',encoding='utf-8-sig')
