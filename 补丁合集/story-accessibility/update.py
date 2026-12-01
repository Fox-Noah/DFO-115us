"""Current epic-quest DGN limits and Lotus's dedicated grab attack."""
from pathlib import Path
import argparse,collections,json,re,sys,zipfile

ROOT=Path(__file__).resolve().parents[2]
sys.path.insert(0,str(ROOT/'Server/server/content/custom-options'))
from skill_catalog import SCRIPT,registry,read,field
WORK=ROOT/'任务区/普通装备追加定制词条探查/MP机制词缀与主线难度调整_20261021'


def plan():
    dungeons=dict(registry(SCRIPT/'list/dungeon.lst','dgn'))
    selected={};epic=0
    for quest,path in registry(SCRIPT/'list/quest.lst','qst'):
        source=read(SCRIPT/path)
        if field(source,'grade')!='[epic]':continue
        epic+=1
        match=re.search(r'(?m)^\[dungeon info\]\s*\n\s*(\d+)\s+(-?\d+)',source)
        if not match:continue
        ident=int(match[1]);target=str(Path(dungeons[ident])).replace('\\','/').lower()
        selected.setdefault(target,dict(id=ident,quests=[]))['quests'].append(quest)
    changes={};limits=collections.Counter()
    for path in selected:
        source=read(SCRIPT/path);before=field(source,'coin limit');limits[before]+=1
        assert before in ('1','3'),(path,before)
        after,count=re.subn(r'(?m)(^\[coin limit\][ \t]*\n[ \t]*)[13](?=[ \t\n]|$)',r'\g<1>3',source)
        assert count==1,path
        changes[path]=after.encode('utf-8-sig')
    attack='passiveobject/actionobject/lotus/attackinfo/grab.atk'
    source=read(SCRIPT/attack)
    if '[damage bonus]' not in source:
        source=source.replace('[attack enemy]\n','[damage bonus]\n\t-40\n[attack enemy]\n',1)
    else:assert field(source,'damage bonus')=='-40'
    changes[attack]=source.encode('utf-8-sig')
    release='passiveobject/actionobject/lotus/action/grab_success.act'
    source=read(SCRIPT/release)
    source,count=re.subn(r'(\[RESTORE\]\s+HP\s+)-(?:15|9)(\s+%)',r'\g<1>-9\2',source)
    assert count==1
    changes[release]=source.encode('utf-8-sig')
    return changes,dict(epic_quests=epic,story_dungeons=len(selected),before_limits=dict(limits),
                        selected=selected,lotus=dict(template=107004987,object=109007023,
                        weapon_damage_percent=60,release_hp_percent_before=15,release_hp_percent_after=9))


def run(apply,work):
    work.mkdir(parents=True,exist_ok=True)
    changes,report=plan()
    changed={p:b for p,b in changes.items() if (SCRIPT/p).read_bytes()!=b}
    if apply:
        backup=work/'difficulty-before.zip'
        if changed and not backup.exists():
            with zipfile.ZipFile(backup,'w',zipfile.ZIP_DEFLATED) as archive:
                for path in changed:archive.writestr(path,(SCRIPT/path).read_bytes())
        for path,source in changed.items():(SCRIPT/path).write_bytes(source)
        manifest=work/'paths.txt';previous=set(manifest.read_text('utf8').splitlines()) if manifest.exists() else set()
        manifest.write_text('\n'.join(sorted(previous|set(changed)))+'\n',encoding='utf8')
    report.update(apply=apply,changed=len(changed))
    (work/'difficulty-plan.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(json.dumps({k:v for k,v in report.items() if k!='selected'},ensure_ascii=False))


if __name__=='__main__':
    parser=argparse.ArgumentParser();parser.add_argument('--apply',action='store_true')
    parser.add_argument('--work',type=Path,default=WORK);args=parser.parse_args()
    run(args.apply,args.work)
