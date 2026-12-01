"""Scan actual global-drop definitions and propose/apply guarded scalar edits."""
from pathlib import Path
import argparse,json,zipfile,collections
from nominal import proposal,collect,gain
from offense_integers import normalize as integer_offense

def main():
    p=argparse.ArgumentParser();p.add_argument('--root',type=Path,required=True);p.add_argument('--work',type=Path,required=True);p.add_argument('--apply',action='store_true');a=p.parse_args()
    rows=json.loads((a.work/'equipment.json').read_text('utf8'));policy=json.loads((a.work/'policy.json').read_text('utf8'))
    eligible={g['id'] for g in policy['equipment'] if g['global']};out=a.work/'布局与低等级数值纠偏'
    changes=[];unresolved=[];uncertain=collections.Counter();pending=[];total=outside=0
    for r in rows:
        if r['id'] not in eligible:continue
        path=a.root/'script'/r['path'];raw=path.read_bytes();text=raw.decode('utf-8-sig').replace('\r\n','\n')
        try:
            after,z=proposal(text,r['kind']=='[weapon]',r['rarity'])
            after,integer_fields=integer_offense(after,r['id'])
            z['integer_offense_fields']=len(integer_fields)
            z['after']=gain(collect(after,r['kind']=='[weapon]')[0])
        except Exception as error:raise RuntimeError(f"{r['id']} {r['path']}") from error
        total+=1
        uncertain.update(z['unknown'])
        if z['after']>z['target']+10.01:
            outside+=1;unresolved.append(dict(id=r['id'],path=r['path'],name=r['name'],**z))
        if after!=text:
            record={k:r[k] for k in ('id','path','name','kind','rarity')};record.update(z);changes.append(record)
            pending.append((r['path'],raw,(b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b'')+after.encode('utf8')))
        if total%5000==0:print('scanned',total,'changes',len(changes),flush=True)
    if a.apply:
        archive=out/'normalization-before.zip'
        if archive.exists():raise RuntimeError('Refusing to overwrite recovery inputs')
        with zipfile.ZipFile(archive,'x',zipfile.ZIP_DEFLATED) as z:
            for path,raw,after in pending:z.writestr(path,raw)
        for path,raw,after in pending:
            file=a.root/'script'/path
            if file.read_bytes()!=raw:raise RuntimeError('source changed: '+path)
            file.write_bytes(after)
    (out/'normalization-changes.json').write_text(json.dumps(changes,ensure_ascii=False,indent=2),'utf8')
    (out/'feature-review.json').write_text(json.dumps(unresolved,ensure_ascii=False,indent=2),'utf8')
    manifest={path for path,_,_ in pending}|set((out/'rollback-paths.txt').read_text('utf8').splitlines())
    (out/'paths.txt').write_text('\n'.join(sorted(manifest))+'\n','utf8')
    summary=dict(scanned=total,changed=len(changes),known_direct_outside=outside,unclosed=dict(uncertain),applied=a.apply)
    (out/'normalization-summary.json').write_text(json.dumps(summary,ensure_ascii=False,indent=2),'utf8');print(json.dumps(summary,ensure_ascii=False))
    print('samples',[r for r in changes if r['id'] in (100250013,100140009,100240009)])
if __name__=='__main__':main()
