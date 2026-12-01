"""Prepare/check/apply/revert two clone-aware native factory branches.

Only exact guarded ranges are written in place. No EXE/PVF copy or game launch.
"""
from __future__ import annotations

import argparse
import json
import os
import struct
import sys
from pathlib import Path

sys.path.insert(0, "D:/Game/DNF/通用工具区/逆向工具/pe_static")
from pe_reverse import PE


def rel32(opcode: bytes, instruction_va: int, destination_va: int) -> bytes:
    displacement = destination_va - (instruction_va + len(opcode) + 4)
    return opcode + struct.pack("<i", displacement)


def load_json(path: Path) -> dict:
    return json.loads(path.read_text(encoding="utf-8-sig"))


def prepare(client: Path, config_path: Path) -> dict:
    config = load_json(config_path)
    pe = PE(str(client))
    hook = int(config["fallback_va"], 16)
    cave = int(config["cave_va"], 16)
    original = bytes.fromhex(config["fallback_expected_hex"])
    if pe.image_base != int(config["image_base"], 16):
        raise ValueError("image base differs from current consumer contract")
    if len(original) != 7 or pe.read(hook, 7) != original:
        raise ValueError("native fallback CMP bytes differ")
    stub = bytearray()
    guards = []
    for alias in config["aliases"]:
        native_case = int(alias["native_case_va"], 16)
        expected_ctor = int(alias["native_ctor_va"], 16)
        # The reused native case allocates its original actor size, takes
        # the unchanged render ID from r14d and then calls the dedicated ctor.
        instructions = pe.dis(native_case, count=12, max_bytes=80)
        ctor_calls = [i for i in instructions if i.mnemonic == "call"
                      and i.op_str == hex(expected_ctor)]
        if not ctor_calls or not any(i.mnemonic == "mov" and i.op_str == "edx, r14d"
                                     for i in instructions):
            raise ValueError("native case no longer passes the render template to ctor")
        if instructions[0].mnemonic != "mov" or instructions[0].op_str != f"ecx, {alias['actor_bytes']:#x}":
            raise ValueError("native actor allocation size differs")
        guard_size = ctor_calls[0].address + ctor_calls[0].size - native_case
        guards.append({"va": hex(native_case), "foa": pe.foa(native_case),
                       "expected_hex": pe.read(native_case, guard_size).hex()})
        # CMP r14d, exact render ID; JE to the original native case.
        stub.extend(b"\x41\x81\xfe" + struct.pack("<I", alias["render_template"]))
        stub.extend(rel32(b"\x0f\x84", cave + len(stub), native_case))
    # All other IDs replay the exact original CMP. Returning to +7 keeps
    # original JG/JE and their flags, stack and nonvolatile registers intact.
    stub.extend(original)
    stub.extend(rel32(b"\xe9", cave + len(stub), hook + len(original)))
    if len(stub) > config["cave_capacity"]:
        raise ValueError("stub exceeds the observed zero slot")
    section = pe.section(cave)
    end_rva = cave + len(stub) - pe.image_base
    if not section or not section["chars"] & 0x20000000:
        raise ValueError("slot is not executable")
    if end_rva > section["vaddr"] + section["vsize"]:
        raise ValueError("stub exceeds the declared VirtualSize")
    if pe.read(cave, len(stub)) != bytes(len(stub)):
        raise ValueError("slot is occupied")
    if pe.pdata_range(cave) is not None or pe.pdata_range(cave + len(stub) - 1) is not None:
        raise ValueError("slot overlaps an existing unwind function")
    hook_body = rel32(b"\xe9", hook, cave) + b"\x90\x90"
    return {
        "schema": "dnf115-native-monster-alias-patch-v1",
        "client": str(client.resolve()), "file_size": pe.size,
        "image_base": hex(pe.image_base), "config": str(config_path.resolve()),
        "aliases": config["aliases"], "unmodified_native_case_guards": guards,
        "writes": [
            {"name": "stub", "va": hex(cave), "foa": pe.foa(cave),
             "before_hex": bytes(len(stub)).hex(), "after_hex": stub.hex()},
            {"name": "hook", "va": hex(hook), "foa": pe.foa(hook),
             "before_hex": original.hex(), "after_hex": hook_body.hex()}
        ],
        "unchanged": ["PE headers", "section layout", "file length", "certificate overlay",
                      "native JG/JE bytes", "MOB definitions", "r14d render template", "rank and level"]
    }


def state(client: Path, manifest: dict) -> dict:
    pe = PE(str(client))
    if pe.size != manifest["file_size"] or hex(pe.image_base) != manifest["image_base"]:
        raise ValueError("client layout differs from prepared input")
    for guard in manifest["unmodified_native_case_guards"]:
        expected = bytes.fromhex(guard["expected_hex"])
        if pe.read(int(guard["va"], 16), len(expected)) != expected:
            raise ValueError(f"native case changed: {guard['va']}")
    rows = []
    for write in manifest["writes"]:
        before = bytes.fromhex(write["before_hex"])
        after = bytes.fromhex(write["after_hex"])
        if len(before) != len(after):
            raise ValueError("patch cannot resize a range")
        current = pe.read(int(write["va"], 16), len(before))
        if pe.foa(int(write["va"], 16)) != write["foa"]:
            raise ValueError("VA/FOA mapping differs")
        rows.append({"name": write["name"], "state": "before" if current == before
                     else "after" if current == after else "different",
                     "va": write["va"], "bytes": len(before)})
    states = {r["state"] for r in rows}
    return {"state": next(iter(states)) if len(states) == 1 else "mixed", "ranges": rows}


def require_client_closed(client: Path) -> None:
    import psutil
    wanted = os.path.normcase(str(client.resolve()))
    for process in psutil.process_iter(["pid", "exe"]):
        executable = process.info.get("exe")
        if executable and os.path.normcase(os.path.abspath(executable)) == wanted:
            raise RuntimeError(f"user must exit this client before patching; PID {process.pid}")


def mutate(client: Path, manifest: dict, revert: bool) -> dict:
    require_client_closed(client)
    current = state(client, manifest)
    wanted = "after" if revert else "before"
    if current["state"] != wanted:
        raise ValueError(f"expected {wanted} exact ranges, found {current['state']}")
    ordered = list(reversed(manifest["writes"])) if revert else manifest["writes"]
    with client.open("r+b") as file:
        # Recheck all ranges on the same file handle before writing anything.
        for write in ordered:
            expected = bytes.fromhex(write["after_hex"] if revert else write["before_hex"])
            file.seek(write["foa"])
            if file.read(len(expected)) != expected:
                raise ValueError(f"range changed before write: {write['name']}")
        for write in ordered:
            replacement = bytes.fromhex(write["before_hex"] if revert else write["after_hex"])
            file.seek(write["foa"])
            file.write(replacement)
            file.flush()
        os.fsync(file.fileno())
    result = state(client, manifest)
    expected_result = "before" if revert else "after"
    if result["state"] != expected_result:
        raise ValueError(f"readback failed: {result['state']}")
    return result


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=("prepare", "check", "apply", "revert"))
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument("--config", type=Path, default=Path(__file__).with_name("aliases.json"))
    args = parser.parse_args()
    if args.command == "prepare":
        result = prepare(args.client, args.config)
        args.manifest.parent.mkdir(parents=True, exist_ok=True)
        args.manifest.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        print(json.dumps({"state": "prepared", "manifest": str(args.manifest),
                          "ranges": len(result["writes"]),
                          "patch_bytes": sum(len(bytes.fromhex(w["after_hex"])) for w in result["writes"])}, ensure_ascii=False))
    else:
        manifest = load_json(args.manifest)
        result = state(args.client, manifest) if args.command == "check" else mutate(args.client, manifest, args.command == "revert")
        print(json.dumps(result, ensure_ascii=False))


if __name__ == "__main__":
    main()
