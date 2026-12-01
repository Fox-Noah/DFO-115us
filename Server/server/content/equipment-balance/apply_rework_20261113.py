"""Apply the approved 21-root revision without replaying other equipment batches."""
from pathlib import Path
import argparse,json,zipfile
from speed_design import matching_changes

HERE=Path(__file__).resolve().parent

def generate_header(root,runtime):
    parts={int(i):v for i,v in runtime['hell_parts'].items()}
    members=set(runtime['hell_members']);boots=set(runtime['shadow_boots']);wrists=set(runtime['madness_wrist'])
    ids=sorted(set(parts)|members|boots|wrists)
    lines=['#pragma once','#include <array>','namespace equipment_rework_data {',
           'struct Equipment { unsigned id; unsigned char hellPart; bool hellMember,shadowBoots,madness; };',
           'inline constexpr std::array<Equipment,%d> EquipmentRows{{'%len(ids)]
    for i in ids:
        lines.append('{%d,%d,%s,%s,%s},'%(i,parts.get(i,0),str(i in members).lower(),str(i in boots).lower(),str(i in wrists).lower()))
    lines+=['}};','inline constexpr unsigned EnemyField=963101, GuardPulse=963110, SpeedPulse=963111;','}']
    path=root/'补丁合集/equipment-rework/data.h';path.parent.mkdir(parents=True,exist_ok=True)
    path.write_text('\n'.join(lines)+'\n',encoding='utf8')

def apply(root,work):
    design=json.loads((HERE/'rework-20261113.json').read_text('utf8'))
    planned=[]
    for target in design['targets']:
        rel=target['path'];path=root/'script'/rel
        raw=path.read_bytes() if path.exists() else None
        changes=target['changes']
        if 'create' in changes[0]:
            after=changes[0]['create'].encode('utf8')
            if raw is not None and raw!=after:raise ValueError('Existing private payload differs: '+rel)
        else:
            if raw is None:raise ValueError('Missing source: '+rel)
            text=raw.decode('utf-8-sig')
            for change in changes:
                # Append deltas keep their old anchor inside the new text.
                # Recognize the completed replacement before looking for it.
                value=change['after'].replace('\r\n','\n')
                if value and value in text.replace('\r\n','\n'):continue
                text=matching_changes(text,[change],rel)
            after=text.encode('utf8')
            if raw.startswith(b'\xef\xbb\xbf'):after=b'\xef\xbb\xbf'+after
        if raw!=after:planned.append((rel,path,raw,after))
    work.mkdir(parents=True,exist_ok=True)
    with zipfile.ZipFile(work/'equipment-before.zip','a',zipfile.ZIP_DEFLATED) as archive:
        known=set(archive.namelist())
        for rel,path,raw,after in planned:
            if raw is not None and rel not in known:archive.writestr(rel,raw)
            if (path.read_bytes() if path.exists() else None)!=raw:raise ValueError('Concurrent source change: '+rel)
            path.parent.mkdir(parents=True,exist_ok=True);path.write_bytes(after)
    generate_header(root,design['runtime'])
    paths=work/'paths.txt'
    existing=set(paths.read_text('utf8').splitlines()) if paths.exists() else set()
    existing.update(rel for rel,_,_,_ in planned)
    paths.write_text(''.join(p+'\n' for p in sorted(existing)),encoding='utf8')
    result=dict(ordinary_roots=len(design['ordinary_roots']),inherited_ids=len(design['ordinary_ids']),
                modified=sum(raw is not None for _,_,raw,_ in planned),added=sum(raw is None for _,_,raw,_ in planned),
                total_pack_paths=len(existing),runtime_header='补丁合集/equipment-rework/data.h')
    (work/'applied.json').write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(json.dumps(result,ensure_ascii=False))

if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--root',type=Path,default=HERE.parents[3]);p.add_argument('--work',type=Path,required=True)
    a=p.parse_args();apply(a.root.resolve(),a.work.resolve())
