"""Restore the popup enum changed by the obsolete set-point patch, with a byte guard."""
import argparse
import json
import struct
from pathlib import Path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--exe', required=True, type=Path)
    parser.add_argument('--work', required=True, type=Path)
    args = parser.parse_args()
    offset = 0x11CB6BD
    opcode = bytes.fromhex('c70511a6470d')
    original = opcode + struct.pack('<I', 2550)
    obsolete = opcode + struct.pack('<I', 100)
    args.work.mkdir(parents=True, exist_ok=True)
    with args.exe.open('r+b') as stream:
        stream.seek(offset)
        before = stream.read(10)
        if before not in (original, obsolete):
            raise RuntimeError('Unexpected instruction at 0x11CB6BD: ' + before.hex())
        record = {
            'file': str(args.exe.resolve()), 'instruction_offset': hex(offset),
            'before': before.hex(), 'after': original.hex(),
            'decoded_symbol': 'POPUP_WINDOW_TYPE_QUICKPARTY_RETRY',
            'symbol_blob_va': '0x14962d5f0', 'enum_value': 2550,
            'reason': 'This is a popup enum entry, not an equipment set point cap.',
            'modified': before != original,
        }
        evidence = args.work / 'popup-enum-restoration.json'
        if not evidence.exists():
            evidence.write_text(json.dumps(record, indent=2) + '\n', encoding='utf8')
        if before != original:
            stream.seek(offset + 6)
            stream.write(original[6:])
            stream.flush()
        stream.seek(offset)
        if stream.read(10) != original:
            raise RuntimeError('Instruction write did not persist')
    print(json.dumps(record))


if __name__ == '__main__':
    main()
