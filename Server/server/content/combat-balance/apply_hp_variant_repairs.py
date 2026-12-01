"""Apply only the authored stale HP cells in ordinary battle variants."""
import argparse
import json
import re
import zipfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / 'script'
DESIGN = HERE / 'hp-variant-repairs.json'


def canonical(path):
    return '/'.join(p for p in path.strip().strip('`').replace('\\', '/').lower().split('/') if p)


def hp_cell(text, tag, ordinal):
    pattern = re.compile(r'\[' + re.escape(tag) + r'\]\s*\*\s*(-?\d+)(?=\s|$)', re.I)
    cells = list(pattern.finditer(text))
    return cells[ordinal]


def apply(work, write=False, restore=False):
    design = json.loads(DESIGN.read_text('utf-8'))
    listing = (SCRIPT / 'list/monster.lst').read_text('utf-8-sig')
    registered = {int(i): canonical(p) for i, p in re.findall(
        r'(?m)^[ \t]*(\d+)[ \t]*\r?\n[ \t]*([^\r\n]+)', listing)}
    pending = []
    rows = []
    for row in design['variants']:
        if registered[row['template']] != row['path'] or registered[row['canonical_template']] != row['canonical_path']:
            raise ValueError(f'{row["path"]}: registered monster identity changed')
        original = (SCRIPT / row['path']).read_bytes()
        text = original.decode('utf-8')
        baseline = (SCRIPT / row['canonical_path']).read_bytes().decode('utf-8')
        if int(hp_cell(baseline, row['tag'], row['ordinal'])[1]) != row['after']:
            raise ValueError(f'{row["canonical_path"]}: canonical HP baseline changed; update the authored policy')
        cell = hp_cell(text, row['tag'], row['ordinal'])
        before, after = (row['after'], row['before']) if restore else (row['before'], row['after'])
        current = int(cell[1])
        if current not in (before, after):
            raise ValueError(f'{row["path"]}: unexpected HP {current}')
        begin, end = cell.span(1)
        rendered = (text[:begin] + str(after) + text[end:]).encode('utf-8')
        if rendered != original:
            pending.append((row['path'], original, rendered))
        rows.append({'template': row['template'], 'path': row['path'], 'before': current, 'after': after})
    work.mkdir(parents=True, exist_ok=True)
    if write:
        archive = work / 'hp-variants.before.zip'
        if pending and not archive.exists():
            with zipfile.ZipFile(archive, 'w', zipfile.ZIP_DEFLATED) as stream:
                for path, before, _ in pending:
                    stream.writestr(path, before)
        for path, before, after in pending:
            if (SCRIPT / path).read_bytes() != before:
                raise ValueError(f'{path}: source changed during authoring')
        for path, _, after in pending:
            (SCRIPT / path).write_bytes(after)
        for row in rows:
            actual = (SCRIPT / row['path']).read_bytes().decode('utf-8')
            policy = next(v for v in design['variants'] if v['path'] == row['path'])
            if int(hp_cell(actual, policy['tag'], policy['ordinal'])[1]) != row['after']:
                raise ValueError(f'{row["path"]}: source readback differs')
        (work / 'changed-paths.txt').write_text(''.join(path + '\n' for path, _, _ in pending), encoding='utf-8')
    receipt = {'apply': write, 'restore': restore, 'modified_files': len(pending),
               'modified_paths': [path for path, _, _ in pending], 'rows': rows}
    (work / 'hp-variant-author.json').write_text(json.dumps(receipt, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(receipt, ensure_ascii=False))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', required=True, type=Path)
    parser.add_argument('--apply', action='store_true')
    parser.add_argument('--restore', action='store_true')
    args = parser.parse_args()
    apply(args.work, args.apply, args.restore)


if __name__ == '__main__':
    main()
