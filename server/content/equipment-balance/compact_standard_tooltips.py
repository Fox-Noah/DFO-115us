"""Keep standard weapon prose concise in MAIN and current script data."""
from pathlib import Path
import argparse,json,re,zipfile
HERE=Path(__file__).resolve().parent;ROOT=HERE.parents[3];S=ROOT/'script'
DESCRIPTION=re.compile(r'(?m)^\[basic explain\]\s*\n\s*`([^`]*)`')

def description(text,source):
    lines=text.replace('\\n','\n').splitlines();kept=[]
    for line in lines:
        line=line.strip()
        if not line or line=='固有效果：':continue
        if '技能等级' in line and ('全部技能' in line or '所有技能' in line or '所有非觉醒技能' in line):continue
        if line.startswith('每分钟恢复') and (('生命值' in line and '[HP regen speed]' in source) or ('魔法值' in line and '[MP regen speed]' in source)):continue
        if line not in kept:kept.append(line)
    if not kept or kept[0]!='技能伤害 +10%%':raise ValueError('Unexpected standard weapon description')
    kept.insert(1,'所有非觉醒技能等级 +1 (特性技能除外)')
    return '\\n'.join(kept)

def main():
    ap=argparse.ArgumentParser(description=__doc__);ap.add_argument('--work',type=Path,required=True);ap.add_argument('--apply',action='store_true')
    args=ap.parse_args();args.work.mkdir(parents=True,exist_ok=True)
    mainpath=HERE/'epic-design-weapons.json';main=json.loads(mainpath.read_text('utf8'))
    roots=[r for r in main['roots'] if r.get('design_source')=='epic-design-standard-weapons.json']
    if len(roots)!=84:raise ValueError('Standard weapon author scope changed')
    writes=[];review=[]
    for row in roots:
        rel=row['root_path'];path=S/rel;raw=path.read_bytes();text=path.read_text('utf-8-sig')
        m=DESCRIPTION.search(text)
        if not m:raise ValueError('Missing description '+rel)
        final=description(m[1],text)
        old=m[0];new='[basic explain]\n\t`'+final+'`'
        updated=text[:m.start()]+new+text[m.end():]
        # The full native all-skill container stays byte-for-byte intact.
        before_container=re.search(r'(?s)\[all skill item container\].*?\[/all skill item container\]',text)
        after_container=re.search(r'(?s)\[all skill item container\].*?\[/all skill item container\]',updated)
        if not before_container or before_container[0]!=after_container[0]:raise ValueError('Skill container changed '+rel)
        patched=False
        for change in row['changes']:
            if change['op']=='replace' and change.get('after','').startswith('[basic explain]'):
                change['after']=new;patched=True
            elif change['op']=='append_block' and change.get('text','').startswith('[basic explain]'):
                change['text']=new;patched=True
        if not patched:row['changes'].append(dict(op='replace',before=old,after=new))
        row['final_description']=final.replace('\\n','\n')
        row['tooltip_presentation']='compact non-awakening summary; preserve native effect container; no duplicate intrinsic heading or scalar regen prose'
        if updated!=text:writes.append((path,rel,raw,updated))
        review.append(dict(id=row['root_id'],path=rel,before=m[1],after=final))
    if args.apply:
        with zipfile.ZipFile(args.work/'before.zip','a',zipfile.ZIP_DEFLATED) as z:
            saved=set(z.namelist())
            for path,rel,raw,updated in writes:
                if path.read_bytes()!=raw:raise ValueError('Source drift '+rel)
            for path,rel,raw,updated in writes:
                if rel not in saved:z.writestr(rel,raw)
                value=updated.replace('\n','\r\n' if b'\r\n' in raw else '\n').encode('utf8')
                if raw.startswith(b'\xef\xbb\xbf'):value=b'\xef\xbb\xbf'+value
                path.write_bytes(value)
            authorrel=mainpath.relative_to(ROOT).as_posix()
            if authorrel not in saved:z.writestr(authorrel,mainpath.read_bytes())
        mainpath.write_text(json.dumps(main,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    (args.work/'descriptions.json').write_text(json.dumps(review,ensure_ascii=False,indent=2),encoding='utf8')
    (args.work/'paths.txt').write_text(''.join(rel+'\n'for _,rel,_,_ in writes),encoding='utf8')
    print(json.dumps(dict(scope=len(roots),modified=len(writes),skill_effects_unchanged=True,applied=args.apply)))

if __name__=='__main__':main()
