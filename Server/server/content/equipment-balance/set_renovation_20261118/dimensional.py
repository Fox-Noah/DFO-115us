"""Dimension Collapse and the Time and Space bracelet."""
import argparse
from pathlib import Path

from native import (COMMON, ROOT, SET4, Changes, appendage, block, change_status, damage_reduction,
                    equipment, extra_damage, fixed_buff, on_dash_end, on_dash_hit, periodic,
                    remaining_cooldown, set_tier, stat_effect, strength, tag)

DEFENSE = 964013
RING_COUNTER = 24
RING_INCOMING_COUNTER = 20
RING_ID = 100322712


def render_counter_damage():
    generated = ('#pragma once\n\n'
                 '// Author: Server/server/content/equipment-balance/set_renovation_20261118/dimensional.py\n'
                 'namespace equipment_counter_damage {\n'
                 f'inline constexpr unsigned DimensionalRing = {RING_ID};\n'
                 f'inline constexpr double DamageRate = {1 + RING_COUNTER / 100:.2f};\n'
                 f'inline constexpr double DamageTakenRate = {1 + RING_INCOMING_COUNTER / 100:.2f};\n'
                 '}\n')
    header = ROOT / '补丁合集/equipment-conditions/counter_damage_data.h'
    header.write_text(generated, encoding='utf-8')


def prepare(changes):
    dash = stat_effect(damage_reduction(-15), periodic(100) + tag("my state", "dash"), 150)
    necklace = block(on_dash_hit(), appendage(DEFENSE, 10000), "enemy") + dash
    bracelet = tag("skill cooltime reduce", -12) + stat_effect(strength(12), on_dash_end(), 4000)
    bracelet_copy = "非觉醒技能冷却时间-12%\n前冲结束后4秒内，力量、智力+12%"
    pieces = (
        ("amulet/100301123.equ", ("前冲攻击命中敌人时，使其物理、魔法防御力-15%，持续10秒\n"
                                "前冲时，受到的物理、魔法伤害+15%"), necklace),
        ("wrist/100312833.equ", bracelet_copy, bracelet),
        ("wrist/100312943.equ", bracelet_copy, bracelet),
        (f"ring/{RING_ID}.equ", (f"破招攻击力+{RING_COUNTER}%\n被破招攻击时，"
                                f"所受伤害+{RING_INCOMING_COUNTER}%"), ""),
    )
    for path, copy, effects in pieces:
        relative = COMMON + path
        changes.put(relative, equipment(changes.read(relative), copy, effects))

    copy = ("力量、智力+5%\n攻击时，附加14%的伤害\n前冲攻击命中敌人时，获得2秒霸体，"
            "并使剩余冷却时间不超过15秒的一项非觉醒技能立即冷却（优先选择剩余冷却时间较长的技能，冷却时间10秒）")
    effects = stat_effect(strength(5)) + extra_damage("all", 14)
    effects += block(on_dash_hit() + tag("cooltime", 10000), fixed_buff("superarmor", 2000) +
                     remaining_cooldown("longest cool time skill", -100, limit=15000))
    for identity in (12779, 12796):
        changes.put(SET4 + f"{identity}_set_item.equ", "#PVF_File\n" + set_tier(3, copy, effects))
    changes.register_appendages("local_set_renovation", {
        DEFENSE: change_status(10000, (("equipment physical defense rate", 1, -15),
                                      ("equipment magical defense rate", 1, -15))),
    })


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--work", type=Path, required=True)
    changes = Changes()
    prepare(changes)
    changes.apply(parser.parse_args().work)
    render_counter_damage()
