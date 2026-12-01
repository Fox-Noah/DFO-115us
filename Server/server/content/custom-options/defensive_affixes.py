"""Targeted author for the defensive affix expansion and its 25-level effects."""

import argparse
from decimal import Decimal, ROUND_HALF_UP
import json
from pathlib import Path
import re
import zipfile

from author import combat, passive, tag
from gbf import Author, bonus, defense, hp, trigger
from growth import header_source, native_level, native_rule_header, numeric_text, policy_source, render
from skill_catalog import ROOT, SCRIPT, read, registry


HERE = Path(__file__).parent
DESIGN = HERE / "design.json"
COPY = HERE / "defensive-affix-copy.json"
TOOLTIP = ROOT / "补丁合集/tooltip90"
REGISTRY = "etc/newrandomoption/newrandomoption.lst"
GROUPS = "etc/newrandomoption/randomoptiondropgroup.etc"
APPENDAGES = "list/appendage.lst"
LEVELS = range(1, 26)
ELEMENTS = {
    "fire": ("红莲", "火"), "water": ("雾水", "冰"),
    "light": ("雷霆", "光"), "dark": ("奈落", "暗"),
}


def amount(low, high, level, step=1):
    step = Decimal(str(step))
    x = Decimal(str(low)) + (Decimal(str(high)) - Decimal(str(low))) * (level - 1) / 24
    result = (x / step).quantize(Decimal(1), rounding=ROUND_HALF_UP) * step
    return int(result) if result == int(result) else float(result)


def restore(resource, value):
    return tag("restore", resource, "%", f"{value}\t0")


def threshold(resource, operator, value):
    return tag("stat change", resource, operator, "%", value)


def at_interval(interval, condition, effect):
    return trigger(tag("time", f"{interval}\t1\t{interval}") + condition, effect)


def empty_guard_body(counter):
    """Keep the native slot counter alive; renew armor only at the threshold."""
    tick = tag("time", "200\t1\t0")
    body = trigger(tick + tag("not my appendage", counter), tag("appendage", counter))
    condition = tick + tag("my appendage", counter)
    condition += tag("check count appendage", counter, ">=", 10)
    # This is the original native 50325 superarmor effect, now gated by
    # the requested empty-slot threshold instead of a command-cast event.
    return body + trigger(condition, tag("buff", "superarmor"), duration=650)


def scale_block(body, tag_name, pattern, value):
    return re.sub(rf"(\[{tag_name}\]\s+{pattern})-?\d+(?:\.\d+)?",
                  lambda m: m[1] + str(value), body)


def priority_marker(ident, ordered):
    priority = ordered.index(ident)
    condition = tag("time", "200\t1\t0")
    condition += "".join(tag("not my appendage", other) for other in ordered[priority + 1:])
    effect = "".join(tag("remove appendage", other) for other in ordered[:priority])
    return trigger(condition, effect + tag("appendage", ident))


def relocate_25_levels(author, selected):
    """Allocate APDs for the high levels whose old numeric IDs alias other effects."""
    design = author.design
    specs = design["growth"]["families"]
    bands = {
        "high_hp": ("gbf_stamina", "hp", False),
        "low_hp": ("gbf_enmity", "hp", True),
        "low_mp": ("resource_low", "mp", True),
        "gbf_resource_overflow": ("resource_overflow", "mp", False),
    }
    for element in ELEMENTS:
        bands[f"gbf_stamina_{element}"] = (f"gbf_stamina_{element}", "hp", False)
        bands[f"gbf_enmity_{element}"] = (f"gbf_enmity_{element}", "hp", True)
    for family, (prefix, resource, reverse) in bands.items():
        selected.add(family)
        for level in range(16, 26):
            row = specs[family]["levels"][level - 1]
            high = float(re.findall(r"(?<!\d)\d+(?:\.\d+)?", row["description"])[-1])
            replacements = {}
            old_ids = re.findall(r"\[appendage\]\s+(\d+)", row["body"])
            for stage, old_id in enumerate(old_ids):
                fraction = (9 - stage) / 9 if reverse else (stage + 1) / 10
                key = f"{prefix}_l{level}_{resource}{stage}"
                if family.startswith(("gbf_stamina_", "gbf_enmity_")):
                    element = family.rsplit("_", 1)[1]
                    value = amount(high * fraction, high * fraction, 1, 1)
                    new_id = author.apd(key, "change status", (element + " attack",),
                                        (0,), (float(value),), duration=650)
                else:
                    value = amount(high * fraction, high * fraction, 1)
                    new_id = author.apd(key, "skill attack bonus rate", ("all", "-1", "-1"),
                                        (value,), duration=650)
                replacements[old_id] = new_id
            row["body"] = re.sub(r"(\[(?:remove )?appendage\]\s+)(\d+)",
                                 lambda m: m[1] + str(replacements.get(m[2], m[2])), row["body"])
    for family, prefix in (
        ("gbf_progression", "progression_stack"), ("gbf_critical_domain", "critical_domain"),
        ("gbf_resource_incineration", "resource_incineration"),
    ):
        selected.add(family)
        for level in range(16, 26):
            row = specs[family]["levels"][level - 1]
            key = f"{prefix}_l{level}"
            if family == "gbf_progression":
                ident = author.apd(key, "change status", ("fire attack",), (0,), (0,), overlap=10)
            else:
                value = int(re.findall(r"(\d+)%", row["description"])[-1])
                if family == "gbf_critical_domain":
                    ident = author.apd(key, "skill attack bonus rate", ("all", "-1", "-1"),
                                       (0,), duration=650)
                    design["native_rules"][key] = dict(id=ident, kind="critical_multiplier", amount=value)
                else:
                    ident = author.apd(key, "skill attack bonus rate", ("all", "-1", "-1"),
                                       (value,), duration=1000)
            old_id = re.search(r"\[appendage\]\s+(\d+)", row["body"])[1]
            row["body"] = re.sub(r"(\[(?:appendage|my appendage count)\]\s+)" + old_id + r"(?!\d)",
                                 lambda m: m[1] + str(ident), row["body"])


def shield(author, key, level, source, percent, stack):
    entries = author.design["appendages"]
    key = f"defensive_{key}_l{level}"
    old = entries.get(key)
    ident = old["id"] if old else next(author.free_apd)
    path = f"appendage/equipment/local_custom_gbf/{key}.apd"
    # The relative animation path in the stock shield starts from Proper/.
    text = read(SCRIPT / source).replace("../../../../../animation/", "../../../animation/")
    text = scale_block(text, "int data", "", percent)
    if stack:
        text = scale_block(text, "max overlap", "", 78)
        text = re.sub(r"\[(?:create limit count|renewal appendage)\]\s+\d+\s*", "", text)
    entries[key] = dict(id=ident, path=path, source=text)
    return ident


def native_content(author, copy, selected):
    specs = author.design["growth"]["families"]
    rows = author.design["definitions"]
    original = {}
    for row in rows:
        original.setdefault(row["family"], []).append(row)

    def old_body(family, level):
        spec = specs[family]
        if "levels" in spec:
            return spec["levels"][level - 1]["body"]
        anchors = sorted(original[family], key=lambda row: row["tier"])
        if len(anchors) == 1:
            return native_level(anchors[0], level)[0]
        return numeric_text([row["body"] for row in anchors], level)

    def set_family(key, name, build, *, template=None):
        if key not in specs:
            specs[key] = dict(name=name, ids=[next(author.free) for _ in LEVELS],
                              weight=100, job="all", growtypes=255, category="general")
        spec = specs[key]
        spec["name"] = name or spec["name"]
        levels = []
        for level in LEVELS:
            body, values = build(level)
            levels.append(dict(body=body, description=copy[template or key].format(**values)))
        spec["levels"] = levels
        spec["description_owner"] = "defensive-affixes"
        selected.add(key)

    shield_root = "appendage/equipment/105Lv_Equipment/NewRandomOption/Random/Proper/"

    def barrier(key, level, low, high, filename, condition, seconds, cooldown, stack=False):
        value = amount(low, high, level)
        ident = shield(author, key, level, shield_root + filename, value, stack)
        extra = tag("stun resistance", 400) if key == "indomitable" else ""
        return extra + trigger(condition + tag("cooltime", cooldown * 1000),
                               tag("appendage", ident), duration=seconds * 1000), {
                                   "value": value, "cooldown": cooldown,
                               }

    set_family("native_50124", None, lambda l: barrier(
        "indomitable", l, 10, 20, "50124_Barrier.apd", tag("hit", 1), 20, 45, True))
    set_family("native_50216", None, lambda l: barrier(
        "rampart", l, 50, 50, "50216_Hit_Barrier.apd", tag("check damage", "%", 10),
        20, amount(60, 30, l)))
    set_family("native_50286", None, lambda l: barrier(
        "purity", l, 5, 10, "50286_Shield.apd", tag("hit", 1), 15, 1))

    def scaled(low, high, make_body, step=1):
        def build(level):
            value = amount(low, high, level, step)
            return make_body(value), {"value": value}
        return build

    set_family("gbf_guard", None, scaled(10, 40, lambda v: passive(hp(v)), .5))
    set_family("gbf_defense", None, scaled(10, 45, lambda v: passive(defense(v)), .5))
    for key, reverse, low, high in (
        ("gbf_stamina_defense", False, 20, 60), ("gbf_enmity_defense", True, 30, 100),
    ):
        def defense_bands(level, key=key, reverse=reverse, low=low, high=high):
            value = amount(low, high, level, .5)
            return author.hp_bands(key, level, value / (9 if reverse else 10),
                                   reverse, defensive=True), {"value": value}
        set_family(key, None, defense_bands)

    for key, name, target, fuel in (
        ("gbf_resource_spirit_heal", "生命通道", "hp", "mp"),
        ("gbf_resource_blood_wine", "能量通道", "mp", "hp"),
    ):
        set_family(key, name, scaled(2, 5, lambda v, target=target, fuel=fuel:
            at_interval(1000, threshold(target, "<=", 50) + threshold(fuel, ">" if fuel == "hp" else ">=", 1),
                        restore(fuel, -1) + restore(target, v)), .5))

    set_family("native_50181", None, scaled(5, 20, lambda v: trigger(
        tag("time", "500\t1\t0") + threshold("mp", "<=", 30) + tag("cooltime", 10000),
        tag("restore", "mp", "%", f"{v}\t1"))))
    set_family("gbf_resource_ocean", None, scaled(20, 45, lambda v: tag("MP MAX rate", v), .5))
    set_family("gbf_resource_meditate", None, scaled(15, 50, lambda v: passive(
        tag("stat by condition", "mp regen rate", "%", v)), .5))
    set_family("gbf_resource_tide", None, scaled(1, 3, lambda v:
        at_interval(1000, threshold("mp", "<=", 50), restore("mp", v)), .5))

    def reset_skill(level):
        chance = amount(5, 15, level)
        reset = (
            tag("specified remain skill cooltime change") + tag("target case", "random skill")
            + tag("cooltime condition", ">", 0) + tag("change value", "%", -100)
            + "[/specified remain skill cooltime change]\n"
        )
        return trigger(tag("attack success", 1) + tag("cooltime", 15000),
                       tag("probability", chance) + reset), {"chance": chance}
    set_family("skill_reset", "流转", reset_skill)

    def counter_attack(level):
        value = amount(25, 50, level)
        marker = author.marker(f"defensive_counter_l{level}", "counter_multiplier", value)
        return marker, {"value": value}
    set_family("native_50247", None, counter_attack)

    empty_slots = author.apd("defensive_empty_slots", "empty skill slot count",
                             extra=tag("create limit count", 1))
    author.design.pop("defensive_empty_slots", None)
    for key, kind, name, bounds in (
        ("native_50325", "empty_guard", None, (1, 5)),
        ("seal_armor_always", "armor_guard", None, (10, 20)),
        ("balance_light", "balanced_guard", "均衡之光", (10, 25)),
        ("balance_dark", "balanced_damage", "均衡之暗", (10, 25)),
        ("universal_damage", "universal", "全能", (5, 15)),
        ("attack_guard", "attack_guard", "招架", (10, 20)),
        ("flat_guard", "flat_guard", "坚壳", (100, 1500)),
        ("coin_limit", "coin_limit", "续命", (1, 5)),
        ("auto_revive", "auto_revive", "复生", (1, 3)),
    ):
        def basic_rule(level, key=key, bounds=bounds):
            value = amount(*bounds, level, .5 if key in ("native_50325", "universal_damage") else 1)
            if key == "native_50325":
                body = empty_guard_body(empty_slots)
            elif key == "seal_armor_always":
                body = trigger(tag("time", "200\t1\t0"), tag("appendage", 81852))
            else:
                body = ""
            return body, {"value": value}
        set_family(key, name, basic_rule)
        if kind != "auto_revive":
            specs[key]["defensive_rule"] = dict(kind=kind, bounds=bounds,
                                                half=key in ("native_50325", "universal_damage"))

    set_family("plunder", "掠夺", lambda l: ("", dict(value=amount(100, 500, l), secondary=amount(1, 15, l))))

    for key, name, kind in (
        ("spirit_strength", "激力", "spirit_strength"),
        ("spirit_intelligence", "激智", "spirit_intelligence"),
    ):
        set_family(key, name, scaled(10, 30, lambda v: ""))
        specs[key]["defensive_rule"] = dict(kind=kind, bounds=(10, 30))

    gold_marker = author.apd("defensive_gold_armor", "super armor", duration=15000)
    def gold_armor(level):
        cooldown = amount(30, 15, level, .5)
        condition = tag("use skill condition", "use skill item", ">=", 0)
        condition += tag("cooltime", int(cooldown * 1000))
        condition += tag("not my appendage", gold_marker)
        return trigger(condition, tag("probability", 5) + tag("appendage", gold_marker), duration=15000), {
            "cooldown": cooldown,
        }
    set_family("seal_armor_hit", None, gold_armor)

    recovery = [author.apd(f"defensive_transcend_l{level}", "skill data up") for level in LEVELS]
    # Keep the original APD type and token types. The amount is the last
    # string cell in the stock cooldown-recovery payload.
    stock_recovery = read(SCRIPT / (shield_root + "55018_Cooltime_Recovery.apd"))
    for level in LEVELS:
        key = f"defensive_transcend_l{level}"
        value = amount(15, 45, level)
        tick = chr(96)
        author.design["appendages"][key]["source"] = stock_recovery.replace(
            f"{tick}30{tick}", f"{tick}{value}{tick}"
        ).replace("+30%%", f"+{value}%%")
    transcend_markers = [author.apd(f"defensive_transcend_marker_{level}", "skill attack bonus rate",
                                     ("all", "-1", "-1"), (0,), duration=650) for level in LEVELS]

    def transcend(level):
        value = amount(15, 45, level)
        marker = transcend_markers[level - 1]
        body = priority_marker(marker, transcend_markers)
        condition = tag("use skill condition", "use skill item", ">", 9) + tag("my appendage", marker)
        effect = "".join(tag("remove appendage", other) for other in recovery if other != recovery[level - 1])
        return body + trigger(condition, effect + tag("appendage", recovery[level - 1]), duration=30000), {
            "value": value,
        }
    set_family("native_50246", None, transcend)

    awakening = {}
    for level in LEVELS:
        for element in ("none", *ELEMENTS):
            key = "gbf_awakening" if element == "none" else f"gbf_awakening_{element}"
            value = amount(8, 34, level) if element == "none" else amount(16, 70, level)
            secondary, health, final = amount(10, 44, level), amount(10, 44, level), amount(3, 13, level)
            if element == "none":
                names = ("equipment physical attack", "equipment magical attack", "separate attack")
                flags, values = (1, 1, 1), (value, value, value)
            else:
                names, flags, values = (element + " attack",), (0,), (value,)
            names += ("equipment physical defense", "equipment magical defense", "hp max", "all attack bonus rate")
            flags += (1, 1, 1, 1)
            values += (secondary, secondary, health, final)
            ident = author.apd(f"defensive_awakening_{element}_l{level}", "change status", names, flags,
                               tuple(float(v) for v in values), duration=650)
            awakening[key, level] = ident, dict(value=value, secondary=secondary, health=health, final=final)
    awaken_markers = [ident for ident, _ in awakening.values()]
    for key in dict.fromkeys(key for key, _ in awakening):
        def awaken(level, key=key):
            ident, values = awakening[key, level]
            return priority_marker(ident, awaken_markers), values
        set_family(key, None, awaken)

    def combo(level):
        value = amount(4, 13, level, .5)
        body = scale_block(old_body("combo_speed", level), "combo", "", 20)
        body = re.sub(r"(\[unique stat by condition\]\s+\d+\s+(?:attack|move) speed\s+)[%+]\s+\d+",
                      lambda m: m[1] + f"+\n\t{int(value * 10)}", body)
        return body, {"value": value}
    set_family("combo_speed", None, combo)

    for status in ("freeze", "stun", "sleep"):
        key = f"seal_status_{status}"
        def control(level, key=key):
            duration = amount(1, 5, level, .5)
            cooldown = amount(30, 10, level, .5)
            body = old_body(key, level)
            for field, value in (("cooltime", int(cooldown * 1000)), ("probability", 5),
                                 ("duration", int(duration * 1000)), ("equipment duration", int(duration * 1000))):
                body = scale_block(body, field, "", value)
            return body, dict(duration=duration, cooldown=cooldown)
        set_family(key, None, control)
    for status in ("blind", "hold", "confuse", "stone", "slow", "curse"):
        key = f"seal_status_{status}"
        for row in specs[key]["levels"]:
            seconds = Decimal(re.search(r"持续([\d.]+)秒", row["description"])[1])
            for field in ("duration", "equipment duration"):
                row["body"] = scale_block(row["body"], field, "", int(seconds * 1000))
        selected.add(key)

    for key, spec in specs.items():
        if key.startswith("gbf_kamui"):
            for row in spec["levels"]:
                value = re.search(r"最大生命值 \+([\d.]+)%", row["description"])[1]
                row["body"] = scale_block(row["body"], "HP MAX rate", "", value)
            selected.add(key)
    for row in specs["seal_attributes"]["levels"]:
        value = re.search(r"\+([\d.]+)", row["description"])[1]
        for field in ("physical attack", "magical attack", "physical defense", "magical defense"):
            row["body"] = scale_block(row["body"], field, "", value)
    selected.add("seal_attributes")

    set_family("regeneration", "再生", scaled(.5, 2, lambda v: at_interval(
        1000, threshold("hp", ">", 0) + threshold("hp", "<", 100), restore("hp", v)), .1))
    set_family("evasion", "预知", scaled(5, 10, lambda v: tag("stuck", v), .5))
    set_family("resist_none", "野蛮之抵抗", scaled(10, 40, lambda v: tag("all elemental resistance", v)))
    set_family("pierce_none", "野蛮之贯穿", scaled(.5, 5, lambda v: passive(
        tag("defense ignore rate", "%", v)), .5))
    for element, (prefix, label) in ELEMENTS.items():
        set_family("resist_" + element, prefix + "之抵抗",
                   lambda l, e=element, label=label: (
                       tag(e + " resistance", amount(20, 80, l)),
                       dict(element=label, value=amount(20, 80, l))), template="resist_element")
        pierce = "pierce_" + element
        set_family(pierce, prefix + "之贯穿",
                   lambda l, label=label: ("", dict(element=label, value=amount(5, 25, l))),
                   template="pierce_element")
        specs[pierce]["defensive_rule"] = dict(kind="pierce_" + element, bounds=(5, 25))
        greater = "break_" + element
        set_family(greater, prefix + "之贯破", lambda l, e=element, label=label: (
            tag(e + " attack", amount(10, 35, l)),
            dict(element=label, value=amount(10, 35, l), secondary=amount(10, 35, l))),
                   template="break_element")
        specs[greater]["defensive_rule"] = dict(kind="pierce_" + element, bounds=(10, 35))
        def critical_element(level, e=element, label=label):
            value = amount(5, 15, level)
            extra = tag("add absolute damage buff", 0, e, "%", value)
            extra += tag("appendage control", "add condition add absolute damage", "string",
                         3, chr(96) + "-1" + chr(96), "attack condition", "critical")
            return passive(extra), dict(value=value, element=label)
        set_family("critical_" + element, prefix + "之战技", critical_element, template="critical_element")

    def break_none(level):
        value, attack = amount(1, 10, level, .5), amount(5, 15, level)
        return passive(tag("defense ignore rate", "%", value) + bonus(attack)), {
            "value": value, "secondary": attack,
        }
    set_family("gbf_pierce", "野蛮之贯破", break_none, template="break_none")

    def merge_critical(level):
        value = amount(12, 41, level)
        return passive(tag("stat by condition", "add increase critical damage", "%", value)), {"value": value}
    for key in ("critical_conflict", "critical_additive"):
        set_family(key, "技巧", merge_critical, template="critical_merged")
    specs["critical_additive"]["draw_enabled"] = False
    specs["gbf_technique"]["name"] = "会心"
    specs["seal_attribute_percent"]["name"] = "全知"
    for key, spec in specs.items():
        for suffix in ("attack", "tyrant", "dance", "rush", "setsuna", "curse", "rage", "shura",
                       "mana", "mana_sword", "kamui", "awakening"):
            if key == f"gbf_{suffix}":
                spec["name"] = "野蛮之" + spec["name"].removeprefix("无之").removeprefix("野蛮之")
                break
    for key in ("yellow_conflict", "yellow_additive", "white", "gbf_resource_blade_none", "gbf_resource_pact_none",
                "gbf_fixed_skill_none", "gbf_fixed_basic_none", "gbf_fixed_all_none",
                "gbf_fixed_skill_pure_none", "low_hp", "high_hp", "gbf_critical_domain"):
        spec = specs[key]
        spec["name"] = "野蛮之" + spec["name"].removeprefix("无之").removeprefix("野蛮之")
    for key, spec in specs.items():
        for row in spec.get("levels", []):
            for field in ("description", "description_source"):
                if field in row and "地下城中" in row[field]:
                    selected.add(key)
                    row[field] = re.sub(r"(?:在)?地下城中[，,]\s*", "", row[field])
    for row in rows:
        for field in ("description", "description_source"):
            if field in row and "地下城中" in row[field]:
                selected.add(row["family"])
                row[field] = re.sub(r"(?:在)?地下城中[，,]\s*", "", row[field])

    for key in selected:
        spec = specs[key]
        for anchor in original.get(key, ()):
            anchor["name"] = spec["name"]
            if "levels" in spec:
                anchor.update(spec["levels"][spec["ids"].index(anchor["id"])])
                anchor.pop("description_source", None)
    return set_family


DEFENSE_FAMILIES = frozenset("""
    native_50005 native_50035 native_50107 native_50124 native_50130 native_50216
    native_50254 native_50286 native_50325 gbf_guard gbf_defense gbf_stamina_defense
    gbf_enmity_defense seal_armor_hit seal_armor_always gbf_resource_spirit_heal
    native_50043 native_50044 native_50045 native_50046 native_50135 native_50136
    native_50137 native_50138 native_50311 seal_attributes seal_attribute_percent
    balance_light universal_damage evasion coin_limit auto_revive regeneration attack_guard flat_guard
""".split())
SUPPORT_FAMILIES = frozenset("""
    native_50006 native_50181 gbf_resource_ocean gbf_resource_meditate gbf_resource_tide
    gbf_resource_blood_wine gbf_resource_reserve native_50030 native_50217 gbf_resource_boiling
    combo_speed native_50246 gbf_secret gbf_resource_flow skill_reset plunder
""".split())
UNIQUE_FAMILIES = frozenset("""
    native_50325 seal_armor_hit seal_armor_always native_50246 coin_limit auto_revive
    gbf_god_basic gbf_god_skill gbf_god_ougi gbf_creation
""".split())


def categorize(design):
    design["category_weights"] = dict(general=2800, defense=4200, utility=1000, skill=2000)
    design["defensive_affix_policy"] = True
    for key, spec in design["growth"]["families"].items():
        if spec["category"] == "skill":
            continue
        if key in DEFENSE_FAMILIES or key.startswith(("gbf_kamui", "gbf_awakening", "resist_")):
            spec["category"] = "defense"
        elif key in SUPPORT_FAMILIES or key.startswith(("seal_status_", "quick_cooldown_", "skill_levels_")):
            spec["category"] = "utility"
        else:
            spec["category"] = "general"
        if key in UNIQUE_FAMILIES or key.startswith("gbf_awakening"):
            spec["unique"] = True
            spec["weight"] = 25
    for row in design["definitions"]:
        spec = design["growth"]["families"][row["family"]]
        row.update(category=spec["category"], name=spec["name"])
        if spec.get("unique"):
            row["weight"] = spec["weight"]


def client_rules(design):
    rows = []
    for spec in design["growth"]["families"].values():
        rule = spec.get("defensive_rule")
        if not rule:
            continue
        for level, ident in enumerate(spec["ids"], 1):
            value = amount(*rule["bounds"], level, .5 if rule.get("half") else 1)
            rows.append((ident, rule["kind"], value))
    kinds = ("empty_guard", "armor_guard", "balanced_guard", "balanced_damage",
             "universal", "attack_guard", "flat_guard", "spirit_strength", "spirit_intelligence",
             "pierce_fire", "pierce_water", "pierce_dark", "pierce_light", "coin_limit")
    lines = ["#pragma once", "#include <array>", "namespace defensive_affixes {",
             f"enum class Kind {{ {', '.join(kinds)} }};",
             "struct Rule { unsigned short id; Kind kind; float value; };",
             f"inline constexpr std::array<Rule,{len(rows)}> Rules={{{{"]
    lines += [f"{{{ident},Kind::{kind},{float(value)}f}}," for ident, kind, value in sorted(rows)]
    lines += ["}};", "}"]
    return "\n".join(lines) + "\n"


def draw_groups(design, source, old_first_ids):
    specs = design["growth"]["families"]
    by_id = {spec["ids"][0]: key for key, spec in specs.items()}
    active = {spec["ids"][0] for spec in specs.values() if spec.get("draw_enabled", True)}
    pattern = r"(\[random option type group\]\s+10(?:0[1-9]|1[012])\s+)(.*?)(\[/random option type group\])"

    def rewrite(match):
        cells = list(map(int, match[2].split()))
        existing = {ident: weight for ident, weight in zip(cells[::2], cells[1::2]) if ident in active}
        for ident in sorted(active - old_first_ids):
            existing[ident] = specs[by_id[ident]]["weight"]
        for ident in existing:
            spec = specs[by_id[ident]]
            if spec.get("unique"):
                existing[ident] = spec["weight"]
        return match[1] + "\t".join(f"{ident}\t{weight}" for ident, weight in existing.items()) + "\n" + match[3]

    return re.sub(pattern, rewrite, source, flags=re.S)


def apply(work):
    work.mkdir(parents=True, exist_ok=True)
    design_before = DESIGN.read_bytes()
    design = json.loads(design_before)
    copy = json.loads(COPY.read_bytes())
    old_specs = design["growth"]["families"]
    old_ids = {s["ids"][0] for s in old_specs.values()}
    before_apds = {k: dict(v) for k, v in design["appendages"].items()}
    author = Author(design)
    selected = set()
    relocate_25_levels(author, selected)
    native_content(author, copy, selected)
    categorize(design)
    design["growth_family_count"] = len(old_specs)
    changes = {f"etc/newrandomoption/local/option_{ident}.etc": text
               for ident, key, level, body, desc, text in render(design, selected)}
    changes["etc/newrandomoption/localcustomoptions.cos"] = policy_source(design)
    changes[GROUPS] = draw_groups(design, read(SCRIPT / GROUPS), old_ids)
    registered = {i for i, _ in registry(SCRIPT / REGISTRY, "etc")}
    additions = sorted(int(path.rsplit("_", 1)[-1][:-4]) for path in changes
                       if path.endswith(".etc") and "/local/option_" in path)
    changes[REGISTRY] = read(SCRIPT / REGISTRY).rstrip() + "\n" + "".join(
        f"\t{i}\n\tlocal/option_{i}.etc\n" for i in additions if i not in registered)
    registry_text = read(SCRIPT / APPENDAGES)
    app_ids = {i for i, _ in registry(SCRIPT / APPENDAGES, "apd")}
    new_appendages = []
    for key, entry in design["appendages"].items():
        if entry == before_apds.get(key):
            continue
        changes[entry["path"]] = entry["source"]
        if entry["id"] not in app_ids:
            new_appendages.append((entry["id"], entry["path"]))
    changes[APPENDAGES] = registry_text.rstrip() + "\n" + "".join(
        f"\t{i}\n\t{path}\n" for i, path in sorted(new_appendages))
    writes = {SCRIPT / path: content.encode("utf-8-sig") for path, content in changes.items()}
    writes[DESIGN] = (json.dumps(design, ensure_ascii=False, indent=2) + "\n").encode("utf8")
    writes[TOOLTIP / "custom_option_data.h"] = header_source(design).encode("utf8")
    writes[TOOLTIP / "defensive_affix_data.h"] = client_rules(design).encode("utf8")
    writes[TOOLTIP / "gbf_rule_data.h"] = native_rule_header(design).encode("utf8")
    pending = []
    for path, new in writes.items():
        old = path.read_bytes() if path.is_file() else None
        if old != new:
            pending.append((path, old, new))
    with zipfile.ZipFile(work / "before-content.zip", "x", zipfile.ZIP_DEFLATED) as archive:
        for path, old, _ in pending:
            if old is not None:
                archive.writestr(path.relative_to(ROOT).as_posix(), old)
    if DESIGN.read_bytes() != design_before:
        raise RuntimeError("design.json changed during generation")
    for path, old, _ in pending:
        if (path.read_bytes() if path.is_file() else None) != old:
            raise RuntimeError(f"source changed during generation: {path}")
    for path, _, new in pending:
        path.write_bytes(new)
    paths = [p.relative_to(SCRIPT).as_posix() for p, _, _ in pending if p.is_relative_to(SCRIPT)]
    (work / "paths.txt").write_text("".join(p + "\n" for p in paths), encoding="utf8")
    from option_text import generate
    generate()
    print(json.dumps(dict(families=len(selected), entries=len(paths), appendages=len(new_appendages))))


def apply_flat_guard_copy(work):
    """Update the authored flat-guard prose without regenerating any effects."""
    from presentation import quoted
    work.mkdir(parents=True, exist_ok=True)
    before = DESIGN.read_bytes()
    design = json.loads(before)
    spec = design["growth"]["families"]["flat_guard"]
    template = json.loads(COPY.read_bytes())["flat_guard"]
    pending = []
    for ident, level in zip(spec["ids"], spec["levels"]):
        match = re.match(r"^(?:所受|所有|受到的)伤害减少(\d+)", level["description"])
        if not match:
            raise ValueError(f"flat-guard description differs: {ident}")
        description = template.format(value=match[1])
        level["description"] = description
        if "description_source" in level:
            level["description_source"] = description
        target = SCRIPT / f"etc/newrandomoption/local/option_{ident}.etc"
        raw = target.read_bytes()
        encoding = "utf-8-sig" if raw.startswith(b"\xef\xbb\xbf") else "utf-8"
        result, count = re.subn(r"(\[(?:basic|detail) explain\]\s*)`(?:\\.|[^`\\])*`",
                               lambda m: m[1] + quoted(description), raw.decode(encoding))
        if count != 2:
            raise ValueError(f"missing basic/detail text: {ident}")
        after = result.encode(encoding)
        if after != raw:
            pending.append((target, raw, after))
    for row in design["definitions"]:
        if row["family"] == "flat_guard":
            row["description"] = spec["levels"][spec["ids"].index(row["id"])]["description"]
            row.pop("description_source", None)
    with zipfile.ZipFile(work / "before-text.zip", "x", zipfile.ZIP_DEFLATED) as archive:
        archive.writestr("design.json", before)
        for target, raw, _ in pending:
            archive.writestr(target.relative_to(SCRIPT).as_posix(), raw)
    if DESIGN.read_bytes() != before or any(path.read_bytes() != raw for path, raw, _ in pending):
        raise RuntimeError("source changed during text preparation")
    for path, _, after in pending:
        path.write_bytes(after)
    DESIGN.write_text(json.dumps(design, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    (work / "paths.txt").write_text("".join(path.relative_to(SCRIPT).as_posix() + "\n"
                                            for path, _, _ in pending), encoding="utf-8")
    from option_text import generate
    generate(work)
    print(json.dumps(dict(families=1, modified_scripts=len(pending), effects_changed=False)))


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--work", type=Path, required=True)
    parser.add_argument("--flat-guard-copy-only", action="store_true")
    args = parser.parse_args()
    (apply_flat_guard_copy if args.flat_guard_copy_only else apply)(args.work)
