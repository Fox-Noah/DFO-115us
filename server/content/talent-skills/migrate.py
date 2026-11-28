"""Offline counterpart of character.CompactSkillState; server must be stopped."""
import argparse,copy,json,sqlite3
from pathlib import Path
import content as c

FIELDS=('skill_points','learned_skills','skill_slots','initial_skill_cells','talent_skill_version')

def profile(text):
 out={'initial':[],'advancement':{},'awakening':{}};adv=None;stage=0
 for tag,a,b,e in c.blocks(text):
  if tag.startswith('growtype ') and tag.split()[-1].isdigit():adv=int(tag.split()[-1])-1;stage=0
  if tag.startswith('awakening ') and tag.split()[-1].isdigit():stage=int(tag.split()[-1])
  if tag=='skill':
   values=[int(v) for v in c.NUM.findall(text[b:e])]
   if adv is None:out['initial']=values
   else:out['advancement'][adv]=values
  if tag=='awakening skill' and adv is not None:
   out['awakening'].setdefault(adv,{})[stage]=[int(v) for v in c.NUM.findall(text[b:e])]
 return out

def initial_floor(cells):
 return {cells[i]:cells[i+1] for i in range(0,len(cells),3) if cells[i+2]==1}

def native_floor(source,state,managed):
 floor=initial_floor(source['initial']);adv=state.get('advancement',0);level=state['level']
 values=source['advancement'].get(adv,[])
 for i in range(0,len(values),3):
  sid,rank,threshold=values[i:i+3];p=managed.get(sid)
  if level>=threshold and (threshold==1 or p is None or level>=p['new_required']):floor[sid]=max(floor.get(sid,0),rank)
 for stage,values in source['awakening'].get(adv,{}).items():
  if stage>state.get('awakening',0):continue
  for i in range(0,len(values),2):
   sid,rank=values[i:i+2];p=managed.get(sid)
   if p is None or level>=p['new_required']:floor[sid]=max(floor.get(sid,0),rank)
 return floor

def migrate_state(old,managed,source,version,per_level=1,revisions=None):
 previous=old.get('talent_skill_version',0)
 if previous>=version:return old,[0,0]
 revisions=revisions or {}
 state=copy.deepcopy(old);floor=native_floor(source,state,managed)
 if previous<2 or version>=4:state['initial_skill_cells']=source['initial']
 learned=state.get('learned_skills',[{},{}]);slots=state.get('skill_slots',[{},{}]);refunds=[0,0]
 if previous==1 and 2<=version<4:
  old_floor=initial_floor(old.get('initial_skill_cells',[]))
  for tree,rows in enumerate(learned):
   for key,rank in list((rows or {}).items()):
    sid=int(key);p=managed.get(sid)
    if p is None or floor.get(sid,0)<=old_floor.get(sid,0):continue
    for lv in range(old_floor.get(sid,0)+1,min(rank,floor[sid])+1):
     costs=revisions.get(sid,{}).get('old_costs',p['new_cost']);refunds[tree]+=costs[min(lv-1,len(costs)-1)]
    if rank<=floor[sid]:del rows[key]
  state['skill_points']=[points+refund for points,refund in zip(state['skill_points'],refunds)]
  state['learned_skills']=learned
 elif previous==0 or version>=4:
  state['learned_skills']=[{} if version>=4 else {k:v for k,v in (tree or {}).items() if int(k) not in managed} for tree in learned]
  state['skill_slots']=[{k:v for k,v in (tree or {}).items() if (version<4 and int(k) not in managed) or floor.get(int(k),0)>0} for tree in slots]
  state['skill_points']=[1+(state['level']-1)*per_level]*2
 if previous>=1 and 3<=version<4:
  for tree,rows in enumerate(learned):
   for key,rank in list((rows or {}).items()):
    sid=int(key);revision=revisions.get(sid)
    if revision is None:continue
    cap=revision['cap'];retained=min(rank,cap) if cap else rank
    costs=revision['old_costs'];new_costs=managed[sid]['new_cost']
    old_paid=sum(costs[min(lv-1,len(costs)-1)] for lv in range(floor.get(sid,0)+1,rank+1))
    new_paid=sum(new_costs[min(lv-1,len(new_costs)-1)] for lv in range(floor.get(sid,0)+1,retained+1))
    refund=max(0,old_paid-new_paid);refunds[tree]+=refund
    state['skill_points'][tree]+=refund
    if retained<=floor.get(sid,0):del rows[key]
    else:rows[key]=retained
   state['skill_points'][tree]+=(per_level-1)*(state['level']-1)
  state['learned_skills']=learned
 if max(state['skill_points'])>65535:raise ValueError('SP revision refund overflow')
 state['talent_skill_version']=version
 assert {k for k in old.keys()|state.keys() if old.get(k)!=state.get(k)}<=set(FIELDS)
 return state,refunds

def current_policy():
 fields=c.meta(c.read(c.SCRIPT/'etc/talentskillpolicy.etc'))
 version=c.ints(fields,'version')[0]
 growth=c.ints(fields,'skill points per level')
 per_level=growth[0] if growth else 1
 cells=c.ints(fields,'skill revisions');revisions={};i=0
 while i<len(cells):
  if len(cells)-i<4:raise ValueError('Incomplete skill revision')
  job,sid,cap,count=cells[i:i+4];i+=4
  if count<1 or len(cells)-i<count:raise ValueError('Invalid previous costs')
  revisions.setdefault(job,{})[sid]={'cap':cap,'old_costs':cells[i:i+count]};i+=count
 return version,per_level,revisions

def main():
 ap=argparse.ArgumentParser();ap.add_argument('--apply',action='store_true');ap.add_argument('--output-dir',type=Path);args=ap.parse_args()
 data=c.load_design();version,per_level,revisions=current_policy()
 managed={j['job']:{p['id']:p for p in data['skills'] if p['job']==j['job']} for j in data['jobs']}
 for job,rows in revisions.items():
  for sid in rows:
   p=managed[job][sid]
   p['new_cost']=c.ints(c.meta(c.read(c.SCRIPT/p['path'])),'purchase cost')
 sources={j['job']:profile(c.read(c.SCRIPT/j['path'])) for j in data['jobs']}
 output=args.output_dir or c.WORK/('migration-v'+str(version))
 db=c.ROOT/'Server/server/work/dfo-lan/runtime/storage/dfolan.sqlite3'
 conn=sqlite3.connect(str(db) if args.apply else 'file:'+db.as_posix()+'?mode=ro',uri=not args.apply)
 if args.apply:conn.execute('BEGIN IMMEDIATE')
 before=[];summary=[]
 for rid,job,raw in conn.execute('SELECT id,profession,state FROM characters WHERE deleted_at IS NULL'):
  old=json.loads(raw)
  if old.get('talent_skill_version',0)>=version:continue
  state,refunds=migrate_state(old,managed[job],sources[job],version,per_level,revisions.get(job))
  before.append(dict(id=rid,fields={k:old[k] for k in FIELDS if k in old},absent=[k for k in FIELDS if k not in old]))
  summary.append(dict(id=rid,job=job,level=state['level'],before_version=old.get('talent_skill_version',0),after_version=version,
    before_points=old.get('skill_points'),after_points=state['skill_points'],sp_refunds=refunds,
    earned_level_topup=(per_level-1)*(state['level']-1) if 3<=version<4 and old.get('talent_skill_version',0)>=1 else 0,
    allocation_reset=old.get('talent_skill_version',0)==0 or version>=4))
  if args.apply:
   encoded=json.dumps(state,ensure_ascii=False,separators=(',',':')).encode('utf8')
   cur=conn.execute('UPDATE characters SET state=? WHERE id=? AND state=?',(encoded,rid,raw));assert cur.rowcount==1
 if args.apply:
  output.mkdir(parents=True,exist_ok=True);out=output/'before-character-fields.json'
  if before:
   if out.exists():raise RuntimeError('Existing recovery fields must not be replaced')
   out.write_text(json.dumps(before,ensure_ascii=False,indent=2),encoding='utf8')
  conn.commit()
  (output/'character-migration.json').write_text(json.dumps(summary,ensure_ascii=False,indent=2),encoding='utf8')
 conn.close()
 print(json.dumps(dict(applied=args.apply,version=version,characters=len(summary),changes=summary),ensure_ascii=False))

if __name__=='__main__':main()
