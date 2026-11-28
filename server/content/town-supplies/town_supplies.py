"""Project Seria and Kanna's supply shelves."""

import argparse
from pathlib import Path
import re
import sys

HERE = Path(__file__).resolve().parent
SCRIPT = HERE.parents[3] / "script"
SERIA = "itemshop/(r)equipmentshop7.shp"
RARE_AVATAR_OPTION_BOX = 2660452
RARE_AVATAR_OPTION_PATH = "stackable/cash/avatar_optionchange1.stk"
KANNA = "itemshop/84_kanna.shp"
REMOVED_SERIA = {590722509, 590015555, 590712499, 590004535, 10149519, 1106, 1107, 1108, 1112, 1113, 1114}
STACKABLE_LIST = "list/stackable.lst"
LEGACY_POTIONS = range(199990110, 199990118)
KANNA_POTION_IDS = set(range(1106, 1118)) | set(LEGACY_POTIONS)
POTION_TIERS = (
    (0, "lowest", 0, 15, 100, 15000),
    (1, "low", 1, 30, 500, 30000),
    (2, "intermediate", 2, 50, 1000, 60000),
    (5, "special", 6, 100, 10000, 120000),
)
POTIONS = {
    1106 + group * 6 + offset: (
        f"stackable/ptn_{resource}{suffix}.stk", resource, rarity, amount, price, cooldown,
    )
    for group, resource in enumerate(("hp", "mp"))
    for offset, suffix, rarity, amount, price, cooldown in POTION_TIERS
}
ITEM = re.compile(r"(?ms)^\[item\]\n\t(\d+)\n\[index\]\n\t(\d+)\n.*?^\[/item\]\n")


def read(path):
    return (SCRIPT / path).read_text(encoding="utf-8-sig")


def row(slot, ident):
    return f"[item]\n\t{slot}\n[index]\n\t{ident}\n[/item]\n"


def replace_field(text, key, body):
    pattern = re.compile(rf"(?m)^\[{key}\]\n(?:\t[^\n]*\n)+")
    text, count = pattern.subn(lambda _: f"[{key}]\n\t{body}\n", text)
    if count != 1:
        raise ValueError(f"Unexpected [{key}] field count: {count}")
    return text


def potion_updates():
    updates = {}
    for path, resource, rarity, amount, price, cooldown in POTIONS.values():
        text = replace_field(read(path), "rarity", rarity)
        text = replace_field(text, "price", price)
        text = replace_field(text, "cool time", cooldown)
        text = replace_field(text, "cooltime group", 1)
        updates[path] = replace_field(text, f"{resource} recovery", f"%\n\t{amount}\t1000\n\tmyself")

    registry = read(STACKABLE_LIST)
    for index, (legacy_id, (path, resource, *_)) in enumerate(zip(LEGACY_POTIONS, POTIONS.values(), strict=True)):
        retired = f"stackable/titlevending/{resource}_{index % len(POTION_TIERS) + 1}.stk"
        entries = list(re.finditer(rf"(?m)^(\t{legacy_id}\n\t)(\S+)$", registry))
        if len(entries) > 1 or (entries and entries[0][2] not in (retired, path)):
            raise ValueError(f"Unexpected legacy potion registration: {legacy_id}")
        if entries:
            match = entries[0]
            registry = registry[:match.start(2)] + path + registry[match.end(2):]
        if (SCRIPT / retired).is_file():
            updates[retired] = "#PVF_File\n[disable random drop]\n"
    if registry != read(STACKABLE_LIST):
        updates[STACKABLE_LIST] = registry
    return updates


def gold_item(path, price, name=None, explain=None):
    text = re.sub(r"(?ms)^\[need material\]\n.*?^\[/need material\]\n", "", read(path))
    if re.search(r"(?m)^\[price\]$", text):
        text = replace_field(text, "price", price)
    else:
        text = text.replace("[cool time]\n" if "[cool time]\n" in text else "[icon]\n",
                            f"[price]\n\t{price}\n" + ("[cool time]\n" if "[cool time]\n" in text else "[icon]\n"), 1)
    if name:
        text = replace_field(text, "name", f"`{name}`")
    if explain:
        text = replace_field(text, "explain", f"`{explain}`")
    return text


def plan():
    updates = potion_updates()
    text = read(SERIA)
    existing = {int(m[2]): int(m[1]) for m in ITEM.finditer(text)}
    if existing.get(10404648) != 4 or existing.get(1) != 20:
        raise ValueError("Unexpected Seria shop layout")
    if any(int(m[1]) == 23 and int(m[2]) != RARE_AVATAR_OPTION_BOX for m in ITEM.finditer(text)):
        raise ValueError("Seria's avatar option box shelf is occupied")
    text = ITEM.sub(lambda m: "" if int(m[2]) in REMOVED_SERIA | {15, 25, RARE_AVATAR_OPTION_BOX} else m[0], text)
    text = text.replace(row(4, 10404648), row(4, 10404648) + row(21, 15) + row(22, 25) + row(23, RARE_AVATAR_OPTION_BOX), 1)
    updates[SERIA] = text
    text = read(KANNA)
    text = ITEM.sub(lambda m: "" if int(m[2]) in KANNA_POTION_IDS else m[0], text)
    marker = row(1559, 199990119)
    if text.count(marker) != 1:
        raise ValueError("Expected Kanna's existing title selection box")
    slots = range(1551, 1559)
    updates[KANNA] = text.replace(marker, "".join(row(s, t) for s, t in zip(slots, POTIONS, strict=True)) + marker)
    updates["stackable/cash/creature/rename_card.stk"] = gold_item(
        "stackable/cash/creature/rename_card.stk", 100, "宠物改名卡",
        "使用后， 可以更改出战宠物的名字。 输入“没有名字”时， 恢复宠物的默认名字。")
    updates["stackable/cash/box_kaleido.stk"] = gold_item("stackable/cash/box_kaleido.stk", 100000)
    updates[RARE_AVATAR_OPTION_PATH] = gold_item(RARE_AVATAR_OPTION_PATH, 10000)
    updates["stackable/10404001/10404648.stk"] = gold_item(
        "stackable/10404001/10404648.stk", 1000000,
        explain="使用后， 将装备的品级调整至最上级（100%）。\\n无法用于称号。")
    return {path: data.encode("utf-8") for path, data in updates.items()}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("work", type=Path)
    args = parser.parse_args()
    sys.path.insert(0, str(HERE.parent / "pet-overhaul"))
    from apply import stage_changes
    args.work.mkdir(parents=True, exist_ok=True)
    stage_changes(args.work, plan())
