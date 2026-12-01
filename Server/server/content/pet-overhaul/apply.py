"""Stage and apply the approved creature, item and attack data."""

import argparse
from collections import Counter
from hashlib import sha256
import json
from pathlib import Path, PurePosixPath
import posixpath
import re
import sys
from tempfile import NamedTemporaryFile
from zipfile import ZipFile, ZIP_DEFLATED

from battle_design import FAMILIES, PATTERNS, design_by_species
from pet_effects import (
    ACTIVE_AILMENTS, ACTIVE_TRAITS, GEAR_PROCS, INNATE_TRAITS, SUPPORT,
    ailment_script, gear_proc_script, innate_script, status_script,
)

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / "script"
OBJECT_ROOT = "passiveobject/creature/local_pet_overhaul"
ANCHOR_IMAGE = "Monster/KContents2/Siroco_raid/Phase2/Boss/reste/RiseLoopParticle.img"
RARITIES = {0: "普通", 1: "高级", 2: "稀有", 3: "神器", 6: "传说", 4: "史诗"}
TAG = re.compile(r"(?m)^\[([^\]\r\n]+)\][ \t]*\r?\n")
REG_ROW = re.compile(r"(?m)^(\t(\d+)[ \t]*\r?\n\t)([^\r\n]+)")
LEGACY_PICKUP_DESCRIPTIONS = (
    "装备宠物后，自动拾取附近的物品（装备除外）。",
    "装备宠物后，自动拾取附近的物品。",
    "装备后自动拾取附近的物品。",
)

EQU_METADATA = frozenset("""
name|attach type|rarity|usable job|/usable job|minimum level|icon|equipment type|
sub type|creature species|cool time|field image|move wav|set item master|
flavor text|cash|dictionary text|output index|inventory limit|icon marks|
/icon marks|expiration date|item category|/item category|only pass character|
usable period|price|variable need material|material count|materials|
/variable need material|need material|/need material|impossible contents|
/impossible contents|purchase limit|icon animation|check already own|
weight|grade|creature minimum level|trade limit|limit count|equipment trade limit|
account bind|repair price|endurance|durability|trade type|seal count|
usable sex|equip limit|equipment price|inventory type|not drop|stack limit|
equipment name color|slot group|bind character|not stackable|disassemble|
exchange|item lock|refundable|only use|moving speed|no inventory icon|
shop sell price|acquire route|expiration date type|delete date|/materials|no random|creation rate|
usable creature equip list|/usable creature equip list|value
""".replace("\n", "").split("|"))
EQU_EFFECTS = frozenset("""
fame table|magical attack|physical attack|physical defense|magical defense|physical critical hit|
magical critical hit|mp max rate|skill levelup group|cast speed|attack speed|move speed|then|
target|/then|if|/if|equipment duration|time|all elemental attack|pvp|/pvp|separate attack|
basic explain|all skill item|item growtype|skill apply condition|skill group|
lower bound level|upper bound level|extra condition|/extra condition|/skill apply condition|
skill phase|/all skill item|all skill item container|/all skill item container|equipment physical attack|
equipment magical attack|equipment buff rate|unique increase critical damage|stat by condition|
stat change|/stat change|explain|combat info|/combat info|appendage|combat specific info|
/combat specific info|not my appendage|temporary type buff|skill index attack data rate|
/skill index attack data rate|show buff detail info|skill levelup|/skill levelup|room list move speed rate|
buff character single creature table|/buff character single creature table|platinum option|
unique increase damage|detail explain|hp max|mp max|add absolute damage buff|probability|
mp regen speed|duration|active status|then probability|hp regen speed|only visible skill text to my job|
stuck|dark attack|party count|cooltime|water attack|light attack|stuck resistance|fire attack|
part set index|attack success|add attack speed|add cast speed|jump power|hit recovery|
multiple then|/multiple then|anti evil|passive object|/passive object|all elemental resistance|
fire resistance|water resistance|light resistance|dark resistance|all elemental resistance rate|
hp max rate|inventory weight|weight limit|magical attack rate|physical attack rate|all stat|
add move speed|avoidance|hard straight|stun resistance|poison resistance|petrification resistance|
freezing resistance|slow resistance|burn resistance|bleeding resistance|curse resistance|
blind resistance|confuse resistance|sleep resistance|all activestatus resistance|
absolute damage|creature experience amount rate|creature physical attack|creature magical attack|
creature physical critical hit|creature magical critical hit|creature stuck|
creature skill charge time rate|creature skill over charge time rate|creature skill consume mp rate|
import ability script|additional damage|unique increase skill damage|skill attack rate|
physical attack bonus|magical attack bonus|life recover|hit rate|recover hp|recover mp|
weapon physical attack|weapon magical attack|physical damage reduce|magical damage reduce|
set item bonus|add equipment physical attack|add equipment magical attack|
equipment physical defense|equipment magical defense|add stuck resistance|elemental property|
/elemental property|module|/module|equiped creature|auto root|restore
""".replace("\n", "").split("|"))
CRE_SKILL = frozenset("""
skill list|/skill list|skill node|/skill node|skill type|over skill type|skill name|skill explain|
skill motion|/skill motion|over skill motion|/over skill motion|skill recovery time|over skill recovery time|
skill mp|over skill mp|skill info|over skill info|skill string|/skill string|skill level values|
/skill level values|over skill level values|/over skill level values|learn skill level|learn overskill level|
skill under effect|skill over effect|over skill under effect|over skill over effect|using random skill|
preload passive index|attack info|/attack info|piercing|/piercing
""".replace("\n", "").split("|"))
EFFECT_SECTIONS = frozenset("""
all skill item container|all skill item|pvp|combat info|combat specific info|passive object|
skill levelup|buff character single creature table|if|then|multiple then|skill index attack data rate
""".replace("\n", "").split("|"))
ELEMENTS = {"none": ("no element", "CLAW_DMG_01"), "fire": ("fire element", "FIRESPIRIT_HIT"),
            "water": ("water element", "CLAW_DMG_03"), "light": ("light element", "R_MON_BLUNT_HIT"),
            "dark": ("dark element", "CLAW_DMG_01")}


def read_bytes(path):
    return path.read_bytes() if path.exists() else None


def digest(data):
    return sha256(data).hexdigest() if data is not None else None


def text_file(raw):
    if raw is None:
        raise ValueError("Source entry missing")
    return raw.decode("utf-8-sig").replace("\r\n", "\n")


def sections(text):
    """Preserve literal multiline strings and typed tag/value boundaries."""
    tags = []
    position = 0
    quoted = False
    for match in TAG.finditer(text):
        quoted ^= bool(text.count("`", position, match.start()) % 2)
        if not quoted:
            tags.append(match)
        position = match.end()
    head = text[:tags[0].start()] if tags else text
    return head, [(m[1].lower(), text[m.start():tags[i + 1].start() if i + 1 < len(tags) else len(text)])
                  for i, m in enumerate(tags)]


def tag(key, *values):
    return f"[{key}]\n" + "".join(f"\t{v}\n" for v in values)


def quoted(value):
    if "`" in value or "\n" in value:
        raise ValueError(f"Unsupported player text {value!r}")
    return "`" + value + "`"


def script_file(text):
    return ("#PVF_File\n" + text).encode("utf-8")


def numeric_entry(block):
    return int(block.splitlines()[1].strip())


def remove_default_pickup(raw):
    """Remove the former shared effect without rewriting other options."""
    newline = "\r\n" if b"\r\n" in raw else "\n"
    for previous in LEGACY_PICKUP_DESCRIPTIONS:
        standalone = tag("basic explain", quoted(previous)).replace("\n", newline)
        raw = raw.replace(standalone.encode("utf-8"), b"")
        raw = raw.replace(("\\n" + previous).encode("utf-8"), b"")
    effect = (
        "[if]\n" + tag("time", "500\t1\t0") + tag("cooltime", 500) + "[/if]\n"
        "[then]\n" + tag("target", "myself", -1) + tag("equipment duration", 1500)
        + tag("auto root", "1\t100\t70\t10\t0\t8\t0\t1\t2\t3\t4\t5\t6\t7") + "[/then]\n"
    )
    effect_bytes = effect.replace("\n", newline).encode("utf-8")
    return raw.replace(effect_bytes, b"")


def pickup_templates():
    registry = text_file((SCRIPT / "list/equipment.lst").read_bytes())
    kind = re.compile(r"(?im)^\[equipment type\][ \t]*\n\t`?\[creature\]`?[ \t]*$")
    worn = re.compile(r"(?im)^\[sub type\][ \t]*\n\t0[ \t]*$")
    for _, id, path in REG_ROW.findall(registry):
        path = re.sub("/+", "/", path.strip().strip("`").replace("\\", "/").lower())
        if not path.startswith("equipment/creature/"):
            continue
        raw = (SCRIPT / path).read_bytes()
        text = text_file(raw)
        if kind.search(text) and worn.search(text):
            yield int(id), path, raw


def equip_content(original, item, target, gear_stats=None):
    head, blocks = sections(original)
    effect_end = []
    output = [head]
    seen = set()
    for key, block in blocks:
        if key == "usable creature equip list" and gear_stats is not None:
            effect_end.append("/usable creature equip list")
            continue
        if effect_end:
            if key == effect_end[-1]:
                effect_end.pop()
            elif key in EFFECT_SECTIONS and any(k == "/" + key for k, _ in blocks):
                effect_end.append("/" + key)
            continue
        if key in EFFECT_SECTIONS and any(k == "/" + key for k, _ in blocks):
            effect_end.append("/" + key)
            continue
        if key not in EQU_METADATA and key not in EQU_EFFECTS:
            raise ValueError(f"Unclassified EQU field [{key}] in {item['path']}")
        if key in EQU_EFFECTS:
            # Gear retains item-level access metadata. Body fame would affect the player.
            if key == "fame table" and gear_stats is not None:
                output.append(block)
            continue
        if key == "rarity" and gear_stats is None:
            block = tag("rarity", target["rarity"])
        elif key == "creature species" and gear_stats is None:
            old = numeric_entry(block)
            if old not in (item["species"], target["id"]):
                raise ValueError(f"Creature species changed in {item['path']}: {old}")
            block = tag("creature species", target["id"])
        elif key == "set item master":
            block = tag("set item master", -1)
        seen.add(key)
        output.append(block)
    if effect_end:
        raise ValueError(f"Unclosed equip effect block in {item['path']}: {effect_end}")
    if gear_stats is not None:
        output.extend(tag(k, v if isinstance(v, int) else f"{v:.1f}") for k, v in gear_stats.items())
    else:
        if not {"equipment type", "creature species", "rarity", "sub type"} <= seen:
            raise ValueError(f"Incomplete pet template {item['path']}")
        if item["sub"] == 0:
            species = target["id"]
            if species in SUPPORT:
                explanation = "装备后可召唤该宠物协助主人。"
            elif "family" in target:
                explanation = "装备后可召唤该宠物参战。"
            else:
                explanation = "装备后可召唤该宠物跟随。"
            if species in INNATE_TRAITS:
                effect, description = innate_script(INNATE_TRAITS[species], tag, quoted)
                explanation += "\\n" + description
                output.append(effect)
            output.append(tag("basic explain", quoted(explanation)))
    return "".join(output)


def rel(source, destination):
    return posixpath.relpath(destination, posixpath.dirname(source))


def reset_creature(original):
    head, blocks = sections(original)
    output = [head]
    in_list = False
    for key, block in blocks:
        if key == "skill list":
            in_list = True
        if key == "/skill list":
            in_list = False
        if in_list or key in CRE_SKILL:
            continue
        if key == "additional animation":
            values = block.splitlines()[1:]
            if values and values[0].strip().strip("`").lower() in {"[skill]", "[over skill]"}:
                continue
        output.append(block)
    if in_list:
        raise ValueError("Unclosed creature skill list")
    return "".join(output)


def invisible_frame(index, duration, box=None):
    s = tag(f"FRAME{index:03d}") + tag("IMAGE EX", "-1\t0") + tag("IMAGE POS", "0\t0") + tag("DELAY", duration)
    if box:
        s += tag("ATTACK BOX", "\t".join(map(str, box)))
    return s


def animation_header(count):
    return tag("SHADOW", 0) + tag("FRAME MAX", count) + tag("IMAGE PATH", ANCHOR_IMAGE) + tag("/IMAGE PATH")


def action(ani):
    return tag("MOTION") + tag("BASE ANI", ani) + tag("/MOTION")


def object_definition(act, atk=None):
    result = tag("floating height", 0) + "[layer]\n\t[normal]\n"
    result += "[pass type]\n\t[pass all]\n" + tag("piercing power", 1000) + tag("piercing tolerance", 1000)
    result += tag("basic action", act)
    if atk:
        result += tag("attack info", atk)
    return result + "[object destroy condition]\n[destroy condition]\n[on end of animation]\n[/object destroy condition]\n"


def spawn(frame, obj_id, x, y, *, behavior=None):
    return (tag("TRIGGER") + tag("FRAME", f"{frame}\t{frame}")
            + tag("DO BEHAVIOR", "ME", frame if behavior is None else behavior) + tag("/TRIGGER")
            + tag("BEHAVIOR") + tag("CREATE PASSIVEOBJECT") + tag("INDEX", obj_id) + tag("LEVEL", 0)
            + tag("POS", f"{x}\t{y}\t0") + tag("/CREATE PASSIVEOBJECT") + tag("/BEHAVIOR"))


def attack_definition(element, weight, power, finishing, reaction, push, lift, *, hit_pause_ms=20):
    if not isinstance(hit_pause_ms, int) or hit_pause_ms < 0:
        raise ValueError("Hit pause must be a nonnegative integer in milliseconds")
    property_name, sound = ELEMENTS[element]
    # Split the power of a single cast over its authored beats.
    total = (245 if finishing else 88) * power / 100
    percent = max(1, round(total * weight / 100))
    flat = max(1, round((72 if finishing else 18) * power * weight / 10000))
    return (tag("damage", flat) + "[attack type]\n[" + ("physic" if element == "none" else "magic") + "]\n"
            + tag("weapon damage apply", 1) + tag("attack enemy", 1)
            + f"[elemental property]\n[{property_name}]\n[damage reaction]\n[{reaction}]\n"
            + tag("push aside", push) + tag("lift up", lift) + "[attack direction]\n[hit horizon]\n"
            + tag("hit wav", sound) + "[hit info]\n[blow]\n[no blood]\n"
            + f"\t{hit_pause_ms}\t1.0\n" + tag("attack term", 750)
            + tag("duration", 750) + tag("damage bonus new", percent))


def moves_for(pet, design):
    _, small, big = design[pet["id"]]
    extra = [design[id][2] for id in pet.get("merged_attacks", [])[1:]]
    if not extra:
        return small, big
    selected = [big, *extra]
    times = [0, 220, 470, 740, 1030, 1340, 1640]
    phases = []
    for i, attack in enumerate(selected):
        shape = PATTERNS[attack["pattern"]]
        j = max(range(len(shape)), key=lambda k: shape[k][5])
        _, x, y, w, depth, _, reaction, push, lift = shape[j]
        elements = attack["element"]
        element = elements[j] if isinstance(elements, (list, tuple)) else elements
        phases.append((times[i], x + attack["reach"], y, w, depth,
                       round((i + 1) * 200 / (len(selected) * (len(selected) + 1))),
                       reaction, push, lift, element))
    normalized = list(phases[-1])
    normalized[5] += 100 - sum(p[5] for p in phases)
    phases[-1] = tuple(normalized)
    combined = dict(big, name="连续技 · " + big["name"],
                    desc="依次施放" + "、".join("[" + a["name"] + "]" for a in selected) + "的招式，攻击各自范围内的敌人。",
                    phases=phases)
    return small, combined


def emit_attack(put, objects, base_id, move, finishing, folder):
    phases = move.get("phases")
    if not phases:
        element = move["element"]
        phases = [(*beat[:1], beat[1] + move["reach"], *beat[2:],
                   element[i] if isinstance(element, (tuple, list)) else element)
                  for i, beat in enumerate(PATTERNS[move["pattern"]])]
    if len(phases) >= 15 or sum(x[5] for x in phases) != 100:
        raise ValueError(f"Invalid damage distribution for {move['name']}")
    root_ani = animation_header(len(phases))
    root_act = action("release.ani")
    for i, (time, x, y, width, depth, weight, reaction, push, lift, element) in enumerate(phases):
        leaf = f"hit{i+1}"
        frame_duration = (phases[i+1][0] - time) if i + 1 < len(phases) else 120
        if frame_duration <= 0:
            raise ValueError(f"Invalid timeline for {move['name']}")
        root_ani += invisible_frame(i, frame_duration)
        root_act += spawn(i, base_id + i + 1, x, y)
        put(f"{folder}/{leaf}.ani", script_file(animation_header(1)
            + invisible_frame(0, 90, (-width//2, -depth//2, -128, width, depth, 238))))
        put(f"{folder}/{leaf}.act", script_file(action(leaf + ".ani")))
        put(f"{folder}/{leaf}.atk", script_file(attack_definition(element, weight, move["power"], finishing, reaction, push, lift)))
        put(f"{folder}/{leaf}.obj", script_file(object_definition(leaf + ".act", leaf + ".atk")))
        objects[base_id + i + 1] = f"{folder}/{leaf}.obj"
    put(f"{folder}/release.ani", script_file(root_ani))
    put(f"{folder}/release.act", script_file(root_act))
    put(f"{folder}/release.obj", script_file(object_definition("release.act")))
    objects[base_id] = f"{folder}/release.obj"
    return [base_id, *(base_id + i + 1 for i in range(len(phases)))]


def creature_node(pet, move, ids, finishing, skl):
    path = pet["path"]
    motion = pet["motions"][move.get("motion_slot", int(finishing))]
    if not (SCRIPT / motion["ani"]).is_file():
        raise ValueError(f"Missing approved animation {motion['ani']}")
    timing = move["charge"] or (29 if finishing else 7)
    text = tag("skill node", 0) + tag("skill type", "over skill" if finishing else "general skill")
    text += tag("skill name", quoted(move["name"])) + tag("skill explain", quoted(move["desc"]))
    text += tag("skill recovery time", timing * 1000) + tag("learn skill level", 1)
    text += tag("skill mp", move.get("mp", 46 if finishing else 13))
    text += tag("skill motion", rel(path, motion["ani"]))
    for layer in ("under", "over"):
        text += tag(f"skill {layer} effect", rel(path, motion["layers"][layer]) if layer in motion["layers"] else "")
    text += tag("skill info", rel(path, skl)) + tag("attack info", "")
    if ids:
        text += tag("preload Passive Index", "\t".join(map(str, [len(ids), *ids])))
    return text + tag("/skill node")


def fix_registrations(path, redirects, additions=None):
    content = text_file((SCRIPT / path).read_bytes())
    seen = set()
    additions = additions or {}

    def modify(match):
        id = int(match[2])
        current = re.sub("/+", "/", match[3].strip().strip("`").replace("\\", "/").lower())
        if id in additions:
            if current != additions[id]:
                raise ValueError(f"Object ID {id} is already registered as {current}")
            seen.add(id)
        if id in redirects:
            old, new = redirects[id]
            if current not in (old, new):
                raise ValueError(f"Creature ID {id} changed in {path}")
            seen.add(id)
            return match[1] + new
        return match[0]

    content = REG_ROW.sub(modify, content)
    if redirects.keys() - seen:
        raise ValueError(f"Missing creature aliases in {path}: {redirects.keys() - seen}")
    for id, entry in sorted(additions.items()):
        if id not in seen:
            content += f"\t{id}\n\t{entry}\n"
    return content.encode("utf-8")


def emit_gear_markers(put, objects):
    # The same empty one-frame object is safe on a client that lacks the hooks.
    folder = OBJECT_ROOT + "/equipment"
    put(f"{folder}/request.ani", script_file(animation_header(1) + invisible_frame(0, 1)))
    put(f"{folder}/request.act", script_file(action("request.ani")))
    put(f"{folder}/request.obj", script_file(object_definition("request.act")))
    for marker, _, _, _, _ in GEAR_PROCS.values():
        objects[marker] = f"{folder}/request.obj"


def stage(work, *, attacks_only=False):
    work.mkdir(parents=True, exist_ok=True)
    scope = json.loads((HERE / "scope.json").read_text(encoding="utf-8"))
    design = design_by_species()
    family_id = {family[0]: i for i, family in enumerate(FAMILIES)}
    changed = {}
    aliases, objects, attacks = {}, {}, {}
    outcomes = []
    unknown = set()

    def put(path, payload):
        if path in changed and changed[path] != payload:
            raise ValueError(f"Conflicting planned writers for {path}")
        changed[path] = payload

    combos = sorted({tuple(design[i][0] for i in p.get("merged_attacks", [])) for p in scope["pets"]
                     if len(p.get("merged_attacks", [])) > 1})
    combo_id = {k: i for i, k in enumerate(combos)}
    for pet in scope["pets"]:
        body_path = pet["path"]
        body = reset_creature(text_file((SCRIPT / body_path).read_bytes()))
        for alias in pet["aliases"]:
            aliases[alias["id"]] = (alias["path"], body_path)
        body += tag("skill list")
        if pet["id"] in SUPPORT:
            support = SUPPORT[pet["id"]]
            slot = support["slot"]
            if support.get("cleanse"):
                payload = tag("active status recovery", "any")
                description = "解除主人身上的所有有害异常状态。"
            else:
                payload, description = status_script(support["active"], tag)
            skl = (PurePosixPath(body_path).parent /
                   f"skill/local_pet_overhaul/{pet['id']}_{'over' if slot else 'general'}.skl").as_posix()
            put(skl, script_file(payload))
            move = dict(name=support["name"], desc=description, charge=support["charge"], mp=support["mp"],
                        motion_slot=support.get("motion", slot))
            body += creature_node(pet, move, [], bool(slot), skl)
            outcomes.append({"id": pet["id"], "name": pet["name"], "role": "辅助",
                             "rarity": RARITIES[pet["rarity"]], "family": pet["family"],
                             "other_species": [a["id"] for a in pet["aliases"]],
                             "skills": [dict(move, slot=slot)]})
        elif "family" in pet:
            signature = tuple(design[i][0] for i in pet["merged_attacks"])
            if signature not in attacks:
                folder = OBJECT_ROOT + "/" + "_".join(signature)
                first_id = (9104000 + 32 * family_id[pet["family"]] if len(signature) == 1
                            else 9108000 + 32 * combo_id[signature])
                pair = moves_for(pet, design)
                ids = [emit_attack(put, objects, first_id + 16*i, move, bool(i),
                                   folder + ("/finisher" if i else "/attack")) for i, move in enumerate(pair)]
                attacks[signature] = (pair, ids)
            pair, ids = attacks[signature]
            recorded = []
            for i, (move, objects_for_slot) in enumerate(zip(pair, ids)):
                skl = (PurePosixPath(body_path).parent /
                       f"skill/local_pet_overhaul/{pet['id']}_{'over' if i else 'general'}.skl").as_posix()
                motion = pet["motions"][i]
                payload = tag("passive", f"{objects_for_slot[0]}\t{motion['delay']}\t0\t0\t0", "")
                trait = ACTIVE_TRAITS.get(pet["id"])
                if trait and trait[0] == i:
                    extra, description = status_script(trait, tag)
                    payload += extra
                    move = dict(move, desc=move["desc"] + description)
                ailment = ACTIVE_AILMENTS.get(pet["id"])
                if ailment and ailment[0] == i:
                    extra, description = ailment_script(ailment, tag)
                    payload += extra
                    move = dict(move, desc=move["desc"] + description)
                put(skl, script_file(payload))
                body += creature_node(pet, move, objects_for_slot, bool(i), skl)
                recorded.append(dict(move, slot=i, object=objects_for_slot[0], motion=motion))
            outcomes.append({"id": pet["id"], "name": pet["name"], "rarity": RARITIES[pet["rarity"]],
                             "role": "常规", "family": pet["family"],
                             "other_species": [a["id"] for a in pet["aliases"]], "skills": recorded})
        body += tag("/skill list")
        put(body_path, body.encode("utf-8"))
        for item in pet["equ"]:
            try:
                original = text_file((SCRIPT / item["path"]).read_bytes())
                put(item["path"], equip_content(original, item, pet).encode("utf-8"))
            except ValueError as error:
                unknown.add(str(error))
    gear_count = stage_artifact_equipment(put)
    if unknown:
        (work / "input-issues.txt").write_text("\n".join(sorted(unknown)) + "\n", encoding="utf-8")
        raise ValueError(f"{len(unknown)} inputs require review: {work / 'input-issues.txt'}")
    if aliases:
        put("list/creature.lst", fix_registrations("list/creature.lst", aliases))
    emit_gear_markers(put, objects)
    if objects:
        put("list/passiveobject.lst", fix_registrations("list/passiveobject.lst", {}, objects))
    for _, path, raw in pickup_templates():
        changed[path] = remove_default_pickup(changed.get(path, raw))

    if attacks_only:
        changed = {path: data for path, data in changed.items() if path.endswith(".atk")}
    rows = stage_changes(work, changed)
    (work / "battle-results.json").write_text(json.dumps(outcomes, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    summary = {
        "battle_models": sum(p["role"] == "常规" for p in outcomes), "support_models": len(SUPPORT),
        "cosmetic_models": len(scope["pets"]) - len(outcomes),
        "aliases": len(aliases), "items": sum(len(p["equ"]) for p in scope["pets"]), "gear": gear_count,
        "combined_attacks": len(combos), "attack_designs": len(attacks), "objects": len(objects),
        "existing": sum(v["before"] is not None for v in rows.values()),
        "new": sum(v["before"] is None for v in rows.values()),
        "extensions": Counter(PurePosixPath(p).suffix for p in rows),
    }
    (work / "summary.json").write_text(json.dumps(summary, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(summary, ensure_ascii=False))


def stage_artifact_equipment(put):
    sys.path.insert(0, str(HERE.parent / "monster-companions"))
    sys.path.insert(0, str(HERE.parent / "world-loot"))
    from companion_drops import companion_artifacts
    from loadout import render_artifacts

    return len(render_artifacts(put, companion_artifacts()))


def stage_gear(work):
    work.mkdir(parents=True, exist_ok=True)
    changed, objects = {}, {}
    count = stage_artifact_equipment(changed.__setitem__)
    emit_gear_markers(changed.__setitem__, objects)
    changed["list/passiveobject.lst"] = fix_registrations("list/passiveobject.lst", {}, objects)
    rows = stage_changes(work, changed)
    print(f"staged={len(rows)} equipment={count}")


def stage_changes(work, changed):
    rows = {}
    with ZipFile(work / "before-entries.zip", "w", ZIP_DEFLATED) as before:
        for path, data in sorted(changed.items()):
            previous = read_bytes(SCRIPT / path)
            if previous == data:
                continue
            if previous is not None:
                before.writestr(path, previous)
            dest = (work / "staged" / path)
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(data)
            rows[path] = {"before": digest(previous), "after": digest(data)}
    (work / "changes.json").write_text(json.dumps(rows, indent=2) + "\n", encoding="utf-8")
    (work / "paths.txt").write_text("\n".join(rows) + "\n", encoding="utf-8")
    return rows


def stage_pickup(work):
    work.mkdir(parents=True, exist_ok=True)
    templates = list(pickup_templates())
    if not templates:
        raise ValueError("No registered equipped creature templates found")
    rows = stage_changes(work, {path: remove_default_pickup(raw) for _, path, raw in templates})
    summary = {"equipped_creature_templates": len(templates), "changed": len(rows)}
    (work / "pickup-items.tsv").write_text("".join(f"{id}\t{path}\n" for id, path, _ in templates), encoding="utf-8")
    (work / "summary.json").write_text(json.dumps(summary, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(summary, ensure_ascii=False))


def atomic(path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    with NamedTemporaryFile(dir=path.parent, delete=False) as temp:
        temp.write(data)
        staged = Path(temp.name)
    staged.replace(path)


def apply(work):
    manifest = json.loads((work / "changes.json").read_text(encoding="utf-8"))
    done = []
    for path, hashes in manifest.items():
        live = digest(read_bytes(SCRIPT / path))
        staged = digest((work / "staged" / path).read_bytes())
        if live not in (hashes["before"], hashes["after"]) or staged != hashes["after"]:
            raise ValueError(f"Guard mismatch {path}: {live}, {staged}")
    try:
        for path, hashes in manifest.items():
            target = SCRIPT / path
            live = digest(read_bytes(target))
            if live == hashes["after"]:
                continue
            if live != hashes["before"]:
                raise ValueError(f"Concurrent source edit {path}")
            atomic(target, (work / "staged" / path).read_bytes())
            done.append(path)
    except Exception:
        with ZipFile(work / "before-entries.zip") as before:
            for path in reversed(done):
                target = SCRIPT / path
                if digest(read_bytes(target)) != manifest[path]["after"]:
                    continue
                if manifest[path]["before"] is None:
                    target.unlink()
                else:
                    atomic(target, before.read(path))
        raise
    print(f"applied={len(done)} already_applied={len(manifest)-len(done)}")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("mode", choices=("stage", "stage-attacks", "stage-pickup", "stage-gear", "apply"))
    parser.add_argument("work", type=Path)
    args = parser.parse_args()
    if args.mode == "stage-attacks":
        stage(args.work.resolve(), attacks_only=True)
    else:
        {"stage": stage, "stage-pickup": stage_pickup, "stage-gear": stage_gear, "apply": apply}[args.mode](args.work.resolve())


if __name__ == "__main__":
    sys.modules.setdefault("apply", sys.modules[__name__])
    main()
