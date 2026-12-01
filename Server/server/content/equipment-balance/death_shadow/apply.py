"""Apply the approved single-player Death Shadow author to the script tree."""
from pathlib import Path
import argparse
import importlib.util
import re
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[4]


def module(name):
    spec = importlib.util.spec_from_file_location('death_shadow_' + name, HERE / (name + '.py'))
    instance = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(instance)
    return instance


def register(raw, entries):
    text = raw.decode('utf-8-sig').replace('\r\n', '\n')
    known = {int(number): path.strip().replace('\\', '/') for number, path in
             re.findall(r'(?m)^\s*(\d+)\s*\n\s*([^\s\[\]]+)\s*$', text)}
    for number, path in entries:
        if number in known:
            if known[number].lower() != path.lower():
                raise ValueError(f'Registration {number} is already owned by {known[number]}')
        else:
            text = text.rstrip('\n') + f'\n\t{number}\n\t{path}\n'
    return text.encode('utf8')


def apply(root, work):
    script = root / 'script'
    generated = work / 'generated'
    equipment, effects, mythic, area = (module(x) for x in ('equipment', 'effects', 'mythic', 'area'))
    equipment.ROOT = effects.ROOT = area.ROOT = root
    equipment.OUT = generated / 'equipment'
    effects.WORK = generated / 'effects'
    mythic.OUT = generated / 'myth/etc/customability/mythoptions'
    area.WORK = generated / 'area'

    for key in equipment.FILES:
        equipment.equipment(key)
    equipment.make_set()
    effects.prepare()
    for name, low, high, kind in [('local_shadow_critical', 25, 50, 'critical'),
                                  ('local_shadow_dark', 10, 20, 'dark'),
                                  ('local_shadow_speed', 15, 30, 'speed')]:
        mythic.write_group(name, low, high, kind)
    area.prepare()

    desired = {}
    for base in (equipment.OUT, area.WORK, generated / 'myth'):
        for path in base.rglob('*'):
            if path.is_file():
                desired[path.relative_to(base).as_posix()] = path.read_bytes()
    payloads = {i: f'{i}.apd' for i in range(963146, 963158)}
    payloads.update({963159: 'physical_magic_reduction.apd', 963160: 'three_attack.apd',
                     963161: 'critical_rate.apd', 963162: 'evasion.apd',
                     963163: 'non_awakening_cooldown.apd', 963164: 'skill_attack.apd',
                     963165: 'counter.apd', 963166: 'normal_hit_signal.apd'})
    registration = []
    for identity, source in payloads.items():
        rel = f'appendage/equipment/local_shadow_20261113/{identity}.apd'
        desired[rel] = (effects.WORK / source).read_bytes()
        registration.append((identity, rel))
    growth = ('appendage/equipment/100lv_epic/armor/armorleather/'
              '100lv_epic_leather_deathshadow_3set_count2.apd')
    desired[growth] = (effects.WORK / 'growth_6590.apd').read_bytes()
    apd_list = script / 'list/appendage.lst'
    original_list = apd_list.read_bytes()
    if re.search(rb'(?m)^\s*(?:963142|963145)\s*$', original_list):
        raise ValueError('A virtual area condition collides with a registered appendage')
    desired['list/appendage.lst'] = register(original_list, registration)
    myth_list = script / 'etc/customability/mythoptions.lst'
    desired['etc/customability/mythoptions.lst'] = register(myth_list.read_bytes(), [
        (173, 'MythOptions/local_shadow_critical.lst'),
        (174, 'MythOptions/local_shadow_dark.lst'),
        (175, 'MythOptions/local_shadow_speed.lst')])

    planned = []
    for rel, after in sorted(desired.items()):
        path = script / rel
        before = path.read_bytes() if path.exists() else None
        private = ('/local_shadow_20261113/' in rel or '/local_shadow_' in rel)
        if private and before is not None and before != after:
            raise ValueError('Existing private content differs: ' + rel)
        if before is not None:
            text = after.decode('utf-8-sig').replace('\r\n', '\n')
            if b'\r\n' in before:
                text = text.replace('\n', '\r\n')
            after = (b'\xef\xbb\xbf' if before.startswith(b'\xef\xbb\xbf') else b'') + text.encode('utf8')
        if before != after:
            planned.append((rel, path, before, after))
    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'script-before.zip', 'a', zipfile.ZIP_DEFLATED) as archive:
        saved = set(archive.namelist())
        for rel, path, before, after in planned:
            if before is not None and rel not in saved:
                archive.writestr(rel, before)
            if (path.read_bytes() if path.exists() else None) != before:
                raise ValueError('Concurrent source change: ' + rel)
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(after)
    (work / 'paths.txt').write_text(''.join(rel + '\n' for rel, *_ in planned), encoding='utf8')
    print(f'Applied {len(planned)} script entries; explicit list: {work / "paths.txt"}')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
