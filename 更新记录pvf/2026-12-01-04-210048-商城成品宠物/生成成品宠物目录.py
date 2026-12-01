"""用现役 PVF 的定向回读生成商城宠物目录、名称表与审计清单。"""

import argparse
from collections import Counter
import json
import posixpath
from pathlib import Path
import re
from struct import pack


CATALOG = "etc/(r)cerashop.etc"
FILTER = "etc/cerashopfilter.dat"
MOTIONS = {
    "[basic motion]", "[walk motion]", "[run motion]", "[skill motion]",
    "[over skill motion]", "[response motion]", "[random motion]", "[etc motion]",
    "[basic over effect]", "[basic under effect]", "[walk over effect]",
    "[walk under effect]", "[run over effect]", "[run under effect]",
}
SUPPLY_TEMPLATES = {24, 25}
PET_SECTION = "[creature]"
DELISTED_PET_TEMPLATES = range(65081, 65535)
IMAGE_MOVES = {
    "contents/2024/aeternarenew/monster/normal/darkforest_violent_plant/darkforest_violent_plant.img":
        "monster/gcontents/210128_ilrustrea/normal/darkforest_violent_plant/darkforest_violent_plant.img",
    "creature/dfo/2022/0531_dnf/warrior.img":
        "creature/dfo/2022/0531/dnf_duel/warrior.img",
    "creature/chn_2021_arad_explorer_s6/chn_2021_arad_explorer_s6.img":
        "creature/22_awards/chn_2021_arad_explorer_s6.img",
}
MISSING_IMAGES = {
    "creature/chn_2021_snowmage/mage_rare_glommy_01_idle.img",
    "creature/chn_2021_snowmage/mage_rare_glommy_02_walk.img",
    "creature/chn_2021_snowmage/mage_rare_glommy_03_dance.img",
    "creature/chn_2024_herofight/1205_herofight_fmk_i.img",
    "creature/sd_qlipha/sd_qlipha_idle.img",
    "creature/sd_qlipha/sd_qlipha_move.img",
    "creature/sd_qlipha/sd_qlipha_random.img",
}


def records(work, filename):
    with (work / filename).open(encoding="utf-8-sig") as source:
        return {row["path"]: row.get("cells") for row in map(json.loads, source)}


def sections(cells):
    fields = {}
    for cell in cells:
        if cell["type"] == 3:
            group = fields.setdefault(cell["text"], [])
        elif fields:
            group.append(cell)
    return fields


def first(fields, key, value):
    return next(iter(fields.get(key, ())), {}).get(value)


def norm(path):
    return posixpath.normpath(path.replace(chr(92), "/").lower()).lstrip("/")


def index(cells):
    return {key["value"]: norm(path["text"]) for key, path in zip(cells[::2], cells[1::2], strict=True)}


def images(cells):
    refs = []
    paths = []
    for field, values in sections(cells).items():
        if field == "[IMAGE PATH]":
            paths = [norm(c["text"]) for c in values if c.get("text", "").lower().endswith(".img")]
        elif field == "[IMAGE EX]":
            for image, frame in zip(values[::2], values[1::2]):
                if image["type"] == frame["type"] == 0 and 0 <= image["value"] < len(paths) and frame["value"] >= 0:
                    refs.append((paths[image["value"]], frame["value"]))
        elif field == "[IMAGE]":
            for image, frame in zip(values[::2], values[1::2]):
                if image.get("text", "").lower().endswith(".img") and frame["type"] == 0 and frame["value"] >= 0:
                    refs.append((norm(image["text"]), frame["value"]))
    return tuple(refs)


def pet_visual(cre_path, cells, animation_images, corrected):
    fields = sections(cells)
    signature = []
    for slot in sorted(MOTIONS):
        refs = set()
        for cell in fields.get(slot, ()):
            ref = cell.get("text", "")
            if ref.lower().endswith(".ani"):
                ref = corrected.get(ref, ref)
                local = norm(posixpath.join(posixpath.dirname(cre_path), ref))
                frames = animation_images.get(local) or animation_images.get(norm(ref))
                if frames:
                    refs.add(frames)
        if slot == "[basic motion]" and not refs:
            return None
        signature.append(tuple(sorted(refs)))
    return tuple(signature)


def visible_name(value, item):
    value = (value or "").strip()
    if not re.search(r"[\w]", value) or re.match(r"(?i)^name_?\d+$|^\(*后续确认|^未命名$", value) or "\ufffd" in value:
        return f"name_{item}", False
    if any(char in value for char in "\t\r\n"):
        raise ValueError(f"宠物名称含控制字符 {item}")
    return value, True


def text_output(path, body):
    path.write_text(body, encoding="utf-8", newline="\n")


def generate(work, plan_only=False):
    base = records(work, "base.jsonl")
    equipment = records(work, "equ.jsonl")
    creatures = records(work, "cre.jsonl")
    animation_records = {}
    for filename in ("ani.jsonl", "extra.jsonl", "more.jsonl"):
        animation_records.update({path: cells for path, cells in records(work, filename).items() if cells is not None})
    image_corrections = {}
    for path, cells in animation_records.items():
        replacements = {}
        for cell in cells:
            image = cell.get("text", "")
            target = IMAGE_MOVES.get(norm(image))
            if target:
                replacements[image] = target
                cell["text"] = target
        if replacements:
            image_corrections[path] = replacements
    animations = {path: images(cells) for path, cells in animation_records.items()}
    corrections = {}
    for path, cells in creatures.items():
        if not (path.startswith("creature/dfo/2021/1207/") or "/2022/0712/danji/" in path):
            continue
        folder = posixpath.dirname(path)
        variant = posixpath.basename(folder)
        corrected = {}
        for cell in cells:
            ref = cell.get("text", "")
            raw = norm(ref)
            if not raw.endswith(".ani") or raw in animations or norm(posixpath.join(folder, raw)) in animations:
                continue
            if variant in {"ignis", "tenebris", "rumenus"} and raw.startswith("creature/dfo/2018/1106/aquajello/"):
                replacement = raw.replace("/aquajello/", f"/{variant}/")
                if replacement not in animations and "/effect/" in replacement:
                    replacement = replacement.replace("/effect/", "/animation/")
            elif variant in {"alonse", "elonse"} and raw.startswith(f"animation/{variant}/"):
                replacement = raw.replace(f"/{variant}/", "/", 1)
            else:
                continue
            if replacement in animations or norm(posixpath.join(folder, replacement)) in animations:
                corrected[ref] = replacement
        if corrected:
            corrections[path] = corrected
    equipment_index = index(base["list/equipment.lst"])
    species_index = index(base["list/creature.lst"])
    catalog = base[CATALOG]
    tags = {cell["text"]: i for i, cell in enumerate(catalog) if cell["type"] == 3}
    start, end = tags[PET_SECTION] + 1, tags["[/creature]"]
    old = catalog[start:end]
    if len(old) % 14 or not old:
        raise ValueError("现役宠物商品表行宽异常")
    slots = set()
    supplies = []
    old_pets = {}
    old_keys = set()
    equipment_fields = {path: sections(cells) for path, cells in equipment.items()}
    for n in range(0, len(old), 14):
        row = old[n:n + 14]
        sku, item = row[0]["value"], row[1]["value"]
        slots.add(sku)
        if item in SUPPLY_TEMPLATES:
            supplies.append(row)
            continue
        fields = equipment_fields[equipment_index[item]]
        subtype = first(fields, "[sub type]", "value")
        if first(fields, "[equipment type]", "text") != PET_SECTION or subtype not in (0, 1):
            raise ValueError(f"无法解释的历史宠物页条目 {sku}/{item}")
        target = first(fields, "[output index]", "value") if subtype == 1 else item
        old_pets[target] = row
        old_keys.add((sku, item))
    if {row[1]["value"] for row in supplies} != SUPPLY_TEMPLATES:
        raise ValueError("现役饲料或换名卡缺失")

    visuals = {}
    skipped = []
    groups = {}
    candidates = 0
    for item, path in equipment_index.items():
        fields = equipment_fields.get(path)
        if not fields or first(fields, "[equipment type]", "text") != PET_SECTION or first(fields, "[sub type]", "value") != 0:
            continue
        candidates += 1
        species = first(fields, "[creature species]", "value")
        cre = species_index.get(species)
        if cre not in creatures or creatures[cre] is None:
            skipped.append([item, species, "missing_species", path])
            continue
        if cre not in visuals:
            visuals[cre] = pet_visual(cre, creatures[cre], animations, corrections.get(cre, {}))
        signature = visuals[cre]
        if not signature:
            skipped.append([item, species, "missing_basic_motion", path])
            continue
        if any(image in MISSING_IMAGES for slot in signature for frames in slot for image, _ in frames):
            skipped.append([item, species, "missing_npk_image", path])
            continue
        name, has_name = visible_name(first(fields, "[name]", "text"), item)
        groups.setdefault(signature, []).append((item, species, name, has_name))

    used = {cell["value"] for cell in catalog if cell["type"] == 0}
    next_sku = 3310000
    products = []
    for group in sorted(groups.values(), key=lambda rows: min(row[0] for row in rows)):
        item, species, name, has_name = min(group, key=lambda row: (row[0] not in old_pets, not row[3], row[0]))
        if item in DELISTED_PET_TEMPLATES:
            skipped.extend([member, member_species, "delisted_pet_range", equipment_index[member]]
                           for member, member_species, _, _ in group)
            continue
        existing = old_pets.get(item)
        if existing:
            sku = existing[0]["value"]
            price = existing[5]["value"]
        else:
            while next_sku in used or next_sku in slots:
                next_sku += 1
            sku = next_sku
            price = 500
            slots.add(sku)
        products.append({"sku": sku, "item": item, "species": species, "title": name, "price": price,
                         "members": sorted(row[0] for row in group)})
    if not set(old_pets) <= {member for row in products for member in row["members"]}:
        raise ValueError("原商城宠物蛋存在无法解析的成品")
    if candidates != len(skipped) + sum(len(p["members"]) for p in products):
        raise ValueError("宠物覆盖审计不平")

    src = work / "shop-source" / "etc"
    stock = (src / "(r)cerashop.etc").read_text(encoding="utf-8-sig")
    begin = stock.index(PET_SECTION + "\n") + len(PET_SECTION) + 1
    finish = stock.index("[/creature]", begin)
    rows = []
    for product in products:
        rows.append(f'\t{product["sku"]}\t{product["item"]}\t1\t0\t0\t{product["price"]}\t0\t0\n'
                    f'\t{product["title"]}\n\t0\t0\t-1\n\t\n\t-1\n')
    for row in supplies:
        rows.append("\t" + "\t".join(str(cell["value"]) for cell in row[:8]) + "\n"
                    + "\t" + row[8]["text"] + "\n"
                    + "\t" + "\t".join(str(cell["value"]) for cell in row[9:12]) + "\n"
                    + "\t" + row[12]["text"] + "\n\t" + str(row[13]["value"]) + "\n")
    text_output(work / "catalog.txt", stock[:begin] + "".join(rows) + stock[finish:])

    audit = {"candidates": candidates, "listed": len(products), "supplies": len(supplies),
             "skipped": skipped, "products": products, "animation_corrections": corrections,
             "image_corrections": image_corrections,
             "replace_name_keys": sorted(old_keys)}
    text_output(work / "plan.json", json.dumps(audit, ensure_ascii=False, indent=2) + "\n")
    print("candidates", candidates, "listed", len(products), "supplies", len(supplies),
          "skipped", dict(Counter(item[2] for item in skipped)))
    if plan_only:
        return
    manifest = [(CATALOG, work / "catalog.txt")]
    for path, replacements in (corrections | image_corrections).items():
        source = work / "repair-source" / path
        output = work / "repaired" / path
        output.parent.mkdir(parents=True, exist_ok=True)
        body = source.read_text(encoding="utf-8-sig")
        for prior, replacement in replacements.items():
            if prior not in body:
                raise ValueError(f"生物脚本缺少已验证的源引用 {path}: {prior}")
            body = body.replace(prior, replacement)
        text_output(output, body)
        manifest.append((path, output))
    text_output(work / "shop-write.tsv", "".join(f"{path}\t{source.resolve()}\ttext\n" for path, source in manifest))


def write_filter(work):
    plan = json.loads((work / "plan.json").read_text(encoding="utf-8"))
    pending = {(r["sku"], r["item"]): r["title"] for r in plan["products"]}
    replaced = {tuple(key) for key in plan["replace_name_keys"]}
    old = records(work, "base.jsonl")[FILTER]
    catalog = records(work, "catalog-built.jsonl")[CATALOG]
    tags = {cell["text"]: i for i, cell in enumerate(catalog) if cell["type"] == 3}
    rows = catalog[tags[PET_SECTION] + 1:tags["[/creature]"]]
    appended = []
    for i in range(0, len(rows), 14):
        sku, template, *_ = rows[i:i + 14]
        key = (sku["value"], template["value"])
        if key not in pending:
            continue
        title = rows[i + 8]
        if title["type"] != 6 or title.get("text") != pending.pop(key):
            raise ValueError(f"商品名称回读不匹配 {key}")
        appended.extend((sku, template, title, title))
    if pending:
        raise ValueError(f"商品行缺失 {pending}")
    preserved = [old[0]]
    for i in range(1, len(old) - 1, 4):
        row = old[i:i + 4]
        if [c["type"] for c in row] != [0, 0, 6, 6]:
            raise ValueError("原名称表格式异常")
        if (row[0]["value"], row[1]["value"]) not in replaced:
            preserved.extend(row)
    output = work / "pet-names.dat"
    output.write_bytes(b"".join(pack("<Bi", c["type"], c["value"]) for c in preserved + appended + old[-1:]))
    text_output(work / "shop-filter.tsv", f"{FILTER}\t{output.resolve()}\traw\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("work", type=Path)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--filter", action="store_true")
    mode.add_argument("--plan", action="store_true")
    args = parser.parse_args()
    if args.filter:
        write_filter(args.work)
    else:
        generate(args.work, args.plan)
