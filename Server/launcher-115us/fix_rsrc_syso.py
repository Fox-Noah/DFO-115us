"""Make the rc.exe/cvtres resource object acceptable to Go's PE loader.

`cvtres.exe` (and `link.exe`) emit an absolute-class COFF symbol named
`@comp.id` next to `@feat.00`. Go's object loader
(`cmd/link/internal/loadpe/ldpe.go`) only tolerates one absolute symbol --
`@feat.00`, the SEH marker -- and aborts on any other negative section number:

    rsrc.syso: 163202: sectnum < 0!

The resource payload itself is fine: `.rsrc$01` holds the directory (with
relocations into `.rsrc$02`, the resource images from DFO.ico), which is exactly
the split layout the linker's `addpersrc` expects. So the fix is narrow: drop the
absolute metadata symbols, keep the section symbols and the `$R......` symbols
the relocations point at, and renumber those relocation indices.

Usage:
    python fix_rsrc_syso.py build/rsrc.syso
"""
import argparse
import pathlib
import struct
import sys

SYMBOL_SIZE = 18
IMAGE_SYM_ABSOLUTE = -1
IMAGE_SYM_DEBUG = -2
# Symbols the Go loader skips on purpose.
KEEP = {'@feat.00'}


def read_symbol(data, offset, string_table):
    raw = data[offset:offset + 8]
    if raw[:4] == b'\x00\x00\x00\x00':
        if string_table is None:
            return ''
        start = string_table + struct.unpack_from('<I', raw, 4)[0]
        end = data.index(b'\x00', start)
        return data[start:end].decode('latin-1')
    return raw.rstrip(b'\x00').decode('latin-1')


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('object')
    args = ap.parse_args()

    path = pathlib.Path(args.object)
    data = bytearray(path.read_bytes())

    machine, nsec, _, symptr, nsym, optsz, _ = struct.unpack_from('<HHIIIHH', data, 0)
    if optsz != 0:
        raise SystemExit('unexpected optional header in a COFF object')

    symtab_end = symptr + nsym * SYMBOL_SIZE
    if symtab_end > len(data):
        raise SystemExit('symbol table runs past end of file')
    string_table = symtab_end if symtab_end < len(data) else None
    for i in range(nsec):
        _, _, _, raw_ptr, _, _, _, _, _ = struct.unpack_from('<IIIIIIHHI', data, 28 + i * 40)
        if raw_ptr and raw_ptr > symptr:
            raise SystemExit('section data after the symbol table; unsupported layout')

    # Walk the symbol table, remembering every record including aux entries.
    records = []
    index = 0
    while index < nsym:
        offset = symptr + index * SYMBOL_SIZE
        name = read_symbol(data, offset, string_table)
        _, section, _, _, naux = struct.unpack_from('<ihHBB', data, offset + 8)
        records.append((index, offset, SYMBOL_SIZE * (1 + naux), name, section))
        index += 1 + naux

    drop = {index for index, _, _, name, section in records
            if section < 0 and name not in KEEP}
    if not drop:
        print('nothing to fix: %s' % path)
        return 0

    kept_names = sorted(name for index, _, _, name, _ in records if index in drop)
    print('dropping absolute symbol(s): %s' % ', '.join(kept_names))

    # Renumber relocation targets: they use symbol-table indices.
    def remap(old):
        return old - sum(1 for dropped in drop if dropped < old)

    for i in range(nsec):
        header = 28 + i * 40
        _, _, _, _, relptr, _, nrel, _, _ = struct.unpack_from('<IIIIIIHHI', data, header)
        for r in range(nrel):
            at = relptr + r * 10
            rva, sym, kind = struct.unpack_from('<IIH', data, at)
            if sym in drop:
                raise SystemExit('relocation targets a dropped symbol (index %d)' % sym)
            struct.pack_into('<IIH', data, at, rva, remap(sym), kind)

    rebuilt = bytearray()
    for index, offset, size, _, _ in records:
        if index in drop:
            continue
        rebuilt += data[offset:offset + size]

    # NumberOfSymbols lives at offset 12; offset 8 is the symbol table pointer.
    struct.pack_into('<I', data, 12, remap(nsym))
    tail = data[symtab_end:] if string_table is not None else b''
    path.write_bytes(bytes(data[:symptr]) + bytes(rebuilt) + bytes(tail))

    # Read back the result and prove the loader precondition holds.
    check = path.read_bytes()
    _, _, _, symptr2, nsym2, _, _ = struct.unpack_from('<HHIIIHH', check, 0)
    string_table2 = symptr2 + nsym2 * SYMBOL_SIZE
    string_table2 = string_table2 if string_table2 < len(check) else None
    index = 0
    while index < nsym2:
        offset = symptr2 + index * SYMBOL_SIZE
        name = read_symbol(check, offset, string_table2)
        _, section, _, _, naux = struct.unpack_from('<ihHBB', check, offset + 8)
        if section < 0 and name not in KEEP:
            raise SystemExit('read-back still contains %r (section %d)' % (name, section))
        index += 1 + naux
    print('OK: %s now carries %d symbol(s)' % (path, nsym2))
    return 0


if __name__ == '__main__':
    sys.exit(main())
