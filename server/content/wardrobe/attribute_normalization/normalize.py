"""Maintain source avatar equality. Reads root/script; never reads or packs PVF.

Audit by default. --apply requires an output directory for exact changed-item
before text and an explicit sync-script manifest; the caller owns deployment.
"""
from __future__ import annotations
import argparse
import collections
import gzip
import json
import re
import time
import importlib.util
from pathlib import Path

HERE=Path(__file__).resolve().parent
_national_spec=importlib.util.spec_from_file_location('wardrobe_national_names',HERE.parent/'national_names.py')
_national=importlib.util.module_from_spec(_national_spec)
_national_spec.loader.exec_module(_national)
TAG=re.compile(r'^\[([^\r\n]+)\][ \t]*\r?$',re.M)
SLOTS={'[hat avatar]':'帽子','[hair avatar]':'头发','[face avatar]':'脸部','[breast avatar]':'胸部','[coat avatar]':'上衣','[pants avatar]':'下装','[waist avatar]':'腰部','[shoes avatar]':'鞋子','[skin avatar]':'皮肤','[weapon avatar]':'武器装扮','[aurora avatar]':'光环'}
NORMAL={'[hat avatar]':'cap','[hair avatar]':'hair','[face avatar]':'face','[breast avatar]':'neck','[coat avatar]':'coat','[pants avatar]':'pants','[waist avatar]':'belt','[shoes avatar]':'shoes'}
# Native conversion tables own all eight template IDs and ability-case choices.
FAMILIES={
 'swordman/avatar':('swordman','鬼剑士'),'fighter/avatar':('fighter','女格斗家'),
 'fighter/at_avatar':('atfighter','男格斗家'),'gunner/avatar':('gunner','男神枪手'),
 'gunner/at_avatar':('atgunner','女神枪手'),'mage/avatar':('mage','女魔法师'),
 'mage/at_avatar':('atmage','男魔法师'),'priest/avatar':('priest','男圣职者'),
 'thief/avatar':('thief','暗夜使者'),'swordman/at_avatar':('atswordman','女鬼剑士'),
 'knight/avatar':('knight','守护者'),'demoniclancer/avatar':('demonic_lancer','魔枪士'),
 'priest/at_avatar':('atpriest','女圣职者'),'gunblader/avatar':('gun_blader','枪剑士'),
 'archer/avatar':('archer','弓箭手')}
CLOSED={'usable job','item category','avatar type select','avatar select ability','skill levelup','aura ability'}
DROP_GROUPS={'if','then','multiple then','pvp','all skill item container','level linear ability','level section ability','emblem socket default','avatar type select','avatar select ability','skill levelup','aura ability'}
COSMETIC=set('''usable job|attach type|icon|avatar func filter|move wav|equipment type|aura hud icon|aurora graphic effects|animation job|variation|layer variation|sub type|enable dye|hide grow avatar|hide equipment|hide layer|icon marks|field image|expand ani|ani equiped type|ani order|expand attack box|expand ani sound|equipment ani script|expand path|special ability|chat emoticon index|item category|custom wav|int data|string data|partial hide layer|particle|effect|type|attach pos|index|option|file name|msg balloon on mucu skill|casting|change type ultimateSkillCurScene|aura pos datas|tong avatar|hide basic avatar|tooltip only hide equipment|replace avatar ani|spectrum avatar|aurora virtual motion|select character view aurora graphic effects|specific sound|ban animation in pvp|view default equipment|change motion info index|change motion info type|full avatar|hide avatar in town|set effect file|rest ani|stay ani|character hide layer set|aurora virtual motion weapon effect|hide grow avatar by motion|character hide layer nonset|virtual character hide layer|aura graphic effect direction|sub variation|exception rest ani|exception stay ani|animation growtype|expand int data|off grade genuine effect|do not hide in dungeon|useable growtype|move ani|dash ani|additional effect ani|effect part set index|reference effect part set index|module|extra icon|character name y revision'''.split('|'))
VISUAL={'animation job','variation','layer variation','sub variation','expand ani','ani equiped type','ani order','equipment ani script','expand path','hide layer','hide equipment','aurora graphic effects','aura hud icon','effect part set index','reference effect part set index','set effect file','rest ani','stay ani'}

def blocks(text):
 hits=list(TAG.finditer(text))
 return [(h.group(1),h.start(),hits[i+1].start() if i+1<len(hits) else len(text)) for i,h in enumerate(hits)]

def field(text,key):
 parts=blocks(text)
 for i,(name,start,end) in enumerate(parts):
  if name!=key:continue
  if key in CLOSED:
   for name2,start2,end2 in parts[i+1:]:
    if name2=='/'+key:return text[start:end2]
  return text[start:end]
 return ''

def value(text,key):
 raw=field(text,key)
 if not raw:return ''
 body=raw.split('\n',1)[1].strip()
 return re.sub(r'\n\[/'+re.escape(key)+r'\]$','',body).strip()

def read(root,path):return (root/'script'/path).read_text(encoding='utf-8-sig')

def item_index(root):
 lines=read(root,'list/equipment.lst').splitlines()
 return {int(lines[i-1].strip()):s.strip() for i,s in enumerate(lines) if s.strip().startswith('equipment/') and s.strip().endswith('.equ')}

def default_ids(root):
 ids=set();sources=[root/'script/character/characterinfo.etc',*sorted((root/'script/character/characteretc').glob('*.etc'))]
 for path in sources:
  text=path.read_text(encoding='utf-8-sig')
  for key,start,end in blocks(text):
   if key=='default equipment index':
    ids.update(int(x) for x in re.findall(r'-?\d+',text[start:end]) if int(x)>0)
  for m in re.finditer(r'\[(equipment index|key value index)\]\s*defaultEquipment\b(.*?)\[/\1\]',text,re.S):
   ids.update(int(x) for x in re.findall(r'-?\d+',m.group(2)) if int(x)>0)
 return ids

def template_fields(root,index):
 out={}
 for family,(table_name,label) in FAMILIES.items():
  table=read(root,'etc/conversionavatar_'+table_name+'.etc')
  for kind in NORMAL:
   section={'[breast avatar]':'neck avatar','[waist avatar]':'belt avatar'}.get(kind,kind[1:-1])
   m=re.search(r'\['+re.escape(section)+r'\]\s*(\d+)',table)
   if not m:raise ValueError(('missing native rare conversion part',family,kind))
   text=read(root,index[int(m.group(1))])
   if value(text,'grade')!='3' or value(text,'rarity')!='2':raise ValueError(('conversion template is not native rare',family,kind))
   out[family,kind]=''.join(field(text,k) for k in ('avatar type select','avatar select ability','ability case index','skill levelup'))
 return out

def cosmetic_body(text):
 parts=blocks(text);closing={name[1:] for name,s,e in parts if name.startswith('/')};skip=None;depth=0;out=[]
 for key,start,end in parts:
  if skip:
   if key==skip:depth+=1
   if key=='/'+skip:
    depth-=1
    if depth==0:skip=None
   continue
  if key in DROP_GROUPS:
   if key in closing:skip=key;depth=1
   continue
  if key.lstrip('/') in COSMETIC:out.append('[expand attack box]\n\t0\n' if key=='expand attack box' else text[start:end])
 if skip:raise ValueError(('unclosed source group',skip))
 return ''.join(out)

def needs_name(name,itemid):
 return not name or not re.search(r'[\u3400-\u9fff]',name) or bool(re.search(r'[A-Za-z]{3,}|[\uac00-\ud7af]|\d{8,}|姓名_|^电话[：:]|传真[：:]|\{S\d+\}|::|�',name))

def localized_name(itemid,path,kind,jobs,category,text,counters,looks):
 official=_national.avatar_name(itemid,text)
 if official:return official
 name=value(text,'name').strip('`')
 if not needs_name(name,itemid):return name.replace('`','')
 family='/'.join(path.split('/')[2:4]).lower();label=FAMILIES.get(family,('','通用'))[1]
 if jobs==['creator mage']:label='缔造者'
 if jobs==['demonic swordman']:label='黑暗武士'
 slot=SLOTS[kind]
 if category=='clear avatar':return f'{label}·克隆{slot}'
 variation=re.search(r'^\[variation\][ \t]*\n[ \t]*(-?\d+)[ \t]+(-?\d+)',text,re.M)
 if variation:
  style,color=map(int,variation.groups());stem=f'{label}·{slot}·款式{style}'
  if color:stem+=f'·{color}号色'
 else:
  counters[label,kind]+=1;stem=f'{label}·{slot}·款式{counters[label,kind]}'
 signature=''.join(text[s:e] for key,s,e in blocks(text) if key.lstrip('/') in VISUAL)
 group=looks.setdefault(stem,{})
 if signature not in group:group[signature]=len(group)+1
 if group[signature]>1:stem+=f'·{group[signature]}型'
 return stem

def signature(text):
 # Scalars may move past render fields without changing native meaning. Keep
 # the complete ordered render projection, and compare all field bodies too.
 fields=collections.defaultdict(list)
 for key,start,end in blocks(text):fields[key].append(re.sub(r'\s+',' ',text[start:end].partition('\n')[2]).strip())
 # The native set-effect reader scans tags to EOF. Identical field values
 # after that block are unreachable as equipment attributes.
 terminal=next((start for key,start,end in blocks(text) if key=='set effect file'),None)
 business={'grade','rarity','minimum level','part set index','avatar type select','avatar select ability','ability case index','skill levelup','aura ability','explain'}
 swallowed=tuple(key for key,start,end in blocks(text) if terminal is not None and start>terminal and key in business)
 return cosmetic_body(text),dict(fields),swallowed

def normalized(root,itemid,path,text,templates,visuals,counters,looks):
 kind=value(text,'equipment type').splitlines()[0]
 family='/'.join(path.split('/')[2:4]).lower();category=value(text,'item category').strip('`');jobs=re.findall(r'\[([^]]+)\]',value(text,'usable job'))
 name=localized_name(itemid,path,kind,jobs,category,text,counters,looks)
 tail='[grade]\n\t3\n[rarity]\n\t2\n[minimum level]\n\t1\n'
 if kind in NORMAL:
  if (family,kind) not in templates:raise ValueError(('unknown wearable appearance family',itemid,path))
  tail+='[part set index]\n\t3\n'+templates[family,kind]
 else:
  if kind=='[aurora avatar]':tail+='[aura ability]\n\t[none]\n[/aura ability]\n'
  tail+='[avatar type select]\n\t'+'\t'.join(['0','0','0','500','0','0','0']*4)+'\n[/avatar type select]\n'
 if category=='clear avatar':tail+='[explain]\n\t`可以复制同部位装扮的外观，保留自身属性。被复制的装扮需保留在装扮栏中。`\n'
 for group in visuals.get(itemid,[]):tail+=group['text']
 body=cosmetic_body(text)
 if itemid in (101590284,101590285,101590286) and not field(text,'icon'):
  body+=field(read(root,'equipment/character/swordman/avatar/aura/101590283.equ'),'icon')
 # Keep the native EOF-consuming visual block last; it does not return to
 # the equipment parser at [/set effect file]. Preserve its visual payload.
 terminal=next((start for key,start,end in blocks(body) if key=='set effect file'),None)
 if terminal is not None:body=body[:terminal]+tail+body[terminal:]
 else:body+=tail
 new='#PVF_File\n[name]\n\t`'+name+'`\n'+body
 metadata=dict(id=itemid,path=path,type=kind,job=jobs,name=name,grade='3',rarity='2',set='3' if kind in NORMAL else '',category=category)
 return new,metadata

def main():
 parser=argparse.ArgumentParser(description=__doc__)
 parser.add_argument('--client-root',type=Path,default=HERE.parents[4])
 parser.add_argument('--apply',action='store_true')
 parser.add_argument('--output',type=Path,help='Task output directory; required with --apply')
 parser.add_argument('--only-id',type=int,action='append',default=[])
 parser.add_argument('--emit-eligible',action='store_true',help='Write derived eligible.json into --output for catalog generation')
 args=parser.parse_args()
 if args.apply and not args.output:parser.error('--apply requires --output for exact before values and explicit manifest')
 if args.emit_eligible and not args.output:parser.error('--emit-eligible requires --output')
 root=args.client_root.resolve();index=item_index(root);policy=json.loads((HERE/'policy.json').read_text(encoding='utf8'));templates=template_fields(root,index)
 excluded=default_ids(root)|set(policy['curated_exclusions']['transparent_appearance_equivalents'])|set(policy['curated_exclusions']['filming_accessories'])
 visual_rows=json.loads((HERE/'cosmetic_triggers.json').read_text(encoding='utf8'))['entries'];visuals={r['id']:r['groups'] for r in visual_rows}
 counters=collections.Counter();looks={};stats=collections.Counter();changed=[];eligible=[];started=time.time();journal=None
 if args.output:
  args.output.mkdir(parents=True,exist_ok=True)
  if args.apply:journal=gzip.open(args.output/'before-changed-equ.jsonl.gz','wt',encoding='utf8',compresslevel=6)
 try:
  for itemid,path in index.items():
   if args.only_id and itemid not in args.only_id:continue
   text=read(root,path);kind=value(text,'equipment type').splitlines();kind=kind[0] if kind else ''
   if kind not in SLOTS:continue
   stats['registered_avatar']+=1
   if itemid in excluded:stats['excluded']+=1;continue
   new,row=normalized(root,itemid,path,text,templates,visuals,counters,looks);stats['eligible']+=1;stats[kind]+=1
   if args.emit_eligible:eligible.append(row)
   if signature(text)!=signature(new):
    stats['changed']+=1;changed.append(path)
    if args.apply:
     target=root/'script'/path
     if target.read_text(encoding='utf-8-sig')!=text:raise RuntimeError(('source changed during normalization',path))
     journal.write(json.dumps({'id':itemid,'path':path,'before':text},ensure_ascii=False)+'\n')
     target.write_text(new,encoding='utf8',newline='\n')
     if target.read_text(encoding='utf8')!=new:raise RuntimeError(('source readback mismatch',path))
   else:stats['unchanged']+=1
 finally:
  if journal:journal.close()
 report={'mode':'apply' if args.apply else 'audit','client_root':str(root),'registered_equipment':len(index),'stats':dict(stats),'changed_path_count':len(changed),'seconds':round(time.time()-started,3),'packed':False}
 if args.output:
  (args.output/'report.json').write_text(json.dumps(report,ensure_ascii=False,indent=2),encoding='utf8')
  (args.output/'paths.txt').write_text(''.join(p+'\n' for p in changed),encoding='utf8')
  if args.emit_eligible:(args.output/'eligible.json').write_text(json.dumps(eligible,ensure_ascii=False,separators=(',',':')),encoding='utf8')
 print(json.dumps(report,ensure_ascii=False,indent=2))

if __name__=='__main__':main()
