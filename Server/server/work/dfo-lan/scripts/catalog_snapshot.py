"""Publish a validated, immutable server catalog bundle.

This module never reads PVF entries. A producer must use Pvf110.Cli to
create the candidate catalogs; this module verifies and activates its result.
It is intentionally usable from the existing Python launcher before wireprobe
starts, so a failed import cannot replace the last accepted bundle.
"""

from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import re
import time
import uuid
from typing import Callable


SCHEMA = "dnf115-catalog-bundle-v1"
SHA256 = re.compile(r"^[0-9a-f]{64}$")


class CatalogRejected(ValueError):
    pass


def file_sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(4 * 1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def source_fingerprint(pvf: Path, skdat: Path, client_exe: Path,
                       pvf_hasher: Callable[[Path], str] | None = None) -> dict[str, str]:
    """Hash the read-only input trio; production supplies CLI PVF hashing."""
    files = {"pvf_sha256": pvf, "skdat_sha256": skdat, "client_exe_sha256": client_exe}
    for path in files.values():
        if not path.is_file():
            raise CatalogRejected(f"source missing: {path}")
    result = {"pvf_sha256": pvf_hasher(pvf) if pvf_hasher else file_sha256(pvf),
              "skdat_sha256": file_sha256(skdat), "client_exe_sha256": file_sha256(client_exe)}
    if any(not SHA256.fullmatch(value) for value in result.values()):
        raise CatalogRejected("invalid source digest")
    return result


def _read_json(path: Path) -> dict:
    try:
        with path.open("r", encoding="utf-8") as stream:
            obj = json.load(stream)
    except (OSError, UnicodeError, json.JSONDecodeError) as exc:
        raise CatalogRejected(f"invalid JSON {path}: {exc}") from exc
    if not isinstance(obj, dict):
        raise CatalogRejected(f"expected object in {path}")
    return obj


def _atomic_json(path: Path, value: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_name(f".{path.name}.{uuid.uuid4().hex}.tmp")
    try:
        with temporary.open("w", encoding="utf-8", newline="\n") as stream:
            json.dump(value, stream, ensure_ascii=False, sort_keys=True, separators=(",", ":"))
            stream.write("\n")
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temporary, path)
    finally:
        temporary.unlink(missing_ok=True)


def _catalog_path(staged: Path, name: str) -> Path:
    if not name or Path(name).name != name or name in {".", ".."}:
        raise CatalogRejected(f"invalid catalog filename: {name!r}")
    if Path(name).suffix.lower() != ".json":
        raise CatalogRejected(f"catalog must be JSON: {name!r}")
    return staged / name


def dungeon_closure(path: Path) -> dict[str, int]:
    """Require complete maps for every playable maze; retain isolated mazes."""
    catalog = _read_json(path)
    dungeons = catalog.get("dungeons")
    maps = catalog.get("maps")
    if not isinstance(dungeons, dict) or not dungeons or not isinstance(maps, dict):
        raise CatalogRejected("dungeon catalog has no dungeons or map table")
    missing: dict[int, list[str]] = {}
    isolated_missing: set[int] = set()
    referenced: set[int] = set()
    pending_mazes = 0

    def need(value: object, origin: str, isolated: bool) -> None:
        if type(value) is not int or value < 0:
            raise CatalogRejected(f"invalid map id at {origin}: {value!r}")
        if value == 0:
            return
        referenced.add(value)
        if str(value) not in maps:
            if isolated:
                isolated_missing.add(value)
            else:
                missing.setdefault(value, []).append(origin)

    for key, dungeon in dungeons.items():
        if not isinstance(dungeon, dict) or dungeon.get("ID", dungeon.get("id")) != int(key):
            raise CatalogRejected(f"dungeon key mismatch: {key}")
        mazes = dungeon.get("Mazes", dungeon.get("mazes"))
        if not isinstance(mazes, list) or not mazes:
            raise CatalogRejected(f"dungeon {key} lacks parsed mazes; rebuild through ParseDungeon")
        for maze in mazes:
            if not isinstance(maze, dict):
                raise CatalogRejected(f"invalid maze in dungeon {key}")
            pending = maze.get("Pending", maze.get("pending")) or []
            if pending:
                pending_mazes += 1
            rooms = maze.get("Rooms", maze.get("rooms"))
            if (not isinstance(rooms, list) or not rooms) and not pending:
                raise CatalogRejected(f"dungeon {key} has no parsed rooms")
            for room in rooms or []:
                if not isinstance(room, dict):
                    raise CatalogRejected(f"invalid room in dungeon {key}")
                need(room.get("Map", room.get("map")), f"dungeon {key} room", bool(pending))
                for alternative in room.get("alternates") or []:
                    need(alternative, f"dungeon {key} alternate", bool(pending))
            for layer in maze.get("layers") or []:
                if not isinstance(layer, dict):
                    raise CatalogRejected(f"invalid layer in dungeon {key}")
                for map_id in layer.get("maps") or []:
                    need(map_id, f"dungeon {key} layer", bool(pending))
    if missing:
        examples = ", ".join(f"{map_id} ({origins[0]})" for map_id, origins in sorted(missing.items())[:8])
        raise CatalogRejected(f"{len(missing)} referenced maps absent: {examples}")
    return {"dungeons": len(dungeons), "maps": len(maps), "referenced_maps": len(referenced),
            "pending_mazes": pending_mazes, "isolated_missing_maps": len(isolated_missing)}


def validate_candidate(staged: Path, expected_source: dict[str, str]) -> dict:
    """Validate one complete candidate before any active pointer is moved."""
    manifest = _read_json(staged / "manifest.json")
    if manifest.get("schema") != SCHEMA or manifest.get("source") != expected_source:
        raise CatalogRejected("candidate source differs from the current PVF input trio")
    files = manifest.get("catalogs")
    if not isinstance(files, dict) or "dungeons" not in files:
        raise CatalogRejected("candidate lacks the dungeon domain")
    for domain, row in files.items():
        if not isinstance(domain, str) or not isinstance(row, dict):
            raise CatalogRejected("invalid catalog manifest row")
        path = _catalog_path(staged, row.get("file", ""))
        expected = row.get("sha256")
        if not isinstance(expected, str) or not SHA256.fullmatch(expected):
            raise CatalogRejected(f"invalid digest for {domain}")
        if not path.is_file() or file_sha256(path) != expected:
            raise CatalogRejected(f"catalog digest mismatch: {domain}")
    report = dungeon_closure(_catalog_path(staged, files["dungeons"]["file"]))
    declared = manifest.get("coverage")
    if not isinstance(declared, dict) or declared.get("dungeons") != report["dungeons"]:
        raise CatalogRejected("declared dungeon coverage does not match payload")
    if declared.get("missing_maps") != 0:
        raise CatalogRejected("producer reported unresolved map dependencies")
    if declared.get("pending_mazes") != report["pending_mazes"]:
        raise CatalogRejected("declared pending maze count does not match payload")
    if declared.get("isolated_missing_maps", 0) != report["isolated_missing_maps"]:
        raise CatalogRejected("declared isolated map count does not match payload")
    return report


def active_bundle(root: Path) -> dict | None:
    pointer = root / "active.json"
    if not pointer.is_file():
        return None
    value = _read_json(pointer)
    version = value.get("version")
    if not isinstance(version, str) or not SHA256.fullmatch(version):
        raise CatalogRejected("invalid active bundle pointer")
    if not (root / "versions" / version / "manifest.json").is_file():
        raise CatalogRejected("active bundle target is missing")
    return value


def activate(staged: Path, root: Path, pvf: Path, skdat: Path, client_exe: Path,
             pvf_hasher: Callable[[Path], str] | None = None) -> dict:
    """Publish a staged bundle and atomically switch the next boot to it.

    The old version stays on disk. If validation or input stability fails,
    active.json remains unchanged. The caller must not launch new sessions
    from a stale version after a changed-PVF failure.
    """
    before = source_fingerprint(pvf, skdat, client_exe, pvf_hasher)
    report = validate_candidate(staged, before)
    after = source_fingerprint(pvf, skdat, client_exe, pvf_hasher)
    if before != after:
        raise CatalogRejected("PVF input trio changed during import; retry from a fresh source")
    version = file_sha256(staged / "manifest.json")
    versions = root / "versions"
    versions.mkdir(parents=True, exist_ok=True)
    destination = versions / version
    if destination.exists():
        validate_candidate(destination, before)
    else:
        if staged.resolve().parent != versions.resolve():
            raise CatalogRejected("candidate must be staged beside version directories for atomic rename")
        os.replace(staged, destination)
    pointer = {"schema": SCHEMA, "version": version, "source": before,
               "coverage": report, "activated_at_unix": int(time.time())}
    _atomic_json(root / "active.json", pointer)
    _atomic_json(root / "status.json", {"state": "ready", "version": version, "coverage": report})
    return pointer


def require_current(root: Path, pvf: Path, skdat: Path, client_exe: Path,
                    pvf_hasher: Callable[[Path], str] | None = None) -> Path:
    """Fail closed when an old bundle is no longer valid for the client input."""
    pointer = active_bundle(root)
    if pointer is None:
        raise CatalogRejected("no published catalog bundle")
    current = source_fingerprint(pvf, skdat, client_exe, pvf_hasher)
    if pointer.get("source") != current:
        record_failure(root, "active bundle differs from current client input", current, "stale_source")
        raise CatalogRejected("active catalog source differs from current client PVF")
    destination = root / "versions" / pointer["version"]
    validate_candidate(destination, current)
    return destination


def record_failure(root: Path, reason: str, expected_source: dict[str, str] | None = None,
                   state: str = "import_failed") -> None:
    """Expose failure without changing active.json or deleting the last good data."""
    if state not in {"import_failed", "stale_source"}:
        raise ValueError("invalid failure state")
    _atomic_json(root / "status.json", {"state": state, "reason": reason,
                                         "source": expected_source, "at_unix": int(time.time())})
