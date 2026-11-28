"""Read native SKL tooltip bindings; never infer a parameter from its number."""
from pathlib import Path
from collections import Counter
import re,json
ROOT=Path(__file__).resolve().parents[4]
SCRIPT=ROOT/'script'
TASK=ROOT/'任务区/普通装备追加定制词条探查'
def read(p):return p.read_text(encoding='utf-8-sig')
def field(s,tag):
 m=re.search(r'(?m)^\['+re.escape(tag)+r'\][ \t]*\n[ \t]*([^\n]+)',s)
 return m[1].strip().strip('`') if m else ''
def is_active_skill(s):
 # VP explanation groups can contain their own [type] before the skill's
 # active/passive declaration. Match the declaration, not the first type tag.
 return bool(re.search(r'(?m)^\[type\][ \t]*\n[ \t]*\[active\][ \t]*$',s))
def strings(p):return dict(s.split('>',1) for s in p.read_bytes().decode('utf-16-le').splitlines() if '>' in s and not s.lstrip().startswith('//'))
def registry(p,suffix):return [(int(i),v.lower()) for i,v in re.findall(r'(?m)^\s*(\d+)\s*\n\s*(\S+\.'+suffix+r')',read(p))]
def text_cell(token,table,table_id):
 token=token.strip()
 ref=re.fullmatch(r'(?:\{S08\})?<'+str(table_id)+r'::([^>]+)>',token)
 if ref:return table.get(ref[1],token)
 if len(token)>=2 and token[0]==token[-1]=='`':token=token[1:-1]
 return re.sub(r'\\([\\rnt`])',lambda m:{'\\':'\\','r':'\r','n':'\n','t':'\t','`':'`'}[m[1]],token)
def property_label(template, offset):
 # Multiple bounds on the same line share the property before the first
 # placeholder. A preceding bound is a value, never part of its label.
 prefix=template[:offset].replace('\\n','\n').replace('\\r','\r').splitlines()
 label=prefix[-1] if prefix else ''
 label=re.split(r'<(?:quorum|int|float|decimal|integer)[^>]*>',label,1)[0]
 return re.sub(r'\[[^\]]*\]','',label).strip(' :：')
def skill_catalog(*,write=True):
 text=strings(SCRIPT/'string/skill.uv.str');charactertext=strings(SCRIPT/'string/character.uv.str')
 jobs=[];rows=[];kinds=Counter();rejected=Counter()
 for jobid,path in registry(SCRIPT/'list/character.lst','chr'):
  source=read(SCRIPT/path);stem=Path(path).stem;job=field(source,'job');lst=SCRIPT/'skill'/(stem+'skill.lst')
  if not lst.exists():lst=SCRIPT/'skill'/(stem+'.lst')
  if not lst.exists():continue
  grow=re.search(r'\[growtype name\](.*?)\[growtype name translation\]',source,re.S)
  names=[text_cell(m[0],charactertext,0) for m in re.finditer(r'(?:\{S08\})?<0::[^>]+>|`(?:\\.|[^`\\])*`',grow[1])] if grow else []
  jobs.append(dict(id=jobid,stem=stem,job=job,names=names,path=path))
  for skillid,rel in registry(lst,'skl'):
   p=SCRIPT/'skill'/rel
   if not p.exists():continue
   s=read(p)
   name=text_cell(field(s,'name'),text,12)
   if not is_active_skill(s):continue
   req=field(s,'required level')
   if not req.isdigit() or not 1<=int(req)<=100:continue
   fit=re.search(r'\[skill fitness growtype\]([\s\d]+)\[/skill fitness growtype\]',s)
   if not fit:continue
   fit=list(map(int,fit[1].split()))
   if not fit:continue
   # PVP overrides, editor-only annotations and variation files are not used
   # to invent an index into the normal skill's static or level table.
   s=s.split('[pvp]',1)[0]
   static=re.search(r'\[static data\]([^\[]*)\[/static data\]',s,re.S)
   staticvals=[float(v) for v in static[1].split()] if static else []
   level=re.search(r'\[level info\]([^\[]*)\[/level info\]',s,re.S)
   levelvals=[float(v) for v in level[1].split()] if level else []
   width=int(levelvals[0]) if levelvals else 0
   properties={}
   for block in re.findall(r'\[tooltip data\](.*?)\[/tooltip data\]',s,re.S):
    m=re.search(r'\{S08\}<12::([^>]+)>|`(?:\\.|[^`\\])*`',block)
    if not m:continue
    template=text_cell(m[0],text,12)
    placeholders=list(re.finditer(r'<(?:quorum|int|float|decimal|integer)[^>]*>',template))
    args=re.findall(r'(?m)^\s*(static|level|damage)\s*\n\s*(\d+)\s+([-\d.]+)',block[m.end():])
    if len(placeholders)!=len(args):rejected['unmapped tooltip']+=1;continue
    for match,(selector,index,scale) in zip(placeholders,args):
     index=int(index);label=property_label(template,match.start())
     if selector=='damage':continue
     values=staticvals[index:index+1] if selector=='static' else levelvals[1+index::width] if width and index<width else []
     if not values or min(values)<=0:continue
     category=''
     if re.search('数量|个数|发射数|弹数|攻击次数|连击次数|生成数|发射.*数|射击.*数',label) and max(values)<=40:category='volley'
     elif re.search('范围|大小|直径|半径|距离',label) and not re.search('攻击力|增加率|减少|最大.*目标',label):category='area'
     elif re.search('持续时间|存在时间|维持时间',label) and not re.search('异常|敌人|抓取|僵直|控制',label):category='duration'
     elif re.search('蓄气.*时间|蓄力.*时间|准备.*时间|施放.*时间|发射.*间隔|攻击.*间隔',label):category='tempo'
     if not category:continue
     properties[(selector,index)]=dict(selector=selector,index=index,label=label,category=category,base_min=min(values),base_max=max(values),scale=float(scale),tooltip=m[1] or '<inline>')
   damaging=bool(re.search(r'(?m)^\[(attack list|damage info|attack damage type)\]',s))
   rows.append(dict(job=stem,job_token=job,job_id=jobid,skill=skillid,name=name,path='skill/'+rel,required=int(req),growtypes=fit,damaging=damaging,properties=list(properties.values())))
   kinds.update(p['category'] for p in properties.values())
 result=dict(jobs=jobs,skills=rows,categories=dict(kinds),rejected=dict(rejected))
 if write:
  TASK.mkdir(exist_ok=True)
  (TASK/'skill_catalog.json').write_text(json.dumps(result,ensure_ascii=False,indent=2),encoding='utf8')
 print('active skills',len(rows),'mechanical bindings',dict(kinds),'jobs',len(jobs),'excluded',dict(rejected),flush=True)
 return result
if __name__=='__main__':skill_catalog()
