"""Publish awakening and special-equipment unlock levels to their consumers."""
import argparse
import json
import re
import zipfile
from collections import Counter
from pathlib import Path
import content as c
import awakening_levels


def retime_level_actions(source, stages, slots):
    """One action row per level, as required by the live Odyssey parser."""
    levels = {name + ' awakening': stage['minimum_level']
              for name, stage in zip(('first', 'second', 'third'), stages)}
    for slot in slots:
        for action in ('unlock ' + slot['name'], slot['name'] + ' item'):
            levels[action] = None
    fallback_level = int(re.search(r'(?m)^\[max level limit\]\r?\n[ \t]*(\d+)', source)[1])
    ending = '\r\n' if '\r\n' in source else '\n'
    section = re.compile(r'(?ms)(^\[level action\]\r?\n)(.*?)(^\[/level action\])')
    action = re.compile(r'(?ms)^\[action data\]\r?\n(.*?)^\[/action data\]\r?\n?')

    def rewrite(match):
        body = match[2]
        blocks = list(action.finditer(body))
        if not blocks:
            raise ValueError('Missing awakening level actions')
        grouped = {}
        for block in blocks:
            cells = [line.strip() for line in block[1].splitlines() if line.strip()]
            level = int(cells[0])
            for name in cells[1:]:
                # Slots are granted by the saved-inventory default, so no
                # unlock or associated gift action remains in either version.
                if name in levels and levels[name] is None:
                    continue
                # The remaining maximum-level catch-up actions stay at their
                # original level; only normal awakening rows are retimed.
                target = levels.get(name, level) if level != fallback_level else level
                actions = grouped.setdefault(target, [])
                if name not in actions:
                    actions.append(name)
        rendered = ''.join('[action data]' + ending + '\t' + str(level) + ending +
                           ''.join('\t' + name + ending for name in grouped[level]) +
                           '[/action data]' + ending for level in sorted(grouped))
        return match[1] + body[:blocks[0].start()] + rendered + body[blocks[-1].end():] + match[3]

    result, count = section.subn(rewrite, source)
    if count != 2:
        raise ValueError('Expected the two native level-action versions')
    return result


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--work', required=True, type=Path)
    args = parser.parse_args()
    args.work.mkdir(parents=True, exist_ok=True)
    config = awakening_levels.load()
    stages = config['stages']
    slots = config['equipment_slots']
    design = c.load_design()
    levels = {row['original_active_level']: row['minimum_level'] for row in stages}
    paths = {}
    identities = []
    for skill in design['skills']:
        if skill['kind'] != 'awakening':
            continue
        level = levels[skill['required'][0]]
        rel = skill['path']
        if rel in paths and paths[rel] != level:
            raise ValueError('Shared awakening skill has different level requirements: ' + rel)
        paths[rel] = level
        identities.append((skill, level))

    changes = {}
    for rel, level in paths.items():
        path = c.SCRIPT / rel
        before = path.read_bytes()
        source = before.decode('utf-8-sig')
        _, begin, end, _ = c.meta(source)['required level']
        body = source[begin:end]
        updated, count = re.subn(r'(?m)^(\s*)\d+([ \t]*\r?)$',
                                lambda match: match[1] + str(level) + match[2], body, count=1)
        if count != 1:
            raise ValueError('Expected one required-level integer: ' + rel)
        after = (source[:begin] + updated + source[end:]).encode(
            'utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf8')
        if before != after:
            changes['script/' + rel] = (before, after)

    for skill, level in identities:
        skill['new_required'] = level

    # The native quest/level-acceleration manager reads the second cell as the
    # threshold. Each named action moves independently even if rows were merged.
    rel = 'etc/levelacceleration/levelacceleration.etc'
    before = (c.SCRIPT / rel).read_bytes()
    source = before.decode('utf-8-sig')
    for stage, name in zip(stages, ('first', 'second', 'third')):
        pattern = r'(\[' + name + r' awakening dungeon\]\r?\n[ \t]*\d+[ \t]+)\d+'
        source, count = re.subn(pattern, lambda match: match[1] + str(stage['minimum_level']), source)
        if count != 1:
            raise ValueError('Expected one native awakening dungeon row: ' + name)
    for slot in slots:
        pattern = r'(\[' + slot['name'] + r' slot dungeon\]\r?\n[ \t]*\d+[ \t]+)\d+'
        source, count = re.subn(pattern, lambda match: match[1] + str(slot['minimum_level']), source)
        if count != 1:
            raise ValueError('Expected one native equipment slot dungeon row: ' + slot['name'])
    source = retime_level_actions(source, stages, slots)
    after = source.encode('utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf8')
    if before != after:
        changes['script/' + rel] = (before, after)

    # Retire the actual registered unlock/gift quests, preserving their source
    # files and all other quest identities. Already absent legacy IDs are inert.
    rel = 'list/quest.lst'
    before = (c.SCRIPT / rel).read_bytes()
    source = before.decode('utf-8-sig')
    retired = set(config['retired_equipment_slot_quests'])
    removed = []
    row = re.compile(r'(?m)^[ \t]*(\d+)[ \t]*\r?\n[ \t]*\S+\.qst[ \t]*\r?\n?')
    def retire(match):
        if int(match[1]) in retired:
            removed.append(int(match[1]))
            return ''
        return match[0]
    source = row.sub(retire, source)
    after = source.encode('utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf8')
    if before != after:
        changes['script/' + rel] = (before, after)

    design['awakening_level_config'] = 'awakening-levels.json'
    target = str(c.DESIGN.relative_to(c.ROOT)).replace('\\', '/')
    changes[target] = (c.DESIGN.read_bytes(),
                       (json.dumps(design, ensure_ascii=False, separators=(',', ':')) + '\n').encode('utf8'))

    server = 'Server/server/work/dfo-lan/'
    target = server + 'configs/normal-awakening-rules.json'
    before = (c.ROOT / target).read_bytes()
    policy = json.loads(before)
    for row, stage in zip(policy['stages'], stages):
        if row['stage'] != stage['stage']:
            raise ValueError('Awakening policy stage order differs')
        row['minimum_level'] = stage['minimum_level']
    changes[target] = (before, (json.dumps(policy, ensure_ascii=False, indent=2) + '\n').encode('utf8'))

    values = ', '.join(str(row['minimum_level']) for row in stages)
    generated = {
        server + 'internal/character/awakening_levels_generated.go':
            '// Code generated by apply_awakening_levels.py; DO NOT EDIT.\n'
            'package character\n\n'
            'var defaultAwakeningLevels = [...]byte{0, ' + values + '}\n',
        '补丁合集/awakening-access/awakening_levels.h':
            '// Generated by apply_awakening_levels.py; do not edit.\n'
            '#pragma once\nnamespace awakening_access {\n'
            'inline constexpr int Levels[]{' + values + '};\n'
            'inline constexpr int EquipmentMinimumLevel = ' + str(config['equipment_minimum_level']) + ';\n}\n'
    }
    for target, source in generated.items():
        path = c.ROOT / target
        changes[target] = (path.read_bytes() if path.exists() else None, source.encode('utf8'))

    changes = {rel: pair for rel, pair in changes.items() if pair[0] != pair[1]}
    baseline = args.work / 'before-awakening-sources.zip'
    with zipfile.ZipFile(baseline, 'a' if baseline.exists() else 'w', zipfile.ZIP_DEFLATED) as archive:
        known = set(archive.namelist())
        for rel, (before, _) in changes.items():
            if before is not None and rel not in known:
                archive.writestr(rel, before)
    for rel, (before, after) in changes.items():
        path = c.ROOT / rel
        if (path.read_bytes() if path.exists() else None) != before:
            raise RuntimeError('Source changed during authoring: ' + rel)
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(after)
    script_paths = [rel[7:] for rel in changes if rel.startswith('script/')]
    manifest = args.work / 'paths.txt'
    previous = manifest.read_text(encoding='utf8').splitlines() if manifest.exists() else []
    manifest.write_text('\n'.join(dict.fromkeys(previous + script_paths)) + '\n', encoding='utf8')
    summary = {'active_identities': len(identities), 'active_files': len(paths),
               'modified_scripts': len(script_paths),
               'levels': dict(Counter(level for _, level in identities)),
               'equipment_slots': {row['name']: row['minimum_level'] for row in slots},
               'retired_registered_quests': removed,
               'modified_author_files': [rel for rel in changes if not rel.startswith('script/')]}
    (args.work / 'author-result.json').write_text(json.dumps(summary, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps(summary, ensure_ascii=False))


if __name__ == '__main__':
    main()
