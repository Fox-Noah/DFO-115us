#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Scale every deployed [consume MP] endpoint by a fixed factor from a recipe.

The recipe (data/skill_mp_scale.json) records "before" (the live endpoints this
round started from) and "after" (0.75x, half-up, integers). apply/verify/restore
only consume that recipe, so a repeated run is a no-op: the script never derives
a second multiplier from the values it already wrote.

    python scale_mp.py             # default dry-run: report only, no writes
    python scale_mp.py plan        # create the recipe once; refuses to overwrite
    python scale_mp.py apply       # write after into script/skill
    python scale_mp.py verify      # every target field must already be after
    python scale_mp.py restore     # write before back
    python scale_mp.py compat      # emit a schema-1 view for verify_skill_archive.py

Only the two numeric tokens of each [consume MP] field are edited. [maintain MP],
cool times, damage, SP and every other byte of the file are preserved and proven
unchanged by an inverse-replacement assertion. No command packs PVF or starts a
game client.
"""
from __future__ import annotations

import argparse
from collections import Counter
from decimal import Decimal, ROUND_HALF_UP
import json
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
import skill_mp as source  # noqa: E402  (single source of truth for SKL parsing)

PACKAGE_ROOT = Path(__file__).resolve().parent.parent
PROJECT_ROOT = PACKAGE_ROOT.parents[1]
DEFAULT_RECIPE = PACKAGE_ROOT / "data/skill_mp_scale.json"
DEFAULT_PATHS = PACKAGE_ROOT / "data/paths_scale.txt"
LEGACY_MANIFEST = PACKAGE_ROOT / "data/skill_mp_patch.json"

SCALE = Decimal("0.75")
ROUNDING = "half-up"
INT32_MAX = 2147483647
ACTIONS = ("dry-run", "plan", "relabel", "apply", "verify", "restore", "compat")
DEPLOY_ACTIONS = ("apply", "verify", "restore")


def scale_endpoint(token, scale):
    """Multiply one endpoint token by the fixed factor and round half-up.

    Results are non-negative, never clamped and never capped by a budget. A zero
    endpoint stays zero. Integer tokens stay integers; a decimal token keeps its
    own number of places so the native cell type is not silently changed.
    """
    places = len(token.split(".", 1)[1]) if "." in token else 0
    quantum = Decimal(1).scaleb(-places)
    value = (Decimal(token) * scale).quantize(quantum, rounding=ROUND_HALF_UP)
    if value < 0:
        raise ValueError("Negative scaled endpoint: %s * %s = %s" % (token, scale, value))
    return ("%.*f" % (places, value)) if places else str(int(value))


def rounding_bucket(token, scale):
    """Classify how an endpoint rounded, for the report only."""
    places = len(token.split(".", 1)[1]) if "." in token else 0
    exact = Decimal(token) * scale
    quantum = Decimal(1).scaleb(-places)
    fraction = abs(exact / quantum) % 1
    if fraction == 0:
        return "exact"
    if fraction == Decimal("0.5"):
        return "half_up"
    return "down"


def endpoint_shape(tokens):
    return "float" if any("." in token for token in tokens) else "int"


def scan(root, scale=SCALE, endpoints="both", field_names=("consume mp",)):
    """Read every [consume MP] field and compute its scaled target.

    root is the script directory (the one holding skill/), so recipe paths stay
    script-relative exactly like data/paths.txt does.
    """
    root = Path(root)
    if not (root / "skill").is_dir():
        raise ValueError("scan root has no skill/ directory: %s" % root)
    files_scanned = 0
    maintain = 0
    zero_fields = 0
    rounding = Counter()
    shapes = Counter()
    changes = []
    for path in sorted((root / "skill").rglob("*.skl")):
        rel = path.relative_to(root).as_posix()
        doc = path.read_bytes().decode("utf-8")
        fields = source.parse_fields(doc)
        clean = source.masked(doc)
        files_scanned += 1
        maintain += sum(f.name == "maintain mp" for f in fields)
        mps = source.mp_fields(fields, clean, rel, field_names)
        for field in mps:
            if len(field.tokens) != 2:
                raise ValueError("%s: [consume MP] #%d is not a two-endpoint pair"
                                 % (rel, field.occurrence))
            before = [t.group() for t in field.tokens]
            if any(not source.NUM_RE.fullmatch(token) or Decimal(token) < 0 for token in before):
                raise ValueError("%s: [consume MP] #%d has a non-numeric or negative endpoint"
                                 % (rel, field.occurrence))
            shapes[endpoint_shape(before)] += 1
            if before == ["0", "0"]:
                zero_fields += 1
            after = []
            for index, token in enumerate(before):
                factor = Decimal(1) if endpoints == "upper" and index == 0 else scale
                after.append(scale_endpoint(token, factor))
                rounding[rounding_bucket(token, factor)] += 1
            if any("." not in token and not 0 <= int(token) <= INT32_MAX for token in after):
                raise ValueError("%s: scaled MP endpoint exceeds the signed native integer range: %s"
                                 % (rel, after))
            changes.append({
                "file": rel,
                "field": field.name,
                "occurrence": field.occurrence,
                "mode": field.mode,
                "scope": field.scope,
                "context_path": [[name, index] for name, index in field.context_path],
                "before": before,
                "after": after,
                "changed": before != after,
            })
    grouped = {}
    for record in changes:
        entry = grouped.setdefault(record["file"], {"file": record["file"], "fields": []})
        entry["fields"].append({key: value for key, value in record.items() if key != "file"})
    ordered = [grouped[key] for key in sorted(grouped)]
    stats = {
        "files_scanned": files_scanned,
        "files_with_consume_mp": len(ordered),
        "fields_total": len(changes),
        "endpoints_total": sum(len(record["before"]) for record in changes),
        "fields_changed": sum(record["changed"] for record in changes),
        "endpoints_changed": sum(a != b for record in changes
                                 for a, b in zip(record["before"], record["after"])),
        "fields_unchanged": sum(not record["changed"] for record in changes),
        "untouched_maintain_mp_fields": maintain if "maintain mp" not in field_names else 0,
        "zero_consume_fields": zero_fields,
        "rounding_distribution": dict(rounding),
        "endpoint_shapes": dict(shapes),
    }
    return {"changes": ordered}, stats


def ratio_bucket(before, reference):
    """Bucket a live endpoint against a reference endpoint, for the report only."""
    if before == reference:
        return "equal"
    if reference == 0:
        return "reference_zero"
    ratio = Decimal(before) / Decimal(reference)
    for upper in ("0.5", "1", "2", "3", "5", "10"):
        if ratio <= Decimal(upper):
            return "<=%s" % upper
    return ">10"


def annotate_fields(changes, scale=SCALE, legacy_path=LEGACY_MANIFEST):
    """Tag each field with its baseline provenance and how it compares to the old recipe.

    baseline is always "live": this round multiplies the deployed endpoints, never
    skill_mp_patch.json new. drift_from_recipe is True when the live endpoints differ
    from that recipe's new value, so a later reader can tell the two baselines apart
    without a full re-scan.
    """
    if not Path(legacy_path).exists():
        for entry in changes:
            for record in entry["fields"]:
                record["baseline"] = "live"
                record["drift_from_recipe"] = False
                record["recipe_new"] = None
        return {"available": False}
    legacy = json.loads(Path(legacy_path).read_text(encoding="utf-8"))
    prior = {(entry["file"], field["field"], field["occurrence"]): field
             for entry in legacy["changes"] for field in entry["fields"]}
    matched = 0
    drift = 0
    uncovered = 0
    endpoint_bins = Counter()
    files_drift = set()
    mismatched = []
    live_keys = set()
    for entry in changes:
        for record in entry["fields"]:
            key = (entry["file"], record["field"], record["occurrence"])
            live_keys.add(key)
            previous = prior.get(key)
            record["baseline"] = "live"
            if previous is None:
                record["drift_from_recipe"] = False
                record["recipe_new"] = None
                record["recipe_new_x_scale"] = None
                uncovered += 1
                continue
            record["recipe_new"] = previous["new"]
            record["recipe_new_x_scale"] = [scale_endpoint(token, scale)
                                            for token in previous["new"]]
            if record["before"] == previous["new"]:
                record["drift_from_recipe"] = False
                matched += 1
                continue
            record["drift_from_recipe"] = True
            drift += 1
            files_drift.add(entry["file"])
            for index, label in ((0, "lower"), (1, "upper")):
                endpoint_bins[(label, ratio_bucket(record["before"][index],
                                                   previous["new"][index]))] += 1
            mismatched.append({"file": entry["file"], "occurrence": record["occurrence"],
                               "baseline": "live", "live": record["before"],
                               "recipe_new": previous["new"], "recipe_old": previous["old"],
                               "recipe_original": previous.get("original", previous["old"]),
                               "live_x_scale": record["after"],
                               "recipe_new_x_scale": [scale_endpoint(token, scale)
                                                      for token in previous["new"]]})
    missing = sorted(set(prior) - live_keys)
    return {"available": True, "recipe": str(Path(legacy_path)),
            "recipe_fields": len(prior), "live_matches_recipe_new": matched,
            "live_differs_from_recipe_new": drift,
            "files_with_drift": len(files_drift),
            "live_fields_absent_from_recipe": uncovered,
            "baseline": "live",
            "note": ("read-only observation. The scale baseline is the live endpoint, not this "
                     "recipe's new value; source_x_recipe shows what the other baseline would "
                     "have produced, for the 883 drifted fields"),
            "endpoint_drift_bins": {"%s %s" % key: count
                                    for key, count in sorted(endpoint_bins.items())},
            "drift": mismatched,
            "recipe_fields_missing_from_source": [list(key) for key in missing[:20]],
            "samples": mismatched[:20]}


def build_recipe(root, scale=SCALE, endpoints="both", field_names=("consume mp",)):
    root = Path(root).resolve()
    if endpoints not in ("both", "upper"):
        raise ValueError("Unsupported endpoint selection: " + endpoints)
    if not field_names or not set(field_names) <= {"consume mp", "maintain mp"}:
        raise ValueError("Unsupported MP fields")
    report, stats = scan(root / "script", scale, endpoints, field_names)
    report.update({
        "schema": 1,
        "kind": "consume-mp-scale",
        "root": str(root),
        "scale": str(scale),
        "endpoints": endpoints,
        "fields": list(field_names),
        "rounding": ROUNDING,
        "policy": ("selected MP fields: " + endpoints + " endpoints x scale; lower unchanged for upper-only; "
                   "non-negative, zero stays zero, no upper clamp and no MP-budget truncation"),
        "source": ("current script/skill/**/*.skl endpoints; archive agreement is not assumed; "
                   "the 2026-10-20 skill_mp_patch.json values are NOT used as the baseline"),
        "scope": "script/skill/**/*.skl selected MP fields only; cool time, damage, SP untouched",
        "recipe_is_immutable": True,
        **stats,
    })
    report["legacy_drift"] = annotate_fields(report["changes"], scale)
    return report


def read_recipe(recipe_path, paths_path):
    recipe = json.loads(Path(recipe_path).read_text(encoding="utf-8"))
    if recipe.get("kind") != "consume-mp-scale" or recipe.get("rounding") != ROUNDING:
        raise ValueError("Unsupported scale recipe")
    scale = Decimal(recipe["scale"])
    endpoints = recipe.get("endpoints", "both")
    field_names = set(recipe.get("fields", ["consume mp"]))
    if not field_names or not field_names <= {"consume mp", "maintain mp"}:
        raise ValueError("Unsupported MP fields")
    if endpoints not in ("both", "upper"):
        raise ValueError("Unsupported endpoint selection: " + endpoints)
    if not scale.is_finite() or scale <= 0:
        raise ValueError("Scale must be a positive finite number: %s" % scale)
    for entry in recipe["changes"]:
        rel = Path(entry["file"])
        if (rel.is_absolute() or ".." in rel.parts or not entry["file"].startswith("skill/")
                or rel.suffix.lower() != ".skl"):
            raise ValueError("Out-of-scope recipe path: %s" % rel)
        seen = set()
        for record in entry["fields"]:
            identity = (record["field"], record["occurrence"])
            if record["field"] not in field_names or record["occurrence"] < 0 or identity in seen:
                raise ValueError("Invalid/duplicate MP field: %s %s" % (rel, identity))
            seen.add(identity)
            for key in ("before", "after"):
                values = record[key]
                if len(values) != 2 or any(not source.NUM_RE.fullmatch(v) or Decimal(v) < 0
                                           for v in values):
                    raise ValueError("Invalid MP endpoints: %s %s" % (rel, key))
            expected = [scale_endpoint(token, Decimal(1) if endpoints == "upper" and index == 0 else scale)
                        for index, token in enumerate(record["before"])]
            if expected != record["after"]:
                raise ValueError("Recipe rounding mismatch: %s #%d %s -> expected %s, recipe says %s"
                                 % (rel, record["occurrence"], record["before"], expected,
                                    record["after"]))
    files = [entry["file"] for entry in recipe["changes"]]
    paths = [line.strip() for line in Path(paths_path).read_text("utf-8-sig").splitlines()
             if line.strip() and not line.lstrip().startswith("#")]
    if len(files) != len(set(files)) or len(paths) != len(set(paths)) or set(files) != set(paths):
        raise ValueError("Recipe and explicit paths differ or contain duplicates")
    return recipe


def replace_tokens(doc, replacements):
    for start, end, old, new in sorted(replacements, reverse=True):
        if doc[start:end] != old:
            raise ValueError("token guard failed at %d: %r != %r" % (start, doc[start:end], old))
        doc = doc[:start] + new + doc[end:]
    return doc


def deploy(root, recipe, action):
    """Preflight every field and every file, then write; a conflict aborts all writes."""
    if action not in DEPLOY_ACTIONS:
        raise ValueError("Unknown deployment action: %s" % action)
    root = Path(root).resolve()
    pending = []
    fields_written = 0
    fields_satisfied = 0
    for entry in recipe["changes"]:
        path = (root / entry["file"]).resolve()
        if not path.is_relative_to(root) or not entry["file"].startswith("skill/"):
            raise ValueError("Out-of-scope skill path: %s" % path)
        old_doc = path.read_bytes().decode("utf-8")
        fields = source.parse_fields(old_doc)
        selected = recipe.get("fields", ["consume mp"])
        live_mp = [f for f in fields if f.name in selected]
        if len(live_mp) != len(entry["fields"]):
            raise ValueError("field count guard failed: %s has %d selected MP fields, "
                             "recipe expects %d" % (path, len(live_mp), len(entry["fields"])))
        replacements = []
        records = []
        for record in entry["fields"]:
            matches = [f for f in fields
                       if f.name == record["field"] and f.occurrence == record["occurrence"]]
            if len(matches) != 1:
                raise ValueError("field guard failed: %s %s #%d"
                                 % (path, record["field"], record["occurrence"]))
            field = matches[0]
            tokens = [t.group() for t in field.tokens]
            if field.mode != record["mode"]:
                raise ValueError("mode guard failed: %s %s #%d"
                                 % (path, record["field"], record["occurrence"]))
            if [[n, i] for n, i in field.context_path] != record["context_path"]:
                raise ValueError("context guard failed: %s %s #%d"
                                 % (path, record["field"], record["occurrence"]))
            wanted = record["before"] if action == "restore" else record["after"]
            allowed = record["after"] if action == "restore" else record["before"]
            if tokens == wanted:
                fields_satisfied += 1
                records.append((field, tokens, tokens))
                continue
            if action == "verify" or tokens != allowed:
                raise ValueError("readback guard failed: %s %s #%d %s is neither %s nor %s"
                                 % (path, record["field"], record["occurrence"], tokens,
                                    allowed, wanted))
            fields_written += 1
            replacements.extend((t.start(), t.end(), before, after)
                                for t, before, after in zip(field.tokens, tokens, wanted))
            records.append((field, tokens, wanted))
        if not replacements:
            continue
        updated = replace_tokens(old_doc, replacements)
        # Prove the edit touched nothing except the two MP tokens.
        updated_fields = {(f.name, f.occurrence): f for f in source.parse_fields(updated)}
        inverse = []
        for field, tokens, wanted in records:
            now = updated_fields[(field.name, field.occurrence)]
            if [t.group() for t in now.tokens] != wanted:
                raise ValueError("write assertion failed: %s #%d" % (path, field.occurrence))
            inverse.extend((t.start(), t.end(), after, before)
                           for t, before, after in zip(now.tokens, tokens, wanted)
                           if before != after)
        if replace_tokens(updated, inverse) != old_doc:
            raise ValueError("Non-MP change detected: %s" % path)
        pending.append((path, old_doc, updated))
    # A conflict in any later file must not leave earlier files modified.
    for path, old_doc, _ in pending:
        if path.read_bytes().decode("utf-8") != old_doc:
            raise ValueError("Concurrent edit: %s" % path)
    for path, _, updated in pending:
        path.write_bytes(updated.encode("utf-8"))
        if path.read_bytes().decode("utf-8") != updated:
            raise ValueError("Write readback failed: %s" % path)
    return {"action": action, "files": len(recipe["changes"]),
            "fields": fields_written + fields_satisfied,
            "files_written": len(pending), "fields_written": fields_written,
            "already_satisfied_fields": fields_satisfied,
            "readback": "passed", "pvf_packed": False, "client_started": False}


def relabel(recipe, scale=SCALE):
    """Add per-field baseline/drift provenance to an existing recipe, in place.

    It never recomputes before/after: read_recipe already proved after == before x scale,
    so relabelling cannot change a single target value.
    """
    drift = annotate_fields(recipe["changes"], scale)
    recipe["legacy_drift"] = drift
    recipe["baseline_policy"] = ("baseline=live for every field; drift_from_recipe=true marks the "
                                 "fields whose live endpoints differ from skill_mp_patch.json new")
    recipe["relabelled"] = True
    return recipe, drift


def compat_manifest(recipe):
    """A schema-1 view of the same recipe for tools/verify_skill_archive.py."""
    changes = []
    for entry in recipe["changes"]:
        fields = [{"field": record["field"], "occurrence": record["occurrence"],
                   "mode": record["mode"], "scope": record["scope"],
                   "context_path": record["context_path"],
                   "old": record["before"], "new": record["after"]}
                  for record in entry["fields"]]
        changes.append({"file": entry["file"], "kind": "normal", "learnable_max": 0,
                        "fields": fields})
    return {"schema": 1, "kind": "consume-mp-scale-compat",
            "fields_changed": recipe["fields_changed"],
            "root": recipe.get("root"), "scale": recipe["scale"],
            "source": "generated from skill_mp_scale.json; input for verify_skill_archive.py",
            "changes": changes}


def endpoint_samples(recipe, limit=30):
    samples = []
    for entry in recipe["changes"]:
        for record in entry["fields"]:
            if len(samples) >= limit:
                return samples
            samples.append({"file": entry["file"], "occurrence": record["occurrence"],
                            "before": record["before"], "after": record["after"],
                            "changed": record["before"] != record["after"]})
    return samples


def main():
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("action", nargs="?", default="dry-run", choices=ACTIONS,
                    help="default: dry-run")
    ap.add_argument("--root", type=Path, default=PROJECT_ROOT,
                    help="115US project root, containing script/")
    ap.add_argument("--recipe", type=Path, default=DEFAULT_RECIPE)
    ap.add_argument("--paths", type=Path, default=DEFAULT_PATHS)
    ap.add_argument("--output", type=Path, help="Result JSON path")
    ap.add_argument("--scale", type=Decimal, default=SCALE,
                    help="plan: positive endpoint multiplier")
    args = ap.parse_args()

    if args.action == "plan":
        if args.recipe.exists():
            raise ValueError("Recipe already exists; refusing to re-plan from live values. "
                             "Use apply/verify/restore, or remove the recipe deliberately.")
        if args.paths.exists():
            raise ValueError("paths_scale.txt already exists; refusing to overwrite")
        if not args.scale.is_finite() or args.scale <= 0:
            raise ValueError("--scale must be a positive finite number")
        recipe = build_recipe(args.root, args.scale)
        args.recipe.parent.mkdir(parents=True, exist_ok=True)
        args.recipe.write_text(json.dumps(recipe, ensure_ascii=False, indent=1), encoding="utf-8")
        args.paths.write_text("\n".join(entry["file"] for entry in recipe["changes"]) + "\n",
                              encoding="utf-8")
        result = {key: value for key, value in recipe.items() if key != "changes"}
        result.update(recipe=str(args.recipe.resolve()), paths=str(args.paths.resolve()),
                      applied=False)
        if args.output:
            args.output.parent.mkdir(parents=True, exist_ok=True)
            args.output.write_text(json.dumps(result, ensure_ascii=False, indent=2),
                                   encoding="utf-8")
        print(json.dumps(result, ensure_ascii=False, indent=1))
        return

    if args.action == "compat":
        recipe = read_recipe(args.recipe, args.paths)
        if not args.output:
            raise ValueError("compat requires --output")
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(json.dumps(compat_manifest(recipe), ensure_ascii=False),
                               encoding="utf-8")
        print(json.dumps({"compat_manifest": str(args.output.resolve()),
                          "files": len(recipe["changes"]),
                          "fields_changed": recipe["fields_changed"]}, ensure_ascii=False))
        return

    if args.action == "relabel":
        recipe = read_recipe(args.recipe, args.paths)
        _, drift = relabel(recipe, Decimal(recipe["scale"]))
        args.recipe.write_text(json.dumps(recipe, ensure_ascii=False, indent=1), encoding="utf-8")
        result = {"action": "relabel", "recipe": str(args.recipe.resolve()),
                  "fields_total": recipe["fields_total"],
                  "live_matches_recipe_new": drift["live_matches_recipe_new"],
                  "live_differs_from_recipe_new": drift["live_differs_from_recipe_new"],
                  "files_with_drift": drift["files_with_drift"],
                  "endpoint_drift_bins": drift["endpoint_drift_bins"],
                  "target_values_unchanged": True}
        if args.output:
            args.output.parent.mkdir(parents=True, exist_ok=True)
            args.output.write_text(json.dumps(result, ensure_ascii=False, indent=2),
                                   encoding="utf-8")
        print(json.dumps(result, ensure_ascii=False, indent=1))
        return

    recipe = read_recipe(args.recipe, args.paths)
    if args.action == "dry-run":
        result = {"action": "dry-run", "root": str(args.root.resolve()),
                  "recipe": str(args.recipe.resolve()), "paths": str(args.paths.resolve()),
                  "scale": recipe["scale"], "rounding": ROUNDING,
                  **{key: value for key, value in recipe.items()
                     if key not in {"changes", "root", "schema", "kind"}},
                  "note": "dry-run reports the existing recipe only; "
                          "it never re-multiplies live values"}
    else:
        result = deploy(args.root / "script", recipe, args.action)
        result.update({"root": str(args.root.resolve()),
                       "recipe": str(args.recipe.resolve()), "paths": str(args.paths.resolve()),
                       "scale": recipe["scale"], "rounding": ROUNDING,
                       **{key: value for key, value in recipe.items()
                          if key not in {"changes", "root", "schema", "kind"}}})
    result["endpoint_samples"] = endpoint_samples(recipe)
    if args.output:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(json.dumps(result, ensure_ascii=False, indent=2), encoding="utf-8")
    slim = {key: value for key, value in result.items() if key != "endpoint_samples"}
    print(json.dumps(slim, ensure_ascii=False, indent=1))


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    main()
