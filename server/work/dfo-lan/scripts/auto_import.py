"""Cold-start PVF → dungeon catalog synchronization for the 115US server.

Only Pvf110.Cli opens Script.pvf. The Go catalogsync binary parses the CLI's
typed record stream and creates a service-owned catalog; no inner PVF or
per-entry plaintext tree is written. A failed changed-source refresh aborts
startup while retaining the previous immutable bundle for recovery.
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import uuid

from catalog_snapshot import (SCHEMA, SHA256, CatalogRejected, active_bundle,
                              activate, file_sha256, record_failure,
                              require_current, source_fingerprint)
from worldmap_required import first_dungeon_section, ordinary_selection, selected_world_paths


def normalized(path: str) -> str:
    return re.sub(r"/+", "/", path.replace("\\", "/").strip().strip("/").lower())


def redirected(path: str) -> str | None:
    head, slash, base = path.rpartition("/")
    if base.startswith("(r)") or not base:
        return None
    return head + slash + "(r)" + base


def cli_environment(pvf: Path, skdat: Path, client_exe: Path, key_material: Path) -> dict[str, str]:
    env = os.environ.copy()
    env.update(PVF_PATH=str(pvf), PVF_SKDAT=str(skdat), PVF_CLIENT_EXE=str(client_exe),
               PVF_KEY_MATERIAL=str(key_material))
    return env


def cli_source_sha256(cli: Path, env: dict[str, str]) -> str:
    proc = subprocess.run(["dotnet", str(cli), "source-sha256"], env=env,
                          capture_output=True, text=True, encoding="utf-8", timeout=120)
    value = proc.stdout.strip()
    if proc.returncode or not SHA256.fullmatch(value):
        raise CatalogRejected(f"Pvf110.Cli source-sha256 failed rc={proc.returncode}: {proc.stderr[:500]}")
    return value


def _write_paths(path: Path, paths: list[str]) -> None:
    if len(paths) != len(set(paths)):
        raise CatalogRejected("duplicate exact PVF path in import request")
    path.write_text("".join(value + "\n" for value in paths), encoding="utf-8")


def cli_records(cli: Path, env: dict[str, str], stage: Path, label: str,
                paths: list[str], consume) -> tuple[int, list[str]]:
    """Stream one exact, bounded path batch into a consumer.

    not_found is returned for a later exact (r) retry. Any other error or a
    malformed/incomplete result aborts the candidate. CLI stdout is never
    saved as a plaintext dump.
    """
    path_file = stage / f"{label}.paths.txt"
    _write_paths(path_file, paths)
    stderr_file = stage / f"{label}.stderr.txt"
    requested = set(paths)
    seen: set[str] = set()
    missing: list[str] = []
    successes = 0
    with stderr_file.open("wb") as errors:
        process = subprocess.Popen(["dotnet", str(cli), "batch-json-records", str(path_file)],
                                   env=env, stdout=subprocess.PIPE, stderr=errors)
        assert process.stdout is not None
        for raw in process.stdout:
            try:
                row = json.loads(raw)
            except json.JSONDecodeError as exc:
                process.kill(); process.wait()
                raise CatalogRejected(f"CLI emitted malformed JSON in {label}: {exc}") from exc
            path = normalized(row.get("path", ""))
            if path not in requested or path in seen:
                process.kill(); process.wait()
                raise CatalogRejected(f"CLI returned unexpected or duplicate path {path!r} in {label}")
            seen.add(path)
            if row.get("error") == "not_found":
                missing.append(path)
                continue
            if row.get("error"):
                process.kill(); process.wait()
                raise CatalogRejected(f"CLI {label} {path}: {row['error']}")
            if row.get("data_type") != 1 or not SHA256.fullmatch(row.get("body_sha256", "")):
                process.kill(); process.wait()
                raise CatalogRejected(f"CLI {label} invalid script record {path}")
            try:
                consume(raw, row)
            except Exception:
                process.kill(); process.wait()
                raise
            successes += 1
        rc = process.wait()
    if seen != requested:
        raise CatalogRejected(f"CLI {label} omitted {len(requested - seen)} requested paths")
    if rc != 0 and not missing:
        raise CatalogRejected(f"CLI {label} failed rc={rc}; see {stderr_file}")
    if rc == 0 and missing:
        raise CatalogRejected(f"CLI {label} returned missing rows with success exit code")
    return successes, missing


def with_redirect_retry(cli: Path, env: dict[str, str], stage: Path,
                        label: str, paths: list[str], consume) -> tuple[int, list[str]]:
    primary_ok, missing = cli_records(cli, env, stage, label, paths, consume)
    redirects = {redirected(path): path for path in missing if redirected(path)}
    if not redirects:
        return primary_ok, missing
    retry_ok, retry_missing = cli_records(cli, env, stage, label + "-r", list(redirects), consume)
    unresolved = [path for path in missing if redirected(path) is None or redirected(path) in retry_missing]
    return primary_ok + retry_ok, unresolved


def _parse_index(record: dict, name: str) -> dict[str, str]:
    cells = record.get("cells")
    if not isinstance(cells, list) or len(cells) % 2:
        raise CatalogRejected(f"invalid {name} index cells")
    rows: dict[str, str] = {}
    for at in range(0, len(cells), 2):
        number, path = cells[at:at + 2]
        if number.get("type") != 0 or type(number.get("value")) is not int or number["value"] < 0:
            raise CatalogRejected(f"invalid {name} index ID at cell {at}")
        if path.get("type") != 6 or not isinstance(path.get("text"), str):
            raise CatalogRejected(f"invalid {name} index path at cell {at + 1}")
        key = str(number["value"])
        if key in rows:
            raise CatalogRejected(f"duplicate {name} index ID {key}")
        rows[key] = normalized(path["text"])
    if not rows:
        raise CatalogRejected(f"empty {name} index")
    return rows


def _builder(binary: Path, arguments: list[str], writer) -> None:
    process = subprocess.Popen([str(binary), *arguments], stdin=subprocess.PIPE,
                               stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    assert process.stdin is not None
    try:
        writer(process.stdin)
        process.stdin.close()
        stderr = process.stderr.read() if process.stderr is not None else b""
        stdout = process.stdout.read() if process.stdout is not None else b""
        rc = process.wait()
    except Exception:
        process.kill(); process.wait()
        raise
    finally:
        for stream in (process.stdin, process.stdout, process.stderr):
            if stream is not None and not stream.closed:
                stream.close()
    if rc:
        raise CatalogRejected(f"catalogsync builder rc={rc}: {(stderr or stdout)[:700].decode(errors='replace')}")


def _feed_paths(cli: Path, env: dict[str, str], stage: Path, label: str,
                paths: list[str], output, inspect=None) -> tuple[int, list[str]]:
    def consume(raw: bytes, record: dict) -> None:
        output.write(raw)
        if inspect is not None:
            inspect(record)
    return with_redirect_retry(cli, env, stage, label, paths, consume)


def sync(project: Path, profile: Path, client_dir: Path, cli: Path, builder: Path,
         bundle_root: Path) -> Path:
    config = json.loads(profile.read_text(encoding="utf-8-sig"))
    pvf = Path(config["pvfPath"])
    skdat = Path(config["pvfSkdatPath"])
    client_exe = Path(config["pvfClientKeyExe"])
    key_material = Path(config["pvfKeyMaterial"])
    if pvf.resolve().parent != client_dir.resolve() or not cli.is_file() or not builder.is_file():
        raise CatalogRejected("profile client directory or import tools are invalid")
    env = cli_environment(pvf, skdat, client_exe, key_material)
    hasher = lambda _: cli_source_sha256(cli, env)
    current = source_fingerprint(pvf, skdat, client_exe, hasher)
    inputs = {"profile_sha256": file_sha256(profile),
              "key_material_sha256": file_sha256(key_material),
              "synchronizer_sha256": file_sha256(Path(__file__)),
              "discovery_sha256": file_sha256(Path(__file__).with_name("worldmap_required.py")),
              "publisher_sha256": file_sha256(Path(__file__).with_name("catalog_snapshot.py"))}
    tool_hashes = {"cli_sha256": file_sha256(cli), "builder_sha256": file_sha256(builder)}
    previous = active_bundle(bundle_root)
    if previous and previous.get("source") == current:
        folder = require_current(bundle_root, pvf, skdat, client_exe, hasher)
        prior_manifest = json.loads((folder / "manifest.json").read_text(encoding="utf-8"))
        if prior_manifest.get("inputs") == inputs and all(prior_manifest.get("import", {}).get(key) == value for key, value in tool_hashes.items()):
            return folder / "dungeons.json"

    # Describe the PVF read for this build; other domains' historical source
    # labels do not constrain current dungeon/map records.
    source_checksum = current["pvf_sha256"]
    stage = bundle_root / "versions" / (".candidate-" + uuid.uuid4().hex)
    stage.mkdir(parents=True)
    try:
        index_records: dict[str, dict] = {}
        def hold(_raw: bytes, row: dict) -> None:
            index_records[normalized(row["path"])] = row
        count, missing = cli_records(cli, env, stage, "indices", ["list/dungeon.lst", "list/map.lst", "list/worldmap.lst"], hold)
        if count != 3 or missing:
            raise CatalogRejected("required dungeon/map/worldmap source index is missing")
        dgn_index = _parse_index(index_records["list/dungeon.lst"], "dungeon")
        map_index = _parse_index(index_records["list/map.lst"], "map")
        world_index = _parse_index(index_records["list/worldmap.lst"], "worldmap")
        world_paths = selected_world_paths(world_index)
        world_first_ids: set[int] = set()
        def world_consume(_raw: bytes, row: dict) -> None:
            world_first_ids.update(first_dungeon_section(row["cells"]))
        world_count, world_missing = with_redirect_retry(cli, env, stage, "worldmaps", world_paths, world_consume)
        if world_missing or world_count != len(world_paths) or not world_first_ids:
            raise CatalogRejected(f"worldmap discovery incomplete: paths={len(world_paths)} read={world_count} absent={world_missing[:5]}")
        unknown_world_dungeons = sorted(world_first_ids - {int(value) for value in dgn_index})
        if previous:
            old_world = json.loads((bundle_root / "versions" / previous["version"] /
                                    "worldmap-consumers.json").read_text(encoding="utf-8"))
            new_unknown = sorted(set(unknown_world_dungeons) -
                                 set(old_world["unindexed_world_dungeon_ids"]))
            if new_unknown:
                raise CatalogRejected(f"new worldmap dungeon IDs lack a dungeon index: {new_unknown[:8]}")
        (stage / "dungeon-index.json").write_text(json.dumps(dgn_index, separators=(",", ":")), encoding="utf-8")
        (stage / "map-index.json").write_text(json.dumps(map_index, separators=(",", ":")), encoding="utf-8")
        dgn_paths = list(dict.fromkeys(dgn_index.values()))
        partial, needs = stage / "partial.json", stage / "needed.json"
        stats = {}
        by_dgn_path: dict[str, list[int]] = {}
        for raw_id, path in dgn_index.items():
            by_dgn_path.setdefault(path, []).append(int(raw_id))
        required: set[int] = set()
        world_classification: dict[int, str] = {}
        def inspect_dungeon(row: dict) -> None:
            path = normalized(row["path"])
            ids = by_dgn_path.get(path)
            if ids is None:
                base = path.rsplit("/", 1)[-1]
                if base.startswith("(r)"):
                    plain = path[:-len(base)] + base[3:]
                    ids = by_dgn_path.get(plain)
            for dungeon_id in ids or []:
                if dungeon_id not in world_first_ids:
                    continue
                ordinary, reason = ordinary_selection(path, row["cells"])
                world_classification[dungeon_id] = reason
                if ordinary:
                    required.add(dungeon_id)

        def build_first(pipe) -> None:
            stats["dgn_ok"], stats["dgn_absent"] = _feed_paths(cli, env, stage, "dungeons", dgn_paths, pipe, inspect_dungeon)
        _builder(builder, ["-phase", "dungeons", "-index", str(stage / "dungeon-index.json"),
                           "-map-index", str(stage / "map-index.json"),
                           "-output", str(partial), "-needs", str(needs), "-source", str(pvf),
                           "-source-size", str(pvf.stat().st_size), "-compat-checksum", source_checksum], build_first)
        if not required:
            raise CatalogRejected("no ordinary dungeon consumers discovered from current worldmap")
        (stage / "worldmap-consumers.json").write_text(json.dumps({"worldmaps": len(world_paths),
            "first_section_ids": len(world_first_ids), "required_ids": sorted(required),
            "unindexed_world_dungeon_ids": unknown_world_dungeons,
            "classification": world_classification}, ensure_ascii=False, separators=(",", ":")), encoding="utf-8")
        (stage / "required-ids.json").write_text(json.dumps(sorted(required), separators=(",", ":")), encoding="utf-8")
        map_ids = json.loads(needs.read_text(encoding="utf-8"))
        if not isinstance(map_ids, list) or not map_ids:
            raise CatalogRejected("builder returned no map dependencies")
        absent_index = [ident for ident in map_ids if str(ident) not in map_index]
        if absent_index:
            raise CatalogRejected(f"{len(absent_index)} referenced maps absent from list/map.lst: {absent_index[:8]}")
        map_paths = list(dict.fromkeys(map_index[str(ident)] for ident in map_ids))
        result, report_path = stage / "dungeons.json", stage / "coverage.json"
        def build_second(pipe) -> None:
            stats["map_ok"], stats["map_absent"] = _feed_paths(cli, env, stage, "maps", map_paths, pipe)
        _builder(builder, ["-phase", "maps", "-index", str(stage / "map-index.json"),
                           "-partial", str(partial), "-output", str(result), "-report", str(report_path),
                           "-required", str(stage / "required-ids.json")], build_second)
        report = json.loads(report_path.read_text(encoding="utf-8"))
        skipped = report.get("skipped") or []
        absent_required = sorted(required - set(report["dungeon_ids"]))
        unexpected = []
        for reason in skipped:
            found = re.match(r"dungeon (\d+):", reason)
            if not found or int(found.group(1)) in required:
                unexpected.append(reason)
        if unexpected or absent_required or stats["dgn_absent"] or stats["map_absent"] or report.get("required_select_failures") or report.get("unsafe_missing_maps"):
            raise CatalogRejected(f"required import gaps: required_absent={absent_required[:8]} dungeon={unexpected[:5]} missing_dgn={stats['dgn_absent'][:5]} missing_map={stats['map_absent'][:5]}")
        stable_inputs = {
            "profile_sha256": profile,
            "key_material_sha256": key_material,
            "synchronizer_sha256": Path(__file__),
            "discovery_sha256": Path(__file__).with_name("worldmap_required.py"),
            "publisher_sha256": Path(__file__).with_name("catalog_snapshot.py"),
        }
        if any(file_sha256(path) != inputs[name] for name, path in stable_inputs.items()):
            raise CatalogRejected("catalog source or importer changed during import")
        if file_sha256(cli) != tool_hashes["cli_sha256"] or file_sha256(builder) != tool_hashes["builder_sha256"]:
            raise CatalogRejected("catalog import tool changed during import")
        manifest = {"schema": SCHEMA, "source": current,
                    "inputs": inputs,
                    "catalogs": {"dungeons": {"file": "dungeons.json", "sha256": file_sha256(result)}},
                    "coverage": {"dungeons": report["dungeons"], "missing_maps": len(report["missing_maps"]),
                                 "index_dungeons": len(dgn_index), "referenced_maps": report["referenced_maps"],
                                 "skipped": len(skipped), "pending_mazes": report["pending_mazes"],
                                 "isolated_missing_maps": len(report["unindexed_maps"]),
                                 "required_dungeons": len(required), "worldmaps": len(world_paths),
                                 "unindexed_world_dungeon_ids": len(unknown_world_dungeons)},
                    "import": {**tool_hashes,
                               "index_body_sha256": {name: row["body_sha256"] for name, row in index_records.items()},
                               "rounds": stats}}
        (stage / "manifest.json").write_text(json.dumps(manifest, ensure_ascii=False, separators=(",", ":")), encoding="utf-8")
        pointer = activate(stage, bundle_root, pvf, skdat, client_exe, hasher)
        return bundle_root / "versions" / pointer["version"] / "dungeons.json"
    except Exception as exc:
        record_failure(bundle_root, str(exc), current)
        # A rejected build can contain hundreds of megabytes of typed map
        # records. Keep the bounded failure status, not the incomplete bundle.
        try:
            if stage.exists() and stage.resolve().parent == (bundle_root / "versions").resolve() and stage.name.startswith(".candidate-"):
                shutil.rmtree(stage)
        except OSError:
            pass
        raise


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--project", type=Path, required=True)
    parser.add_argument("--profile", type=Path, required=True)
    parser.add_argument("--client-dir", type=Path, required=True)
    parser.add_argument("--cli", type=Path, required=True)
    parser.add_argument("--builder", type=Path, required=True)
    parser.add_argument("--bundle-root", type=Path, required=True)
    args = parser.parse_args()
    try:
        path = sync(args.project, args.profile, args.client_dir, args.cli, args.builder,
                    args.bundle_root)
    except Exception as exc:
        print(f"catalog auto-import failed: {exc}", file=sys.stderr)
        return 2
    print(json.dumps({"state": "ready", "dungeon_catalog": str(path)}, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    sys.exit(main())
