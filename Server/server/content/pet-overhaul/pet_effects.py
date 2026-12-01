"""Authored companion effects and generic equipment specializations."""

import json
from pathlib import Path


def active(slot, seconds, *stats):
    return slot, seconds, stats


# A trait is attached to the skill whose animation and role communicate it.
# Speed uses the native 0.1% integer scale. Element and defense are flat values.
ACTIVE_TRAITS = {
    15: active(1, 6, ("attack speed", "+", 80)),
    41: active(0, 8, ("cast speed", "+", 120)),
    48: active(1, 6, ("move speed", "+", 110)),
    52: active(0, 5, ("attack speed", "+", 100)),
    58: active(0, 8, ("light resistance", "+", 18)),
    59: active(1, 7, ("attack speed", "+", 130)),
    60: active(1, 7, ("dark attack", "+", 11)),
    61: active(1, 8, ("physical defense", "+", 150)),
    62: active(1, 9, ("dark resistance", "+", 22)),
    68: active(0, 5, ("move speed", "+", 90)),
    70: active(0, 8, ("fire resistance", "+", 20)),
    107: active(1, 7, ("fire attack", "+", 13)),
    120: active(1, 5, ("physical critical hit rate", "+", 4)),
    130: active(0, 6, ("cast speed", "+", 90)),
    131: active(1, 9, ("physical defense", "+", 190)),
    157: active(1, 8, ("dark attack", "+", 15)),
    191: active(1, 10, ("fire attack", "+", 8), ("water attack", "+", 8)),
    194: active(0, 5, ("light attack", "+", 10)),
    259: active(1, 6, ("physical critical hit rate", "+", 3), ("magical critical hit rate", "+", 3)),
    301: active(1, 9, ("attack speed", "+", 70), ("cast speed", "+", 70)),
    444: active(1, 5, ("move speed", "+", 80)),
    484: active(1, 7, ("water attack", "+", 11)),
    485: active(0, 8, ("physical defense", "+", 110)),
    525: active(1, 6, ("attack speed", "+", 110)),
    527: active(0, 5, ("physical critical hit rate", "+", 3)),
    531: active(0, 5, ("move speed", "+", 100)),
    533: active(1, 6, ("attack speed", "+", 95)),
    568: active(1, 7, ("cast speed", "+", 145)),
    569: active(0, 6, ("water resistance", "+", 14)),
    644: active(1, 6, ("equipment physical attack", "%", 4)),
    646: active(1, 8, ("magical critical hit rate", "+", 4)),
    651: active(0, 7, ("light resistance", "+", 13)),
    675: active(1, 6, ("cast speed", "+", 140)),
    676: active(1, 5, ("physical defense", "+", 240)),
    677: active(1, 8, ("water attack", "+", 14)),
    994: active(0, 5, ("move speed", "+", 120)),
    1042: active(0, 6, ("attack speed", "+", 75), ("move speed", "+", 55)),
    2000: active(1, 7, ("move speed", "+", 95)),
    2001: active(1, 8, ("water resistance", "+", 24)),
    2002: active(1, 6, ("light attack", "+", 12)),
    2003: active(1, 6, ("move speed", "+", 105)),
    2113: active(1, 7, ("light attack", "+", 14)),
    2115: active(1, 6, ("attack speed", "+", 115)),
    2123: active(1, 6, ("cast speed", "+", 135)),
    2124: active(1, 7, ("fire attack", "+", 11)),
    2125: active(1, 8, ("magical critical hit rate", "+", 5)),
    2126: active(1, 8, ("fire resistance", "+", 24)),
    2127: active(1, 5, ("physical critical hit rate", "+", 5)),
    2170: active(0, 8, ("magical defense", "+", 150)),
    2171: active(1, 7, ("magical critical hit rate", "+", 4)),
    2213: active(1, 7, ("equipment physical attack", "%", 4), ("equipment magical attack", "%", 4), ("separate attack", "%", 4)),
    10092: active(1, 6, ("fire resistance", "+", 19)),
    50002: active(1, 6, ("physical defense", "+", 160), ("magical defense", "+", 160)),
    50031: active(0, 5, ("physical critical hit rate", "+", 4)),
    50032: active(1, 6, ("dark attack", "+", 14)),
    50033: active(1, 7, ("water attack", "+", 12)),
    50101: active(0, 7, ("fire resistance", "+", 16)),
    50106: active(0, 5, ("move speed", "+", 85)),
    50128: active(0, 7, ("attack speed", "+", 90)),
    50129: active(1, 6, ("physical critical hit rate", "+", 5)),
    50130: active(1, 8, ("physical defense", "+", 220)),
    50346: active(1, 6, ("move speed", "+", 100)),
    50495: active(0, 5, ("attack speed", "+", 85)),
    50496: active(1, 9, ("physical defense", "+", 175)),
    50497: active(1, 5, ("equipment physical attack", "%", 4)),
    50498: active(1, 6, ("move speed", "+", 75)),
    50499: active(0, 6, ("physical critical hit rate", "+", 4)),
    50500: active(1, 7, ("attack speed", "+", 105)),
    50501: active(1, 7, ("fire resistance", "+", 15)),
    50502: active(1, 9, ("magical defense", "+", 185)),
    50503: active(1, 6, ("cast speed", "+", 125)),
    50767: active(1, 5, ("move speed", "+", 135)),
}

SUPPORT = {
    18: {"name": "高效冥想", "slot": 0, "charge": 22, "mp": 16,
         "active": active(0, 9, ("cast speed", "+", 110)),
         "passive": "low_mp"},
    19: {"name": "幻盾守护", "slot": 0, "charge": 26, "mp": 20,
         "active": active(0, 10, ("physical defense", "+", 210), ("magical defense", "+", 210))},
    524: {"name": "光之咏", "slot": 0, "charge": 26, "mp": 16,
          "active": active(0, 8, ("cast speed", "+", 165), ("light resistance", "+", 16))},
    1026: {"name": "黎明祈祷", "slot": 0, "motion": 1, "charge": 24, "mp": 15, "cleanse": True},
}

# This is the effect of the creature's own cast, like the original ice snake skill.
ACTIVE_AILMENTS = {108: (1, 8, 12, 2, "freeze", "冰冻")}

# Dispatch IDs are consumed by the guarded DNFUI equipment hooks.
PET_LOADOUT = json.loads((Path(__file__).resolve().parent.parent /
                         "monster-companions/loadout.json").read_text(encoding="utf-8"))


def gear_description(spec):
    return spec["description"].format(**spec).replace("%", "%%").replace("\n", r"\n")


GEAR_PROCS = {
    PET_LOADOUT[color]["path"]: (
        PET_LOADOUT[color]["marker"], PET_LOADOUT[color]["chance"], condition,
        PET_LOADOUT[color]["cooldown"], gear_description(PET_LOADOUT[color]),
    )
    for color, condition in (("blue", ""), ("green", "counter"))
}

INNATE_TRAITS = {
    18: ("low_mp", "mp", 8, 20),
    57: ("counter", "dark", 4, 0),
    67: ("kill", "mp", 3, 10),
    120: ("back", "fire", 4, 0),
}

ACTIVE_STATS = {
    "attack speed": ("攻击速度", 10, True),
    "move speed": ("移动速度", 10, True),
    "cast speed": ("施放速度", 10, True),
    "physical critical hit rate": ("物理暴击率", 1, True),
    "magical critical hit rate": ("魔法暴击率", 1, True),
    "physical defense": ("物理防御力", 1, False),
    "magical defense": ("魔法防御力", 1, False),
    "fire attack": ("火属性强化", 1, False),
    "water attack": ("冰属性强化", 1, False),
    "light attack": ("光属性强化", 1, False),
    "dark attack": ("暗属性强化", 1, False),
    "fire resistance": ("火属性抗性", 1, False),
    "water resistance": ("冰属性抗性", 1, False),
    "light resistance": ("光属性抗性", 1, False),
    "dark resistance": ("暗属性抗性", 1, False),
    "equipment physical attack": ("物理攻击力", 1, True),
    "equipment magical attack": ("魔法攻击力", 1, True),
    "separate attack": ("独立攻击力", 1, True),
}


def status_script(effect, tag):
    _, seconds, stats = effect
    chunks = []
    display = {}
    for key, op, value in stats:
        chunks.append("[change status buff]\n" + tag("duration", seconds * 1000)
                      + tag("stat by condition", key, op, value) + "[/change status buff]\n")
        name, unit, percent = ACTIVE_STATS[key]
        amount = f"{value/unit:g}" + ("%%%%" if percent else "")
        display.setdefault(amount, []).append(name)
    parts = []
    for amount, names in display.items():
        names_text = names[0] if len(names) == 1 else "、".join(names[:-1]) + "和" + names[-1]
        each = "各" if len(names) > 1 else ""
        parts.append(f"{names_text}{each}增加{amount}")
    return "".join(chunks), "使主人" + "，".join(parts) + f"，效果持续{seconds}秒。"


def innate_script(design, tag, quote):
    mode, kind, amount, cooldown = design
    if mode == "low_mp":
        condition = tag("stat change", "mp", "<", "%", 25) + "[/stat change]\n"
        description = f"主人MP低于25%%时， 攻击命中敌人可恢复{amount}%%的MP。"
    elif mode == "kill":
        condition = tag("target death", 1)
        description = f"主人消灭敌人时， 恢复{amount}%%的MP。"
    else:
        condition = tag("attack condition", "counter" if mode == "counter" else "back attack")
        element = {"dark": "暗", "fire": "火"}[kind]
        trigger = "破招攻击" if mode == "counter" else "背击"
        description = f"主人{trigger}时， 附加{amount}%%的{element}属性伤害。"
    if cooldown:
        condition += tag("cooltime", cooldown * 1000)
        description += f" (冷却时间{cooldown}秒)"
    if kind == "mp":
        result = tag("target", "myself", -1) + tag("restore", "mp", "%", f"{amount}\t0")
    else:
        result = tag("add absolute damage", quote(kind), quote("%"), amount)
    return "[if]\n" + tag("attack success", 1) + condition + "[/if]\n[then]\n" + result + "[/then]\n", description


def ailment_script(effect, tag):
    _, seconds, chance, status_seconds, kind, name = effect
    payload = ("[active status buff]\n" + tag("duration", seconds * 1000)
               + tag("active status duration", status_seconds * 1000) + tag("probability", chance)
               + tag("reduce probability to human armor at pvp module", 80)
               + tag("active status buff event type", 2) + tag("active status", kind, -1)
               + "[/active status]\n[/active status buff]\n")
    description = f"{seconds}秒内， 主人攻击时有{chance}%%%%的几率使敌人进入{name}状态， 效果持续{status_seconds}秒。"
    return payload, description


def gear_effect(item):
    rank = {0: 0, 1: 1, 2: 2, 3: 3, 6: 4, 4: 5, 7: 5, 8: 5}.get(item["rarity"], 2)
    label = (item["name"] + " " + item["path"]).lower()
    if item["color"] == "red":
        power = 30 + rank * 20
        offset = 10 + rank * 5
        if any(word in label for word in ("牙", "爪", "喙", "tooth", "talon", "beak")):
            return {"creature physical attack": power + offset, "creature magical attack": power - offset}
        if any(word in label for word in ("宝珠", "眼", "bead", "orb", "eye")):
            return {"creature physical attack": power - offset, "creature magical attack": power + offset}
        return {"creature physical attack": power, "creature magical attack": power}
    if item["color"] == "blue":
        critical = 2.0 + rank
        if any(word in label for word in ("羽", "翼", "翅膀", "feather", "wing")):
            return {"creature physical critical hit": critical - 1, "creature magical critical hit": critical - 1,
                    "creature skill charge time rate": -(4.0 + rank)}
        return {"creature physical critical hit": critical, "creature magical critical hit": critical}
    if any(word in label for word in ("沙漏", "计时", "hourglass", "clock")):
        return {"creature skill over charge time rate": -(9.0 + rank * 2)}
    if any(word in label for word in ("冠", "tiara", "羽", "wind", "feather")):
        return {"creature skill charge time rate": -(8.0 + rank * 2)}
    return {"creature skill consume mp rate": -(10.0 + rank * 2)}


def companion_attack_rates(stats):
    return tuple(round(stats.get(f"creature {kind} attack", 0) / 5)
                 for kind in ("physical", "magical"))


def gear_proc_script(proc, tag):
    marker, probability, condition, cooldown, description = proc
    result = "[if]\n" + tag("attack success", 1)
    if condition:
        result += tag("attack condition", condition)
    result += tag("cooltime", cooldown * 1000) + "[/if]\n[then]\n"
    if probability < 100:
        result += tag("probability", probability)
    result += tag("target", "enemy", -1) + tag("equipment duration", 0)
    result += tag("passive object", f"{marker}\t0\t0\t0\t0\t0", "") + "[/passive object]\n[/then]\n"
    return result, description

