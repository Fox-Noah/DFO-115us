"""Author the approved original Cold Sorrow effects and their damage objects."""
from pathlib import Path
import argparse
import re

ROOT = Path(__file__).resolve().parents[5]
AMULET = 'equipment/character/common/amulet/100300666.equ'
WRIST = 'equipment/character/common/wrist/100312358.equ'
RING = 'equipment/character/common/ring/100322227.equ'
SET = 'equipment/character/partset2/set_item_12556.equ'
OBJECTS = (
    (9633003, 35, 350, 'storm',
     'passiveobject/equipmentpassiveobject/refit_v5/140176/8482c38d_ice_named_attack_item.obj',
     'passiveobject/equipmentpassiveobject/refit_v5/140176/4faf447a_ice_named2_basic.atk'),
    (9633004, 300, 3000, 'pillar',
     'passiveobject/equipmentpassiveobject/refit_v5/140178/f918fe33_ice_wave_item.obj',
     'passiveobject/equipmentpassiveobject/refit_v5/140178/0b5dc7aa_ice_wave_basic.atk'),
    (9633005, 60, 600, 'scream',
     'passiveobject/equipmentpassiveobject/refit_v5/140183/0738a2fb_ice_scream_item.obj',
     'passiveobject/equipmentpassiveobject/refit_v5/140183/74b4f9ca_ice_scream_basic.atk'),
)


def read(path):
    return path.read_text('utf-8-sig').replace('\r\n', '\n')


def write(path, text):
    previous = path.read_bytes() if path.exists() else b''
    newline = '\r\n' if b'\r\n' in previous else '\n'
    prefix = b'\xef\xbb\xbf' if previous.startswith(b'\xef\xbb\xbf') else b''
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(prefix + text.replace('\n', newline).encode('utf-8'))


def object_level(text, source, destination):
    pattern = r'(?m)^(\s*)' + str(source) + r'(\s*\n\s*0\s*\n\s*0\s*\n\s*0\s*\n\s*)(?:0|99|200)(\s*\n\s*0\s*\n\s*` `)'
    return re.sub(pattern, lambda m: m[1] + str(destination) + m[2] + '200' + m[3], text)


def apply(root, work):
    script = root / 'script'
    amulet = object_level(read(script / AMULET), 9000162, 9633003)
    amulet = object_level(amulet, 9000163, 9000163)
    wrist = object_level(read(script / WRIST), 9000217, 9633004)
    ring = object_level(read(script / RING), 9000161, 9000161)
    suit = object_level(read(script / SET), 9000166, 9633005)
    suit = suit.replace('[target]\n\t`random enemy`\n\t-1\n', '[target]\n\t`random enemy`\n\t500\n', 1)
    paths = {AMULET: amulet, WRIST: wrist, RING: ring, SET: suit}
    registry_path = script / 'list/passiveobject.lst'
    registry = read(registry_path)
    registered = {int(n) for n in re.findall(r'(?m)^\s*(\d+)\s*$', registry)}
    for new_id, old_damage, new_damage, name, old_obj, old_atk in OBJECTS:
        new_obj = f'passiveobject/equipmentpassiveobject/local_cold_sorrow/{name}.obj'
        new_atk = f'passiveobject/equipmentpassiveobject/local_cold_sorrow/{name}.atk'
        paths[new_obj] = read(script / old_obj).replace(old_atk, new_atk)
        paths[new_atk] = read(script / old_atk).replace(
            f'[damage bonus new]\n\t{old_damage}\n', f'[damage bonus new]\n\t{new_damage}\n', 1)
        if new_id not in registered:
            registry += f'\t{new_id}\n\t{new_obj}\n'
    paths['list/passiveobject.lst'] = registry
    for rel, content in paths.items():
        write(script / rel, content)
    work.mkdir(parents=True, exist_ok=True)
    (work / 'paths.txt').write_text(''.join(path + '\n' for path in paths), encoding='utf-8')
    print('Prepared', len(paths), 'PVF paths.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
