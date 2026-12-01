"""Verify the deployed-source scope of the legacy item cleanup.

Reads the frozen task audits and the current sources/policy; it does not scan the
whole script tree, write gameplay data, or treat a source check as game testing.
"""
from pathlib import Path
import argparse
import json
import re
import zipfile

ROOT = Path(__file__).resolve().parents[4]
STRING = re.compile(r'`(?:\\.|[^`\\])*`', re.S)
NAME = re.compile(r'(?m)^\[(name|name2)\][ \t]*\r?\n[ \t]*(`(?:\\.|[^`\\])*`)')


def read_json(path):
    return json.loads(path.read_text('utf-8-sig'))


def policy_sets(policy):
    return ({r['id'] for r in policy['equipment'] if r.get('global')},
            {i for d in policy['dungeons'] for i in d['items']})


def original_policy(path):
    with zipfile.ZipFile(path) as archive:
        entries = [p for p in archive.namelist()
                   if p.replace('\\', '/').rsplit('/', 1)[-1] == 'policy.json']
        if len(entries) != 1:
            raise ValueError('policy-before.zip must contain exactly one policy.json')
        return json.loads(archive.read(entries[0]).decode('utf-8-sig'))


def verify(root, work, policy_path, names_path, activity_manifest=None):
    exclusions = read_json(work / 'duplicates/recommended-exclusions.json')['equipment']
    skin = read_json(work / 'duplicates/skin-weapons.json')
    all_name_audit = read_json(work / 'old-name-audit.json')
    name_audit = all_name_audit['explicit']
    previous = original_policy(work / 'policy-before.zip')
    current = read_json(policy_path)
    if activity_manifest is None:
        default = root / 'Server/server/content/world-loot/activity-exclusions.json'
        activity_rows = read_json(default)['equipment'] if default.exists() else []
    else:
        activity_rows = read_json(activity_manifest)['equipment']
    old_global, old_featured = policy_sets(previous)
    new_global, new_featured = policy_sets(current)
    failures = []

    def check(condition, message):
        if not condition:
            failures.append(message)

    duplicate_ids = {r['id'] for r in exclusions}
    activity_ids = {r['id'] for r in activity_rows}
    denied = duplicate_ids | activity_ids
    check(len(duplicate_ids) == len(exclusions), 'duplicate IDs in reviewed duplicate-equipment manifest')
    check(len(activity_ids) == len(activity_rows), 'duplicate IDs in reviewed activity-equipment manifest')
    for row in activity_rows:
        text = (root / 'script' / row['path']).read_text('utf-8-sig')
        check(bool(re.search(r'(?m)^\[dnfaos equip\][ \t]*$', text)),
              f"activity exclusion has no DNFAOS purpose field: {row['id']}")
    check(not denied & new_global, f'excluded IDs still global: {sorted(denied & new_global)}')
    check(not denied & new_featured, f'excluded IDs still featured: {sorted(denied & new_featured)}')
    no_counterpart = [r['id'] for r in exclusions
                      if not set(r['counterparts']) & new_global]
    check(not no_counterpart, f'excluded item has no retained global counterpart: {no_counterpart}')
    high_before = {r['id'] for r in previous['equipment']
                   if r.get('global') and r['rarity'] in (7, 8)}
    high_now = {r['id'] for r in current['equipment']
                if r.get('global') and r['rarity'] in (7, 8)}
    check(not high_before - high_now, f'mythic/primeval loss: {sorted(high_before - high_now)}')
    unreviewed_removed = old_global - new_global - denied
    unexpected_added = new_global - old_global
    check(not unreviewed_removed, f'unreviewed global removals: {sorted(unreviewed_removed)}')
    check(not unexpected_added, f'unreviewed global additions: {sorted(unexpected_added)}')

    skin_ids = set(skin['confirmed_ids'])
    soul_skin_ids = set(skin['confirmed_soul_ids'])
    check(soul_skin_ids <= skin_ids, 'soul appearance audit is not a subset of skin-only audit')
    check(not skin_ids & new_global, f'skin-only global leak: {sorted(skin_ids & new_global)}')
    check(not skin_ids & new_featured, f'skin-only featured leak: {sorted(skin_ids & new_featured)}')
    combat_souls = {r['id'] for r in skin['retained_counterexamples'] if r['global_pool']}
    check(not combat_souls - new_global,
          f'normal soul-named combat weapon removed: {sorted(combat_souls - new_global)}')

    # Every explicit field is checked against its audited replacement, including
    # fields already normalized by the preceding soul consolidation step.
    names_by_path = {}
    for row in name_audit:
        names_by_path.setdefault(row['path'], []).append(row)
    checked_fields = 0
    for rel, rows in names_by_path.items():
        text = (root / 'script' / rel).read_text('utf-8-sig')
        fields = [(m[1], m[2][1:-1]) for m in NAME.finditer(text)]
        for row in rows:
            check((row['tag'], row['after']) in fields,
                  f"missing normalized {row['tag']} in {rel}: {row['after']!r}")
            check((row['tag'], row['before']) not in fields,
                  f"retired {row['tag']} remains in {rel}: {row['before']!r}")
            checked_fields += 1
    protected_bare = all_name_audit.get('bare', [])
    for row in protected_bare:
        text = (root / 'script' / row['path']).read_text('utf-8-sig')
        fields = [(m[1], m[2][1:-1]) for m in NAME.finditer(text)]
        check((row['tag'], row['before']) in fields,
              f"literal old-word name was altered without evidence: {row['path']}")

    # The name pass is deliberately performed after soul integration. Its ZIP
    # therefore contains the precise intermediate sources, not a pre-integration
    # baseline that would mistake authorized icon/reference work for name edits.
    applied = read_json(names_path / 'applied.json')
    paths = [r['path'] for r in applied['files']]
    check(len(paths) == len(set(paths)), 'duplicate source paths in names applied report')
    check(len(paths) == applied['changed_files'], 'names applied file count mismatch')
    renames = {r['before']: r['after'] for r in name_audit}
    references = re.compile('|'.join(re.escape(s) for s in sorted(renames, key=len, reverse=True)))
    strings_changed = 0
    replacements = 0
    with zipfile.ZipFile(names_path / 'before-text.zip') as before:
        for rel in paths:
            old = before.read(rel).decode('utf8')
            new = (root / 'script' / rel).read_bytes().decode('utf8')
            old_strings = list(STRING.finditer(old))
            new_strings = list(STRING.finditer(new))
            # Independent lexical comparison keeps every tag, numeric token,
            # reference outside quoted prose, BOM and line ending unchanged.
            check(STRING.sub('`TEXT`', old) == STRING.sub('`TEXT`', new),
                  f'non-text data changed during name normalization: {rel}')
            check(len(old_strings) == len(new_strings), f'string structure changed: {rel}')
            for a, b in zip(old_strings, new_strings):
                av, bv = a[0], b[0]
                expected, count = references.subn(lambda m: renames[m[0]], av)
                check(bv == expected, f'unreviewed text replacement in {rel}: {av[:80]!r}')
                if av != bv:
                    strings_changed += 1
                replacements += count
    check(replacements == applied['references'], 'quoted name-reference count differs from applied report')

    result = dict(
        ok=not failures,
        global_before=len(old_global), global_after=len(new_global),
        reviewed_exclusions=len(denied),
        legacy_duplicate_exclusions=len(duplicate_ids),
        activity_exclusions=len(activity_ids),
        activity_duplicate_overlap=len(activity_ids & duplicate_ids),
        removed_global=len(old_global - new_global),
        removed_featured=len(denied & old_featured),
        removed_activity_global=len(activity_ids & old_global - new_global),
        removed_activity_featured=len(activity_ids & old_featured - new_featured),
        all_retained_counterparts=not no_counterpart,
        protected_mythic_primeval=len(high_before),
        soul_appearance_excluded=len(soul_skin_ids),
        all_skin_only_excluded=len(skin_ids),
        normal_soul_weapons_retained=len(combat_souls),
        explicit_name_fields=checked_fields,
        protected_bare_old_name_fields=len(protected_bare),
        names_text_only_files=len(paths),
        changed_quoted_strings=strings_changed,
        name_reference_replacements=replacements,
        featured_removed_unrelated=sorted((old_featured - new_featured) - denied),
        featured_added=sorted(new_featured - old_featured),
        failures=failures,
    )
    return result


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--work', type=Path, required=True)
    ap.add_argument('--root', type=Path, default=ROOT)
    ap.add_argument('--policy', type=Path)
    ap.add_argument('--names', type=Path)
    ap.add_argument('--activity-manifest', type=Path)
    ap.add_argument('--out', type=Path)
    args = ap.parse_args()
    policy = args.policy or args.work.parent / 'policy.json'
    names = args.names or args.work / 'names'
    result = verify(args.root, args.work, policy, names, args.activity_manifest)
    output = args.out or args.work / 'legacy-verification.json'
    output.write_text(json.dumps(result, ensure_ascii=False, indent=2), 'utf8')
    print(json.dumps(result, ensure_ascii=False))
    raise SystemExit(0 if result['ok'] else 1)


if __name__ == '__main__':
    main()
