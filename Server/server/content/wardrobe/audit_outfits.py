"""Derive real outfit groups from registered native PVF sources; never write script/."""
import argparse
import collections
import concurrent.futures
import itertools
import json
import re
import subprocess
import time
from functools import lru_cache
from pathlib import Path
from names import assign_names, polish_names, apply_accepted_names, name_residual
from scope import finalize_scope

SCRIPT = None
STACK_PATHS = {}
EQUIP_PATHS = {}
NODES = {}
EQUIPS = {}
ALLSETS = {}
ISSUES = []
CLOSING = set()
ELIGIBLE_IDS = None
ZH = {}
STANDARD_SLOTS = {'hat','hair','face','breast','coat','pants','waist','shoes'}
TRANSPARENT = []
OUTPUT_SOURCE_PREFIX = 'stackable/cash/wardrobe_sets/'

def is_owned_wrapper(path):
    return path.replace('\\', '/').lower().startswith(OUTPUT_SOURCE_PREFIX)

def index(kind):
    text = (SCRIPT / ('list/' + kind + '.lst')).read_text(encoding='utf-8-sig')
    return {int(tid): path.strip().strip('`')
            for tid, path in re.findall(r'^\s*(\d+)\s*\n\s*([^\r\n]+)', text, re.M)}

def nums(text):
    # 数字仅来自数据段；整段文案不是奖励模板引用。
    text = re.sub(r'`[^`]*`|//[^\r\n]*', '', text, flags=re.S)
    return [int(x) for x in re.findall(r'(?<![\w.])-?\d+(?![\w.])', text)]

def body(text, tag):
    match = re.search(re.escape('[' + tag + ']') + r'(.*?)' + re.escape('[/' + tag + ']'), text, re.S)
    return match[1] if match else None

def value(text, tag):
    match = re.search(r'^\[' + re.escape(tag) + r'\][ \t]*\n(.*?)(?=^\[|\Z)', text, re.M | re.S)
    return match[1].strip() if match else None

def type_after(text, tag):
    match = re.search(re.escape('[' + tag + ']') + r'\s*(\[[^\]]+\])', text)
    return match[1] if match else None

def numbered_refs(raw, stride, offset=0):
    return [{'id': raw[i], 'count': raw[i + 1], 'raw': raw[i:i+stride]}
            for i in range(offset, len(raw), stride) if i + stride <= len(raw)]

def parse_rewards(text):
    out = {'package_data': [], 'pools': [], 'selection': [], 'parse_issues': []}
    pack = body(text, 'package data')
    if pack is not None:
        n = nums(pack)
        if len(n) % 2:
            out['parse_issues'].append({'field': 'package data', 'raw': n})
        out['package_data'] = numbered_refs(n, 2)
    boost = body(text, 'booster info')
    if boost is not None:
        for tag, content in re.findall(r'\[([^/\]]+)\](.*?)\[/\1\]', boost, re.S):
            n = nums(content)
            pool = {'tag': tag, 'raw': n, 'items': [], 'draw_count': 1}
            if not n:
                continue
            if tag in ('avatar', 'special avatar') and len(n) >= 6 and (len(n)-1) % 5 == 0 and n[1] in EQUIP_PATHS:
                pool['shape'] = 'avatar_extended_5'
                pool['draw_count'] = n[0]
                pool['items'] = [{'id': n[i], 'weight': n[i+1], 'count': n[i+2],
                                  'avatar_suffix': n[i+3:i+5], 'raw': n[i:i+5]}
                                 for i in range(1, len(n), 5)]
            elif len(n) >= 4 and (len(n)-1) % 3 == 0:
                pool['shape'] = 'weighted_triples'
                pool['draw_count'] = n[0]
                pool['items'] = [{'id': n[i], 'weight': n[i+1], 'count': n[i+2], 'raw': n[i:i+3]}
                                 for i in range(1, len(n), 3)]
            elif len(n) % 3 == 0:
                pool['shape'] = 'weighted_triples_no_header'
                pool['items'] = [{'id': n[i], 'weight': n[i+1], 'count': n[i+2], 'raw': n[i:i+3]}
                                 for i in range(0, len(n), 3)]
            elif len(n) % 2 == 0:
                pool['shape'] = 'pairs'
                pool['items'] = numbered_refs(n, 2)
            else:
                pool['shape'] = 'unparsed'
                out['parse_issues'].append({'field': 'booster info/' + tag, 'raw': n})
            out['pools'].append(pool)
    # 部分历史脚本缺category尾标签，以其下一category/脚本尾为边界。
    for block in re.findall(r'\[booster select category\](.*?)(?=\[booster select category\]|\Z)', text, re.S):
        block = block.split('[/booster select category]', 1)[0]
        header = nums(block.split('[', 1)[0])
        category = {'category': header[:2], 'groups': [], 'parse_issues': []}
        for tag, content in re.findall(r'\[(avatar|equipment|stackable|etc|creature|cera|special avatar)\](.*?)\[/\1\]', block, re.S):
            n = nums(content)
            group = {'tag': tag, 'raw': n, 'items': []}
            if tag in ('avatar', 'special avatar') and len(n) % 4 == 0:
                group['shape'] = 'avatar_selection_4'
                group['items'] = [{'id': n[i], 'count': n[i+1], 'avatar_suffix': n[i+2:i+4],
                                   'raw': n[i:i+4]} for i in range(0, len(n), 4)]
            elif len(n) % 2 == 0:
                group['shape'] = 'pairs'
                group['items'] = numbered_refs(n, 2)
            else:
                group['shape'] = 'unparsed'
                category['parse_issues'].append({'field': tag, 'raw': n})
                out['parse_issues'].append({'field': 'selection/' + tag, 'raw': n})
            category['groups'].append(group)
        out['selection'].append(category)
    return out

def read_stack(tid):
    path = STACK_PATHS.get(tid)
    if not path or not (SCRIPT / path).exists():
        return tid, {'id': tid, 'kind': 'unknown', 'path': path}
    text = (SCRIPT / path).read_text(encoding='utf-8-sig').replace('\r\n', '\n').replace('\r', '\n')
    text = re.sub(r'\n+', '\n', text)
    name = re.search(r'\[name\]\s*`([^`]*)`', text)
    preview = nums(body(text, 'cs display only') or '')
    parsed = parse_rewards(text)
    node = {'id': tid, 'kind': 'stackable', 'path': path,
            'name': name[1] if name else None, 'stackable_type': type_after(text, 'stackable type'),
            'expiration_date': value(text, 'expiration date'), 'period': value(text, 'period'),
            'usable_period': value(text, 'usable period'),
            'usable_expired_item': '[usable expired item]' in text,
            'preview': numbered_refs(preview, 2),
            'booster_category_num': nums(value(text, 'booster category num') or ''),
            'booster_selection_num': nums(value(text, 'booster selection num') or ''),
            'category_names': re.findall(r'`([^`]*)`', body(text, 'booster category name') or ''),
            'suitable_job': re.findall(r'\[([^\]]+)\]', body(text, 'suitable job') or ''),
            **parsed}
    return tid, node

def references(node):
    refs = list(node.get('package_data', []))
    refs += [item for pool in node.get('pools', []) for item in pool['items']]
    refs += [item for cat in node.get('selection', []) for group in cat['groups'] for item in group['items']]
    return [ref for ref in refs if ref['id'] > 0]

def read_equ(tid):
    path = EQUIP_PATHS[tid]
    text = (SCRIPT / path).read_text(encoding='utf-8-sig').replace('\r\n', '\n').replace('\r', '\n')
    text = re.sub(r'\n+', '\n', text)
    name = re.search(r'\[name\]\s*`([^`]*)`', text)
    typ = type_after(text, 'equipment type')
    job = sorted(re.findall(r'\[([^\]]+)\]', body(text, 'usable job') or ''))
    avatar = bool(typ and 'avatar' in typ)
    return tid, {'id': tid, 'kind': 'avatar' if avatar else 'equipment',
                 'name': name[1] if name else None, 'path': path, 'equipment_type': typ,
                 'slot': typ.strip('[]').replace(' avatar', '') if avatar else None,
                 'jobs': job, 'grade': nums(value(text, 'grade') or ''),
                 'period': value(text, 'period'), 'usable_period': value(text, 'usable period'),
                 'expiration_date': value(text, 'expiration date'),
                 'variation': nums(value(text, 'variation') or '')[:2],
                 'hide_equipment': [x.replace(' avatar','') for x in re.findall(r'\[([^\]]+)\]', body(text, 'hide equipment') or '')],
                 'system_default': bool(re.search(r'(?:^|/)\w*_default\.equ$', path.replace('\\','/'), re.I)),
                 'clear_avatar': 'clear avatar' in text,
                 'has_animation': '[variation]' in text or '[animation job]' in text}

def node_kind(tid):
    if tid in EQUIPS:
        return EQUIPS[tid]['kind']
    if tid in NODES:
        return NODES[tid]['kind']
    return 'unknown'

@lru_cache(None)
def closure(tid):
    if tid in CLOSING:
        return frozenset(), frozenset(), frozenset({tid}), frozenset()
    if tid in EQUIPS:
        return ((frozenset({tid}), frozenset(), frozenset(), frozenset())
                if EQUIPS[tid]['kind'] == 'avatar' else
                (frozenset(), frozenset({tid}), frozenset(), frozenset()))
    node = NODES.get(tid)
    if not node or node['kind'] == 'unknown':
        return frozenset(), frozenset(), frozenset({tid}), frozenset()
    refs = references(node)
    if not refs:
        return frozenset(), frozenset({tid}), frozenset(), frozenset()
    CLOSING.add(tid)
    av, other, unknown, containers = set(), set(), set(), {tid}
    for ref in refs:
        sub = closure(ref['id'])
        av.update(sub[0]); other.update(sub[1]); unknown.update(sub[2]); containers.update(sub[3])
    CLOSING.remove(tid)
    return frozenset(av), frozenset(other), frozenset(unknown), frozenset(containers)

def grant_avatar_sets(node):
    """只提取实际直接写明的、同时发放的装扮组；不拼随机池的并集。"""
    out = []
    direct = [r['id'] for r in node.get('package_data', []) if node_kind(r['id']) == 'avatar' and r['count'] == 1]
    if direct:
        out.append(('package_data', None, direct))
    fixed = []
    for pool in node.get('pools', []):
        items = pool['items']
        if len(items) == 1 and pool['draw_count'] == 1 and node_kind(items[0]['id']) == 'avatar' and items[0]['count'] == 1:
            fixed.append(items[0]['id'])
    if fixed:
        out.append(('fixed_booster', None, fixed))
    for cat in node.get('selection', []):
        av = [i['id'] for group in cat['groups'] for i in group['items']
              if node_kind(i['id']) == 'avatar' and i['count'] == 1]
        if av:
            if node.get('booster_selection_num') == [1] and len(av) > 1:
                # select-one 武器/单件盒不是一套同时发放；逐个单件候选记录。
                out += [('selection_one', cat['category'], [i]) for i in av]
            else:
                out.append(('selection_category', cat['category'], av))
    return out

def add_seed(root, tid, source, category, ids):
    """一套只能对同一职业同时穿戴；同槽多件按款式拆开。"""
    if not ids:
        return []
    if ELIGIBLE_IDS is not None and any(node_kind(i) == 'avatar' and i not in ELIGIBLE_IDS for i in ids):
        ISSUES.append({'sku': root['sku'], 'root_tid': root['tid'], 'source_tid': tid,
                       'reason': 'system_default_source_not_for_sale',
                       'ids': ids, 'excluded_ids': [i for i in ids if node_kind(i) == 'avatar' and i not in ELIGIBLE_IDS]})
        return []
    if source == 'selection_one':
        ISSUES.append({'sku': root['sku'], 'source_tid': tid,
                       'reason': 'select_one_piece_direct_sale_500', 'ids': ids})
        return []
    non_avatar = [i for i in ids if node_kind(i) != 'avatar']
    if non_avatar:
        ISSUES.append({'sku': root['sku'], 'source_tid': tid, 'reason': 'preview_non_avatar_stripped', 'ids': non_avatar})
        ids = [i for i in ids if node_kind(i) == 'avatar']
    if not ids:
        return []
    if not any(EQUIPS[i]['slot'] in STANDARD_SLOTS for i in ids):
        ISSUES.append({'sku': root['sku'], 'source_tid': tid, 'reason': 'accessory_only_direct_sale_500', 'ids': ids})
        return []
    if source != 'root_cs_display_only' and len(ids) == 1 and EQUIPS[ids[0]]['slot'] != 'coat':
        ISSUES.append({'sku': root['sku'], 'source_tid': tid,
                       'reason': 'single_non_coat_piece_direct_sale_500', 'ids': ids})
        return []
    jobs = None
    for i in ids:
        item_jobs = set(EQUIPS[i]['jobs'])
        if 'all' in item_jobs:
            continue
        jobs = item_jobs if jobs is None else jobs & item_jobs
    jobs = jobs or set()
    if not jobs:
        ISSUES.append({'sku': root['sku'], 'source_tid': tid, 'reason': 'no_common_job', 'ids': ids})
        return []
    slots = collections.defaultdict(list)
    for i in ids:
        slots[EQUIPS[i]['slot']].append(i)
    for slot in slots:
        slots[slot] = list(dict.fromkeys(slots[slot]))
    duplicate_slots = [slot for slot, values in slots.items() if len(values) > 1]
    # 多个槽位各有候选不等于原生整套，禁止跨槽笛卡尔组装虚构套装。
    # 唯一允许拆分的是原生预览中只有一个替代槽，其余全部固定的款式。
    if duplicate_slots and (source != 'root_cs_display_only' or len(duplicate_slots) != 1):
        ISSUES.append({'sku': root['sku'], 'root_tid': root['tid'], 'source_tid': tid,
                       'reason': 'non_atomic_multi_slot_pool_direct_sale_500',
                       'duplicate_slots': duplicate_slots, 'ids': ids})
        return []
    combos = 1
    for values in slots.values():
        combos *= len(values)
    if combos > 128:
        ISSUES.append({'sku': root['sku'], 'source_tid': tid, 'reason': 'too_many_slot_alternatives',
                       'combinations': combos, 'ids': ids})
        return []
    result = []
    for combination in itertools.product(*slots.values()):
        original_combination = list(combination)
        padded = []
        combo_slots = dict((EQUIPS[i]['slot'], i) for i in combination)
        for slot in sorted(STANDARD_SLOTS - set(combo_slots)):
            candidates = [e for e in TRANSPARENT if e['slot'] == slot and jobs <= set(e['jobs'])]
            if candidates:
                e = min(candidates, key=lambda x: x['id'])
                padded.append(e['id'])
        combination = original_combination + padded
        final_slots = {EQUIPS[i]['slot'] for i in combination}
        key = ','.join(map(str, sorted(combination)))
        if key not in ALLSETS:
            ALLSETS[key] = {
                'key': key, 'avatar_ids': list(combination), 'slots': sorted(final_slots),
                'slot_count': len(final_slots), 'common_jobs': sorted(jobs),
                'original_avatar_ids': original_combination,
                'transparent_padding_ids': padded,
                'missing_standard_slots': sorted(STANDARD_SLOTS - final_slots),
                'avatar_only': True, 'one_per_slot': True,
                'current_duration_fields': [
                    {'id': i, 'period': EQUIPS[i]['period'], 'usable_period': EQUIPS[i]['usable_period'],
                     'expiration_date': EQUIPS[i]['expiration_date']}
                    for i in combination if EQUIPS[i]['period'] or EQUIPS[i]['usable_period'] or EQUIPS[i]['expiration_date']],
                'sources': [], 'price_cera': 3000,
                'rewrite': {'stackable_type': '[usable cera package]',
                            'package_data': [[i, 1] for i in combination],
                            'cs_display_only': [[i, 1] for i in combination],
                            'remove_non_avatar_attachments': True,
                            'permanent_avatars_owner': 'avatar_attributes'},
            }
        record = {'sku': root['sku'], 'root_tid': root['tid'], 'old': root['old'],
                  'name': root.get('name') or root['old'], 'source_tid': tid,
                  'source': source, 'category': category, 'split_duplicate_slots': combos > 1}
        if record not in ALLSETS[key]['sources']:
            ALLSETS[key]['sources'].append(record)
        result.append(key)
    return result


def scan_native_sources():
    """Search only registered source files; generated wardrobe wrappers are never evidence."""
    result = subprocess.run(['rg','-l','-F','-e','[cs display only]','-e','[avatar]',
                             '-e','[package data]','-g','*.stk',str(SCRIPT/'stackable')],
                            capture_output=True,text=True,encoding='utf-8')
    if result.returncode not in (0,1):
        raise RuntimeError(result.stderr)
    registered = {p.replace('\\','/').lower(): tid for tid,p in STACK_PATHS.items()}
    found = set()
    unregistered = []
    for line in result.stdout.splitlines():
        rel = Path(line).relative_to(SCRIPT).as_posix()
        if is_owned_wrapper(rel):
            continue
        tid = registered.get(rel.lower())
        if tid is None:
            unregistered.append(rel)
        else:
            found.add(tid)
    return found, unregistered


def derive(script_root, output, eligible_file=None, diagnostics=False):
    global SCRIPT, STACK_PATHS, EQUIP_PATHS, ELIGIBLE_IDS, TRANSPARENT
    NODES.clear(); EQUIPS.clear(); ALLSETS.clear(); ISSUES.clear(); CLOSING.clear(); closure.cache_clear()
    ELIGIBLE_IDS=None
    SCRIPT = Path(script_root).resolve()
    output = Path(output).resolve(); output.mkdir(parents=True,exist_ok=True)
    started = time.monotonic()
    STACK_PATHS = {i:p for i,p in index('stackable').items() if not is_owned_wrapper(p)}
    EQUIP_PATHS = index('equipment')
    if eligible_file:
        ELIGIBLE_IDS = {r['id'] for r in json.loads(Path(eligible_file).read_text(encoding='utf-8-sig'))}
    found, unregistered = scan_native_sources()
    aliases = json.loads((Path(__file__).parent/'native_source_names.json').read_text(encoding='utf-8'))
    roots = [dict(r) for r in aliases if r['tid'] in STACK_PATHS]
    known = {r['tid'] for r in roots}
    roots += [{'tid':tid,'sku':None,'old':None,'name':None} for tid in sorted(found-known)]
    pending = {r['tid'] for r in roots}
    with concurrent.futures.ThreadPoolExecutor(max_workers=12) as pool:
        while pending:
            loaded = dict(pool.map(read_stack, sorted(pending)))
            NODES.update(loaded)
            pending = {r['id'] for n in loaded.values() for r in references(n)
                       if r['id'] in STACK_PATHS and r['id'] not in NODES}
    print('read stackable nodes',len(NODES),flush=True)
    equip_ids = {r['id'] for n in NODES.values() for r in references(n)+n.get('preview',[])
                 if r['id'] in EQUIP_PATHS}
    with concurrent.futures.ThreadPoolExecutor(max_workers=12) as pool:
        EQUIPS.update(dict(pool.map(read_equ, sorted(equip_ids))))
    print('read referenced equipment',len(EQUIPS),flush=True)
    if diagnostics:
        for fn,data in [('reward_nodes.json',NODES),('equipment_nodes.json',EQUIPS)]:
            (output/fn).write_text(json.dumps(data,ensure_ascii=False,separators=(',',':'))+'\n',encoding='utf-8')
    if ELIGIBLE_IDS is None:
        ELIGIBLE_IDS = {i for i,e in EQUIPS.items() if e['kind']=='avatar' and not e['system_default']}
    TRANSPARENT = [e for e in EQUIPS.values() if e['kind']=='avatar' and e['clear_avatar']
                   and not e['has_animation'] and e['slot'] in STANDARD_SLOTS and e['id'] in ELIGIBLE_IDS]
    inventory = []
    for root in roots:
        tid=root['tid']; node=NODES[tid]
        if not root['old']:
            root['old']=node['name'] or '装扮套装'
        av,other,unknown,containers=closure(tid)
        keys=[]
        if node['preview']:
            keys=add_seed(root,tid,'root_cs_display_only',None,[r['id'] for r in node['preview']])
        if not keys:
            for cid in sorted(set(containers)|{tid}):
                for source,category,ids in grant_avatar_sets(NODES[cid]):
                    keys+=add_seed(root,cid,source,category,ids)
        inventory.append({'tid':tid,'sku':root['sku'],'name':root.get('name') or root['old'],
                          'path':node['path'],'outfit_keys':list(dict.fromkeys(keys)),
                          'actual_avatar_ids_union':sorted(av),'non_avatar_ids':sorted(other),
                          'unresolved_ref_ids':sorted(unknown)})
    candidates=sorted(ALLSETS.values(),key=lambda o:(o['sources'][0]['sku'] or 999999999,o['key']))
    for i,o in enumerate(candidates,1):
        o['outfit_id']=f'outfit_{i:05d}'; o['name']=o['sources'][0]['name']
    manifest,excluded=finalize_scope(candidates,EQUIPS,ELIGIBLE_IDS)
    print('native candidates',len(candidates),'final scope',len(manifest),flush=True)
    _,residual=assign_names(manifest,EQUIPS)
    name_changes=polish_names(manifest,EQUIPS,SCRIPT)
    apply_accepted_names(manifest)
    residual=name_residual(manifest)
    keys={o['key'] for o in manifest}
    for r in inventory:
        r['outfit_keys']=[k for k in r['outfit_keys'] if k in keys]
    report={'root_rows':len(roots),'registered_native_roots':len({r['tid'] for r in roots}),
            'reachable_stackable_nodes':len(NODES),'referenced_equipment':len(EQUIPS),
            'final_outfits':len(manifest),'native_complete':sum(not o['transparent_padding_ids'] for o in manifest),
            'whole_body_with_native_hide_evidence':sum(bool(o['transparent_padding_ids']) for o in manifest),
            'excluded_sparse_without_whole_body_evidence':len(excluded),
            'excluded_default_seed_groups':len({tuple(sorted(i['excluded_ids'])) for i in ISSUES if i['reason']=='system_default_source_not_for_sale'}),
            'name_residual':len(residual),
            'unknown_source_rows':sum(bool(r['unresolved_ref_ids']) for r in inventory),
            'unregistered_source_files':len(unregistered),
            'output_wrappers_excluded_from_all_source_proofs':OUTPUT_SOURCE_PREFIX,
            'no_cross_slot_cartesian_combination':True,
            'all_final_ids_subset_eligible':all(set(o['avatar_ids'])<=ELIGIBLE_IDS for o in manifest),
            'elapsed_seconds':round(time.monotonic()-started,2)}
    outputs=[('outfit_manifest.json',manifest),('excluded_outfits.json',excluded),
             ('excluded_default_seeds.json',[i for i in ISSUES if i['reason']=='system_default_source_not_for_sale']),
             ('name_residual.json',residual),('unregistered_sources.json',unregistered),('audit_report.json',report)]
    if diagnostics:
        outputs += [('package_inventory.json',inventory),('equipment_nodes.json',EQUIPS),
                    ('reward_nodes.json',NODES),('seed_issues.json',ISSUES),('name_changes.json',name_changes)]
    for filename,data in outputs:
        (output/filename).write_text(json.dumps(data,ensure_ascii=False,separators=(',',':'))+'\n',encoding='utf-8')
    print(json.dumps(report,ensure_ascii=False,indent=2))
    return manifest


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--script-root',type=Path,required=True)
    parser.add_argument('--output',type=Path,required=True)
    parser.add_argument('--eligible',type=Path,help='optional registered eligible-avatar manifest from avatar derivation')
    parser.add_argument('--diagnostics',action='store_true',help='also write regenerable read graphs and full source diagnostics')
    args=parser.parse_args()
    derive(args.script_root,args.output,args.eligible,args.diagnostics)

if __name__=='__main__':
    main()
