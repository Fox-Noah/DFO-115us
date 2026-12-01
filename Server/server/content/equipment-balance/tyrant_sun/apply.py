"""Apply only the approved legendary Tyrant author and output explicit PVF paths."""
from pathlib import Path
import argparse
import importlib.util
import re
import sys
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[4]


def module(name, filename):
    spec = importlib.util.spec_from_file_location(name, HERE / filename)
    value = importlib.util.module_from_spec(spec)
    sys.modules[name] = value
    spec.loader.exec_module(value)
    return value


def registry(before, entries):
    text = before.decode('utf-8-sig').replace('\r\n', '\n')
    known = {int(number): path.strip().replace('\\', '/') for number, path in
             re.findall(r'(?m)^\s*(\d+)\s*\n\s*([^\s\[\]]+)\s*$', text)}
    for identity, path in entries:
        if identity in known and known[identity].lower() != path.lower():
            raise ValueError(f'Appendage {identity} already belongs to {known[identity]}')
        if identity not in known:
            text = text.rstrip('\n') + f'\n\t{identity}\n\t{path}\n'
    return text.encode('utf8')


def apply(root, work, additional_paths):
    script = root / 'script'
    equipment = module('equipment', 'equipment.py')
    effects = module('tyrant_sun_effects', 'effects.py')
    equipment.ROOT = effects.ROOT = root
    equipment.OUT = work / 'generated/equipment'
    effects.OUT = work / 'generated/appendage'
    equipment.prepare()
    effects.prepare()
    desired = {path.relative_to(equipment.OUT).as_posix(): path.read_bytes()
               for path in equipment.OUT.rglob('*') if path.is_file()}
    registrations = []
    for path in sorted(effects.OUT.glob('*.apd')):
        identity = int(path.stem)
        rel = 'appendage/equipment/local_tyrant_sun/' + path.name
        desired[rel] = path.read_bytes()
        registrations.append((identity, rel))
    list_path = script / 'list/appendage.lst'
    desired['list/appendage.lst'] = registry(list_path.read_bytes(), registrations)
    planned = []
    for rel, after in sorted(desired.items()):
        target = script / rel
        before = target.read_bytes() if target.exists() else None
        if '/local_tyrant_sun/' in rel and before is not None and before != after:
            raise ValueError('Existing private status differs: ' + rel)
        if before is not None:
            text = after.decode('utf-8-sig').replace('\r\n', '\n')
            if b'\r\n' in before:
                text = text.replace('\n', '\r\n')
            after = (b'\xef\xbb\xbf' if before.startswith(b'\xef\xbb\xbf') else b'') + text.encode('utf8')
        if before != after:
            planned.append((rel, target, before, after))
    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'script-before.zip', 'a', zipfile.ZIP_DEFLATED) as archive:
        saved = set(archive.namelist())
        for rel, target, before, after in planned:
            if before is not None and rel not in saved:
                archive.writestr(rel, before)
            if (target.read_bytes() if target.exists() else None) != before:
                raise ValueError('Concurrent script change: ' + rel)
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(after)
    paths = {rel for rel, *_ in planned}
    if additional_paths:
        paths.update(line.strip() for line in additional_paths.read_text(encoding='utf-8-sig').splitlines()
                     if line.strip() and not line.lstrip().startswith('#'))
    (work / 'paths.txt').write_text(''.join(rel + '\n' for rel in sorted(paths)), encoding='utf8')
    print(f'Applied {len(planned)} equipment/status entries; PVF list contains {len(paths)} paths.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--additional-paths', type=Path)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve(), args.additional_paths)
