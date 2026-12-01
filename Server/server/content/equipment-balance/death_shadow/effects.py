"""Generate the approved independent APD payloads for guarded injection."""
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parents[5]
WORK = ROOT / '任务区/死亡阴影定稿_20261113/effect-candidates'
sys.path.insert(0, str(ROOT / 'Server/server/content/talent-skills'))
from sp_anchor_effects import Engine


def change_status(names, values, percent_flags):
    strings = ''.join('\t`' + name + '`\n' for name in names)
    flags = '\t' + '\t'.join(map(str, percent_flags)) + '\n'
    numbers = '\t' + '\t'.join(f'{value:.1f}' for value in values) + '\n'
    return ('#PVF_File\n[type]\n\t`change status`\n[duration]\n\t0\n[buff]\n\t0\n'
            '[max overlap]\n\t1\n[create limit count]\n\t1\n[renewal appendage]\n\t1\n'
            '[string data]\n' + strings + '[/string data]\n[int data]\n' + flags +
            '[/int data]\n[float data]\n' + numbers + '[/float data]\n')


def marker(duration=0):
    return ('#PVF_File\n[type]\n\t`dummy`\n[duration]\n\t' + str(duration) + '\n'
            '[buff]\n\t0\n[max overlap]\n\t1\n[create limit count]\n\t1\n'
            '[renewal appendage]\n\t1\n')


def cooldown_payload():
    engine = Engine()
    skills = {}
    for row in engine.rows:
        if row['awakening_stage'] == 0:
            skills[(row['job'], row['id'])] = row['token']
    for row in engine.legacy:
        # The current talent author treats active level 50/85/100 skills as
        # awakening identities; unselected legacy rows use that same rule.
        if row['level'] not in (50, 85, 100):
            skills[(row['job'], row['id'])] = row['token']
    records = []
    for (_, skill_id), token in sorted(skills.items()):
        records.append(f'\t[{token}]\n\t`{skill_id}`\n\t[all]\n\t[cooltime]\n\t`0`\n\t%\n\t`-20`\n')
    return ('#PVF_File\n[type]\n\t`skill data up`\n[duration]\n\t0\n[buff]\n\t0\n'
            '[max overlap]\n\t1\n[create limit count]\n\t1\n[int data]\n[/int data]\n'
            '[string data]\n' + ''.join(records) + '[/string data]\n[float data]\n[/float data]\n'), len(skills)


def prepare():
    WORK.mkdir(parents=True, exist_ok=True)
    payloads = {
        'physical_magic_reduction.apd': change_status(
            ['physical damage reduce percent', 'magical damage reduce percent'], [35, 35], [1, 1]),
        'three_attack.apd': change_status(
            ['equipment physical attack', 'equipment magical attack', 'separate attack'], [30, 30, 30], [1, 1, 1]),
        'critical_rate.apd': change_status(
            ['physical critical hit rate', 'magical critical hit rate'], [10, 10], [0, 0]),
        'evasion.apd': change_status(['stuck resistance'], [300], [0]),
    }
    payloads['non_awakening_cooldown.apd'], count = cooldown_payload()
    for identity in range(963146, 963158):
        payloads[f'{identity}.apd'] = marker()
    payloads['skill_attack.apd'] = ('#PVF_File\n[type]\n\t`skill attack bonus rate`\n'
        '[duration]\n\t0\n[buff]\n\t0\n[max overlap]\n\t1\n[create limit count]\n\t1\n'
        '[renewal appendage]\n\t1\n[string data]\n\tall\n\t`-1`\n\t`-1`\n[/string data]\n'
        '[int data]\n\t30\n[/int data]\n')
    payloads['counter.apd'] = (ROOT / 'script/appendage/equipment/local_custom_gbf/defensive_counter_l11.apd').read_text(encoding='utf-8-sig')
    payloads['normal_hit_signal.apd'] = (ROOT / 'script/appendage/equipment/local_rework_20261113/hell_guard_pulse.apd').read_text(encoding='utf-8-sig')
    count_file = ROOT / 'script/appendage/equipment/100lv_epic/armor/armorleather/100lv_epic_leather_deathshadow_3set_count2.apd'
    growth = count_file.read_text(encoding='utf-8-sig').replace('\r\n', '\n')
    growth = growth.replace('[max overlap]\n\t5\n', '[max overlap]\n\t999\n')
    growth = growth.replace('[create limit count]\n\t5\n', '[create limit count]\n\t999\n')
    payloads['growth_6590.apd'] = growth
    for name, text in payloads.items():
        (WORK / name).write_text(text, encoding='utf8', newline='\n')
    print(f'Prepared {len(payloads)} effect candidates; non-awakening skill identities: {count}')


if __name__ == '__main__':
    prepare()
