"""Edit recurring tooltip boilerplate without touching equipment effects."""
from pathlib import Path
import argparse,json,re,subprocess,zipfile

ROOT=Path(__file__).resolve().parents[4]
SCRIPT=ROOT/'script'
FIELDS=re.compile(r'(?m)^\[([^\]\r\n]*explain)\][ \t]*\r?\n[ \t]*`([^`]*)`')

def edit(body):
    # These are the ordinary equipment lifecycle rule, repeated after effects.
    body=re.sub(r'未装备时选项取消[。.]?|解除装备后效果消失|装备解除后效果消失|未装备时取消选项[。.]?|未配备时取消所有选项[。.]?|未装备时(?:所有选项均被取消|取消所有选项)[。.]?|选项取消时，未配备[。.]?|当物品未装备时，此选项被取消[。.]?','',body)
    body=body.replace('当物品未装备时取消。','')
    body=body.replace('装备后， 增加10%%的物理暴击率和魔法暴击率。','物理暴击率和魔法暴击率提高10%%。')
    # Equipment lifecycle and shared implementation notes are not player effects.
    body=re.sub(r'该效果与(?:格拉西亚家族遗物|血色残阳|海神谜咒)[^;；。()（）`]*共享',
                '',body)
    body=re.sub(r'该属性与海神谜咒[^;；。()（）`]*共享','',body)
    body=re.sub(r'防御力减少效果与千蛛碎影[^;；。()（）`]*共享','',body)
    body=re.sub(r'此防御降低效果在该物品[^;；。()（）`]*之间共享','',body)
    body=body.replace('同套装部件共享此效果','').replace('套装减防效果不可叠加','')
    # A single-layer buff is adequately described by its benefit and duration.
    # Keep meaningful limits (>1); omit stack implementation commentary.
    body=re.sub(r'(?:力量|智力|体力|精神)?(?:最大堆栈|最多叠加|最多重叠|最大重叠)\s*[:：]?\s*1(?!\d|\.\d)\s*(?:次)?[。.]?', '',body)
    body=re.sub(r'(?<=[(（;；，,。])\s*(?:效果)?(?:不可叠加|不能叠加|不叠加|无法叠加|不重叠|不能重叠|共享)\s*[。.．]?(?=\s*[)）;；，,])','',body)
    body=re.sub(r'(?:(?<=\\n)|^)(?:不可叠加|不能叠加|不叠加)[。.．]?(?=\\n|$)','',body)
    body=re.sub(r'该伤害增加属性取最高值[，,]\s*不叠加[。.]?','',body)
    body=re.sub(r'(?:(?:暴击)?伤害加成效果取最高值|无视防御力效果取最高值|增加(?:暴击)?伤害类属性仅适用于最高数值|附加伤害效果取最高值)[，,]\s*且无法叠加(?:[；;]\s*暴击(?:/附加)?伤害除外)?[。.]?','',body)
    body=body.replace('附加伤害无法叠加','')
    body=re.sub(r'(?:\\n)?[ \t]*\*[ \t]*多(?:个|重)[^\\]*(?=\\n|$)','',body)
    body=body.replace('多重伤害奖励不叠加。仅适用价值最高的奖金。[Not适用于严重损坏]','')
    body=re.sub(r'副本内有2个以上的角色装备时效果不重叠[；;]?','',body)
    body=re.sub(r'不与\[\d+\]套装加成效果叠加','',body)
    body=re.sub(r'(?<=[(（;；，,。])\s*奋起不叠加\s*(?=[)）;；，,])','',body)
    # Remove only punctuation left by the exact boilerplate edits above.
    body=re.sub(r'([(（])\s*[,，;；。.]+\s*',r'\1',body)
    body=re.sub(r'[,，;；]+\s*([)）])',r'\1',body)
    body=re.sub(r'[;；]\s*[;；]','；',body)
    body=re.sub(r'[。；;]\s*。','。',body)
    body=re.sub(r'[;；](?=\\n|$)','。',body)
    body=re.sub(r'[(（][ 。.;；]*[)）]','',body)
    body=re.sub(r'[(（][ 。.;；]*(?=\\n|$)','',body)
    body=re.sub(r'[(（]\s*冷却时间\s*[:：]?\s*(\d+(?:\.\d+)?)秒[。.]*(?:\\n)*$',r'(冷却时间\1秒)',body)
    body=re.sub(r'(?<=[(（;；])\s*(?:力量|智力|体力|精神)\s*(?=[)）;；])','',body)
    body=re.sub(r'[,，;；]+\s*([)）])',r'\1',body)
    body=re.sub(r'[ \t]+(?=\\n|$)','',body)
    body=re.sub(r'(?:\\n){3,}',r'\\n\\n',body)
    return body

def main():
    ap=argparse.ArgumentParser();ap.add_argument('--work',type=Path,required=True)
    ap.add_argument('--exclude-name',action='append',default=[])
    ap.add_argument('--paths',type=Path)
    args=ap.parse_args();work=args.work;work.mkdir(parents=True,exist_ok=True)
    query='未装备|未配备|解除装备后效果消失|装备解除后效果消失|共享|最大堆栈|最多叠加\\s*1次|最多重叠\\s*1次|不可叠加|不能叠加|不叠加|不会叠加|无法叠加|不重叠|不能重叠|不与.{0,30}套装加成效果叠加|装备后， 增加10%%的物理暴击率和魔法暴击率'
    found=subprocess.run(['rg','-l',query,str(SCRIPT/'equipment'),'-g','*.equ'],
                         capture_output=True,text=True,encoding='utf8',check=False)
    candidates=set(found.stdout.splitlines())
    if args.paths:
        candidates.update(str(SCRIPT/p.strip()) for p in args.paths.read_text(encoding='utf-8-sig').splitlines() if p.strip() and not p.lstrip().startswith('#'))
    pending=[];rows=[]
    for line in sorted(candidates):
        path=Path(line);raw=path.read_bytes();encoding='utf-8-sig' if raw.startswith(b'\xef\xbb\xbf') else 'utf8'
        text=raw.decode(encoding);changes=[]
        if any(name in text for name in args.exclude_name):continue
        def replace(m):
            before=m[2];after=edit(before)
            if after==before:return m[0]
            changes.append(dict(field=m[1],before=before,after=after))
            return m[0][:m.start(2)-m.start()]+after+'`'
        after=FIELDS.sub(replace,text)
        if after!=text:
            rel=str(path.relative_to(SCRIPT)).replace('\\','/')
            pending.append((path,raw,after.encode(encoding),rel));rows.append(dict(path=rel,changes=changes))
    with zipfile.ZipFile(work/'before-descriptions.zip','w',zipfile.ZIP_DEFLATED) as z:
        for _,raw,_,rel in pending:z.writestr(rel,raw)
    for path,raw,after,rel in pending:
        assert path.read_bytes()==raw;path.write_bytes(after)
    (work/'description-edits.json').write_text(json.dumps(rows,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    (work/'text-paths.txt').write_text(''.join(rel+'\n' for _,_,_,rel in pending),encoding='utf8')
    print(json.dumps(dict(files=len(pending),fields=sum(len(r['changes']) for r in rows),effects_changed=0)))

if __name__=='__main__':main()
