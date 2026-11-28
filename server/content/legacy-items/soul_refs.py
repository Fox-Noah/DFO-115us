"""Unify quality-soul references in the editable script data, not archive identities.

Requires the reviewed numeric-reference candidate list.  Emits an explicit packing
manifest; archive packing and server migration are separate owners.  Existing
shop recipes keep their cost definitions, including the two epic-soul recipes.
"""
from __future__ import annotations

import argparse
import collections
import hashlib
import json
from pathlib import Path
import re
import zipfile


ALIASES = {10361512: 10099773, 10361513: 10099774,
           10361514: 10099775, 10361515: 10158124}
DEFINITIONS = {
    10361512: ("stackable/10361001/10361512.stk", "stackable/10099001/10099773.stk"),
    10361513: ("stackable/10361001/10361513.stk", "stackable/10099001/10099774.stk"),
    10361514: ("stackable/10361001/10361514.stk", "stackable/10099001/10099775.stk"),
    10361515: ("stackable/10361001/10361515.stk", "stackable/10158001/10158124.stk"),
}
# These rows declare the legacy alias identities and must remain addressable.
IDENTITIES = {"list/stackable_indexhash.etc", "list/stackable.lst",
              "etc/itemdictionary/(r)stackabledictionary.etc"}
STK_TAGS = {"[etc]": "box_reward", "[input item]": "recipe_cost",
            "[lottery use material]": "lottery_cost", "[need material]": "exchange_cost",
            "[booster material]": "box_opening_cost", "[int data]": "lottery_reward",
            "[stackable]": "selection_box_reward"}
OTHER_TAGS = {
    "etc/dungeondroptablebygroup.etc": {"[drop item]": "dungeon_reward"},
    "etc/disjoint.etc": {
        "[additional result expand]": "disassembly_reward",
        "[additional result expand by ban tradable option]": "disassembly_reward",
        "[output index]": "disassembly_reward"},
    "etc/checkdropitem.etc": {"[check drop index]": "drop_inspection"},
    "etc/cargotransportstone.etc": {"[cargo transport stone ops index]": "transfer_cost"},
    "clientonly/resultitemorder.co": {"[disjoint result order]": "disassembly_display_order"},
}
ID_RE = re.compile(r"(?<!\d)(?:10361512|10361513|10361514|10361515)(?!\d)")
NUMERIC_RE = re.compile(r"\s*-?\d+(?:\s+-?\d+)*\s*\Z")


def digest(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def field(text: str, tag: str) -> str:
    m = re.search(r"(?ms)^\[" + re.escape(tag) + r"\]\r?\n(.*?)(?=^\[|\Z)", text)
    if not m:
        raise ValueError(f"missing [{tag}]")
    return m[1]


def replace_field(text: str, tag: str, value: str) -> str:
    pattern = re.compile(r"(?ms)(^\[" + re.escape(tag) + r"\]\r?\n)(.*?)(?=^\[|\Z)")
    result, n = pattern.subn(lambda m: m[1] + value, text)
    if n != 1:
        raise ValueError(f"expected one [{tag}], found {n}")
    return result


def unified_description(old: str, new: str) -> str:
    """Union the existing uses; remove only the retired generation distinction."""
    sections: dict[str, list[str]] = {}
    for source in (old, new):
        content = field(source, "detail explain for stackable").strip().strip("`")
        content = re.sub(r"[（(]旧[）)](?=(?:稀有|神器|传说|史诗)灵魂)", "", content)
        content = content.replace("110级及以下", "").replace("115级及以上", "")
        current = None
        for line in content.split(r"\n"):
            line = line.strip()
            if not line:
                continue
            if line.startswith("<"):
                current = line
                sections.setdefault(current, [])
            elif current is not None and line not in sections[current]:
                sections[current].append(line)
            else:
                if current is None:
                    raise ValueError("unexpected soul description format")
    uses = sections.get("<主要用途>", [])
    if "- 装备跨界/封装" in uses and "- 装备跨界" in uses:
        uses.remove("- 装备跨界")
    if "- 装备跨界" in uses and "- 史诗装备跨界" in uses:
        uses.remove("- 史诗装备跨界")
    sources = sections.get("<主要获得途径>", [])
    for line in sources[:]:
        if line.startswith("- 分解"):
            equipment = line.removeprefix("- 分解")
            if any(s.startswith("- " + equipment) and "分解" in s for s in sources):
                sources.remove(line)
    joined = r"\n\n".join(r"\n".join([title, *lines]) for title, lines in sections.items())
    newline = "\r\n" if "\r\n" in old else "\n"
    return "\t`" + joined + "`" + newline


def numeric_references(relative: str, text: str) -> tuple[str, list[dict]]:
    if relative in IDENTITIES:
        return text, []
    allowed = STK_TAGS if relative.startswith("stackable/") else OTHER_TAGS.get(relative, {})
    tag = ""
    edits = []
    lines = text.splitlines(keepends=True)
    for i, line in enumerate(lines):
        stripped = line.strip()
        if stripped.startswith("["):
            tag = stripped
        if not ID_RE.search(line):
            continue
        if tag not in allowed or not NUMERIC_RE.fullmatch(line):
            raise ValueError(f"unreviewed reference {relative}:{i + 1} {tag}: {line.strip()}")
        replaced = ID_RE.sub(lambda m: str(ALIASES[int(m[0])]), line)
        removed_duplicates = 0
        # This is an ID set, not an item/count vector.  Legendary was already
        # present; folding its alias must not add a second inspection entry.
        if relative == "etc/checkdropitem.etc" and tag == "[check drop index]":
            values = replaced.split()
            seen_souls = set()
            unique = []
            for value in values:
                if int(value) in ALIASES.values():
                    if value in seen_souls:
                        removed_duplicates += 1
                        continue
                    seen_souls.add(value)
                unique.append(value)
            if removed_duplicates:
                ending = "\r\n" if line.endswith("\r\n") else "\n"
                replaced = "\t" + "\t".join(unique) + ending
        edits.append({"line": i + 1, "tag": tag, "category": allowed[tag],
                      "references": len(ID_RE.findall(line)),
                      "deduplicated_ids": removed_duplicates})
        lines[i] = replaced
    return "".join(lines), edits


def run(root: Path, candidates: Path, output: Path, apply: bool) -> dict:
    script = root / "script"
    output.mkdir(parents=True, exist_ok=True)
    paths = set()
    for raw in candidates.read_text(encoding="utf-8-sig").splitlines():
        if raw.strip():
            p = Path(raw.strip())
            paths.add(p.relative_to(script).as_posix() if p.is_absolute() else p.as_posix())
    paths.add("clientonly/resultitemorder.co")
    for pair in DEFINITIONS.values():
        paths.update(pair)
    originals = {p: (script / p).read_bytes() for p in sorted(paths)}
    texts = {p: raw.decode("utf-8-sig") for p, raw in originals.items()}
    planned = {}
    details = {}
    for p, text in texts.items():
        revised, refs = numeric_references(p, text)
        planned[p] = revised
        details[p] = {"reference_edits": refs}
    for alias, (alias_path, canonical_path) in DEFINITIONS.items():
        icon = field(texts[canonical_path], "icon")
        planned[alias_path] = replace_field(planned[alias_path], "icon", icon)
        description = unified_description(texts[canonical_path], texts[alias_path])
        for p in (alias_path, canonical_path):
            planned[p] = replace_field(planned[p], "detail explain for stackable", description)
            details[p]["unified_description"] = True
        details[alias_path]["canonical_icon_source"] = canonical_path
    changes = {}
    for p, text in planned.items():
        encoded = text.encode("utf-8")
        if originals[p].startswith(b"\xef\xbb\xbf"):
            encoded = b"\xef\xbb\xbf" + encoded
        if encoded != originals[p]:
            changes[p] = encoded
    report = {
        "mode": "apply" if apply else "audit",
        "aliases": ALIASES,
        "inspected_files": len(paths),
        "changed_files": len(changes),
        "numeric_references": sum(e["references"] for p in details.values() for e in p["reference_edits"]),
        "reference_categories": dict(collections.Counter(
            e["category"] for p in details.values() for e in p["reference_edits"])),
        "preserved_identity_files": sorted(paths & IDENTITIES),
        "changes": [{"path": p, "before_sha256": digest(originals[p]),
                     "after_sha256": digest(raw), **details[p]} for p, raw in changes.items()],
    }
    if apply and changes:
        recovery = output / "before-text.zip"
        if recovery.exists():
            raise ValueError("existing recovery archive: inspect prior application instead of overwriting")
        with zipfile.ZipFile(recovery, "x", zipfile.ZIP_DEFLATED) as archive:
            for p in changes:
                archive.writestr(p, originals[p])
        for p in changes:
            if (script / p).read_bytes() != originals[p]:
                raise ValueError(f"concurrent modification before write: {p}")
        for p, raw in changes.items():
            (script / p).write_bytes(raw)
        report["recovery_bytes"] = recovery.stat().st_size
        (output / "paths.txt").write_text("\n".join(changes) + "\n", encoding="utf-8")
    (output / ("apply.json" if apply else "audit.json")).write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    return report


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, required=True)
    parser.add_argument("--candidates", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    report = run(args.root, args.candidates, args.out, args.apply)
    print(json.dumps({k: v for k, v in report.items() if k != "changes"}, ensure_ascii=False, indent=2))
