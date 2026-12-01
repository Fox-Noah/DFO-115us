"""Execute small native leaves AFTER the DLL applied real Lua settings."""
from pathlib import Path
import struct
from unicorn import Uc, UC_ARCH_X86, UC_MODE_64
from unicorn.x86_const import *

SOURCE = Path(__file__).resolve().parent
data = (SOURCE/'dist/patch-native-leaves.bin').read_bytes()
assert len(data) == 461
BASE, STACK, OBJECT, STOP = 0x149185000, 0x200000, 0x300000, 0x400000


def machine(rva, body):
    uc = Uc(UC_ARCH_X86, UC_MODE_64)
    for address, size in [(BASE, 0x2000), (STACK, 0x10000), (OBJECT, 0x10000), (STOP, 0x1000)]:
        uc.mem_map(address, size)
    uc.mem_write(0x140000000+rva, body)
    uc.reg_write(UC_X86_REG_RSP, STACK+0x8000)
    uc.mem_write(STACK+0x8000, struct.pack('<Q', STOP))
    return uc


def fbits(value):
    return struct.unpack('<I', struct.pack('<f', value))[0]


def fvalue(value):
    return struct.unpack('<f', struct.pack('<I', value & 0xffffffff))[0]


checks = 0
for skill, kind, source, expected in [(481, 1, 100, 25), (486, 0, 100, -50), (300, 1, 100, 100)]:
    uc = machine(0x9185790, data[:100])
    uc.reg_write(UC_X86_REG_RDI, OBJECT)
    uc.reg_write(UC_X86_REG_R8, kind)
    uc.reg_write(UC_X86_REG_XMM0, fbits(source))
    uc.mem_write(OBJECT+0xf0, struct.pack('<I', (skill+4)^0x1f2a025c))
    uc.emu_start(0x149185790, STOP, count=100)
    assert abs(fvalue(uc.reg_read(UC_X86_REG_XMM1))-expected) < .001
    checks += 1

for caller, expected in [(0x145d3bdb8, -25), (0x14538d6ef, 0)]:
    uc = machine(0x9185b80, data[100:360])
    uc.reg_write(UC_X86_REG_RDI, OBJECT)
    uc.reg_write(UC_X86_REG_RSI, OBJECT+0x4000)
    uc.mem_write(STACK+0x8060, struct.pack('<Q', caller))
    uc.mem_write(OBJECT+0xa48, struct.pack('<I', 4^0x1f2a025c))
    uc.emu_start(0x149185b80, STOP, count=100)
    encoded = struct.unpack('<I', uc.mem_read(OBJECT+0xa48, 4))[0]
    value = ((encoded^0x1f2a025c)-4)&0xffffffff
    if value >= 0x80000000:
        value -= 0x100000000
    assert value == expected
    checks += 1

for pixel, explicit, expected in [(10, 0, 43), (-10, 0, -43), (10, 1, 10)]:
    uc = machine(0x9185d00, data[360:])
    uc.reg_write(UC_X86_REG_RDI, OBJECT)
    uc.reg_write(UC_X86_REG_RAX, 0x12345678)
    uc.mem_write(OBJECT+0x8d8, struct.pack('<I', explicit))
    uc.mem_write(OBJECT+0xa0, struct.pack('<Q', OBJECT+0x4000))
    uc.mem_write(OBJECT+0x4000+0x12c, struct.pack('<I', 0x211))
    uc.mem_write(STACK+0x8068, struct.pack('<i', pixel))
    uc.emu_start(0x149185d00, STOP, count=100)
    actual = struct.unpack('<i', uc.mem_read(STACK+0x8068, 4))[0]
    assert actual == expected and uc.reg_read(UC_X86_REG_RAX) == 0x12345678
    checks += 1
print(f'{checks} native-leaf execution scenarios passed using actual Lua/DLL outputs; no game client executed')
