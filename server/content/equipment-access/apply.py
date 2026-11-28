"""Author level-one wearable requirements in the current registered script tree."""
import argparse
import json
import re
import sys
import zipfile
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ROOT = Path(__file__).resolve().parents[4]
SCRIPT = ROOT / 'script'
KIND = re.compile(r'(?m)^\[equipment type\][ \t]*\r?\n[ \t]*`?(\[[^\]\r\n]+\])')
LEVEL = re.compile(r'(?m)(^\[minimum level\][ \t]*\r?\n[ \t]*)(-?\d+)([ \t]*\r?$)')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', required=True, type=Path)
    parser.add_argument('--paths', type=Path, help='Optional explicit registered EQU paths')
    args = parser.parse_args()
    args.work.mkdir(parents=True, exist_ok=True)
    policy = json.loads((ROOT / 'Server/server/content/talent-skills/awakening-levels.json').read_text(encoding='utf8'))
    level = int(policy['equipment_minimum_level'])
    registry = (SCRIPT / 'list/equipment.lst').read_text(encoding='utf-8-sig')
    registered = {path.lower() for path in re.findall(r'(?m)^\s*\d+\s*\n\s*(\S+\.equ)', registry)}
    if args.paths:
        paths = [line.strip().lower().replace('\\', '/') for line in args.paths.read_text(encoding='utf-8-sig').splitlines()
                 if line.strip() and not line.lstrip().startswith('#')]
        if any(path not in registered for path in paths):
            raise ValueError('Only currently registered EQU files may be authored')
    else:
        paths = sorted(registered)

    def prepare(rel):
        before = (SCRIPT / rel).read_bytes()
        source = before.decode('utf-8-sig')
        kind = KIND.search(source)
        if not kind:
            return None
        fields = list(LEVEL.finditer(source))
        if len(fields) > 1:
            raise ValueError('Multiple minimum-level fields: ' + rel)
        if fields:
            field = fields[0]
            if int(field[2]) == level:
                return None
            after = source[:field.start(2)] + str(level) + source[field.end(2):]
            old_level = int(field[2])
        else:
            # Legacy non-avatar definitions without this field are rejected by
            # the server's common wearable validator. Give them the same rule.
            ending = '\r\n' if '\r\n' in source else '\n'
            after = source + ('' if source.endswith(('\n', '\r')) else ending)
            after += '[minimum level]' + ending + '\t' + str(level) + ending
            old_level = None
        encoded = after.encode('utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf8')
        return rel, before, encoded, kind[1], old_level

    with ThreadPoolExecutor(max_workers=8) as pool:
        changes = [row for row in pool.map(prepare, dict.fromkeys(paths)) if row]
    baseline = args.work / 'before-equipment-levels.zip'
    with zipfile.ZipFile(baseline, 'a' if baseline.exists() else 'w', zipfile.ZIP_DEFLATED) as archive:
        saved = set(archive.namelist())
        for rel, before, _, _, _ in changes:
            if rel not in saved:
                archive.writestr(rel, before)
    for rel, before, after, _, _ in changes:
        path = SCRIPT / rel
        if path.read_bytes() != before:
            raise RuntimeError('Source changed during authoring: ' + rel)
        path.write_bytes(after)
    manifest = args.work / 'paths.txt'
    previous = manifest.read_text(encoding='utf8').splitlines() if manifest.exists() else []
    manifest.write_text('\n'.join(dict.fromkeys(previous + [row[0] for row in changes])) + '\n', encoding='utf8')
    result = {'minimum_level': level, 'selected_registered_files': len(paths),
              'modified_equipment': len(changes),
              'previous_levels': dict(Counter(str(row[4]) for row in changes)),
              'kinds': dict(Counter(row[3] for row in changes))}
    (args.work / 'equipment-author-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    sys.stdout.reconfigure(encoding='utf8')
    main()
