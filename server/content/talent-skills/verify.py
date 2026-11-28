"""Historical 2026-10-22 authoring comparison, including that CHR snapshot.

Use verify_revision.py for the current learning rules. This historical check
does not gate later legitimate character balance such as MP regeneration.
"""
import json,sys,zipfile,collections
from pathlib import Path
import content as c

def main():
 data=c.load_design();rows=data['skills'];checks=0
 with zipfile.ZipFile(c.WORK/'before-sources.zip') as before:
  for p in rows:
   s=c.read(c.SCRIPT/p['path']);f=c.meta(s)
   assert c.clean_blank_records(s)==s,(p['path'],'empty S03 record');checks+=1
   for tag,key in [('required level','new_required'),('required level range','new_interval'),('maximum level','new_maximum')]:
    assert c.ints(f,tag)==[p[key]],(p['path'],tag);checks+=1
   assert c.ints(f,'purchase cost')==p['new_cost'];checks+=1
   assert all(n>=1 for n in p['new_cost']);checks+=1
   assert p['new_maximum']==(10 if p['new_cap']==1 else p['new_cap']*2);checks+=1
   if p['kind']=='awakening':assert p['new_cap']==1 and p['new_cost']==[1] and p['new_required'] in (50,85,100)
   else:assert p['new_required']==1
   assert 'fixed level skill' not in f;checks+=1
   assert c.ints(f,'growtype maximum level')==p['new_caps'];checks+=1
   assert c.ints(f,'awakening maximum level')==p['new_awakening'];checks+=1
   old=before.read(p['path']).decode('utf8').replace('\r\n','\n')
   original_fields=c.meta(old)
   for tag in ('awakening','enable by third awakening quest','skill fitness growtype','skill fitness second growtype'):
    assert (tag in f)==(tag in original_fields),(p['path'],tag,'eligibility field presence')
    assert c.ints(f,tag)==c.ints(original_fields,tag),(p['path'],tag,'eligibility changed');checks+=1
   expected_base,_=c.learning_caps(p,p['new_cap'],original_fields)
   for tag,original_values in (('growtype maximum level',expected_base),('awakening maximum level',p['awakening'])):
    assert [v>0 for v in c.ints(f,tag)]==[v>0 for v in original_values],(p['path'],tag,'profession/stage channels changed');checks+=1
   gate='enable by third awakening quest'
   assert sum(tag==gate for tag,_,_,_ in c.blocks(s))==sum(tag=='/'+gate for tag,_,_,_ in c.blocks(s)),(p['path'],'unbalanced awakening quest gate');checks+=1
   for tag in ('awakening',gate):
    original_declarations=[old[b:e].strip() for t,a,b,e in c.blocks(old) if t==tag]
    declarations=[s[b:e].strip() for t,a,b,e in c.blocks(s) if t==tag]
    assert declarations==original_declarations,(p['path'],tag,'repeated/mode-local declaration changed');checks+=1
   mode_start=next((a for tag,a,_,_ in c.blocks(s) if tag in ('dungeon','pvp')),len(s))
   for tag in ('required level range','growtype maximum level'):
    if tag not in original_fields and tag in f:
     assert f[tag][0]<mode_start,(p['path'],tag,'added learning field outside metadata');checks+=1
   oldtables=c.tables(old);newtables=c.tables(s)
   assert len(oldtables)==len(newtables);checks+=1
   for (_,_,_,oldv),(_,_,_,newv) in zip(oldtables,newtables):
    if not oldv or oldv[0]<=0:assert newv==oldv;continue
    assert newv[0]>0 and (len(newv)-1)%int(newv[0])==0,(p['path'],'native table shape');checks+=1
    if len(oldv)>1+oldv[0]:assert (len(newv)-1)//int(newv[0])==p['new_maximum'];checks+=1
   # Preserve the base damage, static control/asset data and all ordinary attacks.
   assert [v[3] for v in c.tables(old,'damage')]==[v[3] for v in c.tables(s,'damage')];checks+=1
   assert [v[3] for v in c.tables(old,'static data')]==[v[3] for v in c.tables(s,'static data')];checks+=1
 with zipfile.ZipFile(c.WORK/'before-sources.zip') as before:
  for job in data['jobs']:
   assert any(p['job']==job['job'] for p in rows);checks+=1
   text=c.read(c.SCRIPT/job['path'])
   original=before.read(job['path']).decode('utf-8-sig').replace('\r\n','\n')
   oldblocks=c.blocks(original);newblocks=c.blocks(text)
   assert [v[0] for v in oldblocks]==[v[0] for v in newblocks],(job['path'],'CHR field order changed');checks+=1
   for (tag,_,oldbegin,oldend),(_,_,begin,end) in zip(oldblocks,newblocks):
    body=text[begin:end]
    if tag in ('skill','awakening skill','pvp awakening skill'):
     values=c.NUM.findall(body)
     assert len(values)%(3 if tag=='skill' else 2)==0
     assert body.strip() or body=='\n',(job['path'],'empty grant must have no text cell')
     managed={p['id']:p for p in rows if p['job']==job['job']}
     assert [int(v) for v in values]==c.native_grant_cells(original[oldbegin:oldend],tag,managed),(job['path'],tag,'native grant lost');checks+=1
    else:
     # TAB-only lines are real empty string cells in native notation.
     # Sound and weapon-wav fields must retain their original value count.
     assert body==original[oldbegin:oldend],(job['path'],tag,'unrelated CHR field changed')
    checks+=1
 points=c.ints(c.meta(c.read(c.SCRIPT/'etc/sptable.etc')),'sp table')
 assert points==[v for level in range(1,201) for v in (level,c.POINTS_PER_LEVEL)];checks+=1
 assert c.ints(c.meta(c.read(c.SCRIPT/'etc/talentskillpolicy.etc')),'version')==[c.POLICY_VERSION];checks+=1
 assert c.ints(c.meta(c.read(c.SCRIPT/'etc/talentskillpolicy.etc')),'skill points per level')==[c.POINTS_PER_LEVEL];checks+=1
 result=dict(checks=checks,jobs=len(data['jobs']),managed=len(rows),unique_skl=len({p['path'] for p in rows}),
  kinds=dict(collections.Counter(p['kind'] for p in rows)),by_job={j['stem']:sum(p['job']==j['job'] for p in rows) for j in data['jobs']},
  intervals=dict(collections.Counter(p['new_interval'] for p in rows)))
 (c.WORK/'content-verification.json').write_text(json.dumps(result,ensure_ascii=False,indent=2),encoding='utf8');print(json.dumps(result,ensure_ascii=False))

if __name__=='__main__':main()
