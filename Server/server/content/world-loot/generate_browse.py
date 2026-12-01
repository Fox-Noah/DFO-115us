"""Generate preview metadata and rarity carriers without changing loot policy."""
from pathlib import Path
from concurrent.futures import ThreadPoolExecutor
import argparse,json,re,sys,zipfile,xml.etree.ElementTree as ET
ROOT=Path(__file__).resolve().parents[4];S=ROOT/'script';BASE='contents/2022/110levelextensionsystem/rewarddropsystem/xui/'
RARITIES=[3,6,4];NAMES={3:'神器',6:'传说',4:'史诗'}
def rarity_blocks(policy):
 blocks='[difficulty dropitem group list]\n'
 for diff in range(5):
  rs=[r for r in RARITIES if r<=1 or r in policy['difficulty_rarities'][diff]]
  blocks+='[group info]\n[item index]\n\t'+'\t'.join(str(199990010+r) for r in rs)+'\n[normal group index]\n\t'+'\t'.join('1\t11017' for _ in rs)+'\n[fame info]\n\t'+'\t'.join('0\t0' for _ in rs)+'\n[/group info]\n'
 return blocks+'[/difficulty dropitem group list]'
def source(p):return (S/p).read_text('utf-8-sig')
def icon(g):
 t=source(g['path']);m=re.search(r'(?m)^\[icon\]\s*\n\s*`?([^\r\n`]+)`?\s*\n\s*(\d+)',t)
 if not m:raise ValueError(('missing icon',g['id']))
 return g['id'],g['set'],re.sub('/+','/',m[1].replace('\\','/')),int(m[2])
def wide(s):return 'L'+json.dumps(s,ensure_ascii=False)
def main():
 ap=argparse.ArgumentParser();ap.add_argument('--work',type=Path,required=True);ap.add_argument('--apply',action='store_true');a=ap.parse_args();w=a.work
 equipment=json.loads((w/'equipment.json').read_text('utf8'));policy=json.loads((w/'policy.json').read_text('utf8'));scope=json.loads((w/'scope.json').read_text('utf8'))
 equipment=sorted(equipment,key=lambda g:g['id'])
 assert [g['id'] for g in equipment]==sorted(g['id'] for g in policy['equipment'])
 with ThreadPoolExecutor(max_workers=12) as pool:meta=list(pool.map(icon,equipment))
 images=sorted({g[2] for g in meta});imageids={s:i for i,s in enumerate(images)}
 sets={}
 for m in re.finditer(r'(?m)^\[equipment part set\]\s*\n\s*(\d+)\s*\n\s*([^\n]+)\n\s*`([^`]*)`',source('etc/equipmentpartset.etc')):
  name=m[3].strip()
  if not name:
   st=source('equipment/'+m[2].strip());nm=re.search(r'(?m)^\[name\]\s*\n\s*`([^`]+)`',st)
   name=nm[1].strip() if nm else ''
  if not name:
   members=[g['name'] for g in equipment if g['set']==int(m[1])]
   name=__import__('os').path.commonprefix(members).strip(' ·-') or '无名套装'
  sets[int(m[1])]=name
 used={g[1] for g in meta if g[1]};missing=used-sets.keys()
 if missing:raise ValueError(('unregistered part sets',sorted(missing)))
 lines=['#pragma once','namespace world_loot_browse_data {','struct Metadata { unsigned id,set; unsigned short image,frame; };','inline constexpr const wchar_t* Images[]{']+[wide(s)+',' for s in images]+['};','inline constexpr Metadata Items[]{']+['{%d,%d,%d,%d},'%(i,st,imageids[im],fr) for i,st,im,fr in meta]+['};','struct SetName { unsigned id; const wchar_t* name; };','inline constexpr SetName Sets[]{']+['{%d,%s},'%(i,wide(sets[i])) for i in sorted(used)]+['};','}']
 header=ROOT/'补丁合集/world-loot/browse_data.h';header.write_text('\n'.join(lines)+'\n',encoding='utf8')
 changes={};carrier_lists={}
 for diff in range(5):
  rs=[r for r in RARITIES if r<=1 or r in policy['difficulty_rarities'][diff]]
  carrier_lists[diff]=rs
 blocks=rarity_blocks(policy)
 for d in scope['dungeons']:
  t=source(d['path']);t=re.sub(r'(?ms)^\[difficulty dropitem group list\].*?^\[/difficulty dropitem group list\]',lambda m:blocks,t)
  changes[d['path']]=t.encode('utf-8-sig')
 lst=source('list/stackable.lst').rstrip('\r\n')+'\n'
 for r in RARITIES:
  ident=199990010+r;p=f'stackable/worldloot/{ident}.stk'
  if not re.search(r'(?m)^\s*'+str(ident)+r'\s*$',lst):lst+='\t'+str(ident)+'\n\t'+p+'\n'
  path,frame='WorldMap/RewardButton.img',{3:3,6:4,4:5,7:5}[r]
  changes[p]=f'#PVF_File\n[name]\n\t`{NAMES[r]}装备`\n[explain]\n\t`查看本副本的{NAMES[r]}特色掉落`\n[grade]\n\t1\n[rarity]\n\t{r}\n[usable job]\n\t[all]\n[/usable job]\n[attach type]\n\t[free]\n[minimum level]\n\t1\n[icon]\n\t{path}\n\t{frame}\n[stackable type]\n\t[etc]\n\t0\n[move wav]\n\tSCRAP_TOUCH\n[rarity view ignore]\n[disable random drop]\n'.encode('utf-8-sig')
 changes['list/stackable.lst']=lst.encode('utf-8-sig')
 # Shared native window variants retain their original controls. New controls
 # are invisible until the managed carrier adapter enables them.
 for name in ('dungeondropitemlistwindowver2.xui','dungeondropitemlistwindowalter.xui'):
  p=BASE+name;raw=(S/p).read_bytes();t=raw.decode('utf-16le').lstrip('\ufeff').rstrip('\0');root=ET.fromstring(t);controls=root.find('CONTROL')
  for node in list(controls):
   if node.get('ID','').startswith('STR:world_'):controls.remove(node)
  content='<?xml version="1.0" encoding="UTF-8" ?>\n'+ET.tostring(root,encoding='unicode')+'\n\0'
  changes[p]=b'\xff\xfe'+content.encode('utf-16le')
 # Name the native portrait frame so the managed set list can hide the whole
 # decoration, including its black background, without changing other lists.
 p=BASE+'linetemplate.xui';raw=(S/p).read_bytes();t=raw.decode('utf-16le').lstrip('\ufeff').rstrip('\0');root=ET.fromstring(t)
 for node in root.iter('CNUIControlImage'):
  if any(child.get('ID')=='STR:img_portrait' for child in node):node.set('ID','STR:world_portrait_frame')
 changes[p]=b'\xff\xfe'+('<?xml version="1.0" encoding="UTF-8" ?>\n'+ET.tostring(root,encoding='unicode')+'\n\0').encode('utf-16le')
 p='worldmap/ui/common/common.xui';raw=(S/p).read_bytes();root=ET.fromstring(raw.decode('utf-16le').lstrip('\ufeff').rstrip('\0'))
 for node in root.iter():
  if node.get('ID') in ('STR:IDC_WORLDMAP_HELLPARTY_BUTTON','STR:IDC_WORLDMAP_HELLPARTY_EVENT_BUTTON','STR:IDC_WORLDMAP_HELLPARTY_PCBANG_BENEFIT'):node.set('IsVisible','BOOL:false')
 changes[p]=b'\xff\xfe'+('<?xml version="1.0" encoding="UTF-8" ?>\n'+ET.tostring(root,encoding='unicode')+'\n\0').encode('utf-16le')
 changed={p:b for p,b in changes.items() if (S/p).read_bytes()!=b} if all((S/p).exists() for p in changes) else {p:b for p,b in changes.items() if not (S/p).exists() or (S/p).read_bytes()!=b}
 if a.apply:
  with zipfile.ZipFile(w/'browse-before.zip','a',zipfile.ZIP_DEFLATED) as z:
   saved=set(z.namelist())
   for p,b in changed.items():
    if (S/p).exists() and p not in saved:z.writestr(p,(S/p).read_bytes())
    (S/p).parent.mkdir(parents=True,exist_ok=True);(S/p).write_bytes(b)
  (w/'browse-paths.txt').write_text('\n'.join(sorted(changes))+'\n',encoding='utf8')
 report=dict(changed=len(changed),images=len(images),sets=len(used),equipment=len(meta),carrier_lists=carrier_lists,paths=list(changed))
 (w/'browse-plan.json').write_text(json.dumps(report,ensure_ascii=False,indent=2),encoding='utf8');print(json.dumps({k:v for k,v in report.items() if k!='paths'}))
if __name__=='__main__':main()
