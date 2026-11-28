"""Apply the reviewed legacy-hit redesign data to script and project epic roots.

The JSON is the author for this revision's explicit files only. Unowned roots,
ordinary item metadata and unrelated pending work remain unchanged. No runtime
is started and this tool never packages PVF.
"""
from pathlib import Path
from collections import Counter
from datetime import datetime
import argparse,json,re,sys,zipfile,difflib,posixpath
HERE=Path(__file__).resolve().parent
ROOT=HERE.parents[3]
SCRIPT=ROOT/'script'
DESIGN=HERE/'legacy-hit-design.json'
MAIN_NAMES=['shoes','armor','weapons','jewelry','special']
sys.path.insert(0,str(HERE))
from apply_epic_design import encode_script_strings

def norm(s):return s.replace('\r\n','\n').replace('\r','\n')
def read(path):return norm(path.read_text('utf-8-sig'))
def dump(v):return json.dumps(v,ensure_ascii=False,indent=2)+'\n'
def script_text(relative,text):
 text=norm(text)
 if relative.startswith('passiveobject/equipmentpassiveobject/local_legacy_hit/') and relative.endswith(('.obj','.act')):
  parent=posixpath.dirname(relative)
  text=re.sub(r'(?im)^([ \t]*)(passiveobject/[^\n]+\.(?:act|ani|atk))[ \t]*$',lambda m:m[1]+posixpath.relpath(m[2].lower(),parent),text)
  if relative.endswith('.obj'):
   text=re.sub(r'(?m)^(\[(?:normal|pass all|do not pass|destroy condition|on end of animation|time limite)\])$',r'\t\1',text)
 if relative.endswith(('.equ','.etc')):
  text=encode_script_strings(text)
  text='\n'.join(line for line in text.split('\n') if line!='').rstrip('\n')+'\n'
 return text
def guarded(script,relative):
 p=(script/relative).resolve()
 if script.resolve() not in p.parents or p.suffix.lower() in ('.pvf','.dat','.exe'):raise ValueError('invalid target '+relative)
 return p

def source_cell(row,key):
 value=row.get(key,row.get(key+'_lines'))
 if isinstance(value,list):return '\n'.join(value)+('' if value and value[-1]=='' else '\n')
 return value

def files_from(doc):
 rows=doc.get('files',doc.get('changes',[]))
 if isinstance(rows,dict):rows=[dict(path=k,**v) for k,v in rows.items()]
 emitted=set()
 for r in rows:
  after=source_cell(r,'after')
  if after is not None:
   emitted.add(r['path']);yield dict(r,before=source_cell(r,'before'),after=after)
 for r in doc.get('assets',[]):
  if r['path'] in emitted:continue
  after=source_cell(r,'after')
  if after is None:after=source_cell(r,'text')
  if after is None:continue
  yield dict(r,before=source_cell(r,'before'),after=after)

def compile_packages(paths,work):
 sources=[]; entries={}; registry=[]; decisions=[]
 proof_file=ROOT/'知识区/归档/任务区必要原证/史诗本体特色复核_20261026/original-levels.json'
 proofs=json.loads(proof_file.read_text('utf8'))['entries']
 levels={r['path']:r['original_level'] for r in proofs if r.get('original_level') is not None}
 evidence={r['path']:{'source':'史诗逐根原级证据','path':'知识区/归档/任务区必要原证/史诗本体特色复核_20261026/original-levels.json','original_level':r['original_level']} for r in proofs if r.get('original_level') is not None}
 inventory=work.parent/'all-rarity-inventory.json'
 if inventory.exists():
  for r in json.loads(inventory.read_text('utf8'))['items']:
   if r.get('original_level') is not None:
    levels.setdefault(r['path'],r['original_level'])
    evidence.setdefault(r['path'],dict(source=r.get('original_source'),path=('D:/Game/DNF/90server/script/'+r['path']) if r.get('original_source')=='90CN exact path' else r['path'],original_level=r['original_level']))
 for p in paths:
  doc=json.loads(p.read_text('utf-8-sig'));sources.append(str(p))
  if doc.get('status','').startswith(('authoring','in_progress')):raise ValueError('unfinished '+str(p))
  for row in files_from(doc):
   rel=row['path'].replace('\\','/').removeprefix('script/')
   if isinstance(row.get('before'),list):row['before']='\n'.join(row['before'])+'\n'
   after=script_text(rel,row['after'])
   before=row.get('before');before=norm(before) if isinstance(before,str) else None
   if before is not None and not before.endswith('\n'):before+='\n'
   if rel.startswith('equipment/character/') and '/partset' not in rel:
    level=levels.get(rel)
    if level is None or level>=80:raise ValueError('original level not authorized: '+rel+' '+str(level))
    row['original_level']=level
   if before==after:continue
   item=dict(path=rel,before=before,after=after,reason=row.get('reason','reviewed original<80 legacy-hit redesign'),root_ids=row.get('root_ids',row.get('ids',[])),original_level=row.get('original_level'))
   if rel in evidence:item['original_level_evidence']=evidence[rel]
   if rel in entries and entries[rel]['after']!=after:raise ValueError('conflicting candidate '+rel)
   entries[rel]=item
  rows=doc.get('registry_additions',doc.get('registries',[]))
  if isinstance(rows,dict):
   for kind,ls in rows.items():
    for row in ls:registry.append(dict(row,kind=kind))
  else:registry.extend(rows)
  decisions.extend(doc.get('decisions',doc.get('reviews',[])))
  decisions.extend(dict(root_ids=[r['root_id']],path=r['root_path'],name=r.get('name'),original_level=r.get('original_level'),decision=r.get('decision')) for r in doc.get('roots',[]) if 'decision' in r)
 design=dict(schema=1,status='ready',author='2026-10-31 user-authorized percentage-first legacy-hit redesign',scope=dict(original_level_max_exclusive=80,not_flat_mainstat_div250=True,no_runtime_start=True),source_packages=sources,files=sorted(entries.values(),key=lambda x:x['path']),registry_additions=registry,decisions=decisions)
 work.mkdir(parents=True,exist_ok=True);(work/'legacy-hit-design.candidate.json').write_text(dump(design),'utf8')
 return design

def registry_plans(design):
 result=[];groups={}
 for row in design.get('registry_additions',[]):
  kind=row['kind'].lower().replace('_','')
  rel={'appendage':'list/appendage.lst','apd':'list/appendage.lst','passiveobject':'list/passiveobject.lst','po':'list/passiveobject.lst'}[kind]
  groups.setdefault(rel,[]).append(row)
 for rel,rows in groups.items():
  p=SCRIPT/rel;before=read(p);after=before
  seen={}
  for m in re.finditer(r'(?m)^\s*(\d+)\s*\n[ \t]*(?:`([^`\n]+)`|([^\n]+))',before):seen[int(m[1])]=(m[2] or m[3]).strip().replace('\\','/').lower()
  for row in sorted(rows,key=lambda r:r['id']):
   ident=int(row['id']);value=row['path'].replace('\\','/')
   canonical=value.lower()
   if ident in seen:
    if seen[ident]!=canonical:raise ValueError('registry id collision '+str(ident))
    continue
   if canonical in seen.values():raise ValueError('registry path duplicate '+value)
   after=after.rstrip('\n')+'\n\t'+str(ident)+'\n\t'+value+'\n';seen[ident]=canonical
  if after!=before:result.append(dict(path=rel,before=before,after=after,reason='private native effect registration'))
 return result

def epic_projection(design):
 files={r['path']:r for r in design['files'] if r['path'].endswith('.equ') and r['path'].startswith('equipment/character/') and '/partset' not in r['path']};plans=[];owned=[]
 for name in MAIN_NAMES:
  path=HERE/('epic-design-'+name+'.json');before=path.read_text('utf-8-sig');data=json.loads(before);changed=False
  for row in data['roots']:
   patch=files.get(row['root_path'])
   if not patch:continue
   # The exact current entry remains in its same category and original-level gate.
   row['verdict']='revise'
   row['changes']=[dict(op='replace',before=patch['before'],after=patch['after'],note='Projection of legacy-hit-design.json; this root is owned by that explicit revision.')]
   row['reason']='2026-10-31：'+patch['reason']
   row['budget_reason']='核心收益真实百分比化，原生条件、目标与收益共同设计；不以固定力智/250计价。单件、套装、功能和代价分开核实。'
   m=re.search(r'(?m)^\[basic explain\]\s*\n\s*`([^`]*)`',patch['after'])
   if m:row['final_description']=m[1].replace('\\n','\n')
   row['legacy_hit_revision']=dict(source='legacy-hit-design.json',date='2026-10-31',original_level=patch.get('original_level'))
   scope=dict(row.get('scope_review') or {})
   basis='2026-10-31用户明确授权原80以下相关受击效果现代化；'
   previous=scope.get('basis','')
   scope.update(mode='refurbishment',original_performance_poor=True)
   scope['basis']=previous if previous.startswith(basis) else basis+'旧受击收益、固定核心增益或套装联动不完整，依据本轮逐根原文重新设计；'+previous
   row['scope_review']=scope
   owned.append(row['root_id']);changed=True
  for payload in data.get('appendages',[]):
   patch=next((r for r in design['files'] if r['path'].lower()==payload.get('path','').lower()),None)
   if patch and payload.get('text')!=patch['after']:
    payload['text']=patch['after'];changed=True
  if changed:plans.append((path,before,dump(data)))
 return plans,owned

def apply(design,work,do_apply):
 plans=[]
 previous=json.loads(DESIGN.read_text('utf8')) if DESIGN.exists() else {}
 prior={row['path']:norm(row['after']) for row in previous.get('files',[])}
 for row in [*design['files'],*registry_plans(design)]:
  p=guarded(SCRIPT,row['path']);actual=read(p) if p.exists() else None;before=row.get('before');after=norm(row['after'])
  if actual==after:continue
  if actual!=before and actual!=prior.get(row['path']):raise ValueError('source changed: '+row['path'])
  plans.append((p,actual,after,row['path']))
 projection,owned=epic_projection(design)
 info=dict(status='prepared',files=len(plans),new=sum(a is None for p,a,b,r in plans),epic_roots=len(owned),kinds=dict(Counter(Path(r).suffix for p,a,b,r in plans)),owned_root_ids=owned)
 work.mkdir(parents=True,exist_ok=True);(work/'implementation-plan.json').write_text(dump(info),'utf8');print(json.dumps(info,ensure_ascii=False),flush=True)
 if not do_apply:return
 # Keep exact original bytes once; no archive binary is read or copied.
 beforezip=work/'before.zip'
 with zipfile.ZipFile(beforezip,'a',compression=zipfile.ZIP_DEFLATED) as z:
  have=set(z.namelist())
  for p,a,b,r in plans:
   if p.exists() and 'script/'+r not in have:z.writestr('script/'+r,p.read_bytes())
  for p,a,b in projection:
   rel=p.relative_to(ROOT).as_posix()
   if rel not in have:z.writestr(rel,p.read_bytes())
  if DESIGN.exists() and DESIGN.relative_to(ROOT).as_posix() not in have:z.writestr(DESIGN.relative_to(ROOT).as_posix(),DESIGN.read_bytes())
 # Reread the entire actual write set before the first production write.
 for p,a,b,r in plans:
  if (read(p) if p.exists() else None)!=a:raise ValueError('concurrent source change '+r)
 for p,a,b in projection:
  if p.read_text('utf-8-sig')!=a:raise ValueError('concurrent author change '+str(p))
 for p,a,b,r in plans:
  original=p.read_bytes() if p.exists() else b'';bom=original.startswith(b'\xef\xbb\xbf');crlf=b'\r\n' in original
  p.parent.mkdir(parents=True,exist_ok=True);data=b.replace('\n','\r\n') if crlf else b
  p.write_bytes((b'\xef\xbb\xbf' if bom else b'')+data.encode('utf8'))
 for p,a,b in projection:p.write_text(b,'utf8')
 DESIGN.write_text(dump(design),'utf8')
 manifest=work/'paths.txt';existing=set(manifest.read_text('utf8').splitlines()) if manifest.exists() else set();existing.update(r for p,a,b,r in plans)
 manifest.write_text('\n'.join(sorted(existing))+'\n','utf8')
 info.update(status='applied',written=len(plans),paths=str(manifest),before_archive=str(beforezip));(work/'implementation-plan.json').write_text(dump(info),'utf8');print(json.dumps(info,ensure_ascii=False),flush=True)

def main():
 ap=argparse.ArgumentParser();ap.add_argument('--package',type=Path,action='append');ap.add_argument('--work',type=Path,required=True);ap.add_argument('--apply',action='store_true');a=ap.parse_args()
 design=compile_packages(a.package,a.work) if a.package else json.loads(DESIGN.read_text('utf8'))
 apply(design,a.work,a.apply)
if __name__=='__main__':main()
