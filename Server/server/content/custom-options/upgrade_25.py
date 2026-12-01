"""Finish the authored 25-level revision without reallocating existing families."""
from pathlib import Path
import argparse
import json
import math
import re
FAMILIES = ('gbf_lightning', 'gbf_lightning_none', 'gbf_lightning_fire', 'gbf_lightning_water', 'gbf_lightning_dark')
from skill_catalog import SCRIPT, registry

HERE = Path(__file__).parent
LEGACY_SUN_IDS = [56084,10444,10445,10446,10447,10448,10449,56085,10450,10451,10452,10453,10454,10455,56086]


def repair(design):
    if design.get('retired_saete'):
        return {}  # This one-time historical conversion must not restore retired effects.
    growth = design['growth']
    families = growth['families']
    if growth['maximum_level'] != 25:
        raise ValueError('this migration requires the installed 25-level design')
    # Removed IDs remain reserved for old instances. Never reuse a retired
    # identity as another family's new level, even if it is no longer drawn.
    used = {i for i,_ in registry(SCRIPT/'etc/newrandomoption/newrandomoption.lst','etc')}
    used.update(i for f in families.values() for i in f['ids'])
    used.update(map(int, growth.get('legacy_aliases', {})))
    free = iter(i for i in range(10000,65535) if i not in used and i not in LEGACY_SUN_IDS)
    remapped = {}
    for family, spec in families.items():
        for index, ident in enumerate(spec['ids']):
            if ident in LEGACY_SUN_IDS:
                if index < 15:
                    raise ValueError('retired sun identity overlaps an existing legacy family')
                replacement = next(free)
                remapped[ident] = replacement
                spec['ids'][index] = replacement
    growth['legacy_aliases'] = {str(old):new for old,new in zip(LEGACY_SUN_IDS,families['gbf_lightning_none']['ids'][:15])}
    growth['version'] = 3
    growth['thresholds'] = [0,10,26,48,76,111,156,211,276,356,466,616,816,1066,1386,1786,2286,2936,3736,4736,5936,7336,9136,11536,15536]
    growth['soul_experience'] = {'10100115':1,'10100116':5,'10099773':10,'10099774':50,'10099775':100,'10158124':200,'10361516':4000}
    for family in FAMILIES:
        spec = families[family]
        for level, row in enumerate(spec['levels'],1):
            p2 = math.floor(10 + 20*(level-1)/14 + .5)
            row['damage_p2'] = p2
            row['description'] = re.sub(r'攻击力[\d.]+%',f'攻击力{p2/2:g}%',row['description'])
    fixed = re.compile(r'(\[add absolute damage buff\]\s*-1\s*\w+\s*\+\s*)(\d+)')
    for element in ('none','fire','water','light','dark'):
        skill = families['gbf_fixed_skill_'+element]
        for kind in ('basic','skill_pure'):
            spec = families['gbf_fixed_'+kind+'_'+element]
            for a,b in zip(skill['levels'],spec['levels']):
                minimum = 2*int(fixed.search(a['body'])[2])
                current = int(fixed.search(b['body'])[2])
                amount = max(minimum,current)
                b['body'] = fixed.sub(lambda m:m[1]+str(amount),b['body'])
                b['description'] = re.sub(r'追加\d+点',f'追加{amount}点',b['description'])
    # Preserve the requested tenfold improvement on the currently worn L2
    # disaster, then scale damage with the authored 30..200 status levels.
    disaster = families['native_50104']
    for level,row in enumerate(disaster['levels'],1):
        status_level = math.floor(30+170*(level-1)/24+.5)
        budget = math.floor((10000*status_level/37)/10+.5)*10
        row['body'] = re.sub(r'(\[active status\]\s*(?:poison|bleeding|burn|lightning)\s*)\d+\s+\d+',
                            lambda m:m[1]+str(status_level)+'\t'+str(budget),row['body'])
    # Legacy author anchors must describe the same values as explicit levels.
    for definition in design['definitions']:
        spec = families[definition['family']]
        if 'levels' not in spec or definition['id'] not in spec['ids']:
            continue
        row = spec['levels'][spec['ids'].index(definition['id'])]
        definition['body'] = row['body']
        definition['description'] = row['description']
        definition.pop('description_source',None)
    growth['upgrade_revision'] = 3
    return remapped


def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('--apply',action='store_true')
    parser.add_argument('--work',type=Path,required=True)
    args=parser.parse_args()
    path=HERE/'design.json'
    before=path.read_bytes()
    design=json.loads(before.decode('utf-8-sig'))
    remapped=repair(design)
    args.work.mkdir(parents=True,exist_ok=True)
    if args.apply:
        if path.read_bytes()!=before:
            raise RuntimeError('design changed during authoring')
        path.write_text(json.dumps(design,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    report={'apply':args.apply,'families':len(design['growth']['families']),
            'reserved_sun_ids':len(LEGACY_SUN_IDS),'remapped_new_ids':remapped,
            'saete_levels':25,'disaster_l2_budget':10000,'disaster_l25_budget':54050}
    (args.work/'author-report.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(json.dumps(report,ensure_ascii=False))


if __name__=='__main__':
    main()
