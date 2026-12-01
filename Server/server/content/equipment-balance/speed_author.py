"""Inventory speed producers and apply explicit, reviewed fragment decisions.

The script tree is the input.  ``scan`` writes task reports only; neither an
amount nor an unconditional trigger is a deletion decision.  ``plan``/``apply``
consume a reviewed manifest of exact replacements and preserve every other byte.
This module is independent of the epic generator until the round is approved.
"""
from pathlib import Path
from collections import Counter, defaultdict, deque
import argparse
import csv
import io
import json
import re
import sys
import time
import zipfile

sys.dont_write_bytecode = True
HERE = Path(__file__).resolve().parent
MAIN_DESIGNS = tuple(HERE / ('epic-design-' + k + '.json')
                     for k in ('shoes', 'armor', 'weapons', 'jewelry', 'special'))
BOM = b'\xef\xbb\xbf'
HEAD = re.compile(r'(?m)^[ \t]*\[([^\]\r\n]+)\][ \t]*\r?$')
QUOTED = re.compile(r'`[^`]*`', re.S)
NUMBER = r'[-+]?\d+(?:\.\d+)?'
SPEED_NAMES = ('attack speed', 'cast speed', 'move speed', 'y axis move speed')
DIRECT = frozenset((*SPEED_NAMES[:3], *('add ' + s for s in SPEED_NAMES[:3])))
STAT = frozenset(('stat', 'stat by condition', 'unique stat by condition'))
PROSE = frozenset(('name', 'name2', 'basic explain', 'detail explain', 'explain',
                   'parameter basic explain', 'parameter detail explain',
                   'buff parameter basic explain', 'buff parameter detail explain',
                   'flavor text'))
SPEED_RE = re.compile(r'(?<![a-z])(?:y axis move|attack|cast|move) speed(?![a-z])')
REF_TAGS = frozenset(('appendage', 'passive object', 'my appendage',
    'not my appendage', 'remove appendage', 'my appendage count',
    'check count appendage'))
SOURCE_EXTENSIONS = frozenset(('.equ', '.apd', '.obj', '.act', '.atk', '.etc'))


def load(path):
    return json.loads(path.read_text('utf-8-sig'))


def dump(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + '\n', 'utf8')


def norm(path):
    return re.sub('/+', '/', path.strip().replace('\\', '/')).lower()


def registry(path, suffix):
    # A whole physical path line, including native spaces, is one LST cell.
    return {int(i): norm(p) for i, p in re.findall(
        r'(?m)^\s*(\d+)\s*\n[ \t]*([^\r\n]+\.' + re.escape(suffix) +
        r')[ \t]*\r?$', path.read_text('utf-8-sig'))}


def simple_field(text, tag):
    match = re.search(r'(?m)^\[' + re.escape(tag) +
                      r'\][ \t]*\r?\n[ \t]*([^\r\n]*)', text)
    return match[1].strip().strip('`') if match else ''


def tag_tokens(text):
    """Find real tag lines outside quoted cells and // comment lines."""
    strings = iter(QUOTED.finditer(text))
    string = next(strings, None)
    out = []
    for match in HEAD.finditer(text):
        while string and string.end() <= match.start():
            string = next(strings, None)
        if string and string.start() <= match.start() < string.end():
            continue
        out.append(match)
    return out


def sections(text):
    """Retain explicit container ancestry, source spans and exact leaf text.

    LLA/LSA/piece-set/buff/if/then tags therefore stay distinguishable.  This is
    structural inventory, not an evaluator of branch coverage or equipment DPS.
    """
    tags = tag_tokens(text)
    closable = {m[1][1:] for m in tags if m[1].startswith('/')}
    stack = []
    result = []
    for i, match in enumerate(tags):
        tag = match[1]
        if tag.startswith('/'):
            for j in range(len(stack) - 1, -1, -1):
                if stack[j][0] == tag[1:]:
                    del stack[j:]
                    break
            continue
        stop = tags[i + 1].start() if i + 1 < len(tags) else len(text)
        parents = list(stack)
        result.append(dict(tag=tag, start=match.start(), body_start=match.end(),
                           stop=stop, parents=parents))
        if tag in closable:
            stack.append((tag, match.start()))
    return result


def target_for(text, row):
    if row['tag'] in DIRECT and not any(p[0] in ('then', 'multiple then')
                                       for p in row['parents']):
        return 'wearer'
    parent = next((p for p in reversed(row['parents'])
                   if p[0] in ('then', 'multiple then')), None)
    if not parent:
        return 'unresolved'
    matches = list(re.finditer(r'(?m)^\[target\][ \t]*\r?\n[ \t]*`?([^`\r\n]+)',
                               text[parent[1]:row['start']]))
    return matches[-1][1].strip() if matches else 'unresolved'


def value_shape(tag, body, speed):
    clean = re.sub(r'//[^\r\n]*', '', body).replace('`', '').strip()
    if tag in DIRECT and re.fullmatch(r'[\d.\s+\-]+', clean):
        values = [float(v) for v in re.findall(NUMBER, clean)]
        return values, 'native_tenths_percent', 'direct' if len(values) == 1 else 'endpoints'
    if tag in STAT:
        match = re.fullmatch(r'(?:\d+\s+)?' + re.escape(speed) +
                             r'\s+([+%])\s+(' + NUMBER + r')\s*', clean)
        if match:
            return [float(match[2])], ('native_tenths_percent' if match[1] == '+'
                                      else 'relative_percent'), 'single_stat'
    # Conversion tables, aura tuples, comparisons and APD raw arrays retain
    # their complete source grammar; no last-number or speed-string deletion.
    return [], 'unresolved', 'context_required'


def protected(meta, row, target):
    kind = meta.get('kind', '')
    parents = {p[0] for p in row['parents']}
    if meta.get('excluded_system'):
        return meta['excluded_system']
    if 'buff option' in parents or any('skill' in p for p in parents):
        return 'buff_or_skill_context'
    if kind == 'weapon' and row['tag'] in ('attack speed', 'cast speed') and not parents:
        return 'weapon_type_native_panel'
    if target not in ('wearer', 'myself', 'self', 'unresolved'):
        return 'other_target_review'
    return ''


def speed_rows(text, meta):
    rows = []
    for section in sections(text):
        tag = section['tag']
        if tag in PROSE:
            continue
        body = text[section['body_start']:section['stop']]
        names = ([tag.removeprefix('add ')] if tag in DIRECT else
                 list(dict.fromkeys(SPEED_RE.findall(body))))
        for speed in names:
            vals, unit, shape = value_shape(tag, body, speed)
            target = target_for(text, section)
            protect = protected(meta, section, target)
            if vals and all(v <= 0 for v in vals):
                protect = 'nonpositive_or_cost'
            amounts = [v / 10 if unit == 'native_tenths_percent' else v for v in vals]
            low = bool(amounts) and all(0 < v <= (8 if speed == 'cast speed' else 5)
                                        for v in amounts)
            line = text.count('\n', 0, section['start']) + 1
            rows.append(dict(key=meta['path'] + ':' + str(line) + ':' + speed,
                path=meta['path'], line=line, tag=tag, stat=speed,
                context=[p[0] for p in section['parents']], target=target,
                values=vals, unit=unit, percent_points=amounts,
                shape=shape, protection=protect,
                lane=('protected' if protect else 'unresolved_grammar' if not vals
                      else 'low_amount_review' if low else 'positive_review'),
                fragment=text[section['start']:section['stop']].rstrip(),
                decision='pending'))
    return rows


def scope_system(kind, path):
    """Independent loadout sources keep their own speed supply this round.

    Titles, primers, charms and the abyss-scale buff-swap set are separate
    systems, not ordinary combat equipment.  They stay visible in the inventory
    and in classifications, but an amount window alone never authorises a write.
    """
    if kind == 'title name':
        return 'title_name_system'
    if kind == 'primer' or '/primer/' in path:
        return 'primer_system'
    if kind == 'charm' or '/charm/' in path:
        return 'charm_system'
    if path.startswith('equipment/local_buffswap/'):
        return 'local_buffswap_system'
    return ''


def source_meta(path, text, ids=(), sets=()):
    kind = simple_field(text, 'equipment type').strip('[]')
    excluded = ''
    if ('avatar' in kind or '/avatar/' in path or '/creature/' in path or
            '/creatureequipment/' in path or kind.startswith('creature')):
        excluded = 'avatar_or_pet_system'
    return dict(path=path, ids=list(ids), set_ids=list(sets),
        name=simple_field(text, 'name'), kind=kind,
        import_id=simple_field(text, 'import ability script'),
        scope_system=scope_system(kind, path),
        excluded_system=excluded)


def references(text, appendages, objects, path, script):
    edges = []
    for row in sections(text):
        if row['tag'] not in REF_TAGS:
            continue
        body = text[row['body_start']:row['stop']]
        match = re.match(r'\s*(\d+)', body)
        if not match:
            continue
        ident = int(match[1])
        index = objects if row['tag'] == 'passive object' else appendages
        if ident in index:
            edges.append(dict(source=path, target=index[ident], tag=row['tag'], id=ident,
                role='producer' if row['tag'] in ('appendage', 'passive object') else 'condition_or_remove'))
    # Explicit private APD/OBJ/ACT/ATK paths used by current equipment authors.
    for ref in re.findall(r'(?mi)^\s*`?([^`\r\n]+\.(?:apd|obj|act|atk))`?\s*$', text):
        ref = norm(ref)
        candidates = (ref, norm(str(Path(path).parent / ref)))
        target = next((p for p in candidates if (script / p).is_file()), None)
        if target:
            edges.append(dict(source=path, target=target, tag='explicit_path', role='producer'))
    return edges


def scan(args):
    started = time.monotonic()
    script = args.root / 'script'
    args.work.mkdir(parents=True, exist_ok=True)
    equipment = registry(script / 'list/equipment.lst', 'equ')
    appendages = registry(script / 'list/appendage.lst', 'apd')
    objects = registry(script / 'list/passiveobject.lst', 'obj')
    paths = defaultdict(list)
    for ident, path in equipment.items():
        paths[path].append(ident)
    sets = defaultdict(list)
    set_text = (script / 'etc/equipmentpartset.etc').read_text('utf-8-sig')
    set_info, avatar_sets = {}, set()
    for ident, path, name, body in re.findall(
            r'(?ms)^\[equipment part set\]\s*\n\s*(\d+)\s*\n[ \t]*([^\r\n]+)\r?\n\s*`([^`]*)`(.*?)^\[/equipment part set\]', set_text):
        path = norm('equipment/' + path)
        sets[path].append(int(ident))
        set_info[int(ident)] = dict(path=path, name=name)
        if re.search(r'\[[^\]]* avatar\]', body):
            avatar_sets.add(path)
    metas, all_rows, edges, missing = {}, [], [], []
    counts = Counter()
    queue = deque((path, ids, sets.get(path, [])) for path, ids in paths.items())
    queue.extend((path, [], ids) for path, ids in sets.items() if path not in paths)
    seen = set()
    while queue:
        path, ids, set_ids = queue.popleft()
        if path in seen:
            continue
        seen.add(path)
        file = script / path
        if not file.is_file():
            missing.append(path)
            continue
        text = file.read_text('utf-8-sig')
        counts['sources_read'] += 1
        meta = source_meta(path, text, ids, set_ids)
        if set_ids and not meta['name']:
            meta['name'] = set_info[set_ids[0]]['name']
        if set_ids and not meta['kind']:
            meta['kind'] = 'equipment_set'
        if path in avatar_sets:
            meta['excluded_system'] = 'avatar_set_system'
        metas[path] = meta
        if meta['excluded_system']:
            counts['excluded_system_sources'] += 1
            continue
        if not SPEED_RE.search(text) and not any('[' + tag + ']' in text for tag in REF_TAGS):
            continue
        rows = speed_rows(text, meta)
        all_rows.extend(rows)
        outgoing = references(text, appendages, objects, path, script)
        edges.extend(outgoing)
        for edge in outgoing:
            if edge['role'] == 'producer' and edge['target'] not in seen:
                queue.append((edge['target'], [], []))
        if counts['sources_read'] % 20000 == 0:
            print(json.dumps(dict(progress_sources=counts['sources_read'], speed_fragments=len(all_rows))), flush=True)
    # Resolve actual numeric ability imports after reading every registered path.
    roots, import_errors = {}, []
    for path, meta in metas.items():
        if not meta['ids']:
            continue
        current, visited = path, set()
        while metas.get(current, {}).get('import_id'):
            if current in visited:
                import_errors.append(dict(path=path, reason='cyclic_import'))
                break
            visited.add(current)
            value = metas[current]['import_id']
            if not value.isdigit() or int(value) not in equipment:
                import_errors.append(dict(path=path, reason='missing_import', value=value))
                break
            current = equipment[int(value)]
        roots[path] = current
    root_ids = defaultdict(list)
    for path, root_path in roots.items():
        root_ids[root_path].extend(metas[path]['ids'])
    incoming = defaultdict(list)
    for edge in edges:
        incoming[edge['target']].append(edge)
    by_lane, by_kind, by_tag = Counter(), Counter(), Counter()
    for row in all_rows:
        meta = metas[row['path']]
        row.update(name=meta['name'], kind=meta['kind'], ids=meta['ids'],
                   root_path=roots.get(row['path'], row['path']),
                   root_ids=root_ids.get(row['path'], []), set_ids=meta['set_ids'])
        if row['path'] in incoming:
            row['incoming_sources'] = sorted({e['source'] for e in incoming[row['path']]})
            row['sharedness'] = 'equipment_graph_only_not_full_script_consumers'
        by_lane[row['lane']] += 1
        by_kind[meta['kind'] or Path(row['path']).suffix] += 1
        by_tag[row['tag']] += 1
    all_rows.sort(key=lambda r: (r['lane'], r['path'], r['line'], r['stat']))
    with (args.work / 'speed-candidates.jsonl').open('w', encoding='utf8') as out:
        for row in all_rows:
            out.write(json.dumps(row, ensure_ascii=False, separators=(',', ':')) + '\n')
    with (args.work / 'speed-candidates.tsv').open('w', encoding='utf-8-sig', newline='') as out:
        writer = csv.writer(out, delimiter='\t')
        writer.writerow(('lane', 'path', 'line', 'name', 'kind', 'stat', 'tag', 'context', 'target',
                         'percent_points', 'protection'))
        for row in all_rows:
            writer.writerow([row[k] if k not in ('context', 'percent_points') else
                             json.dumps(row[k], ensure_ascii=False)
                             for k in ('lane', 'path', 'line', 'name', 'kind', 'stat', 'tag', 'context',
                                       'target', 'percent_points', 'protection')])
    impact = []
    for file in MAIN_DESIGNS:
        config = load(file)
        for entry in config.get('roots', []):
            found = []
            for i, change in enumerate(entry.get('changes', [])):
                after = change.get('after', change.get('text', ''))
                if SPEED_RE.search(after) or re.search('(?:攻击|施放|移动)速度|三速', after):
                    found.append(dict(change_index=i, target_path=change.get('target_path', entry['root_path']),
                                      op=change['op'], after=after))
            if found:
                impact.append(dict(config=file.name, root_id=entry['root_id'],
                                   root_path=entry['root_path'], name=entry['name'], changes=found))
    dump(args.work / 'speed-config-impact.json', impact)
    dump(args.work / 'speed-reference-graph.json', edges)
    dump(args.work / 'speed-unresolved.json', dict(missing_sources=missing,
                                                  import_errors=import_errors))
    summary = dict(registered_equipment_ids=len(equipment), unique_equipment_paths=len(paths),
        registered_set_ids=len(set_info), unique_set_paths=len(sets),
        effective_equipment_root_paths=len(set(roots.values())),
        sources_read=counts['sources_read'], excluded_system_sources=counts['excluded_system_sources'],
        speed_source_files=len({r['path'] for r in all_rows}), speed_fragments=len(all_rows),
        by_lane=dict(by_lane), by_kind=dict(by_kind), by_tag=dict(by_tag),
        external_reference_edges=len(edges), missing_sources=len(missing), import_errors=len(import_errors),
        main_config_roots_with_speed_output=len(impact),
        elapsed_seconds=round(time.monotonic() - started, 3),
        boundary=['read-only inventory; no EQU/config/PVF writes',
                  'low amount is review ordering, not deletion approval',
                  'unconditional permanent speed is allowed',
                  'external incoming edges cover equipment graph only; shared payloads need full consumer lookup',
                  'APD arrays/modern ability fields/conversion tables remain unresolved unless their grammar is explicit'])
    dump(args.work / 'speed-summary.json', summary)
    print(json.dumps(summary, ensure_ascii=False), flush=True)


def guarded_source(root, rel):
    rel = norm(rel)
    if ':' in rel or rel.startswith('/') or any(p in ('', '.', '..') for p in rel.split('/')):
        raise ValueError('invalid relative source: ' + rel)
    file = root / 'script' / rel
    if not file.resolve().is_relative_to((root / 'script').resolve()):
        raise ValueError('source outside script: ' + rel)
    if file.suffix.lower() not in SOURCE_EXTENSIONS:
        raise ValueError('not an authorable script source: ' + rel)
    return file


def author(args):
    """No policy inference: exact manifest edits are the entire write authority."""
    manifest = load(args.manifest)
    if args.command == 'apply' and manifest.get('status') != 'ready':
        raise ValueError('apply requires reviewed manifest status=ready')
    grouped = defaultdict(list)
    for edit in manifest.get('edits', []):
        for required in ('path', 'before', 'after', 'reason', 'design_class'):
            if required not in edit:
                raise ValueError('missing edit field: ' + required)
        if not edit['before']:
            raise ValueError('empty replacement source')
        grouped[norm(edit['path'])].append(edit)
    pending, records = [], []
    skipped_absent = 0
    for rel, edits in grouped.items():
        file = guarded_source(args.root, rel)
        raw = file.read_bytes()
        text = raw.decode('utf-8-sig')
        newline = '\r\n' if '\r\n' in text else '\n'
        # Two edits may legitimately share one source string (basic/detail explain pairs).
        # Their result text is then expected once per edit, which the idempotency check
        # below needs in order to tell "already applied twice" from "ambiguous source".
        expected = Counter()
        for edit in edits:
            pairs = (norm(edit['before']).replace('\r\n', '\n').replace('\n', newline),
                     norm(edit['after']).replace('\r\n', '\n').replace('\n', newline))
            expected[pairs] += 1
        spans = []
        for edit in edits:
            # Manifest uses LF; preserve source newline habit at replacement.
            before = edit['before'].replace('\r\n', '\n').replace('\n', newline)
            after = edit['after'].replace('\r\n', '\n').replace('\n', newline)
            hits = [m.span() for m in re.finditer(re.escape(before), text)]
            occurrence = edit.get('occurrence')
            if not hits:
                # A reviewed edit already written by an earlier apply is a no-op.  A
                # deletion has no result text to look for, so absence is the evidence;
                # a rewrite has to show its result at least as often as it was authored.
                wanted = expected.get((norm(edit['before']).replace('\r\n', '\n').replace('\n', newline),
                                       norm(edit['after']).replace('\r\n', '\n').replace('\n', newline)), 1)
                if not after or text.count(after) >= wanted:
                    skipped_absent += 1
                    continue
                raise ValueError(rel + ': exact source is not unique; specify occurrence')
            if occurrence is None and len(hits) != 1:
                raise ValueError(rel + ': exact source is not unique; specify occurrence')
            if occurrence is not None and (occurrence < 1 or occurrence > len(hits)):
                raise ValueError(rel + ': occurrence source drift')
            start, stop = hits[(occurrence or 1) - 1]
            spans.append((start, stop, after, edit))
        spans.sort()
        if any(a[1] > b[0] for a, b in zip(spans, spans[1:])):
            raise ValueError(rel + ': overlapping edits')
        after = text
        for start, stop, replacement, edit in reversed(spans):
            after = after[:start] + replacement + after[stop:]
        result = (BOM if raw.startswith(BOM) else b'') + after.encode('utf8')
        if result != raw:
            pending.append((rel, file, raw, result))
            records.append(dict(path=rel, edits=edits))
    args.work.mkdir(parents=True, exist_ok=True)
    dump(args.work / 'speed-author-plan.json', records)
    (args.work / 'speed-author-paths.txt').write_text(''.join(r[0] + '\n' for r in pending), 'utf8')
    if args.command == 'apply' and pending:
        archive = args.work / 'speed-author-before.zip'
        # Targeted script text only. Never includes PVF, sk.dat or EXE copies.
        with zipfile.ZipFile(archive, 'a', zipfile.ZIP_DEFLATED) as out:
            old_names = set(out.namelist())
            for rel, _, raw, _ in pending:
                if rel not in old_names:
                    out.writestr(rel, raw)
        for rel, file, raw, _ in pending:
            if file.read_bytes() != raw:
                raise ValueError('source changed before write: ' + rel)
        for _, file, _, result in pending:
            file.write_bytes(result)
    print(json.dumps(dict(command=args.command, changed_files=len(pending),
                          explicit_edits=sum(len(x['edits']) for x in records),
                          already_applied=skipped_absent), ensure_ascii=False))


PRIMARY_TAGS = frozenset(('physical attack', 'magical attack', 'equipment physical attack',
    'equipment magical attack', 'separate attack', 'equipment physical defense',
    'equipment magical defense', 'add physical attack', 'add magical attack',
    'add physical defense', 'add magical defense', 'add separate attack',
    'add equipment physical attack', 'add equipment magical attack',
    'all elemental attack', 'fire attack', 'water attack', 'light attack', 'dark attack',
    'skill levelup', 'skill data up', 'appendage', 'passive object', 'restore',
    'increase damage', 'increase critical damage', 'add increase damage',
    'add increase critical damage', 'add absolute damage', 'all attack bonus rate',
    'skill attack bonus rate', 'hp max', 'mp max', 'hp regen speed', 'mp regen speed'))
CHINESE_SPEED = {'attack speed': r'攻击速度|攻速', 'cast speed': r'施放速度|释放速度|施速',
                 'move speed': r'移动速度|移速'}


def paired_tags(text):
    stack, pairs = [], {}
    for match in tag_tokens(text):
        if match[1].startswith('/'):
            for i in range(len(stack) - 1, -1, -1):
                if stack[i][1] == match[1][1:]:
                    opened = stack[i]
                    pairs[opened[0]] = (opened[1], match.end())
                    del stack[i:]
                    break
        else:
            stack.append((match.start(), match[1]))
    return pairs


CONDITIONAL = frozenset(('then', 'multiple then'))


def trivial_trigger(text, row, pairs):
    # piece set ability / level linear ability / buff option are containers, not
    # conditions: a direct field inside them is still a plain permanent stat.
    # Only then/multiple then blocks need the extra branch inspection below.
    if not any(p in CONDITIONAL for p in row['context']):
        return True
    if row['tag'] not in STAT or row['target'] not in ('myself', 'self'):
        return False
    prefix = text[:text.find(row['fragment'])]
    candidates = [(start, end) for start, (tag, end) in pairs.items()
                  if tag == 'if' and end <= len(prefix)]
    if not candidates:
        return False
    start, end = max(candidates, key=lambda x: x[1])
    between = text[end:len(prefix)]
    if '[then]' not in between:
        return False
    condition = text[start:end]
    tags = {m[1] for m in tag_tokens(condition)}
    if not tags <= {'if', '/if', 'time', 'stat change'} or 'time' not in tags:
        return False
    if 'stat change' in tags:
        body = simple_field(condition, 'stat change')
        if body.strip('`') != 'hp' or not re.search(r'\s>\s', condition.replace('`', '')):
            return False
    return True


def payload_speeds(edges, root, script):
    """Speed channels carried by appendage/object payloads a source references.

    A shared APD is not this round's write target, so prose that describes the
    payload it grants must not be pruned as if the equipment's own field text.
    """
    stats, paths = set(), set()
    for edge in edges or ():
        if edge.get('role') != 'producer':
            continue
        rel = norm(edge.get('target', ''))
        if not rel.endswith(('.apd', '.obj')) or rel in paths:
            continue
        file = script / rel
        if not file.is_file():
            continue
        paths.add(rel)
        try:
            text = file.read_text('utf-8-sig')
        except OSError:
            continue
        stats.update(SPEED_RE.findall(text))
    return stats


def policy_match(row, rule):
    ids = set(row.get('ids', [])) | set(row.get('root_ids', []))
    identity = bool(ids & set(rule.get('ids', [])) or
                    set(row.get('set_ids', [])) & set(rule.get('set_ids', [])))
    return identity and row['stat'] in rule.get('stats', [row['stat']]) and (
        'tags' not in rule or row['tag'] in rule['tags'])


def classify_row(row, source, primary, repeated, policy, pairs):
    if row['protection']:
        return 'P1', row['protection']
    system = scope_system(row.get('kind', ''), row['path'])
    if system:
        if system == 'title_name_system' and re.search(policy['speed_name_pattern'],
                                                       row.get('name', '')):
            return 'P2', '称号名称为速度定位，属独立配装来源但明确保留其速度供给'
        return 'X', system + '：本批范围外，独立配装来源保留自身速度供给'
    for rule in policy.get('explicit_protect', []):
        if policy_match(row, rule):
            return rule['class'], rule['reason']
    if row['shape'] == 'context_required' or row['target'] == 'unresolved':
        return 'U', '生产语法/目标未闭合；保留转换、比较、数组及其上下文'
    if row['kind'] == 'weapon' and row['stat'] in ('attack speed', 'cast speed'):
        return 'P1', '武器种类攻施档位需按既有类型系统识别，本批不删除其原生/附加面板'
    if not row['values'] or any(v <= 0 for v in row['values']):
        return 'P1', '非正值或混合成长，不清代价'
    for rule in policy.get('explicit_remove', []):
        if policy_match(row, rule):
            return rule['class'], rule['reason']
    if re.search(policy['nonordinary_name_pattern'], row['name']):
        return 'U', '测试/占位用途，不作为普通装备自动清理'
    if row['kind'] == '' or not row['path'].endswith('.equ'):
        return 'U', '外部载荷需确认全局消费者与数组单位'
    if re.search(policy['speed_name_pattern'], row['name']):
        return 'P2', '装备名称明确表达速度定位；小额亦不按附送清除'
    if max(row['percent_points']) >= 15:
        return 'P2', '集中高值速度保留；允许常驻，不强制机制化'
    if not primary:
        return 'U', '未识别出独立于速度的其他主收益，不能按低值直接清除'
    if not trivial_trigger(source, row, pairs):
        return 'U', '条件/动作速度需按实际用途处理，不因小额或长期覆盖清除'
    if repeated and row['stat'] in ('attack speed', 'cast speed', 'move speed'):
        return ('R3' if row['set_ids'] else 'R2'), '重复攻施模板；另有主收益：' + '、'.join(primary[:3])
    threshold = policy['low_percent_points'].get(row['stat'], -1)
    if all(0 < v <= threshold for v in row['percent_points']):
        return ('R3' if row['set_ids'] else 'R1'), '低值独立附送；另有主收益：' + '、'.join(primary[:3])
    return 'U', '中值且缺少已批准模板依据，保留原效果等待具体设计'


CLAUSE_SEP = re.compile(r'([，,；;。])')
LITERAL_NL = chr(92) + 'n'
LINE_SEP = re.compile(r'(\\\\n|\\r\\n|\\n|\r\n|\n|\r)')
# Only a real speed phrase starts a candidate clause.  Bare 移动/攻击 also appear in
# skill wording such as 移动次数/攻击次数, which must never be read as a speed grant.
SPEED_WORD = re.compile(r'攻击速度|攻速|施放速度|释放速度|施速|移动速度|移速|三速|'
                        r'(?:攻击|攻|施放|施|移动|移)\s*/\s*(?:攻击|攻|施放|施|移动|移)')
CLAUSE_NOISE = re.compile(r'攻击速度|攻速|施放速度|释放速度|施速|移动速度|移速|三速|'
                          r'以及|增加|提高|提升|获得|赋予|同时|额外|装备时|'
                          r'自身|所有|全部|效果|速度|的|和|与|及|会|将|可|'
                          r'攻|击|放|动|施|移|'
                          r'[\d.\s+\-/%％、,，;；。:：()（），\[\]＋]')


def speed_clause_stats(clause, removed, retained):
    """Decide whether one clause is exactly the removed speed grant and nothing else."""
    # Slash/顿号-joined lists such as 攻击/施放/移动速度 name several channels, so the
    # short-form words are unioned with whatever the labelled patterns already found.
    names = {stat for stat, pattern in CHINESE_SPEED.items() if re.search(pattern, clause)}
    if re.search(r'(?:攻击|攻|施放|施|移动|移)\s*/\s*(?:攻击|攻|施放|施|移动|移)', clause):
        # Slash-joined shorthand: 攻击/施放/移动速度+3%/5%/3% names three channels.
        names |= {stat for word, stat in [('攻击', 'attack speed'), ('攻', 'attack speed'),
                                          ('施放', 'cast speed'), ('施', 'cast speed'),
                                          ('移动', 'move speed'), ('移', 'move speed')]
                  if re.search(r'(?<![速度])' + word + r'(?![速度次数力])', clause)}
    if '三速' in clause:
        names = set(CHINESE_SPEED)
    values = {float(n) for n in re.findall(NUMBER, clause)}
    if not names or not values:
        return dudict()
    return dict(names=names, values=values,
        owns=all(any(stat == s and amount in values for s, amount in removed)
                 for stat in names),
        unambiguous=not any(s in names and v in values for s, v in retained),
        owns_all_numbers=all(any(v == amount and stat in names for stat, amount in removed)
                             for v in values),
        clean=not CLAUSE_NOISE.sub('', clause))


def dudict():
    return dict(names=set(), values=set(), owns=False, unambiguous=False,
                owns_all_numbers=False, clean=False)


def clause_spans(body):
    """Return [(start, stop)] per clause, plus the position after the last clause."""
    spans, pos = [], 0
    for part in CLAUSE_SEP.split(body):
        if CLAUSE_SEP.fullmatch(part):
            pos += len(part)
            continue
        spans.append((pos, pos + len(part)))
        pos += len(part)
    return spans


def prune_line(body, removed, retained):
    """Prune one physical line; return (text, deleted, pending) or None to refuse.

    Clauses split on ，；。 only, and each removal is a byte span that also takes the
    separator introducing it.  Every non-speed byte of the line therefore survives
    unchanged, including indentation, spacing and sentence-final punctuation.
    """
    spans = clause_spans(body)
    deleted, pending, cuts, dropped = [], [], [], []
    for k, (start, stop) in enumerate(spans):
        clause = body[start:stop].strip()
        if not SPEED_WORD.search(clause):
            continue
        info = speed_clause_stats(clause, removed, retained)
        if info['owns'] and info['unambiguous'] and info['owns_all_numbers'] and info['clean']:
            cuts.append((start, stop))
            deleted.append(clause)
            dropped.append(info)
        elif info['owns']:
            # The removed producers cover this clause, but a surviving grant of the same
            # amount exists or the wording is not a plain numeric statement.  Report it
            # instead of leaving a field/prose mismatch behind.
            pending.append(clause)
    if not cuts:
        return body, deleted, pending
    amounts = {v for info in dropped for v in info['values']}
    out = body
    for start, stop in reversed(cuts):
        # Also consume the separator before the clause so no ，/、 is left dangling.
        begin = start
        while begin > 0 and body[begin - 1] in '，,；;、':
            begin -= 1
        if begin == 0:
            # First clause of the line: give up the separator that followed it instead.
            while stop < len(body) and body[stop] in '，,；;、':
                stop += 1
        out = out[:begin] + out[stop:]
    # Refuse any rewrite that would still advertise a speed amount just removed, or
    # that leaves a bare condition or a clause ending in a conjunction.
    for start, stop in clause_spans(out):
        piece = out[start:stop].strip()
        if not piece:
            continue
        if SPEED_WORD.search(piece) and any(float(n) in amounts
                                            for n in re.findall(NUMBER, piece)):
            return None
        if piece.rstrip().endswith(('、', '，', '和', '及', '与', '以及', ' ')):
            return None
    # A line whose only remaining bytes are punctuation carried nothing but the removed
    # grant, so it is dropped whole instead of leaving a stray 。 or 、 behind.
    if not out.strip().strip(' \t，,；;。、'):
        return '', deleted, pending
    survivor = out.strip().strip('，,；;。、 ')
    if survivor and not re.search(NUMBER, survivor) and not re.search(NUMBER, body[:cuts[0][0]]):
        return None
    return out, deleted, pending


def prune_pure_speed_text(value, removed, retained):
    """Remove only complete, numeric, speed-only clauses with known producers.

    The value is processed one line at a time because DNF prose keeps one effect per
    line.  A line whose whole content was the removed grant is dropped together with
    its own line break, so no empty line is introduced.  A line that cannot be
    rewritten truthfully keeps its original wording and contributes unresolved text,
    so the caller never writes a half-true description.
    """
    parts = LINE_SEP.split(value)
    bodies, seps = parts[0::2], parts[1::2]
    deleted, pending = [], []
    rewritten = {}
    for i, body in enumerate(bodies):
        result = prune_line(body, removed, retained)
        if result is None:
            if body.strip():
                pending.append(body.strip())
            continue
        text, gone, wait = result
        deleted.extend(gone)
        pending.extend(wait)
        if gone:
            rewritten[i] = text
    if not rewritten:
        return value, [], pending
    out = []
    for i, body in enumerate(bodies):
        body = rewritten.get(i, body)
        out.append(body)
        if i < len(seps):
            sep = seps[i]
            # A line emptied by the cleanup also gives up its own break, unless that
            # would join two lines that both still carry text.
            if not body.strip() and i in rewritten:
                previous = ''.join(out[:-1]).rstrip()
                following = bodies[i + 1].strip() if i + 1 < len(bodies) else ''
                out.pop()
                if previous.endswith(sep) or not following:
                    continue
            out.append(sep)
    result = ''.join(out)
    # Refuse results that would still advertise a removed amount or leave broken syntax.
    if re.search(r'[，、；,][ \t]*[)）]', result):
        return value, [], pending + sorted(set(deleted))
    # Removing whole lines leaves the blank separators that framed them; collapse the
    # resulting empty run so the tooltip keeps its original paragraph rhythm.
    result = re.sub(r'(?:\\n){3,}', lambda _m: LITERAL_NL * 2, result)
    if re.search(r'[，、；][ \t]*(?=(?:\\n|\n|$))', result):
        return value, [], pending + sorted(set(deleted))
    return result, deleted, pending


def span_edit(path, source, start, stop, after, reason, design_class):
    before = source[start:stop]
    hits = [m.start() for m in re.finditer(re.escape(before), source)]
    return dict(path=path, before=before, after=after, reason=reason,
                design_class=design_class, occurrence=hits.index(start) + 1)


def propose(args):
    """Author a complete pending-review batch using policy and source semantics."""
    policy = load(args.policy)
    grouped = defaultdict(list)
    with (args.work / 'speed-candidates.jsonl').open(encoding='utf8') as inp:
        for line in inp:
            row = json.loads(line)
            grouped[row['path']].append(row)
    source = (args.root / 'script/etc/localworldequipment.cos').read_text('utf-8-sig')
    world = json.loads(source[source.index('`') + 1:source.rindex('`')])
    active = {e['id'] for e in world['equipment'] if e.get('global') or e.get('common')}
    # Referenced APD/OBJ payload channels are NOT this round's write targets; prose
    # describing them must not be pruned when the same amounts also exist as fields.
    graph = load(args.work / 'speed-reference-graph.json')
    by_source = defaultdict(list)
    for edge in graph:
        by_source[norm(edge['source'])].append(edge)
    script_root = args.root / 'script'
    classes, active_classes, decisions, edits, ready_files, text_pending = Counter(), Counter(), [], [], [], []
    prose_kept = []
    for path, rows in grouped.items():
        text = (args.root / 'script' / path).read_text('utf-8-sig')
        sects = sections(text)
        pairs = paired_tags(text)
        primary = sorted({s['tag'] for s in sects if s['tag'] in PRIMARY_TAGS and
                          'buff option' not in {p[0] for p in s['parents']}})
        produced = payload_speeds(by_source.get(norm(path)), args.root, script_root)
        for row in rows:
            row['producer_speeds'] = sorted(produced)
        panel = defaultdict(list)
        for row in rows:
            if (not row['context'] or trivial_trigger(text, row, pairs)) and row['values']:
                panel[row['stat']].extend(row['values'])
        repeated = any(a in panel['attack speed'] and c in panel['cast speed']
                       for a, c in policy['repeated_panel_pairs'])
        selected = []
        for row in rows:
            verdict, reason = classify_row(row, text, primary, repeated, policy, pairs)
            row['design_class'] = verdict
            row['reason'] = reason
            classes[verdict] += 1
            is_active = bool((set(row.get('ids', [])) | set(row.get('root_ids', []))) & active)
            if is_active:
                active_classes[verdict] += 1
            decisions.append({k: row[k] for k in ('key', 'path', 'line', 'name', 'ids', 'set_ids',
                'stat', 'tag', 'percent_points', 'context', 'design_class', 'reason') } | {'active': is_active})
            if verdict.startswith('R'):
                selected.append(row)
        if not selected:
            continue
        local_edits, removed_spans = [], []
        for row in selected:
            hits = [m.start() for m in re.finditer(re.escape(row['fragment']), text)]
            start = next((p for p in hits if text.count('\n', 0, p) + 1 == row['line']), None)
            if start is None:
                raise ValueError('candidate source drift: ' + row['key'])
            removed_spans.append((start, start + len(row['fragment']), row))
        # Collapse a now empty trivial periodic branch, while retaining any
        # unrelated action, resource charge, appendage or marker in a shared then.
        consumed = set()
        for then_start, (tag, then_end) in sorted(pairs.items()):
            if tag not in ('then', 'multiple then'):
                continue
            members = [(a, b, r) for a, b, r in removed_spans if then_start < a < then_end]
            if not members:
                continue
            remaining = [s for s in sects if then_start < s['start'] < then_end and
                         not any(a <= s['start'] < b for a, b, _ in members) and
                         s['tag'] not in ('target', 'duration', 'equipment duration', 'probability')]
            before_if = [(a, e) for a, (t, e) in pairs.items() if t == 'if' and e <= then_start
                         and not text[e:then_start].strip()]
            if not remaining and before_if and all(trivial_trigger(text, r, pairs) for _, _, r in members):
                if_start, _ = max(before_if, key=lambda x: x[1])
                local_edits.append(span_edit(path, text, if_start, then_end, '',
                    '仅剩被批准速度的空周期分支；无资源/标记/其他动作', members[0][2]['design_class']))
                consumed.update(a for a, _, _ in members)
        for start, stop, row in removed_spans:
            if start not in consumed:
                local_edits.append(span_edit(path, text, start, stop, '', row['reason'], row['design_class']))
        # A referenced APD/OBJ payload is not this round's write target, so prose that
        # describes its speed effect must survive the field-level cleanup.
        payload_kept = sorted(produced)
        removed = {(row['stat'], v) for row in selected for v in row['percent_points']
                   if row['stat'] not in produced}
        retained = {(row['stat'], v) for row in rows if row not in selected for v in row['percent_points']}
        pending = []
        for match in QUOTED.finditer(text):
            previous = next((s for s in reversed(sects) if s['body_start'] <= match.start()), None)
            if not previous or previous['tag'] not in PROSE - {'name', 'name2', 'flavor text'}:
                continue
            value = match[0][1:-1]
            after, deleted, unresolved = prune_pure_speed_text(value, removed, retained)
            pending.extend(unresolved)
            if deleted:
                local_edits.append(span_edit(path, text, match.start(), match.end(), '`' + after + '`',
                    '只去已删除生产者对应的纯速度子句；其余原文保持', selected[0]['design_class']))
        if payload_kept:
            prose_kept.append(dict(path=path, payload_speeds=payload_kept,
                                    edits=len(local_edits)))
        if pending:
            text_pending.append(dict(path=path, clauses=sorted(set(pending)),
                                     speed_fragments=len(selected), proposed_edits=local_edits))
        else:
            edits.extend(local_edits)
            ready_files.append(path)
    manifest = dict(schema=1, status='pending_review', policy_version=policy['version'],
        source='current registered equipment/set text; no amount-only or permanent-only deletion',
        edits=edits, text_pending=text_pending, prose_kept=prose_kept,
        boundary='Candidate ready batch only; formal game data remains unchanged until independent review and root approval')
    dump(args.work / 'speed-ready-manifest.json', manifest)
    with (args.work / 'speed-decisions.jsonl').open('w', encoding='utf8') as out:
        for row in decisions:
            out.write(json.dumps(row, ensure_ascii=False, separators=(',', ':')) + '\n')
    summary = dict(classified_fragments=len(decisions), by_class=dict(classes),
        active_fragments=sum(active_classes.values()), active_by_class=dict(active_classes),
        in_scope_fragments=sum(v for k, v in classes.items() if k != 'X'),
        in_scope_by_class={k: v for k, v in classes.items() if k != 'X'},
        ready_candidate_files=len(ready_files), ready_candidate_edits=len(edits),
        text_pending_files=len(text_pending),
        prose_kept_for_payload_files=len(prose_kept),
        boundary='R1/R2/R3 are generated review candidates, not applied changes')
    dump(args.work / 'speed-proposal-summary.json', summary)
    print(json.dumps(summary, ensure_ascii=False), flush=True)


def render_policy_tail(relative, text, policy_path=None):
    """Domain generators call this before serialization; draft policy is inert.

    Signed fields accept only inspected current/old-generator amount variants.
    Missing removed fields are already complete.  Unexpected amounts or changed
    ancestry stop this target, so a domain generator cannot silently revive it.
    No old full-root before image is replayed over a current domain result.
    """
    policy = load(Path(policy_path) if policy_path else HERE / 'speed-policy.json')
    tail = policy.get('generator_tail', {})
    if policy.get('status') != 'ready' or tail.get('status') != 'ready':
        return text
    pending = []
    meta = source_meta(norm(relative), text)
    for rule in tail.get('signed_transforms', []):
        if norm(rule['path']) != norm(relative):
            continue
        if rule['kind'] == 'fragment':
            variants = [v for v in rule['before_variants'] if v in text]
            if variants:
                if len(variants) != 1 or text.count(variants[0]) != 1:
                    raise ValueError(relative + ': signed fragment is no longer unique')
                pending.append((text.index(variants[0]), text.index(variants[0]) + len(variants[0]), rule['after']))
            elif rule['after'] and rule['after'] in text:
                continue
            elif not rule['after'] and rule.get('absence_is_complete'):
                continue
            else:
                raise ValueError(relative + ': signed fragment/context changed')
        elif rule['kind'] == 'native_speed':
            selector = rule['selector']
            all_fields = [r for r in speed_rows(text, meta) if r['tag'] == selector['tag']
                          and r['stat'] == selector['stat']]
            matches = [r for r in all_fields if r['context'] == selector['context']]
            if not matches and rule['action'] == 'remove' and not all_fields:
                continue
            if len(matches) != 1:
                raise ValueError(relative + ': signed speed context/occurrence changed')
            row = matches[0]
            if row['values'] not in rule['accepted_values']:
                raise ValueError(relative + ': unsigned speed amount ' + repr(row['values']))
            if rule['action'] == 'keep':
                # keep is a signed assertion, not a rewrite: the value must already match
                # what the design says it should be, and nothing is written.
                continue
            if rule['action'] not in ('remove', 'replace'):
                raise ValueError('unknown signed speed action: ' + repr(rule['action']))
            if rule['action'] == 'replace':
                target = re.findall(NUMBER, rule['after'])
                if target and [float(v) for v in target] == row['values']:
                    continue
            start = next(m.start() for m in re.finditer(re.escape(row['fragment']), text)
                         if text.count('\n', 0, m.start()) + 1 == row['line'])
            pending.append((start, start + len(row['fragment']), '' if rule['action'] == 'remove' else rule['after']))
        else:
            raise ValueError('unknown signed speed transform kind')
    pending.sort()
    if any(a[1] > b[0] for a, b in zip(pending, pending[1:])):
        raise ValueError(relative + ': overlapping signed transforms')
    for start, stop, replacement in reversed(pending):
        text = text[:start] + replacement + text[stop:]
    return text


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest='command', required=True)
    for command in ('scan', 'propose', 'plan', 'apply'):
        child = sub.add_parser(command)
        child.add_argument('--root', type=Path, required=True)
        child.add_argument('--work', type=Path, required=True)
        if command in ('plan', 'apply'):
            child.add_argument('--manifest', type=Path, required=True)
        if command == 'propose':
            child.add_argument('--policy', type=Path, default=HERE / 'speed-policy.json')
    args = parser.parse_args()
    if args.command == 'scan':
        scan(args)
    elif args.command == 'propose':
        propose(args)
    else:
        author(args)


if __name__ == '__main__':
    main()
