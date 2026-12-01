"""Author the current companion equipment and Oran stock."""

from pathlib import Path
import re

from compile_design import SCRIPT, field, load, read
from apply import equip_content, fix_registrations, gear_proc_script, quoted, script_file, tag
from pet_effects import PET_LOADOUT, companion_attack_rates, gear_effect

HERE = Path(__file__).resolve().parent
DESIGN = load(HERE / "renovation.json")
COPY = DESIGN["copy"]
ELEMENTS = ("fire", "water", "dark", "light", "neutral")
ELEMENT_NAMES = dict(zip(ELEMENTS, ("火属性", "冰属性", "暗属性", "光属性", "无属性")))
STATUS_TYPES = {"bleeding": 11}
EFFECT_FIELDS = ("attack", "physical", "magical", "auto", "skill", "reduction", "normal", "over")
AURA = re.compile(r"(?ms)^\[item aura\][ \t]*\n.*?^\[/item aura\][ \t]*\n")
CONDITION = re.compile(r"(?ms)^\[if\][ \t]*\n(?:(?!^\[if\]).)*?^\[/then\][ \t]*\n")
PARTY = re.compile(r"(?mi)^\[target\][ \t]*\n[ \t]*`?party`?[ \t]*$")
GROUP_WORDS = re.compile(r"队友|队员|友方|队伍|组队|全队|光环|周围[0-9]+px范围内的所有人")
EXPLAIN = re.compile(r"(?im)^(\[(?:basic explain|detail explain)\][ \t]*\n)[ \t]*`([^`\n]*)`[ \t]*\n")


def descriptions(spec):
    lines = [COPY[key].format(value=spec[key]) for key in EFFECT_FIELDS if spec.get(key) and key not in ("normal", "over")]
    if spec.get("normal") and spec.get("normal") == spec.get("over"):
        lines.append(COPY["both"].format(value=spec["normal"]))
    else:
        lines.extend(COPY[key].format(value=spec[key]) for key in ("normal", "over") if spec.get(key))
    if spec.get("extra"):
        lines.append(COPY["extra"].format(value=spec["extra"], element=ELEMENT_NAMES[spec["element"]]))
    return lines


def encode_copy(lines):
    return r"\n".join(lines).replace("%", "%%")


def proc_copy(spec):
    marker, chance, condition, cooldown, advance = spec
    key = "ordinary" if marker == PET_LOADOUT["blue"]["marker"] else "advance_chance" if chance < 100 else "advance"
    trigger = "破招攻击" if condition else "攻击敌人"
    line = COPY[key].format(chance=chance, trigger=trigger, seconds=advance)
    return line + (COPY["cooldown"].format(value=cooldown) if cooldown >= 5 else "")


def artifact_spec(gear):
    rank = gear["rarity"]
    name = gear["name"]
    label = name.lower()
    stats = gear_effect(gear)
    physical, magical = companion_attack_rates(stats)
    spec = {"physical": physical, "magical": magical}
    proc = None
    if gear["color"] == "red":
        elements = {
            "fire": r"火|炎|焰|灼|熔|烈|赤|红龙",
            "water": r"冰|雪|霜|冷|寒|水|海|蓝龙",
            "dark": r"暗|黑|幽|冥|魔眼|鬼|影|诅咒",
            "light": r"光|圣|闪|雷|电|金龙|太阳",
        }
        element = next((kind for kind, pattern in elements.items() if re.search(pattern, label)), None)
        if element:
            spec.update(extra=45 + rank * 15, element=element)
        elif re.search(r"牙|爪|喙|角|针|刺|刃|牙齿", label):
            spec.update(auto=45 + rank * 20)
        elif re.search(r"眼|珠|宝石|结晶|球|秘|魔", label):
            spec.update(skill=45 + rank * 20)
        else:
            spec.update(extra=35 + rank * 12, element="neutral")
        if fixed := PET_LOADOUT["red"].get(str(gear["id"])):
            spec.update(extra=fixed["extra"], element=fixed["element"])
    elif gear["color"] == "blue":
        if re.search(r"羽|翼|翅|铃|哨|风", label):
            proc = (PET_LOADOUT["blue"]["marker"], 20 + rank * 8, "", 5, 0)
        elif re.search(r"镜|面具|眼|刃|徽|护符", label):
            proc = (PET_LOADOUT["blue"]["marker"], 40 + rank * 10, "counter", 5, 0)
        else:
            spec["normal"] = 8 + rank * 5
        if gear["id"] == PET_LOADOUT["blue"]["id"]:
            p = PET_LOADOUT["blue"]
            proc = (p["marker"], p["chance"], "", p["cooldown"], 0)
    else:
        if re.search(r"沙漏|计时|时钟|秒表|钟表|怀表|齿轮", label):
            proc = (PET_LOADOUT["green"]["marker"], 100, "counter", 5, 2 + rank)
        elif re.search(r"羽|翼|冠|风|草|叶|花|铃", label):
            spec["over"] = 12 + rank * 5
        else:
            spec["reduction"] = 10 + rank * 6
        if gear["id"] == PET_LOADOUT["green"]["id"]:
            p = PET_LOADOUT["green"]
            proc = (p["marker"], p["chance"], "counter", p["cooldown"], p["advance"])
    return stats, spec, proc


def render_artifacts(put, items):
    rows = {}
    named = {}
    for gear in items:
        original = read(SCRIPT / gear["path"])
        stats, spec, proc = artifact_spec(gear)
        alias = (gear["color"], gear["name"], gear["rarity"])
        # Material and promotion variants with the same displayed item share the same effect.
        if gear["id"] not in (64007, 100970221, 63513, 63521):
            stats, spec, proc = named.setdefault(alias, (stats, spec, proc))
        text = equip_content(original, gear, None, stats)
        lines = descriptions(spec)
        if proc:
            marker, chance, condition, cooldown, advance = proc
            script, _ = gear_proc_script((marker, chance, condition, cooldown, ""), tag)
            text += script
            lines.append(proc_copy(proc))
            if advance:
                spec = dict(spec, advance=advance)
        if not lines:
            raise ValueError(f"No new companion effect in {gear['path']}")
        text += tag("basic explain", quoted(encode_copy(lines)))
        put(gear["path"], text.encode("utf-8"))
        rows[gear["id"]] = spec
    return rows


def legacy_copy(text, replace_team):
    # Keep self effects in a compound native sentence.
    result = []
    for line in text.split(r"\n"):
        if "出战的怪兽宠物" in line or line.startswith(("宠物攻击力增加", "宠物技能的普通蓄力时间及终结技能的额外蓄力时间")):
            continue
        if replace_team and GROUP_WORDS.search(line):
            fragments = re.split(r"；\s*", line)
            line = "；".join(part for part in fragments if not GROUP_WORDS.search(part))
        if line.strip():
            result.append(line)
    return result


def role_script(original, spec):
    replace_team = spec.get("team", False)
    if replace_team:
        original = AURA.sub("", original)
        original = re.sub(
            r"非辅助职业穿戴时， 使500px范围内队员消耗3～4SP的非觉醒技能等级 \+3； 自身最终伤害",
            "非辅助职业穿戴时， 自身最终伤害", original,
        )
        original = CONDITION.sub(lambda match: "" if PARTY.search(match[0]) else match[0], original)
    new_copy = encode_copy(descriptions(spec))
    seen = set()

    def explain(match):
        header, old = match.groups()
        key = header.split("]", 1)[0][1:]
        seen.add(key)
        lines = legacy_copy(old, replace_team)
        if key in ("basic explain", "detail explain"):
            lines.append(new_copy)
        return header + "\t" + quoted(r"\n".join(lines)) + "\n" if lines else ""

    text = EXPLAIN.sub(explain, original)
    if "basic explain" not in seen:
        text = text.replace("[grade]", tag("basic explain", quoted(new_copy)) + "[grade]", 1)
    return text


def render_roles(put, registry, new_entries):
    rows = {}
    piece_ids = set()
    for spec in DESIGN["tactics"]["pieces"]:
        piece_ids.update(spec["ids"])
        rows.update((item, dict(spec, team=True)) for item in spec["ids"])
    for spec in DESIGN["roles"]:
        for item in spec["ids"]:
            if item in rows:
                raise ValueError(f"Duplicate companion equipment {item}")
            rows[item] = spec
    ring = PET_LOADOUT["ring"]
    rows[ring["id"]] = dict(attack=ring["attack"], normal=ring["charge"], over=ring["charge"])
    for item, spec in rows.items():
        path = registry[item]
        old = read(SCRIPT / path)
        if str(field(old, "set item master")) in ("16202", "11469"):
            raise ValueError(f"Protected set member {item}")
        put(path, role_script(old, spec).encode("utf-8"))

    for key, folder, sound in (("stone", "magicstone", "STONE_TOUCH"), ("support", "support", "ASSIST_TOUCH")):
        spec = PET_LOADOUT[key]
        icon = read(SCRIPT / spec["icon_source"])
        images = [re.search(rf"(?im)^\[{label}\]\s*\n[^\[]+?(?=\n\[)", icon)[0]
                  for label in ("icon", "field image")]
        path = f"equipment/character/common/{folder}/{spec['id']}.equ"
        text = (tag("name", quoted(spec["name"])) + tag("basic explain", quoted(encode_copy(descriptions(spec))))
                + tag("grade", 100) + tag("rarity", 4) + tag("usable job", "[all]") + tag("/usable job")
                + tag("attach type", "[trade]") + tag("minimum level", 1) + tag("maximum level", 100)
                + tag("level linear ability", "1\t100") + tag("grade", "1\t100")
                + tag("physical attack", "2\t20") + tag("magical attack", "2\t20")
                + tag("/level linear ability") + tag("price", spec["price"]) + tag("value", spec["price"] // 4)
                + "\n".join(images) + "\n" + tag("equipment type", f"[{spec['kind']}]", 21)
                + tag("move wav", sound) + tag("weight", 300) + tag("item group name", spec["kind"])
                + tag("cool time", 10000))
        put(path, script_file(text))
        new_entries[spec["id"]] = path
        rows[spec["id"]] = spec
    tactics = DESIGN["tactics"]
    set_path = f"equipment/character/partset2/set_item_{tactics['set']}.equ"
    set_copy = quoted(encode_copy(descriptions(tactics)))
    put(set_path, script_file(tag("piece set ability", 5)
                              + tag("parameter basic explain", set_copy)
                              + tag("parameter detail explain", set_copy)
                              + tag("/piece set ability")))
    return rows, piece_ids


def render_native(rows, piece_ids):
    def render_row(item, spec):
        values = [item, *(spec.get(key, 0) for key in EFFECT_FIELDS), spec.get("extra", 0),
                  ELEMENTS.index(spec.get("element", "neutral")), spec.get("advance", 0) * 1000]
        return "    {" + ", ".join(map(str, values)) + (", true" if item in piece_ids else ", false") + "},\n"

    tactics = DESIGN["tactics"]
    return (
        "// Generated by Server/server/content/monster-companions/production.py.\n"
        "#pragma once\n\nnamespace monster_companion_native {\n"
        f"inline constexpr int TacticsAttack = {tactics['attack']}, TacticsReduction = {tactics['reduction']};\n"
        f"inline constexpr int ChargeAdvanceMs = {PET_LOADOUT['green']['advance'] * 1000};\n"
        "struct GearEffect { unsigned id; int attack, physical, magical, automatic, skill, reduction, normal, over, extra, element, advance; bool tactics; };\n"
        "inline constexpr GearEffect GearEffects[] = {\n"
        + "".join(render_row(item, spec) for item, spec in sorted(rows.items()))
        + "};\n}\n"
    )


def render_sets():
    lines = ["// Generated by Server/server/content/monster-companions/production.py.",
             "#pragma once", "#include <array>", "#include <iterator>", "", "namespace monster_companion_native {",
             "struct GearSetMember { unsigned id; int attack, reduction; };",
             "struct GearSetTier { int pieces, attack, automatic, reduction, normal, over, extra, element, targetStatus;",
             "                     int attackPerStack, counter, timer; };",
             "struct GearSet { const GearSetMember* members; const GearSetMember* end; const GearSetTier* tiers; const GearSetTier* tierEnd; };"]
    for index, spec in enumerate(DESIGN["sets"]):
        effects = {identity: (part.get("attack", 0), part.get("reduction", 0))
                   for part in spec.get("pieces", ()) for identity in part["ids"]}
        lines.append(f"inline constexpr GearSetMember Set{index}Members[] = {{")
        for identity in sorted(spec["ids"]):
            attack, reduction = effects.get(identity, (0, 0))
            lines.append(f"    {{{identity}, {attack}, {reduction}}},")
        lines.append("};")
        lines.append(f"inline constexpr GearSetTier Set{index}Tiers[] = {{")
        for tier in spec["tiers"]:
            values = [tier["pieces"], *(tier.get(key, 0) for key in ("attack", "auto", "reduction", "normal", "over", "extra")),
                      ELEMENTS.index(tier.get("element", "neutral")),
                      STATUS_TYPES[tier["target_status"]] if "target_status" in tier else -1,
                      *(tier.get(key, 0) for key in ("attack_per_stack", "counter", "timer"))]
            lines.append("    {" + ", ".join(map(str, values)) + "},")
        lines.append("};")
    lines.append("inline constexpr GearSet GearSets[] = {")
    for index in range(len(DESIGN["sets"])):
        lines.append(f"    {{Set{index}Members, std::end(Set{index}Members), Set{index}Tiers, std::end(Set{index}Tiers)}},")
    requests = [tier["request"] for spec in DESIGN["sets"] for tier in spec["tiers"] if "request" in tier]
    lines += ["};", "struct GearWornEffect { unsigned id, marker; int attack, automatic, reduction, normal, over; };",
              "inline constexpr GearWornEffect GearWornEffects[]{"]
    for spec in DESIGN["worn_effects"]:
        for identity in spec["ids"]:
            values = [identity, *(spec.get(key, 0) for key in ("marker", "attack", "auto", "reduction", "normal", "over"))]
            lines.append("    {" + ", ".join(map(str, values)) + "},")
    lines += ["};", "struct GearSetRequest { int id, cooldown, advance; };",
              f"inline constexpr std::array<GearSetRequest, {len(requests)}> GearSetRequests{{{{"]
    for proc in requests:
        values = [proc["id"], proc["cooldown"], proc.get("advance", 0)]
        lines.append("    {" + ", ".join(map(str, values)) + "},")
    return "\n".join([*lines, "}};", "}", ""])


def render_shop(put, egg):
    capsule = DESIGN["capsule"]
    ident = capsule["id"]
    path = f"stackable/local_monster_companions/{ident}.stk"
    raw = (tag("name", quoted(COPY["capsule_name"])) + tag("explain", quoted(COPY["capsule"]))
           + tag("grade", 1) + tag("rarity", 2) + tag("usable job", "[all]") + tag("/usable job")
           + tag("attach type", "[account]") + tag("minimum level", 1) + tag("cool time", 1000)
           + tag("icon", "Item/stackable/consumption.img", 2631)
           + tag("field image", "Item/field_consumption.img", 65) + tag("stackable type", "[waste]", 0)
           + tag("move wav", "POTION_TOUCH") + tag("stack limit", 1000) + tag("price", capsule["price"]))
    put(path, script_file(raw))
    put("list/stackable.lst", fix_registrations("list/stackable.lst", {}, {ident: path}))
    shop = "itemshop/creatureshop.shp"
    offers = "".join(tag("item", slot) + tag("index", item) + tag("/item") for slot, item in enumerate((egg, ident)))
    text, count = re.subn(r"(?ms)(^\[sell item list\]\n).*?(^\[/sell item list\])",
                          lambda match: match[1] + offers + match[2], read(SCRIPT / shop))
    if count != 1:
        raise ValueError("Expected one Oran shop tab")
    put(shop, text.encode("utf-8"))
