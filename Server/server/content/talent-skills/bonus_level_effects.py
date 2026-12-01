"""Author selected positive duration channels for real equipment bonus ranks."""
from pathlib import Path
import importlib.util,json,math,zipfile
import content as c

CONFIG=Path(__file__).with_name('bonus-effects.json')
RULES=Path(__file__).parent.parent/'buff-burst/rules.json'
spec=importlib.util.spec_from_file_location('burst_tables',RULES.with_name('content.py'))
burst=importlib.util.module_from_spec(spec);spec.loader.exec_module(burst)

def apply(work):
    work=Path(work);work.mkdir(parents=True,exist_ok=True)
    cfg=json.loads(CONFIG.read_text('utf8'));rule_raw=RULES.read_bytes();rules=json.loads(rule_raw)
    indexed={r['path']:r for r in rules['files']}
    catalog={r['path']:r for r in c.load_design()['skills']}
    pending={};records=[]
    for entry in cfg['skills']:
        rel=entry['path'];skill=catalog[rel]
        if indexed.get(rel,{}).get('uptime',{}).get('fixed_duration'):continue
        if skill['new_maximum']<=1:continue
        path=c.SCRIPT/rel;raw=path.read_bytes();encoding='utf-8-sig'if raw.startswith(b'\xef\xbb\xbf')else'utf8'
        source=raw.decode(encoding).replace('\r\n','\n')
        key=('level info',entry['scope'],entry['ordinal'])
        start,stop,tokens=burst.tables(source)[key];values=[t[0]for t in tokens]
        width=int(values[0]);count=(len(values)-1)//width;column=str(entry['column'])
        matching=[op for op in indexed.get(rel,{}).get('tables',[])if
                  (op['tag'],op['scope'],op['ordinal'])==key and op['kind']=='level_columns'and column in op['columns']]
        base=float(matching[0]['columns'][column][0]if matching else values[1+int(column)])
        targets=[]
        for rank in range(count):
            value=base*(1+min(cfg['maximum_duration_bonus'],cfg['duration_bonus_per_level']*rank))
            rounded=math.floor(value+1e-8)if entry['integer_seconds']else round(value)
            targets.append(str(rounded))
        op=dict(tag=key[0],scope=key[1],ordinal=key[2],kind='level_columns',width=width,columns={column:targets})
        after=burst.apply_tables(source,[op])
        for old in matching:old['columns'][column]=targets
        ending='\r\n'if b'\r\n'in raw else'\n';encoded=after.replace('\n',ending).encode(encoding)
        if encoded!=raw:pending[rel]=(raw,encoded)
        records.append(dict(path=rel,name=skill['name'],column=int(column),base=base,values=targets))
    baseline=work/'before-bonus-effects.zip'
    with zipfile.ZipFile(baseline,'a'if baseline.exists()else'w',zipfile.ZIP_DEFLATED)as z:
        known=set(z.namelist())
        if 'buff-rules.json'not in known:z.writestr('buff-rules.json',rule_raw)
        for rel,(raw,_)in pending.items():
            if rel not in known:z.writestr(rel,raw)
    for rel,(raw,encoded)in pending.items():
        path=c.SCRIPT/rel
        if path.read_bytes()!=raw:raise ValueError('Duration source changed: '+rel)
        path.write_bytes(encoded)
    RULES.write_text(json.dumps(rules,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    manifest=work/'bonus-effect-paths.txt';prior=set(manifest.read_text('utf8').splitlines())if manifest.exists()else set()
    manifest.write_text('\n'.join(sorted(prior|set(pending)))+'\n',encoding='utf8')
    report=dict(modified=len(pending),channels=len(records),rows=records)
    (work/'bonus-effect-result.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(json.dumps({k:v for k,v in report.items()if k!='rows'}))
    return report

if __name__=='__main__':
    import argparse
    ap=argparse.ArgumentParser();ap.add_argument('--work',type=Path,required=True)
    apply(ap.parse_args().work)
