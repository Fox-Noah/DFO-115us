"""Author guarded awakening and equipment-unlock hints in the active DSTR."""
import argparse
import json
import re
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'skill-variation-access'))
sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'Server/server/content/talent-skills'))
from dstr_codec import unwrap, wrap
import awakening_levels

ROWS = {
    100088257: (1, 50, '50级达成后可以觉醒'),
    100088976: (3, 100, '角色达到100级后可进行三次觉醒。'),
    100088975: (3, 100, '角色达到100级后可进行三次自我觉醒。'),
    101034707: (1, 50, '达到50级后可进行一次觉醒。'),
    101034706: (1, 50, '达到50级后可进行一次自我觉醒。'),
    101034705: (2, 75, '达到75级后可进行二次觉醒。'),
    101034704: (2, 75, '达到75级后可进行二次自我觉醒。'),
    101034703: (3, 100, '达到100级后可进行三次觉醒。'),
    101034702: (3, 100, '达到100级后可进行三次自我觉醒。'),
    90034: (1, 50, "When you reach Lv. 50, character improvement called 'Awakening' becomes available.\\n \\nThis will grant new powerful skills to your character. There are various materials needed for Awakening, so be prepared!"),
}

SLOT_ROWS = {
    101034701: ('support', 60, '达到60级后开启辅助装备栏。 '),
    101034700: ('magic stone', 65, '达到65级后开启魔法石栏。'),
    101034699: ('earring', 90, '达到90级后开启耳环栏。'),
}

OPEN_SLOT_HINTS = {
    101034701: ('辅助装备栏默认开放。', 30),
    101034700: ('魔法石栏默认开放。', 35),
    101034699: ('耳环栏默认开放。', 50),
    101039223: ('誓约栏默认开放。', 115),
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['apply', 'revert'])
    parser.add_argument('--client', type=Path, default=Path(__file__).resolve().parents[2])
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    config = awakening_levels.load(args.client / 'Server/server/content/talent-skills/awakening-levels.json')
    levels = {row['stage']: row['minimum_level'] for row in config['stages']}
    slot_levels = {row['name']: row['minimum_level'] for row in config['equipment_slots']}
    path = args.client / 'dstr.dat'
    raw = path.read_bytes()
    source, size = unwrap(raw)
    updated = source
    changes = []
    rows = [(ident, levels[stage], old_level, before)
            for ident, (stage, old_level, before) in ROWS.items()]
    rows += [(ident, slot_levels[name], old_level, before)
             for ident, (name, old_level, before) in SLOT_ROWS.items()]
    rows.append((101039223, config['equipment_minimum_level'], 115, '到达115级后， 可以装备誓约。'))
    for ident, level, old_level, before in rows:
        after = before.replace(str(old_level), str(level), 1)
        accepted = {before, after}
        if ident in OPEN_SLOT_HINTS:
            hint, previous_level = OPEN_SLOT_HINTS[ident]
            accepted.add(before.replace(str(old_level), str(previous_level), 1))
            after = hint
            accepted.add(after)
        pattern = re.compile(rf'(?m)^({ident}>)([^\r\n]*)')
        matches = list(pattern.finditer(updated))
        if len(matches) != 1 or matches[0][2] not in accepted:
            raise RuntimeError(f'Unexpected progression hint at {ident}; no write')
        value = before if args.action == 'revert' else after
        if matches[0][2] != value:
            changes.append({'id': ident, 'before': matches[0][2], 'after': value})
            updated = pattern.sub(lambda match: match[1] + value, updated)
    args.work.mkdir(parents=True, exist_ok=True)
    (args.work / 'dstr-changes.json').write_text(json.dumps(changes, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    if updated != source:
        encoded = wrap(updated, size)
        with path.open('r+b') as stream:
            if stream.read() != raw:
                raise RuntimeError('DSTR changed during authoring; no write')
            stream.seek(0)
            stream.write(encoded)
            stream.truncate()
        actual, _ = unwrap(path.read_bytes())
        if actual != updated:
            raise RuntimeError('DSTR write differs from authored text')
    print(json.dumps({'modified_dstr_rows': len(changes), 'bytes': size, 'action': args.action}))


if __name__ == '__main__':
    sys.stdout.reconfigure(encoding='utf8')
    main()
