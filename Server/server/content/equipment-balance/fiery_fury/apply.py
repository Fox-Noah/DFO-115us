"""Author the approved original Fiery Fury effects and their damage objects."""
from pathlib import Path
import argparse
import re

ROOT = Path(__file__).resolve().parents[5]
AMULET = 'equipment/character/common/amulet/100300665.equ'
WRIST = 'equipment/character/common/wrist/100312357.equ'
RING = 'equipment/character/common/ring/100322226.equ'
SET = 'equipment/character/partset2/set_item_12555.equ'
OBJECTS = (
    (9000165, 9633001, 140, 1400, 'sword',
     'passiveobject/equipmentpassiveobject/refit_v5/140182/d5f021eb_fire3_item.obj',
     'passiveobject/equipmentpassiveobject/refit_v5/140182/f442949b_fire3_basic.atk'),
    (9000164, 9633002, 210, 2100, 'ring',
     'passiveobject/equipmentpassiveobject/refit_v5/140179/97138961_boom2_item.obj',
     'passiveobject/equipmentpassiveobject/refit_v5/140179/deef9800_boom2.atk'),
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
    pattern = r'(?m)^(\s*)' + str(source) + r'(\s*\n\s*0\s*\n\s*0\s*\n\s*0\s*\n\s*)99(\s*\n\s*0\s*\n\s*` `)'
    return re.sub(pattern, lambda m: m[1] + str(destination) + m[2] + '200' + m[3], text)


def apply(root, work):
    script = root / 'script'
    amulet = read(script / AMULET)
    amulet = amulet.replace('[cooltime]\n\t250\n[keep my state]\n\t`dash`\n\t100\n',
                            '[time]\n\t100\t1\t0\n[my state]\n\t`dash`\n', 1)
    amulet = object_level(amulet, 9000218, 9000218)
    wrist = object_level(read(script / WRIST), 9000165, 9633001)
    ring = object_level(read(script / RING), 9000164, 9633002)
    suit = object_level(read(script / SET), 9000167, 9000167)
    paths = {AMULET: amulet, WRIST: wrist, RING: ring, SET: suit}
    registry_path = script / 'list/passiveobject.lst'
    registry = read(registry_path)
    registered = {int(n) for n in re.findall(r'(?m)^\s*(\d+)\s*$', registry)}
    for old_id, new_id, old_damage, new_damage, name, old_obj, old_atk in OBJECTS:
        new_obj = f'passiveobject/equipmentpassiveobject/local_fiery_fury/{name}.obj'
        new_atk = f'passiveobject/equipmentpassiveobject/local_fiery_fury/{name}.atk'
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
