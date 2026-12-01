"""Prepare the scoped default-gauge compensation from the actual HP edits.

The native helper's ordinary zero-default and difficulty-table returns are
covered. Its special MaxHP-based modes, explicit DGN gauges, APCs and fixed HP
are excluded. The existing Lua-controlled global 20/9 pixel correction stays
in place after this helper returns.
"""
import argparse
import json
from pathlib import Path
import struct
import sys

sys.path.insert(0, 'D:/Game/DNF/通用工具区/逆向工具/pe_static')
from pe_reverse import PE
from keystone import Ks, KS_ARCH_X86, KS_MODE_64

CAVE = 0x149185E30
COMMON = CAVE+32
RETURN = 0x1452289D6
ZERO = 0x1452289D1
DIFF = 0x1452288EC
CALLER = 0x145229DE0
STATS = 0x145C14140
ks = Ks(KS_ARCH_X86, KS_MODE_64)


def assemble(code, address):
    return bytes(ks.asm(code, address)[0])


def build(hp_changes):
    data = bytearray()
    ratios = []
    for rank in ('common', 'named', 'boss'):
        row = next(r for r in hp_changes if r['path'] == 'monster/'+rank+'monsterbaseparameter.tbl')
        for e in row['edits']:
            # Q8 inverse of the actual rounded base HP, not an additional HP
            # change. Error <= 1/512 before native pixel rounding.
            q = (e['before']*256*2+e['after'])//(e['after']*2)
            assert 256 <= q <= 511
            data.append(q-256)
            ratios.append({'rank': rank, 'level': e['level'], 'old_hp': e['before'],
                           'new_hp': e['after'], 'inverse_q8': q})
    assert len(data) == 147
    code = assemble('''
        mov r11, rax
        lea rax, [rip + 0x11223344]
        cmp qword ptr [rsp + 0x58], rax
        jne done
        test rdi, rdi
        jz done
        cmp byte ptr [rsi + 0x8d8], 0
        jne done
        mov r8d, dword ptr [rsi + 0xa8]
        cmp r8d, 3
        ja done
        mov r10, qword ptr [rsi + 0xa0]
        test r10, r10
        jz done
        sub r10, 0x30
        mov ecx, dword ptr [r10 + 0x15c]
        and ecx, 0x211
        cmp ecx, 0x211
        jne done
        cmp qword ptr [r10 + 0x9038], 0
        jne done
        mov rax, qword ptr [r10]
        lea rcx, [rip + 0x22334455]
        cmp qword ptr [rax + 0x12c8], rcx
        jne done
        mov edx, dword ptr [r10 + 0x4848]
        xor edx, 0x1f2a025c
        sub edx, 4
        mov ecx, edx
        dec ecx
        cmp ecx, 48
        ja done
        mov eax, dword ptr [r10 + 0x4848]
        add eax, edx
        add eax, 0xc4
        cmp eax, dword ptr [r10 + 0x484c]
        jne done
        test r8d, r8d
        jz index_ready
        add ecx, 49
        cmp r8d, 3
        jne index_ready
        add ecx, 49
    index_ready:
        lea rdx, [rip + 0x33445566]
        movzx ecx, byte ptr [rdx + rcx]
        add ecx, 256
        movsxd rax, dword ptr [rdi]
        test eax, eax
        jle done
        imul rax, rcx
        add rax, 128
        shr rax, 8
        cmp rax, 0x7fffffff
        ja done
        mov dword ptr [rdi], eax
    done:
        mov rax, r11
        jmp 0x1452289d6
    ''', COMMON)
    data_address = COMMON+len(code)
    blob = bytearray(b'\0'*32+code+data)
    zero_entry = assemble('mov eax, 100; jmp '+hex(COMMON), CAVE)
    diff_entry = assemble('movsxd rax, r8d; jmp '+hex(COMMON), CAVE+16)
    blob[:len(zero_entry)] = zero_entry
    blob[16:16+len(diff_entry)] = diff_entry
    for placeholder, target in ((0x11223344, CALLER), (0x22334455, STATS), (0x33445566, data_address)):
        needle = struct.pack('<i', placeholder)
        offset = blob.index(needle)
        # All three references are LEA with their disp32 ending the instruction.
        blob[offset:offset+4] = struct.pack('<i', target-(CAVE+offset+4))
    assert CAVE+len(blob) <= 0x149186000, (hex(CAVE+len(blob)), len(blob))
    return bytes(blob), ratios


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--exe', type=Path, required=True)
    p.add_argument('--hp-changes', type=Path, required=True)
    p.add_argument('--out', type=Path, required=True)
    args = p.parse_args()
    pe = PE(str(args.exe))
    blob, ratios = build(json.loads(args.hp_changes.read_text('utf-8')))
    expected = {
        ZERO: assemble('mov eax, 100', ZERO),
        DIFF: assemble('movsxd rax, r8d; jmp '+hex(RETURN), DIFF),
        CAVE: bytes(len(blob))}
    after = {ZERO: assemble('jmp '+hex(CAVE), ZERO),
             DIFF: assemble('jmp '+hex(CAVE+16), DIFF)+b'\x90'*3,
             CAVE: blob}
    edits = []
    for address, old in expected.items():
        assert pe.read(address, len(old)) == old, hex(address)
        assert len(old) == len(after[address])
        edits.append({'va': address, 'foa': pe.foa(address), 'before': old.hex(), 'after': after[address].hex()})
    # Current bytes of the original helper, HP getter and stats getter establish
    # the ABI/field contract; the two narrowly replaced spans are separate.
    guards = []
    for address, size in ((0x145228640, 38), (0x145C14140, 21), (0x145C199C0, 32),
                          (0x1477FFCF2, 68), (0x145DC4EC0, 15), (0x149185D00, 101)):
        guards.append({'va': address, 'foa': pe.foa(address), 'bytes': pe.read(address, size).hex()})
    result = {'schema': 1, 'source': str(args.exe.resolve()), 'cave_end': CAVE+len(blob),
              'patches': edits, 'guards': guards, 'ratios': ratios,
              'scope': 'ordinary default return paths, caller 145229DE0, UI8D8=0, rank0..3, monster0x211, no fixedHP, verified stats getter, protected level1..49',
              'stack': 'JMP islands inside original helper; no calls, stack changes or nonvolatile writes; original epilogue retained'}
    args.out.write_text(json.dumps(result, indent=2)+'\n', 'utf-8')
    print(json.dumps({'bytes': len(blob), 'end': hex(CAVE+len(blob)), 'patches': len(edits)}))


if __name__ == '__main__':
    main()
