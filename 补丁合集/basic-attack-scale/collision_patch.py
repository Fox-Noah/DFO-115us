"""Incremental actor-owned running collision ATK bonus patch.

Prepare/check/apply/revert against the deployed basic-attack manifest. No
client/server launch, process termination, EXE copy, or skill data changes.
"""
from __future__ import annotations

import argparse
import json
import struct
from pathlib import Path

from patch import PE, load_json, rel32, state, mutate


def build_stub(config: dict, route: dict) -> bytes:
    cave = int(route["cave_va"], 16)
    bonus = config["actor_bonus_offset"]
    key = int(config["xor_key"], 16)
    body, branches, labels = bytearray(), [], {}

    def branch(opcode: bytes, name: str) -> None:
        branches.append((len(body), opcode, name))
        body.extend(opcode + bytes(4))

    def load_return(offset: int) -> None:
        body.extend(b"\x4c\x8b\x9c\x24" + struct.pack("<I", offset))

    def compare_return(target: str) -> None:
        body.extend(rel32(b"\x4c\x8d\x15", cave + len(body), int(target, 16)))
        body.extend(b"\x4d\x39\xd3")

    load_return(config["setter_return_stack_offset"])
    compare_return(config["main_consumer_return_va"])
    branch(b"\x0f\x84", "half")
    for wrapper in config["wrapper_returns"]:
        compare_return(wrapper["return_va"])
        branch(b"\x0f\x84", f"wrapper-{wrapper['consumer_stack_offset']}")
    branch(b"\xe9", "replay")
    for offset in dict.fromkeys(wrapper["consumer_stack_offset"] for wrapper in config["wrapper_returns"]):
        labels[f"wrapper-{offset}"] = len(body)
        load_return(offset)
        compare_return(config["main_consumer_return_va"])
        branch(b"\x0f\x84", "half")
        branch(b"\xe9", "replay")
    labels["half"] = len(body)
    # RDI is the real owning actor in the non-null true-copy function.
    body += b"\x44\x8b\x97" + struct.pack("<I", bonus)
    body += b"\x41\x81\xf2" + struct.pack("<I", key)
    body += b"\x41\x83\xea" + bytes([config["encoding_add"]])
    body += b"\xf3\x41\x0f\x2a\xc2"  # cvtsi2ss xmm0,r10d
    refs = []
    for opcode, name in ((b"\xf3\x0f\x58\x05", "hundred"),
                         (b"\xf3\x0f\x59\x05", "factor"),
                         (b"\xf3\x0f\x5c\x05", "hundred")):
        refs.append((len(body), opcode, name))
        body += opcode + bytes(4)
    body += b"\xf3\x44\x0f\x2c\xd0"  # cvttss2si r10d,xmm0
    body += b"\x45\x89\xd3"  # keep decoded new bonus in r11d
    body += b"\x41\x83\xc2" + bytes([config["encoding_add"]])
    body += b"\x41\x81\xf2" + struct.pack("<I", key)
    body += b"\x44\x89\x97" + struct.pack("<I", bonus)
    body += b"\x41\x81\xc3" + struct.pack("<I", config["guard_add"])
    body += b"\x45\x01\xd3"
    body += b"\x44\x89\x9f" + struct.pack("<I", bonus + 4)
    labels["replay"] = len(body)
    if route["replay"] == "literal":
        body += bytes.fromhex(route["hook_expected_hex"])
    elif route["replay"] == "rip-lea":
        body += rel32(b"\x48\x8d\x0d", cave + len(body), int(route["replay_lea_target"], 16))
    else:
        raise ValueError("unknown native replay form")
    body += b"\xc3"
    body += bytes((-len(body)) % 4)
    labels.update({"hundred": len(body), "factor": len(body) + 4})
    body += struct.pack("<ff", 100.0, config["scale"])
    for offset, opcode, name in refs:
        body[offset:offset + 8] = rel32(opcode, cave + offset, cave + labels[name])
    for offset, opcode, name in branches:
        body[offset:offset + len(opcode) + 4] = rel32(opcode, cave + offset, cave + labels[name])
    return bytes(body)


def prepare(client: Path, config_path: Path, base_manifest_path: Path) -> dict:
    config = load_json(config_path)
    base = load_json(base_manifest_path)
    if state(client, base)["state"] != "after":
        raise ValueError("deployed basic-attack base manifest must be exactly after")
    pe = PE(str(client))
    guards = list(base["guards"])
    base_vs = None
    for write in base["writes"]:
        if write.get("pe_mapping") == "header":
            if write["name"] != "text-virtual-size":
                raise ValueError("unexpected mutable base header")
            base_vs = write
        else:
            guards.append({"va": write["va"], "foa": write["foa"], "expected_hex": write["after_hex"]})
    if base_vs is None:
        raise ValueError("base manifest lacks the observed .text VirtualSize")
    for contract in config["native_contract_guards"]:
        va = int(contract["va"], 16)
        expected = bytes.fromhex(contract["expected_hex"])
        if pe.read(va, len(expected)) != expected:
            raise ValueError(f"native protection contract differs: {contract['va']}")
        guards.append({"va": contract["va"], "foa": pe.foa(va), "expected_hex": expected.hex()})
    contexts = config["source_context_guards"] + [{"va": wrapper["function_va"], "size": wrapper["function_size"]} for wrapper in config["wrapper_returns"]]
    for context in contexts:
        va = int(context["va"], 16)
        guards.append({"va": context["va"], "foa": pe.foa(va), "expected_hex": pe.read(va, context["size"]).hex()})
    writes, maximum_end = [], 0
    text_section = next(section for section in pe.sections if section["name"] == ".text")
    for route in config["routes"]:
        hook, cave = (int(route[key], 16) for key in ("hook_va", "cave_va"))
        original = bytes.fromhex(route["hook_expected_hex"])
        if pe.read(hook, len(original)) != original:
            raise ValueError(f"collision hook differs: {route['name']}")
        if route["replay"] == "rip-lea" and original != rel32(b"\x48\x8d\x0d", hook, int(route["replay_lea_target"], 16)):
            raise ValueError("original RIP-relative LEA target differs")
        # Guard the observed local copy/consumer context without the hook.
        for start, size in ((hook - 32, 32), (hook + len(original), 32)):
            guards.append({"va": hex(start), "foa": pe.foa(start), "expected_hex": pe.read(start, size).hex()})
        stub = build_stub(config, route)
        section = pe.section(cave)
        if section != text_section or not section["chars"] & 0x20000000:
            raise ValueError("collision slot is not .text executable raw padding")
        if len(stub) > route["cave_capacity"] or cave + route["cave_capacity"] > pe.image_base + section["vaddr"] + section["rsize"]:
            raise ValueError("collision slot exceeds observed raw range")
        if pe.read(cave, route["cave_capacity"]) != bytes(route["cave_capacity"]):
            raise ValueError("collision slot is occupied")
        if pe.pdata_range(cave) is not None or pe.pdata_range(cave + len(stub) - 1) is not None:
            raise ValueError("collision leaf intersects an existing unwind function")
        maximum_end = max(maximum_end, cave + len(stub))
        writes.extend([
            {"name": route["name"] + "-leaf", "va": hex(cave), "foa": pe.foa(cave),
             "before_hex": bytes(len(stub)).hex(), "after_hex": stub.hex()},
            {"name": route["name"] + "-hook", "va": hex(hook), "foa": pe.foa(hook),
             "before_hex": original.hex(),
             "after_hex": (rel32(b"\xe8", hook, cave) + b"\x90" * (len(original) - 5)).hex()}
        ])
    new_vs = maximum_end - pe.image_base - text_section["vaddr"]
    if new_vs <= text_section["vsize"]:
        raise ValueError("expected incremental extension beyond the deployed base")
    writes.append({"name": "text-virtual-size", "va": base_vs["va"], "foa": base_vs["foa"],
                   "pe_mapping": "header", "before_hex": base_vs["after_hex"],
                   "after_hex": struct.pack("<I", new_vs).hex()})
    writes.sort(key=lambda write: 0 if write.get("pe_mapping") == "header" else 1 if write["name"].endswith("-leaf") else 2)
    ranges = [(write["foa"], write["foa"] + len(bytes.fromhex(write["after_hex"]))) for write in writes]
    for index, (start, end) in enumerate(ranges):
        if any(start < other_end and other_start < end for other_start, other_end in ranges[index + 1:]):
            raise ValueError("incremental write ranges overlap")
    return {
        "schema": "dnf115-running-collision-half-patch-v1", "client": str(client.resolve()),
        "file_size": pe.size, "image_base": hex(pe.image_base), "config": config,
        "base_manifest": str(base_manifest_path.resolve()), "guards": guards, "writes": writes,
        "scope": "Non-null true-copy hook, gated to the formal main ordinary-running collision return, directly or through four exact wrapper frames. Component/active-skill consumers are excluded. Mutate actor-owned protected I32 bonus and its guard only.",
        "unwind": "Stubs are leaves: no CALL, RSP adjustment, or added nonvolatile writes; native replay restores original register side effects.",
        "precision": "Signed bonus: float32 (100+bonus)*0.5-100 then CVTTSS2SI toward zero. Encoded=(decoded+4) XOR key; guard=(encoded+decoded+C4) modulo 2^32.",
        "unchanged": ["skill/SKL/catalog", "raw attack", "weapon apply flag", "absolute damage", "base patch hooks/stubs", "exception directory", "section raw layout", "file length"],
        "fixed_raw_contract": "The confirmed ordinary ATK consumer multiplies raw attack by (bonus*0.01+1) even with weapon apply disabled. Preserve raw and halve that total multiplier; special overrides remain bounded by task consumer evidence."
    }


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=("prepare", "check", "apply", "revert"))
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument("--base-manifest", type=Path)
    parser.add_argument("--config", type=Path, default=Path(__file__).with_name("collision.json"))
    args = parser.parse_args()
    if args.command == "prepare":
        if args.base_manifest is None:
            parser.error("prepare requires --base-manifest")
        result = prepare(args.client, args.config, args.base_manifest)
        args.manifest.parent.mkdir(parents=True, exist_ok=True)
        args.manifest.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        print(json.dumps({"state": "prepared", "manifest": str(args.manifest),
                          "patch_bytes": sum(len(bytes.fromhex(write["after_hex"])) for write in result["writes"])}, ensure_ascii=False))
    else:
        manifest = load_json(args.manifest)
        result = state(args.client, manifest) if args.command == "check" else mutate(args.client, manifest, args.command == "revert")
        print(json.dumps(result, ensure_ascii=False))


if __name__ == "__main__":
    main()
