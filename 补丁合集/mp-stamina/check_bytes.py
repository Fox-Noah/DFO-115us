"""Read the current PE and verify only this module's named byte guards."""
import argparse
import json
import re
import struct
from pathlib import Path


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--client", required=True, type=Path)
    args = parser.parse_args()
    data = args.client.read_bytes()
    pe = struct.unpack_from("<I", data, 0x3C)[0]
    assert data[:2] == b"MZ" and data[pe:pe + 4] == b"PE\0\0"
    count = struct.unpack_from("<H", data, pe + 6)[0]
    size = struct.unpack_from("<H", data, pe + 20)[0]
    sections = []
    for index in range(count):
        offset = pe + 24 + size + index * 40
        _, virtual, raw_size, raw = struct.unpack_from("<IIII", data, offset + 8)
        sections.append((virtual, raw_size, raw))
    source = Path(__file__).with_name("guards.h").read_text(encoding="utf-8")
    guards = re.findall(r'\{"([^"]+)",\s*(0x[0-9a-f]+),\s*"([0-9a-f]+)"\}', source)
    assert len(guards) == 12
    verified = []
    for name, rva_text, text in guards:
        rva = int(rva_text, 16)
        expected = bytes.fromhex(text)
        for virtual, raw_size, raw in sections:
            if virtual <= rva and rva + len(expected) <= virtual + raw_size:
                actual = data[raw + rva - virtual:raw + rva - virtual + len(expected)]
                break
        else:
            raise ValueError(f"{name}: RVA has no complete raw range")
        if actual != expected:
            raise ValueError(f"{name}: byte mismatch at {rva_text}: {actual.hex()}")
        verified.append({"name": name, "rva": rva_text, "bytes": len(expected)})
    print(json.dumps({"status": "pass", "client": str(args.client), "guards": verified}, ensure_ascii=False))


if __name__ == "__main__":
    main()
