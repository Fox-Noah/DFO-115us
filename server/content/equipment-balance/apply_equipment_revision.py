"""Apply the explicitly registered equipment revision, using current MAIN owners."""
import argparse
import json
from pathlib import Path
import re
import zipfile

from speed_design import matching_changes

HERE = Path(__file__).resolve().parent


def apply(root, work):
    revision = json.loads((HERE / 'equipment-revision-20261112.json').read_text('utf-8-sig'))
    targets = {}
    main_cache = {}
    for owner, operations in revision['main_operations'].items():
        main = json.loads((HERE / owner).read_text('utf-8-sig'))
        main_cache[owner] = main
        for row in main['roots']:
            indices = operations.get(str(row['root_id']), [])
            for index in indices:
                change = row['changes'][index]
                relative = change.get('target_path', row['root_path'])
                targets.setdefault(relative, []).append(change)
    for edit in revision.get('main_display_edits', []):
        owner = edit['owner']
        if owner not in main_cache:
            main_cache[owner] = json.loads((HERE / owner).read_text('utf-8-sig'))
        row = next(r for r in main_cache[owner]['roots'] if r['root_id'] == edit['root_id'])
        pattern = re.compile(r'(?m)^\[' + re.escape(edit['field']) + r'\][ \t]*\n[ \t]*`([^`]*)`')
        values = set()
        for change in row.get('changes', []):
            values.update(m[1] for m in pattern.finditer(change.get('after', '')))
        if len(values) != 1:
            raise ValueError('Current MAIN display is absent or ambiguous: ' + row['root_path'])
        before = edit['before_block']
        after = before[:before.index('`') + 1] + values.pop() + '`'
        targets.setdefault(edit['path'], []).append({'before': before, 'after': after,
            'replace_all': edit.get('expected_occurrences', 1) > 1})
    for family in revision['families']:
        for target in family['targets']:
            targets.setdefault(target['path'], []).extend(target['changes'])
    planned = []
    for relative, changes in targets.items():
        path = root / 'script' / relative
        raw = path.read_bytes()
        after = matching_changes(raw.decode('utf-8'), changes, relative).encode('utf-8')
        if after != raw:
            planned.append((relative, path, raw, after))
    work.mkdir(parents=True, exist_ok=True)
    if planned:
        with zipfile.ZipFile(work / 'equipment-before.zip', 'a', zipfile.ZIP_DEFLATED) as archive:
            saved = set(archive.namelist())
            for relative, path, raw, after in planned:
                if relative not in saved:
                    archive.writestr(relative, raw)
                path.write_bytes(after)
    listing = work / 'paths.txt'
    paths = set(listing.read_text('utf-8').splitlines()) if listing.exists() else set()
    paths.update(relative for relative, _, _, _ in planned)
    listing.write_text(''.join(path + '\n' for path in sorted(paths)), encoding='utf-8')
    result = {'changed_this_run': len(planned), 'total_files': len(paths)}
    (work / 'applied.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=HERE.parents[3])
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
