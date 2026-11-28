"""Corruption of Darkness, including the Time and Space earring."""
from pathlib import Path
import argparse

from native import (COMMON, SET4, Changes, ailment, appendage, attack, block, change_status,
                    defense, enchant, equipment, extra_damage, periodic, restore, set_tier,
                    stat_effect, strength, tag)

MASK_DEFENSE, HORN_DARK, SET_DARK = 964010, 964011, 964012


def prepare(changes):
    status = tag("my active status", "any")
    gear = (
        ("support/100345239.equ",
         "物理、魔法防御力-15%\n攻击时，使敌人进入失明状态5秒，并使其物理、魔法防御力-15%，持续10秒",
         stat_effect(defense(-15)) + block(attack(), ailment("blind", 5000, (80, 20)), "enemy") +
         block(attack(), appendage(MASK_DEFENSE, 10000), "enemy")),
        ("magicstone/100353400.equ",
         "每2秒使300px范围内的敌人暗属性抗性-15，持续10秒",
         tag("dark attack", 22) + tag("all elemental resistance", -25) +
         block(periodic(2000), appendage(HORN_DARK, 10000), "all enemy", 300)),
        ("earring/100390327.equ",
         "处于异常状态时，所有技能MP消耗量+25%、技能攻击力+28%",
         tag("all activestatus resistance", -300) +
         stat_effect((("skill mp cost rate", 25), ("skill attack bonus rate", 28)),
                     periodic(100) + status, 150)),
    )
    for piece, copy, effects in (*gear, ("earring/100390411.equ", *gear[-1][1:])):
        relative = COMMON + piece
        changes.put(relative, equipment(changes.read(relative), copy, effects))

    effects = enchant("dark") + stat_effect(strength(5)) + extra_damage("dark", 14)
    effects += block(periodic() + status, appendage(SET_DARK, 10000), "all enemy", 400)
    effects += block(tag("hit", 1), appendage(SET_DARK, 10000), "all enemy", 400)
    for resource in ("hp", "mp"):
        effects += block(attack() + tag("cooltime", 3000), restore(resource, 2))
    copy = ("赋予武器暗属性攻击。力量、智力+5%\n攻击时，附加14%的暗属性伤害\n"
            "处于异常状态或被攻击时，使400px范围内的敌人暗属性抗性-15，持续10秒\n"
            "攻击时，恢复2%的HP和MP（冷却时间3秒）")
    for identity in (12780, 12797):
        changes.put(SET4 + f"{identity}_set_item.equ", "#PVF_File\n" + set_tier(3, copy, effects))
    changes.register_appendages("local_set_renovation", {
        MASK_DEFENSE: change_status(10000, (
            ("equipment physical defense rate", 1, -15), ("equipment magical defense rate", 1, -15))),
        HORN_DARK: change_status(10000, (("dark resistance", 0, -15),)),
        SET_DARK: change_status(10000, (("dark resistance", 0, -15),)),
    })


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--work", type=Path, required=True)
    changes = Changes()
    prepare(changes)
    changes.apply(parser.parse_args().work)
