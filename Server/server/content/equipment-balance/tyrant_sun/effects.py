"""Prepare shared stack, signals and native status payloads for the Tyrant set."""
from pathlib import Path
import equipment as content

ROOT = Path(__file__).resolve().parents[5]
OUT = ROOT / '任务区/背负太阳的暴君_20261113/状态候选'


def change(names, values, flags, duration=0, maximum=1, buff=0):
    return ('#PVF_File\n[type]\n\tchange status\n[duration]\n\t' + str(duration) +
            '\n[buff]\n\t' + str(buff) + '\n[max overlap]\n\t' + str(maximum) +
            '\n[create limit count]\n\t' + str(maximum) + '\n[renewal appendage]\n\t1\n' +
            '[string data]\n' + ''.join('\t`' + name + '`\n' for name in names) + '[/string data]\n' +
            '[int data]\n\t' + '\t'.join(map(str, flags)) + '\n[/int data]\n' +
            '[float data]\n\t' + '\t'.join(f'{value:.1f}' for value in values) + '\n[/float data]\n')


def dummy(duration=0, buff=0):
    return ('#PVF_File\n[type]\n\tdummy\n[duration]\n\t' + str(duration) + '\n[buff]\n\t' + str(buff) + '\n'
            '[max overlap]\n\t1\n[create limit count]\n\t1\n[renewal appendage]\n\t1\n')


def pulse():
    return ('#PVF_File\n[type]\n\tcheck count\n[duration]\n\t0\n[buff]\n\t0\n'
            '[max overlap]\n\t1\n[create limit count]\n\t1\n[renewal appendage]\n\t1\n'
            '[int data]\n\t0\t1000\n[/int data]\n')


def skill_attack(amount):
    return ('#PVF_File\n[type]\n\tskill attack bonus rate\n[duration]\n\t0\n[buff]\n\t0\n'
            '[max overlap]\n\t1\n[create limit count]\n\t1\n[renewal appendage]\n\t1\n'
            '[string data]\n\tall\n\t`-1`\n\t`-1`\n[/string data]\n'
            f'[int data]\n\t{amount}\n[/int data]\n')


def prepare():
    OUT.mkdir(parents=True, exist_ok=True)
    armor = (ROOT / 'script/appendage/equipment/local_rework_20261113/shadow_5set_superarmor.apd').read_text(encoding='utf-8-sig')
    source = (ROOT / 'script/appendage/equipment/100lv_epic/equip_mix/dimension/100lv_epic_destroyer_dimension_barrier1.apd').read_text(encoding='utf-8-sig')
    shield = (source.replace('[duration]\n\t20000\n', '[duration]\n\t5000\n')
              .replace('[int data]\n\t15\n', '[int data]\n\t10\n')
              .replace('../../../../animation/', '../../animation/'))
    payloads = {
        content.STACK: pulse().replace('\t0\t1000\n', '\t0\t20\n'),
        content.STACK_TIMER: dummy(duration=10000, buff=1),
        content.SET2: dummy(), content.SET4: dummy(), content.SET6: dummy(),
        content.SHIELD: shield,
        content.DASH_SPEED: change(['attack speed', 'move speed', 'cast speed'], [100, 100, 150], [0, 0, 0], duration=5000),
        content.SKILL_COAT: skill_attack(10), content.SKILL_NECK: skill_attack(6), content.SKILL_STONE: skill_attack(10),
        content.RING_CRIT: change(['physical critical hit rate', 'magical critical hit rate'], [10, 10], [0, 0], duration=5000),
        content.SLOW: change(['move speed'], [-15], [1], duration=3000),
        content.SET_ARMOR: armor, content.SUPPORT_ARMOR: armor, content.RING_LATCH: dummy(),
    }
    for identity in content.PULSES.values():
        payloads[identity] = pulse()
    for count in range(1, 21):
        payloads[content.STACK_EFFECT_FIRST + count - 1] = change(['all attack bonus rate'], [count], [1])
    for identity, body in payloads.items():
        (OUT / f'{identity}.apd').write_text(body, encoding='utf8', newline='\n')
    print(f'Prepared {len(payloads)} private native status definitions.')


if __name__ == '__main__':
    prepare()
