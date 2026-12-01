"""Render active reviewed MAIN root.skill_channels as an independent merge delta.

The normal run reads only five MAIN files and writes a task JSON delta. It never
reads CP profiles/auxiliary drafts, copies an entire MAIN, writes script/, opens
PVF, or chooses effects. Header writes require --header PATH or --write-header.
"""
from pathlib import Path
import argparse
import json
import math
import re
from epic_scope import ScopeGate

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
MARKER = 5262026
GENERATOR = 'epic_skill_channels:v2'
# Established payload namespace; its historical name does not select CP input.
NAMESPACE = 'appendage/equipment/local_epic_body/cp_skill_channels'
MAIN_CATEGORIES = ('shoes', 'armor', 'weapons', 'jewelry', 'special')
APD_RANGES = {'special': (930090, 930999), 'weapons': (931000, 931999)}
TASK = Path('任务区/史诗本体特色复核_20261026')
HEADER = Path('补丁合集/tooltip90/epic_skill_channels_data.h')


def number(value):
    return format(float(value), '.9g')


def read_json(path):
    return json.loads(path.read_text(encoding='utf-8-sig'))


def job_ids(root):
    design = read_json(root/'Server/server/content/talent-skills/design.json')
    result = {}
    for row in design['jobs']:
        text = (root/'script'/row['path']).read_text(encoding='utf-8-sig')
        token = re.search(r'(?m)^\[job\]\s*\n\s*\[([^\]]+)\]', text)
        if not token:
            raise ValueError('missing native job token: '+row['path'])
        result[token[1]] = row['job']
    return result


def attack_apd(channel):
    # Native zero amount -> multiplier one until the dedicated bridge recognizes
    # three float cells plus the real job/appoint-skill native SBR record.
    return ('#PVF_File\n[type]\n\t`skill attack bonus rate`\n'
            '[duration]\n\t0\n[buff]\n\t0\n'
            '[string data]\n\t['+channel['job_token']+']\n\t`-1`\n\t`-1`\n'
            '\t`appoint skill`\n\t['+channel['job_token']+']\n\t`'+str(channel['skill'])+'`\n'
            '[/string data]\n[int data]\n\t0\n[/int data]\n'
            '[float data]\n\t0\t'+str(MARKER)+'\t'+str(channel['apd'])+'\n[/float data]\n'
            '[max overlap]\n\t1\n[create limit count]\n\t1\n[renewal appendage]\n\t1\n')


def attachment(ident):
    return ('[if]\n[time]\n\t500\t1\t0\n[not my appendage]\n\t'+str(ident)+
            '\n[/if]\n[then]\n[target]\n\t`myself`\n\t-1\n[equipment duration]\n\t0\n'
            '[appendage]\n\t'+str(ident)+'\n[/then]\n')


def cooldown(effects):
    if not effects:
        return ''
    text = '[skill data up]\n'
    for effect in effects:
        # Explicit positive percent means reduction; native '%' is signed.
        text += ('\t['+effect['job']+']\n\t'+str(effect['skill'])+
                 '\n\t[dungeon type]\n\t[cooltime]\n\t0\n\t`%`\n\t'+
                 number(-effect['percent'])+'\n')
    return text+'[/skill data up]\n'


def canonical_apd_path(value):
    value = value.strip().strip('`').replace('\\', '/').casefold()
    return value if value.startswith('appendage/') else 'appendage/'+value


def registry_pairs(root):
    """Read real registry ID/path pairs, not unrelated numeric cells."""
    text = (root/'script/list/appendage.lst').read_text(encoding='utf-8-sig')
    lines = [line.strip() for line in text.splitlines()
             if line.strip() and not line.lstrip().startswith(('#', '//'))]
    by_id, by_path = {}, {}
    for index, line in enumerate(lines[:-1]):
        if not re.fullmatch(r'\d+', line):
            continue
        path = lines[index+1]
        if '/' not in path and '\\' not in path:
            continue
        ident, path = int(line), canonical_apd_path(path)
        by_id.setdefault(ident, set()).add(path)
        by_path.setdefault(path, set()).add(ident)
    return by_id, by_path


def check_registered(root, appendages):
    by_id, by_path = registry_pairs(root)
    for item in appendages:
        ident, path = item['id'], canonical_apd_path(item['path'])
        if ident in by_id and by_id[ident] != {path}:
            raise ValueError('APD ID/path conflict: '+str(ident)+' -> '+str(sorted(by_id[ident])))
        if path in by_path and by_path[path] != {ident}:
            raise ValueError('APD path/ID conflict: '+path+' -> '+str(sorted(by_path[path])))
        if ident in by_id:
            existing = root/'script'/item['path']
            if (not existing.is_file() or
                    existing.read_text(encoding='utf-8-sig') != item['text']):
                raise ValueError('registered APD differs from owned native payload: '+str(ident))


def effects(spec, kind, jobs, ident):
    rows = spec.get(kind, [])
    if not isinstance(rows, list):
        raise ValueError(f'{ident}: skill_channels.{kind} must be a list')
    result, seen = [], set()
    for effect in rows:
        if not isinstance(effect, dict) or set(effect) != {'job', 'skill', 'percent'}:
            raise ValueError(f'{ident}: {kind} needs exact job/skill/percent')
        job, skill, percent = effect['job'], effect['skill'], effect['percent']
        if (not isinstance(job, str) or job not in jobs or
                not isinstance(skill, int) or isinstance(skill, bool) or skill <= 0 or
                not isinstance(percent, (int, float)) or isinstance(percent, bool) or
                not math.isfinite(percent)):
            raise ValueError(f'{ident}: invalid {kind} job/skill/percent')
        if (kind == 'attack' and percent <= -100) or (kind == 'cool' and percent >= 100):
            raise ValueError(f'{ident}: {kind} produces nonpositive native multiplier/time')
        if (job, skill) in seen:
            raise ValueError(f'{ident}: duplicate {kind} skill {job}/{skill}')
        seen.add((job, skill))
        result.append(dict(job=job, skill=skill, percent=percent))
    # Stable under author list reordering; signed amounts remain unchanged.
    return sorted(result, key=lambda item: (jobs[item['job']], item['skill']))


def compile_current(root=ROOT, design_dir=None, original_levels=None):
    """Return a fresh delta; never copy/append entire MAIN documents."""
    root = Path(root)
    design_dir = Path(design_dir) if design_dir else root/'Server/server/content/equipment-balance'
    original_levels = Path(original_levels) if original_levels else root/'知识区/归档/任务区必要原证/史诗本体特色复核_20261026/original-levels.json'
    jobs = job_ids(root)
    scope = ScopeGate(original_levels)
    generated_roots, appendages, channels, sources = [], [], [], []
    skipped, all_roots = [], set()
    allocations = {category: first for category, (first, _) in APD_RANGES.items()}
    for category in MAIN_CATEGORIES:
        source = design_dir/('epic-design-'+category+'.json')
        document = read_json(source)
        if document.get('category') != category or not isinstance(document.get('roots'), list):
            raise ValueError('invalid MAIN category/roots: '+str(source))
        sources.append(str(source))
        # Top-level profiles/channels/generation/appendages are NOT input. Records
        # outside roots, including withdrawn drafts, cannot re-enter this route.
        for row in sorted(document['roots'], key=lambda item: item['root_id']):
            ident = row['root_id']
            if not isinstance(ident, int) or isinstance(ident, bool) or ident in all_roots:
                raise ValueError('invalid or duplicate MAIN root ID: '+str(ident))
            all_roots.add(ident)
            active = row.get('active', True)
            if not isinstance(active, bool):
                raise ValueError('root.active must be boolean: '+str(ident))
            spec = row.get('skill_channels')
            if spec is None:
                continue
            if not active or row.get('verdict') != 'revise':
                skipped.append(dict(category=category, root_id=ident, reason='inactive-or-not-revise'))
                continue
            if not isinstance(spec, dict) or set(spec)-{'attack', 'cool'}:
                raise ValueError('unknown explicit root.skill_channels field: '+str(ident))
            attacks = effects(spec, 'attack', jobs, ident)
            cools = effects(spec, 'cool', jobs, ident)
            if not attacks and not cools:
                continue
            if category not in APD_RANGES:
                raise ValueError('no allocated skill-channel category range: '+category+'/'+str(ident))
            scope.check_root(row)
            if isinstance(row.get('scope_review'), dict) and row['scope_review'].get('mode') == 'numeric':
                raise ValueError('numeric root cannot add functional skill channels: '+str(ident))
            if scope.violations:
                raise ValueError('skill-channel scope gate: '+json.dumps(scope.report(), ensure_ascii=False))
            key = GENERATOR+'/'+category+'/'+str(ident)
            body = cooldown(cools)
            root_channel_keys = []
            for effect in attacks:
                apd = allocations[category]
                if apd > APD_RANGES[category][1]:
                    raise ValueError('allocated APD range exhausted: '+category)
                allocations[category] += 1
                channel_key = key+'/'+str(jobs[effect['job']])+'/'+str(effect['skill'])
                path = NAMESPACE+'/'+category+'/'+str(ident)+'/'+str(apd)+'.apd'
                channel = dict(apd=apd, job=jobs[effect['job']], job_token=effect['job'],
                               skill=effect['skill'], percent=effect['percent'],
                               category=category, owner_roots=[ident],
                               generated_by=GENERATOR, generation_key=channel_key)
                channels.append(channel)
                root_channel_keys.append(channel_key)
                appendages.append(dict(id=apd, path=path, text=attack_apd(channel),
                                       owner_roots=[ident], generated_by=GENERATOR,
                                       generation_key=channel_key))
                body += attachment(apd)
            generated_roots.append(dict(root_id=ident, root_path=row['root_path'],
                category=category, generated_by=GENERATOR, generation_key=key,
                scope_review=row['scope_review'],
                changes=[dict(op='append_block', text=body, note=key)],
                channel_keys=root_channel_keys, cooldowns=cools))
    if scope.violations:
        raise ValueError('skill-channel scope gate: '+json.dumps(scope.report(), ensure_ascii=False))
    check_registered(root, appendages)
    return dict(schema=2, generated_by=GENERATOR, marker=MARKER, sources=sources,
                generated_roots=generated_roots, appendages=appendages, channels=channels,
                scope_review=scope.report(), skipped_specs=skipped,
                allocation_ranges=APD_RANGES,
                merge_contract='replace generator-owned delta by generation_key; preserve every author block; never concatenate a previous run',
                summary=dict(roots=len(generated_roots), attack_channels=len(channels),
                             cooldown_entries=sum(len(row['cooldowns']) for row in generated_roots)))


def header(channels):
    """Same Attack/Marker/Attacks interface; std::array permits zero rows."""
    lines = ['#pragma once', '#include <array>',
             '// Generated only from active reviewed MAIN root.skill_channels.',
             'namespace epic_skill_channels_data {',
             'struct Attack { unsigned apd,job,skill; float percent; };',
             'inline constexpr float Marker='+str(MARKER)+'.0f;',
             'inline constexpr std::array<Attack,'+str(len(channels))+'> Attacks{{']
    for channel in channels:
        amount = number(channel['percent'])
        if '.' not in amount and 'e' not in amount.lower():
            amount += '.0'
        lines.append('{'+','.join((str(channel['apd']), str(channel['job']),
                                  str(channel['skill']), amount+'f'))+'},')
    return '\n'.join(lines+['}};', '}', ''])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--design-dir', type=Path)
    parser.add_argument('--original-levels', type=Path)
    parser.add_argument('--output', type=Path, help='Task delta; default: task/epic-skill-channels-delta.json')
    parser.add_argument('--header', type=Path, help='Explicitly write active-only C++ header to this path')
    parser.add_argument('--write-header', action='store_true', help='Explicitly write normal C++ data header')
    args = parser.parse_args()
    delta = compile_current(args.root, args.design_dir, args.original_levels)
    output = args.output or args.root/TASK/'epic-skill-channels-delta.json'
    if output.resolve() in {Path(path).resolve() for path in delta['sources']}:
        parser.error('--output must not overwrite a MAIN document')
    target_header = args.header or (args.root/HEADER if args.write_header else None)
    if target_header and target_header.resolve() == output.resolve():
        parser.error('delta and header paths must differ')
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text(json.dumps(delta, ensure_ascii=False, indent=2)+'\n', encoding='utf-8')
    if target_header:
        target_header.parent.mkdir(parents=True, exist_ok=True)
        target_header.write_text(header(delta['channels']), encoding='utf-8')
    print(json.dumps(dict(delta=str(output), header=str(target_header) if target_header else None,
                          **delta['summary']), ensure_ascii=False))


if __name__ == '__main__':
    main()
