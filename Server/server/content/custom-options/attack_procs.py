"""Authored attack-object affixes: live damage carriers and volley growth."""
from pathlib import Path
import argparse
import copy
import json
import re
import zipfile

from skill_catalog import SCRIPT, read, registry
from presentation import cooldown_prose

HERE = Path(__file__).parent
FAMILIES = ()  # 日轮和冴手均已退役，旧身份直接映射无之袭刃
SUN_ID = 9102000
LIGHTNING_ID = 9102001
BASE = 'passiveobject/equipmentpassiveobject/local_custom_options'
SUN_OBJ = BASE + '/sun_projectile/root.obj'
SUN_ATK = BASE + '/sun_projectile/fireball.atk'
LIGHTNING_OBJ = BASE + '/lightning/root.obj'
LIGHTNING_ACT = BASE + '/lightning/strike.act'
SUN_SOURCE = 'passiveobject/actionobject/spc/_burnfire/body.obj'
SUN_ATK_SOURCE = 'passiveobject/actionobject/spc/_burnfire/attackinfo/attack.atk'
LIGHTNING_SOURCE = 'passiveobject/equipmentpassiveobject/refit_v5/48610/0d91632c_middle_thunder2.obj'
LIGHTNING_ACT_SOURCE = 'passiveobject/equipmentpassiveobject/refit_v5/48610/cf38643c_power_beam2.act'
PO = re.compile(r'\[passive object\].*?\[/passive object\]\n?', re.S)


def quantity(level):
    if not 1 <= level <= 25:
        raise ValueError(level)
    # 1-5/6-10/11-15 keep the original one/two/three volleys;
    # 16-20 and 21-25 add a fourth and fifth volley.
    return min(5, 1 + (level - 1) // 5)


def revise_level(family, level, body, description):
    if family not in FAMILIES:
        return body, description
    objects = list(PO.finditer(body))
    if not objects:
        raise ValueError((family, 'missing object'))
    old_ids = [int(re.search(r'\[passive object\]\s+(\d+)', obj[0])[1]) for obj in objects]
    allowed = {8085, SUN_ID} if family == 'sun_projectile' else {9000042, LIGHTNING_ID}
    if not set(old_ids) <= allowed:
        raise ValueError((family, old_ids))
    # A single native THEN with several complete PO records is supported by
    # ring100322313. Keep one probability test and one cooldown per volley.
    if any(body[a.end():b.start()].strip() for a, b in zip(objects, objects[1:])):
        raise ValueError((family, 'non-contiguous objects'))
    count = quantity(level)
    offsets = {1: (0,), 2: (-12, 12), 3: (-24, 0, 24)}[count]
    ident = SUN_ID if family == 'sun_projectile' else LIGHTNING_ID
    suffix = '50\t55\t0\n\tDragonHeadEnergyBall.ptl' if family == 'sun_projectile' else '0\t99\t0\n\t` `'
    payload = ''.join('[passive object]\n\t' + str(ident) + '\t0\t' + str(y) + '\t' + suffix +
                      '\n[/passive object]\n' for y in offsets)
    body = body[:objects[0].start()] + payload + body[objects[-1].end():]
    cooldown = int(re.search(r'\[cooltime\]\s+(\d+)', body)[1])
    seconds = format(cooldown / 1000, 'g')
    if family == 'sun_projectile':
        from gbf import attack_catalog, skill_filter
        basic = skill_filter(attack_catalog()[1]).replace('[skill]', '[my attack skill]').replace('[/skill]', '[/my attack skill]')
        existing = re.search(r'\[my attack skill\]\n.*?\[/my attack skill\]\n', body, re.S)
        if existing:
            assert existing[0] == basic
        else:
            marker = '[attack success]\n\t1\n'
            assert body.count(marker) == 1
            body = body.replace(marker, marker + basic, 1)
        chance = re.search(r'\[probability\]\s+([\d.]+)', body)[1]
        description = f'普通攻击命中时有{chance}%概率释放{count}枚烈日火球\n每枚火球魔法攻击力350%\n冷却时间 {seconds}秒'
    else:
        description = f'技能命中时，向敌人降下{count}道雷电之怒\n每道雷电物理攻击力88%\n冷却时间 {seconds}秒'
    return body, cooldown_prose(description)


def object_changes():
    sun = read(SCRIPT / SUN_SOURCE)
    sun, changed = re.subn(r'(\[basic action\]\s*)Action/body\.act',
                          lambda m: m[1] + 'passiveobject/actionobject/spc/_burnfire/action/body.act', sun)
    assert changed == 1
    sun, changed = re.subn(r'(\[attack info\]\s*)AttackInfo/attack\.atk', lambda m: m[1] + SUN_ATK, sun)
    assert changed == 1
    # Keep the original projectile's team declaration. Its runtime override
    # contract is not established merely by observing the script's value.
    atk = read(SCRIPT / SUN_ATK_SOURCE)
    atk, changed = re.subn(r'\[damage bonus\]\s+-30(?=\s)', '[damage bonus new]\n\t350', atk)
    assert changed == 1
    lightning = read(SCRIPT / LIGHTNING_SOURCE)
    lightning, changed = re.subn(r'(\[basic action\]\s*)\S+', lambda m: m[1] + LIGHTNING_ACT, lightning)
    assert changed == 1
    action = read(SCRIPT / LIGHTNING_ACT_SOURCE)
    action, changed = re.subn(r'\[DELAY DO BEHAVIOR\]\s+ME\s+0\s+650(?=\s)',
                             '[DO BEHAVIOR]\n\tME\n\t0', action)
    assert changed == 1
    result = {SUN_OBJ: sun, SUN_ATK: atk, LIGHTNING_OBJ: lightning, LIGHTNING_ACT: action}
    list_path = 'list/passiveobject.lst'
    entries = dict(registry(SCRIPT / list_path, 'obj'))
    additions = []
    for ident, path in ((SUN_ID, SUN_OBJ), (LIGHTNING_ID, LIGHTNING_OBJ)):
        if ident in entries:
            assert entries[ident] == path, (ident, entries[ident], path)
        else:
            additions.append(f'\t{ident}\n\t{path}\n')
    source = (SCRIPT / list_path).read_bytes()
    if additions:
        result[list_path] = source + (b'' if source.endswith(b'\n') else b'\n') + ''.join(additions).encode('utf-8')
    return {path: text if isinstance(text, bytes) else text.encode('utf-8-sig') for path, text in result.items()}


def revise_design(design):
    from growth import render
    result = copy.deepcopy(design)
    rows = {family: [] for family in FAMILIES}
    for ident, family, level, body, description, _ in render(design):
        if family in FAMILIES:
            body, description = revise_level(family, level, body, description)
            rows[family].append({'body': body, 'description': description})
    for family, levels in rows.items():
        assert len(levels) == 25
        result['growth']['families'][family]['levels'] = levels
        for option in result['definitions']:
            if option['family'] == family:
                anchor = (1, 8, 15)[option['tier'] - 1]
                option.update(levels[anchor - 1])
    result['attack_proc_revision'] = 1
    return result


def run(apply, work):
    from growth import render
    work.mkdir(parents=True, exist_ok=True)
    design = revise_design(json.loads(read(HERE / 'design.json')))
    changes = {f'etc/newrandomoption/local/option_{ident}.etc': text.encode('utf-8-sig')
               for ident, family, _, _, _, text in render(design) if family in FAMILIES}
    changes.update(object_changes())
    before = {path: (SCRIPT / path).read_bytes() for path in changes if (SCRIPT / path).exists()}
    changed = {path: value for path, value in changes.items() if before.get(path) != value}
    report = {'apply': apply, 'modified': sum(path in before for path in changed),
              'added': sum(path not in before for path in changed), 'paths': sorted(changed),
              'quantity_levels': [quantity(level) for level in range(1, 16)],
              'families': {family: design['growth']['families'][family]['ids'] for family in FAMILIES}}
    if apply:
        archive = work / 'before-scripts.zip'
        if changed:
            with zipfile.ZipFile(archive, 'a' if archive.exists() else 'w', zipfile.ZIP_DEFLATED) as saved:
                known = set(saved.namelist())
                for path in changed:
                    if path in before and path != 'list/passiveobject.lst' and path not in known:
                        saved.writestr(path, before[path])
        registry_path = 'list/passiveobject.lst'
        if registry_path in changed:
            assert changed[registry_path].startswith(before[registry_path])
            report['registry_append'] = {'before_length': len(before[registry_path]),
                                         'appended_utf8': changed[registry_path][len(before[registry_path]):].decode('utf-8')}
        for path, value in changed.items():
            target = SCRIPT / path
            assert (target.read_bytes() if target.exists() else None) == before.get(path), path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(value)
        (HERE / 'design.json').write_text(json.dumps(design, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
        manifest = work / 'paths.txt'
        previous = set(manifest.read_text('utf-8').splitlines()) if manifest.exists() else set()
        manifest.write_text('\n'.join(sorted(previous | set(changed))) + '\n', encoding='utf-8')
        if changed:
            (work / 'receipt.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    (work / 'plan.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps({key: value for key, value in report.items() if key != 'paths'}, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--apply', action='store_true')
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    run(args.apply, args.work)
