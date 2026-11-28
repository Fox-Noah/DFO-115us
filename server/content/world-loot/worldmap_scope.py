"""Resolve current base-worldmap nodes through registered town entrances.

A quest reference alone does not create a selectable dungeon. Extra-map modes
are separate consumers and must not be unioned into ordinary world maps.
"""
from collections import defaultdict
from pathlib import Path
import re

def normalize(path):return re.sub(r'[\\/]+','/',path).lower()

def nodes(text,indexed):
 result=[]
 for block in re.findall(r'(?m)^\[dungeon\](.*?)^\[/dungeon\]',text,re.S):
  tokens=re.findall(r'\[[^\]]+\]|-?\d+',block)
  # Slot-system pages can declare a flat list instead of legacy quest pairs.
  if tokens and all(t.isdigit() for t in tokens) and (len(tokens)%2 or all(int(t) in indexed for t in tokens)):
   result.extend(dict(id=int(t),condition='slot',argument=None) for t in tokens);continue
  i=0
  while i<len(tokens):
   if i+1>=len(tokens):raise ValueError(('incomplete worldmap dungeon pair',tokens[-8:]))
   ident=int(tokens[i]);condition=tokens[i+1];argument=None;i+=2
   if condition.startswith('['):
    argument=int(tokens[i]);i+=1
   result.append(dict(id=ident,condition=condition,argument=argument))
 return result

def current_pages(script,registry,read,field):
 indexed={i:normalize(p) for i,p in registry(script/'list/dungeon.lst','dgn')}
 areas={};gates=defaultdict(list);inbound=defaultdict(set)
 def map_path(path):
  path=normalize(path)
  return path if (script/path).is_file() else 'map/'+path
 def portals(path,seen):
  if path in seen:return
  seen.add(path)
  if not (script/path).is_file():return
  source=read(script/path)
  for block in re.findall(r'(?m)^\[town movable area\](.*?)^\[/town movable area\]',source,re.S):
   # Six values per portal; subsequent tags carry quest/guide conditions,
   # not more rectangle coordinates. Keep all complete numeric runs.
   for run in re.split(r'\[[^\]]+\]',block):
    numbers=[int(t) for t in re.findall(r'-?\d+',run)]
    if not numbers or len(numbers)%6:continue
    for i in range(0,len(numbers),6):yield numbers[i+4],numbers[i+5]
  imports=re.search(r'(?m)^\[import script\]\s*\n\s*([^\s]+\.map)',source)
  if imports:yield from portals(map_path(imports[1]),seen)
 for town,path in registry(script/'list/town.lst','twn'):
  for block in re.findall(r'(?m)^\[area\](.*?)^\[/area\]',read(script/path),re.S):
   match=re.match(r'\s*(\d+)\s+([^\s]+\.map)',block)
   if not match:continue
   key=(town,int(match[1]));maps=[map_path(match[2])]
   for phase in re.findall(r'(?m)^\[phase\](.*?)^\[/phase\]',block,re.S):
    maps.extend(map_path(p) for p in re.findall(r'\S+\.map',phase))
   areas[key]=dict(town=town,area=key[1],town_path=path,maps=maps)
   base=re.sub(r'(?m)^\[extra dungeon gate\].*?^\[/extra dungeon gate\]','',block,flags=re.S)
   gate=re.search(r'\[dungeon gate\]\s*(\d+)',base)
   if gate:gates[int(gate[1])].append(key)
   for mp in maps:
    for target in portals(mp,set()):inbound[target].add(key)
 pages=[]
 for wid,path in registry(script/'list/worldmap.lst','wdm'):
  path=normalize(path);text=re.sub(r'(?m)^\[extra map\].*?^\[/extra map\]','',read(script/path),flags=re.S)
  entrances=[dict(**areas[k],inbound=[list(x) for x in sorted(inbound[k]) if x in areas]) for k in gates[wid]]
  ui=normalize(field(text,'ui path'));uiids=set()
  if ui and (script/ui).is_file():
   raw=(script/ui).read_bytes();encoding='utf-16' if raw.startswith((b'\xff\xfe',b'\xfe\xff')) else 'utf-16le' if b'\0' in raw[:100] else 'utf-8-sig'
   uiids={int(i) for i in re.findall(r'dungeonIndex="NUM:(\d+)"',raw.decode(encoding))}
  declarations=nodes(text,indexed)
  # Defined legacy balloon pages must bind the same dungeon ID. Pages with
  # no XUI path use the current slot-system's declared dungeon IDs instead.
  bound=[n for n in declarations if n['id'] in indexed and (not ui or n['id'] in uiids)]
  live=any(e['inbound'] for e in entrances)
  pages.append(dict(id=wid,path=path,name=field(text,'name'),ui=ui,ui_ids=sorted(uiids),entrances=entrances,nodes=bound if live else [],declared=declarations,reason='' if live else 'no registered incoming town portal'))
 return indexed,pages
