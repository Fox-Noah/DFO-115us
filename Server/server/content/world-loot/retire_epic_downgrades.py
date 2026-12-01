"""Retire confirmed same-name artifact copies of classic epic sets from loot."""
from pathlib import Path
from collections import Counter
import argparse,json,zipfile
from purge_restricted_drops import (ROOT,HERE,COS,HEADER,BROWSE,LOCAL,PVF,
    read_cos,write_cos,native_data,prune_browse,refill_featured)

def main():
    ap=argparse.ArgumentParser();ap.add_argument('--work',type=Path,required=True)
    args=ap.parse_args();work=args.work;work.mkdir(parents=True,exist_ok=True)
    rows=json.loads((HERE/'epic-downgrades.json').read_text('utf8'))['equipment']
    banned={r['id'] for r in rows};prefix,policy,suffix=read_cos()
    before=len(policy['equipment']);removed=sum(i in banned for d in policy['dungeons'] for i in d['items'])
    paths=[COS,HEADER,BROWSE,LOCAL,PVF,HERE/'degraded-duplicates.json']
    with zipfile.ZipFile(work/'before-epic-loot.zip','w',zipfile.ZIP_DEFLATED) as z:
        for p in paths:z.write(p,str(p.relative_to(ROOT)))
    policy['equipment']=[r for r in policy['equipment'] if r['id'] not in banned]
    for d in policy['dungeons']:d['items']=[i for i in d['items'] if i not in banned]
    refilled=refill_featured(policy)
    for p,key in [(LOCAL,'excluded_equipment_ids'),(PVF,'excluded_loot_ids')]:
        data=json.loads(p.read_text('utf8'));data[key]+=sorted(banned-set(data[key]))
        p.write_text(json.dumps(data,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    p=HERE/'degraded-duplicates.json';data=json.loads(p.read_text('utf8'))
    known={r['id'] for r in data['equipment']}
    data['equipment']+= [r for r in rows if r['id']not in known]
    data['equipment'].sort(key=lambda r:r['id'])
    data['summary']['count']=len(data['equipment'])
    data['summary']['rarities']=dict(Counter(str(r['rarity']) for r in data['equipment']))
    data['summary']['featured_unique']=sum(bool(r['featured']) for r in data['equipment'])
    p.write_text(json.dumps(data,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    write_cos(prefix,policy,suffix);native_data(policy);prune_browse(policy)
    report=dict(confirmed=len(rows),removed_world=before-len(policy['equipment']),
                removed_featured_references=removed,refilled_dungeons=refilled,
                world_equipment=len(policy['equipment']),global_equipment=sum(r['global'] for r in policy['equipment']))
    (work/'epic-loot-result.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    (work/'loot-paths.txt').write_text('etc/localworldequipment.cos\n',encoding='utf8')
    print(json.dumps(report,ensure_ascii=False))

if __name__=='__main__':main()
