"""Prepare/check/apply/revert the native Type315 finite quota XUI selection.

Writes only the low immediate byte of the two recorded MOV EBX instructions.
The shared guarded writer performs in-place readback without an EXE copy.
"""
from __future__ import annotations

import argparse
import importlib.util
import json
import os
from pathlib import Path

shared_path = Path(__file__).resolve().parents[1] / "basic-attack-scale" / "patch.py"
spec = importlib.util.spec_from_file_location("dnf115_guarded_patch", shared_path)
shared = importlib.util.module_from_spec(spec)
spec.loader.exec_module(shared)
PE = shared.PE

INSTRUCTIONS = (0x1455968BC, 0x1455969EA)
CONSUMERS = (
    (0x145596620, 0x145596D62, "native mode producer"),
    (0x141AD5E70, 0x141AD675C, "Type315 selector and native jump table"),
    (0x141AD6760, 0x141AD6A88, "native remaining quota text consumer"),
    (0x1455953B0, 0x1455954F1, "DGN character coin limit getter"),
    (0x1455959B0, 0x145595C87, "DGN coin limit getter and native overrides"),
    (0x1452AA4F1, 0x1452AA4F6, "NOTI32 invokes native mode producer"),
)


def prepare(client: Path) -> dict:
    pe = PE(str(client))
    writes = []
    for va in INSTRUCTIONS:
        if pe.read(va, 5) != bytes.fromhex("bb04000000"):
            raise ValueError(f"expected unpatched MOV EBX,4 at {va:#x}")
        writes.append({"name": f"finite-quota-mode-{va:x}", "va": hex(va + 1),
                       "foa": pe.foa(va + 1), "before_hex": "04", "after_hex": "01"})
    guards = []
    # Bind the complete producer/consumer regions, excluding only our bytes.
    mutable = sorted(int(w["va"], 16) for w in writes)
    for start, end, name in CONSUMERS:
        points = [p for p in mutable if start <= p < end]
        at = start
        for point in points + [end]:
            if point > at:
                guards.append({"name": name, "va": hex(at), "foa": pe.foa(at),
                               "expected_hex": pe.read(at, point - at).hex()})
            at = point + 1
    return {"schema": "dnf115-revive-coin-count-patch-v1",
            "client": str(client.resolve()), "file_size": pe.size,
            "image_base": hex(pe.image_base), "prepared_sha256": pe.sha256(),
            "guards": guards, "writes": writes,
            "instructions": [{"va": hex(va), "before_hex": "bb04000000",
                              "after_hex": "bb01000000"} for va in INSTRUCTIONS],
            "scope": "Two finite quota mode assignments select existing native mode1 instead of default-Normal mode4. All surrounding quota getters, gates, unlimited cmove0 and later native overrides remain byte-identical.",
            "status": "candidate; apply only after source mapping and independent review are recorded"}


def recover(client: Path, manifest: dict) -> dict:
    """Restore known before/after bytes, including a partial I/O failure."""
    shared.require_client_closed(client)
    current = shared.state(client, manifest)
    if any(row["state"] not in ("before", "after") for row in current["ranges"]):
        raise ValueError("recovery refuses an unknown mutable byte")
    with client.open("r+b") as file:
        if os.fstat(file.fileno()).st_size != manifest["file_size"]:
            raise ValueError("client file length changed before recovery")
        for guard in manifest["guards"]:
            expected = bytes.fromhex(guard["expected_hex"])
            file.seek(guard["foa"])
            if file.read(len(expected)) != expected:
                raise ValueError(f"consumer changed before recovery: {guard['va']}")
        changed = []
        # Validate every range before changing any; no arbitrary repair bytes.
        for write in reversed(manifest["writes"]):
            before, after = (bytes.fromhex(write[k]) for k in ("before_hex", "after_hex"))
            file.seek(write["foa"])
            found = file.read(len(before))
            if found not in (before, after):
                raise ValueError(f"unknown range before recovery: {write['name']}")
            if found == after:
                changed.append(write)
        for write in changed:
            file.seek(write["foa"])
            replacement = bytes.fromhex(write["before_hex"])
            if file.write(replacement) != len(replacement):
                raise OSError("short recovery write; repeat guarded recover")
            file.flush()
        os.fsync(file.fileno())
    result = shared.state(client, manifest)
    if result["state"] != "before":
        raise ValueError(f"recovery readback failed: {result['state']}")
    return result


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["prepare", "check", "apply", "revert", "recover"])
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, required=True)
    args = parser.parse_args()
    if args.command == "prepare":
        if args.manifest.exists():
            raise ValueError("manifest already exists; do not replace a recovery baseline")
        result = prepare(args.client)
        args.manifest.parent.mkdir(parents=True, exist_ok=True)
        args.manifest.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        print(json.dumps({"state": "prepared", "write_bytes": 2,
                          "manifest": str(args.manifest)}, ensure_ascii=False))
    else:
        manifest = shared.load_json(args.manifest)
        result = shared.state(args.client, manifest) if args.command == "check" else recover(args.client, manifest) if args.command == "recover" else shared.mutate(args.client, manifest, args.command == "revert")
        print(json.dumps(result, ensure_ascii=False))


if __name__ == "__main__":
    main()
