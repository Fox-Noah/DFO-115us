"""Check compiled production gateway bytes without launching the client.

Usage: python gateway_fixture.py --fixture-exe <compiled fixture.cpp>
Requires capstone, pefile, unicorn, and Windows' own RtlVirtualUnwind.
"""
from pathlib import Path
from functools import lru_cache
import argparse
import ctypes as c
import itertools
import json
import re
import struct
import subprocess

import pefile
from capstone import Cs, CS_ARCH_X86, CS_MODE_64
from unicorn import Uc, UC_ARCH_X86, UC_MODE_64, UC_HOOK_CODE, UC_HOOK_MEM_WRITE
from unicorn.x86_const import *

ROOT = Path(__file__).resolve().parents[3]
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--fixture-exe', type=Path, required=True)
parser.add_argument('--client-exe', type=Path, default=ROOT / 'DFO.exe')
parser.add_argument('--output', type=Path)
args = parser.parse_args()
source = (Path(__file__).resolve().parents[1] / 'gateway.h').read_text('utf-8')


def offsets(name):
    body = re.search(r'\b' + name + r'\s*\{([^}]+)\}', source, re.S)[1]
    return [int(x) for x in re.findall(r'\d+', body)]


DWORD, WORD = offsets('DwordOffsets'), offsets('WordOffsets')
cells = [(offset, 4) for offset in DWORD] + [(offset, 2) for offset in WORD]
covered = [byte for offset, size in cells for byte in range(offset, offset + size)]
assert len(cells) == 38 and sorted(covered) == list(range(86))


@lru_cache(None)
def gateway(continuation):
    # This is the real C++ BuildGateway output, never a Python reimplementation.
    result = subprocess.run([str(args.fixture_exe.resolve()), f'{continuation:x}'],
                            check=True, capture_output=True, text=True)
    code = bytes.fromhex(result.stdout.strip())
    assert len(code) == 461 and code[-4:] == bytes.fromhex('ff642418')
    assert struct.unpack_from('<Q', code, 19)[0] == continuation
    return code


def execute(base, hp, mp, signed, flags):
    u = Uc(UC_ARCH_X86, UC_MODE_64)
    stop = base + 0x1000
    u.mem_map(base, 0x2000)
    u.mem_map(0x200000, 0x4000)
    u.mem_map(0x300000, 0x2000)
    u.mem_write(base, gateway(stop))
    rsp, actor, table = 0x201800, 0x300000, 0x301000
    u.mem_write(actor, struct.pack('<Q', table))
    packet = bytearray(range(91))
    struct.pack_into('<II', packet, 0, hp, mp)
    for offset in WORD:
        struct.pack_into('<H', packet, offset, (signed if offset >= 16 else 83) & 0xffff)
    for offset in DWORD[2:]:
        struct.pack_into('<I', packet, offset, 48000 + offset)
    u.mem_write(rsp + 0x40, bytes(packet))
    registers = {
        UC_X86_REG_RAX: 0x1234567812345678, UC_X86_REG_RBX: 0x34567890,
        UC_X86_REG_RCX: 0x1111222233334444, UC_X86_REG_RDX: 0x5555666677778888,
        UC_X86_REG_RSI: 0x123456789, UC_X86_REG_RDI: actor, UC_X86_REG_RBP: 0x202000,
        UC_X86_REG_R8: 0x8899, UC_X86_REG_R9: 0x9911, UC_X86_REG_R10: 0x1010,
        UC_X86_REG_R11: 0x1111, UC_X86_REG_R12: 0x1212, UC_X86_REG_R13: 0x1313,
        UC_X86_REG_R14: 0x1414, UC_X86_REG_R15: 0x1515, UC_X86_REG_RSP: rsp,
    }
    for register, value in registers.items():
        u.reg_write(register, value)
    u.reg_write(UC_X86_REG_EFLAGS, flags | 2)
    xmm = {register: 0x8899aabbccddeeff1122334455667788
           for register in range(UC_X86_REG_XMM0, UC_X86_REG_XMM15 + 1)}
    for register, value in xmm.items():
        u.reg_write(register, value)
    seen, writes = [], []

    def step(machine, address, size, _):
        seen.append(machine.reg_read(UC_X86_REG_RSP))
        if address == stop:
            machine.emu_stop()

    def write(machine, access, address, size, value, _):
        writes.extend(range(address, address + size))

    u.hook_add(UC_HOOK_CODE, step)
    u.hook_add(UC_HOOK_MEM_WRITE, write)
    u.emu_start(base, stop + 1, count=500)
    assert u.reg_read(UC_X86_REG_RIP) == stop and set(seen) == {rsp}
    assert u.reg_read(UC_X86_REG_EFLAGS) == flags | 2
    expected_registers = {**registers, UC_X86_REG_RAX: table, UC_X86_REG_RCX: actor}
    assert all(u.reg_read(register) == value for register, value in expected_registers.items())
    assert all(u.reg_read(register) == value for register, value in xmm.items())
    allowed = {rsp + byte for byte in list(range(0x14)) + list(range(0x18, 0x20))}
    allowed |= {rsp + 0x40 + byte for byte in range(86)}
    assert set(writes) <= allowed
    expected = bytearray(packet)
    for offset, size in cells:
        value = int.from_bytes(packet[offset:offset + size], 'little') * 10
        expected[offset:offset + size] = (value & ((1 << (size * 8)) - 1)).to_bytes(size, 'little')
    assert bytes(u.mem_read(rsp + 0x40, 91)) == bytes(expected)
    assert bytes(u.mem_read(rsp + 0x18, 8)) == struct.pack('<Q', stop)
    return {'base': hex(base), 'hp': hp, 'mp': mp, 'signed_cell': signed,
            'flags': hex(flags), 'packet_fields': 38, 'stack_unchanged': True}


def actual_unwind():
    # Keep real production instructions at every tested PC. In particular,
    # replacing the tail by NOPs hides Windows' FF25 epilog recognition bug.
    pe = pefile.PE(str(args.client_exe), fast_load=True)
    try:
        pe.parse_data_directories(directories=[3])
        native = next(row.struct for row in pe.DIRECTORY_ENTRY_EXCEPTION
                      if row.struct.BeginAddress == 0x5c79190)
        assert native.EndAddress == 0x5c7a728
        raw = pe.get_data(native.UnwindData, 64)
        native_unwind_rva = native.UnwindData
    finally:
        pe.close()
    image = c.create_string_buffer(0x10000)
    image_base = c.addressof(image)
    stack = c.create_string_buffer(bytes((i * 7 + 3) & 255 for i in range(0x8000)))
    stack_base = c.addressof(stack)
    c.memmove(image_base + 0x1000, raw, len(raw))
    original = struct.pack('<III', 0x2000, 0x7000, 0x1000)
    chain = bytes((0x21, 0, 0, raw[3])) + original
    c.memmove(image_base + 0x1100, chain, len(chain))
    c.memmove(image_base + 0x2000, b'\x90' * 0x5000, 0x5000)
    code = gateway(image_base + 0x2106)
    c.memmove(image_base + 0x8000, code, len(code))
    native_rf = c.create_string_buffer(original)
    gate_rf = c.create_string_buffer(struct.pack('<III', 0x8000, 0x8000 + len(code), 0x1100))
    unwind = c.WinDLL('ntdll').RtlVirtualUnwind
    unwind.restype = c.c_void_p
    unwind.argtypes = [c.c_ulong, c.c_uint64, c.c_uint64, c.c_void_p,
                       c.c_void_p, c.c_void_p, c.c_void_p, c.c_void_p]

    def run(pc, entry):
        context = c.create_string_buffer(1232)
        struct.pack_into('<I', context, 48, 0x10000b)
        for offset in range(120, 256, 8):
            struct.pack_into('<Q', context, offset, 0x100 + offset)
        struct.pack_into('<Q', context, 152, stack_base + 0x1000)
        struct.pack_into('<Q', context, 248, pc)
        handler, frame = c.c_uint64(), c.c_uint64()
        unwind(0, image_base, pc, entry, context, c.byref(handler), c.byref(frame), None)
        return bytes(context)[120:256], frame.value

    expected = run(image_base + 0x2100, native_rf)
    instructions = list(Cs(CS_ARCH_X86, CS_MODE_64).disasm(code, image_base + 0x8000))
    assert sum(instruction.size for instruction in instructions) == len(code)
    rows = [{'offset': instruction.address - image_base - 0x8000,
             'mnemonic': instruction.mnemonic, 'operands': instruction.op_str,
             'matches_native_body': run(instruction.address, gate_rf) == expected}
            for instruction in instructions]
    assert len(rows) == 125 and all(row['matches_native_body'] for row in rows), rows
    # The removed FF25 tail is a meaningful negative control, not just a
    # syntactic assertion. Windows must reproduce the known wrong unwind.
    tail = len(code) - 4
    bad = bytes.fromhex('ff2500000000') + struct.pack('<Q', image_base + 0x2106)
    c.memmove(image_base + 0x8000 + tail, bad, len(bad))
    old_tail_rejected = run(image_base + 0x8000 + tail, gate_rf) != expected
    assert old_tail_rejected, 'FF25 negative control no longer distinguishes the epilog bug'
    return {'pass': True, 'native_unwind_rva': hex(native_unwind_rva),
            'native_unwind_header': raw[:4].hex(), 'instruction_boundaries': len(rows),
            'real_windows_RtlVirtualUnwind': True, 'removed_ff25_tail_rejected': old_tail_rejected,
            'scope': 'RtlVirtualUnwind UNW_FLAG_NHANDLER; no language-handler dispatch', 'rows': rows}


cases = [execute(base, hp, mp, signed, flags)
         for base, (hp, mp, signed), flags in itertools.product(
             (0x140100000, 0x7ff600000000),
             ((0, 0, 0), (855, 515, -20), (180, 140, 20), (50000, 25000, -100)),
             (0x202, 0xad7))]
# Every combination of the six arithmetic flags, plus unaffected DF.
for mask in range(64):
    flags = 0x602 | sum(bit for index, bit in enumerate((1, 4, 16, 64, 128, 2048))
                        if mask & (1 << index))
    cases.append(execute(0x140100000, 855, 515, -20, flags))
receipt = {'pass': True, 'fixture_exe': str(args.fixture_exe.resolve()),
           'production_cpp_bytes': True, 'gateway_bytes': len(gateway(0)),
           'machine_code_cases': len(cases), 'cases': cases, 'unwind': actual_unwind(),
           'client_process_executed': False}
if args.output:
    args.output.write_text(json.dumps(receipt, indent=2) + '\n', encoding='utf-8')
print(json.dumps({'pass': True, 'machine_code_cases': len(cases),
                  'gateway_bytes': receipt['gateway_bytes'],
                  'actual_windows_unwind_boundaries': receipt['unwind']['instruction_boundaries'],
                  'removed_ff25_tail_rejected': True}))
