"""Apply the explicit, whole-item speed design. No amount/name classifier is used."""
from __future__ import annotations

import argparse
from functools import lru_cache
import json
from pathlib import Path
import re
import zipfile

HERE = Path(__file__).resolve().parent
DESIGN = HERE / 'speed-design.json'


@lru_cache(maxsize=2)
def load_design(path=DESIGN):
    return json.loads(Path(path).read_text(encoding='utf-8-sig'))


def matching_changes(text, changes, relative):
    """The design supplies exact edits, after the item's combined effect was decided."""
    newline = '\r\n' if '\r\n' in text else '\n'
    for change in changes:
        before = change['before'].replace('\r\n', '\n').replace('\n', newline)
        after = change['after'].replace('\r\n', '\n').replace('\n', newline)
        count = text.count(before)
        if not count:
            if not after or after in text:
                continue
            raise ValueError(f'{relative}: design fragment is absent')
        if count != 1 and not change.get('replace_all', False):
            raise ValueError(f'{relative}: design fragment occurs {count} times')
        if not after and not before.endswith(newline):
            # FromText compiles a bare blank line as an empty S03 tag.  Removing
            # a complete field/block must consume its physical line ending too.
            whole_lines = re.compile(r'(?m)^' + re.escape(before) +
                                     r'(?:' + re.escape(newline) + r'|\Z)')
            if len(list(whole_lines.finditer(text))) == count:
                text = whole_lines.sub('', text, count=0 if change.get('replace_all', False) else 1)
                continue
        text = text.replace(before, after, -1 if change.get('replace_all', False) else 1)
    return text


def settle(relative, text, design=None):
    """Finish a domain-generated item with its explicit current speed design."""
    if design is None:
        if not DESIGN.is_file():
            return text
        design = load_design()
    key = relative.replace('\\', '/').casefold()
    for family in design['families']:
        for target in family['targets']:
            if target['path'].replace('\\', '/').casefold() == key:
                text = matching_changes(text, target['changes'], relative)
    return text


def apply(root, work, design_path=DESIGN):
    design = load_design(design_path)
    planned = {}
    family_counts = {}
    for family in design['families']:
        count = 0
        for target in family['targets']:
            if not target['changes']:
                continue
            relative = target['path'].replace('\\', '/')
            path = root / 'script' / relative
            before = planned.get(relative, (path.read_bytes(), None))[0]
            current = planned.get(relative, (None, before))[1]
            after = matching_changes(current.decode('utf-8'), target['changes'], relative).encode('utf-8')
            if after != current:
                count += 1
            planned[relative] = (before, after)
        family_counts[family['name']] = family_counts.get(family['name'], 0) + count
    changed = {p: pair for p, pair in planned.items() if pair[0] != pair[1]}
    work.mkdir(parents=True, exist_ok=True)
    if changed:
        original_path = work / '速度重设计前值.zip'
        with zipfile.ZipFile(original_path, 'a', compression=zipfile.ZIP_DEFLATED) as archive:
            saved = set(archive.namelist())
            for relative, (before, after) in changed.items():
                if relative not in saved:
                    archive.writestr(relative, before)
                (root / 'script' / relative).write_bytes(after)
    path_list = work / '速度重设计清单.txt'
    previous = set(path_list.read_text(encoding='utf-8').splitlines()) if path_list.is_file() else set()
    paths = sorted(previous | set(changed))
    path_list.write_text(''.join(p + '\n' for p in paths), encoding='utf-8')
    result = {'changed_this_run': len(changed), 'total_files': len(paths), 'families': family_counts, 'paths': paths}
    (work / '速度重设计实施.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps({'changed_this_run': len(changed), 'total_files': len(paths)}, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, required=True)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--design', type=Path, default=DESIGN)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve(), args.design.resolve())
