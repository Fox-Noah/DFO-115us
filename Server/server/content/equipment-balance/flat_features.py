"""Correct clearly excessive flat primary buffs, preserving their mechanisms.

Only actual world candidates with a declared flat STR/INT buff >=250 qualify.
This is not a conversion of conditional damage/skill/APD effects to generic DPS.
"""
from pathlib import Path
from dataclasses import replace
import argparse,json,re,zipfile
from nominal import collect,gain,RATIOS
from pvf_text import units

def correct(text,weapon,rarity,ident):
    affixes,unknown=collect(text,weapon)
    if not any(not f.editable and f.axis in ('str','int') and f.value>=250 for f in affixes):return text,None
    # Only flat primary buff values and already-accounted root panels. Native
    # skill upgrades, probabilistic damage, timers and probabilities stay put.
    relevant=[replace(f,editable=True) for f in affixes if f.editable or f.axis in ('str','int') and f.cells]
    target=(50 if weapon else 25)*RATIOS[rarity];before=gain(relevant)
    if before<=target+10:return text,None
    lo,hi=0.,1.
    for _ in range(24):
        factor=(lo+hi)/2
        if gain(relevant,factor)>target:hi=factor
        else:lo=factor
    factor=lo;edits=[];transitions=[]
    def scaled(n,axis=None):
        if ident in (100070702,100120694) and axis in ('str','int') and n>=50 and n%50==0:
            return max(1,round(50*factor))*int(n/50)
        return max(1,round(n*factor))
    for f in relevant:
        if not f.cells:continue
        for a,b,n in f.cells:
            if n>0:
                value=scaled(n,f.axis)
                if value!=n:edits.append((a,b,str(value)))
        if not f.lla and f.axis in ('str','int') and not next((x.editable for x in affixes if x.cells==f.cells),True):
            transitions.append(dict(axis=f.axis,before=f.value,after=scaled(f.value,f.axis)))
    # Earlier descriptions already disagreed with these native buff values.
    # Bind only those explicitly inspected phrases to their actual producer.
    prose_alias={104040047:{250:315},106010306:{150:315},100120694:{30:50}}.get(ident,{})
    labels='|'.join({'str':'力量','int':'智力'}[axis] for axis in sorted({r['axis'] for r in transitions}))
    prose=[]
    for k,u,a,b in units(text):
        if k not in ('basic explain','detail explain'):continue
        def number(n):return str(scaled(prose_alias.get(int(n),int(n)),transitions[0]['axis']))
        def front(m):return number(m[1])+m[2]
        new=re.sub(r'(\d+)(点(?:的)?(?:'+labels+r')(?:和(?:力量|智力))?)',front,u)
        new=re.sub(r'((?:'+labels+r')\s*\+\s*)(\d+)',lambda m:m[1]+number(m[2]),new)
        # Max line inherits its axis from the same short description.
        if any(word in u for word in ('点力量','点智力')):
            new=re.sub(r'(最多增加)(\d+)(点)',lambda m:m[1]+number(m[2])+m[3],new)
        if new!=u:edits.append((a,b,new));prose.append(k)
    assert all(x[1]<=y[0] for x,y in zip(sorted(edits),sorted(edits)[1:]))
    for a,b,s in sorted(edits,reverse=True):text=text[:a]+s+text[b:]
    after=gain([replace(f,editable=True) for f in collect(text,weapon)[0] if f.editable or f.axis in ('str','int') and f.cells])
    return text,dict(before=before,after=after,target=target,factor=factor,buffs=transitions,prose=prose,unclosed=unknown)

def main():
    p=argparse.ArgumentParser();p.add_argument('--root',type=Path,required=True);p.add_argument('--work',type=Path,required=True);p.add_argument('--apply',action='store_true');a=p.parse_args()
    rows=json.loads((a.work/'equipment.json').read_text('utf8'));policy=json.loads((a.work/'policy.json').read_text('utf8'));eligible={g['id'] for g in policy['equipment'] if g['global']};out=a.work/'布局与低等级数值纠偏';pending=[];report=[]
    for r in rows:
        if r['id'] not in eligible:continue
        path=a.root/'script'/r['path'];raw=path.read_bytes();text=raw.decode('utf-8-sig').replace('\r\n','\n')
        # Fast gate before parsing; all selected payloads still use registered
        # units and exact spans. Text strings alone never authorize an edit.
        if not re.search(r'\[(?:unique )?stat(?: by condition)?\][\s\S]{0,90}?(?:physical attack|magical attack)[`\s]+[`]?\+[`]?[\s]+[2-9]\d{2,}',text):continue
        after,z=correct(text,r['kind']=='[weapon]',r['rarity'],r['id'])
        if z and after!=text:
            assert z['after']<=z['target']+.5,(r['id'],z)
            pending.append((r['path'],raw,(b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b'')+after.encode('utf8')))
            report.append(dict(id=r['id'],path=r['path'],name=r['name'],**z))
    if a.apply:
        with zipfile.ZipFile(out/'features-before.zip','x',zipfile.ZIP_DEFLATED) as z:
            for path,raw,_ in pending:z.writestr(path,raw)
        for path,raw,after in pending:
            file=a.root/'script'/path;assert file.read_bytes()==raw;file.write_bytes(after)
        manifest=set((out/'paths.txt').read_text('utf8').splitlines())|{path for path,_,_ in pending}
        (out/'paths.txt').write_text('\n'.join(sorted(manifest))+'\n','utf8')
    (out/'feature-changes.json').write_text(json.dumps(report,ensure_ascii=False,indent=2),'utf8')
    print('feature changes',len(report),'applied',a.apply);print([(r['id'],r['name'],r['buffs']) for r in report])
if __name__=='__main__':main()
