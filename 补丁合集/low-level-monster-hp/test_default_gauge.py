"""Execute the actual emitted x64 islands without launching the game."""
from pathlib import Path
import json
import struct
import unittest

from unicorn import Uc, UC_ARCH_X86, UC_MODE_64
from unicorn.x86_const import *

PLAN = json.loads(Path(__file__).with_name('default_gauge.patch.json').read_text('utf-8'))


def execute(level=13, rank=0, pixels=300, unit=100, path='zero', slide=0, **kw):
    u = Uc(UC_ARCH_X86, UC_MODE_64)
    for address in (0x149185000+slide, 0x145228000+slide, 0x200000, 0x300000, 0x309000, 0x304000, 0x400000, 0x401000, 0x500000):
        u.mem_map(address, 0x1000)
    for edit in PLAN['patches']:
        u.mem_write(edit['va']+slide, bytes.fromhex(edit['after']))
    ui, actor, vtable, stack, output = 0x200000, 0x300000, 0x400000, 0x500800, 0x200f00
    def put(address, fmt, value):
        u.mem_write(address, struct.pack(fmt, value))
    put(ui+0x8d8, '<B', kw.get('explicit', 0))
    put(ui+0xa8, '<I', rank)
    put(ui+0xa0, '<Q', 0 if kw.get('null_actor') else actor+0x30)
    put(actor, '<Q', vtable)
    put(actor+0x15c, '<I', kw.get('flags', 0x211))
    put(actor+0x9038, '<Q', kw.get('fixed_hp', 0))
    put(vtable+0x12c8, '<Q', 0x145c14140+slide+kw.get('getter_delta', 0))
    stored = ((level+4) ^ 0x1f2a025c) & 0xffffffff
    put(actor+0x4848, '<I', stored)
    put(actor+0x484c, '<I', (stored+level+0xc4+kw.get('checksum_delta', 0)) & 0xffffffff)
    put(stack+0x58, '<Q', 0x145229de0+slide+kw.get('caller_delta', 0))
    put(output, '<i', pixels)
    registers = {UC_X86_REG_RSP: stack, UC_X86_REG_RSI: ui,
                 UC_X86_REG_RDI: 0 if kw.get('null_output') else output,
                 UC_X86_REG_R8: unit, UC_X86_REG_RAX: 0xBAD,
                 UC_X86_REG_RBX: 0x1234, UC_X86_REG_RBP: 0x5678,
                 UC_X86_REG_R12: 12, UC_X86_REG_R13: 13, UC_X86_REG_R14: 14, UC_X86_REG_R15: 15}
    for register, value in registers.items():
        u.reg_write(register, value)
    start = (0x1452289d1 if path == 'zero' else 0x1452288ec)+slide
    u.emu_start(start, 0x1452289d6+slide, count=300)
    for register in (UC_X86_REG_RSP, UC_X86_REG_RSI, UC_X86_REG_RDI, UC_X86_REG_RBX,
                     UC_X86_REG_RBP, UC_X86_REG_R12, UC_X86_REG_R13, UC_X86_REG_R14, UC_X86_REG_R15):
        assert u.reg_read(register) == registers[register], register
    expected_unit = 100 if path == 'zero' else unit
    assert u.reg_read(UC_X86_REG_RAX) == expected_unit
    return struct.unpack('<i', u.mem_read(output, 4))[0]


class NativeGauge(unittest.TestCase):
    def test_actual_hp_ratios_all_levels_and_ranks(self):
        for slide in (0, 0x10000000):
            for rank in range(4):
                bank = ('common', 'named', 'named', 'boss')[rank]
                for level in range(1, 50):
                    q = next(x['inverse_q8'] for x in PLAN['ratios'] if x['rank']==bank and x['level']==level)
                    for path, pixels, unit in (('zero', 300, 100), ('difficulty', 427, 250)):
                        with self.subTest(slide=slide, rank=rank, level=level, path=path):
                            self.assertEqual(execute(level, rank, pixels, unit, path, slide), (pixels*q+128)//256)

    def test_scope_exclusions(self):
        cases = [dict(explicit=1), dict(rank=5), dict(flags=0x111), dict(fixed_hp=1000),
                 dict(null_actor=True), dict(null_output=True), dict(getter_delta=1),
                 dict(caller_delta=1), dict(checksum_delta=1), dict(level=0),
                 dict(level=50), dict(level=200), dict(pixels=0), dict(pixels=-300)]
        for path in ('zero', 'difficulty'):
            for case in cases:
                with self.subTest(path=path, case=case):
                    self.assertEqual(execute(path=path, **case), case.get('pixels', 300))

    def test_derived_display_length_matches_rounded_hp(self):
        worst = 0
        for entry in PLAN['ratios']:
            new_pixels = (300*entry['inverse_q8']+128)//256
            old_global = (300*20+4)//9
            new_global = (new_pixels*20+4)//9
            ratio = entry['new_hp']*new_global/(entry['old_hp']*old_global)
            worst = max(worst, abs(ratio-1))
        self.assertLess(worst, 0.004)


if __name__ == '__main__':
    unittest.main()
