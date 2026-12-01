"""Remove non-dismantlable / named event gear from ordinary world loot.

Rules (user ruling 2026-10-24):
  * every equipment definition whose [impossible contents] block contains
    `disjoint` is never an ordinary random drop;
  * every name containing 强者之路 is never an ordinary random drop;
  * every 龙跃 growth weapon is never an ordinary random drop.
  * the 深渊之鳞 series and imported ability aliases are reserved for explicit sources.
  * 腐蚀之渊 / 堕落之渊 / 时空之渊 are obsolete swap-only equipment.
  * exact rarity-4 noncombat/test IDs are authored in epic-purpose-exclusions.json.
  * empty literal names, explicitly test equipment, and the exact unused name
    (不使用) are never ordinary random drops.

The world plan (internal/loot/world_equipment.go) builds its pools directly
from script/etc/localworldequipment.cos and does not consult
MonsterItemExclusions, so both the PVF payload and the regenerated client
header must be pruned, not only the id exclusion lists.

Definitions, quest/special rewards, storage and shops are untouched.
"""
from pathlib import Path
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
import argparse, json, re, sys

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / 'script'
COS = SCRIPT / 'etc/localworldequipment.cos'
HEADER = ROOT / '补丁合集/world-loot/world_loot_data.h'
BROWSE = ROOT / '补丁合集/world-loot/browse_data.h'
LOCAL = ROOT / 'Server/server/work/dfo-lan/configs/local-drop-policy.json'
PVF = ROOT / 'Server/server/work/dfo-lan/configs/pvf-drop-policy.json'
WORK = ROOT / '任务区/改版问题修订_20261024/掉落池清理'

sys.path.insert(0, str(ROOT / 'Server/server/content/custom-options'))
from skill_catalog import registry, read, field  # noqa: E402
from eligibility import ability_source_restricted, ARCHIVED_SKILL_TALISMANS  # noqa: E402
from generate import native_data  # noqa: E402


def collect(index, ids):
    def one(ident):
        path = index.get(ident)
        if not path:
            return None
        try:
            source = read(SCRIPT / path)
        except OSError:
            return None
        reason = ability_source_restricted(source, index, SCRIPT, ident=ident)
        if not reason:
            return None
        rarity = field(source, 'rarity')
        return dict(id=ident, path=path, name=field(source, 'name').strip(),
                    rarity=int(rarity) if rarity.isdigit() else -1, reasons=[reason])
    with ThreadPoolExecutor(max_workers=16) as pool:
        rows = [r for r in pool.map(one, sorted(ids)) if r]
    return sorted(rows, key=lambda r: r['id'])


def load_json(path):
    return json.loads(path.read_text('utf8'))


def save_json(path, data):
    path.write_text(json.dumps(data, ensure_ascii=False, indent=2) + '\n', encoding='utf8')


def read_cos():
    text = COS.read_text('utf-8-sig')
    start = text.index('`') + 1
    end = text.rindex('`')
    return text[:start], json.loads(text[start:end]), text[end:]


def write_cos(prefix, policy, suffix):
    raw = prefix + json.dumps(policy, ensure_ascii=False, separators=(',', ':')) + suffix
    COS.write_bytes(raw.encode('utf-8-sig'))


def header_gear_ids(text):
    body = text.split('inline constexpr Gear GearPool[]{', 1)[1].split('};', 1)[0]
    return [int(m[1]) for m in re.finditer(r'(?m)^\{(\d+),', body)]


def prune_browse(policy):
    text = BROWSE.read_text('utf8')
    pattern = r'(inline constexpr Metadata Items\[\]\{\n)(.*?)(\n\};)'
    match = re.search(pattern, text, re.S)
    if not match:
        raise ValueError('missing current browse metadata')
    allowed = {g['id'] for g in policy['equipment']}
    rows = [line for line in match[2].splitlines()
            if int(re.fullmatch(r'\{(\d+),\d+,\d+,\d+\},', line)[1]) in allowed]
    if [int(re.match(r'\{(\d+),', line)[1]) for line in rows] != sorted(allowed):
        raise ValueError('browse metadata does not cover the surviving equipment')
    after = text[:match.start(2)] + '\n'.join(rows) + text[match.end(2):]
    if after != text:
        BROWSE.write_text(after, encoding='utf8')


def prune(policy, banned):
    policy = json.loads(json.dumps(policy))
    before = len(policy['equipment'])
    policy['equipment'] = [r for r in policy['equipment'] if r['id'] not in banned]
    removed_items = 0
    for d in policy['dungeons']:
        old = len(d['items'])
        d['items'] = [i for i in d['items'] if i not in banned]
        removed_items += old - len(d['items'])
    return policy, before - len(policy['equipment']), removed_items


def refill_featured(policy, affected_ids=None):
    """Keep existing item/set minimums and all three featured qualities."""
    gear = {r['id']: r for r in policy['equipment']}
    groups, regional = {}, {}
    for dungeon in policy['dungeons']:
        region = regional.setdefault(dungeon['region'], set())
        for ident in dungeon['items']:
            item = gear[ident]
            if item['set'] and item['global'] and not item['common'] and item['rarity'] in (3, 4, 6):
                groups.setdefault(item['set'], set()).add(ident)
                region.add(item['set'])
    changes = []
    for dungeon in policy['dungeons']:
        if affected_ids is not None and dungeon['id'] not in affected_ids:
            continue
        items = set(dungeon['items'])
        sets = {gear[i]['set'] for i in items if gear[i]['set']}
        missing = {3, 4, 6} - {gear[i]['rarity'] for i in items}
        if len(items) >= 20 and len(sets) >= 3 and not missing:
            continue
        def order(part_set):
            members = [gear[i] for i in groups[part_set]]
            return (not any(g['rarity'] in missing for g in members),
                    part_set not in regional[dungeon['region']],
                    not any(g['themes'] & dungeon['theme'] for g in members),
                    not any(g['kind'] == dungeon['focus'] for g in members),
                    ((part_set ^ dungeon['id']) * 2654435761) & 0xffffffff, part_set)
        added = []
        for part_set in sorted(groups, key=order):
            if len(items) >= 20 and len(sets) >= 3 and not missing:
                break
            if part_set in sets or len(sets) >= 10 or len(items | groups[part_set]) > 100:
                continue
            selected = sorted(groups[part_set] - items)
            items.update(selected)
            sets.add(part_set)
            added.extend(selected)
            missing.difference_update(gear[i]['rarity'] for i in selected)
        if not (20 <= len(items) <= 100 and 3 <= len(sets) <= 10 and not missing):
            raise ValueError('insufficient legal complete sets for dungeon ' + str(dungeon['id']))
        dungeon['items'].extend(added)
        changes.append(dict(id=dungeon['id'], added=added, items=len(items), sets=len(sets)))
    return changes


def invariants(before, after, banned, targets):
    keys = set(before) | set(after)
    for key in keys - {'equipment', 'dungeons'}:
        if before.get(key) != after.get(key):
            raise AssertionError('policy key changed: ' + key)
    for b, a in zip(before['dungeons'], after['dungeons']):
        for key in ('id', 'base', 'region', 'continent', 'theme', 'focus'):
            if b[key] != a[key]:
                raise AssertionError('dungeon field changed: %s %s' % (b['id'], key))
    if any(r['id'] in banned for r in after['equipment']):
        raise AssertionError('restricted id left in world equipment')
    if any(i in banned for d in after['dungeons'] for i in d['items']):
        raise AssertionError('restricted id left in featured/explicit items')
    if {r['id'] for r in before['equipment']} - banned != {r['id'] for r in after['equipment']}:
        raise AssertionError('unrelated world equipment changed')
    for row in targets:
        if not (SCRIPT / row['path']).exists():
            raise AssertionError('definition removed: ' + row['path'])


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--apply', action='store_true')
    ap.add_argument('--work', type=Path, default=WORK)
    args = ap.parse_args()
    work = args.work
    work.mkdir(parents=True, exist_ok=True)

    index = dict(registry(SCRIPT / 'list/equipment.lst', 'equ'))
    local = load_json(LOCAL)
    pvf = load_json(PVF)
    prefix, policy, suffix = read_cos()

    pool_ids = set(local['selection_ids'])
    world_ids = {r['id'] for r in policy['equipment']}
    scan_ids = pool_ids | world_ids
    # Keep removed world-only entries in the audit when replaying the producer.
    # Without this union, the persistent restriction list shrinks after apply.
    previous = HERE / 'disjoint-exclusions.json'
    if previous.exists():
        scan_ids.update(row['id'] for row in load_json(previous)['equipment'])
    # Exact authored profession templates include entries absent from the
    # current pool; persist their exclusion in all normal drop consumers.
    scan_ids.update(row['id'] for row in load_json(HERE / 'profession-template-exclusions.json')['equipment'])
    scan_ids.update(ARCHIVED_SKILL_TALISMANS)
    targets = collect(index, scan_ids)
    if not targets:
        raise SystemExit('no restricted equipment found; refusing to report success')
    banned = {r['id'] for r in targets}
    exclusive = {x['id'] for x in load_json(HERE / 'exclusive-weapons.json')['equipment']}
    degraded = {x['id'] for x in load_json(HERE / 'degraded-duplicates.json')['equipment']}
    activity = {x['id'] for x in load_json(HERE / 'activity-exclusions.json')['equipment']}

    before_rarity = Counter(r['rarity'] for r in policy['equipment'])
    after_policy, removed_world, removed_items = prune(policy, banned)
    affected_ids = {d['id'] for d in policy['dungeons'] if any(i in banned for i in d['items'])}
    refilled = refill_featured(after_policy, affected_ids)
    after_rarity = Counter(r['rarity'] for r in after_policy['equipment'])
    in_local = sorted(pool_ids & banned)
    in_world = sorted(world_ids & banned)
    invariants(policy, after_policy, banned, targets)

    protected = dict(
        exclusive_weapons=sum(1 for r in targets if r['id'] in exclusive),
        degraded_duplicates=sum(1 for r in targets if r['id'] in degraded),
        activity=sum(1 for r in targets if r['id'] in activity),
        high_rarity=sum(1 for r in targets if r['rarity'] >= 4),
    )
    report = dict(
        applied=args.apply,
        scanned_ids=len(scan_ids),
        targets=targets,
        target_count=len(targets),
        by_reason=dict(Counter(reason for r in targets for reason in r['reasons'])),
        by_rarity=dict(Counter(r['rarity'] for r in targets)),
        before_local=len(pool_ids),
        after_local=len(pool_ids - banned),
        before_world=len(policy['equipment']),
        after_world=len(after_policy['equipment']),
        removed_world=removed_world,
        removed_featured_items=removed_items,
        refilled_dungeons=refilled,
        before_rarity=dict(sorted(before_rarity.items())),
        after_rarity=dict(sorted(after_rarity.items())),
        in_local_pool=len(in_local),
        in_world_plan=len(in_world),
        protected_overlap=protected,
        existing_local_exclusions=len(local['excluded_equipment_ids']),
        existing_pvf_exclusions=len(pvf['excluded_loot_ids']),
    )
    save_json(work / 'audit.json', report)

    if not args.apply:
        print(json.dumps({k: v for k, v in report.items() if k != 'targets'}, ensure_ascii=False))
        return

    # Minimal recovery evidence: keep the first pre-change snapshot; a replay
    # must not overwrite it with already-pruned values.
    (work / 'before').mkdir(exist_ok=True)
    if not (work / 'before/removed.json').exists():
        save_json(work / 'before/removed.json', dict(
            cos_equipment=[r for r in policy['equipment'] if r['id'] in banned],
            cos_items=[dict(id=d['id'], items=[i for i in d['items'] if i in banned]) for d in policy['dungeons']],
        ))
    changed = [str(COS.relative_to(ROOT)).replace('\\', '/'),
               str(HEADER.relative_to(ROOT)).replace('\\', '/'),
               str(BROWSE.relative_to(ROOT)).replace('\\', '/'),
               str(LOCAL.relative_to(ROOT)).replace('\\', '/'),
               str(PVF.relative_to(ROOT)).replace('\\', '/'),
               str((HERE / 'collect.py').relative_to(ROOT)).replace('\\', '/'),
               str((HERE / 'eligibility.py').relative_to(ROOT)).replace('\\', '/'),
               str((HERE / 'epic-purpose-exclusions.json').relative_to(ROOT)).replace('\\', '/'),
               str((HERE / 'generate.py').relative_to(ROOT)).replace('\\', '/'),
               str((HERE / 'README.md').relative_to(ROOT)).replace('\\', '/'),
               str((HERE / 'test_restricted_drops.py').relative_to(ROOT)).replace('\\', '/'),
               str((HERE / 'disjoint-exclusions.json').relative_to(ROOT)).replace('\\', '/'),
               str((HERE / 'purge_restricted_drops.py').relative_to(ROOT)).replace('\\', '/')]

    # 1. Shared id filters: append only new ids, keep the existing order.
    note = '2026-11-01 翻牌漏项修复：制式前缀-职业名按真实职业后缀与原生职业限制识别，包含属性/性别/流派括号与空格变体，不设稀有度、武器或家族数量例外；profession-template-exclusions及能力别名全部退出普通/世界随机、翻牌与特色预览。2026-10-29 用户裁定：真实空名、明确测试用途及精确名(不使用)装备退出普通/世界随机与特色预览；2026-10-27 用户裁定：无法分解、强者之路、龙跃成长武器、深渊之鳞专属投放系列、腐蚀/堕落/时空之渊过期换装及其能力导入别名、epic-purpose-exclusions精确史诗用途表退出普通/世界随机与特色预览；定义、存档与任务/盒子/指定兑换保留。'
    for path, key in ((LOCAL, 'excluded_equipment_ids'), (PVF, 'excluded_loot_ids')):
        data = load_json(path)
        old = data[key]
        add = sorted(banned - set(old))
        if add:
            data[key] = old + add
        touched = bool(add)
        if 'provenance' in data and note not in data['provenance']:
            data['provenance'] += ' | ' + note
            touched = True
        if touched:
            save_json(path, data)
    # 2. Persistent world-loot rule evidence.
    save_json(HERE / 'disjoint-exclusions.json', dict(
        version=1,
        rule='[impossible contents] contains disjoint; 强者之路; 深渊之鳞 reserved for dedicated sources; obsolete 腐蚀/堕落/时空之渊 name or operation-hope registered set; 龙跃 growth weapons; swap imported ability roots inherit restrictions; exact rarity-4 epic-purpose-exclusions IDs; profession-template-exclusions IDs plus complete normalized native profession suffix with restricted job and imported abilities; actual empty literal names; explicit test equipment; exact (不使用) name',
        equipment=targets,
    ))
    # 3. Payload + client preview.
    write_cos(prefix, after_policy, suffix)
    native_data(after_policy)
    prune_browse(after_policy)

    # 4. Re-read verification.
    _, reread, _ = read_cos()
    ids = {r['id'] for r in reread['equipment']}
    if ids & banned or any(i in banned for d in reread['dungeons'] for i in d['items']):
        raise AssertionError('restricted id survived cos rewrite')
    if ids != {r['id'] for r in after_policy['equipment']}:
        raise AssertionError('cos rewrite mismatch')
    header = HEADER.read_text('utf8')
    if set(header_gear_ids(header)) & banned:
        raise AssertionError('restricted id survived header rewrite')
    for path, key in ((LOCAL, 'excluded_equipment_ids'), (PVF, 'excluded_loot_ids')):
        if not banned <= set(load_json(path)[key]):
            raise AssertionError('id missing from ' + str(path))
    for d in reread['dungeons']:
        if len(d['items']) != len(set(d['items'])):
            raise AssertionError('duplicate featured item after prune')

    (work / 'paths.txt').write_text('etc/localworldequipment.cos\n', encoding='utf8')
    (work / 'server-files.txt').write_text('\n'.join(changed) + '\n', encoding='utf8')
    report['applied'] = True
    save_json(work / 'audit.json', report)
    print(json.dumps({k: v for k, v in report.items() if k != 'targets'}, ensure_ascii=False))


if __name__ == '__main__':
    main()
