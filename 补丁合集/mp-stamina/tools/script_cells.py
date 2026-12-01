"""Pvf110 ToScriptText typed-cell contract used for official CLI readback.

Source text only. This module never opens or parses a PVF archive.
"""
import re
import struct

NUMBER = re.compile(r"[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?\Z")
TAG = re.compile(r"\[[^\]\r\n]+\]\Z")


def decode_escape(value):
    out = []
    index = 0
    escapes = {"\\": "\\", "r": "\r", "n": "\n", "t": "\t", "`": "`"}
    while index < len(value):
        if value[index] == "\\" and index + 1 < len(value) and value[index + 1] in escapes:
            out.append(escapes[value[index + 1]])
            index += 2
        else:
            out.append(value[index])
            index += 1
    return "".join(out)


def canonical_cells(text):
    """Yield exact (type, value) tuples expected from batch-json-records."""
    for line_number, line in enumerate(text.splitlines(), 1):
        if line == "#PVF_File":
            continue
        if line.startswith("RAW\t"):
            raw = bytes.fromhex(line[4:])
            if len(raw) % 5:
                raise ValueError(f"RAW cell width at source line {line_number}")
            for offset in range(0, len(raw), 5):
                yield raw[offset], struct.unpack_from("<i", raw, offset + 1)[0]
        elif line.startswith("\t"):
            for value in [v for v in line.split("\t")[1:] if v] or [""]:
                if value.startswith("{S08}"):
                    yield 8, decode_escape(value[5:])
                elif len(value) >= 2 and value.startswith("`") and value.endswith("`"):
                    yield 6, decode_escape(value[1:-1])
                elif re.fullmatch(r"[+-]?\d+", value):
                    yield 0, (int(value) + 2**31) % 2**32 - 2**31
                elif NUMBER.fullmatch(value):
                    yield 2, struct.unpack("<i", struct.pack("<f", float(value)))[0]
                else:
                    yield 6, decode_escape(value)
        elif TAG.fullmatch(line):
            yield 3, line
        else:
            raise ValueError(f"Unexpected source notation at line {line_number}: {line[:100]}")


def archive_cells(record):
    for cell in record["cells"]:
        tag = cell["type"]
        value = cell.get("text") if tag in (3, 6) else cell.get("reference") if tag == 8 else cell["value"]
        yield tag, value
