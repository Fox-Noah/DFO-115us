"""Read registered combat gear and ordinary/story dungeon sources."""
from pathlib import Path
from concurrent.futures import ThreadPoolExecutor
from collections import Counter
import re,json,sys,argparse
ROOT=Path(__file__).resolve().parents[4]; SCRIPT=ROOT/'script'
sys.path.insert(0,str(ROOT/'Server/server/content/custom-options'))
from skill_catalog import registry,read,field
from eligibility import ability_source_restricted
WORK=ROOT/'任务区/世界掉落与等级同步_20261022'
KINDS={'[weapon]','[coat]','[pants]','[shoulder]','[waist]','[shoes]','[amulet]','[wrist]','[ring]','[support]','[magic stone]','[earring]'}
EQUIPMENT_INDEX=dict(registry(SCRIPT/'list/equipment.lst','equ'))
def inspect(pair):
    ident,path=pair
    if not path.startswith('equipment/character/') or '/avatar/' in path:return None
    source=read(SCRIPT/path)
    kind=field(source,'equipment type')
    if kind not in KINDS:return None
    rarity=field(source,'rarity')
    if not rarity.isdigit() or int(rarity) not in (0,1,2,3,4,6,7,8):return None
    name=field(source,'name')
    tags=set(re.findall(r'(?m)^\[([^\]]+)\]',source))
    ban=tags&{'usable period','Rental Service','only pass character','disable random drop','skin only weapon','revisionPvpGrade'}
    if ban:return {'rejected':ident,'reason':sorted(ban),'rarity':int(rarity)}
    impossible=ability_source_restricted(source,EQUIPMENT_INDEX,SCRIPT,ident=ident)
    if impossible:return {'rejected':ident,'reason':[impossible],'rarity':int(rarity)}
    if any(x in name for x in ('[决斗场]','[活动]','[成长型]','[期限]','[租赁]','[灵魂]','(租赁)','(先行体验)')):
        return {'rejected':ident,'reason':['name-purpose'],'rarity':int(rarity)}
    dur=field(source,'durability')
    if kind in ('[weapon]','[coat]','[pants]','[shoulder]','[waist]','[shoes]') and not dur.isdigit():return None
    if dur and (not dur.isdigit() or int(dur)>65535):
        return {'rejected':ident,'reason':['unrepresentable-durability'],'rarity':int(rarity)}
    plain=re.sub(r'(?ms)^\[level linear ability\].*?^\[/level linear ability\]','',source)
    for tag in ('rarity','equipment type','durability'):
        if len(re.findall(r'(?m)^\['+tag+r'\][ \t]*$',plain))>1:
            return {'rejected':ident,'reason':['duplicate-'+tag],'rarity':int(rarity)}
    # Percentile level scaling is already defined on the equipment itself.
    level=int(field(source,'minimum level') or 1)
    if '[level linear ability]' in source:level=1
    return dict(id=ident,path=path,name=name,rarity=int(rarity),kind=kind,level=level,set=int(field(source,'part set index') or 0),durability=int(dur or 0))
def main():
    global WORK
    parser=argparse.ArgumentParser();parser.add_argument('--work',type=Path,default=WORK)
    WORK=parser.parse_args().work;WORK.mkdir(parents=True,exist_ok=True)
    pairs=[(i,p) for i,p in registry(SCRIPT/'list/equipment.lst','equ') if p.startswith('equipment/character/') and '/avatar/' not in p]
    rejected=[];items=[]
    with ThreadPoolExecutor(max_workers=12) as pool:
        for start in range(0,len(pairs),1000):
            for row in pool.map(inspect,pairs[start:start+1000]):
                if row is None:continue
                (rejected if 'rejected' in row else items).append(row)
            if start%20000==0:print('scanned',start,'/',len(pairs),flush=True)
    deny=set()
    for path,key in [('local-drop-policy.json','excluded_equipment_ids'),('pvf-drop-policy.json','excluded_loot_ids')]:
        deny.update(json.loads((ROOT/'Server/server/work/dfo-lan/configs'/path).read_text('utf8'))[key])
    dictionary=read(SCRIPT/'etc/itemdictionary/(r)itemdictionary.etc')
    counts=Counter(int(m[1]) for m in re.finditer(r'(?m)^\s*(\d+)(?:\t-?\d+){8,}\s*$',dictionary))
    duplicate={k for k,v in counts.items() if v>1}
    selected=[r for r in items if r['id'] not in deny and r['id'] not in duplicate]
    (WORK/'equipment.json').write_text(json.dumps(selected,ensure_ascii=False),encoding='utf8')
    report=dict(scanned=len(pairs),eligible=len(selected),rarities=dict(Counter(r['rarity'] for r in selected)),purpose_excluded=len(rejected),policy_excluded=sum(r['id'] in deny for r in items),double_dictionary_excluded=sum(r['id'] in duplicate for r in items),kinds=dict(Counter(r['kind'] for r in selected)))
    (WORK/'census.json').write_text(json.dumps(report,ensure_ascii=False,indent=2),encoding='utf8');print(json.dumps(report,ensure_ascii=False),flush=True)
if __name__=='__main__':main()
