"""Rebuilt PE import fixtures: discover the descriptor's real name span."""
from pathlib import Path
import struct
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from directinput_import import directinput_layout


def fixture(name, name_rva=0x1150, corrupt_padding=False):
    data = bytearray(0x1400)
    data[:2] = b'MZ'
    struct.pack_into('<I', data, 0x3c, 0x80)
    data[0x80:0x84] = b'PE\0\0'
    struct.pack_into('<HHIIIHH', data, 0x84, 0x8664, 1, 0, 0, 0, 240, 0x22)
    optional = 0x98
    struct.pack_into('<H', data, optional, 0x20b)
    struct.pack_into('<Q', data, optional + 24, 0x140000000)
    struct.pack_into('<II', data, optional + 32, 0x1000, 0x200)
    struct.pack_into('<II', data, optional + 56, 0x2000, 0x400)
    struct.pack_into('<I', data, optional + 108, 16)
    struct.pack_into('<II', data, optional + 112 + 8, 0x1100, 40)
    section = optional + 240
    struct.pack_into('<8sIIIIIIHHI', data, section, b'.idata\0\0', 0x1000,
                     0x1000, 0x1000, 0x400, 0, 0, 0, 0, 0xc0000040)
    def raw(rva):
        return rva - 0x1000 + 0x400
    struct.pack_into('<IIIII', data, raw(0x1100), 0x1200, 0, 0, name_rva, 0x1220)
    struct.pack_into('<Q', data, raw(0x1200), 0x1240)
    struct.pack_into('<Q', data, raw(0x1220), 0x1240)
    data[raw(0x1240):raw(0x1240) + 20] = b'\0\0DirectInput8Create\0'
    data[raw(name_rva):raw(name_rva) + 12] = name + bytes(12 - len(name))
    if corrupt_padding:
        data[raw(name_rva) + 11] = 0x41
    return bytes(data), raw(name_rva)


class DirectInputLayoutFixture(unittest.TestCase):
    def test_descriptor_move_and_supported_chain_names(self):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / 'synthetic.exe'
            for name in (b'dinput8.dll', b'DNFLua.dll', b'DNFLog.dll', b'DNFUI.dll'):
                for rva in (0x1150, 0x1180):
                    with self.subTest(name=name, rva=rva):
                        data, offset = fixture(name, rva)
                        path.write_bytes(data)
                        self.assertEqual(directinput_layout(path), (offset, name + bytes(12 - len(name))))
                        self.assertEqual(path.read_bytes(), data)

    def test_padding_and_foreign_descriptor_rejected(self):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / 'synthetic.exe'
            for name, corrupt in ((b'DNFLog.dll', True), (b'foreign.dll', False)):
                data, _ = fixture(name, corrupt_padding=corrupt)
                path.write_bytes(data)
                with self.assertRaises(RuntimeError):
                    directinput_layout(path)
                self.assertEqual(path.read_bytes(), data)


if __name__ == '__main__':
    unittest.main()
