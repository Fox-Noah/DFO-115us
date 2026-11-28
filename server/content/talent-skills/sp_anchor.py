"""One configured SP price and selector identity, independent of learn level."""
from pathlib import Path
import json

HERE=Path(__file__).resolve().parent
CONFIG=HERE/'sp-anchor.json'

def load(path=CONFIG):
    cfg=json.loads(Path(path).read_text('utf8'))
    if cfg['schema']!=1 or cfg['legacy_range_mapping']!='intersect_cost_tiers':
        raise ValueError('Unsupported SP anchor schema or range mapping')
    if not isinstance(cfg['talent_policy_version'],int)or not 5<=cfg['talent_policy_version']<=255:
        raise ValueError('SP anchor policy version must be an integer from 5 to 255')
    prices=[t['sp'] for t in cfg['cost_tiers']]+list(cfg['skill_overrides'].values())
    prices += [cfg['exceptions'][k]for k in ('awakening_active_sp','buff_sp','functional_sp')]
    prices += [v for row in cfg['legacy_selector_overrides']for v in row['sp']]
    if any(not isinstance(v,int)or not 1<=v<=15 for v in prices):
        raise ValueError('Configured SP prices must be integers from 1 to 15')
    return cfg

def cost_for(row, *, kind=None, buff=False, config=None):
    cfg=config if config is not None else load()
    key=f"{row['job']}:{row['id']}"
    if key in cfg['skill_overrides']:
        return int(cfg['skill_overrides'][key])
    kind=kind if kind is not None else row['kind']
    ex=cfg['exceptions']
    if kind=='awakening':return ex['awakening_active_sp']
    if buff:return ex['buff_sp']
    if kind in ex['functional_kinds'] or row['name'] in ex['functional_names']:
        return ex['functional_sp']
    level=row['required'][0]
    return next(t['sp'] for t in cfg['cost_tiers']
                if t['original_level_min']<=level<=t['original_level_max'])

def legacy_selector(lo,hi,config=None):
    cfg=config if config is not None else load()
    lo=lo if lo>0 else 1
    hi=hi if hi>0 else 115
    for row in cfg['legacy_selector_overrides']:
        if row['original_range']==[lo,hi]:return dict(row)
    costs=sorted({t['sp'] for t in cfg['cost_tiers']
                  if max(lo,t['original_level_min'])<=min(hi,t['original_level_max'])})
    if not costs:raise ValueError(f'Unmapped original skill range {lo}..{hi}')
    if len(costs)==1:label=cfg['labels']['single'].format(sp=costs[0])
    elif costs==list(range(costs[0],costs[-1]+1)):
        label=cfg['labels']['range'].format(lo=costs[0],hi=costs[-1])
    else:label=cfg['labels']['set'].format(sp='／'.join(map(str,costs)))
    stages=[i+1 for i,level in enumerate(cfg['awakening_levels']) if lo<=level<=hi]
    if lo<=1 and hi>=100:label=cfg['labels']['all']
    elif stages:label+='及'+'、'.join(cfg['labels']['awakening'][i-1] for i in stages)+'技能'
    return dict(original_range=[lo,hi],sp=costs,regular=True,awakening_stages=stages,label=label)

def matches(row,selector):
    if 'types' in selector and row['type'] not in selector['types']:return False
    if row['awakening_stage']:
        return row['awakening_stage'] in selector.get('awakening_stages',[])
    return selector.get('regular',True) and row['sp'] in selector['sp']
