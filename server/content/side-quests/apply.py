"""Author side-quest terminal/common rewards from current registered QSTs."""
from collections import Counter
from difflib import SequenceMatcher
from pathlib import Path
import argparse
import json
import re
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / 'script'
TAG = re.compile(r'(?m)^\[([^\]\r\n]+)\][ \t]*\r?\n')


def section(text, name):
    matches = list(TAG.finditer(text))
    return [text[m.end():matches[i + 1].start() if i + 1 < len(matches) else len(text)].strip()
            for i, m in enumerate(matches) if m[1] == name]


def index(path):
    text = path.read_text(encoding='utf-8-sig')
    return {int(ident): re.sub(r'\\+', '/', value.strip('` \t').lower())
            for ident, value in re.findall(r'(?m)^\s*(\d+)[ \t]*\r?\n[ \t]*([^\r\n]+)', text)}


def award_kind(level, bands):
    return next(kind for low, high, kind in bands if low <= level <= high)


def encode_source(text, before):
    """Keep each unchanged original line's newline, including mixed LSTs."""
    if before is None:
        return text.encode('utf-8-sig')
    old = before.decode('utf-8-sig').splitlines(keepends=True)
    old_values = [line.rstrip('\r\n') for line in old]
    new = text.splitlines()
    newline = '\r\n' if before.count(b'\r\n') else '\n'
    result = []
    for kind, a, b, c, d in SequenceMatcher(a=old_values, b=new, autojunk=False).get_opcodes():
        if kind == 'equal':
            result.extend(old[a:b])
        elif kind in ('insert', 'replace'):
            result.extend(line + newline for line in new[c:d])
    for i in range(len(result) - 1):
        if not result[i].endswith(('\r', '\n')):
            result[i] += newline
    encoding = 'utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf-8'
    return ''.join(result).encode(encoding)


def prepare(work, apply=False):
    cfg = json.loads((HERE / 'design.json').read_text(encoding='utf8'))
    bindings_path = HERE / 'quests.json'
    original = {}
    if bindings_path.exists():
        original = {q['id']: q for q in json.loads(bindings_path.read_text(encoding='utf8'))['quests']}
    quests = {}
    for ident, relative in index(SCRIPT / 'list/quest.lst').items():
        text = (SCRIPT / relative).read_text(encoding='utf-8-sig')
        grades = section(text, 'grade')
        if len(grades) != 1 or grades[0].strip('[]`') not in cfg['dynamic_grades']:
            continue
        grade = grades[0].strip('[]`')
        levels = list(map(int, section(text, 'level')[0].split()))
        previous = original.get(ident, {})
        quests[ident] = {'id': ident, 'path': relative, 'grade': grade,
                         'name': section(text, 'name')[0].strip('`'),
                         'original_level': previous.get('original_level', levels[0]),
                         'original_maximum_level': previous.get('original_maximum_level', levels[1]),
                         'unlock_level': levels[0], 'maximum_level': levels[1],
                         'reward_type': section(text, 'reward type'),
                         'prerequisites': [int(x) for value in section(text, 'pre required quest') for x in re.findall(r'\d+', value)],
                         'relations': [int(x) for value in section(text, 'relation quest') for x in re.findall(r'\d+', value)]}
    retired_path = HERE / 'disabled-abyss-quests.json'
    retired = {}
    if retired_path.exists():
        retired = {q['id']: q for q in json.loads(retired_path.read_text(encoding='utf8'))['quests']}
    disabled = {ident for ident, q in quests.items()
                if q['reward_type'] in (['[inferno challenge]'], ['[cosmo challenge]'])}
    # Only walk the qualification chain's own QSTs; a story prerequisite is
    # an unlock gate and must never retire a main quest with its side branch.
    while True:
        before = set(disabled)
        for ident, q in quests.items():
            if not q['path'].startswith('n_quest/hell/'):
                continue
            if ident in disabled:
                disabled.update(p for p in q['prerequisites'] + q['relations']
                                if p in quests and quests[p]['path'].startswith('n_quest/hell/'))
            elif any(p in disabled for p in q['prerequisites'] + q['relations']):
                disabled.add(ident)
        if disabled == before:
            break
    retired.update((ident, quests[ident]) for ident in disabled)
    quests = {ident: q for ident, q in quests.items() if ident not in retired}
    edges = set()
    for q in quests.values():
        edges.update((p, q['id']) for p in q['prerequisites'] if p in quests)
        edges.update((q['id'], p) for p in q['relations'] if p in quests)
    connected = {ident for pair in edges for ident in pair}
    parents = {a for a, _ in edges}
    rewards = {}
    incomplete = []
    for ident, q in quests.items():
        if any(kind in cfg['ignored_reward_types'] for kind in q['reward_type']):
            continue
        numbered = re.search(r'(\d+)\s*/\s*(\d+)', q['name'])
        if numbered and int(numbered[1]) < int(numbered[2]):
            if ident in connected and ident not in parents:
                incomplete.append(ident)
            continue
        if ident in connected and ident not in parents:
            rewards[ident] = ('chain_final', award_kind(q['original_level'], cfg['chain_rewards']))
        elif ident not in connected and q['grade'] in ('common', 'common unique'):
            rewards[ident] = ('standalone_common', award_kind(q['original_level'], cfg['standalone_common_rewards']))
    policy_text = (SCRIPT / 'etc/localworldequipment.cos').read_text(encoding='utf-8-sig')
    policy = json.loads(policy_text.split('`', 2)[1])
    equipment = {row['id']: row for row in policy['equipment']}
    regional = {ident for row in policy['dungeons'] for ident in row['items']}
    pools = {kind: sorted(ident for ident in regional if equipment[ident]['rarity'] == pot['rarity'])
             for kind, pot in cfg['pots'].items()}
    if any(not pool for pool in pools.values()):
        raise ValueError('current regional loot must supply each reward quality')
    changes = {}

    def edit(relative, source):
        path = SCRIPT / relative
        before = path.read_bytes() if path.exists() else None
        after = encode_source(source, before)
        if before != after:
            changes[relative] = (before, after)

    # Keep source unlock levels; remove obsolete upper-level expiry and ask
    # the native reward preview to use the current character's level.
    for q in quests.values():
        text = (SCRIPT / q['path']).read_text(encoding='utf-8-sig')
        text = re.sub(r'(\[level\][ \t]*\n[ \t]*\d+[ \t]+)\d+',
                      lambda m: m[1] + '10000', text, count=1)
        if section(text, 'ignore quest level 4 exp'):
            text = re.sub(r'(\[ignore quest level 4 exp\][ \t]*\n[ \t]*)\d+',
                          lambda m: m[1] + '1', text, count=1)
        else:
            text = text.rstrip() + '\n[ignore quest level 4 exp]\n\t1\n'
        q['maximum_level'] = 10000
        edit(q['path'], text)
    index_text = (SCRIPT / 'list/quest.lst').read_text(encoding='utf-8-sig')
    for ident in sorted(retired):
        index_text = re.sub(r'(?m)^[ \t]*' + str(ident) + r'[ \t]*\n[ \t]*[^\r\n]+\n?', '', index_text)
    edit('list/quest.lst', index_text)

    stack_index = index(SCRIPT / 'list/stackable.lst')
    additions = []
    for kind, pot in cfg['pots'].items():
        relative = f'stackable/local_side_quest/pot_{pot["id"]}.stk'
        expected = relative
        if pot['id'] in stack_index and stack_index[pot['id']] != expected:
            raise ValueError(f'item ID {pot["id"]} is already owned by another item')
        if pot['id'] not in stack_index:
            additions.append(f'\t{pot["id"]}\n\t{expected}\n')
        quality = {'unique': '神器', 'legendary': '传说', 'epic': '史诗'}[kind]
        rows = '\n'.join(f'\t{ident}\t1000\t1' for ident in pools[kind])
        source = (f'#PVF_File\n[name]\n\t`{pot["name"]}`\n[explain]\n'
                  f'\t`开启后，随机获得1件地区掉落的{quality}装备。`\n[flavor text]\n\t`开启 : 右键`\n'
                  f'[grade]\n\t1\n[rarity]\n\t{pot["rarity"]}\n[usable job]\n\t[all]\n[/usable job]\n'
                  '[attach type]\n\t[trade]\n[minimum level]\n\t1\n[icon]\n\tItem/stackable/consumption.img\n'
                  f'\t{pot["icon"]}\n[field image]\n\tItem/FieldImage.img\n\t34\n[stackable type]\n\t[booster]\n\t0\n'
                  f'[move wav]\n\tBONE_TOUCH\n[booster info]\n[equipment]\n\t1\n{rows}\n[/equipment]\n[/booster info]\n')
        edit(relative, source)
    if additions:
        path = SCRIPT / 'list/stackable.lst'
        edit('list/stackable.lst', path.read_text(encoding='utf-8-sig').rstrip() + '\n' + ''.join(additions))
    for ident, (reason, kind) in rewards.items():
        q = quests[ident]
        path = SCRIPT / q['path']
        text = (changes[q['path']][1].decode('utf-8-sig') if q['path'] in changes
                else path.read_text(encoding='utf-8-sig'))
        pot_id = cfg['pots'][kind]['id']
        reward_type = section(text, 'reward type')
        if reward_type != ['[item]']:
            raise ValueError(f'quest {ident}: unsupported reward type {reward_type}')
        block = re.search(r'(?ms)^\[reward int data\][ \t]*\n(.*?)^\[/reward int data\]', text)
        if block is None:
            if reward_type != ['[item]']:
                raise ValueError(f'quest {ident}: missing legacy reward data')
            text = text.rstrip() + f'\n[reward int data]\n\t{pot_id}\t1\n[/reward int data]\n'
        elif pot_id not in [int(n) for n in re.findall(r'-?\d+', block[1])]:
            text = text[:block.end(1)] + f'\t{pot_id}\t1\n' + text[block.end(1):]
        edit(q['path'], text)
        q.update(reward_policy=reason, reward_pot=pot_id, reward_quality=kind)
    body = {'version': 1, 'quests': list(quests.values()), 'edges': sorted(edges), 'incomplete_numbered_chains': incomplete}
    work.mkdir(parents=True, exist_ok=True)
    report = {'apply': apply, 'dynamic_quests': len(quests), 'grades': dict(Counter(q['grade'] for q in quests.values())),
              'reward_count': len(rewards), 'reward_policies': dict(Counter(reason for reason, _ in rewards.values())),
              'reward_qualities': dict(Counter(kind for _, kind in rewards.values())),
              'disabled_abyss_quests': sorted(retired),
              'pool_counts': {kind: len(pool) for kind, pool in pools.items()}, 'incomplete_numbered_chains': incomplete,
              'changed': len(changes), 'added': sum(before is None for before, _ in changes.values())}
    (work / 'plan.json').write_text(json.dumps(body, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    (work / 'report.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    (work / 'paths.txt').write_text(''.join(relative + '\n' for relative in sorted(changes)), encoding='utf8')
    if apply:
        for relative, (before, _) in changes.items():
            path = SCRIPT / relative
            if (path.read_bytes() if path.exists() else None) != before:
                raise RuntimeError('script changed during reward authoring: ' + relative)
        with zipfile.ZipFile(work / 'before.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
            for relative, (before, _) in changes.items():
                if before is not None:
                    archive.writestr(relative, before)
        for relative, (_, after) in changes.items():
            target = SCRIPT / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(after)
        bindings_path.write_text(json.dumps(body, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
        retired_path.write_text(json.dumps({'version': 1, 'quests': list(retired.values())}, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
        header = ROOT / '补丁合集/quest-level/quest_level_data.h'
        header.parent.mkdir(parents=True, exist_ok=True)
        header.write_text('#pragma once\nnamespace quest_level {\ninline constexpr unsigned DynamicQuests[]{\n' +
                          ','.join(str(ident) for ident in sorted(quests)) + '\n};\n}\n', encoding='utf8')
    print(json.dumps(report, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    prepare(args.work, args.apply)
