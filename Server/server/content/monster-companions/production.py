"""Build the private creature, mobile MOB, and evolution catalog from locked forms."""

import argparse
from collections import Counter, defaultdict
import json
from pathlib import Path, PurePosixPath
import posixpath
import re
import sys

from compile_design import ROOT, SCRIPT, field, load, read, registry, validate_graph
from select_forms import motion, path_value

HERE = Path(__file__).resolve().parent
COMBAT_BALANCE = load(HERE / "combat-balance.json")
sys.path.insert(0, str(HERE.parent / "pet-overhaul"))
sys.path.insert(0, str(HERE.parent / "world-loot"))
from apply import (
    action, animation_header, attack_definition, emit_gear_markers, fix_registrations,
    invisible_frame, object_definition, quoted, script_file, spawn, stage_changes, tag, text_file,
)
from companion_drops import POLICY_PATH, companion_artifacts, render_current_pool
from loadout import DESIGN as LOADOUT, render_artifacts, render_roles, render_shop, render_native, render_sets
from motion_timing import retime_recovery, retime_layer

BASE_ITEM = 65082
BASE_CRE = 60882
BASE_MONSTER = 9193000
ENSURE = 9194000
COMMAND = 9194500
MAX_FORMS = min(65536 - BASE_ITEM, COMMAND - ENSURE)
ATTACK_ROOT = 9210000
ATTACK_STRIDE = 20
MARCEL_TEMPLATE = 1043
ELEMENTS = ("fire", "water", "dark", "light")
THEME_ELEMENT = {"frost": "water", "flame": "fire", "spirit": "dark", "machine": "light", "lotus": "water"}
ROOT_CRE = "creature/local_monster_companions"
ROOT_EQU = "equipment/creature/local_monster_companions"
ROOT_MOB = "monster/local_monster_companions"
ROOT_OBJ = "passiveobject/creature/local_monster_companions"
INVENTORY = ROOT / "Server/server/work/dfo-lan/internal/inventory"
NATIVE = ROOT / "补丁合集/monster-companions"
REACTIONS = (
    ("sit", "sit action", "sit motion"),
    ("damage1", "damage action 1", "damage motion 1"),
    ("damage2", "damage action 2", "damage motion 2"),
    ("down", "down action", "down motion"),
    ("overturn", "overturn action", "overturn motion"),
)

# These legacy MOBs assemble visible equipment from frame-aligned IMG parts.
# The private companion has no original monster controller to attach them.
ARMOR_ROOT = "monster/soldier/"
ARMOR_PARTS = {
    prefix + "chest.img": tuple(f"{prefix}/{part_name}{part}.img" for part in parts)
    for prefix, part_name, parts in (
        ("axeexpeller", "axeexpeller", ("leg", "head", "leftarm", "rightarm")),
        ("heavenexpeller", "heavenexpeller", ("leg", "head", "leftarmhandle", "leftarm", "rightarm")),
        ("legionexpeller", "legionexpeller", ("leg", "head", "leftarm", "rightarm")),
        ("sandorexpellerex", "sandorexpeller", ("leg", "head", "leftarm", "rightarm")),
        ("axionexpeller", "axionexpeller", ("leg", "head", "leftarmhandle", "leftarm", "rightarm")),
    )
}
ARMOR_PARTS["hammerking/body.img"] = tuple(
    "hammerking/" + name + ".img" for name in ("king0004", "king0000", "weapon", "king0005")
)
ARMOR_PARTS["guardlightchest.img"] = tuple(
    "guard/" + name + "0003.img" for name in ("leg", "head", "weapon", "shield")
)


def relative(parent, path):
    return posixpath.relpath(path, parent)


def motion_block(path, selected):
    directory = str(PurePosixPath(path).parent)
    text = tag("MOTION") + tag("BASE ANI", relative(directory, selected["ani"]))
    if selected["layers"]:
        text += tag("SUB ANI")
        for layer, mask in selected["layers"]:
            text += f"\t{relative(directory, layer)}\n\t{mask}\n"
        text += tag("/SUB ANI")
    return text + tag("/MOTION")


def armor_motion(put, prefix, selected, source=None):
    images = selected["atlas"]
    parts = ARMOR_PARTS.get(images[0].removeprefix(ARMOR_ROOT)) if len(images) == 1 and images[0].startswith(ARMOR_ROOT) else None
    if not parts:
        return selected
    if source is None:
        source = read(SCRIPT / selected["ani"])
    header, *frames = re.split(r"(?im)^\[FRAME\d+\][ \t]*\n", source)
    header = re.sub(r"(?ims)^\[image path\][ \t]*\n.*?^\[/image path\][ \t]*\n", "", header)
    # Preserve the rendered timing and placement of every source frame.
    visual_tags = r"(?im)^\[(?:image ex|image pos|image rate|image rotate|image effect|delay)\][ \t]*\n[ \t]+[^\n]*\n"
    body = "".join(tag(f"FRAME{i:03d}") + "".join(re.findall(visual_tags, frame))
                   for i, frame in enumerate(frames))
    layers = list(selected["layers"])
    for index, image in enumerate(parts, 1):
        path = f"{prefix}_part{index}.ani"
        animation = header + tag("IMAGE PATH", ARMOR_ROOT + image) + tag("/IMAGE PATH") + body
        put(path, animation.encode("utf-8"))
        layers.append((path, f"0\t{index}"))
    return dict(selected, layers=layers)


def standalone_attack(path, source):
    # Original monster AI can leave a looping phase or advance a hold frame.
    # The companion runs the clip directly and needs a finite, one-pass action.
    source = re.sub(r"(?im)^\[loop(?: end)?\][ \t]*\n[ \t]*\d+[ \t]*\n", "", source)
    source = re.sub(r"(?im)^\[loop start\][ \t]*\n", "", source)
    hunter_jump = path.endswith("/jumpattack.ani") and path.startswith("monster/hunter/")
    holds = iter((65, 140)) if hunter_jump else None

    def shorten(match):
        delay = int(match[2])
        if delay < 1800:
            return match[0]
        return match[1] + str(next(holds, 600) if holds is not None and delay == 10000 else 600)

    return re.sub(r"(?im)^(\[delay\][ \t]*\n[ \t]*)(\d+)", shorten, source)


def attack_layers(put, prefix, move, shorten_layers, timing_plan=None):
    layers = []
    for index, (path, order) in enumerate(move["layers"]):
        if shorten_layers or timing_plan is not None:
            source = read(SCRIPT / path)
            adjusted = standalone_attack(path, source) if shorten_layers else source
            if timing_plan is not None:
                adjusted = retime_layer(adjusted, timing_plan)
            if adjusted != source:
                path = f"{prefix}_layer{index}.ani"
                put(path, adjusted.encode("utf-8"))
        layers.append((path, order))
    return layers


def command_action(put, folder, name, animation, original):
    """Only manual slots use the armored copy; autonomous aliases keep theirs."""
    header, *frames = re.split(r"(?im)^\[FRAME\d+\][ \t]*\n", animation)
    if not frames:
        raise ValueError("Command animation has no frames")
    damage_type = re.compile(r"(?im)^\[DAMAGE TYPE\][ \t]*\n[ \t]+[^\n]*\n")
    armored = header + "".join(tag(f"FRAME{i:03d}") + damage_type.sub("", frame)
                              + tag("DAMAGE TYPE", "SUPERARMOR") for i, frame in enumerate(frames))
    ani, act = f"{name}.ani", f"{name}.act"
    text, count = re.subn(r"(?im)^(\[BASE ANI\][ \t]*\n)[ \t]+[^\n]*\n",
                         lambda match: match[1] + f"\t{ani}\n", original, count=1)
    if count != 1:
        raise ValueError("Command action must have one root animation")
    put(folder + "/" + ani, armored.encode("utf-8"))
    put(folder + "/" + act, script_file(text))
    return act


def town_motion(put, species, name, motion):
    folder = f"{ROOT_CRE}/town/{species}"
    base = f"{folder}/{name}.ani"
    source = read(SCRIPT / motion["ani"])
    shorten_layers = False
    if name in {"idle", "move"}:
        # The same original frames drive the CRE, with a persistent loop in town.
        source = re.sub(r"(?im)^\[loop\]\s*\n[ \t]*[01][ \t]*\n", "", source)
        source = re.sub(r"(?im)^(\[frame max\])", "[LOOP]\n\t1\n\\1", source, count=1)
    else:
        clip = standalone_attack(motion["ani"], source)
        shorten_layers = clip != source
        source = clip
    put(base, source.encode("utf-8"))
    layers = ""
    for index, (path, order) in enumerate(motion["layers"]):
        alias = f"{name}_layer{index}"
        layer = (SCRIPT / path).read_bytes()
        if shorten_layers:
            original = read(SCRIPT / path)
            adjusted = standalone_attack(path, original)
            if adjusted != original:
                layer = adjusted.encode("utf-8")
        put(f"{folder}/{alias}.ani", layer)
        layers += tag("use animation", f"{alias}.ani", alias)
        layers += tag("none effect add", order, alias)
    parts = armor_motion(put, f"{folder}/{name}", motion, source)["layers"][len(motion["layers"]):]
    for path, order in parts:
        leaf = PurePosixPath(path).name
        alias = PurePosixPath(path).stem
        layers += tag("use animation", leaf, alias) + tag("none effect add", order, alias)
    if layers:
        put(base + ".als", script_file(layers))
    return relative(ROOT_CRE, base)


def monster_icon(row):
    match = re.search(r"(?im)^\[face image\]\s*\n\s*`?([^`\r\n]+?)`?\s*\n\s*(\d+)",
                      read(SCRIPT / row["reference"]))
    if not match:
        raise ValueError(f"Missing native monster portrait: {row['reference']}")
    image, frame = match.groups()
    image = image.strip().lower().replace("\\", "/")
    if "/" not in image:
        image = "monster/" + image
    return image.removeprefix("sprite/"), int(frame)


def native_ai(ranges):
    # Less frequent moves take priority when they are in reach. The native
    # cooldowns leave room for basic attacks between them.
    choices = tag("return", -1)
    for index, reach in ranges:
        choices = (tag("think") + tag("void", "is target in attack area()", f"{reach:.1f}\t{reach:.1f}\t38.0\t38.0")
                   + tag("true") + tag("think") + tag("void", "is the skill in cooltime()", index)
                   + tag("true") + choices + tag("false") + tag("return", index) + tag("/think")
                   + tag("false") + choices + tag("/think"))
    return (tag("pattern", "Action") + choices + tag("/pattern")
            + tag("pattern", "DestinationSelect") + tag("return", 0) + tag("/pattern")
            + tag("pattern", "Event") + tag("return", -1) + tag("/pattern")
            + tag("pattern", "MoveMethod") + tag("return", 0) + tag("/pattern"))


def attack_profile(row, move, ultimate):
    source = PurePosixPath(move["ani"]).stem.lower()
    ranged = row["ranged"] or any(s in source for s in ("throw", "shot", "shoot", "cast", "breath"))
    element = THEME_ELEMENT.get(row["theme"], "none")
    if any(s in source for s in ("jump", "rush", "dash", "tackle", "jumping")):
        return 144, 144, 76, element, "down"
    if ranged:
        return 192, 200 if ultimate else 192, 76 if ultimate else 48, element, "damage"
    if any(s in source for s in ("swing", "tail", "spin", "wheel", "whirl", "kick")):
        return 94, 162 if ultimate else 114, 88, element, "down"
    return 76, 118 if ultimate else 82, 58 if ultimate else 38, element, "damage"


def dagger_flight():
    # The contact belongs to the monster's native attack frame.
    steps = (18, 50, 82, 114, 146, 178)
    text = (animation_header(len(steps)) + tag("IMAGE PATH", "monster/Zealot/Dagger.img")
            + tag("/IMAGE PATH"))
    for frame, x in enumerate(steps):
        text += (tag(f"FRAME{frame:03d}") + tag("IMAGE EX", "0\t0") + tag("IMAGE POS", f"{x - 22}\t-29")
                 + tag("DELAY", 40))
    return text


def attack_object(put, objects, obj, index, slot, row, move, ultimate, normal_skill=False):
    prefix = f"{ROOT_OBJ}/{index}/attack{slot}"
    reach, width, depth, element, reaction = attack_profile(row, move, ultimate)
    # Leave the visual frame timing to the monster. The summoned object owns
    # the hit box, target team and damage, with separate contacts for long skills.
    hits = 3 if ultimate and reach >= 140 else (2 if ultimate else 1)
    dagger = row["template"] == MARCEL_TEMPLATE and ultimate
    if hits == 1:
        stage_ids = [obj]
    else:
        stage_ids = [obj + i + 1 for i in range(hits)]
        frames = "".join(invisible_frame(i, 130) for i in range(hits))
        moves = "".join(spawn(i, stage_id, 0 if dagger else i * (26 if reach > 140 else 8), 0)
                        for i, stage_id in enumerate(stage_ids))
        put(prefix + ".ani", script_file(animation_header(hits) + frames))
        put(prefix + ".act", script_file(action(f"attack{slot}.ani") + moves))
        put(prefix + ".obj", script_file(object_definition(f"attack{slot}.act")))
        objects[obj] = prefix + ".obj"
    for i, stage_id in enumerate(stage_ids):
        leaf = prefix if hits == 1 else f"{prefix}_{i}"
        name = PurePosixPath(leaf).name
        power = 60 + row["stage"] * 12
        if normal_skill:
            power = round(power * 1.65)
        put(leaf + ".atk", script_file(attack_definition(element, 100 // hits, power, ultimate,
                                                          reaction, 20 if reach < 140 else 12, 0,
                                                          hit_pause_ms=COMBAT_BALANCE["attack"]["hit_pause_ms"])))
        animation = dagger_flight() if dagger else (animation_header(1) + invisible_frame(
            0, 90, (-width // 2, -depth // 2, -70, width, depth, 160)))
        put(leaf + ".ani", script_file(animation))
        put(leaf + ".act", script_file(action(name + ".ani")))
        put(leaf + ".obj", script_file(object_definition(name + ".act", None if dagger else name + ".atk")))
        objects[stage_id] = leaf + ".obj"
    return reach, obj


def active_frames(source, frame, hits, box):
    """Reuse the body animation and give its native attack slot collision."""
    header, *frames = re.split(r"(?im)^\[frame\d+\][ \t]*\n", source)
    if not frames or not 0 <= frame < len(frames):
        raise ValueError(f"Missing attack frame {frame}")
    native_contacts = [i for i, body in enumerate(frames) if re.search(r"(?im)^\[attack box\]", body)]
    # Preserve the source animation timeline. Duplicating the same contact
    # pose made multi-hit attacks stop and desynchronized their drawing layers.
    last = max(native_contacts[-1] if native_contacts else frame,
               min(len(frames) - 1, frame + 2 * (hits - 1)))
    candidates = [i for i in native_contacts if i >= frame]
    if len(candidates) < hits:
        candidates = list(range(frame, last + 1))
    count = min(hits, len(candidates))
    beats = ([frame] if count == 1 else
             [candidates[round(i * (len(candidates) - 1) / (count - 1))] for i in range(count)])
    # Remove old contacts, including those in an earlier gameplay frame.
    frames = [re.sub(r"(?im)^\[attack box\][ \t]*\n(?:[^\[\n][^\n]*\n|[ \t]*\n)*", "", body)
              for body in frames]
    if count == 1:
        # One contact can stay active across two source frames without
        # resetting the native per-target hit record.
        if frame + 1 < len(frames):
            frames[frame + 1] += tag("ATTACK BOX", box)
    for beat in beats:
        frames[beat] += tag("ATTACK BOX", box)
    header = re.sub(r"(?im)^(\[frame max\]\s*\n)[ \t]*\d+", rf"\g<1>\t{len(frames)}", header, count=1)
    animation = header + "".join(tag(f"FRAME{i:03d}") + body for i, body in enumerate(frames))
    return animation, beats


def reset_attack(frame, behavior):
    return (tag("TRIGGER") + tag("LIMIT", 1) + tag("FRAME", f"{frame}\t{frame}")
            + tag("DO BEHAVIOR", "ME", behavior) + tag("/TRIGGER")
            + tag("BEHAVIOR") + tag("ATTACKRECT", "RESET") + tag("/BEHAVIOR"))


def base_profile(row):
    stage = row["stage"]
    element = THEME_ELEMENT.get(row["theme"])
    physical_defense = (80 if row["ranged"] else 100) + 8 * stage
    magical_defense = (100 if row["ranged"] else 80) + 8 * stage
    attack = 10 * (55 + 12 * stage)
    resistances = [6 * stage if key == element else 0 for key in ELEMENTS]
    return (50 + 20 * stage, attack, physical_defense, magical_defense,
            ELEMENTS.index(element) if element else -1, stage, resistances)


def companion_base_table():
    # 147516740 consumes 24 values per private row. The global loader reads
    # 25; its final field must not spill into the next private level row.
    # Keep the supported Common-based fields except pet-specific HP.
    source = read(SCRIPT / "monster/commonmonsterbaseparameter.tbl")
    values = list(map(int, source.removeprefix("#PVF_File").split()))
    if len(values) != 200 * 25:
        raise ValueError("Unexpected native monster base-table shape")
    hp = COMBAT_BALANCE["hp"]
    if COMBAT_BALANCE["format"] != "monster-companion-combat-balance-v1" or hp["max_level"] != 100:
        raise ValueError("Invalid companion HP curve")
    rows = []
    for index in range(200):
        row = values[index * 25:(index + 1) * 25]
        if row[0] != index + 1:
            raise ValueError("Native monster base-table level order changed")
        level = min(row[0], hp["max_level"])
        row[5] = hp["constant"] + hp["per_level_squared"] * level * level
        rows.append("\t" + "\t".join(map(str, row[:24])) + "\n")
    return script_file("".join(rows))


def emit_monster(put, mobs, objects, index, row):
    folder = f"{ROOT_MOB}/{index}"
    path = folder + "/unit.mob"
    for stance in ("idle", "move"):
        prefix = f"{folder}/{stance}"
        act = prefix + ".act"
        put(act, script_file(motion_block(act, armor_motion(put, prefix, row[stance]))))
    attacks = row["attacks"]
    moves = attacks if len(attacks) > 1 else attacks * 2
    command_slot = len(moves) - 1
    normal_move, over_move = skill_moves(row)
    ranges, cooldowns, actions, action_names, attack_info = [], [], [], [], []
    body_animations, action_texts = [], []
    ultimate = ATTACK_ROOT + index * ATTACK_STRIDE + command_slot * 4
    marcel = row["template"] == MARCEL_TEMPLATE
    for slot, move in enumerate(moves):
        signature = slot == command_slot
        finishing = signature and (over_move is not None or marcel or normal_move is None)
        reach, width, depth, element, reaction = attack_profile(row, move, finishing)
        hits = 3 if finishing and reach >= 140 else (2 if finishing else 1)
        power = 60 + row["stage"] * 12
        if slot == normal_move and not finishing:
            power = round(power * 1.65)
        key = f"Attack{slot}"
        act = folder + f"/attack{slot}.act"
        ani = folder + f"/attack{slot}.ani"
        frame = 1 if marcel and slot == 1 else move["hit"]
        left = -24 if reach < 140 else -16
        lane = max(104, depth)
        box = f"{left}\t{-lane // 2}\t-42\t{max(width, reach + 24 - left)}\t{lane}\t155"
        source = read(SCRIPT / move["ani"])
        clip = standalone_attack(move["ani"], source)
        animation, beats = active_frames(clip, frame, hits, box)
        animation, timing_plan = retime_recovery(animation, COMBAT_BALANCE["attack"]["recovery_max_ms"])
        attack_info.append(tag("attack info", key) + attack_definition(element, 100 // len(beats), power, finishing,
                           reaction, 20 if reach < 140 else 12, 0,
                           hit_pause_ms=COMBAT_BALANCE["attack"]["hit_pause_ms"]) + tag("/attack info"))
        put(ani, animation.encode("utf-8"))
        layers = attack_layers(put, folder + f"/attack{slot}", move, clip != source, timing_plan)
        selected = armor_motion(put, folder + f"/attack{slot}", dict(move, ani=ani, layers=layers), animation)
        text = motion_block(act, selected)
        dagger = marcel and signature
        if dagger:
            attack_object(put, objects, ultimate, index, slot, row, move, finishing)
            text += spawn(beats[0], ultimate, 0, 0, behavior=0)
        for behavior, beat in enumerate(beats[1:], int(dagger)):
            text += reset_attack(beat, behavior)
        put(act, script_file(text))
        body_animations.append(animation)
        action_texts.append(text)
        actions.append(f"attack{slot}.act")
        action_names.append(key)
        if not signature and (not marcel or slot == 1):
            ranges.append((slot, reach))
        cooldowns.append(0 if signature else 1650 + 300 * slot)

    normal_slot, over_slot = -1, -1
    if normal_move is not None:
        # The AI and pet key share the ACT and its hit data. Separate slots
        # keep the autonomous cooldown independent of the native pet timer.
        ranges.append((len(actions), reach))
        actions.append(actions[command_slot])
        action_names.append(action_names[command_slot])
        cooldowns.append(6800)
        if over_move is None:
            normal_slot = command_slot
        else:
            normal_slot, over_slot = len(actions), command_slot
            actions.append(actions[normal_move])
            action_names.append(action_names[normal_move])
            cooldowns.append(0)
        normal_source = command_slot if over_move is None else normal_move
        actions[normal_slot] = command_action(put, folder, "command_normal", body_animations[normal_source],
                                               action_texts[normal_source])
        if over_slot >= 0:
            actions[over_slot] = command_action(put, folder, "command_over", body_animations[command_slot],
                                                 action_texts[command_slot])
    put(folder + "/combat.ai", script_file(native_ai(ranges)))
    put(folder + "/attacks.atk", script_file("".join(attack_info)))
    hp, attack, physical_defense, magical_defense, _, _, resistances = base_profile(row)
    prefix = tag("name", quoted(row["name"])) + tag("width", "36\t10")
    prefix += tag("base table", "local_monster_companions/baseparameter.tbl")
    prefix += tag("ability category", "[HP MAX]", "*", hp,
                  "[EQUIPMENT_PHYSICAL_ATTACK]", "*", attack, "[EQUIPMENT_MAGICAL_ATTACK]", "*", attack,
                  "[EQUIPMENT_PHYSICAL_DEFENSE]", "*", physical_defense,
                  "[EQUIPMENT_MAGICAL_DEFENSE]", "*", magical_defense) + tag("/ability category")
    for element, value in zip(ELEMENTS, resistances):
        if value:
            prefix += tag(f"{element} resistance", f"{value}\t{value}")
    prefix += tag("category", "[range combat]" if row["ranged"] else "[melee combat]", "[close-passive]") + tag("/category")
    prefix += tag("level", "1\t200") + tag("move speed", "780\t780") + tag("cast speed", "950\t950")
    prefix += tag("attack speed", "950\t950") + tag("hit recovery", "1000\t1000") + tag("weight", "45000\t45000")
    prefix += tag("vision", 680) + tag("sight", 680) + tag("targeting nearest", 1) + tag("warlike", 100)
    prefix += tag("targeting time term", 240) + tag("think term", 200) + tag("destination change term", 200)
    prefix += tag("attack delay", 500)
    prefix += tag("waiting action", "idle.act") + tag("move action", "move.act")
    prefix += tag("last action", "../retire.act")
    reference = read(SCRIPT / row["reference"])
    directory = PurePosixPath(row["reference"]).parent
    for alias, action_key, motion_key in REACTIONS:
        resource = path_value(directory, field(reference, action_key) or field(reference, motion_key))
        reaction = motion(resource, False) if resource else None
        filename = "idle.act"
        if reaction and (reaction["ani"] != row["idle"]["ani"]
                         or list(reaction["layers"]) != list(row["idle"]["layers"])):
            filename = alias + ".act"
            act = f"{folder}/{filename}"
            put(act, script_file(motion_block(act, armor_motion(put, f"{folder}/{alias}", reaction))))
        prefix += tag(action_key, filename)
    prefix += tag("attack action", *actions) + tag("/attack action")
    prefix += tag("attack info ex", *(value for key in action_names for value in ("attacks.atk", key))) + tag("/attack info ex")
    prefix += tag("cooltime", "\t".join(map(str, cooldowns))) + tag("/cooltime")
    if row["ranged"]:
        prefix += tag("keep range distance with target", "115\t10\t20\t20")
    prefix += tag("ai pattern ex") + tag("all difficulty", "combat.ai", "Event", "combat.ai", "DestinationSelect",
                                         "combat.ai", "Action", "combat.ai", "MoveMethod")
    prefix += tag("/all difficulty") + tag("/ai pattern ex")
    put(path, script_file(prefix))
    mobs[BASE_MONSTER + index] = path
    auto_moves = [command_slot if slot >= len(moves) else slot for slot, _ in ranges]
    names = [skill_copy(row, moves[slot], slot == command_slot and over_move is not None)[0]
             for slot in auto_moves]
    # Some source animations have generic stems and resolve to the same name.
    counts = Counter(names)
    names = [f"{name}{'ⅠⅡⅢⅣⅤ'[i]}" if counts[name] > 1 else name
             for i, name in enumerate(names)]
    normal = skill_copy(row, attacks[normal_move], False) if normal_move is not None else ("", "")
    over = skill_copy(row, attacks[over_move], True) if over_move is not None else ("", "")
    return ultimate, command_slot, normal_slot, over_slot, names, normal, over


def item_body(name, species, rarity, icon, egg=False):
    subtype = int(egg)
    return (tag("name", quoted(name)) + tag("attach type", "[free]") + tag("rarity", rarity)
            + tag("minimum level", 1) + tag("usable job", "[all]") + tag("/usable job")
            + tag("icon", *icon) + tag("field image", "item/fieldimage.img", 30)
            + tag("equipment type", "[creature]", 0) + tag("sub type", subtype)
            + tag("creature species", species) + tag("cool time", 1000)
            + tag("move wav", "CREATURE_EGG_TOUCH" if egg else "CREATURE_EQUIP_TOUCH") + tag("set item master", -1)
            + tag("item category", "no random") + tag("/item category"))


def request_effect(marker, condition, cooldown):
    return (tag("if") + condition + tag("cooltime", cooldown) + tag("/if") + tag("then")
            + tag("target", "myself", -1) + tag("equipment duration", 0)
            + tag("passive object", f"{marker}\t0\t0\t0\t0\t0", "") + tag("/passive object") + tag("/then"))


def skill_moves(form):
    count = len(form["attacks"])
    if count < 2:
        return None, None
    if form["template"] == MARCEL_TEMPLATE or count == 2:
        return count - 1, None
    return count - 2, count - 1


def skill_copy(form, motion, over):
    stem = PurePosixPath(motion["ani"]).stem.lower()
    if form["template"] == MARCEL_TEMPLATE:
        return "连续投掷", "以投掷动作连续攻击前方的敌人。"
    patterns = (
        (("throw",), "投掷", "以投掷动作"),
        (("shoot", "shot"), "射击", "以射击动作"),
        (("rush", "dash", "tackle"), "冲击", "以冲撞动作"),
        (("breath",), "吐息", "以吐息"),
        (("tail",), "甩尾", "甩动尾巴"),
        (("kick",), "踢击", "以踢击"),
        (("spin", "wheel", "whirl"), "旋击", "旋转身体"),
        (("swing",), "挥击", "以挥击"),
        (("cast",), "施法", "施放力量"),
        (("jump",), "跃击", "以跃击"),
    )
    for keys, name, action in patterns:
        if any(key in stem for key in keys):
            break
    else:
        name, action = "猛击", ""
    return ("连续" + name if over else name,
            f"{action}{'连续' if over else ''}攻击前方的敌人。")


def native_skill(put, species, form, over, move):
    name, description = skill_copy(form, move, over)
    motion = town_motion(put, species, "over_skill" if over else "skill", move)
    # Native overcharge adds this interval to the normal skill's 8 seconds.
    return (tag("skill node", 0) + tag("skill type", "over skill" if over else "general skill")
            + tag("skill name", quoted(name)) + tag("skill explain", quoted(description))
            + tag("skill recovery time", 14000 if over else 8000) + tag("learn skill level", 1)
            + tag("skill mp", 0) + tag("skill motion", motion) + tag("skill under effect", "")
            + tag("skill over effect", "") + tag("skill info", "skill/command.skl")
            + tag("attack info", "") + tag("/skill node"))


def emit_creature(put, creatures, equipment, item, species, name, rarity, icon, index=None, form=None):
    path = f"{ROOT_CRE}/{species}.cre"
    stand = town_motion(put, species, "idle", form["idle"]) if form else "egg_idle.ani"
    move = town_motion(put, species, "move", form["move"]) if form else stand
    floating = 10
    if form:
        original = field(read(SCRIPT / form["reference"]), "floating height")
        height = re.match(r"-?\d+", original)
        # Preserve the reference's ground/floating locomotion mode instead
        # of putting every companion in the floating branch.
        floating = max(0, int(height[0])) if height else (
            10 if re.search(r"fly|hover", PurePosixPath(form["move"]["ani"]).stem, re.I) else 0)
    text = (tag("name", quoted(name)) + tag("width", "10\t10") + tag("floating height", floating)
            + (tag("force land walk", 1) if form and floating == 0 else "")
            + tag("layer", "[normal]") + tag("direction correct", 1) + tag("gravity", 0)
            + tag("move speed", "286\t238\t114\t95\t70") + tag("start level", 1)
            + tag("permission level", 100) + tag("max level", 100) + tag("parent max level", 100)
            + (tag("artifact slot", "red", "blue", "green") + tag("/artifact slot") if form else "")
            + tag("basic motion", stand) + tag("walk motion", move) + tag("run motion", move)
            + tag("response motion", stand) + tag("skill list"))
    if form:
        normal, over = skill_moves(form)
        if normal is not None:
            text += native_skill(put, species, form, False, form["attacks"][normal])
        if over is not None:
            text += native_skill(put, species, form, True, form["attacks"][over])
    text += tag("/skill list")
    put(path, script_file(text))
    creatures[species] = path
    text = item_body(name, species, rarity, icon)
    if index is None:
        text += tag("basic explain", quoted("在地下城中积累战斗经验并进化。"))
    else:
        text += request_effect(ENSURE + index, tag("time", "800\t1\t0"), 800)
    path = f"{ROOT_EQU}/{item}.equ"
    put(path, script_file(text))
    equipment[item] = path


def registrar(start, rows):
    return {start + i: row for i, row in enumerate(rows)}


def edges_for(design, forms):
    policy = design["route_policy"]
    relations = policy["preferred_family_links"]
    by_template = {form["source_template"]: form for form in forms}
    by_stage = defaultdict(list)
    for form in forms:
        by_stage[form["stage"]].append(form)
    fixed = {form["design"]: form for form in forms if form.get("design")}
    incoming, by_item = set(), defaultdict(dict)

    def add(start, end, theme, points, weight):
        by_item[start["item"]][end["item"]] = {"to": end["item"], "tag": theme, "min_points": points, "weight": weight}
        incoming.add(end["item"])

    def strength_allows(start, end):
        # Stages are individually reviewed from the actually adopted combat.
        # Encounter rank and the number of pet hotkeys are metadata, not a
        # substitute for the new form's stronger combat presentation.
        return end["stage"] == start["stage"] + 1

    def affinity(start, end):
        if end["source_template"] in relations.get(str(start["source_template"]), []):
            return 0
        if start["lineage"]:
            return 0 if start["lineage"] == end["lineage"] else None
        if start["family"] == end["family"]:
            return 1
        common_tribes = set(start["tribes"]).intersection(end["tribes"])
        if common_tribes.difference({"human", "unnatural human", "elf", "angel", "god", "hybrid"}):
            return 2
        if start["route_theme"] == end["route_theme"] and (start["route_theme"] != "adventure" or common_tribes):
            return 3
        if end["route_theme"] in policy["related_themes"].get(start["route_theme"], []):
            return 4
        return None

    def preference(start, end):
        return (affinity(start, end), start["ranged"] != end["ranged"], end["item"])

    hatch = {"item": BASE_ITEM - 1}
    fixed["hatchling"] = hatch
    for candidate in by_stage[1]:
        theme = candidate["theme"]
        add(hatch, candidate, theme, 8 if theme != "adventure" else 0, 16 if theme != "adventure" else 4)
    for edge in design["edges"]:
        if edge["from"] not in fixed or edge["to"] not in fixed:
            continue
        start, end = fixed[edge["from"]], fixed[edge["to"]]
        valid = end["stage"] == 1 if start == hatch else strength_allows(start, end)
        if not valid:
            raise ValueError(f"Authored evolution violates stage or strength: {edge['from']} -> {edge['to']}")
        add(start, end, edge["tag"], edge["min_points"], edge["weight"])

    for source, targets in relations.items():
        start = by_template[int(source)]
        if not targets or len(targets) != len(set(targets)) or len(targets) > policy["max_routes"]:
            raise ValueError(f"Invalid preferred family links for {source}")
        for target in targets:
            end = by_template[target]
            # A family relation can remain meaningful at the same or a later
            # tier, but only adjacent reviewed tiers are actual evolution.
            if strength_allows(start, end):
                add(start, end, end["theme"], 20, 12)

    for stage in (1, 2, 3):
        next_stage = by_stage[stage + 1]
        parents, choices = defaultdict(list), {}
        for form in by_stage[stage]:
            options = sorted((end for end in next_stage
                              if strength_allows(form, end) and affinity(form, end) is not None),
                             key=lambda end: preference(form, end))
            if not options:
                raise ValueError(f"No compatible evolution from {form['item']} {form['name']}")
            out = by_item[form["item"]]
            if not any(edge["min_points"] == 0 for edge in out.values()):
                fallback = min(options, key=lambda end: (affinity(form, end),
                                                         end["item"] in incoming, preference(form, end)))
                add(form, fallback, "adventure", 0, 4)
            choices[form["item"]] = options
            for end in options:
                parents[end["item"]].append(form)

        # Give each otherwise unreachable form a compatible parent before
        # filling preferred routes. Forms with the fewest parents go first.
        for end in sorted(next_stage, key=lambda form: len(parents[form["item"]])):
            if end["item"] in incoming:
                continue
            available = [start for start in parents[end["item"]]
                         if len(by_item[start["item"]]) < policy["max_routes"]]
            if not available:
                raise ValueError(f"No compatible parent for {end['item']} {end['name']}")
            start = min(available, key=lambda form: (len(by_item[form["item"]]), preference(form, end)))
            add(start, end, end["theme"], 10 + 5 * stage, 9)

        for form in by_stage[stage]:
            out = by_item[form["item"]]
            for end in choices[form["item"]]:
                if len(out) >= policy["preferred_routes"]:
                    break
                if end["item"] not in out:
                    add(form, end, end["theme"], 8 + 6 * stage, 12)
    return {item: list(outs.values()) for item, outs in by_item.items()}


def emit_egg(put, creatures, equipment, design):
    shell = "Contents/2024/ForestOfAwakening/PassiveObject/Egg/AwakenedGuardian_Egg_1.img"
    # Frame 0 is the intact 43x54 shell at IMG base (83, 91).
    offsets = (-147, -148, -150, -152, -153, -152, -150, -148)
    motion = tag("LOOP", 1) + tag("FRAME MAX", len(offsets)) + tag("IMAGE PATH", shell) + tag("/IMAGE PATH")
    for index, y in enumerate(offsets):
        motion += (tag(f"FRAME{index:03d}") + tag("IMAGE EX", "0\t0")
                   + tag("IMAGE POS", f"-104\t{y}") + tag("DELAY", 130))
    put(f"{ROOT_CRE}/egg_idle.ani", script_file(motion))
    icon = design["egg"]["icon"]
    name = design["forms"][design["egg"]["hatches_to"]]["name"]
    emit_creature(put, creatures, equipment, BASE_ITEM - 1, BASE_CRE - 1, name, 0, icon)
    egg = int(design["egg"]["item"])
    path = f"{ROOT_EQU}/{egg}.equ"
    equip = item_body(design["egg"]["name"], BASE_CRE - 1, 0, icon, egg=True)
    equip += tag("output index", BASE_ITEM - 1) + tag("price", 10000)
    equip += tag("basic explain", quoted(
        f"使用后可获得{name}。\\n装备后， 可在地下城中积累经验并进化。"
    ))
    put(path, script_file(equip))
    equipment[egg] = path


def stage(work, egg_only=False, motions_only=False, companions_only=False):
    work.mkdir(parents=True, exist_ok=True)
    design = load(HERE / "evolution.json")
    changed, mobs, equipment, creatures, objects, forms = {}, {}, {}, {}, {}, []
    put = changed.__setitem__
    if egg_only:
        emit_egg(put, creatures, equipment, design)
        rows = stage_changes(work, changed)
        print(f"{len(rows)} egg script changes")
        return
    frozen = load(HERE / "roster.lock.json")
    rows, enemy, report = frozen["forms"], frozen["enemy_themes"], frozen["screening"]
    if len(rows) != design["production_count"] or len(rows) > MAX_FORMS:
        raise ValueError("Roster identity count changed")
    if design["route_policy"].get("stage_basis") != "actual_companion_combat_v1" or any(
        row.get("combat_review", {}).get("version") != 1 for row in rows
    ):
        raise ValueError("Every companion stage requires an actual-combat review")
    if motions_only:
        for i, row in enumerate(rows):
            emit_monster(put, mobs, objects, i, row)
            for over, move in enumerate(skill_moves(row)):
                if move is not None:
                    native_skill(put, BASE_CRE + i, row, bool(over), row["attacks"][move])
        paths = stage_changes(work, {
            path: data for path, data in changed.items()
            if path.startswith((ROOT_MOB + "/", ROOT_CRE + "/town/"))
            and PurePosixPath(path).suffix in {".ani", ".act", ".mob"}
        })
        print(f"{len(paths)} companion motion changes")
        return
    put(ROOT_MOB + "/baseparameter.tbl", companion_base_table())
    emit_egg(put, creatures, equipment, design)
    egg = int(design["egg"]["item"])
    put(ROOT_CRE + "/hide.ani", script_file(tag("LOOP", 1) + animation_header(1) + invisible_frame(0, 1000)))
    put(ROOT_MOB + "/retire.ani", script_file(animation_header(2) + invisible_frame(0, 60) + invisible_frame(1, 60)))
    put(ROOT_MOB + "/retire.act", script_file(action("retire.ani") + tag("TRIGGER") + tag("FRAME", "1\t1")
                                          + tag("DO BEHAVIOR", "ME", 0) + tag("/TRIGGER")
                                          + tag("BEHAVIOR") + tag("DESTROY") + tag("/BEHAVIOR")))
    marker = ROOT_OBJ + "/command"
    put(marker + ".obj", script_file(object_definition("command.act")))
    put(marker + ".act", script_file(action("command.ani")))
    put(marker + ".ani", script_file(animation_header(1) + invisible_frame(0, 1)))
    # A valid native SKL with a no-damage visual event. Cast dispatches the
    # corresponding attack on the existing monster, not on the hidden CRE.
    put(ROOT_CRE + "/skill/command.skl", script_file(tag("passive", f"{ENSURE}\t0\t0\t0\t0", "")))
    normal_slots, over_slots, profiles = [], [], []
    for i, row in enumerate(rows):
        item, species, mob = BASE_ITEM + i, BASE_CRE + i, BASE_MONSTER + i
        ultimate, move_index, normal_slot, over_slot, auto, normal, over = emit_monster(put, mobs, objects, i, row)
        profile = base_profile(row)
        profiles.append((profile, "、".join(auto), *normal, *over))
        normal_slots.append(normal_slot)
        over_slots.append(over_slot)
        objects[ENSURE + i] = objects[COMMAND + i] = marker + ".obj"
        theme = row["theme"]
        lineage = design["route_policy"]["lineages"].get(str(row["template"]), {})
        verbs = {"frost": "寒霜", "flame": "烈焰", "lotus": "潮涌", "forest": "荆棘", "spirit": "灵息", "machine": "过载", "dragon": "龙威"}
        action_name = {"down": "震击", "damage": "猛袭"}[attack_profile(row, row["attacks"][-1], True)[-1]]
        title = design["forms"].get(row.get("design"), {}).get("ultimate") or (verbs.get(theme, "全力") + action_name)
        rarity = (0, 0, 2, 3, 4)[row["stage"]]
        emit_creature(put, creatures, equipment, item, species, row["name"], rarity, monster_icon(row), i, row)
        forms.append({"item": item, "species": species, "mob": mob, "name": row["name"], "stage": row["stage"],
                      "source_rank": row["rank"], "skill_grade": int(normal_slot >= 0) + int(over_slot >= 0),
                      "family": str(PurePosixPath(row["reference"]).parent), "tribes": row["tribes"], "ranged": row["ranged"],
                      "lineage": lineage.get("group"), "route_theme": lineage.get("theme", theme),
                      "theme": theme, "reference": row["reference"], "source_template": row["template"],
                      "design": row.get("design"), "rarity": rarity, "ultimate": title, "object": ultimate, "action": move_index})
    artifacts, role_rows = [], {}
    if not companions_only:
        artifacts = companion_artifacts()
        gear_rows = render_artifacts(put, artifacts)
        registry_equ = dict(registry(SCRIPT / "list/equipment.lst", "equ"))
        role_rows, tactic_pieces = render_roles(put, registry_equ, equipment)
        gear_rows.update(role_rows)
        render_shop(put, egg)
        put(POLICY_PATH, render_current_pool(read(SCRIPT / POLICY_PATH), artifacts))
        emit_gear_markers(put, objects)
    for path, records in (("list/equipment.lst", equipment), ("list/creature.lst", creatures),
                          ("list/monster.lst", mobs), ("list/passiveobject.lst", objects)):
        put(path, fix_registrations(path, {}, records))
    themes = load(HERE / "dungeon-themes.json")
    zones = defaultdict(list)
    for theme, named in themes.items():
        for group in named.values():
            for dungeon in group:
                zones[dungeon].append(theme)
    edges = edges_for(design, forms)
    for form in forms:
        del form["family"], form["tribes"], form["ranged"]
    cfg = {"egg": egg, "hatchling": BASE_ITEM - 1, "hatchling_name": design["forms"][design["egg"]["hatches_to"]]["name"],
           "forms": forms, "edges": edges,
           "enemy_themes": enemy, "dungeon_themes": zones, "experience": design["experience"],
           "capsule": LOADOUT["capsule"],
           "roll": design["roll"], "level_gates": design["level_gates"], "guaranteed_levels": design["guaranteed_levels"],
           "stage_basis": design["route_policy"]["stage_basis"],
           "max_routes": design["route_policy"]["max_routes"]}
    validate_graph(cfg)
    (INVENTORY / "monster_companions.generated.json").write_text(json.dumps(cfg, ensure_ascii=False, separators=(",", ":")) + "\n", encoding="utf-8")
    NATIVE.mkdir(parents=True, exist_ok=True)
    def slot_table(name, slots):
        lines = ["    " + ", ".join(map(str, slots[i:i+25])) for i in range(0, len(slots), 25)]
        return f"inline constexpr int {name}[] = {{\n" + ",\n".join(lines) + "\n};\n"

    (NATIVE / "companion_catalog.h").write_text(
        "// Generated by Server/server/content/monster-companions/production.py.\n"
        "#pragma once\n\nnamespace monster_companion_native {\n"
        f"inline constexpr int BaseItem = {BASE_ITEM};\ninline constexpr int BaseSpecies = {BASE_CRE};\n"
        f"inline constexpr int BaseMonster = {BASE_MONSTER};\n"
        f"inline constexpr int EnsureRequest = {ENSURE};\ninline constexpr int CommandRequest = {COMMAND};\n"
        f"inline constexpr int AttackRoot = {ATTACK_ROOT};\ninline constexpr int AttackStride = {ATTACK_STRIDE};\n"
        f"inline constexpr int HpConstant = {COMBAT_BALANCE['hp']['constant']};\n"
        f"inline constexpr int HpPerLevelSquared = {COMBAT_BALANCE['hp']['per_level_squared']};\n"
        f"inline constexpr int HpLevelCap = {COMBAT_BALANCE['hp']['max_level']};\n"
        + slot_table("NormalSlot", normal_slots) + slot_table("OverSlot", over_slots)
        + "struct Profile { int hp, attack, physicalDefense, magicalDefense, element, stage, resistance[4];\n"
          "    const wchar_t *automatic, *normal, *normalDetail, *over, *overDetail; };\n"
          "inline constexpr Profile Profiles[] = {\n"
        + "".join("    {" + ", ".join(map(str, stats[:-1])) + ", {"
                  + ", ".join(map(str, stats[-1])) + "}, "
                  + ", ".join("L" + json.dumps(name, ensure_ascii=False) for name in names) + "},\n"
                  for stats, *names in profiles)
        + "};\n}\n", encoding="utf-8")
    if not companions_only:
        (NATIVE / "artifact_catalog.h").write_text(render_native(gear_rows, tactic_pieces), encoding="utf-8")
        write_gear_sets()
    info = dict(report, artifacts=len(artifacts), role_equipment=len(role_rows), forms=len(forms), edges=sum(map(len, cfg["edges"].values())), mobs=len(mobs), objects=len(objects),
                native_skill_counts=dict(Counter(int(a >= 0) + int(b >= 0) for a, b in zip(normal_slots, over_slots))))
    (work / "production-report.json").write_text(json.dumps(info, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    rows = stage_changes(work, changed)
    print(json.dumps(dict(info, changed=len(rows)), ensure_ascii=False))


def write_gear_sets():
    (NATIVE / "gear_sets.h").write_text(render_sets(), encoding="utf-8")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("work", type=Path)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--egg-only", action="store_true")
    mode.add_argument("--motions-only", action="store_true")
    mode.add_argument("--companions-only", action="store_true")
    mode.add_argument("--gear-sets-only", action="store_true")
    args = parser.parse_args()
    if args.gear_sets_only:
        write_gear_sets()
        print(f"Generated {len(LOADOUT['sets'])} monster companion equipment sets.")
    else:
        stage(args.work, args.egg_only, args.motions_only, args.companions_only)
