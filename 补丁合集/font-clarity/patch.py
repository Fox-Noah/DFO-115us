"""Own only two bytes in the default font's native startup policy."""
from pathlib import Path
import argparse
import hashlib
import importlib.util
import json
import os
import pefile

SOURCE = Path(__file__).resolve().parent
ROOT = SOURCE.parents[1]
EXE = ROOT / 'DFO.exe'
RECEIPT = SOURCE / 'deployment.json'
RVA = 0x700C31D
BEFORE = bytes.fromhex('41 b1 02 c6 44 24 20 0e 41 b0 0b 33 d2 48 8b c8 4c 8b 10 41 ff 52 40')
AFTER = bytes.fromhex('41 b1 01 c6 44 24 20 0e 41 b0 00 33 d2 48 8b c8 4c 8b 10 41 ff 52 40')
CHANGES = (2, 10)


def sha():
    with EXE.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def alternate_sha(offset, replacement):
    digest = hashlib.sha256()
    with EXE.open('rb') as stream:
        remaining = offset
        while remaining:
            block = stream.read(min(remaining, 1024 * 1024))
            if not block:
                raise RuntimeError('Truncated EXE')
            digest.update(block)
            remaining -= len(block)
        if len(stream.read(len(replacement))) != len(replacement):
            raise RuntimeError('Truncated policy')
        digest.update(replacement)
        for block in iter(lambda: stream.read(1024 * 1024), b''):
            digest.update(block)
    return digest.hexdigest()


def location():
    pe = pefile.PE(str(EXE), fast_load=True)
    try:
        if pe.FILE_HEADER.Machine != 0x8664 or pe.OPTIONAL_HEADER.ImageBase != 0x140000000:
            raise RuntimeError('Unexpected client PE')
        return pe.get_offset_from_rva(RVA)
    finally:
        pe.close()


def read(offset):
    with EXE.open('rb') as stream:
        stream.seek(offset)
        return stream.read(len(BEFORE))


def user_client_stopped():
    # Reuse the package's exact-image query; it never stops any process.
    path = SOURCE.parent / 'tooltip90/deploy.py'
    spec = importlib.util.spec_from_file_location('tooltip_frontend_deployment', path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    module.user_client_stopped()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=('check', 'apply', 'revert'))
    parser.add_argument('--expect-exe-sha256')
    args = parser.parse_args()
    offset = location()
    current = read(offset)
    current_sha = sha()
    if current not in (BEFORE, AFTER):
        raise RuntimeError('Startup policy does not match either exact owned state')
    if args.mode == 'check':
        print(json.dumps({'state': 'applied' if current == AFTER else 'original',
                          'exe_sha256': current_sha, 'raw': hex(offset),
                          'owned_bytes': 2, 'startup_policy': [0, 1, 14] if current == AFTER else [11, 2, 14]},
                         ensure_ascii=False))
        return
    if not args.expect_exe_sha256 or args.expect_exe_sha256.lower() != current_sha:
        raise RuntimeError('Exact current --expect-exe-sha256 required; no write')
    wanted = AFTER if args.mode == 'apply' else BEFORE
    if current == wanted:
        print('Already matches requested policy; no write')
        return
    if args.mode == 'revert':
        if not RECEIPT.exists():
            raise RuntimeError('No owned deployment receipt; no write')
        prior = json.loads(RECEIPT.read_text(encoding='utf-8'))
        if prior.get('exe') != str(EXE) or prior.get('offset') != offset or prior.get('after_hex') != AFTER.hex():
            raise RuntimeError('Foreign receipt; no write')
    user_client_stopped()
    if sha() != current_sha or read(offset) != current:
        raise RuntimeError('Client changed before patch; no write')
    expected_sha = alternate_sha(offset, wanted)
    with EXE.open('r+b') as stream:
        stream.seek(offset)
        if stream.read(len(current)) != current:
            raise RuntimeError('Guard changed before write')
        # Exactly two one-byte writes; no PE rewrite, copy or backup.
        for index in CHANGES:
            stream.seek(offset + index)
            stream.write(wanted[index:index+1])
        stream.flush()
        os.fsync(stream.fileno())
    after_sha = sha()
    if read(offset) != wanted or after_sha != expected_sha:
        raise RuntimeError('Post-write differs; inspect exact two owned bytes')
    RECEIPT.write_text(json.dumps({'state': args.mode, 'exe': str(EXE), 'rva': RVA, 'offset': offset,
                                  'before_hex': BEFORE.hex(), 'after_hex': AFTER.hex(),
                                  'changed_relative_offsets': list(CHANGES), 'owned_byte_count': 2,
                                  'exe_before_sha256': current_sha, 'exe_after_sha256': after_sha,
                                  'outside_owned_bytes_unchanged': True,
                                  'client_started_or_stopped_by_ai': False}, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps({'state': args.mode, 'exe_sha256': after_sha, 'owned_bytes': 2,
                      'outside_owned_bytes_unchanged': True}, ensure_ascii=False))


if __name__ == '__main__':
    main()
