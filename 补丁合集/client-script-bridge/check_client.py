"""Read current PE guard bytes/hashes used by the bridge. No execution/write."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import pefile


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--client', type=Path, required=True)
    args = parser.parse_args()
    image = pefile.PE(str(args.client), fast_load=True)
    root = Path(__file__).resolve().parent
    rows = []
    def record(name, rva, expected):
        rows.append(dict(name=name, rva=hex(rva), passed=image.get_data(rva, len(expected)) == expected))
    def digest(rva, size):
        return hashlib.sha256(image.get_data(rva, size)).hexdigest()
    for path in [root/'bridge.cpp', *root.glob('skill-*.h')]:
        source = path.read_text(encoding='utf8')
        arrays = {name: bytes(int(n.strip(), 0) for n in body.split(',') if n.strip())
                  for name, body in re.findall(r'const unsigned char (\w+)\[\]\s*=\s*\{([^}]+)\}', source)}
        for match in re.finditer(r'memcmp\(image\+(0x[0-9a-f]+),(\w+),sizeof\(\2\)\)', source):
            record(path.name+':'+match[2], int(match[1], 16), arrays[match[2]])
        for match in re.finditer(r'nativeBodyMatches\(image,(0x[0-9a-f]+),(0x[0-9a-f]+|\d+),"([0-9a-f]{64})"\)', source):
            rva, size = int(match[1], 16), int(match[2], 0)
            if rva in (0x5d30370, 0x9185b80):
                continue  # Explicit alternative complete contracts below.
            rows.append(dict(name=path.name+':body', rva=hex(rva), passed=digest(rva, size) == match[3]))
        if path.name == 'bridge.cpp':
            for name, rva in [('prologue', 0x767e5d0), ('readPrologue', 0x7095020)]:
                record(name, rva, arrays[name])
    settings = (root/'patch-settings.h').read_text(encoding='utf8')
    for match in re.finditer(r'\{"[^"\n]+",(0x[0-9a-f]+),"([0-9a-f]+)",PatchEncoding::\w+,\w+,(0x[0-9a-f]+),"([0-9a-f]+)"', settings):
        record('startup-site', int(match[1], 16), bytes.fromhex(match[2]))
        record('startup-context', int(match[3], 16), bytes.fromhex(match[4]))
    leaf_section = settings.split('inline constexpr PatchLeaf PatchLeaves[]{', 1)[1].split('};', 1)[0]
    for rva, text in re.findall(r'\{(0x[0-9a-f]+),"([0-9a-f]+)"\}', leaf_section):
        record('startup-complete-leaf', int(rva, 16), bytes.fromhex(text))
    body = digest(0x5d30370, 0x3be)
    copy_ok = body == 'b690c6221e5f22619553a4995d63245bac4cc447d863dfe3e0208908b1d873a9' or (
        body == 'd8bcc3e2143893e53f2d33472772994c479cfcc1fc337e5af695887518e2672f' and
        digest(0x9185b80, 260) == '114b061bc155f0dc4d7c62cd259bccb4a4e6f83b060eaceda4e4b9eb59ef5525')
    rows.append(dict(name='attack-copy-complete-contract', rva='0x5d30370', passed=copy_ok))
    rows.append(dict(name='PE-contract', passed=image.FILE_HEADER.Machine == 0x8664 and
                     image.FILE_HEADER.TimeDateStamp == 0x6a969118 and
                     image.OPTIONAL_HEADER.SizeOfImage in (0x10486000, 0xf89f000)))
    image.close()
    ok = all(row['passed'] for row in rows)
    print(json.dumps(dict(passed=ok, checks=len(rows), rows=rows), indent=2))
    raise SystemExit(0 if ok else 1)


if __name__ == '__main__':
    main()
