"""Render the configured buff-specific equipment, options and native headings.

python generate.py --apply writes script/ and emits an explicit PVF manifest.
No archive is read, exported or copied by this authoring step.
"""
import argparse
import json
import math
import re
import zipfile
from pathlib import Path
from content import HERE,ROOT,SCRIPT,WORK,read


def number(value):
    return f'{value:g}'


def amount(recipe, level):
    value = recipe['positive']+(recipe['maximum']-recipe['positive'])*(level-1)/14
    step = recipe['step']
    return math.copysign(math.floor(abs(value)/step+.5)*step,value)


def effect(target, axis, value):
    if axis=='cooldown':
        return '[combat info]\n[skill index cooltime reduce rate]\n\t'+target['job_token']+'\n\t'+str(target['id'])+'\t'+str(float(-value))+'\n[/skill index cooltime reduce rate]\n[/combat info]\n'
    rows = []
    for channel in target['channels'][axis]:
        rows.append('\t['+target['job_token']+']\n\t'+str(target['id'])+'\n\t[all]\n\t['+channel['selector']+']\n\t'+str(channel['index'])+'\n\t%\n\t'+number(value)+'\n')
    return '[skill data up]\n'+''.join(rows)+'[/skill data up]\n'


def description(target,axis,value):
    labels = '、'.join(dict.fromkeys(ch['label'] for ch in target['channels'][axis]))
    return labels+' '+('+' if value>0 else '')+number(value)+'%'


def replace_scalar(source,tag,value):
    pattern = r'(?m)^\['+re.escape(tag)+r'\][ \t]*\n[^\n]*\n?'
    replacement = '['+tag+']\n\t'+str(value)+'\n'
    if re.search(pattern,source):
        return re.sub(pattern,lambda _:replacement,source,count=1)
    return source.rstrip()+'\n'+replacement


def render_equipment(design,item,target):
    source = read(SCRIPT/item.get('template',item['path']))
    if item['new']:
        source = replace_scalar(source,'name','`'+item['name']+'`')
        source = re.sub(r'(?m)^\[if\].*?^\[/then\][ \t]*\n?', '',source,flags=re.S|re.M)
        for tag in ['detail explain','basic explain','explain','flavor text']:
            source = re.sub(r'(?m)^\['+tag+r'\][ \t]*\n\s*`(?:\\.|[^`\\])*`[ \t]*\n?', '',source)
        for tag in ['skill data up','skill levelup','all skill item container','emancipate','combat info']:
            source = re.sub(r'(?m)^\['+tag+r'\].*?^\[/'+tag+r'\][ \t]*\n?', '',source,flags=re.S|re.M)
        for tag in ['part set index','import']:
            source = re.sub(r'(?m)^\['+tag+r'\][ \t]*\n[^\n]*\n?', '',source)
        if item.get('native_shell'):
            shell = read(SCRIPT/item['native_shell'])
            # Use native type/subtype, required-skill qualification and complete
            # animation layers; retain the effective Abyss scaling/stat body.
            geometry = r'(?m)^\[equipment type\].*?^\[sub type\][ \t]*\n[^\n]*\n?'
            native_geometry = re.search(geometry,shell,re.S|re.M)[0]
            source = re.sub(geometry,lambda _:native_geometry,source,flags=re.S|re.M)
            for tag,lines in [('icon',2),('field image',2),('move wav',1),('durability',1),('weight',1),('item group name',1),('required skill',1)]:
                pattern = r'(?m)^\['+tag+r'\][ \t]*\n'+r'[^\n]*\n?'*lines
                native = re.search(pattern,shell)
                if native:
                    source = re.sub(pattern,lambda _:native[0],source) if re.search(pattern,source) else source.rstrip()+'\n'+native[0]
                else:
                    source = re.sub(pattern,'',source)
    source = replace_scalar(source,'rarity',design['rarity']['victory' if item['victory'] else 'normal'])
    source = re.sub(r'(?m)^\[create random option\][ \t]*\n[ \t]*\d+[ \t]+\d+[ \t]+-?\d+[ \t]*\n?', '',source)
    count = design['counts']['victory' if item['victory'] else 'normal']
    source = source.rstrip()+'\n'+''.join('[create random option]\n\t'+str(slot+1)+'\t'+str(target['group'])+'\t-1\n' for slot in range(count))
    if item['id'] in (117020005,117030005):
        correct = {117020005:117020006,117030005:117030006}[item['id']]
        source = re.sub(r'(\[emancipate\].*?\[output\]\s*\n\s*)\d+',lambda m:m[1]+str(correct),source,flags=re.S)
    if item['new'] and item['etype']=='weapon' and not item['victory']:
        upgraded = next((e for e in design['equipment'] if e['target']==item['target'] and e['etype']=='weapon' and e['victory']),None)
        if upgraded:
            # The actual ordinary weapon recipe is retained from its qualified
            # template; only its equipment output is rebound to the new mate.
            original = read(SCRIPT/item['template'])
            recipe = re.search(r'(?m)^\[emancipate\].*?^\[/emancipate\][ \t]*\n?',original,re.S|re.M)
            if recipe:
                block = re.sub(r'(\[output\]\s*\n\s*)\d+',lambda m:m[1]+str(upgraded['id']),recipe[0])
                source += block
    return source.encode('utf-8-sig')


def main(apply=False,output=None):
    design = json.loads(read(HERE/'design.json'))
    targets = {t['key']:t for t in design['targets']}
    changes = {}
    headers = ['#pragma once','#include <array>','#include <cstdint>','#include "custom_option_data.h"','namespace buff_swap_growth {',
               'using Option=custom_growth::Option;',
               'inline constexpr std::array<const wchar_t*,'+str(len(design['families']))+'> Names={']
    headers += ['L'+json.dumps(f['name'],ensure_ascii=False)+',' for f in design['families'].values()]
    headers += ['};','inline constexpr std::array<Option,'+str(len(design['families'])*15)+'> Options={{']
    header_options = []
    policy = '#PVF_File\n'
    def section(tag,cells):
        return '['+tag+']\n\t'+cells+'\n[/'+tag+']\n'
    for quality,weight in design['quality_weights'].items():
        policy += section('buff swap quality weight','`'+quality+'`\t'+str(weight))
    for axis,weight in design['axis_weights'].items():
        policy += section('buff swap axis weight','`'+axis+'`\t'+str(weight))
    policy += section('custom growth thresholds','\t'.join(map(str,design['thresholds'])))
    policy += section('custom growth clear experience',str(design['clear_experience'])+'\t'+str(design['difficulty_experience']))
    pools = {key:[] for key in targets}
    for family_index,(family,spec) in enumerate(design['families'].items()):
        target = targets[spec['target']]
        axis = spec['axis']
        policy += section('option policy',str(spec['ids'][0])+'\t`all`\t255\t`'+family+'`')
        policy += section('option growth family','`'+family+'`\t'+'\t'.join(map(str,spec['ids'])))
        policy += section('buff swap option',str(spec['ids'][0])+'\t`'+target['key']+'`\t`'+axis+'`\t`'+spec['quality']+'`')
        pools[target['key']].append((spec['ids'][0],1))
        for level,id in enumerate(spec['ids'],1):
            positive = amount(design['recipes'][axis],level)
            body = effect(target,axis,positive)
            desc = description(target,axis,positive)
            if spec['quality']=='mixed':
                cost = target['recipe_costs'][axis]
                body += effect(target,cost['axis'],cost['value'])
                desc += '\n'+description(target,cost['axis'],cost['value'])
            desc = desc.replace('%','%%').replace('\n','\\n').replace('`','\\`')
            text = '#PVF_File\n[is all random option]\n\t1\n[parameter]\n'+body+'[basic explain]\n\t`'+desc+'`\n[detail explain]\n\t`'+desc+'`\n[/parameter]\n[random option level info index]\n\t-1\t-1\t-1\t-1\n'
            changes[f'etc/newrandomoption/buffswap/option_{id}.etc'] = text.encode('utf-8-sig')
            header_options.append((id,family_index,level))
    headers += ['{'+f'{id},{family},{level}'+'},' for id,family,level in sorted(header_options)]
    headers += ['}};','}']
    header = '\n'.join(headers)+'\n'
    for item in design['equipment']:
        target = targets[item['target']]
        count = design['counts']['victory' if item['victory'] else 'normal']
        policy += section('buff swap equipment',str(item['id'])+'\t'+str(target['group'])+'\t'+str(count))
        changes[item['path']] = render_equipment(design,item,target)
    changes['etc/newrandomoption/buffswap.cos'] = policy.encode('utf-8-sig')
    group_path = 'etc/newrandomoption/randomoptiondropgroup.etc'
    groups = read(SCRIPT/group_path)
    for key,target in targets.items():
        row = section('random option type group',str(target['group'])+'\t'+'\t'.join(str(n) for pair in pools[key] for n in pair))
        pattern = r'\[random option type group\]\s+'+str(target['group'])+r'\s+.*?\[/random option type group\][ \t]*\n?'
        groups = re.sub(pattern,lambda _:row,groups,flags=re.S) if re.search(pattern,groups,re.S) else groups.rstrip()+'\n'+row
    changes[group_path] = groups.encode('utf-8-sig')
    for registry_path,entries in [
        ('etc/newrandomoption/newrandomoption.lst',[(i,'buffswap/option_'+str(i)+'.etc') for f in design['families'].values() for i in f['ids']]),
        ('list/equipment.lst',[(e['id'],e['path']) for e in design['equipment'] if e['new']])]:
        source = read(SCRIPT/registry_path)
        registered = {int(i):p for i,p in re.findall(r'(?m)^\s*(\d+)\s*\n\s*(\S+)',source)}
        for id,path in entries:
            if id in registered and registered[id]!=path:
                raise ValueError(('registry collision',registry_path,id,registered[id],path))
            if id not in registered:
                source = source.rstrip()+'\n\t'+str(id)+'\n\t'+path+'\n'
        changes[registry_path] = source.encode('utf-8-sig')
    actual = {p:b for p,b in changes.items() if not (SCRIPT/p).exists() or (SCRIPT/p).read_bytes()!=b}
    work = Path(output) if output else WORK/'换装'
    work.mkdir(parents=True,exist_ok=True)
    if apply:
        before = {p:(SCRIPT/p).read_bytes() for p in actual if (SCRIPT/p).exists()}
        archive = work/'before-scripts.zip'
        if before:
            with zipfile.ZipFile(archive,'a' if archive.exists() else 'w',zipfile.ZIP_DEFLATED) as out:
                saved = set(out.namelist())
                for path,data in before.items():
                    if path not in saved:
                        out.writestr(path,data)
        for path,data in actual.items():
            target = SCRIPT/path
            target.parent.mkdir(parents=True,exist_ok=True)
            target.write_bytes(data)
        (ROOT/'补丁合集/tooltip90/buff_swap_data.h').write_text(header,encoding='utf-8-sig')
        # Full ownership list remains available for every subsequent explicit
        # packaging, including options unchanged by the latest regeneration.
        (work/'changed_paths.txt').write_text('\n'.join(sorted(changes))+'\n',encoding='utf8')
        (work/'new_equipment_ids.txt').write_text('\n'.join(str(e['id']) for e in design['equipment'] if e['new'])+'\n',encoding='utf8')
    report = dict(targets=len(targets),families=len(design['families']),options=len(header_options),equipment=len(design['equipment']),
                  modified=sum((SCRIPT/p).exists() for p in actual) if not apply else len(before),
                  added=sum(not (SCRIPT/p).exists() for p in actual) if not apply else len(actual)-len(before),paths=len(actual),apply=apply)
    if apply:
        (work/'generation.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(json.dumps(report,ensure_ascii=False))


if __name__=='__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--apply',action='store_true')
    parser.add_argument('--output',type=Path)
    args = parser.parse_args()
    main(args.apply,args.output)
