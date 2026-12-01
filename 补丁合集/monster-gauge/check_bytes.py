"""Verify this component's exact instruction/schema guards in the live PE."""
import argparse
import json
from pathlib import Path
import re

import pefile


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--client', type=Path, default=Path(__file__).resolve().parents[2] / 'DFO.exe')
    args = parser.parse_args()
    source = Path(__file__).with_name('guards.h').read_text('utf-8')
    guards = re.findall(r'\{"([^"]+)",\s*(0x[0-9a-f]+),\s*"([0-9a-f]+)"\}', source)
    assert guards
    pe = pefile.PE(str(args.client), fast_load=True)
    try:
        result = []
        for name, rva, value in guards:
            expected = bytes.fromhex(value)
            actual = pe.get_data(int(rva, 16), len(expected))
            if actual != expected:
                raise ValueError(f'{name} at {rva}: current bytes {actual.hex()}')
            result.append({'name': name, 'rva': rva, 'bytes': len(expected)})
        print(json.dumps({'pass': True, 'guards': result}, ensure_ascii=False))
    finally:
        pe.close()


if __name__ == '__main__':
    main()
