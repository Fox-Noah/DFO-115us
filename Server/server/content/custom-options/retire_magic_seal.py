"""Remove magic-seal eligibility from current equipment and Seria menus."""
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import argparse,json,re,zipfile
from skill_catalog import ROOT,SCRIPT,TASK,registry,field

WORK=TASK/'EQU封印标记彻底移除'
FLAG=re.compile(rb'(?m)^[ \t]*\[random option\][ \t]*\r?\n[ \t]*-?[0-9]+[ \t]*(?://[^\r\n]*)?(?:\r?\n|$)')
TAG=re.compile(rb'(?m)^[ \t]*\[random option\][ \t]*\r?$')
MENU=re.compile(rb'(?m)^[ \t]*\[(?:random option operate|kaleido box)\][ \t]*\r?\n[ \t]*[0-9]+[ \t]*\r?\n')


def inspect(path):
    p=SCRIPT/path
    if not p.exists():return path,None,None
    before=p.read_bytes()
    if b'[random option]' not in before:return path,before,before
    return path,before,FLAG.sub(b'',before)


def run(apply=False,work=WORK,paths=None):
    work.mkdir(parents=True,exist_ok=True)
    targets=list(dict.fromkeys(p for _,p in registry(SCRIPT/'list/equipment.lst','equ')))
    registered=len(targets)
    if paths is not None:
        requested=set(paths.read_text('utf-8-sig').splitlines())
        unknown=requested-set(targets)
        if unknown:raise ValueError(f'Unregistered equipment paths: {sorted(unknown)}')
        targets=[p for p in targets if p in requested]
    changed=[];missing=[];seria=[];unhandled=[];removed=0
    backup=work/'seal-eligibility-before.zip'
    archive=zipfile.ZipFile(backup,'a',zipfile.ZIP_DEFLATED) if apply else None
    saved=set(archive.namelist()) if archive else set()
    try:
        with ThreadPoolExecutor(max_workers=12) as pool:
            for start in range(0,len(targets),256):
                for path,before,after in pool.map(inspect,targets[start:start+256]):
                    if before is None:missing.append(path);continue
                    if b'[random option]' in after and TAG.search(after):
                        unhandled.append(path)
                        continue
                    if before==after:continue
                    removed+=len(FLAG.findall(before))
                    changed.append(path)
                    if apply:
                        if path not in saved:archive.writestr(path,before)
                        (SCRIPT/path).write_bytes(after)
                if start and start//256%100==0:print('scanned:',start+256,'/',len(targets),flush=True)
        for _,path in registry(SCRIPT/'list/npc.lst','npc'):
            p=SCRIPT/path
            if not p.exists():continue
            before=p.read_bytes();text=before.decode('utf-8-sig').replace('\r\n','\n')
            if not any(word in field(text,'name') for word in ('赛丽亚','赛利亚')):continue
            count=len(MENU.findall(before));seria.append({'path':path,'name':field(text,'name'),'buttons_removed':count})
            after=MENU.sub(b'',before)
            if before==after:continue
            changed.append(path)
            if apply:
                if path not in saved:archive.writestr(path,before)
                p.write_bytes(after)
    finally:
        if archive:archive.close()
    report={'registered_equipment':registered,'scanned_equipment':len(targets),'equipment_changed':sum(p.endswith('.equ') for p in changed),'fields_removed':removed,'unhandled':unhandled,'seria':seria,'missing':missing,'apply':apply}
    (work/'seal-retirement.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
    manifest=work/'paths.txt';previous=set(manifest.read_text('utf-8').splitlines()) if manifest.exists() else set()
    manifest.write_text('\n'.join(sorted(previous|set(changed)))+'\n',encoding='utf-8')
    print(json.dumps({k:v for k,v in report.items() if k!='missing'},ensure_ascii=False))
    print('missing:',len(missing),'changed:',len(changed),flush=True)
    if missing or unhandled:raise RuntimeError('Equipment scan has missing files or unhandled seal fields')


if __name__=='__main__':
    parser=argparse.ArgumentParser();parser.add_argument('--apply',action='store_true')
    parser.add_argument('--work',type=Path,default=WORK)
    parser.add_argument('--paths',type=Path)
    args=parser.parse_args();run(args.apply,args.work,args.paths)
