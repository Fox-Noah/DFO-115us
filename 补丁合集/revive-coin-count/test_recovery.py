"""Synthetic small PE recovery checks; never copies or writes the real EXE."""
import json
from pathlib import Path
import struct
import tempfile

import patch


def fixture(first=4, second=4, guard=0xBB):
    data = bytearray(0x400)
    data[:2] = b"MZ"
    struct.pack_into("<I", data, 0x3C, 0x80)
    data[0x80:0x84] = b"PE\0\0"
    struct.pack_into("<HH", data, 0x84, 0x8664, 1)
    struct.pack_into("<H", data, 0x94, 0xF0)
    struct.pack_into("<H", data, 0x98, 0x20B)
    struct.pack_into("<Q", data, 0xB0, 0x140000000)
    data[0x188:0x190] = b".text\0\0\0"
    struct.pack_into("<IIII", data, 0x190, 0x200, 0x1000, 0x200, 0x200)
    data[0x200:0x20A] = bytes([guard, first, 0, 0, 0, 0xBB, second, 0, 0, 0])
    manifest = {"file_size": len(data), "image_base": "0x140000000", "guards": [], "writes": []}
    for start in (0x200, 0x205):
        va = 0x140001000 + start - 0x200
        manifest["guards"].extend([
            {"va": hex(va), "foa": start, "expected_hex": "bb"},
            {"va": hex(va + 2), "foa": start + 2, "expected_hex": "000000"}])
        manifest["writes"].append({"name": hex(va), "va": hex(va + 1), "foa": start + 1, "before_hex": "04", "after_hex": "01"})
    return data, manifest


def main():
    cases = []
    with tempfile.TemporaryDirectory(prefix="dnf-revive-recovery-") as directory:
        target = Path(directory) / "synthetic.dat"
        for first, second in ((4, 4), (1, 1), (1, 4), (4, 1)):
            data, manifest = fixture(first, second)
            target.write_bytes(data)
            result = patch.recover(target, manifest)
            expected, _ = fixture()
            assert result["state"] == "before" and target.read_bytes() == expected
            cases.append({"initial": [first, second], "state": "before", "untargeted_bytes_unchanged": True})
        for first, guard in ((2, 0xBB), (1, 0x90)):
            data, manifest = fixture(first, 4, guard)
            target.write_bytes(data)
            try:
                patch.recover(target, manifest)
            except ValueError:
                pass
            else:
                raise AssertionError("accepted unknown byte/consumer drift")
            assert target.read_bytes() == data
            cases.append({"initial": [first, 4], "guard": hex(guard), "refused_without_writes": True})
    print(json.dumps({"status": "pass", "scope": "synthetic PE mixed recovery and refusal guards", "cases": cases}, indent=2))


if __name__ == "__main__":
    main()
