"""Verify the current SP/mastery revision without replaying old authoring."""
import argparse
import collections
import json
from pathlib import Path

import content as c
import migrate as migration


def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('--output',type=Path)
    args=parser.parse_args()
    data=c.load_design();revision=data['learning_revision'];rows=data['skills']
    checks=0;buffs=0
    for p in rows:
        text=c.read(c.SCRIPT/p['path']);fields=c.meta(text)
        for tag,key in [('purchase cost','new_cost'),('growtype maximum level','new_caps'),
                        ('awakening maximum level','new_awakening')]:
            assert c.ints(fields,tag)==p[key],(p['path'],tag);checks+=1
        for tag,key in [('required level','new_required'),('required level range','new_interval'),
                        ('maximum level','new_maximum')]:
            assert c.ints(fields,tag)==[p[key]],(p['path'],tag);checks+=1
        assert c.clean_blank_records(text)==text,(p['path'],'empty S03');checks+=1
        assert len(p['damage_curve'])==p['new_maximum'],(p['path'],'curve range');checks+=1
        if p['required'][0]<=15 or p['kind']=='utility' or 'buff skill' in fields or p['name'] in c.SINGLE_COST_FUNCTIONS:
            assert p['new_cost']==[1],(p['path'],'single SP rule');checks+=1
        if 'buff skill' in fields:buffs+=1
        if (p['job'],p['id']) in c.FUNCTIONAL_KEYS:
            assert p['new_cap']==1 and p['new_maximum']==10
            assert all(v in (0,1) for v in p['new_caps']+p['new_awakening'])
            checks+=2
        # The dependency may point into a new one-rank function.
        pre=c.ints(fields,'pre required skill')
        for sid,level in zip(pre[::2],pre[1::2]):
            if (p['job'],sid) in c.FUNCTIONAL_KEYS:
                assert level<=1,(p['path'],'unreachable functional prerequisite');checks+=1
    expected=[v for level in range(1,201) for v in (level,2)]
    assert c.ints(c.meta(c.read(c.SCRIPT/'etc/sptable.etc')),'sp table')==expected;checks+=1
    version,growth,revisions=migration.current_policy()
    assert version==4 and growth==2;checks+=1
    assert sum(map(len,revisions.values()))==len(revision['revisions'])==217;checks+=1
    assert c.policy_script(rows)==c.read(c.SCRIPT/'etc/talentskillpolicy.etc').replace('\r\n','\n');checks+=1
    by_key={(p['job'],p['id']):p for p in rows}
    for record in revision['revisions']:
        r=revisions[record['job']][record['skill']]
        assert r['old_costs']==record['old_cost'] and r['cap']==record['new_cap'];checks+=1
        assert by_key[record['job'],record['skill']]['new_cost']==record['new_cost'];checks+=1
    result={'pass':True,'checks':checks,'jobs':len(data['jobs']),'managed_skills':len(rows),
            'unique_skl':len({p['path'] for p in rows}),'buffs_cost_one':buffs,
            'revision_records':217,'functional_single_masteries':len(c.FUNCTIONAL_KEYS),
            'level_points':2,'level100_budget':1+2*99,
            'kinds':dict(collections.Counter(p['kind'] for p in rows))}
    if args.output:
        args.output.write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
    print(json.dumps(result,ensure_ascii=False))


if __name__=='__main__':main()
