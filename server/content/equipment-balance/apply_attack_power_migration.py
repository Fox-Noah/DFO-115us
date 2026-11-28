"""Apply the explicit attack-power migration using its current sole authors.

MAIN owns its roots and existing object edits. The migration manifest owns
otherwise-unowned files, new dependencies and native list registrations.
This command only writes script text; pack WORK/paths.txt separately.
"""
import argparse
import json
from pathlib import Path
import re
import zipfile

from epic_scope import ScopeGate
from speed_design import matching_changes

HERE = Path(__file__).resolve().parent
REQUEST = 'equipment-attack-power-migration-20261102'


def encode(text, raw):
    newline = '\r\n' if b'\r\n' in raw else '\n'
    text = text.replace('\r\n', '\n').replace('\r', '\n')
    return (b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b'') + text.replace('\n', newline).encode('utf-8')


def apply(root, work):
    manifest_path = HERE / 'attack-power-migration-20261102.json'
    manifest = json.loads(manifest_path.read_text('utf-8-sig'))
    if manifest['request_id'] != REQUEST:
        raise ValueError('This author requires its explicit equipment migration')
    planned, originals = {}, {}

    def current(relative):
        path = root / 'script' / relative
        if relative not in originals:
            originals[relative] = path.read_bytes() if path.exists() else None
        return planned.get(relative, originals[relative])

    gate = ScopeGate(root / '知识区/归档/任务区必要原证/史诗本体特色复核_20261026/original-levels.json',
                     migration_path=manifest_path)
    mains = {}
    for reference in manifest['roots']:
        name = reference['main']
        if name not in mains:
            mains[name] = {entry['root_id']: entry for entry in json.loads((HERE / name).read_text('utf-8-sig'))['roots']}
        entry = mains[name][reference['root_id']]
        gate.check_root(entry)
        for operation in entry['changes']:
            if operation['op'] != 'replace':
                raise ValueError('Migration MAIN operations must be exact replacements')
            relative = operation.get('target_path', entry['root_path'])
            raw = current(relative)
            if raw is None:
                raise ValueError('Existing MAIN target missing: ' + relative)
            result = matching_changes(raw.decode('utf-8-sig'), [operation], relative)
            planned[relative] = encode(result, raw)
    if gate.violations:
        raise ValueError(str(gate.violations))

    for entry in manifest['unowned_files']:
        relative = entry['path']
        raw = current(relative)
        after = encode(entry['after'], raw or b'')
        if raw == after:
            continue
        if entry['before'] is None:
            if raw is not None:
                raise ValueError('New dependency already has different content: ' + relative)
        elif raw is None or raw.decode('utf-8-sig').replace('\r\n', '\n') != entry['before'].replace('\r\n', '\n'):
            raise ValueError('Unowned source changed: ' + relative)
        planned[relative] = after

    for entry in manifest['registrations']:
        relative = entry['list']
        raw = current(relative)
        if raw is None:
            raise ValueError('Native index missing: ' + relative)
        text = raw.decode('utf-8-sig')
        pairs = re.findall(r'(?m)^[ \t]*(\d+)[ \t]*\r?\n[ \t]*([^\r\n]+)', text)
        matches = [value.strip('`').replace('\\', '/').casefold() for ident, value in pairs if int(ident) == entry['id']]
        expected = entry['path'].replace('\\', '/').casefold()
        if matches:
            if matches != [expected]:
                raise ValueError('Native index ID conflicts: ' + str(entry['id']))
            continue
        text = text.rstrip('\r\n') + '\n\t' + str(entry['id']) + '\n\t' + entry['path'] + '\n'
        planned[relative] = encode(text, raw)

    changed = {key: value for key, value in planned.items() if value != originals[key]}
    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'before.zip', 'a', zipfile.ZIP_DEFLATED) as archive:
        saved = set(archive.namelist())
        for relative in changed:
            if originals[relative] is not None and relative not in saved:
                archive.writestr(relative, originals[relative])
    for relative in changed:
        path = root / 'script' / relative
        if (path.read_bytes() if path.exists() else None) != originals[relative]:
            raise ValueError('Concurrent script change: ' + relative)
    for relative, after in changed.items():
        path = root / 'script' / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(after)
    (work / 'paths.txt').write_text(''.join(path + '\n' for path in sorted(changed)), encoding='utf-8')
    result = dict(changed=len(changed), added=sum(originals[path] is None for path in changed),
                  roots=len(manifest['roots']), scope_violations=0)
    (work / 'result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, required=True)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
