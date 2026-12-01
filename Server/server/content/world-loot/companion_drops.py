"""Globally available companion loadouts, intentionally absent from the preview."""
import json
from pathlib import Path

CONTENT = Path(__file__).resolve().parent.parent
POLICY_PATH = "etc/localworldequipment.cos"


def companion_artifacts():
    scope = CONTENT / "pet-overhaul/scope.json"
    return [gear for gear in json.loads(scope.read_text(encoding="utf-8-sig"))["gear"] if gear["name"].strip()]


def companion_drop_rows(artifacts):
    loadout = json.loads((CONTENT / "monster-companions/loadout.json").read_text(encoding="utf-8-sig"))
    rows = [(gear["id"], gear["rarity"], 12) for gear in artifacts]
    rows.extend((loadout[key]["id"], 4, kind) for key, kind in (("support", 9), ("stone", 10)))
    return sorted(rows)


def add_companion_drops(policy, rows):
    ids = {ident for ident, _, _ in rows}
    if len(ids) != len(rows):
        raise ValueError("Duplicate companion drop identity")
    if any(ids.intersection(dungeon["items"]) for dungeon in policy["dungeons"]):
        raise ValueError("Companion loot belongs only to the global pool")
    policy["equipment"] = [row for row in policy["equipment"] if row["id"] not in ids]
    policy["equipment"].extend(dict(id=ident, rarity=rarity, level=1, kind=kind, themes=0, set=0,
                                    common=rarity <= 1, **{"global": True}) for ident, rarity, kind in rows)


def render_current_pool(original, artifacts):
    prefix, body, suffix = original.split("`", 2)
    policy = json.loads(body)
    add_companion_drops(policy, companion_drop_rows(artifacts))
    return (prefix + "`" + json.dumps(policy, ensure_ascii=False, separators=(",", ":")) + "`" + suffix).encode("utf-8-sig")
