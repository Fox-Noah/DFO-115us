"""Generate the local elemental-damage rule table used by DNFUI."""
from pathlib import Path
import argparse
import json
import zipfile

ROOT = Path(__file__).resolve().parents[5]
ELEMENTS = {'fire': 0, 'water': 1, 'dark': 2, 'light': 3}


def generate(source):
    data = json.loads(source)
    if data.get('schema') != 1:
        raise ValueError('Unsupported elemental damage rule schema')
    rules = data['rules']
    lines = [
        '#pragma once',
        '#include <array>',
        'namespace elemental_damage_data {',
        'struct Rule { std::array<unsigned,13> members; unsigned minimum; int targetStatus; unsigned element; double percent; };',
        f'inline constexpr std::array<Rule,{len(rules)}> Rules{{{{',
    ]
    for rule in rules:
        members = [int(value) for value in rule['members']]
        minimum = int(rule['minimum_pieces'])
        status = int(rule['target_status'])
        element = ELEMENTS[rule['element']]
        percent = float(rule['percent'])
        if not 1 <= len(members) <= 13 or len(set(members)) != len(members):
            raise ValueError('A rule must have 1 to 13 distinct equipment identities')
        if not 1 <= minimum <= len(members) or status < -1 or percent <= 0:
            raise ValueError('Invalid elemental damage rule')
        values = members + [0] * (13 - len(members))
        lines.append('    {{{' + ','.join(map(str, values)) + '}},' +
                     f'{minimum},{status},{element},{percent:.6f}' + '},')
    lines += ['}};', '}', '']
    return '\n'.join(lines).encode('utf-8')


def apply(root, work):
    source = root / 'Server/server/content/equipment-balance/elemental_damage/rules.json'
    target = root / '补丁合集/elemental-damage/data.h'
    before = target.read_bytes() if target.exists() else None
    after = generate(source.read_text(encoding='utf-8-sig'))
    work.mkdir(parents=True, exist_ok=True)
    if before != after:
        if before is not None:
            with zipfile.ZipFile(work / 'data-before.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
                archive.writestr('data.h', before)
        if (target.read_bytes() if target.exists() else None) != before:
            raise ValueError('Elemental rule header changed concurrently')
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(after)
    print(f'Generated {len(json.loads(source.read_text(encoding="utf-8-sig"))["rules"])} elemental damage rule(s).')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
