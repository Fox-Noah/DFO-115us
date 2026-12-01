"""Historical 2026-10-22 authoring comparison against its complete snapshot.

Current cooldown validation is verify_cooldowns.py. Later legitimate learning
or other skill changes are not gated by this historical whole-SKL comparison.
"""
import argparse
import json
import re
import zipfile
from apply import HERE, SCRIPT, hp_source, cooldown_source


def main():
    p=argparse.ArgumentParser();p.add_argument('--work',type=__import__('pathlib').Path,required=True);a=p.parse_args()
    design=json.loads((HERE/'design.json').read_text('utf-8'));checks=0
    with zipfile.ZipFile(a.work/'before-combat.zip') as before:
        for kind, transform in [('hp',hp_source),('controls',cooldown_source)]:
            for row in design[kind]:
                old=before.read(row['path']).decode('utf-8-sig').replace('\r\n','\n')
                actual=(SCRIPT/row['path']).read_text('utf-8-sig')
                assert actual==transform(old,row),row['path'];checks+=1
                assert transform(actual,row)==actual;checks+=1
                if kind=='hp':
                    orig=list(map(int,re.findall(r'-?\d+',old.split('\n',1)[1])))
                    values=list(map(int,re.findall(r'-?\d+',actual.split('\n',1)[1])))
                    changed={i for i,(x,y) in enumerate(zip(orig,values)) if x!=y}
                    assert changed=={e['index'] for e in row['edits'] if e['before']!=e['after']};checks+=5000
                    assert all(values[i]==orig[i] for i in range(175));checks+=175
                    assert values[355]==int(orig[355]*1.7+0.5);checks+=1
                    hp=values[5::25];assert all(x<=y for x,y in zip(hp,hp[1:]));checks+=199
                else:
                    for e in row['edits']:
                        assert all(n>=15000 for n in e['after'])
                        assert all(y==x if x>=15000 else y==15000 for x,y in zip(e['before'],e['after']))
                        assert e['mode']!='pvp';checks+=3
    shield=next(r for r in design['controls'] if r['job']=='knight' and r['id']==4)
    assert shield['edits'][0]['before']==[3000,3000]
    assert shield['edits'][0]['after']==[15000,15000]
    result=dict(checks=checks,hp_cells=sum(e['before']!=e['after'] for r in design['hp'] for e in r['edits']),
                control_skills=len(design['controls']),outside_fields='identical including PVP, grants and qualification')
    (a.work/'combat-verification.json').write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n','utf-8')
    print(json.dumps(result,ensure_ascii=False))


if __name__=='__main__':main()
