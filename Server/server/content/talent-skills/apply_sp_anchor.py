"""Apply configured SP costs without replaying the talent damage conversion."""
from pathlib import Path
from collections import Counter
import argparse,json,zipfile
import content as c
import sp_anchor

def catalog(design,config):
    tokens={j['job']:c.label(c.meta(c.read(c.SCRIPT/j['path'])),'job').strip('[]')
            for j in design['jobs']}
    rows=[]
    for skill in design['skills']:
        source=c.read(c.SCRIPT/skill['path']);fields=c.meta(source)
        buff='buff skill' in fields and 'normal attack skill' not in fields
        price=sp_anchor.cost_for(skill,buff=buff,config=config)
        level=skill['required'][0]
        stage={50:1,85:2,100:3}.get(level,0) if skill['kind']=='awakening' else 0
        rows.append(dict(job=skill['job'],id=skill['id'],token=tokens[skill['job']],
                         path=skill['path'],name=skill['name'],sp=price,
                         type='passive' if skill['type']=='[passive]' else 'active',
                         buff=buff,awakening_stage=stage,original_level=level,
                         kind=skill['kind']))
    return rows

def generate_header(rows,config):
    out=['#pragma once','#include <cstdint>','namespace sp_anchor_data {',
         'struct Skill { unsigned key; unsigned char sp,type,stage; };',
         'inline constexpr Skill Skills[]{']
    out += ['{%d,%d,%d,%d},'%((r['job']<<16)|r['id'],r['sp'],2 if r['type']=='passive' else 1,r['awakening_stage'])
            for r in sorted(rows,key=lambda r:(r['job'],r['id']))]
    out += ['};','struct Tier { int lo,hi; unsigned mask; };','inline constexpr Tier Tiers[]{']
    out += ['{%d,%d,%d},'%(t['original_level_min'],t['original_level_max'],1<<t['sp']) for t in config['cost_tiers']]
    out += ['};','struct Selector { int lo,hi; unsigned costs,types,stages; bool regular; };','inline constexpr Selector Overrides[]{']
    for s in config['legacy_selector_overrides']:
        types=sum({'active':1,'passive':2}[t]for t in s.get('types',['active','passive']))
        out.append('{%d,%d,%d,%d,%d,%s},'%(*s['original_range'],sum(1<<v for v in s['sp']),types,
                   sum(1<<v for v in s.get('awakening_stages',[])),'true' if s.get('regular',True)else'false'))
    out += ['};','inline constexpr int AwakeningLevels[]{'+','.join(map(str,config['awakening_levels']))+'};','}']
    out.pop()
    for key in ('single','range','set','all'):
        out.append('inline constexpr const wchar_t* Label_'+key+'=L'+json.dumps(config['labels'][key],ensure_ascii=False)+';')
    out.append('inline constexpr const wchar_t* AwakeningNames[]{'+','.join('L'+json.dumps(v,ensure_ascii=False)for v in config['labels']['awakening'])+'};')
    out.append('inline constexpr const wchar_t* OverrideLabels[]{'+','.join('L'+json.dumps(v['label'],ensure_ascii=False)for v in config['legacy_selector_overrides'])+'};')
    out.append('}')
    (c.ROOT/'补丁合集/tooltip90/sp_anchor_data.h').write_text('\n'.join(out)+'\n',encoding='utf8')

def main():
    ap=argparse.ArgumentParser();ap.add_argument('--work',type=Path,required=True)
    args=ap.parse_args();work=args.work;work.mkdir(parents=True,exist_ok=True)
    config=sp_anchor.load();design=c.load_design();rows=catalog(design,config)
    changes={};prices={}
    for row in rows:
        rel=row['path'];price=row['sp']
        if rel in prices and prices[rel]!=price:raise ValueError('Shared SKL has conflicting configured prices: '+rel)
        prices[rel]=price
    for rel,price in prices.items():
        path=c.SCRIPT/rel;raw=path.read_bytes();source=raw.decode('utf-8-sig').replace('\r\n','\n')
        after=c.replace_meta(source,{'purchase cost':[price]})
        ending='\r\n' if b'\r\n' in raw else '\n';encoding='utf-8-sig'if raw.startswith(b'\xef\xbb\xbf')else'utf8'
        encoded=after.replace('\n',ending).encode(encoding)
        if encoded!=raw:changes[rel]=(raw,encoded)
    for skill,row in zip(design['skills'],rows):skill['new_cost']=[row['sp']]
    design['sp_anchor_config']='sp-anchor.json'
    revision=design.setdefault('learning_revision',{});revision['version']=config['talent_policy_version']
    revision['cost_policy']='固定每级SP费用由sp-anchor.json生成；技能范围按同一费用锚定'
    rel='etc/talentskillpolicy.etc';raw=(c.SCRIPT/rel).read_bytes()
    source=raw.decode('utf-8-sig').replace('\r\n','\n')
    after=c.replace_meta(source,{'version':[config['talent_policy_version']]})
    ending='\r\n'if b'\r\n'in raw else'\n';encoding='utf-8-sig'if raw.startswith(b'\xef\xbb\xbf')else'utf8'
    encoded=after.replace('\n',ending).encode(encoding)
    if encoded!=raw:changes[rel]=(raw,encoded)
    baseline=work/'before-sp-costs.zip'
    with zipfile.ZipFile(baseline,'a' if baseline.exists()else'w',zipfile.ZIP_DEFLATED) as z:
        known=set(z.namelist())
        if 'talent-design.json'not in known:z.write(c.DESIGN,'talent-design.json')
        for rel,(raw,_)in changes.items():
            if rel not in known:z.writestr(rel,raw)
    for rel,(raw,encoded)in changes.items():
        path=c.SCRIPT/rel;assert path.read_bytes()==raw;path.write_bytes(encoded)
    c.DESIGN.write_text(json.dumps(design,ensure_ascii=False,separators=(',',':'))+'\n',encoding='utf8')
    (work/'sp-catalog.json').write_text(json.dumps(rows,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    manifest=work/'cost-paths.txt';prior=set(manifest.read_text('utf8').splitlines())if manifest.exists()else set()
    manifest.write_text('\n'.join(sorted(prior|set(changes)))+'\n',encoding='utf8')
    generate_header(rows,config)
    report=dict(skills=len(rows),unique_skill_files=len(prices),changed_files=len(changes),
                sp_counts=dict(Counter(r['sp']for r in rows)),policy_version=config['talent_policy_version'])
    (work/'cost-result.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(json.dumps(report,ensure_ascii=False))
    from sp_anchor_effects import apply as apply_effects
    apply_effects(work)
    from complete_level_tables import apply as complete_tables
    complete_tables(work)
    from bonus_level_effects import apply as bonus_effects
    bonus_effects(work)
    growth_paths = set()
    if c.load_design().get('compact_growth_revision'):
        from compact_growth import apply as apply_growth
        growth_work = work / 'compact-growth'
        apply_growth(growth_work)
        growth_paths.update((growth_work / 'paths.txt').read_text('utf8').splitlines())
    paths=set()
    for name in ('cost-paths.txt','effect-paths.txt','level-paths.txt','bonus-effect-paths.txt'):
        paths.update((work/name).read_text('utf8').splitlines())
    (work/'paths.txt').write_text('\n'.join(sorted(paths | growth_paths))+'\n',encoding='utf8')
    print(json.dumps(dict(pack_manifest=str(work/'paths.txt'),total_paths=len(paths | growth_paths))))

if __name__=='__main__':main()
