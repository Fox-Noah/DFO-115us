"""Apply the approved Blood Sunset two-piece equipment."""
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[5]
SCRIPT = ROOT / 'script'
WORK = ROOT / '任务区/血色残阳_20261114'
HAT = 'equipment/character/common/support/100341617.equ'
STONE = 'equipment/character/common/magicstone/100350701.equ'
SET = 'equipment/character/partset2/set_item_11851.equ'

HAT_TEXT = 'HP低于50%%时，所有技能Lv+1，对人形敌人的伤害+25%%'
STONE_TEXT = 'MP低于50%%时，MP消耗-30%%，对人形敌人的伤害+25%%'
SET_TEXT = '攻击人形敌人时必定暴击\\n暴击伤害+25%%'


def target_damage(condition):
    return ('[if]\n[time]\n\t500\t1\t0\n[/if]\n[then]\n'
            '[target]\n\t`myself`\n\t-1\n[equipment duration]\n\t0\n'
            '[unique increase damage]\n\t0\n\t`%`\n\t25\n'
            '[appendage control]\n\tadd condition increase damage\n\tstring\n\t5\n'
            f'\t`0`\n\ttarget type\n\thuman\n\tmy appendage\n\t`{condition}`\n[/then]\n')


ALL_SKILLS = ('[all skill item container]\n[all skill item]\n[item growtype]\n\t[all]\n\t0\n'
              '[skill apply condition]\n[skill group]\n\t[all]\n[lower bound level]\n\t1\n'
              '[upper bound level]\n\t100\n[value]\n\t1\n[/skill apply condition]\n'
              '[skill phase]\n\t[all]\n[is skill explain by manual]\n\ttrue\n'
              '[/all skill item]\n[/all skill item container]\n')


def replace_text(source, value):
    for field in ('basic explain', 'detail explain'):
        pattern = r'(?m)^\[' + field + r'\]\n[ \t]*`[^`]*`\n'
        source = re.sub(pattern, lambda _: '[' + field + ']\n\t`' + value + '`\n', source, count=1)
    return source


def write_style(path, raw, text):
    newline = '\r\n' if b'\r\n' in raw else '\n'
    prefix = b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b''
    path.write_bytes(prefix + text.replace('\n', newline).encode('utf-8'))


def main():
    hat = SCRIPT / HAT
    raw = hat.read_bytes()
    text = raw.decode('utf-8-sig').replace('\r\n', '\n')
    text = replace_text(text, HAT_TEXT)
    text = re.sub(r'(?ms)^\[if\]\n.*?^\[/all skill item container\]\n',
                  lambda _: target_damage(-100050) + ALL_SKILLS, text, count=1)
    write_style(hat, raw, text)

    stone = SCRIPT / STONE
    raw = stone.read_bytes()
    text = raw.decode('utf-8-sig').replace('\r\n', '\n')
    text = replace_text(text, STONE_TEXT)
    text = re.sub(r'(?ms)^\[item aura\]\n.*?^\[/item aura\]\n',
                  lambda _: target_damage(-200050), text, count=1)
    write_style(stone, raw, text)

    set_path = SCRIPT / SET
    raw = set_path.read_bytes()
    text = ('#PVF_File\n[piece set ability]\n\t2\n[if]\n[time]\n\t500\t1\t0\n[/if]\n'
            '[then]\n[target]\n\t`myself`\n\t-1\n[equipment duration]\n\t0\n'
            '[unique increase critical damage]\n\t0\n\t`%`\n\t25\n[/then]\n'
            '[parameter basic explain]\n\t`' + SET_TEXT + '`\n'
            '[parameter detail explain]\n\t`' + SET_TEXT + '`\n[/piece set ability]\n')
    write_style(set_path, raw, text)
    (WORK / 'blood-sunset-paths.txt').write_text('\n'.join((HAT, STONE, SET)) + '\n', encoding='utf-8')
    print('Prepared the two items and two-piece set.')


if __name__ == '__main__':
    main()
