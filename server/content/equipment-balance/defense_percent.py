"""Write the explicit enemy-defense PVF data and concise descriptions to script/."""
from functools import lru_cache
from pathlib import Path
import argparse
import json
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
DESIGN = HERE / 'defense-percent-design.json'


@lru_cache(maxsize=2)
def load_design():
    return json.loads(DESIGN.read_text(encoding='utf-8-sig'))


def target(relative):
    key = relative.replace('\\', '/').lower()
    return next((row for row in load_design()['targets'] if row['path'].lower() == key), None)


def settle(relative, text):
    """Finish a producer result with the current approved defense and text edits."""
    row = target(relative)
    if not row:
        return text
    ending = '\r\n' if '\r\n' in text else '\n'
    for change in row.get('changes', []):
        before = change['before'].replace('\r\n', '\n').replace('\n', ending)
        after = change['after'].replace('\r\n', '\n').replace('\n', ending)
        if after in text:
            continue
        if before in text:
            text = text.replace(before, after)
        else:
            raise ValueError('Defense design source fragment changed: ' + relative)
    return text


def apply(work):
    design = load_design()
    script = ROOT / 'script'
    planned = {}
    for row in design['targets']:
        relative = row['path']
        path = script / relative
        before = path.read_bytes() if path.exists() else None
        if row.get('content') is not None:
            after = row['content'].encode('utf8')
            if before is not None and before != after:
                raise ValueError('Private defense asset already differs: ' + relative)
        else:
            if before is None:
                raise FileNotFoundError(relative)
            encoding = 'utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf8'
            after = settle(relative, before.decode(encoding)).encode(encoding)
        if before != after:
            planned[relative] = (before, after)
    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'before-script.zip', 'a', zipfile.ZIP_DEFLATED) as archive:
        saved = set(archive.namelist())
        for relative, (before, _) in planned.items():
            if before is not None and relative not in saved:
                archive.writestr(relative, before)
    for relative, (before, _) in planned.items():
        path = script / relative
        if (path.read_bytes() if path.exists() else None) != before:
            raise ValueError('Concurrent source change: ' + relative)
    for relative, (_, after) in planned.items():
        path = script / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(after)
    manifest = work / 'paths.txt'
    previous = manifest.read_text(encoding='utf8').splitlines() if manifest.exists() else []
    paths = list(dict.fromkeys(previous + list(planned)))
    manifest.write_text('\n'.join(paths) + '\n', encoding='utf8')
    result = {'modified': sum(before is not None for before, _ in planned.values()),
              'added': sum(before is None for before, _ in planned.values()),
              'paths': len(paths), 'families': design['summary'],
              'created_paths': [relative for relative, (before, _) in planned.items() if before is None]}
    (work / 'author-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', required=True, type=Path)
    args = parser.parse_args()
    apply(args.work)
