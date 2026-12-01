"""Select independently movable, simple monster references for companion production."""

from collections import Counter, defaultdict
from functools import lru_cache
from pathlib import PurePosixPath
import re

from compile_design import ROOT, SCRIPT, field, load, read, registry


TRIBES = {
    "goblin": "adventure", "beast": "beast", "natural beast": "beast",
    "devildom beast": "beast", "dragon": "dragon", "machine": "machine",
    "insect": "beast", "plant": "forest", "marine organism": "lotus",
    "spirit": "spirit", "organic": "beast", "undead": "spirit",
    "devil": "spirit", "hybrid": "beast", "unnaturals": "spirit",
}
TAGS = frozenset({"adventure", *TRIBES.values(), "frost", "flame"})
MOBILE = re.compile(r"\b(?:move|walk|run|fly|dash|walkin|rolling|jump|hover|movement)", re.I)
SPECIAL = re.compile(
    r"(?:^|[/_])(?:bigmonster|training|tutorial|event|dummy|object|gimmick|trap)(?:[/_]|\d|\.)"
    r"|lotus_ghost|/lotus/|/roters/|/new_roters|/skasa|/scasa|towerof|colosseum|monsterwar",
    re.I,
)
UNSAFE = re.compile(
    r"^\[(?:fixed height|hp share monster group|"
    r"summon action|hit summon|force .*state|breakable.*)\]",
    re.I | re.M,
)
SCRIPTED_ATTACK = re.compile(
    r"^\[(?:SUMMON MONSTER|SUMMON APC|CHANGE MAP|CHANGE TEAM|SET HP|SET MONSTER LEVEL|"
    r"SET UNBEATABLE|INSTANT KILL|REPLACE MONSTER|CINEMATIC|FORCE KILL|HIT EVENT)\]", re.I | re.M,
)
HUMANOID = {"human", "unnatural human", "elf", "angel", "god"}


def block(text, key):
    match = re.search(rf"(?ims)^\[{re.escape(key)}\][ \t]*\n(.*?)^\[/{re.escape(key)}\][ \t]*$", text)
    return match[1] if match else ""


def path_value(parent, value):
    if not value or value.startswith("["):
        return None
    value = value.strip("`").strip().replace("\\", "/").lower()
    if value.startswith("/") or ":" in value:
        return None
    parts = list(PurePosixPath(parent).parts)
    for segment in value.split("/"):
        if segment == "..":
            if not parts:
                return None
            parts.pop()
        elif segment and segment != ".":
            parts.append(segment)
    result = "/".join(parts)
    return result if (SCRIPT / result).is_file() else None


@lru_cache(maxsize=16384)
def animation(path):
    source = read(SCRIPT / path)
    atlas = block(source, "IMAGE PATH").split()
    frames = re.findall(r"(?im)^\[FRAME(\d+)\]\s*$", source)
    if not atlas or not frames or len(frames) > 128:
        return None
    if not re.search(r"(?im)^\[IMAGE EX\]\s*\n\s*\d+\s+\d+", source):
        return None
    image = tuple(v.lower().replace("\\", "/") for v in atlas)
    cells = tuple(re.findall(r"(?im)^\[IMAGE EX\]\s*\n\s*(\d+)[ \t]+(\d+)", source)[:5])
    hits = re.findall(r"(?ims)^\[FRAME(\d+)\]((?:(?!^\[FRAME\d+\]).)*?^\[ATTACK BOX\])", source)
    return image, cells, int(frames[-1]), int(hits[0][0]) if hits else None


@lru_cache(maxsize=16384)
def motion(path, combat):
    if path.endswith(".ani"):
        ani = path
        layers = ()
    elif path.endswith(".act"):
        source = read(SCRIPT / path)
        if combat and SCRIPTED_ATTACK.search(source):
            return None
        part = block(source, "MOTION")
        directory = PurePosixPath(path).parent
        ani = path_value(directory, field(part, "BASE ANI"))
        if not ani:
            return None
        layers = []
        lines = [line.strip() for line in block(part, "SUB ANI").splitlines() if line.strip()]
        if len(lines) % 2:
            return None
        for index in range(0, len(lines), 2):
            resource = path_value(directory, lines[index])
            if not resource or not animation(resource) or not re.fullmatch(r"-?\d+\s+-?\d+", lines[index + 1]):
                return None
            layers.append((resource, lines[index + 1]))
    else:
        return None
    data = animation(ani)
    if not data:
        return None
    images, cells, end, hit = data
    if combat and end < 1:
        return None
    return {"ani": ani, "layers": layers, "atlas": images, "cells": cells, "end": end,
            "hit": hit if hit is not None else (end + 1) // 2}


def theme_for(path, name, tribes):
    identity = path + " " + name
    if re.search(r"frost|ice_|icetiger|snow|cold|冰|寒霜|霜雪", identity, re.I):
        return "frost"
    if re.search(r"fire|flame|burning|lava|火焰|烈焰|熔岩", identity, re.I):
        return "flame"
    if re.search(r"tentacle|behemoth|章鱼|触手", identity, re.I):
        return "lotus"
    return next((TRIBES[tribe] for tribe in TRIBES if tribe in tribes), "adventure")


def inspect(template, path, source, forced):
    if SPECIAL.search(path) or UNSAFE.search(source):
        return None
    tribes = set(re.findall(r"\[([^\]]+)\]", block(source, "tribe")))
    if not forced and (tribes & HUMANOID or not tribes & TRIBES.keys()):
        return None
    name = field(source, "name").strip("`").strip()
    if not name or len(name) > 25 or any(c in name for c in "<>\\\t") or re.search(r"无敌|机关|测试|自爆|炸弹桶|剧情|训练|幻影分身|残像|罗特斯|斯卡萨|巨型|燃烧炉", name):
        return None
    size = re.findall(r"\d+", field(source, "width"))
    if size and int(size[0]) > 100:
        return None
    directory = PurePosixPath(path).parent
    for key in ("proc action", "start action"):
        action_path = path_value(directory, field(source, key))
        if action_path and re.search(r"^\[(?:SET UNBEATABLE|CHANGE MAP|CHANGE TEAM|FORCE KILL|SET MONSTER GROUP|MAP OBJECT)\]", read(SCRIPT / action_path), re.I | re.M):
            return None
    waiting = path_value(directory, field(source, "waiting motion") or field(source, "waiting action"))
    moving = path_value(directory, field(source, "move motion") or field(source, "move action"))
    if not waiting or not moving or not MOBILE.search(PurePosixPath(moving).name):
        return None
    idle, move = motion(waiting, False), motion(moving, False)
    if not idle or not move:
        return None
    if any(SPECIAL.search(img) for img in idle["atlas"]):
        return None
    attacks = []
    actions = block(source, "attack motion") or block(source, "attack action") or block(source, "action list")
    for value in actions.split():
        path_attack = path_value(directory, value)
        if not path_attack:
            continue
        if re.search(r"stand|stay|wait|phase|die|death|move|summon|transform|camera|buff|defense|event|jumpstart", PurePosixPath(path_attack).stem, re.I):
            continue
        attack = motion(path_attack, True)
        if attack and all(a["ani"] != attack["ani"] for a in attacks):
            attacks.append(attack)
        if len(attacks) == (6 if "/headlessknight/" in path else 3):
            break
    if len(attacks) == 6:
        # Keep the basic cut, kick, whirl, and dash with the dashing whirl as the finisher.
        del attacks[4]
    if not attacks:
        return None
    theme = theme_for(path, name, tribes)
    if "summon" in path and not forced:
        return None
    moves = set(idle["atlas"]) | {m["atlas"][0] for m in attacks}
    if len(moves) > 12:
        return None
    rank = 2 if re.search(r"(?:[/_])boss(?:[/_]|\d)", path) else int(field(source, "is named monster") == "1")
    if path == "monster/headlessknight/headlessknight.mob":
        rank = 2
    return {"template": template, "reference": path, "name": name, "theme": theme, "rank": rank,
            "width": int(size[0]) if size else 36,
            "idle": idle, "move": move, "attacks": attacks, "ranged": "[range combat]" in source.lower(),
            "tribes": sorted(tribes & TRIBES.keys())}


def select(design, total):
    forced = {row["reference"]: ident for ident, row in design["forms"].items() if row.get("reference")}
    rows = dict(registry(SCRIPT / "list/monster.lst", "mob"))
    candidates, model, preferred, enemy_themes = defaultdict(list), {}, {}, {}
    for ident, path in sorted(rows.items()):
        path = re.sub(r"/+", "/", path.replace("\\", "/"))
        if SPECIAL.search(path) or not (SCRIPT / path).is_file():
            continue
        source = read(SCRIPT / path)
        tribes = set(re.findall(r"\[([^\]]+)\]", block(source, "tribe")))
        if tribes & TRIBES.keys() and not tribes & HUMANOID:
            enemy_themes[ident] = theme_for(path, field(source, "name"), tribes)
        row = inspect(ident, path, source, path in forced)
        if row is None:
            continue
        # The image atlas and actual idle frame indices collapse level variants,
        # quest copies and repeated registrations of the same appearance.
        key = (row["idle"]["atlas"], row["idle"]["cells"], tuple(row["idle"]["layers"]))
        row["appearance"] = key
        if path in forced:
            preferred[forced[path]] = row
        model.setdefault(key, row)
    reserved = {row["appearance"] for row in preferred.values()}
    for key, row in model.items():
        if key not in reserved:
            candidates[row["theme"]].append(row)
    quota = total - len(preferred)
    groups = {tag: sorted(values, key=lambda v: (not v["reference"].startswith("monster/"),
                                                 -len(v["attacks"]), v["template"]))
              for tag, values in candidates.items()}
    picked, names = [], {row["name"] for row in preferred.values()}
    while len(picked) < quota and groups:
        for tag in tuple(sorted(groups)):
            group = groups[tag]
            while group and group[0]["name"] in names:
                group.pop(0)
            if not group:
                del groups[tag]
                continue
            if len(picked) < quota:
                row = group.pop(0)
                names.add(row["name"])
                picked.append(row)
    if len(picked) != quota:
        raise ValueError(f"Only {len(picked)+len(preferred)} distinct movable basic forms passed screening")
    for key, row in preferred.items():
        row["design"] = key
        row["name"] = design["forms"][key]["name"]
    result = list(preferred.values()) + picked
    reviewed = {row["template"]: row for row in load(
        ROOT / "Server/server/content/monster-companions/roster.lock.json")["forms"]}
    for row in result:
        previous = reviewed.get(row["template"], {})
        review = previous.get("combat_review", {})
        if review.get("version") != 1 or any(
                row[key] != previous.get(key) for key in ("reference", "attacks")):
            raise ValueError(f"Review actual companion combat before assigning a stage: {row['template']} {row['name']}")
        row["stage"] = previous["stage"]
        row["combat_review"] = dict(review)
    return result, enemy_themes, {"candidates": len(model), "theme_counts": dict(Counter(x["theme"] for x in result)),
                                  "stage_counts": dict(Counter(x["stage"] for x in result)),
                                  "unavailable_designed_forms": sorted(forced.values() - preferred.keys())}
