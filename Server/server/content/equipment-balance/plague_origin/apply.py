"""Apply the approved Plague jewelry and its three-piece set."""
from pathlib import Path
import re

import basics
import native_effects

ROOT = Path(__file__).resolve().parents[5]
SCRIPT = ROOT / 'script'
WORK = ROOT / '任务区/瘟疫之源首饰_20261114'

TEXT = {
    'necklace': '攻击时，使敌人进入中毒状态5秒，中毒伤害为攻击力的3%%\\n攻击中毒状态的敌人时，使其物理、魔法防御力-15%%，持续5秒',
    'bracelet': '攻击时，使敌人进入出血状态5秒，出血伤害为攻击力的3%%\\n攻击出血状态的敌人时，恢复3%%的最大HP（冷却时间3秒）',
    'ring': '攻击时，使敌人进入减速状态5秒，使其攻击速度和移动速度-20%%\\n攻击异常状态的敌人时，攻击速度、施放速度和移动速度+20%%，持续5秒',
}
SET_TEXT = '500px范围内的敌人所有异常状态抗性-50\\n敌人每受到1种异常状态，所受伤害+5%%，最多增加15%%'


def damage_status(name, cooldown):
    tag = native_effects._tag
    return native_effects._block(
        tag('attack success', 1) + tag('cooltime', cooldown),
        ('`enemy`', -1),
        tag('probability', 100) + tag('duration', 5000) +
        tag('active status', '`' + name + '`', 150, 3),
    )


def equipment(source, key):
    source = basics.remove_upgrade_conditions(basics.base_attributes(source, key))
    old = re.search(r'(?ms)^\[if\]\n.*?^\[/then\]\n', source)
    blocks = {
        'necklace': damage_status('poison', 5000) + native_effects.necklace_debuff(),
        'bracelet': damage_status('bleeding', 6000) + native_effects.bracelet_heal(),
        'ring': native_effects.ring_slow() + native_effects.ring_speed(),
    }
    source = source[:old.start()] + blocks[key] + source[old.end():]
    for field in ('basic explain', 'detail explain'):
        pattern = r'(?m)^\[' + field + r'\]\n[ \t]*`[^`]*`\n'
        replacement = '[' + field + ']\n\t`' + TEXT[key] + '`\n'
        source = re.sub(pattern, lambda _: replacement, source, count=1)
    return source


def set_item():
    explain = ''.join('[' + field + ']\n\t`' + SET_TEXT + '`\n'
                      for field in ('parameter basic explain', 'parameter detail explain'))
    return ('#PVF_File\n[piece set ability]\n\t3\n' + native_effects.set_resistance() +
            explain + '[/piece set ability]\n')


def write_original_style(path, old, text):
    newline = '\r\n' if b'\r\n' in old else '\n'
    prefix = b'\xef\xbb\xbf' if old.startswith(b'\xef\xbb\xbf') else b''
    path.write_bytes(prefix + text.replace('\n', newline).encode('utf-8'))


def main():
    paths = []
    for key, relative in basics.PIECES.items():
        path = SCRIPT / relative
        raw = path.read_bytes()
        write_original_style(path, raw, equipment(raw.decode('utf-8-sig'), key))
        paths.append(relative)
    set_path = SCRIPT / basics.SET
    write_original_style(set_path, set_path.read_bytes(), set_item())
    paths.append(basics.SET)
    registry = SCRIPT / 'list/appendage.lst'
    raw = registry.read_bytes()
    text = raw.decode('utf-8-sig').replace('\r\n', '\n').rstrip('\n') + '\n'
    for identity, body in native_effects.payloads().items():
        relative = f'appendage/equipment/local_plague_origin/{identity}.apd'
        target = SCRIPT / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(body.replace('\n', '\r\n').encode('utf-8'))
        text += f'\t{identity}\n\t{relative}\n'
        paths.append(relative)
    write_original_style(registry, raw, text)
    paths.append('list/appendage.lst')
    (WORK / 'plague-paths.txt').write_text('\n'.join(paths) + '\n', encoding='utf-8')
    print(f'Prepared {len(paths)} explicit PVF paths.')


if __name__ == '__main__':
    main()
