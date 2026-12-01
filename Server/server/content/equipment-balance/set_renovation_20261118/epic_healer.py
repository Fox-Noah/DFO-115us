"""Replace the four old support-only sets with their approved all-class effects."""
import argparse
from pathlib import Path

from dragon_series import own, skill_used, spawn
from epic_jewelry import EVADE, SET_PATH, TAKE_HIT, clock, final_damage, select, tech
from epic_tyrant import skill_event_author
from native import (COMMON, ROOT, Changes, ailment, appendage, attack, block, change_status,
                    damage_reduction, equipment, extra_damage, fixed_buff, periodic,
                    resource_above, restore, set_tier, stat_effect, status_marker, tag, three_attacks)

SETS = {
    12673: (('amulet', 100300947), ('wrist', 100312641), ('ring', 100322534)),
    12675: (('support', 100344898), ('magicstone', 100353081), ('earring', 100390021)),
    12724: (('amulet', 100300955), ('wrist', 100312649), ('ring', 100322542)),
    12727: (('support', 100344906), ('magicstone', 100353089), ('earring', 100390029)),
}
OLD_SKILL_FIELDS = ('skill data up', 'skill levelup', 'all skill item container', 'item aura',
                    'skill attack data rate', 'skill index attack data rate')
VEIL_READY, VEIL_ACTIVE, VOID_RING_READY, CLEAN_TRUTH, TRUTH_PURGE_READY, TRUTH_REWARD = range(-964439, -964433)
MUSIC_PULSE = -964433
VOID_HIT, VOID_DASH, VOID_EVADE, CHORD_HIT, TRUTH_PURGE, TRUTH_ARMOR = range(964440, 964446)
SOUND_RESISTANCE, THREE_VOICES = range(964452, 964454)
SINGLE_RECOVERY = 963350


def piece(changes, set_id, effects, tier):
    for (slot, identity), (copy, body) in zip(SETS[set_id], effects, strict=True):
        path = f'{COMMON}{slot}/{identity}.equ'
        changes.put(path, equipment(changes.read(path), copy, body, remove_buff=True,
                                    remove_fields=OLD_SKILL_FIELDS))
    changes.put(f'{SET_PATH}set_item_{set_id}.equ', '#PVF_File\n' + set_tier(3, *tier))


def on_dash():
    return tag('set my state', 1) + tag('my state', 'dash')


def void(changes):
    wrist = block(TAKE_HIT, spawn(VOID_HIT)) + block(on_dash(), spawn(VOID_DASH))
    wrist += block(select(VEIL_READY, 50), fixed_buff('camoflage', 4000))
    wrist += stat_effect(three_attacks(22), select(VEIL_ACTIVE), 150)
    ring = tag('stuck resistance', 150) + final_damage(20, select(VOID_RING_READY))
    ring += block(TAKE_HIT, spawn(VOID_HIT)) + block(EVADE, spawn(VOID_EVADE))
    piece(changes, 12673, (
        ('所有属性强化 +26。\n攻击时，使敌人进入失明状态5秒。攻击失明状态的敌人时，技能攻击力 +18%。',
         tag('all elemental attack', 26) + block(attack(), ailment('blind', 5000, (80, 20)), 'enemy')),
        ('受到攻击或前冲时，进入无影状态并获得伪装，持续4秒。（冷却时间10秒）\n处于伪装状态或超过3秒未受击时，物理、魔法、独立攻击力 +22%。', wrist),
        ('回避率 +15%，被破招攻击时所受伤害 -30%。\n最终伤害 +20%。受击后该效果失效4秒，成功回避攻击时立即恢复。', ring),
    ), ('火、暗属性强化中哪一项更高，就赋予武器对应的属性攻击。两项相同时赋予火属性攻击。\n攻击时，附加24%伤害。\n进入无影状态或成功回避攻击时，恢复最大HP、MP的5%。（两种效果共用5秒冷却时间）',
        extra_damage('all', 24)))


def music(changes, engine):
    selected = [row for row in engine.rows if 1 <= row['sp'] <= 4]
    power = '[skill index attack data rate]\n'
    power += ''.join(f'\t{row["token"]}\n\t{row["id"]}\t15\n' for row in selected)
    power += '[/skill index attack data rate]\n'
    stone = tag('all activestatus resistance', -250)
    stone += block(TAKE_HIT, spawn(CHORD_HIT))
    tier = power + extra_damage('dark', 22, attack() + own(MUSIC_PULSE))
    tier += block(attack() + resource_above('hp', '<', 50) + clock(3000), restore('hp', 2))
    piece(changes, 12675, (
        ('在前一次施放技能后的5秒内施放另一项技能时，触发悲鸣回响。该次技能额外增加22%的伤害增加量。', ''),
        ('所有异常状态抗性 -25%。\n受到攻击或施放技能时，有15%的几率使自身和350px范围内的敌人进入混乱状态4秒。（两种效果共用10秒冷却时间）\n攻击混乱状态的敌人时，技能攻击力 +24%。', stone),
        ('每施放4次技能，第4次触发高潮变奏。该次技能MP消耗量 +60%、冷却时间 -25%、技能攻击力 +32%。', ''),
    ), ('消耗1～4 SP的技能攻击力 +15%。\n发动高潮变奏或悲鸣回响后的8秒内，攻击附加22%暗属性伤害。\nHP低于50%时，攻击命中恢复最大HP的2%。（冷却时间3秒）', tier))


def truth(changes):
    necklace = stat_effect(three_attacks(24), select(CLEAN_TRUTH), 150)
    wrist = tag('all activestatus resistance', 350)
    high = periodic(100) + resource_above('hp', '>', 80)
    wrist += block(high, fixed_buff('superarmor', 150))
    wrist += stat_effect((('all elemental attack', 35, '+'),), high, 150)
    wrist += block(TAKE_HIT + resource_above('hp', '>', 80), spawn(TRUTH_ARMOR))
    wrist += stat_effect(damage_reduction(25), periodic(100) + resource_above('hp', '<', 80), 150)
    ring = block(select(TRUTH_PURGE_READY, 50), appendage(SINGLE_RECOVERY, 0) +
                 tag('add check count', SINGLE_RECOVERY, '+', 1) +
                 tag('active status recovery', '`any`') + spawn(TRUTH_PURGE))
    piece(changes, 12724, (
        ('未处于有害异常状态时，获得无瑕，物理、魔法、独立攻击力 +24%。\n进入异常状态或单次受击损失超过最大HP的15%时，无瑕破碎6秒，使敌人的物理、魔法防御力 -15%，持续6秒。（降低防御力的冷却时间10秒）', necklace),
        ('所有异常状态抗性 +35%。\nHP高于80%时保持霸体，所有属性强化 +35。HP低于80%时，所受伤害 -25%。', wrist),
        ('对稀有、精英和领主怪物造成的伤害 +22%。\n进入异常状态时，解除自身1种异常状态并恢复最大HP的5%。（冷却时间12秒）', ring),
    ), ('处于无瑕状态时，技能攻击力 +25%。\n解除异常状态或以霸体承受攻击后的10秒内，攻击附加22%伤害。',
        tech(25, select(CLEAN_TRUTH)) + extra_damage('all', 22, attack() + own(TRUTH_REWARD))))


def skill_data(rows, field, mode, value):
    body = '[skill data up]\n'
    for row in rows:
        body += f'\t[{row["token"]}]\n\t{row["id"]}\n\t[all]\n\t[{field}]\n\t0\n\t{mode}\n\t{value}\n'
    return body + '[/skill data up]\n'


def sound(changes, engine):
    support = tag('HP MAX', 1500)
    support += block(periodic(1000), restore('hp', 1.5) + restore('mp', 1.5))
    support += tech(22, periodic(100) + resource_above('hp', '>', 60))
    skills = [row for row in engine.rows if row['awakening_stage'] == 0 and row['type'] == 'active']
    ground = skill_data(skills, 'skill scale data', '%', 25) + stat_effect(three_attacks(20))
    ground += block(attack(), appendage(SOUND_RESISTANCE, 8000), 'all enemy', 400)
    tier = skill_data(skills, 'cooltime recovery', '+', 20)
    tier += block(periodic(8000), appendage(THREE_VOICES, 8000))
    tier += extra_damage('all', 24, attack() + own(THREE_VOICES))
    piece(changes, 12727, (
        ('最大HP +1500。\n每秒恢复最大HP、MP的1.5%。\nHP高于60%时，技能攻击力 +22%。', support),
        ('攻击时，有12%的几率使450px范围内的敌人进入睡眠或感电状态4秒，随机选择一种。感电伤害为攻击力的4%。（冷却时间6秒）\n攻击睡眠或感电状态的敌人时，本次攻击所有属性强化 +45，最终伤害 +18%。', ''),
        ('非觉醒技能范围 +25%，物理、魔法、独立攻击力 +20%。\n攻击时，使400px范围内敌人的所有属性抗性 -15，持续8秒。', ground),
    ), ('非觉醒技能冷却时间恢复速度 +20%。\n每8秒发动三籁共振，持续8秒。三籁共振时，攻击附加24%伤害。\n攻击睡眠状态的敌人时，无视其护甲减伤，造成的伤害额外 +15%。', tier))


def render(work):
    changes = Changes()
    engine = skill_event_author().Engine()
    void(changes)
    music(changes, engine)
    truth(changes)
    sound(changes, engine)
    payloads = {
        SOUND_RESISTANCE: change_status(8000, tuple((f'{element} resistance', 0, -15)
                                                   for element in ('fire', 'water', 'dark', 'light'))),
        THREE_VOICES: status_marker(8000),
    }
    changes.register_appendages('renovation_20261118', payloads)
    names = (
        'VEIL_READY', 'VEIL_ACTIVE', 'VOID_RING_READY', 'CLEAN_TRUTH', 'TRUTH_PURGE_READY', 'TRUTH_REWARD',
        'MUSIC_PULSE', 'VOID_HIT', 'VOID_DASH', 'VOID_EVADE', 'CHORD_HIT', 'TRUTH_PURGE', 'TRUTH_ARMOR', 'THREE_VOICES')
    header = ROOT / '补丁合集/equipment-conditions/epic_healer_data.h'
    header.write_text('#pragma once\nnamespace epic_healer_data {\n' +
                      ''.join(f'inline constexpr int {name} = {globals()[name]};\n' for name in names) +
                      '}\n', encoding='utf-8')
    changes.apply(work)


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--work', type=Path, required=True)
    render(parser.parse_args().work)
