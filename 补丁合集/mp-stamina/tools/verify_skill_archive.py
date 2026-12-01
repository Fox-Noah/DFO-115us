#!/usr/bin/env python3
"""Stream exact changed paths through the official PVF CLI; retain no export tree."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import time

import skill_mp as source
from script_cells import canonical_cells, archive_cells

def equivalent(expected, actual):
    if len(expected) != len(actual):
        return False, f"cell count {len(expected)} != {len(actual)}"
    for index, (left, right) in enumerate(zip(expected, actual)):
        if left != right:
            return False, f"cell {index}: {left!r} != {right!r}"
    return True, ""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=source.PROJECT_ROOT)
    parser.add_argument("--manifest", type=Path, default=source.DEFAULT_MANIFEST)
    parser.add_argument("--paths", type=Path, default=source.DEFAULT_PATHS)
    parser.add_argument("--output", type=Path, required=True, help="Task result JSON path")
    args = parser.parse_args()
    root = args.root.resolve()
    manifest = source.read_manifest(args.manifest, args.paths)
    if args.output.resolve() in {args.manifest.resolve(), args.paths.resolve()}:
        raise ValueError("Verification result cannot overwrite deployment data")
    args.output.parent.mkdir(parents=True, exist_ok=True)
    paths = args.paths.read_text("utf-8").splitlines()
    expected_paths = {item["file"] for item in manifest["changes"]}
    if len(paths) != len(expected_paths) or set(paths) != expected_paths:
        raise ValueError("paths.txt differs from exact changed path set")
    source.verify_or_restore(root / "script", manifest)
    env = dict(os.environ, PVF_PATH=str(root / "Script.pvf"),
               PVF_SKDAT=str(root / "sk.dat"), PVF_CLIENT_EXE=str(root / "DFO.exe"))
    command = [str(root / "Server/server/work/dfo-lan/bin/pvf-sync.exe"),
               "batch-json-records", str(args.paths.resolve())]
    started = time.monotonic()
    checked = set()
    tags = numbers = total_cells = unchanged_maintain = 0
    failures = []
    with args.output.with_suffix(".stderr.log").open("w", encoding="utf-8") as error_log:
        process = subprocess.Popen(command, cwd=root, env=env, stdout=subprocess.PIPE,
                                   stderr=error_log, text=True, encoding="utf-8")
        for line in process.stdout:
            try:
                record = json.loads(line)
            except json.JSONDecodeError:
                failures.append({"error": "non-JSON output", "sample": line[:200]})
                continue
            path = record.get("path")
            if path not in expected_paths or path in checked or "cells" not in record:
                failures.append({"path": path, "error": "unexpected/duplicate/error record"})
                continue
            checked.add(path)
            doc = (root / "script" / path).read_bytes().decode("utf-8-sig")
            expected = list(canonical_cells(doc))
            actual = list(archive_cells(record))
            passed, error = equivalent(expected, actual)
            if not passed:
                failures.append({"path": path, "error": error})
            tags += sum(kind == 3 for kind, _ in expected)
            numbers += sum(kind in (0, 2) for kind, _ in expected)
            total_cells += len(expected)
            unchanged_maintain += sum(f.name == "maintain mp" for f in source.parse_fields(doc))
        code = process.wait()
    missing = sorted(expected_paths - checked)
    result = {
        "official_command": command,
        "root": str(root), "manifest": str(args.manifest.resolve()),
        "paths": str(args.paths.resolve()),
        "exit_code": code, "files": len(checked), "expected_files": len(expected_paths),
        "changed_consume_mp_fields": manifest["fields_changed"],
        "unchanged_maintain_mp_fields_in_changed_files": unchanged_maintain,
        "all_tags_compared": tags, "all_numeric_cells_compared": numbers,
        "all_typed_cells_compared": total_cells,
        "scope": "every type and value in each changed source vs deployed archive, including RAW, strings, references and all numeric cells; MP manifest source readback included",
        "float_comparison": "exact native F32 bit pattern",
        "missing": missing, "failures": failures,
        "elapsed_seconds": round(time.monotonic() - started, 3),
        "passed": code == 0 and not missing and not failures,
        "client_started": False,
    }
    args.output.write_text(json.dumps(result, ensure_ascii=False, indent=2), "utf-8")
    print(json.dumps({**result, "failures": failures[:5], "failure_count": len(failures)}, ensure_ascii=False, indent=2))
    raise SystemExit(0 if result["passed"] else 1)


if __name__ == "__main__":
    main()
