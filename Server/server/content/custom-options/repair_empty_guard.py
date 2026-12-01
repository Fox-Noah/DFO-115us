"""Apply only the current empty-slot guard family and its native counter."""
from pathlib import Path
import argparse
import json
import zipfile

from author import tag
from defensive_affixes import empty_guard_body, client_rules
from gbf import Author
from skill_catalog import ROOT, SCRIPT

HERE=Path(__file__).resolve().parent


def apply(work):
    work.mkdir(parents=True,exist_ok=True)
    path=HERE/'design.json'; before=path.read_bytes(); design=json.loads(before)
    author=Author(design)
    counter=author.apd('defensive_empty_slots','empty skill slot count',
                       extra=tag('create limit count',1))
    design.pop('defensive_empty_slots',None)
    body=empty_guard_body(counter)
    spec=design['growth']['families']['native_50325']
    for row in spec['levels']:row['body']=body
    for row in design['definitions']:
        if row['family']=='native_50325':row['body']=body
    writes={}
    for ident in spec['ids']:
        target=SCRIPT/f'etc/newrandomoption/local/option_{ident}.etc'
        old=target.read_bytes()
        prefix,parameter=old.split(b'[parameter]',1)
        _,prose=parameter.split(b'[basic explain]',1)
        new=prefix+b'[parameter]\n'+body.encode('utf8')+b'[basic explain]'+prose
        if old!=new:writes[target]=(old,new)
    entry=design['appendages']['defensive_empty_slots']
    target=SCRIPT/entry['path']; new=entry['source'].encode('utf-8-sig')
    writes[target]=(target.read_bytes(),new)
    writes[path]=(before,(json.dumps(design,ensure_ascii=False,indent=2)+'\n').encode('utf8'))
    target=ROOT/'补丁合集/tooltip90/defensive_affix_data.h'
    writes[target]=(target.read_bytes(),client_rules(design).encode('utf8'))
    with zipfile.ZipFile(work/'before-content.zip','x',zipfile.ZIP_DEFLATED) as archive:
        for target,(old,new) in writes.items():archive.writestr(target.relative_to(ROOT).as_posix(),old)
    for target,(old,new) in writes.items():
        if target.read_bytes()!=old:raise RuntimeError(f'Source changed before write: {target}')
    for target,(old,new) in writes.items():target.write_bytes(new)
    paths=sorted(p.relative_to(SCRIPT).as_posix() for p in writes if p.is_relative_to(SCRIPT))
    (work/'paths.txt').write_text('\n'.join(paths)+'\n',encoding='utf8')
    print(json.dumps(dict(family='native_50325',levels=len(spec['ids']),counter=counter,
        script_entries=len(paths),prose_preserved=True),ensure_ascii=False))


if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--work',type=Path,required=True)
    apply(p.parse_args().work)
