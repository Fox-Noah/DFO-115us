#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Deploy the fixed MP token recipe without multiplying already deployed values.

apply/verify/restore use the retained old/new manifest. Only explicit `plan`
computes a new formula proposal; it cannot overwrite the production manifest.
No command packs PVF or starts a game client.
"""
from __future__ import annotations

import argparse
from collections import Counter
from dataclasses import dataclass
from decimal import Decimal, ROUND_HALF_EVEN
import json
from pathlib import Path
import re
import sys

PACKAGE_ROOT = Path(__file__).resolve().parent.parent
PROJECT_ROOT = PACKAGE_ROOT.parents[1]
DEFAULT_MANIFEST = PACKAGE_ROOT / "data/skill_mp_patch.json"
DEFAULT_PATHS = PACKAGE_ROOT / "data/paths.txt"

TAG_RE = re.compile(r"\[([^\]\r\n]+)\]")
NUM_RE = re.compile(r"(?<![\w.])-?\d+(?:\.\d+)?(?![\w.])")
IGNORED_RE = re.compile(r"//[^\r\n]*|/\*.*?\*/|`[^`]*`|\"(?:\\.|[^\"\\])*\"", re.S)
MP_FIELDS = {"consume mp"}
MODES = {"dungeon", "pvp", "dnfaos"}
CONTEXTS = MODES | {"reference skill"}
LEVEL_FIELDS = {
    "growtype maximum level", "second growtype maximum level",
    "third growtype maximum level", "awakening maximum level",
}


@dataclass
class Field:
    name: str
    occurrence: int
    mode: str
    scope: int
    context_path: tuple
    start: int
    end: int
    tokens: list

    @property
    def values(self):
        return [Decimal(t.group()) for t in self.tokens]


def masked(doc):
    return IGNORED_RE.sub(lambda m: re.sub(r"[^\r\n]", " ", m.group()), doc)


def parse_fields(doc):
    clean = masked(doc)
    tags = list(TAG_RE.finditer(clean))
    counts = Counter()
    context_stack = []
    scope_counter = 0
    fields = []
    for i, tag in enumerate(tags):
        name = tag[1].strip().casefold()
        if name in CONTEXTS:
            scope_counter += 1
            context_stack.append((name, scope_counter))
        elif name.startswith("/") and name[1:] in CONTEXTS:
            for k in range(len(context_stack) - 1, -1, -1):
                if context_stack[k][0] == name[1:]:
                    del context_stack[k:]
                    break
        start = tag.end()
        end = tags[i + 1].start() if i + 1 < len(tags) else len(doc)
        mode = next((n for n, _ in reversed(context_stack) if n in MODES), "global")
        scope = context_stack[-1][1] if context_stack else 0
        occurrence = counts[name]
        counts[name] += 1
        fields.append(Field(name, occurrence, mode, scope, tuple(context_stack), start, end,
                            list(NUM_RE.finditer(clean, start, end))))
    return fields


def learnable_max(fields):
    # Modern 115US uses awakening maximum level for ordinary post-awakening skills.
    grow = [v for f in fields if f.name in LEVEL_FIELDS for v in f.values]
    best = max(grow, default=Decimal(0))
    purchases = [len(f.tokens) for f in fields
                 if f.name in {"purchase cost", "special purchase cost"}]
    if best > 0:
        return int(max(best, max(purchases, default=0)))
    # A single purchase-cost value is a repeated SP price, not a one-level cap.
    maximum = [v for f in fields if f.name == "maximum level" for v in f.values]
    return int(max(maximum, default=max(purchases, default=0)))


def classify(rel, fields):
    awake = any(f.name == "awakening" and any(v > 0 for v in f.values)
                for f in fields)
    # Sword Master's first awakening lacks [awakening], but carries the editor
    # marker, required level 50 and skill class 3. Do not trust tool markers alone:
    # e.g. mage/blacklunatic has one although it is a normal level-75 skill.
    hellfire = rel.casefold() == "atswordman/hellfire.skl"
    if hellfire:
        assert any(f.name == "tool awakeningskill" for f in fields)
        assert any(f.name == "required level" and f.values == [Decimal(50)] for f in fields)
        assert any(f.name == "skill class" and f.values == [Decimal(3)] for f in fields)
    learn = learnable_max(fields)
    return ("awakening" if awake or hellfire else
            "fixed_mastery" if learn <= 1 else "normal"), learn


def cooltime_for(field, fields):
    for scope in reversed([0] + [i for _, i in field.context_path]):
        local = [v for f in fields if f.name == "cool time" and f.scope == scope
                 for v in f.values]
        if local:
            return max(local)
    dungeon_cd = [v for f in fields if f.name == "cool time" and f.mode == "dungeon"
                  and not any(n == "reference skill" for n, _ in f.context_path)
                  for v in f.values]
    if dungeon_cd:
        return max(dungeon_cd)
    columns = [int(v) for f in fields if f.name == "cooltime level info"
               for v in f.values]
    if not columns:
        return Decimal(0)
    # Some Dark Knight skills read cooldown from one column of level info.
    # The first token is row width, and the configured index is zero-based.
    level_rows = [f for f in fields if f.name == "level info" and f.scope == field.scope]
    if not level_rows:
        level_rows = [f for f in fields if f.name == "level info" and f.mode == "dungeon"
                      and not any(n == "reference skill" for n, _ in f.context_path)]
    values = []
    for row in level_rows:
        nums = row.values
        width = int(nums[0]) if nums else 0
        if width <= 0 or (len(nums) - 1) % width:
            raise ValueError("Malformed level info row width for cooldown")
        for column in columns:
            if not 0 <= column < width:
                raise ValueError("Cooldown column outside level info row width")
            values.extend(nums[1 + column::width])
    return max(values, default=Decimal(0))


def scaled_pair(original, lower_multiplier=Decimal(2), upper_multiplier=Decimal(10)):
    """Scale each original endpoint independently; no cooldown or MP-budget cap."""
    if lower_multiplier <= 0 or upper_multiplier <= 0:
        raise ValueError("MP endpoint multipliers must be positive")
    return [original[0] * lower_multiplier, original[1] * upper_multiplier]


def fmt_like(token, value):
    places = len(token.split(".", 1)[1]) if "." in token else 0
    rounded = value.quantize(Decimal(1).scaleb(-places), rounding=ROUND_HALF_EVEN)
    return f"{rounded:.{places}f}" if places else str(int(rounded))


def replace_tokens(doc, replacements):
    for start, end, old, new in sorted(replacements, reverse=True):
        if doc[start:end] != old:
            raise ValueError(f"token guard failed at {start}: {doc[start:end]!r} != {old!r}")
        doc = doc[:start] + new + doc[end:]
    return doc


def mp_fields(fields, clean, rel, field_names=MP_FIELDS):
    result = []
    for f in fields:
        if f.name not in field_names:
            continue
        body = clean[f.start:f.end]
        residue = NUM_RE.sub("", body)
        if len(f.tokens) != 2 or residue.strip():
            raise ValueError(f"{rel}: unexpected {f.name} shape at occurrence {f.occurrence}")
        if any(v < 0 for v in f.values):
            raise ValueError(f"{rel}: negative MP at {f.name} occurrence {f.occurrence}")
        result.append(f)
    return result


def build_plan(root, baseline, lower_multiplier=Decimal(2), upper_multiplier=Decimal(10)):
    """Reprice from retained originals, with exact deployed-baseline guards.

    schema 1 stored originals in old; schema 2 retains them in original while
    old/new describe this revision. A repeated plan never compounds costs.
    """
    prior = {(entry["file"], f["field"], f["occurrence"]): f
             for entry in baseline["changes"] for f in entry["fields"]}
    seen = set()
    kinds, all_mp_fields = Counter(), Counter()
    report = {
        "schema": 2, "root": str(root), "files_scanned": 0,
        "untouched_maintain_fields": 0,
        "policy": "consume-only; original lower endpoint x lower_multiplier, original upper endpoint x upper_multiplier; no cooldown interpolation or MP-budget cap",
        "lower_multiplier": str(lower_multiplier), "upper_multiplier": str(upper_multiplier),
        "original_baseline": "retained pre-stamina consume MP endpoints; newly encountered fields use current source",
        "changes": [],
    }
    generated = {}
    for path in sorted((root / "skill").rglob("*.skl")):
        rel = path.relative_to(root).as_posix()
        doc = path.read_bytes().decode("utf-8")
        fields = parse_fields(doc)
        mps = mp_fields(fields, masked(doc), rel)
        report["files_scanned"] += 1
        report["untouched_maintain_fields"] += sum(f.name == "maintain mp" for f in fields)
        all_mp_fields.update(f.name for f in mps)
        kind, learn = classify(path.relative_to(root / "skill").as_posix(), fields)
        kinds[kind] += 1
        records, replacements = [], []
        for field in mps:
            key = (rel, field.name, field.occurrence)
            old = [t.group() for t in field.tokens]
            context = [[n, i] for n, i in field.context_path]
            previous = prior.get(key)
            if previous is not None:
                seen.add(key)
                if old != previous["new"] or context != previous["context_path"] or field.mode != previous["mode"]:
                    raise ValueError(f"Deployed baseline differs: {rel} #{field.occurrence}")
                original = previous.get("original", previous["old"])
            else:
                original = old
            if any(Decimal(v) < 0 for v in original):
                raise ValueError(f"Negative original MP: {rel} #{field.occurrence}")
            proposed = scaled_pair([Decimal(v) for v in original], lower_multiplier, upper_multiplier)
            new = [fmt_like(token, value) for token, value in zip(original, proposed)]
            # Keep prior baseline records even if already at target, for future plans.
            if new == old and previous is None:
                continue
            # The native SKL integer cell is signed 32-bit. Never silently clamp.
            if any("." not in token and not 0 <= int(token) <= 2147483647 for token in new):
                raise ValueError(f"MP endpoint exceeds signed native integer: {rel} {new}")
            records.append({"field": field.name, "occurrence": field.occurrence,
                            "mode": field.mode, "scope": field.scope,
                            "context_path": context, "original": original,
                            "old": old, "new": new})
            replacements.extend((t.start(), t.end(), before, after)
                                for t, before, after in zip(field.tokens, old, new) if before != after)
        if not records:
            continue
        updated = replace_tokens(doc, replacements)
        updated_fields = {(f.name, f.occurrence): f for f in parse_fields(updated)}
        inverse = []
        for record in records:
            now = updated_fields[(record["field"], record["occurrence"])]
            assert [t.group() for t in now.tokens] == record["new"]
            inverse.extend((t.start(), t.end(), new, old)
                           for t, old, new in zip(now.tokens, record["old"], record["new"]))
        assert replace_tokens(updated, inverse) == doc, f"Non-MP change detected: {rel}"
        report["changes"].append({"file": rel, "kind": kind,
                                  "learnable_max": learn, "fields": records})
        if replacements:
            generated[rel] = (path, doc, updated)
    if seen != set(prior):
        raise ValueError(f"Retained baseline fields missing from source: {sorted(set(prior) - seen)}")
    report["all_mp_fields"] = dict(all_mp_fields)
    report["kinds_scanned"] = dict(kinds)
    report["files_targeted"] = len(report["changes"])
    report["files_changed"] = len(generated)
    report["fields_changed"] = sum(f["old"] != f["new"] for c in report["changes"] for f in c["fields"])
    report["tokens_changed"] = sum(old != new for c in report["changes"]
                                   for f in c["fields"] for old, new in zip(f["old"], f["new"]))
    report["changed_kinds"] = dict(Counter(c["kind"] for c in report["changes"]))
    report["changed_modes"] = dict(Counter(f["mode"] for c in report["changes"] for f in c["fields"]))
    report["old_total_bytes"] = sum(len(old.encode("utf-8")) for _, old, _ in generated.values())
    report["new_total_bytes"] = sum(len(new.encode("utf-8")) for _, _, new in generated.values())
    report["anomalies"] = []
    return report, generated


def read_manifest(manifest_path, paths_path):
    report = json.loads(manifest_path.read_text(encoding="utf-8"))
    files = [entry["file"] for entry in report["changes"]]
    paths = [line.strip() for line in paths_path.read_text("utf-8-sig").splitlines()
             if line.strip() and not line.lstrip().startswith("#")]
    if len(files) != len(set(files)) or len(paths) != len(set(paths)) or set(files) != set(paths):
        raise ValueError("Manifest and explicit paths differ or contain duplicates")
    for entry in report["changes"]:
        rel = Path(entry["file"])
        if rel.is_absolute() or ".." in rel.parts or not entry["file"].startswith("skill/") or rel.suffix.lower() != ".skl":
            raise ValueError(f"Out-of-scope manifest path: {rel}")
        seen = set()
        for record in entry["fields"]:
            identity = (record["field"], record["occurrence"])
            if record["field"] != "consume mp" or record["occurrence"] < 0 or identity in seen:
                raise ValueError(f"Invalid/duplicate MP field: {rel} {identity}")
            seen.add(identity)
            for key in (("original", "old", "new") if report.get("schema", 1) >= 2 else ("old", "new")):
                if len(record[key]) != 2 or any(not NUM_RE.fullmatch(value) or Decimal(value) < 0 for value in record[key]):
                    raise ValueError(f"Invalid MP endpoints: {rel} {key}")
    return report


def deploy_manifest(root, report, action):
    """Preflight every field, then perform only old/new guarded token edits."""
    if action not in {"apply", "verify", "restore"}:
        raise ValueError(f"Unknown deployment action: {action}")
    root = root.resolve()
    pending = []
    changed_fields = 0
    satisfied_fields = 0
    for change in report["changes"]:
        path = (root / change["file"]).resolve()
        if not path.is_relative_to(root) or not change["file"].startswith("skill/"):
            raise ValueError(f"Out-of-scope skill path: {path}")
        old_doc = path.read_bytes().decode("utf-8")
        fields = parse_fields(old_doc)
        replacements = []
        for record in change["fields"]:
            field = next(f for f in fields if f.name == record["field"]
                         and f.occurrence == record["occurrence"])
            tokens = [t.group() for t in field.tokens]
            if field.mode != record["mode"]:
                raise ValueError(f"readback guard failed: {path} {record['field']} #{record['occurrence']}")
            if [[n, i] for n, i in field.context_path] != record["context_path"]:
                raise ValueError(f"context guard failed: {path} {record['field']} #{record['occurrence']}")
            wanted = record["old"] if action == "restore" else record["new"]
            allowed_before = record["new"] if action == "restore" else record["old"]
            if tokens == wanted:
                satisfied_fields += 1
                continue
            if action == "verify" or tokens != allowed_before:
                raise ValueError(f"readback guard failed: {path} {record['field']} #{record['occurrence']}")
            changed_fields += 1
            replacements.extend((t.start(), t.end(), before, after)
                                for t, before, after in zip(field.tokens, tokens, wanted))
        if replacements:
            pending.append((path, old_doc, replace_tokens(old_doc, replacements)))
    # A conflict in any later file must not leave earlier files modified.
    for path, old_doc, _ in pending:
        if path.read_bytes().decode("utf-8") != old_doc:
            raise ValueError(f"Concurrent edit: {path}")
    for path, _, updated in pending:
        path.write_bytes(updated.encode("utf-8"))
        if path.read_bytes().decode("utf-8") != updated:
            raise ValueError(f"Write readback failed: {path}")
    return {"action": action, "files": len(report["changes"]),
            "fields": changed_fields + satisfied_fields, "files_written": len(pending),
            "fields_written": changed_fields, "already_satisfied_fields": satisfied_fields,
            "readback": "passed", "client_started": False, "pvf_packed": False}


def verify_or_restore(root, report, restore=False):
    return deploy_manifest(root, report, "restore" if restore else "verify")


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("action", choices=("apply", "verify", "restore", "plan"))
    ap.add_argument("--root", type=Path, default=PROJECT_ROOT, help="115US project root, containing script/")
    ap.add_argument("--manifest", type=Path, default=DEFAULT_MANIFEST)
    ap.add_argument("--paths", type=Path, default=DEFAULT_PATHS)
    ap.add_argument("--output", type=Path, help="Result JSON, or a new proposal manifest for plan")
    ap.add_argument("--paths-output", type=Path, help="A new proposal path list, only for plan")
    ap.add_argument("--lower-multiplier", type=Decimal, default=Decimal(2), help="plan: original lower endpoint multiplier")
    ap.add_argument("--upper-multiplier", type=Decimal, default=Decimal(10), help="plan: original upper endpoint multiplier")
    args = ap.parse_args()
    if args.action != "plan":
        if args.output and args.output.resolve() in {args.manifest.resolve(), args.paths.resolve()}:
            raise ValueError("Result output cannot overwrite deployment data")
        report = read_manifest(args.manifest, args.paths)
        result = deploy_manifest(args.root / "script", report, args.action)
        result.update(root=str(args.root.resolve()), manifest=str(args.manifest.resolve()),
                      paths=str(args.paths.resolve()))
        if args.output:
            args.output.parent.mkdir(parents=True, exist_ok=True)
            args.output.write_text(json.dumps(result, ensure_ascii=False, indent=2), encoding="utf-8")
        print(json.dumps(result, ensure_ascii=False))
        return
    if not args.output or args.output.exists() or args.output.resolve() == DEFAULT_MANIFEST.resolve():
        raise ValueError("plan requires a new --output; production manifest is immutable")
    if args.paths_output and (args.paths_output.exists() or args.paths_output.resolve() == DEFAULT_PATHS.resolve()):
        raise ValueError("plan requires a new --paths-output; production paths are immutable")
    baseline = read_manifest(args.manifest, args.paths)
    report, _ = build_plan(args.root / "script", baseline, args.lower_multiplier, args.upper_multiplier)
    report["applied"] = False
    report["proposal_from_retained_original"] = True
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(report, ensure_ascii=False, indent=1), encoding="utf-8")
    if args.paths_output:
        args.paths_output.write_text("\n".join(c["file"] for c in report["changes"]) + "\n", encoding="utf-8")
    print(json.dumps({k: v for k, v in report.items() if k not in {"changes", "chr_budgets"}},
                     ensure_ascii=False, indent=1))


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    main()
