"""Bounded native-byte checks; this never writes the client or launches it."""
import argparse
import json
from pathlib import Path
import sys

import patch
from unicorn import Uc, UC_ARCH_X86, UC_MODE_64
from unicorn.x86_const import UC_X86_REG_EAX, UC_X86_REG_EBX, UC_X86_REG_R15D, UC_X86_REG_EFLAGS


def execute(code: bytes, eax: int, flags: int = 2) -> tuple[int, int]:
    uc = Uc(UC_ARCH_X86, UC_MODE_64)
    address = 0x10000
    uc.mem_map(address, 0x1000)
    uc.mem_write(address, code)
    uc.reg_write(UC_X86_REG_EAX, eax & 0xFFFFFFFF)
    uc.reg_write(UC_X86_REG_R15D, 0)
    uc.reg_write(UC_X86_REG_EBX, 0x12345678)
    uc.reg_write(UC_X86_REG_EFLAGS, flags)
    uc.emu_start(address, address + len(code))
    return uc.reg_read(UC_X86_REG_EBX), uc.reg_read(UC_X86_REG_EFLAGS)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, required=True)
    args = parser.parse_args()
    manifest = patch.shared.load_json(args.manifest)
    state = patch.shared.state(args.client, manifest)
    assert state["state"] in ("before", "after"), state
    pe = patch.PE(str(args.client))
    cases = []
    # Exact native MOV/CMP/CMOVE block. The getter result is the scenario input.
    code = bytearray(pe.read(0x1455968BC, 12))
    assert code[0] == 0xBB and code[2:] == bytes.fromhex("00000083f8ff410f44df")
    for before, expected_finite in ((True, 4), (False, 1)):
        code[1] = 4 if before else 1
        for limit in (-1, 0, 1, 3):
            mode, _ = execute(bytes(code), limit)
            expected = 0 if limit == -1 else expected_finite
            assert mode == expected, (before, limit, mode)
            cases.append({"site": "0x1455968bc", "phase": "before" if before else "after", "getter_result": limit, "mode": mode})
    # The second assignment is a MOV: it must change EBX without changing flags.
    second = bytearray(pe.read(0x1455969EA, 5))
    assert second[0] == 0xBB and second[2:] == bytes(3)
    for immediate in (4, 1):
        second[1] = immediate
        for flags in (0x2, 0x46, 0x803):
            mode, result_flags = execute(bytes(second), 0, flags)
            assert mode == immediate and result_flags == flags
            cases.append({"site": "0x1455969ea", "immediate": immediate, "flags_preserved": hex(flags)})
    # Native selector table is distinct for default Normal and mode1 Count.
    targets = {mode: hex(pe.image_base + pe.u32(0x141AD6718 + mode * 4)) for mode in range(17)}
    sys.path.insert(0, "D:/Game/DNF/通用工具区/逆向工具/pe_target")
    from pe_target import PEImage
    from pe_strings import decode_blob
    from capstone.x86_const import X86_REG_RIP
    image = PEImage(str(args.client))
    xui = {}
    for mode, target in targets.items():
        for instruction in pe.dis(int(target, 16), count=8, max_bytes=50):
            if instruction.mnemonic != "lea":
                continue
            for operand in instruction.operands:
                if operand.type == 3 and operand.mem.base == X86_REG_RIP:
                    blob = instruction.address + instruction.size + operand.mem.disp
                    xui[mode] = decode_blob(image, blob, 2)[0]
    assert xui[0] == xui[4] == "UI/UseCoin/UseCoinWindow_Normal.xui"
    assert xui[1] == "UI/UseCoin/UseCoinWindow_NormalCoinCount.xui"
    print(json.dumps({"status": "pass", "scope": "exact two native instruction blocks and selector jump table/XUI; no client runtime", "client_sha256": pe.sha256(), "state": state["state"], "cases": cases, "selector_targets": targets, "selector_xui": xui}, indent=2))


if __name__ == "__main__":
    main()
