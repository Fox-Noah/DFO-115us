"""Prepare/check/apply/revert the BasicAttack Skill ID gated EXE patch.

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


def rel32(opcode: bytes, source: int, target: int) -> bytes:
    return opcode + struct.pack("<i", target - source - len(opcode) - 4)


def load_json(path: Path) -> dict:
    return json.loads(path.read_text(encoding="utf-8-sig"))


def build_stub(config: dict, parallel: bool = False) -> bytes:
    """Leaf: replay MOVs, decode the original Skill ID, transform XMM1, RET.

    The original helper retains its Skill object in nonvolatile RDI. Its
    protected I32 reader is exactly (stored XOR key)-4. IDs481..486 own the
    formal BasicAttack variants. No stack adjustment/call/nonvolatile write
    means normal x64 leaf unwinding reaches the unchanged original helper.
    """
    route = config["parallel_writer"] if parallel else config
    cave = int(route["cave_va"], 16)
    body = bytearray(bytes.fromhex(route["hook_expected_hex"]))
    caller_branches = []
    if parallel:
        body += b"\x4c\x8b\x5c\x24" + bytes([route["caller_return_stack_offset"]])
        for site in route["consumer_anchor_call_sites"]:
            body += rel32(b"\x4c\x8d\x15", cave + len(body), int(site, 16) + 5)
            body += b"\x4d\x39\xd3"
            caller_branches.append(len(body))
            body += b"\x74\x00"
        body += b"\xc3"  # unlisted callers do not read arbitrary R15
    id_label = len(body)
    body += (b"\x45\x8b\x97" if parallel else b"\x44\x8b\x97") + struct.pack("<I", config["skill_id_offset"])
    body += b"\x41\x81\xf2" + struct.pack("<I", int(config["skill_id_xor"], 16))
    body += b"\x41\x83\xea" + bytes([config["skill_id_encoding_add"]])
    body += b"\x41\x81\xea" + struct.pack("<I", config["basic_skill_id_min"])
    body += b"\x41\x83\xfa" + bytes([config["basic_skill_id_max"] - config["basic_skill_id_min"]])
    id_branch = len(body)
    body += b"\x77\x00"  # unsigned range check rejects all other Skill IDs
    body += b"\x41\x83\xf8\x00"  # kind0: bonus+100 is total percent
    pct_branch = len(body)
    body += b"\x74\x00"
    body += b"\x41\x83\xf8\x01"  # kind1: XMM1 is raw fixed attack
    done_branch = len(body)
    body += b"\x75\x00"
    references = []

    def scalar(opcode: bytes, label: str) -> None:
        references.append((len(body), opcode, label))
        body.extend(opcode + bytes(4))

    scalar(b"\xf3\x0f\x59\x0d", "factor")
    done_label = len(body)
    body += b"\xc3"
    percent_label = len(body)
    scalar(b"\xf3\x0f\x58\x0d", "hundred")
    scalar(b"\xf3\x0f\x59\x0d", "factor")
    scalar(b"\xf3\x0f\x5c\x0d", "hundred")
    body += b"\xc3"
    body += bytes((-len(body)) % 4)
    labels = {"hundred": len(body), "factor": len(body) + 4}
    body += struct.pack("<ff", 100.0, config["scale"])
    body[id_branch + 1] = done_label - id_branch - 2
    for at in caller_branches:
        body[at + 1] = id_label - at - 2
    body[pct_branch + 1] = percent_label - pct_branch - 2
    body[done_branch + 1] = done_label - done_branch - 2
    for at, opcode, label in references:
        body[at:at + len(opcode) + 4] = rel32(opcode, cave + at, cave + labels[label])
    return bytes(body)


def prepare(client: Path, config_path: Path) -> dict:
    config = load_json(config_path)
    pe = PE(str(client))
    if pe.image_base != int(config["image_base"], 16):
        raise ValueError("current image base differs")
    guards = []
    nt = struct.unpack_from("<I", pe.data, 0x3C)[0]
    optional = nt + 4 + 20
    optional_size = struct.unpack_from("<H", pe.data, nt + 4 + 16)[0]
    section_headers = optional + optional_size
    text_index = next(index for index, section in enumerate(pe.sections) if section["name"] == ".text")
    virtual_size_foa = section_headers + text_index * 40 + 8
    header_size = struct.unpack_from("<I", pe.data, optional + 60)[0]
    # Preserve all mapping/header bytes except our one declared mutable field.
    for begin, end in ((0, virtual_size_foa), (virtual_size_foa + 4, header_size)):
        guards.append({"va": hex(pe.image_base + begin), "foa": begin,
                       "pe_mapping": "header", "expected_hex": pe.data[begin:end].hex()})
    reader = int(config["protected_reader_va"], 16)
    reader_bytes = bytes.fromhex(config["protected_reader_expected_hex"])
    if pe.read(reader, len(reader_bytes)) != reader_bytes:
        raise ValueError("protected Skill ID decoder differs")
    guards.append({"va": hex(reader), "foa": pe.foa(reader), "expected_hex": reader_bytes.hex()})
    writes = []
    for parallel in (False, True):
        route = config["parallel_writer"] if parallel else config
        label = "parallel" if parallel else "basic"
        hook, cave = (int(route[k], 16) for k in ("hook_va", "cave_va"))
        original = bytes.fromhex(route["hook_expected_hex"])
        if pe.read(hook, len(original)) != original:
            raise ValueError(f"{label} helper MOV pair differs")
        helper = int(route["original_helper_va"], 16)
        for start, end in ((helper, hook), (hook + len(original), helper + route["original_helper_size"])):
            guards.append({"va": hex(start), "foa": pe.foa(start), "expected_hex": pe.read(start, end - start).hex()})
        writer = int(config["writer_va"], 16)
        if pe.read(hook + len(original), 5) != rel32(b"\xe8", hook + len(original), writer):
            raise ValueError("native writer call differs")
        for site_text in route["consumer_anchor_call_sites"]:
            site = int(site_text, 16)
            expected = rel32(b"\xe8", site, helper)
            if pe.read(site, 5) != expected:
                raise ValueError(f"consumer no longer invokes its helper: {site_text}")
            guards.append({"va": hex(site), "foa": pe.foa(site), "expected_hex": expected.hex()})
            if parallel:
                # Every listed native site passes its Skill from R15. The
                # shared helper does not modify R15, so the leaf sees that
                # same object, including active Skill IDs at mixed sites.
                parameter = b"\x49\x8b\xcf"  # mov rcx,r15
                if pe.read(site - 3, 3) != parameter:
                    raise ValueError(f"parallel consumer no longer passes R15 Skill: {site_text}")
                guards.append({"va": hex(site - 3), "foa": pe.foa(site - 3), "expected_hex": parameter.hex()})
        stub = build_stub(config, parallel)
        section = pe.section(cave)
        if len(stub) > route["cave_capacity"]:
            raise ValueError("stub exceeds its assigned slot")
        if not section or not section["chars"] & 0x20000000:
            raise ValueError("slot is not executable")
        end_rva = cave + len(stub) - pe.image_base
        if end_rva > section["vaddr"] + section["rsize"]:
            raise ValueError("slot exceeds section raw data")
        if pe.read(cave, route["cave_capacity"]) != bytes(route["cave_capacity"]):
            raise ValueError("assigned slot is occupied")
        if pe.pdata_range(cave) is not None or pe.pdata_range(cave + len(stub) - 1) is not None:
            raise ValueError("leaf slot intersects an existing unwind range")
        if end_rva > section["vaddr"] + section["vsize"]:
            if not parallel:
                raise ValueError("primary slot exceeds declared VirtualSize")
            # Enlarge only the existing .text VirtualSize to the actual leaf
            # endpoint; raw section/file layout and all other fields stay put.
            nt = struct.unpack_from("<I", pe.data, 0x3C)[0]
            optional_size = struct.unpack_from("<H", pe.data, nt + 4 + 16)[0]
            section_header = nt + 4 + 20 + optional_size + pe.sections.index(section) * 40
            offset = section_header + 8
            new_size = end_rva - section["vaddr"]
            writes.append({"name": "text-virtual-size", "va": hex(pe.image_base + offset),
                           "foa": offset, "pe_mapping": "header",
                           "before_hex": struct.pack("<I", section["vsize"]).hex(),
                           "after_hex": struct.pack("<I", new_size).hex()})
        writes.extend([
            {"name": f"{label}-leaf-stub", "va": hex(cave), "foa": pe.foa(cave),
             "before_hex": bytes(len(stub)).hex(), "after_hex": stub.hex()},
            {"name": f"{label}-skill-gate-hook", "va": hex(hook), "foa": pe.foa(hook),
             "before_hex": original.hex(),
             "after_hex": (rel32(b"\xe8", hook, cave) + b"\x90").hex()}
        ])
    return {
        "schema": "dnf115-basic-attack-half-scale-patch-v1",
        "client": str(client.resolve()), "file_size": pe.size,
        "image_base": hex(pe.image_base), "config": config,
        "guards": guards,
        "writes": sorted(writes, key=lambda write: 0 if write.get("pe_mapping") == "header" else 1 if "stub" in write["name"] else 2),
        "unwind": "Leaf stub keeps RSP and nonvolatile registers unchanged; RET reaches the original helper with its existing frame and unwind metadata.",
        "scope": "Formal BasicAttack IDs481..486: primary helper and the four proven R15 Skill parallel-helper call sites. Kind0 total percent and kind1 fixed attack multiply by 0.5; other kinds, other Skill IDs and unlisted parallel-helper callers retain native behavior.",
        "precision": "Native kind0 writer truncates bonus to I32. 181 percent becomes total 90.5 before the writer, then stored bonus -9 gives effective 91 percent. Kind1 retains the native fixed-attack writer representation.",
        "unchanged": ["skill/SKL/catalog data", "native writer", "PE headers except .text VirtualSize", "section raw layout", "exception table", "file length", "other EXE patches", "weapon/STR/level gains"]
    }


def state(client: Path, manifest: dict) -> dict:
    pe = PE(str(client))
    if pe.size != manifest["file_size"] or hex(pe.image_base) != manifest["image_base"]:
        raise ValueError("client layout differs from prepared input")
    for guard in manifest["guards"]:
        expected = bytes.fromhex(guard["expected_hex"])
        header = guard.get("pe_mapping") == "header"
        current = pe.data[guard["foa"]:guard["foa"] + len(expected)] if header else pe.read(int(guard["va"], 16), len(expected))
        if (not header and pe.foa(int(guard["va"], 16)) != guard["foa"]) or current != expected:
            raise ValueError(f"consumer contract changed: {guard['va']}")
    rows = []
    for write in manifest["writes"]:
        before, after = (bytes.fromhex(write[k]) for k in ("before_hex", "after_hex"))
        header = write.get("pe_mapping") == "header"
        if len(before) != len(after) or (not header and pe.foa(int(write["va"], 16)) != write["foa"]):
            raise ValueError("patch range layout differs")
        current = pe.data[write["foa"]:write["foa"] + len(before)] if header else pe.read(int(write["va"], 16), len(before))
        rows.append({"name": write["name"], "va": write["va"], "bytes": len(before),
                     "state": "before" if current == before else "after" if current == after else "different"})
    states = {row["state"] for row in rows}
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
        # The same handle checks the complete layout, consumer contracts and
        # exact original ranges before any writes. A drift refuses all writes.
        if os.fstat(file.fileno()).st_size != manifest["file_size"]:
            raise ValueError("client file length changed before write")
        for guard in manifest["guards"]:
            expected = bytes.fromhex(guard["expected_hex"])
            file.seek(guard["foa"])
            if file.read(len(expected)) != expected:
                raise ValueError(f"consumer changed before write: {guard['va']}")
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
    parser.add_argument("--config", type=Path, default=Path(__file__).with_name("scale.json"))
    args = parser.parse_args()
    if args.command == "prepare":
        result = prepare(args.client, args.config)
        args.manifest.parent.mkdir(parents=True, exist_ok=True)
        args.manifest.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        print(json.dumps({"state": "prepared", "manifest": str(args.manifest),
                          "patch_bytes": sum(len(bytes.fromhex(row["after_hex"])) for row in result["writes"])}, ensure_ascii=False))
    else:
        manifest = load_json(args.manifest)
        result = state(args.client, manifest) if args.command == "check" else mutate(args.client, manifest, args.command == "revert")
        print(json.dumps(result, ensure_ascii=False))


if __name__ == "__main__":
    main()
