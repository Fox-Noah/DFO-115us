"""Preserve original hard caps and complete parameters for valid bonus ranks."""
from pathlib import Path
import argparse,json,zipfile
import content as c

def apply(work):
    work=Path(work);work.mkdir(parents=True,exist_ok=True)
    seen=set();changes={};records=[];design=c.load_design();fixed_identities=0
    for skill in design['skills']:
        if skill['maximum']==[1]:
            if skill['new_maximum']!=1:fixed_identities+=1
            skill['new_maximum']=1
            skill['samples']=skill['samples'][:1]
            skill['damage_curve']=skill['damage_curve'][:1]
    for skill in design['skills']:
        rel=skill['path']
        if rel in seen:continue
        seen.add(rel);path=c.SCRIPT/rel;raw=path.read_bytes()
        encoding='utf-8-sig'if raw.startswith(b'\xef\xbb\xbf')else'utf8'
        source=raw.decode(encoding).replace('\r\n','\n')
        maximum=c.ints(c.meta(source),'maximum level')[0]
        after=source;cap_changed=False
        if skill['maximum']==[1]:
            maximum=1
            cap_changed=c.ints(c.meta(source),'maximum level')!=[1]
            if cap_changed:after=c.replace_meta(after,{'maximum level':[1]})
            # Earlier data repair expanded single native rows. A truly fixed
            # skill uses its sole original row; retain any genuinely authored
            # multi-row table instead of rewriting unrelated data.
            edits=[]
            for ordinal,(_,start,stop,values)in enumerate(c.tables(after)):
                if ordinal>=len(skill['table_shapes'])or not values:continue
                width=int(values[0]);shape=skill['table_shapes'][ordinal]
                if shape!=[width,1]or len(values)<=1+width:continue
                tokens=c.NUM.findall(after[start:stop]);rows=[tokens[i:i+width]for i in range(1,len(tokens),width)]
                if all(row==rows[0]for row in rows):
                    edits.append((start,stop,'\n\t'+tokens[0]+'\t'+'\t'.join(rows[0])+'\n'))
            for start,stop,value in reversed(edits):after=after[:start]+value+after[stop:]
        after,tables=c.complete_level_rows(after,maximum)
        if after==source:continue
        ending='\r\n'if b'\r\n'in raw else'\n';encoded=after.replace('\n',ending).encode(encoding)
        changes[rel]=(raw,encoded)
        records.append(dict(path=rel,name=skill['name'],maximum=maximum,restored_hard_cap=cap_changed,tables=tables))
    baseline=work/'before-level-tables.zip'
    with zipfile.ZipFile(baseline,'a'if baseline.exists()else'w',zipfile.ZIP_DEFLATED)as z:
        known=set(z.namelist())
        for rel,(raw,_)in changes.items():
            if rel not in known:z.writestr(rel,raw)
    for rel,(raw,encoded)in changes.items():
        path=c.SCRIPT/rel
        if path.read_bytes()!=raw:raise ValueError('Source changed during rank expansion: '+rel)
        path.write_bytes(encoded)
    c.DESIGN.write_text(json.dumps(design,ensure_ascii=False,separators=(',',':'))+'\n',encoding='utf8')
    c.generate_header(design['skills'])
    manifest=work/'level-paths.txt';previous=set(manifest.read_text('utf8').splitlines())if manifest.exists()else set()
    manifest.write_text('\n'.join(sorted(previous|set(changes)))+'\n',encoding='utf8')
    report=dict(scanned=len(seen),modified=len(changes),restored_fixed_skill_identities=fixed_identities,
                restored_hard_caps=sum(r['restored_hard_cap']for r in records),
                expanded_tables=sum(len(r['tables'])for r in records),rows=records)
    (work/'level-table-result.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(json.dumps({k:v for k,v in report.items()if k!='rows'}))
    return report

if __name__=='__main__':
    ap=argparse.ArgumentParser();ap.add_argument('--work',type=Path,required=True)
    apply(ap.parse_args().work)
