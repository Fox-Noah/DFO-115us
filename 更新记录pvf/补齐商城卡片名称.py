"""从 Pvf110.Cli batch-json-records 的回读结果生成商城名称表写回条目。"""

import argparse
from collections import Counter
from hashlib import sha256
from itertools import groupby
import json
from pathlib import Path
from struct import pack


CATALOG = "etc/(r)cerashop.etc"
FILTER = "etc/cerashopfilter.dat"
FILTER_TAG = "[cera shop item info]"
ROW_FORMATS = {
    "[avatar]": (14, None),
    "[dont trade avatar]": (14, None),
    "[avatar dye]": (14, 8),
    "[item event]": (14, 8),
    "[item]": (14, 8),
    "[item second]": (14, 8),
    "[item mod or ext]": (14, 8),
    "[item period or contract]": (14, 8),
    "[item etc]": (14, 8),
    "[creature]": (14, 8),
    "[package related]": (14, 8),
    "[package]": (13, 7),
}


def cell_bytes(cells):
    return b"".join(pack("<Bi", cell["type"], cell["value"]) for cell in cells)


def repair(records):
    catalog = records[CATALOG]["cells"]
    names = records[FILTER]["cells"]
    if (names[0].get("text"), names[-1].get("text"), (len(names) - 2) % 4) != (
        FILTER_TAG, "[/cera shop item info]", 0
    ):
        raise ValueError("商城名称表段落结构异常")
    if sha256(cell_bytes(names)).hexdigest() != records[FILTER]["body_sha256"]:
        raise ValueError("名称表回读单元无法重建原始条目")
    keys = {}
    for i in range(1, len(names) - 1, 4):
        sku, template, title, alias = names[i:i + 4]
        key = (sku["value"], template["value"])
        if [c["type"] for c in (sku, template, title, alias)] != [0, 0, 6, 6]:
            raise ValueError(f"名称表记录类型异常 {key}")
        if key in keys:
            raise ValueError(f"名称表重复键 {key}")
        keys[key] = i

    updates = Counter()
    additions = []
    seen = set()
    section = ""
    for is_tag, cells in groupby(catalog, key=lambda cell: cell["type"] == 3):
        if is_tag:
            for tag in cells:
                section = tag["text"]
            continue
        if section not in ROW_FORMATS:
            continue
        width, title_index = ROW_FORMATS[section]
        rows = list(cells)
        if len(rows) % width:
            raise ValueError(f"商城商品行宽异常 {section}")
        for i in range(0, len(rows), width):
            row = rows[i:i + width]
            if [cell["type"] for cell in row[:2]] != [0, 0]:
                raise ValueError(f"商城商品键类型异常 {section}")
            key = (row[0]["value"], row[1]["value"])
            if key in seen:
                raise ValueError(f"商城目录重复键 {key}")
            seen.add(key)
            offset = keys.get(key)
            if offset is not None and names[offset + 2].get("text", "").strip():
                continue
            if title_index is None:
                raise ValueError(f"商品缺少现有名称 {key}")
            title = row[title_index]
            if title["type"] != 6 or not title.get("text", "").strip():
                raise ValueError(f"商城商品行缺少有效名称 {key}")
            if offset is None:
                additions.extend((row[0], row[1], title, title))
            else:
                names[offset + 2] = title
            updates[section] += 1
    if not seen:
        raise ValueError("商城目录里没有可验证的商品")
    return cell_bytes(names[:-1] + additions + names[-1:]), len(seen), updates


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("records", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    with args.records.open(encoding="utf-8-sig") as source:
        records = {row["path"]: row for row in map(json.loads, source)}
    body, count, updates = repair(records)
    args.output.write_bytes(body)
    print(json.dumps({
        "catalog_keys": count,
        "updates": dict(updates),
        "updated": sum(updates.values()),
        "body_sha256": sha256(body).hexdigest(),
    }, ensure_ascii=False))


if __name__ == "__main__":
    main()
