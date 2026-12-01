"""Author registered cube-skill MP costs from an immutable current-value recipe."""
from pathlib import Path
from decimal import Decimal, ROUND_HALF_UP
from collections import Counter
import argparse
import json
import re
import sys
import zipfile

import skill_mp as source

ROOT = source.PROJECT_ROOT.resolve()
SCRIPT = ROOT / "script"
RECIPE = source.PACKAGE_ROOT / "data/cube_mp_20261112.json"
FACTOR = Decimal("0.8")
FIELDS = {"consume mp", "maintain mp"}


def registry(path, extension):
    return [(int(i), p.lower()) for i, p in re.findall(
        r"(?m)^\s*(\d+)\s*\n\s*(\S+\." + extension + r")",
        path.read_text("utf-8-sig"))]


def registered_paths():
    paths = set()
    for _, charpath in registry(SCRIPT / "list/character.lst", "chr"):
        stem = Path(charpath).stem
        listing = SCRIPT / "skill" / (stem + "skill.lst")
        if not listing.exists():
            listing = SCRIPT / "skill" / (stem + ".lst")
        paths.update("skill/" + p for _, p in registry(listing, "skl"))
    return sorted(paths)


def cube_cost(field, fields):
    # A nested reference describes another skill, so it must explicitly own its
    # cube consumption. A top-level cost may inherit the dungeon override.
    context = field.context_path
    local = [f for f in fields if f.name == "consume item"]
    if not context:
        dungeon = [f for f in local if len(f.context_path) == 1
                   and f.context_path[0][0] == "dungeon"]
        if dungeon:
            local = dungeon
        else:
            local = [f for f in local if not f.context_path]
    else:
        nearest = []
        for length in range(len(context), -1, -1):
            nearest = [f for f in local if f.context_path == context[:length]]
            if nearest or (length and context[length - 1][0] == "reference skill"):
                break
        local = nearest
    for item in local:
        if len(item.tokens) % 3:
            raise ValueError("Unexpected consume item tuple")
        values = item.values
        for i in range(0, len(values), 3):
            if values[i] == 3037 and max(values[i + 1:i + 3]) > 0:
                return True
    return False


def scaled(token):
    precision = len(token.split(".", 1)[1]) if "." in token else 0
    result = (Decimal(token) * FACTOR).quantize(
        Decimal(1).scaleb(-precision), rounding=ROUND_HALF_UP)
    return format(result, f".{precision}f")


def plan():
    if RECIPE.exists():
        raise FileExistsError("Existing recipe: use apply or restore")
    changes = []
    counts = Counter()
    for rel in registered_paths():
        counts["registered_files"] += 1
        text = (SCRIPT / rel).read_bytes().decode("utf-8-sig")
        fields = source.parse_fields(text)
        selected = []
        for field in fields:
            if field.name not in FIELDS or field.mode not in {"global", "dungeon"}:
                continue
            if not cube_cost(field, fields):
                continue
            if len(field.tokens) != 2 or min(field.values) < 0:
                raise ValueError("Invalid MP endpoints: " + rel)
            before = [t.group() for t in field.tokens]
            after = [scaled(t) for t in before]
            counts[field.name] += 1
            counts["zero_fields"] += int(max(field.values) == 0)
            if before == after:
                continue
            selected.append({"field": field.name, "occurrence": field.occurrence,
                             "context_path": [list(x) for x in field.context_path],
                             "before": before, "after": after})
        if selected:
            changes.append({"file": rel, "fields": selected})
    recipe = {"kind": "registered-cube-mp-20261112", "factor": str(FACTOR),
              "selection": "current 17-job registry; positive item 3037 consumption; global/dungeon only",
              "rounding": "half-up at original precision; zero preserved",
              "counts": dict(counts), "changes": changes}
    RECIPE.write_text(json.dumps(recipe, ensure_ascii=False, indent=1) + "\n", "utf8")
    print(json.dumps({"action": "plan", "files": len(changes), **counts}, ensure_ascii=False))


def apply(work, restore=False, recipe_path=RECIPE):
    recipe = json.loads(recipe_path.read_text("utf8"))
    if recipe["kind"] not in {"registered-cube-mp-20261112", "cube-mp-exceptions-20261112"}:
        raise ValueError("Unexpected recipe")
    work.mkdir(parents=True, exist_ok=True)
    pending = []
    fields_written = 0
    for entry in recipe["changes"]:
        rel = Path(entry["file"])
        if rel.is_absolute() or ".." in rel.parts or rel.parts[0] != "skill":
            raise ValueError("Out-of-scope path")
        target = SCRIPT / rel
        before = target.read_bytes()
        encoding = "utf-8-sig" if before.startswith(b"\xef\xbb\xbf") else "utf8"
        text = before.decode(encoding)
        fields = source.parse_fields(text)
        edits = []
        for record in entry["fields"]:
            field = next(f for f in fields if f.name == record["field"]
                         and f.occurrence == record["occurrence"])
            if [list(x) for x in field.context_path] != record["context_path"]:
                raise ValueError("Context changed: " + str(rel))
            wanted = record["before"] if restore else record["after"]
            current = [t.group() for t in field.tokens]
            allowed = record["after"] if restore else record["before"]
            if current == wanted:
                continue
            if current != allowed:
                raise ValueError("MP changed concurrently: " + str(rel))
            if not restore and not cube_cost(field, fields):
                raise ValueError("Cube cost changed: " + str(rel))
            edits.extend((t.start(), t.end(), old, new)
                         for t, old, new in zip(field.tokens, current, wanted) if old != new)
            fields_written += 1
        if edits:
            pending.append((rel, target, before, source.replace_tokens(text, edits).encode(encoding)))
    archive = work / ("before-restore.zip" if restore else "before-skills.zip")
    if pending:
        with zipfile.ZipFile(archive, "a" if archive.exists() else "w", zipfile.ZIP_DEFLATED) as saved:
            existing = set(saved.namelist())
            for rel, _, before, _ in pending:
                if rel.as_posix() not in existing:
                    saved.writestr(rel.as_posix(), before)
    for rel, target, before, after in pending:
        if target.read_bytes() != before:
            raise RuntimeError("Concurrent source edit: " + str(rel))
        target.write_bytes(after)
    (work / "paths.txt").write_text("\n".join(e["file"] for e in recipe["changes"]) + "\n", "utf8")
    result = {"action": "restore" if restore else "apply", "files_written": len(pending),
              "fields_written": fields_written, "recipe": str(recipe_path), "pvf_packed": False}
    (work / "source-result.json").write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", "utf8")
    print(json.dumps(result, ensure_ascii=False))


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf8")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("plan", "apply", "restore"))
    parser.add_argument("--work", type=Path, default=ROOT / "任务区/无色技能蓝耗八成_20261112")
    args = parser.parse_args()
    if args.action == "plan":
        plan()
    else:
        apply(args.work, args.action == "restore")
