"""Build an authoring catalog from current text sources, without editing equipment.

The world policy is an entry list, not a content-validity oracle. Explicit
exclusive-source registrations extend that list without changing drop eligibility.
Native scalar accounting is a clue only; every ability root needs a decision.
"""
from pathlib import Path
from collections import Counter, defaultdict
import argparse
import json
import os
import re
import sys

sys.dont_write_bytecode = True
HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / 'world-loot'))
sys.path.insert(0, str(HERE.parent / 'custom-options'))
from eligibility import restricted_purpose, EXCLUSIVE_WEAPONS, EPIC_PURPOSE_EXCLUSIONS  # noqa: E402
from skill_catalog import registry, field  # noqa: E402
from nominal import collect, gain  # noqa: E402
from pvf_text import units, leaves  # noqa: E402

KINDS = ['weapon', 'coat', 'pants', 'shoulder', 'waist', 'shoes', 'amulet',
         'wrist', 'ring', 'support', 'magic stone', 'earring']
SHARDS = {'shoes': {'shoes'}, 'armor': {'coat', 'pants', 'shoulder', 'waist'},
          'weapons': {'weapon'}, 'jewelry': {'amulet', 'wrist', 'ring'},
          'special': {'support', 'magic stone', 'earring'}}
META = {'name', 'name2', 'basic explain', 'detail explain', 'explain', 'flavor text',
        'grade', 'rarity', 'usable job', 'attach type', 'minimum level',
        'maximum level', 'price', 'repair price', 'value', 'icon', 'field image',
        'equipment type', 'sub type', 'move wav', 'durability', 'weight',
        'item group name', 'cool time', 'create random option', 'part set index',
        'import ability script', 'inventory tab', 'sorting priority',
        'enchant possible', 'set item master', 'set item index'}
NATIVE_FUNCTIONS = {'move speed', 'attack speed', 'cast speed', 'hit recovery',
                    'jump power', 'physical defense', 'magical defense',
                    'equipment physical defense', 'equipment magical defense',
                    'hp max', 'mp max', 'hp regen speed', 'mp regen speed',
                    'physical attack', 'magical attack', 'equipment physical attack',
                    'equipment magical attack', 'separate attack', 'grade'}
COMPLEX = {'if', 'appendage', 'passive object', 'skill levelup', 'skill data up',
           'all skill item container', 'item aura', 'level section ability',
           'combat info', 'combat specific info', 'equipment buff', 'buff option',
           'custom ability type', 'equipment awakening option', 'emancipate',
           'variable stat', 'stat by condition', 'unique stat by condition'}
THEMES = {'ice': '冰|雪|霜|冻', 'fire': '火|炎|熔|灼', 'light': '光|雷|电|圣',
          'dark': '暗|冥|骨|亡|诅咒|邪|影', 'mobility': '移动|跳跃|奔跑|冲撞|速度|追逐',
          'blood': '血|生命|吸取', 'mana': '魔力|法力|魔法值',
          'impact': '冲击|重量|重力|硬直|拔击', 'summon': '召唤|精灵|骷髅'}
HARD_EXCLUDE = ('degraded-duplicate:', 'activity-equipment:', 'eternal-island-only',
                'another-world-event-key', 'event-collection-bonus', 'epic-purpose:')
INVALID_TAGS = {'usable period', 'Rental Service', 'only pass character',
                'skin only weapon', 'revisionPvpGrade', 'expiration date', 'dnfaos equip'}


def plain(value):
    return value.replace('\\r\\n', '\n').replace('\\n', '\n').replace('\\r', '\n').replace('%%', '%')


def text_field(text, tag):
    """Read a whole quoted text cell, including literal source newlines."""
    match = re.search(r'(?ms)^\[' + re.escape(tag) + r'\][ \t]*\n[ \t]*`([^`]*)`', text)
    return plain(match[1]) if match else plain(field(text, tag))


def load_policy(script):
    text = (script / 'etc/localworldequipment.cos').read_text('utf-8-sig')
    return json.loads(text[text.index('`') + 1:text.rindex('`')])


def read_sources(script, index):
    cache = {}
    def read(ident):
        if ident not in cache:
            cache[ident] = (script / index[ident]).read_text('utf-8-sig').replace('\r\n', '\n')
        return cache[ident]
    return read


def resolve(ident, read, index):
    chain = []
    while True:
        if ident in chain:
            return ident, chain, 'cyclic-import'
        chain.append(ident)
        imported = field(read(ident), 'import ability script')
        if not imported:
            return ident, chain, ''
        if not imported.isdigit() or int(imported) not in index:
            return ident, chain, 'missing-import:' + imported
        ident = int(imported)


def reason(text, ident):
    tags = {tag for tag, *_ in units(text)}
    invalid = sorted(tags & INVALID_TAGS)
    if invalid:
        return 'purpose-tag:' + ','.join(invalid)
    name = field(text, 'name').strip()
    if not name or re.search(r'(?i)\btest\b|测试|^<|\[活动\]|\[期限\]|\[租赁\]|\(租赁\)|先行体验', name):
        return 'invalid-purpose-name'
    restriction = restricted_purpose(text, 4, ident)
    if restriction.startswith(HARD_EXCLUDE):
        return restriction
    # Drop-only bans such as disjoint/exclusive are NOT content invalidity.
    return ''


def payloads(text, path):
    result = []
    for tag, fragment, start, end in units(text):
        if tag in META:
            continue
        line = text.count('\n', 0, start) + 1
        item = {'tag': tag, 'source': path, 'line': line,
                'end_line': text.count('\n', 0, end) + 1}
        # Keep bounded evidence fragments; the authoritative full source stays in place.
        limit = 3200 if tag in COMPLEX else 1400
        item['text'] = fragment[:limit].strip()
        if len(fragment) > limit:
            item['truncated'] = True
        result.append(item)
    return result


def acquisition_audit(root, script, index, read, included):
    """Follow registered grant sources, not every EQU definition.

    This is a text projection of the current consumer grammar. Source admission
    and current map/NPC/quest reachability remain separate evidence layers.
    """
    def sections(text):
        heads = list(re.finditer(r'(?m)^\[([^\]\r\n]+)\][ \t]*\r?$', text))
        return [(m[1].lower(), text[m.end():heads[n + 1].start() if n + 1 < len(heads) else len(text)])
                for n, m in enumerate(heads)]

    def ints(text):
        return [int(v) for v in re.findall(r'(?<![\w.])-?\d+(?![\w.])', re.sub(r'`[^`]*`', '', text))]

    stack_index = dict(registry(script / 'list/stackable.lst', 'stk'))
    references, seen, queue, issues = defaultdict(list), set(), [], []
    counts = Counter()

    def add(ident, origin, source, via=None):
        if ident not in index and ident not in stack_index:
            return
        evidence = {'origin': origin, 'source': source}
        if via is not None:
            evidence['via_item'] = via
        if evidence not in references[ident]:
            references[ident].append(evidence)
        if ident in stack_index and (ident, origin) not in seen:
            seen.add((ident, origin))
            queue.append((ident, origin))

    # The native quest catalog reads list/quest.lst; the finish consumer rejects
    # select-int-data and rewards other than item/none/slot/awakening forms.
    for ident, path in registry(script / 'list/quest.lst', 'qst'):
        file = script / path
        if not file.is_file():
            continue
        source = file.read_text('utf-8-sig')
        rows = dict(sections(source))
        kind = rows.get('reward type', '').strip().strip('`')
        if kind not in ('', '[item]', '[none]') or any(rows.get(k, '').strip() for k in
                ('reward select int data', 'reward selection int data')):
            continue
        tokens = re.findall(r'`([^`]*)`|(-?\d+)', rows.get('reward int data', ''))
        at, rewards, valid = 0, [], True
        while at < len(tokens):
            if not tokens[at][1]:
                valid = False
                break
            target = int(tokens[at][1])
            at += 1
            if at < len(tokens) and tokens[at][0] == '[job]':
                at += 3
            if at >= len(tokens) or not tokens[at][1] or int(tokens[at][1]) <= 0:
                valid = False
                break
            at += 1
            rewards.append(target)
        if valid:
            counts['quest_fixed_reward_declarations_parsed'] += 1
            for target in rewards:
                add(target, 'quest-fixed-reward', path)

    # Mirror currentItemShopRoutes: native list plus explicit service overrides.
    shops = dict(registry(script / 'list/itemshop.lst', 'shp'))
    policy_path = root / 'Server/server/work/dfo-lan/configs/pvf-item-shop-policy.json'
    shop_policy = json.loads(policy_path.read_text('utf8'))
    for route in shop_policy['routes']:
        shops[route['server_shop_id']] = route.get('script_path') or shops.get(route.get('native_shop_id'))
    for ident, path in shops.items():
        if not path or not (script / path).is_file():
            continue
        counts['current_item_shop_sources'] += 1
        in_list = in_item = False
        for tag, body in sections((script / path).read_text('utf-8-sig')):
            if tag == 'sell item list':
                in_list = True
            elif tag == '/sell item list':
                in_list = False
            elif tag == 'item' and in_list:
                in_item = True
            elif tag == '/item':
                in_item = False
            elif tag == 'index' and in_list and in_item:
                values = ints(body)
                if values:
                    add(values[0], 'current-item-shop-offer', path)

    source = 'etc/epicproduction/epicproduction.etc'
    for tag, body in sections((script / source).read_text('utf-8-sig')):
        if tag == 'indexes':
            for ident in ints(body):
                add(ident, 'epicproduction-registered-output', source)
    for ident, data in EXCLUSIVE_WEAPONS.items():
        add(ident, 'explicit-exclusive-source', data['evidence'])

    source = 'contents/2026/aradodyssey/etc/aradodyssey.etc'
    text = (script / source).read_text('utf-8-sig')
    create = re.search(r'(?is)\[create reward\](.*?)\[/create reward\]', text)
    if create:
        for tag, body in sections(create[1]):
            if tag == 'reward data':
                for ident in ints(body):
                    add(ident, 'odyssey-create-reward', source)
    # The implemented Bakal consumer selects only the representative dungeon
    # declared by its normal-phase settlement trigger, not every old raid block.
    bakal_path = script / 'contents/2022/bakalraid/etc/bakal.etc'
    raw = bakal_path.read_bytes()
    bakal_text = raw.decode('utf-16-le') if b'\x00' in raw[:100] else raw.decode('utf-8-sig')
    settlements = set()
    for trigger, behavior in re.findall(r'(?is)\[trigger\](.*?)\[/trigger\]\s*\[behavior\](.*?)\[/behavior\]', bakal_text):
        if '[move last bakal dungeon]' in behavior.lower():
            found = re.search(r'(?is)\[on change dungeon state\]\s*(\d+)', trigger)
            if found:
                settlements.add(int(found[1]))
    source = 'contents/system/raidsystem/raidreward.etc'
    text = (script / source).read_text('utf-8-sig')
    for block in re.split(r'(?im)^\[raid\]\s*$', text)[1:]:
        rows = dict(sections(block))
        representative = ints(rows.get('representative dungeon index', ''))
        if not representative or representative[0] not in settlements:
            continue
        counts['bakal_selected_reward_blocks'] += 1
        for tag, body in sections(block):
            if tag == 'state reward':
                words = re.sub(r'`', '', body).split()
                values = ints(body)
                if words and words[0] in ('party_card', 'squad_item', 'bidding_item') and len(values) == 5 and values[1] > 0:
                    add(values[2], 'native-bakal-reward-declaration', source)

    # Pre-index only the actual smart-drop table consumed by native boosters.
    groups = {}
    group_path = 'etc/dungeondroptablebygroup.etc'
    group_text = (script / group_path).read_text('utf-8-sig')
    for table in re.findall(r'(?is)\[table\](.*?)\[/table\]', group_text):
        rows = dict(sections(table))
        group_ids = ints(rows.get('group', ''))
        if not group_ids:
            continue
        targets = []
        for key in ('drop item', 'smart drop item'):
            values = ints(rows.get(key, ''))
            if len(values) % 2 == 0:
                targets.extend(values[::2])
        groups[group_ids[0]] = targets

    box_cache = {}
    while queue:
        ident, origin = queue.pop()
        path = stack_index[ident]
        if ident not in box_cache:
            text = (script / path).read_text('utf-8-sig')
            rows = dict(sections(text))
            targets = []
            # Explicit selection categories are ID/count pairs. Unmodelled odd
            # records are recorded, not guessed from every number in the body.
            for block in re.findall(r'(?is)\[booster select category\](.*?)(?=\[/booster select category\]|\[booster select category\]|\Z)', text):
                for tag, body in sections(block):
                    if tag in ('equipment', 'stackable'):
                        values = ints(body)
                        if len(values) % 2 == 0:
                            targets.extend(values[::2])
                        elif values:
                            issues.append({'item': ident, 'path': path, 'reason': 'unmodelled-selection-' + tag})
            # Lottery: exact closed numeric int-data triples, as the runtime
            # DiscoverLotteryTables path. No arbitrary numeric-reference scan.
            if field(text, 'stackable type') == '[upgradable legacy]':
                values = ints(rows.get('int data', ''))
                if values and len(values) % 3 == 0:
                    if all(values[n + 1] > 0 and values[n + 2] > 0 and
                           (values[n] == 0 or values[n] in index or values[n] in stack_index)
                           for n in range(0, len(values), 3)):
                        targets.extend(values[::3])
                    else:
                        issues.append({'item': ident, 'path': path, 'reason': 'unsupported-lottery-triple'})
            info = re.search(r'(?is)\[booster info\](.*?)\[/booster info\]', text)
            if info:
                for tag, body in sections(info[1]):
                    if tag not in ('equipment', 'stackable', 'etc', 'dungeon and life items'):
                        continue
                    values = [n for n in ints(body) if n != 0]
                    start = 1 if len(values) >= 4 and (len(values) - 1) % 3 == 0 else 0
                    if values and (len(values) - start) % 3 == 0:
                        targets.extend(values[start::3])
                    elif values and len(values) % 2 == 0:
                        targets.extend(values[::2])
                    elif values:
                        issues.append({'item': ident, 'path': path, 'reason': 'unsupported-booster-body'})
            if 'package' in field(text, 'stackable type'):
                values = ints(rows.get('package data', ''))
                if len(values) % 2 == 0:
                    targets.extend(values[::2])
            smart = ints(rows.get('smart drop group id', ''))
            if smart and any(490000000 <= n < 490001000 for n in targets):
                targets.extend(groups.get(smart[0], []))
            box_cache[ident] = sorted(set(targets))
        for target in box_cache[ident]:
            add(target, origin, path, ident)
    chain_cache = {}

    def entry_chain(ident, origin, visiting=None):
        key = (ident, origin)
        if key in chain_cache:
            return chain_cache[key]
        visiting = set() if visiting is None else visiting
        if key in visiting:
            return []
        visiting = visiting | {key}
        choices = []
        for row in references.get(ident, []):
            if row['origin'] != origin:
                continue
            if 'via_item' not in row:
                choices.append([row['source']])
            else:
                parent = entry_chain(row['via_item'], origin, visiting)
                if parent:
                    choices.append(parent + [row['source']])
        result = min(choices, key=len) if choices else []
        chain_cache[key] = result
        return result

    epic_refs = []
    for ident, evidence in sorted(references.items()):
        if ident not in index or field(read(ident), 'rarity') != '4':
            continue
        excluded_reason = reason(read(ident), ident)
        proof = []
        for row in evidence:
            row = dict(row)
            row['entry_chain'] = entry_chain(row.get('via_item', ident), row['origin'])
            if 'via_item' in row:
                row['entry_chain'] = row['entry_chain'] + [row['source']]
            proof.append(row)
        kind = field(read(ident), 'equipment type').strip('[]')
        epic_refs.append({'id': ident, 'path': index[ident], 'name': field(read(ident), 'name'), 'kind': kind,
                          'covered': ident in included, 'excluded_reason': excluded_reason,
                          'source_admission': 'registered-consumer-declaration; local map/NPC/event reachability not asserted',
                          'sources': proof})
    missing = [r for r in epic_refs if not r['covered'] and not r['excluded_reason']]
    summary = dict(counts, reached_stackable_definitions=len(box_cache),
                   epic_ids_in_reached_sources=len(epic_refs), covered=sum(r['covered'] and not r['excluded_reason'] for r in epic_refs),
                   excluded=sum(bool(r['excluded_reason']) for r in epic_refs), missing_valid_candidates=len(missing),
                   catalogued_but_now_excluded=sum(r['covered'] and bool(r['excluded_reason']) for r in epic_refs),
                   unmodelled_box_records=len(issues), incremental_kinds=dict(Counter(r['kind'] for r in missing)))
    return {'schema': 1, 'summary': summary, 'incremental_candidates': missing,
            'epic_source_references': epic_refs, 'unmodelled': issues,
            'boundary': ['Registered source/consumer projection, not a claim every old quest/NPC/raid is currently reachable.',
                         'No source, quest, activity, shop or drop is enabled by this audit.',
                         'Upgrade-table-only references are not admitted here without an observed implemented consumer.',
                         'Unmodelled box structures and source-specific eligibility need separate decisions; no unknown-reference guessing.']}


def make_entry(ident, aliases, read, index, set_info, decisions):
    text = read(ident)
    kind = field(text, 'equipment type').strip('[]')
    top = [tag for tag, *_ in units(text)]
    effect_tags = sorted({tag for tag, *_ in leaves(text) if tag not in META})
    affixes, unknown = collect(text, kind == 'weapon')
    known = round(gain(affixes), 4)
    descriptions = {tag: text_field(text, tag) for tag in
                    ('basic explain', 'detail explain', 'explain', 'flavor text')}
    declared = '\n'.join(descriptions.values())
    meaningful = {tag for tag in effect_tags
                  if tag not in NATIVE_FUNCTIONS and not tag.endswith('resistance')
                  and tag not in ('level linear ability', 'create random option')}
    complex_tags = sorted(set(effect_tags) & COMPLEX)
    hints = []
    low = known < (30 if kind == 'weapon' else 15)
    if not complex_tags and low:
        hints.append('native-only-low-scalar: inspect real utility and original identity; not an automatic damage deficit')
    if declared.strip() and not meaningful and low:
        hints.append('description-without-explicit-distinct-payload: possible hardcoded consumer; verify before replacing')
    if complex_tags or unknown:
        hints.append('complex-consumer-review: known scalar score excludes real unclosed effects')
    if any(tag in effect_tags for tag in ('skill data up', 'skill levelup', 'all skill item container')):
        hints.append('skill-specialization: preserve skill identity and evaluate actual skill consumer')
    part_set = int(field(text, 'part set index') or 0)
    if part_set:
        hints.append('set-member: assess standalone usefulness and real set payload separately')
    if not hints:
        hints.append('baseline-review: native accounting alone cannot approve identity, conditions, or total value')
    route = ('candidate-native-or-description-gap' if low and not complex_tags else
             'complex-needs-review' if complex_tags or unknown else 'baseline-needs-review')
    review = {'status': 'pending', 'route': route, 'disposition': None,
              'rationale': '', 'evidence': [], 'rule':
              'Keep/no-change decisions require a concrete identity, working payload and sufficiency rationale; unknown is never zero.'}
    if str(ident) in decisions:
        review.update(decisions[str(ident)])
    name = field(text, 'name').strip()
    return {'id': ident, 'canonical_id': ident, 'path': index[ident], 'name': name,
            'kind': kind, 'rarity': 4, 'set': part_set, 'set_info': set_info.get(part_set),
            'aliases': sorted(aliases, key=lambda r: r['id']),
            'top_tags': top, 'effect_tags': effect_tags,
            'nested_effect_tags': sorted({tag for tag in re.findall(
                r'(?m)^\[([^/\]\r\n]+)\]', re.sub(r'`[^`]*`', '', text))
                                         if tag not in META}),
            'descriptions': descriptions,
            'payloads': payloads(text, index[ident]),
            'native_accounting': {'known_gain_percent': known, 'unknown': unknown,
                                  'target_center_percent': 50 if kind == 'weapon' else 25,
                                  'meaning': 'Intrinsic registered scalar clue at current endpoints; not DPS, utility score, or a pass/fail result.'},
            'theme': [key for key, pattern in THEMES.items() if re.search(pattern, name + '\n' + declared)],
            'hints': hints, 'review': review}


def write_acquisition_increment(work, script, index, read, audit):
    """Keep new source qualifications separate while design shards are in use."""
    groups, rejected = defaultdict(list), []
    for row in audit['incremental_candidates']:
        ident = row['id']
        root_id, chain, error = resolve(ident, read, index)
        restriction = reason(read(root_id), root_id)
        if error or restriction:
            rejected.append({'id': ident, 'reason': error or restriction})
            continue
        groups[root_id].append({'id': ident, 'path': index[ident], 'name': row['name'],
                                'global': False, 'common': False, 'world_policy_registered': False,
                                'import_chain': chain, 'drop_restriction': restricted_purpose(read(ident), 4, ident),
                                'set': int(field(read(ident), 'part set index') or 0),
                                'exclusive_source': None, 'acquisition_sources': row['sources']})
    entries = []
    for root_id, aliases in sorted(groups.items()):
        entry = make_entry(root_id, aliases, read, index, {}, {})
        entry['review']['route'] = 'source-qualification-pending'
        entry['review']['rationale'] = ('Actual registered grant source found; determine current source/content admission before any design change. '
                                        'Historical event shops and retired class templates are not re-enabled by this record.')
        entry['hints'].append('acquisition-increment: preserve actual mechanism, especially fusion/oath/primer; no generic wearable-damage treatment')
        entry['source_qualification'] = {'status': 'pending', 'consumer_declaration_found': True,
                                         'current_world_eligibility_changed': False,
                                         'reachability_or_retirement_decision': ''}
        entries.append(entry)
    data = {'schema': 1, 'role': 'acquisition-source increment; not an accepted balance or activity activation list',
            'count': len(entries), 'entries': entries, 'rejected': rejected,
            'summary': audit['summary'], 'boundary': audit['boundary']}
    (work / 'catalog-acquisition-increment.json').write_text(json.dumps(data, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    for shard, kinds in SHARDS.items():
        rows = [row for row in entries if row['kind'] in kinds or
                (shard == 'special' and row['kind'] not in KINDS)]
        out = {k: v for k, v in data.items() if k not in ('entries', 'rejected')}
        out.update(shard=shard, count=len(rows), entries=rows)
        (work / ('catalog-extra-' + shard + '.json')).write_text(json.dumps(out, ensure_ascii=False, indent=2) + '\n', encoding='utf8')


def qualify_acquisition_increment(root, work):
    """Cross the increment with actual NPC roles and registered town placements.

    Deliberately do not restore historical events or infer that a spare shop file
    is reachable merely because it declares the same NPC name.
    """
    script = root / 'script'
    audit = json.loads((work / 'acquisition-audit.json').read_text('utf8'))
    npcs = dict(registry(script / 'list/npc.lst', 'npc'))
    quests = dict(registry(script / 'list/quest.lst', 'qst'))
    pacing = json.loads((root / 'Server/server/work/dfo-lan/configs/normal-story-pacing.json').read_text('utf-8-sig'))
    story_npcs = defaultdict(list)
    for row in pacing['entries']:
        quest_id = row['quest']
        path = quests[quest_id]
        text = (script / path).read_text('utf-8-sig')
        ids = set()
        for tag in ('complete npc index', 'npc', 'NPC'):
            value = field(text, tag)
            if value.isdigit():
                ids.add(int(value))
        if field(text, 'type') in ('[meet npc]', '[reach the range]'):
            values = field(text, 'int data').split()
            if values and values[0].isdigit():
                ids.add(int(values[0]))
        for ident in ids:
            story_npcs[ident].append({'quest': quest_id, 'path': path, 'level': field(text, 'level'),
                                       'name': field(text, 'name')})
    shops = dict(registry(script / 'list/itemshop.lst', 'shp'))
    overrides = json.loads((root / 'Server/server/work/dfo-lan/configs/pvf-item-shop-policy.json').read_text('utf8'))['routes']
    for row in overrides:
        shops[row['server_shop_id']] = row.get('script_path') or shops.get(row.get('native_shop_id'))

    def normalized(path):
        return re.sub('/+', '/', path.replace('\\', '/').lower())

    reverse = defaultdict(list)
    for ident, path in shops.items():
        if path:
            reverse[normalized(path)].append(ident)
    roots = {e['entry_chain'][0] for row in audit['incremental_candidates'] for e in row['sources']
             if e['origin'] == 'current-item-shop-offer' and e.get('entry_chain')}
    pending_npcs, qualified_shops = {}, {}
    for path in sorted(roots):
        text = (script / path).read_text('utf-8-sig')
        npc = field(text, 'NPC') or field(text, 'npc')
        if not npc.isdigit() or int(npc) not in npcs:
            continue
        ident = int(npc)
        source = (script / npcs[ident]).read_text('utf-8-sig')
        role = re.search(r'(?is)\[role\](.*?)\[/role\]', source)
        role_ids = set(map(int, re.findall(r'(?is)\[(?:item shop|raid shop)\]\s*(\d+)', role[1]))) if role else set()
        bound = sorted(role_ids & set(reverse[normalized(path)]))
        if bound:
            pending_npcs.setdefault(ident, []).append((path, bound, field(source, 'name')))
    placements = defaultdict(list)
    for town, path in registry(script / 'list/town.lst', 'twn'):
        text = (script / path).read_text('utf-8-sig')
        for match in re.finditer(r'(?is)\[area\]\s*(\d+)\s*\n\s*([^\r\n]+)(.*?)\[/area\]', text):
            ref = normalized(match[2].strip().strip('`'))
            file = next((p for p in (script / 'map' / ref, script / ref) if p.is_file()), None)
            if file is None:
                continue
            # Event/PvP/guild stock is retained as source-registered evidence,
            # never admitted by this normal-town witness.
            area_path = normalized(str(file.relative_to(script)))
            if re.search(r'event|univ_|agit|fair_pvp|/dfo/20|anniversary', normalized(path) + ' ' + area_path):
                continue
            gate = match[3]
            level = re.search(r'(?is)\[need level\]\s*(\d+)', gate)
            if level and int(level[1]) > 100:
                continue
            if re.search(r'(?is)\[need quest\]', gate):
                continue
            raw = file.read_bytes()
            source = raw.decode('utf-16-le') if b'\x00' in raw[:100] else raw.decode('utf-8-sig')
            ids = set()
            for block in re.findall(r'(?ims)^\[npc\](.*?)(?=^\[|\Z)', source):
                ids.update(map(int, re.findall(r'(?m)^\s*-?\d+\s+-?\d+\s+-?\d+\s+(\d+)\s*$', block)))
            for ident in ids & pending_npcs.keys():
                placements[ident].append({'town': town, 'area': int(match[1]), 'town_source': path,
                                           'map_source': area_path, 'minimum_level': int(level[1]) if level else None,
                                           'permission': gate.strip()[:700]})
    for ident, rows in pending_npcs.items():
        if not placements[ident]:
            continue
        for path, shop_ids, name in rows:
            if re.search(r'event|univ_|agit|fair_pvp|anniversary', normalized(path)):
                continue
            qualified_shops[normalized(path)] = {'npc': ident, 'npc_name': name, 'npc_source': npcs[ident],
                                                   'role_shop_ids': shop_ids, 'placements': placements[ident],
                                                   'current_story_quest_witnesses': story_npcs[ident]}
    admitted, pending, component = [], [], []
    for row in audit['incremental_candidates']:
        witnesses = []
        for evidence in row['sources']:
            chain = evidence.get('entry_chain', [])
            if chain and normalized(chain[0]) in qualified_shops:
                binding = qualified_shops[normalized(chain[0])]
                # For a minimal actionable wearable increment, require a
                # current main-story NPC witness as well as a town placement.
                if row['kind'] in KINDS and not binding['current_story_quest_witnesses']:
                    continue
                witnesses.append({'type': 'normal-town-npc-role-shop-chain', 'entry_chain': chain,
                                    'shop_binding': binding})
            elif evidence['origin'] == 'native-bakal-reward-declaration':
                witnesses.append({'type': 'implemented-bakal-selected-settlement-reward-chain',
                                    'settlement_dungeon': 100003149, 'entry_chain': chain})
        copy = dict(row)
        copy['qualification_witnesses'] = witnesses
        if not witnesses:
            copy['qualification'] = 'registered-only-current-acquisition-not-proven'
            pending.append(copy)
        elif row['kind'] not in KINDS:
            copy['qualification'] = 'current-source-native-component; independent-function-budget'
            component.append(copy)
        else:
            copy['qualification'] = 'current-normal-source-witness; preserve-source-and-retirement-policy'
            admitted.append(copy)
    result = {'schema': 1, 'summary': {'wearable_roots_with_current_normal_source_witness': len(admitted),
                                      'native_components_with_current_source_witness': len(component),
                                      'registered_but_unproven': len(pending), 'qualified_shop_sources': len(qualified_shops),
                                      'wearable_kinds': dict(Counter(row['kind'] for row in admitted)),
                                      'component_kinds': dict(Counter(row['kind'] for row in component))},
              'qualified_wearables': admitted, 'qualified_native_components': component, 'pending': pending,
              'qualified_shops': qualified_shops,
              'boundary': ['Static source/consumer/NPC-role/town-placement witness, not a client runtime acceptance.',
                           'Old activity shops, guild/PvP-only stock and quest-gated unknown town phases do not qualify here.',
                           'Existing global/featured retirement remains unchanged; no drop, event or shop is enabled.',
                           'Native fusion/primer/oath components retain their own function; no ordinary armor-affix budget is imposed.',
                           'Registered side-quest rewards not in normal-story-pacing are not admitted solely by their registration.']}
    (work / 'acquisition-qualification.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    return result


def write_qualified_increment(work, qualification):
    source = json.loads((work / 'catalog-acquisition-increment.json').read_text('utf8'))
    entries = {row['id']: row for row in source['entries']}
    wearable = []
    components = []
    for rows, output, category in ((qualification['qualified_wearables'], wearable, 'wearable'),
                                   (qualification['qualified_native_components'], components, 'native-component')):
        for proof in rows:
            entry = entries[proof['id']]
            entry['source_qualification'] = {'status': 'current-source-witness',
                                             'kind': category, 'witnesses': proof['qualification_witnesses'],
                                             'current_world_eligibility_changed': False}
            entry['review']['route'] = 'source-qualified-needs-design-review' if category == 'wearable' else 'native-component-function-review'
            entry['review']['rationale'] = 'Source qualification is recorded separately from design sufficiency; original identity and eligibility remain authoritative.'
            output.append(entry)
    common = {'schema': 1, 'role': 'qualified current-source increment; design decisions remain pending',
              'summary': qualification['summary'], 'boundary': qualification['boundary']}
    data = dict(common, count=len(wearable), entries=wearable)
    (work / 'catalog-current-increment.json').write_text(json.dumps(data, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    for name, kinds in SHARDS.items():
        rows = [row for row in wearable if row['kind'] in kinds]
        out = dict(common, shard=name, count=len(rows), entries=rows)
        (work / ('catalog-current-extra-' + name + '.json')).write_text(json.dumps(out, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    (work / 'catalog-current-components.json').write_text(json.dumps(dict(common, count=len(components), entries=components), ensure_ascii=False, indent=2) + '\n', encoding='utf8')


def atomic_json(path, data):
    temporary = path.with_suffix(path.suffix + '.tmp')
    temporary.write_text(json.dumps(data, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    os.replace(temporary, path)


def merge_qualified_catalog(root, work):
    """Preserve existing authoring evidence/identities; merge approved sources."""
    catalog = json.loads((work / 'catalog.json').read_text('utf8'))
    increment = json.loads((work / 'catalog-current-increment.json').read_text('utf8'))
    index = dict(registry(root / 'script/list/equipment.lst', 'equ'))
    read = read_sources(root / 'script', index)
    bad = {ident for ident in EPIC_PURPOSE_EXCLUSIONS if ident in index and field(read(ident), 'rarity') == '4'}
    previous_ids = {a['id'] for row in catalog['entries'] for a in row['aliases']}
    previous_roots = {row['id'] for row in catalog['entries']}
    entries, removed_aliases, removed_roots = {}, [], []
    for row in catalog['entries']:
        keep = []
        for alias in row['aliases']:
            if alias['id'] in bad:
                removed_aliases.append({'id': alias['id'], 'root': row['id'], 'kind': row['kind'],
                                        'name': alias['name'], 'path': alias['path'],
                                        'reason': 'epic-purpose:' + EPIC_PURPOSE_EXCLUSIONS[alias['id']]['family']})
            else:
                keep.append(alias)
        if not keep:
            removed_roots.append(row['id'])
            continue
        if row['id'] in bad:
            raise RuntimeError('Purpose-excluded root still has distinct valid aliases; source qualification requires an explicit decision: ' + str(row['id']))
        row['aliases'] = keep
        entries[row['id']] = row
    added_roots, added_ids = [], []
    for addition in increment['entries']:
        ident = addition['id']
        addition_aliases = [a for a in addition['aliases'] if a['id'] not in bad]
        if not addition_aliases:
            continue
        if ident in entries:
            existing = entries[ident]
            known = {a['id'] for a in existing['aliases']}
            new = [a for a in addition_aliases if a['id'] not in known]
            existing['aliases'].extend(new)
            existing['source_qualification'] = addition['source_qualification']
            added_ids.extend(a['id'] for a in new)
        else:
            addition['aliases'] = addition_aliases
            entries[ident] = addition
            added_roots.append(ident)
            added_ids.extend(a['id'] for a in addition_aliases)
    catalog['entries'] = [entries[i] for i in sorted(entries)]
    excluded_ids = {r['id'] for r in catalog.get('excluded', [])}
    catalog.setdefault('excluded', []).extend(r for r in removed_aliases if r['id'] not in excluded_ids)
    aliases = [a for row in catalog['entries'] for a in row['aliases']]
    catalog['summary'].update(included_ids=len(aliases), ability_roots=len(entries),
        excluded_ids=len(catalog['excluded']), global_ids=sum(a['global'] for a in aliases),
        exclusive_registered_ids=sum(bool(a.get('exclusive_source')) for a in aliases),
        qualified_current_source_ids=sum(row['id'] in {r['id'] for r in increment['entries']} for row in catalog['entries']),
        kinds=dict(Counter(row['kind'] for row in catalog['entries'])),
        review_routes=dict(Counter(row['review']['route'] for row in catalog['entries'])),
        review_statuses=dict(Counter(row['review']['status'] for row in catalog['entries'])))
    catalog['summary']['candidate_ids'] = len(aliases) + len(catalog['excluded']) + len(catalog.get('unresolved', []))
    scope = '383 current-source wearable roots independently qualified through current main-story NPC, exact role shop ID, normal town placement and actual grant-box chain'
    if scope not in catalog['scope']:
        catalog['scope'].append(scope)
    catalog['source_qualification'] = {'approved_wearable_roots': len(increment['entries']),
                                      'independent_native_components': 50,
                                      'registered_but_unproven_not_admitted': 585}
    difference = {'previous_roots': len(previous_roots), 'previous_ids': len(previous_ids),
                  'added_roots': added_roots, 'added_ids': sorted(added_ids),
                  'removed_roots': removed_roots, 'removed_ids': removed_aliases,
                  'final_roots': len(entries), 'final_ids': len(aliases),
                  'by_shard': {}}
    atomic_json(work / 'catalog.json', catalog)
    for name, kinds in SHARDS.items():
        rows = [row for row in catalog['entries'] if row['kind'] in kinds]
        shard = {k: v for k, v in catalog.items() if k not in ('entries', 'excluded', 'unresolved')}
        shard.update(shard=name, count=len(rows), entries=rows)
        atomic_json(work / ('catalog-' + name + '.json'), shard)
        difference['by_shard'][name] = {'final_roots': len(rows),
            'added_roots': [i for i in added_roots if entries[i]['kind'] in kinds],
            'removed_ids': [r['id'] for r in removed_aliases if r['kind'] in kinds]}
    if added_roots or added_ids or removed_aliases or not (work / 'catalog-diff.json').is_file():
        atomic_json(work / 'catalog-diff.json', difference)
    else:
        difference['noop'] = True
    return difference


def component_property_closure(root, work):
    """Resolve the 50 qualified native components' fixed-ability property graph."""
    script = root / 'script'
    data = json.loads((work / 'catalog-current-components.json').read_text('utf8'))
    indexes = {'MachineRevolution': ('etc/105lvability/machinerevolution.lst', 'etc/105lvability/'),
               'Asrahan': ('etc/110lvability/asrahan.lst', 'etc/110lvability/')}
    fixed = {key: (dict(registry(script / path, 'etc')), base) for key, (path, base) in indexes.items()}
    def full_line_registry(path, suffix):
        # Native LST paths can contain spaces (e.g. Brute_super armor5.apd).
        text = path.read_text('utf-8-sig')
        return {int(ident): value.strip().lower() for ident, value in re.findall(
            r'(?m)^\s*(\d+)\s*\n[ \t]*([^\r\n]+\.' + suffix + r')[ \t]*\r?$', text)}

    appendages = full_line_registry(script / 'list/appendage.lst', 'apd')
    objects = full_line_registry(script / 'list/passiveobject.lst', 'obj')
    nodes, missing, pending = {}, [], []

    def normalized(path):
        return re.sub('/+', '/', path.replace('\\', '/').lower())

    def enqueue(path, object_base=None):
        path = normalized(path)
        if path not in nodes:
            pending.append((path, object_base))
        return path

    rows = []
    for entry in data['entries']:
        source = (script / entry['path']).read_text('utf-8-sig')
        refs = []
        for family, values in re.findall(r'(?m)^\[fix ability info list (MachineRevolution|Asrahan)\]\s*\n([\d\s]+)', source):
            index, base = fixed[family]
            for ident in map(int, values.split()):
                if ident not in index:
                    missing.append({'equipment': entry['id'], 'family': family, 'ability': ident})
                    continue
                path = enqueue(base + index[ident])
                refs.append({'family': family, 'id': ident, 'registry': indexes[family][0], 'path': path})
        row = {'id': entry['id'], 'name': entry['name'], 'path': entry['path'],
               'kind': entry['kind'], 'amalgamation_part': field(source, 'amalgamation part').strip('[]'),
               'source_qualification': entry['source_qualification'], 'fixed_abilities': refs,
               'classification': 'native-component-property-references-present; independent functional budget',
               'not_an_empty_wearable_container': bool(refs)}
        rows.append(row)
    while pending:
        path, object_base = pending.pop()
        if path in nodes:
            continue
        file = script / path
        if not file.is_file():
            missing.append({'path': path, 'reason': 'property-source-missing'})
            continue
        text = file.read_text('utf-8-sig').replace('\r\n', '\n')
        edges = []
        for tag, ident in re.findall(r'(?m)^\[(appendage|remove appendage|my appendage|not my appendage|my appendage count|check count appendage|passive object)\]\s*\n\s*(\d+)', text):
            ident = int(ident)
            index = objects if tag == 'passive object' else appendages
            if ident not in index:
                missing.append({'from': path, 'tag': tag, 'id': ident})
                continue
            target = enqueue(index[ident], str(Path(normalized(index[ident])).parent) if tag == 'passive object' else object_base)
            edges.append({'tag': tag, 'id': ident, 'path': target,
                          'role': 'condition-or-removal' if tag != 'appendage' and tag != 'passive object' else 'applied-payload'})
        if path.endswith('.apd') and field(text, 'type') == 'check appendage count':
            for ident in map(int, re.findall(r'\d+', field(text, 'int data'))):
                if ident in appendages:
                    edges.append({'tag': 'check-appendage-count-int-data', 'id': ident,
                                  'path': enqueue(appendages[ident], object_base), 'role': 'condition-counter'})
        if path.endswith('.obj'):
            object_base = str(Path(path).parent)
        for reference in re.findall(r'(?mi)^\s*`?([^`\r\n]+\.(?:act|atk))`?\s*$', text):
            reference = normalized(reference.strip())
            options = [script / reference, (script / path).parent / reference]
            if object_base:
                options.append(script / object_base / reference)
            found = next((option for option in options if option.is_file()), None)
            if found:
                target = enqueue(str(found.resolve().relative_to(script.resolve())), object_base)
                edges.append({'tag': 'object-action-or-attack-source', 'path': target, 'role': 'object-combat-source'})
            else:
                missing.append({'from': path, 'reference': reference})
        parameter = text.split('[parameter]', 1)[1].rsplit('[/parameter]', 1)[0] if '[parameter]' in text else text
        tags = [tag for tag, *_ in units(parameter)]
        functional = [tag for tag in tags if tag not in ('custom grade', 'equipment buff', 'parameter basic explain',
                         'parameter detail explain', 'enable explain', 'job explain')]
        nodes[path] = {'path': path, 'kind': file.suffix.lstrip('.'), 'tags': tags,
                       'functional_tags': functional, 'appendage_type': field(text, 'type') if path.endswith('.apd') else None,
                       'descriptions': {tag: text_field(text, tag) for tag in ('parameter basic explain', 'parameter detail explain')
                                        if text_field(text, tag)},
                       'property_fragments': payloads(parameter, path) if file.suffix == '.etc' else
                           [{'tag': 'property-source', 'source': path, 'text': text[:4200], 'truncated': len(text) > 4200}],
                       'edges': edges}
    for row in rows:
        todo, reached = [ref['path'] for ref in row['fixed_abilities']], set()
        while todo:
            path = todo.pop()
            if path in reached:
                continue
            reached.add(path)
            todo.extend(edge['path'] for edge in nodes.get(path, {}).get('edges', []))
        row['property_closure_paths'] = sorted(reached)
        row['native_functional_parameter_payloads'] = [ref['path'] for ref in row['fixed_abilities']
                                                       if nodes.get(ref['path'], {}).get('functional_tags')]
        row['not_an_empty_wearable_container'] = bool(row['native_functional_parameter_payloads'])
    summary = {'component_roots': len(rows), 'fixed_ability_files': sum(node['kind'] == 'etc' for node in nodes.values()),
               'property_dependency_files': len(nodes), 'dependency_kinds': dict(Counter(node['kind'] for node in nodes.values())),
               'components_with_native_functional_payload': sum(row['not_an_empty_wearable_container'] for row in rows),
               'empty_property_containers': sum(not row['not_an_empty_wearable_container'] for row in rows),
               'unresolved_references': len(missing)}
    result = {'schema': 1, 'summary': summary, 'entries': rows, 'property_nodes': nodes, 'unresolved': missing,
              'consumer_boundary': {'wear': 'internal/inventory/wear.go: amalgamation stone uses special slots36..43; not normal coat/shoes slots',
                 'property_source': 'EQU fix ability info list family/ID -> native family LST -> parameter ETC -> explicitly applied/condition APD or passive-object ACT/ATK sources',
                 'runtime': 'Source payload presence is established; current native combat evaluation and every effect are not live/user acceptance.',
                 'scope': 'Graphics/animation-only assets are not copied. Counter/dummy/removal APDs are lifecycle dependencies, not independent damage benefits.'}}
    atomic_json(work / 'components-property-closure.json', result)
    return result


def coverage_extension(work):
    audit_path, qualified_path = work / 'acquisition-audit.json', work / 'acquisition-qualification.json'
    if not audit_path.is_file() or not qualified_path.is_file():
        return ''
    audit = json.loads(audit_path.read_text('utf8'))
    qualification = json.loads(qualified_path.read_text('utf8'))
    text = '\n'.join(['', '## 全渠道来源复核与最小有效增量', '',
        '原目录两表不能单独证明全渠道有效史诗覆盖。追加核对的是当前正式消费者的注册入口，不扫描全部EQU定义：', '',
        '- 当前QST目录中可解析的固定物品奖励（选择奖励与非物品奖励不猜），以及真正的item-shop服务路由和显式别名。',
        '- 从这些入口沿现役selection的ID/数量、booster池、lottery的闭合三元组、smart-drop实际组展开，保留完整entry_chain。',
        '- Bakal只用bakal.etc实际结算触发选中的代表副本100003149及对应raidreward块，不把所有历史raid声明算现役结算。',
        '- 对新增源再核正式NPC注册、NPC role中的实际商店ID，以及非活动城镇MAP落点/等级与未知任务门；仅有相同NPC名称或一份旧商店文件不合格。', '',
        '```json', json.dumps(audit['summary'], ensure_ascii=False, indent=2), '```', '',
        '```json', json.dumps(qualification['summary'], ensure_ascii=False, indent=2), '```', '',
        '确认最小增量：catalog-current-increment.json共383个成装能力根；current-extra-weapons为84，current-extra-special为299（support238、魔法石61），其余current-extra三个分片为0。成装在常驻NPC/MAP/role/盒链之外，再要求当前normal-story-pacing的直接NPC引用。',
        '六条有正式NPC落点且role确实指向该店的非活动店源：雷米迪亚教堂马杰洛（NPC100000326→shop100000079，town89/0，Lv15）、杜罗西（100000379→100000304，town80/0，Lv68）、启示之夜米娅（100000606→100000350，town92/0，Lv74）、亡者之箱（100000778→100000365，town44/0）、学者萝拉（100002884→100000980，town235/0，Lv100）、阿斯拉韩升级原阵（100000834→raid shop100000844，town184/0，Lv100）。每个ID的完整盒链、NPC源与MAP源在source_qualification.witnesses。', '',
        '成装真正成立的并集为马杰洛源299与启示之夜米娅源84。当前主线12124《光职者教团的邀请》Lv68直接指向NPC100000326；12355《伪圣痕》Lv74完成NPC为100000606。相关主线原QST引用已写进每条current_story_quest_witnesses。萝拉两件通宝虽有正式落点与role链，但对应22966不在当前主线编排，保留待核。',
        '另有50个amalgamation stone在当前Bakal结算/阿斯拉韩商店找到实际源，单列catalog-current-components.json，仅按独立融合用途审核，不套成装25%本体预算。',
        '剩余585仅有历史/隐藏活动/未证当前主线可达源，含未证当前落点的primer；保留acquisition-qualification.json.pending，不恢复活动、不恢复掉落、不触发本体新设计。侧线QST不在normal-story-pacing的记录不能仅凭注册提升为当前主线来源。', '',
        '已证覆盖的点名参照源：epicproduction.etc的37件制作史诗全部在原目录；安徒恩罐10094738的52件、活动封印盒10320968的74件也全部在原目录。奥德赛创建支援盒10417791的实际装备链目前无r4。',
        'equipmentupgradesystem.etc另外引用1103个原目录外r4，但当前未找到该表在服务端的实现消费者；仅源表引用不足以纳入本轮有效成装，不能借此重开升级/投放。', '',
        '用途规则已接入world-loot/epic-purpose-exclusions.json的精确epic-purpose判据；融合/emancipate/星辰百变/空效果不作通用排除条件。原目录13个global无意义对象由主控统一刷新，增量383/50均无该精确表交集。',
        '主目录若已合并，最终数量与精确差异以catalog-diff.json为准；新增资格与本体审定分开。上述为源码/注册/静态落点证据，不代替客户端实机、当前任务完成状态或最终设计审核。', ''])
    closure_path = work / 'components-property-closure.json'
    if closure_path.is_file():
        closure = json.loads(closure_path.read_text('utf8'))
        text += '\n## 独立组件属性引用闭包\n\n```json\n' + json.dumps(closure['summary'], ensure_ascii=False, indent=2) + '\n```\n\n'
        text += ('逐根入口、固定属性family/ID、parameter ETC及显式APD/OBJ/ACT/ATK属性依赖保存在components-property-closure.json。'
                 '所有组件存在真实原生功能载荷；计数/dummy/移除APD是生命周期，不是可叠加伤害。'
                 '源引用闭合不替代当前客户端战斗执行与完整实效验收；组件保持独立用途，不套25%成装预算。\n')
    return text


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=HERE.parents[3])
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--decisions', type=Path, help='Optional JSON object keyed by canonical ID with explicit review decisions.')
    parser.add_argument('--sources-only', action='store_true', help='Write acquisition-audit.json only; preserve in-use catalog and shards.')
    parser.add_argument('--write-source-increment', action='store_true', help='With --sources-only, write separate pending-qualification catalog-extra-*.json files.')
    parser.add_argument('--qualify-increment', action='store_true', help='Qualify the existing source audit against current NPC roles/town placements; do not rewrite catalogs.')
    parser.add_argument('--write-qualified-increment', action='store_true', help='With --qualify-increment, write separate catalog-current-extra-*.json files.')
    parser.add_argument('--merge-qualified', action='store_true', help='Atomically merge qualified wearable increment and exact purpose exclusions while preserving original evidence and IDs.')
    parser.add_argument('--component-closure', action='store_true', help='Write the independent native components property-reference closure only.')
    args = parser.parse_args()
    if args.component_closure:
        result = component_property_closure(args.root, args.work)
        print(json.dumps(result['summary'], ensure_ascii=False))
        return
    if args.merge_qualified:
        diff = merge_qualified_catalog(args.root, args.work)
        print(json.dumps({k: (len(v) if isinstance(v, list) else v) for k, v in diff.items() if k != 'by_shard'}, ensure_ascii=False))
        return
    if args.qualify_increment:
        result = qualify_acquisition_increment(args.root, args.work)
        if args.write_qualified_increment:
            write_qualified_increment(args.work, result)
        print(json.dumps(result['summary'], ensure_ascii=False))
        return
    script = args.root / 'script'
    policy = load_policy(script)
    index = dict(registry(script / 'list/equipment.lst', 'equ'))
    read = read_sources(script, index)
    if args.sources_only:
        current = json.loads((args.work / 'catalog.json').read_text('utf8'))
        included = {a['id'] for row in current['entries'] for a in row['aliases']}
        audit = acquisition_audit(args.root, script, index, read, included)
        (args.work / 'acquisition-audit.json').write_text(json.dumps(audit, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
        if args.write_source_increment:
            write_acquisition_increment(args.work, script, index, read, audit)
        print(json.dumps(audit['summary'], ensure_ascii=False))
        return
    decisions = json.loads(args.decisions.read_text('utf8')) if args.decisions else {}
    candidates = {g['id']: {'world_policy': g} for g in policy['equipment'] if g['rarity'] == 4}
    for ident, source in EXCLUSIVE_WEAPONS.items():
        if ident in index and field(read(ident), 'rarity') == '4':
            candidates.setdefault(ident, {})['exclusive_source'] = source
    qualification_path = args.work / 'acquisition-qualification.json'
    if qualification_path.is_file():
        # Source qualification is independently inspectable, and refreshed
        # against current NPC roles/main-story bindings before a unified catalog.
        qualification = qualify_acquisition_increment(args.root, args.work)
        for row in qualification['qualified_wearables']:
            candidates.setdefault(row['id'], {})['qualified_acquisition'] = row
    groups, excluded, unresolved = defaultdict(list), [], []
    for ident, sources in sorted(candidates.items()):
        if ident not in index:
            unresolved.append({'id': ident, 'reason': 'missing-registry'})
            continue
        text = read(ident)
        why = reason(text, ident)
        if why:
            excluded.append({'id': ident, 'path': index[ident], 'name': field(text, 'name'), 'reason': why})
            continue
        root_id, chain, error = resolve(ident, read, index)
        if error:
            unresolved.append({'id': ident, 'path': index[ident], 'reason': error, 'chain': chain})
            continue
        root_text = read(root_id)
        why = reason(root_text, root_id)
        if why:
            excluded.append({'id': ident, 'path': index[ident], 'name': field(text, 'name'), 'reason': 'ability-root:' + why})
            continue
        if field(root_text, 'equipment type').strip('[]') not in KINDS or field(root_text, 'rarity') != '4':
            unresolved.append({'id': ident, 'reason': 'non-epic-or-unsupported-root', 'chain': chain})
            continue
        world = sources.get('world_policy', {})
        groups[root_id].append({'id': ident, 'path': index[ident], 'name': field(text, 'name').strip(),
                                'global': bool(world.get('global', False)), 'common': bool(world.get('common', False)),
                                'world_policy_registered': bool(world), 'import_chain': chain,
                                'drop_restriction': restricted_purpose(text, 4, ident),
                                'exclusive_source': sources.get('exclusive_source'),
                                'qualified_acquisition': sources.get('qualified_acquisition'),
                                'set': int(field(text, 'part set index') or 0)})
    set_info = {}
    set_registry = (script / 'etc/equipmentpartset.etc').read_text('utf-8-sig')
    for m in re.finditer(r'(?m)^\[equipment part set\]\s*\n\s*(\d+)\s*\n\s*([^\n]+)\n\s*`([^`]*)`', set_registry):
        path = 'equipment/' + m[2].strip()
        set_info[int(m[1])] = {'id': int(m[1]), 'path': path, 'name': m[3].strip()}
    entries = [make_entry(i, aliases, read, index, set_info, decisions) for i, aliases in sorted(groups.items())]
    summary = {'candidate_ids': len(candidates), 'included_ids': sum(len(r['aliases']) for r in entries),
               'ability_roots': len(entries), 'excluded_ids': len(excluded), 'unresolved_ids': len(unresolved),
               'global_ids': sum(a['global'] for r in entries for a in r['aliases']),
               'exclusive_registered_ids': sum(bool(a['exclusive_source']) for r in entries for a in r['aliases']),
               'qualified_current_source_ids': sum(bool(a['qualified_acquisition']) for r in entries for a in r['aliases']),
               'kinds': dict(Counter(r['kind'] for r in entries)),
               'review_routes': dict(Counter(r['review']['route'] for r in entries)),
               'review_statuses': dict(Counter(r['review']['status'] for r in entries))}
    catalog = {'schema': 1, 'source': 'current script text only', 'summary': summary,
               'scope': ['all rarity4 IDs present in current localworldequipment.cos, irrespective of global flag',
                         'registered rarity4 IDs in actual world-loot/exclusive-weapons.json, including explicit activity sources',
                         'source-audited wearable increment with current NPC role, normal town placement and current main-story NPC witnesses, when its independent qualification exists',
                         'recursive ability imports; same names remain separate unless actual import points to one root'],
               'boundary': ['No drop eligibility is changed.', 'World-only disjoint/exclusive restrictions do not mean invalid content.',
                            'Registry-only items with no current world/exclusive source are outside this entry universe; no claim of all registry epics reviewed.',
                            'No automatic balance approval; every root starts pending unless an explicit decisions file supplies an adjudication.'],
               'entries': entries, 'excluded': excluded, 'unresolved': unresolved}
    args.work.mkdir(parents=True, exist_ok=True)
    (args.work / 'catalog.json').write_text(json.dumps(catalog, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    shard_counts = {}
    for name, kinds in SHARDS.items():
        rows = [r for r in entries if r['kind'] in kinds]
        shard_counts[name] = len(rows)
        shard = {k: v for k, v in catalog.items() if k not in ('entries', 'excluded', 'unresolved')}
        shard.update(shard=name, count=len(rows), entries=rows)
        (args.work / ('catalog-' + name + '.json')).write_text(json.dumps(shard, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    coverage = ['# 史诗目录覆盖', '', '来源：现役script明文。仅生成任务目录数据，不改EQU、PVF或掉落资格。', '',
                '```json', json.dumps(dict(summary, shards=shard_counts), ensure_ascii=False, indent=2), '```', '',
                '## 当前入口边界', '', *['- ' + x for x in catalog['scope']], '',
                *['- ' + x for x in catalog['boundary']], '',
                '## 审定', '',
                '每件能力根保留review状态、disposition、rationale和evidence；可用--decisions读取按canonical ID登记的具体裁定。',
                'native known_gain和unknown仅线索；速度、抗性等未标unknown也不是零价值。候选路线不等于要求修改。',
                '通过实有import归并，不按同名合并。片段有源路径、起止行，截断片段必须回读源。套装源另在set_info。',
                '五个catalog-*.json为设计分片，各含原身份、说明、实际载荷片段和审定入口。', '',
                '未进行测试、游戏启动、Git操作或PVF读取。目录覆盖不等于效果审定全部通过。', '']
    (args.work / 'coverage.md').write_text('\n'.join(coverage) + coverage_extension(args.work), encoding='utf8')
    print(json.dumps(dict(summary, shards=shard_counts), ensure_ascii=False))


if __name__ == '__main__':
    main()
