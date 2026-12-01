"""Apply the five-second display threshold to explicit equipment text paths."""
from pathlib import Path
from collections import Counter
import argparse
import json
import sys
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parent.parent / 'custom-options'))
from presentation import format_equipment_script


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, required=True)
    parser.add_argument('--paths', type=Path, required=True)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    args.work.mkdir(parents=True, exist_ok=True)
    pending = []
    for rel in args.paths.read_text('utf-8-sig').splitlines():
        if not rel or rel.startswith('#'):
            continue
        path = args.root / 'script' / rel
        before = path.read_bytes()
        source = before.decode('utf-8')
        after = format_equipment_script(source).encode('utf-8')
        if after != before:
            pending.append((rel, path, before, after))
    with zipfile.ZipFile(args.work / 'text-before.zip', 'a', zipfile.ZIP_DEFLATED) as saved:
        present = set(saved.namelist())
        for rel, path, before, after in pending:
            if path.read_bytes() != before:
                raise RuntimeError('Concurrent source change: ' + rel)
            if rel not in present:
                saved.writestr(rel, before)
            path.write_bytes(after)
    paths = [row[0] for row in pending]
    (args.work / 'paths.txt').write_text(''.join(p + '\n' for p in paths), 'utf-8')
    report = {'modified': len(paths), 'added': 0,
              'by_root': dict(Counter(p.split('/')[0] for p in paths)),
              'effect_data_changed': False, 'paths': paths}
    (args.work / 'result.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', 'utf-8')
    print(json.dumps({k:v for k,v in report.items() if k != 'paths'}, ensure_ascii=False))


if __name__ == '__main__':
    main()
