"""Replay the recorded early monster attack cells and write the PVF path list."""
import argparse
import json
from pathlib import Path

from apply_hp_growth import ROOT, read_table


PLAN_PATH = Path(__file__).with_name('early-attack-cells.json')


def apply(work):
    plan = json.loads(PLAN_PATH.read_text('utf-8'))
    edits = []
    for table in plan['tables']:
        path = ROOT / 'script' / table['path']
        old = path.read_bytes()
        offset, cells, values = read_table(old, plan)
        new = old
        for row, (before, after) in reversed(list(enumerate(zip(table['before'], table['after'])))):
            for column, expected, target in reversed(list(zip(plan['columns'], before, after))):
                index = row * plan['row_width'] + column
                if values[index] not in (expected, target):
                    raise ValueError(f"{table['path']} L{row + 1} column {column}: unexpected {values[index]}")
                token = cells[index]
                new = new[:offset + token.start()] + str(target).encode('ascii') + new[offset + token.end():]
        if new != old:
            edits.append((path, old, new))
    work.mkdir(parents=True, exist_ok=True)
    paths = []
    for path, old, new in edits:
        relative = path.relative_to(ROOT / 'script')
        snapshot = work / 'before' / relative
        snapshot.parent.mkdir(parents=True, exist_ok=True)
        with snapshot.open('xb') as backup:
            backup.write(old)
        if path.read_bytes() != old:
            raise ValueError(f'Concurrent source change: {relative}')
        path.write_bytes(new)
        paths.append(relative.as_posix())
    (work / 'paths.txt').write_text(''.join(path + '\n' for path in paths), 'utf-8')
    print(json.dumps({'revision': plan['revision'], 'modified': len(paths)}, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', required=True, type=Path)
    apply(parser.parse_args().work)
