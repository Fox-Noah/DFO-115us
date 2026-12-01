"""Author the shared loot policy, native preview lists and normal/story tiers."""
from pathlib import Path
from collections import Counter
import argparse,json,re,sys,zipfile
HERE=Path(__file__).resolve().parent; ROOT=HERE.parents[3]; S=ROOT/'script'
sys.path.insert(0,str(ROOT/'Server/server/content/custom-options'))
from skill_catalog import registry,read,field
from generate_browse import rarity_blocks
from eligibility import ability_source_restricted, ARCHIVED_SKILL_TALISMANS
from companion_drops import add_companion_drops, companion_artifacts, companion_drop_rows
WORK=ROOT/'任务区/世界掉落与等级同步_20261022'

def apply_monster_rates(policy, design):
    for key in ('difficulty_rolls', 'monster_high_quality_bps',
                'equipment_chance', 'common_equipment_percent'):
        policy[key] = design[key]

def update_monster_rates(design, work, apply):
    relative = 'etc/localworldequipment.cos'
    path = S/relative
    before = path.read_bytes()
    prefix, body, suffix = before.split(b'`')
    policy = json.loads(body)
    apply_monster_rates(policy, design)
    payload = json.dumps(policy, ensure_ascii=False, separators=(',', ':')).encode('utf-8')
    after = b'`'.join((prefix, payload, suffix))
    if apply and after != before:
        work.mkdir(parents=True, exist_ok=True)
        header = ROOT/'补丁合集/world-loot/world_loot_data.h'
        old_header = header.read_bytes()
        with zipfile.ZipFile(work/'before-monster-rates.zip', 'x', zipfile.ZIP_DEFLATED) as snapshot:
            snapshot.writestr(relative, before)
            snapshot.writestr(header.relative_to(ROOT).as_posix(), old_header)
        if path.read_bytes() != before or header.read_bytes() != old_header:
            raise ValueError('World loot source changed during preparation')
        path.write_bytes(after)
        native_data(policy)
        (work/'paths.txt').write_text(relative+'\n', encoding='utf-8')
    print(json.dumps({key: policy[key] for key in ('difficulty_rolls', 'monster_high_quality_bps',
                                                'equipment_chance', 'common_equipment_percent')}))

def native_data(policy):
    lines=['#pragma once','#include <cstdint>','#include <algorithm>','#include <vector>','namespace world_loot_data {',
           'struct Gear { unsigned id; unsigned short level; unsigned char rarity,kind; unsigned themes; bool common,global; };',
           'struct Dungeon { unsigned id; unsigned short base,region; unsigned char continent,focus; unsigned theme,start,count; };',
           'struct Region { unsigned short id,kinds; unsigned char continent; unsigned theme; const wchar_t* name; };',
           'inline constexpr Gear GearPool[]{']
    lines += ['{%d,%d,%d,%d,%d,%s,%s},'%(r['id'],r['level'],r['rarity'],r['kind'],r['themes'],'true' if r['common'] else 'false','true' if r['global'] else 'false') for r in sorted(policy['equipment'],key=lambda r:r['id'])]
    lines+=['};','inline constexpr Dungeon Dungeons[]{']
    offset=0;loot=[]
    for r in policy['dungeons']:
        ids=sorted(r['items']);lines.append('{%d,%d,%d,%d,%d,%d,%d,%d},'%(r['id'],r['base'],r['region'],r['continent'],r['focus'],r['theme'],offset,len(ids)));loot+=ids;offset+=len(ids)
    lines+=['};','inline constexpr unsigned LootItems[]{']+[','.join(map(str,loot[n:n+20]))+',' for n in range(0,len(loot),20)]
    lines+=['};','inline constexpr Region Regions[]{']
    lines+=['{%d,%d,%d,%d,L%s},'%(r['id'],sum(1<<k for k in r['kinds']),r['continent'],r['theme'],json.dumps(r['name'],ensure_ascii=False)) for r in policy['regions']]
    lines+=['};','inline constexpr unsigned short Continents[]{'+','.join(str(sum(1<<k for k in ks)) for ks in policy['continents'])+'};',
           'inline constexpr unsigned short Quality[100][9]{']
    lines+=['{'+','.join(map(str,row))+'},' for row in policy['weights']]
    lines+=['};','inline constexpr unsigned Allowed[]{'+','.join(str(sum(1<<r for r in rs)) for rs in policy['difficulty_rarities'])+'};',
            'inline constexpr unsigned Bonus[]{'+','.join(map(str,policy['affinity_bonus']))+'};','}']
    lines[-1:] = [
        'inline constexpr unsigned MonsterHighQualityBPS[]{'+','.join(map(str,policy.get('monster_high_quality_bps',[0]*9)))+'};',
        'inline constexpr unsigned DifficultyRolls[]{'+','.join(map(str,policy['difficulty_rolls']))+'};',
        '}']
    header=ROOT/'补丁合集/world-loot/world_loot_data.h';header.parent.mkdir(exist_ok=True)
    content='\n'.join(lines)+'\n'
    if not header.exists() or header.read_text('utf8')!=content:header.write_text(content,encoding='utf8')
def rarity_weights(d,level):
    # Start at the old Lv.20 odds and join the advanced curve at Lv.20.
    shift = d['rarity_curve_shift']
    start = d['rarity_curve_start']
    if level < shift:
        level = start + (level - 1) * (2 * shift - start) // (shift - 1)
    else:
        level += shift
    level=min(level,d['level_cap']);out=[0]*9
    initial=d['initial_weights'];final=d['final_weights'];order=d['rarity_order']
    # Blueprints use exact integer basis points; unlocked high tiers grow from
    # a small first step and reach the authored cap without renormalizing it.
    for r,a,b in zip(order,initial,final):
        if str(r) in d['unlock_levels']:
            start=d['unlock_levels'][str(r)]
            out[r]=round(b*max(0,level-start+1)/(d['level_cap']-start+1))
        elif r!=2:out[r]=round(a+(b-a)*(level-1)/(d['level_cap']-1))
    out[2]=10000-sum(out)
    return out


def update_weights(design, work, apply):
    cos_path = 'etc/localworldequipment.cos'
    header_path = '补丁合集/world-loot/world_loot_data.h'
    cos = (S / cos_path).read_bytes()
    header = (ROOT / header_path).read_bytes()
    old_policy = json.loads(cos.split(b'`')[1].decode('utf-8'))
    rows = [rarity_weights(design, level) for level in range(1, 101)]
    old_rows = old_policy['weights']
    assert len(rows) == len(old_rows) == old_policy['level_cap'] == design['level_cap']
    packed = lambda value: json.dumps(value, separators=(',', ':')).encode('ascii')
    old_weights, new_weights = (b'"weights":' + packed(value) for value in (old_rows, rows))
    if cos.count(old_weights) != 1:
        raise ValueError('The current world loot policy has an unexpected weights declaration')
    newline = b'\r\n' if b'\r\n' in header else b'\n'

    def native_rows(weights):
        return newline.join(b'{' + b','.join(str(weight).encode('ascii') for weight in row) + b'},' for row in weights)

    marker = b'inline constexpr unsigned short Quality[100][9]{' + newline
    if header.count(marker + native_rows(old_rows)) != 1:
        raise ValueError('Client preview weights differ from the current world loot policy')
    work.mkdir(parents=True, exist_ok=True)
    if apply and rows != old_rows:
        with zipfile.ZipFile(work / 'before-rate-sources.zip', 'x', zipfile.ZIP_DEFLATED) as before:
            before.writestr(cos_path, cos)
            before.writestr(header_path, header)
        if (S / cos_path).read_bytes() != cos or (ROOT / header_path).read_bytes() != header:
            raise ValueError('The world loot policy or preview changed during generation')
        (S / cos_path).write_bytes(cos.replace(old_weights, new_weights, 1))
        (ROOT / header_path).write_bytes(header.replace(marker + native_rows(old_rows), marker + native_rows(rows), 1))
        (work / 'paths.txt').write_text(cos_path + '\n', encoding='utf-8')
    print(json.dumps({level: rows[level - 1] for level in (1, 20, 40, 60, 80, 100)}))
def scope(d):
    from worldmap_scope import current_pages
    indexed,pages=current_pages(S,registry,read,field)
    regions={};selected={};excluded=[];story=set()
    for page in pages:
        wp=page['path'];stem=Path(wp).stem
        if not page['nodes']:continue
        w=read(S/wp)
        if not page['name']:continue
        if any(x in stem for x in ('raid','fiendwar','towers','training','event','2018','2019','2020','2021','2022','2023','2024','2025','2026','chn_','odyssey','elvenmere','tournament','apocalypse','attunement','siroco','ozma','guild','epicroad')):continue
        if stem in ('shonan','taulevel','golden_road','curseofbloodyfruit','antonawakening','theoculus','chantri_revelation','siroco_challenge','night_skyscraper','stadium','stadium_quest','legend_universe','operation_hope','beast_metrocenter'):continue
        name=d['region_names'].get(stem,page['name']);continent='阿拉德';theme='arcane';kinds=['weapon','coat','amulet']
        for pattern,c,t,k in d['region_rules']:
            if re.search(pattern,stem,re.I):continent,theme,kinds=c,t,k;break
        continent=next((c for pattern,c in d['continent_rules'] if re.search(pattern,stem,re.I)),'阿拉德')
        rid=len(regions)+1;regions[stem]=dict(id=rid,name=name,continent=continent,theme=theme,kinds=kinds)
        for node in page['nodes']:
            ident=node['id'];selected.setdefault(ident,stem)
            if node['condition'] not in ('-1','[is clear quest]','slot'):story.add(ident)
    (WORK/'worldmap-current-audit.json').write_text(json.dumps(pages,ensure_ascii=False,indent=2),encoding='utf8')
    rows=[]
    special={'tutorial dungeon','arad odyssey','raid dungeon','training dungeon','tower dungeon','invisible dungeon in select dungeon module','disable drop item'}
    for ident,region in sorted(selected.items()):
        path=indexed[ident];source=read(S/path);tags=set(re.findall(r'(?m)^\[([^\]]+)\]',source))
        dtype=field(source,'dungeon type')
        if tags&special or any(x in path for x in ('aradodyssey','/raid/','/tutorial/')) or (ident not in story and dtype not in ('','dungeon')):
            excluded.append(dict(id=ident,path=path,tags=sorted(tags&special)));continue
        r=regions[region];theme=r['theme'];focus=r['kinds'][0];name=field(source,'name')
        for pattern,t,k in d['dungeon_focus_rules']:
            if re.search(pattern,name+' '+path,re.I):theme,focus=t,k;break
        basis=int(field(source,'basis level') or field(source,'minimum required level') or 1)
        rows.append(dict(id=ident,path=path,name=name,base=basis,region=r['id'],continent=r['continent'],theme=theme,focus=focus,story=ident in story,worldmap=next(p['id'] for p in pages if Path(p['path']).stem==region)))
    used={x['region'] for x in rows};remap={old:n+1 for n,old in enumerate(sorted(used))}
    regions={k:dict(v,id=remap[v['id']]) for k,v in regions.items() if v['id'] in used}
    for x in rows:x['region']=remap[x['region']]
    return regions,rows,excluded
def main():
    global WORK
    a=argparse.ArgumentParser();a.add_argument('--apply',action='store_true');a.add_argument('--work',type=Path,default=WORK)
    rates = a.add_mutually_exclusive_group()
    rates.add_argument('--rates-only', action='store_true')
    rates.add_argument('--monster-rates-only', action='store_true')
    args=a.parse_args();WORK=args.work
    d=json.loads((HERE/'design.json').read_text('utf8'))
    if args.monster_rates_only:
        update_monster_rates(d, WORK, args.apply)
        return
    if args.rates_only:
        update_weights(d, WORK, args.apply)
        return
    drops=companion_drop_rows(companion_artifacts())
    hidden_ids={ident for ident, _, _ in drops}
    items=[row for row in json.loads((WORK/'equipment.json').read_text('utf8')) if row['id'] not in hidden_ids]
    themes=list(d['themes']);kinds=['weapon','coat','pants','shoulder','waist','shoes','amulet','wrist','ring','support','magic stone','earring']
    regions,dungeons,excluded=scope(d)
    gear=[]
    equipment_index=dict(registry(S/'list/equipment.lst','equ'))
    for row in items:
        # An older equipment.json must not revive source-restricted gear.
        path=row.get('path','')
        if path and ability_source_restricted(read(S/path),equipment_index,S,ident=row['id']):continue
        mask=sum(1<<i for i,t in enumerate(themes) if re.search(d['themes'][t],row['name']))
        gear.append(dict(id=row['id'],rarity=row['rarity'],level=row['level'],kind=kinds.index(row['kind'][1:-1]),themes=mask,set=row['set']))
    allowed={row['id'] for row in gear}
    items=[row for row in items if row['id'] in allowed]
    continents=list(d['continents'])
    policy=dict(version=1,level_cap=d['level_cap'],weights=[rarity_weights(d,l) for l in range(1,101)],equipment_chance=d['equipment_chance'],common_equipment_percent=d['common_equipment_percent'],common_weights=d['common_weights'],difficulty_rarities=d['difficulty_rarities'],difficulty_rolls=d['difficulty_rolls'],affinity_bonus=list(d['affinity_bonus'].values()),continents=[[kinds.index(k) for k in d['continents'][c]] for c in continents],regions=[dict(id=v['id'],name=v['name'],continent=continents.index(v['continent']),theme=1<<themes.index(v['theme']),kinds=[kinds.index(k) for k in v['kinds']]) for v in regions.values()],dungeons=[dict(id=x['id'],base=x['base'],region=x['region'],continent=continents.index(x['continent']),theme=1<<themes.index(x['theme']),focus=kinds.index(x['focus'])) for x in dungeons],equipment=gear)
    from curate import allocate
    policy['archived_equipment_ids'] = sorted(ARCHIVED_SKILL_TALISMANS)
    allocate(policy,items,dict(dungeons=dungeons),WORK)
    apply_monster_rates(policy, d)
    native_data(policy)
    add_companion_drops(policy, drops)
    (WORK/'policy.json').write_text(json.dumps(policy,ensure_ascii=False,separators=(',',':')),encoding='utf8')
    (WORK/'scope.json').write_text(json.dumps(dict(regions=regions,dungeons=dungeons,excluded=excluded),ensure_ascii=False,indent=2),encoding='utf8')
    (WORK/'policy-summary.json').write_text(json.dumps(dict(equipment=len(gear),rarities=dict(Counter(x['rarity'] for x in gear)),dungeons=len(dungeons),story=sum(x['story'] for x in dungeons),regions=len(regions),excluded=len(excluded),levels={l:rarity_weights(d,l) for l in (1,14,15,59,60,79,80,100)}),ensure_ascii=False,indent=2),encoding='utf8')
    payload=json.dumps(policy,ensure_ascii=False,separators=(',',':'))
    assert '`' not in payload
    changes={'etc/localworldequipment.cos':('#PVF_File\n[explain]\n\t`'+payload+'`\n').encode('utf-8-sig')}
    for x in dungeons:
        source=read(S/x['path']).replace('\r\n','\n')
        if '[difficulty level]' in source:source=re.sub(r'(?m)(^\[difficulty level\][ \t]*\n)[ \t]*[01](?:[ \t]+[01]){4}',r'\g<1>\t1\t1\t1\t1\t1',source)
        else:source+='\n[difficulty level]\n\t1\t1\t1\t1\t1\n'
        source=re.sub(r'(?m)^\[designate dungeon difficulty\][ \t]*\n[ \t]*\d+\s*\n','',source)
        if '[story mode]' in source:
            def story(match):
                block=match[0]
                if '[difficulty size]' in block:
                    block=re.sub(r'(?m)(^\[difficulty size\][ \t]*\n)[ \t]*\d+',r'\g<1>\t5',block)
                else:block=block.replace('[story mode]','[story mode]\n[difficulty size]\n\t5',1)
                def expand(m):
                    nums=re.findall(r'-?\d+',m[2])
                    if not nums or len(nums)%2 or len(nums)>10:
                        raise ValueError('invalid story difficulty row: '+x['path']+' '+m[0])
                    nums=nums+nums[-2:]*((10-len(nums))//2)
                    return m[1]+'\t'+'\t'.join(nums)+'\n'
                block=re.sub(r'(?m)(^\[(?:increase exp rate|ALL|NORMAL|CHAMPION|NAMED|BOSS)\][ \t]*\n)([ \t]*-?\d+(?:[ \t]+-?\d+)*[ \t]*\n)',expand,block)
                return block
            source=re.sub(r'(?m)^\[story mode\].*?^\[/story mode\]',story,source,flags=re.S)
        blocks=rarity_blocks(policy)
        if '[difficulty dropitem group list]' in source:source=re.sub(r'(?m)^\[difficulty dropitem group list\].*?^\[/difficulty dropitem group list\]',lambda m:blocks,source,flags=re.S)
        else:source+='\n'+blocks+'\n'
        changes[x['path'].replace('\\','/')]=source.encode('utf-8-sig')
    changed={p:b for p,b in changes.items() if not (S/p).exists() or (S/p).read_bytes()!=b}
    if args.apply:
        added_manifest=WORK/'added-paths.txt'
        added=set(added_manifest.read_text('utf8').splitlines()) if added_manifest.exists() else set()
        with zipfile.ZipFile(WORK/'before-sources.zip','a',zipfile.ZIP_DEFLATED) as z:
            saved=set(z.namelist())
            for path,raw in changed.items():
                if not (S/path).exists():added.add(path)
                elif path not in saved and path not in added:z.writestr(path,(S/path).read_bytes())
                (S/path).parent.mkdir(parents=True,exist_ok=True);(S/path).write_bytes(raw)
        added_manifest.write_text('\n'.join(sorted(added))+'\n',encoding='utf8')
        manifest=WORK/'paths.txt';previous=set(manifest.read_text('utf8').splitlines()) if manifest.exists() else set()
        manifest.write_text('\n'.join(sorted(previous|set(changed)))+'\n',encoding='utf8')
    (WORK/'content-plan.json').write_text(json.dumps(dict(apply=args.apply,changed=len(changed),paths=list(changed)),ensure_ascii=False,indent=2),encoding='utf8')
    print('policy',len(gear),'gear',len(dungeons),'dungeons',len(regions),'regions',flush=True)
    import subprocess
    command=[sys.executable,str(HERE/'generate_browse.py'),'--work',str(WORK)]
    if args.apply:command.append('--apply')
    subprocess.run(command,check=True)
if __name__=='__main__':main()
