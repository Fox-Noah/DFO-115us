#!/usr/bin/env python3
"""Scale non-PvP skill MP endpoints using their data cooldown, with a fixed recipe."""
from collections import Counter
from decimal import Decimal
import json
from pathlib import Path
import sys

import skill_mp as source
import scale_mp

ROOT = scale_mp.PROJECT_ROOT.resolve()
LIMIT = Decimal(20000)
NAMES = {"consume mp", "maintain mp"}


def cooldown(field, fields):
    candidates = [x for x in fields if x.name == "cool time" and x.mode != "pvp"
                  and not any(n == "pvp" for n, _ in x.context_path)]
    path = field.context_path
    # A global cost is inherited by dungeon: a dungeon cooldown overrides global.
    if not path:
        dungeon = [x for x in candidates if x.mode == "dungeon"
                   and len(x.context_path) == 1 and x.context_path[0][0] == "dungeon"]
        if dungeon:
            return dungeon[-1]
    # A reference or mode inherits from its closest containing scope.
    for length in range(len(path), -1, -1):
        found = [x for x in candidates if x.context_path == path[:length]]
        if found:
            return found[-1]
    return None


def half(token, name):
    if name == "consume mp":
        return scale_mp.scale_endpoint(token, Decimal("0.5"))
    value = Decimal(token) * Decimal("0.5")
    out = format(value, "f")
    if "." in token and "." not in out:
        out += ".0"
    return out


def cooldown_data(field, fields):
    cd = cooldown(field, fields)
    if cd is not None:
        values = [t.group() for t in cd.tokens]
        if len(values) != 2:
            raise ValueError("冷却不是双端点")
        return {"values": values, "context_path": [list(x) for x in cd.context_path], "source": "cool time"}
    columns = [f for f in fields if f.name == "cooltime level info" and f.tokens]
    rows = [f for f in fields if f.name == "level info" and
            (f.scope == field.scope or (f.mode == "dungeon" and
             not any(n == "reference skill" for n, _ in f.context_path))) and f.tokens]
    if not columns or not rows:
        return None
    value = source.cooltime_for(field, fields)
    return {"values": [str(value), str(value)], "context_path": [], "source": "cooltime level info maximum"}


def plan(run):
    if run.exists():
        raise ValueError(f"配方目录已存在，拒绝重算：{run}")
    counts = Counter()
    missing = []
    entries = []
    for path in sorted((ROOT / "script/skill").rglob("*.skl")):
        doc = path.read_bytes().decode("utf-8")
        fields = source.parse_fields(doc)
        selected = []
        for field in fields:
            if field.name not in NAMES:
                continue
            if field.mode == "pvp" or any(n == "pvp" for n, _ in field.context_path):
                counts["pvp_fields_excluded"] += 1
                continue
            counts["non_pvp_mp_fields"] += 1
            cd = cooldown_data(field, fields)
            if cd is None:
                counts["no_cool_time_fields"] += 1
                missing.append({"file": path.relative_to(ROOT / "script").as_posix(),
                                "field": field.name, "occurrence": field.occurrence})
                continue
            if len(field.tokens) != 2:
                raise ValueError(f"非双端点字段：{path} {field.name} / cool time")
            before = [t.group() for t in field.tokens]
            if any(Decimal(v) < 0 for v in before):
                raise ValueError(f"负 MP：{path}")
            cvals = cd["values"]
            eligible = Decimal(cvals[0]) < LIMIT
            if not eligible:
                counts["at_or_above_fields"] += 1
                continue
            after = [half(v, field.name) for v in before]
            counts["selected_fields"] += 1
            counts["selected_" + field.name.replace(" ", "_")] += 1
            counts["cross_threshold_fields"] += int((Decimal(cvals[0]) < LIMIT) != (Decimal(cvals[1]) < LIMIT))
            counts["changed_fields"] += int(before != after)
            selected.append({"field": field.name, "occurrence": field.occurrence,
                             "context_path": [list(x) for x in field.context_path],
                             "cool_time": cvals, "cool_context_path": cd["context_path"], "cool_source": cd["source"],
                             "before": before, "after": after})
        if selected:
            entries.append({"file": path.relative_to(ROOT / "script").as_posix(), "fields": selected})
    run.mkdir(parents=True)
    recipe = {"kind": "mp-cooldown-endpoint-scale", "root": str(ROOT),
              "rule": "non-pvp dungeon cooldown first otherwise global; first base cooldown <20000ms scales both endpoints; level-info maximum fallback",
              "consume_rounding": "half-up at original precision", "maintain_rounding": "exact decimal",
              "counts": dict(counts), "no_cool_time": missing, "changes": entries}
    (run / "recipe.json").write_text(json.dumps(recipe, ensure_ascii=False, indent=1), encoding="utf-8")
    (run / "paths.txt").write_text("\n".join(e["file"] for e in entries
                                               if any(f["before"] != f["after"] for f in e["fields"])) + "\n",
                                   encoding="utf-8")
    print(json.dumps({"run": str(run), "files": len(entries), **counts}, ensure_ascii=False))


def apply(run, restore=False):
    recipe = json.loads((run / "recipe.json").read_text(encoding="utf-8"))
    if recipe["kind"] != "mp-cooldown-endpoint-scale" or Path(recipe["root"]).resolve() != ROOT:
        raise ValueError("配方项目或格式不符")
    pending = []
    fields_written = 0
    for entry in recipe["changes"]:
        rel = Path(entry["file"])
        if rel.is_absolute() or ".." in rel.parts or rel.parts[0] != "skill" or rel.suffix != ".skl":
            raise ValueError(f"非法路径：{rel}")
        path = ROOT / "script" / rel
        doc = path.read_bytes().decode("utf-8")
        fields = source.parse_fields(doc)
        replacements = []
        for record in entry["fields"]:
            matches = [f for f in fields if f.name == record["field"] and f.occurrence == record["occurrence"]]
            if len(matches) != 1 or [list(x) for x in matches[0].context_path] != record["context_path"]:
                raise ValueError(f"字段守卫失败：{path} {record['field']}")
            field = matches[0]
            if not restore:
                cd = cooldown_data(field, fields)
                if record.get("cool_source") == "none":
                    cd_ok = cd is None
                else:
                    cd_ok = (cd is not None and cd["values"] == record["cool_time"]
                             and cd["context_path"] == record["cool_context_path"]
                             and cd["source"] == record.get("cool_source", "cool time"))
                if not cd_ok:
                    raise ValueError(f"冷却守卫失败：{path} {record['field']}")
            current = [t.group() for t in field.tokens]
            wanted = record["before"] if restore else record["after"]
            allowed = [record["after"]] if restore else [record["before"], record.get("previous_after", record["before"])]
            if current == wanted:
                continue
            if current not in allowed:
                raise ValueError(f"原值守卫失败：{path} {record['field']} {current}")
            replacements.extend((t.start(), t.end(), a, b) for t, a, b in zip(field.tokens, current, wanted) if a != b)
            fields_written += 1
        updated = scale_mp.replace_tokens(doc, replacements)
        if updated != doc:
            pending.append((path, doc, updated))
    for path, doc, _ in pending:
        if path.read_bytes().decode("utf-8") != doc:
            raise ValueError(f"并发修改：{path}")
    for path, _, updated in pending:
        path.write_bytes(updated.encode("utf-8"))
    result = {"action": "restore" if restore else "apply", "files_written": len(pending),
              "fields_written": fields_written, "pvf_packed": False}
    (run / ("restore-result.json" if restore else "source-result.json")).write_text(
        json.dumps(result, ensure_ascii=False, indent=2), encoding="utf-8")
    print(json.dumps(result, ensure_ascii=False))


def revise(run):
    old_path = run / "recipe.json"
    history = run / "recipe-v1.json"
    if history.exists():
        raise ValueError("已存在 v1 配方，拒绝重复修订")
    old_text = old_path.read_text(encoding="utf-8")
    old = json.loads(old_text)
    if old["kind"] != "mp-cooldown-endpoint-scale" or Path(old["root"]).resolve() != ROOT:
        raise ValueError("配方项目或格式不符")
    previous = {(e["file"], f["field"], f["occurrence"]): f
                for e in old["changes"] for f in e["fields"]}
    counts = Counter()
    entries = []
    missing = []
    supplement = []
    for path in sorted((ROOT / "script/skill").rglob("*.skl")):
        rel = path.relative_to(ROOT / "script").as_posix()
        doc = path.read_bytes().decode("utf-8")
        fields = source.parse_fields(doc)
        records = []
        for field in fields:
            if field.name not in NAMES:
                continue
            if field.mode == "pvp" or any(n == "pvp" for n, _ in field.context_path):
                counts["pvp_fields_excluded"] += 1
                continue
            counts["non_pvp_mp_fields"] += 1
            key = (rel, field.name, field.occurrence)
            old_field = previous.get(key)
            live = [t.group() for t in field.tokens]
            if len(live) != 2:
                raise ValueError(f"非双端点 MP：{rel}")
            before = old_field["before"] if old_field else live
            previous_after = old_field["after"] if old_field else live
            if live != previous_after:
                raise ValueError(f"v1 结果守卫失败：{rel} {field.name} #{field.occurrence}")
            cd = cooldown_data(field, fields)
            if cd is None:
                counts["no_cool_time_fields"] += 1
                missing.append({"file": rel, "field": field.name, "occurrence": field.occurrence})
                eligible = False
            else:
                eligible = Decimal(cd["values"][0]) < LIMIT
                counts["level_info_fields"] += int(cd["source"] != "cool time")
                counts["selected_fields" if eligible else "at_or_above_fields"] += 1
            after = [half(v, field.name) for v in before] if eligible else before
            if not eligible and old_field is None:
                continue
            record = {"field": field.name, "occurrence": field.occurrence,
                      "context_path": [list(x) for x in field.context_path],
                      "cool_time": cd["values"] if cd else [],
                      "cool_context_path": cd["context_path"] if cd else [],
                      "cool_source": cd["source"] if cd else "none",
                      "before": before, "previous_after": previous_after, "after": after}
            records.append(record)
            if previous_after != after:
                counts["supplement_fields"] += 1
                if rel not in supplement:
                    supplement.append(rel)
        if records:
            entries.append({"file": rel, "fields": records})
    new = {"kind": old["kind"], "root": str(ROOT),
           "rule": "non-pvp dungeon cooldown first otherwise global; first base cooldown <20000ms scales both endpoints; level-info cooldown maximum when no cool time",
           "consume_rounding": "half-up at original precision", "maintain_rounding": "exact decimal",
           "counts": dict(counts), "no_cool_time": missing, "changes": entries}
    history.write_text(old_text, encoding="utf-8")
    old_path.write_text(json.dumps(new, ensure_ascii=False, indent=1), encoding="utf-8")
    (run / "paths-supplement.txt").write_text("\n".join(supplement) + "\n", encoding="utf-8")
    final_paths = [e["file"] for e in entries if any(f["before"] != f["after"] for f in e["fields"])]
    (run / "paths.txt").write_text("\n".join(final_paths) + "\n", encoding="utf-8")
    print(json.dumps({"run": str(run), "supplement_files": len(supplement),
                      "final_paths": len(final_paths), **counts}, ensure_ascii=False))


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    if len(sys.argv) != 3 or sys.argv[1] not in ("plan", "revise", "apply", "restore"):
        raise SystemExit("usage: scale_mp_cooldown.py plan|revise|apply|restore RUN_DIR")
    run_dir = Path(sys.argv[2]).resolve()
    if sys.argv[1] == "plan":
        plan(run_dir)
    elif sys.argv[1] == "revise":
        revise(run_dir)
    else:
        apply(run_dir, sys.argv[1] == "restore")
