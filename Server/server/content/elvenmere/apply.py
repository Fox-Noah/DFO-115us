"""Author Elvenmere epic rewards from the current global AND regional pool."""
from pathlib import Path
import argparse, json, re, sys, zipfile

HERE=Path(__file__).resolve().parent
ROOT=HERE.parents[3]
SCRIPT=ROOT/'script'
sys.path.insert(0,str(HERE.parent/'custom-options'))
from skill_catalog import registry, field

def read(path):
    raw=path.read_bytes()
    encoding='utf-16-le' if b'\0' in raw[:80] else 'utf-8-sig'
    return raw,raw.decode(encoding).lstrip('\ufeff').rstrip('\0').replace('\r\n','\n'),encoding

def scalar(text,tag,value):
    pattern=r'(?m)^\['+re.escape(tag)+r'\][ \t]*\n[ \t]*[^\n]*'
    result,n=re.subn(pattern,lambda m:'['+tag+']\n\t'+value,text,count=1)
    return result if n else text.rstrip()+'\n['+tag+']\n\t'+value+'\n'

def block(text,tag):
    m=re.search(r'(?ms)^\['+re.escape(tag)+r'\][ \t]*\n.*?^\[/'+re.escape(tag)+r'\][ \t]*\n?',text)
    return m[0] if m else ''

def single(text,tag):
    m=re.search(r'(?m)^\['+re.escape(tag)+r'\][ \t]*\n[ \t]*[^\n]*\n?',text)
    return m[0] if m else ''

def main():
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--work',type=Path,required=True)
    ap.add_argument('--apply',action='store_true')
    args=ap.parse_args();args.work.mkdir(parents=True,exist_ok=True)
    cfg=json.loads((HERE/'design.json').read_text('utf8'))
    index=dict(registry(SCRIPT/'list/stackable.lst','stk'))
    eq=dict(registry(SCRIPT/'list/equipment.lst','equ'))
    _,payload,_=read(SCRIPT/cfg['epic_pool_source'])
    policy=json.loads(re.search(r'(?s)\[explain\]\s*`(.*?)`',payload)[1])
    epics=sorted({r['id'] for r in policy['equipment'] if r['rarity']==cfg['epic_rarity']})
    if not epics or any(i not in eq for i in epics):raise ValueError('Epic candidate absent from current equipment registry')
    regional=sorted(r['id'] for r in policy['equipment'] if r['rarity']==4 and not r['global'])
    triples='[int data]\n'+''.join('\t%d\t1\t1\n'%i for i in epics)+'[/int data]\n'
    edits={}
    def load(rel):
        if rel not in edits:
            raw,text,encoding=read(SCRIPT/rel)
            edits[rel]=dict(raw=raw,before=text,after=text,encoding=encoding)
        return edits[rel]['after']
    def save(rel,text):edits[rel]['after']=text
    for ident in cfg['pot_ids']:
        rel=index[ident];old=load(rel)
        # Preserve native ownership, icons, cost and purchase limits; retire
        # selection-only and old 105 growth-action fields when making a pot.
        text='#PVF_File\n[name]\n\t`'+cfg['pot_name']+'`\n[explain]\n\t`'+cfg['pot_description']+'`\n'
        for tag in ('grade','rarity'):
            text+=single(old,tag)
        text+=block(old,'usable job')
        for tag in ('attach type','minimum level','weight','price'):
            text+=single(old,tag)
        m=re.search(r'(?ms)^\[icon\]\n(.*?)(?=^\[)',old)
        if m:text+='[icon]\n'+m[1]
        text+=block(old,'icon marks')
        m=re.search(r'(?ms)^\[field image\]\n(.*?)(?=^\[)',old)
        if m:text+='[field image]\n'+m[1]
        text+='[use reform ui]\n\t[upgradable legacy]\n[stackable type]\n\t[upgradable legacy]\n\t1\n'
        text+=single(old,'move wav')+block(old,'need material')+block(old,'purchase limit')
        text+='[stack limit]\n\t1000\n[fix upgrade]\n\t0\n[broadcast type]\n\t0\n'+triples
        save(rel,text)
    rel='contents/2022/elvenmere/etc/elvenmere.cos';text=load(rel)
    season=block(text,'season reward')
    updated=re.sub(r'(?m)^(\s*\d+\s+)(\d+)(\s+\d+\s*)$',lambda m:m[1]+str(cfg['season_replacements'].get(m[2],int(m[2])))+m[3],season)
    save(rel,text.replace(season,updated,1))
    bundle_names={
        10333035:('辅助装备任务完成券&全史诗随机罐','开启后，可以获得1张辅助装备任务完成券和1个全史诗随机罐。'),
        10333036:('魔法石任务完成券&全史诗随机罐','开启后，可以获得1张魔法石任务完成券和1个全史诗随机罐。'),
        10333037:('晶之契约 (7天)&全史诗随机罐','开启后，可以获得晶之契约 (7天)和1个全史诗随机罐。'),
        10333038:('耳环任务完成券&全史诗随机罐','开启后，可以获得1张耳环任务完成券和1个全史诗随机罐。'),
        10333039:('全史诗随机罐礼盒 (2个)','开启后，可以获得2个全史诗随机罐。')}
    for key,oldids in cfg['bundle_epics'].items():
        ident=int(key);rel=index[ident];text=load(rel)
        for oldid in oldids:
            text=re.sub(r'(?m)^(\s*1\s+)'+str(oldid)+r'(\s+1000\s+1\s*)$',lambda m:m[1]+'10333031'+m[2],text)
        name,desc=bundle_names[ident]
        save(rel,scalar(scalar(text,'name','`'+name+'`'),'explain','`'+desc+'`'))
    for ident in cfg['refund_pots']:
        rel=index[ident];text=load(rel)
        text=scalar(text,'name','`返物袖珍罐 : '+cfg['pot_name']+'`')
        text=re.sub(r'\[[^\]\n]*史诗[^\]\n]*\]',lambda m:'['+cfg['pot_name']+']',text)
        save(rel,text)
    edits={p:r for p,r in edits.items() if r['before']!=r['after']}
    report=dict(epics=len(epics),regional=len(regional),pots=cfg['pot_ids'],changed=len(edits),applied=args.apply)
    (args.work/'epic-pool.json').write_text(json.dumps(dict(ids=epics,regional=regional),ensure_ascii=False,indent=2),encoding='utf8')
    (args.work/'paths.txt').write_text(''.join(p+'\n' for p in sorted(edits)),encoding='utf8')
    (args.work/'report.json').write_text(json.dumps(report,ensure_ascii=False,indent=2),encoding='utf8')
    if args.apply:
        with zipfile.ZipFile(args.work/'before.zip','a',zipfile.ZIP_DEFLATED) as z:
            saved=set(z.namelist())
            for rel,row in edits.items():
                if (SCRIPT/rel).read_bytes()!=row['raw']:raise ValueError('Source changed: '+rel)
            for rel,row in edits.items():
                if rel not in saved:z.writestr(rel,row['raw'])
                value=row['after']
                if row['encoding']=='utf-16-le':
                    # COS files carry a native terminating UTF-16 NUL.
                    data=(value+'\0').encode('utf-16-le')
                else:
                    newline='\r\n' if b'\r\n' in row['raw'] else '\n'
                    data=value.replace('\n',newline).encode('utf8')
                    if row['raw'].startswith(b'\xef\xbb\xbf'):data=b'\xef\xbb\xbf'+data
                (SCRIPT/rel).write_bytes(data)
    print(json.dumps(report,ensure_ascii=False))

if __name__=='__main__':main()
