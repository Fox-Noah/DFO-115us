"""Apply or restore the exact patch spans prepared for this unpacked client."""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import subprocess

import pefile

HERE = Path(__file__).resolve().parent


def number(value):
    return int(value, 0) if isinstance(value, str) else value


def require_stopped(path):
    env = dict(os.environ, DNF_REPATCH_IMAGE=str(path.resolve()))
    command = ("$expected=$env:DNF_REPATCH_IMAGE; "
               "$p=@(Get-CimInstance Win32_Process -Filter \"Name='DFO.exe'\" | "
               "Where-Object {$_.ExecutablePath -and "
               "[string]::Equals($_.ExecutablePath,$expected,[StringComparison]::OrdinalIgnoreCase)}); "
               "if($p.Count){exit 7}")
    result = subprocess.run(['powershell.exe', '-NoProfile', '-Command', command],
                            env=env, capture_output=True, check=False)
    if result.returncode:
        raise RuntimeError('The target client is running or the process query failed; user owns exit/restart')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['check', 'apply', 'revert'])
    parser.add_argument('--manifest', type=Path, default=HERE / 'manifest.json')
    parser.add_argument('--client', type=Path)
    parser.add_argument('--report', type=Path)
    args = parser.parse_args()
    plan = json.loads(args.manifest.read_text(encoding='utf-8-sig'))
    path = args.client or Path(plan['client'])
    edits = plan['patches']
    pe = pefile.PE(str(path), fast_load=True)
    try:
        if (pe.FILE_HEADER.Machine != 0x8664 or
                pe.OPTIONAL_HEADER.ImageBase != number(plan['image_base']) or
                pe.OPTIONAL_HEADER.AddressOfEntryPoint != number(plan['entry_rva']) or
                pe.OPTIONAL_HEADER.SizeOfImage != number(plan['size_of_image']) or
                path.stat().st_size != plan['file_size']):
            raise RuntimeError('This plan belongs to a different unpacked PE layout')
        intervals = []
        for edit in edits:
            offset = number(edit['foa'])
            before, after = bytes.fromhex(edit['before_hex']), bytes.fromhex(edit['after_hex'])
            if not before or len(before) != len(after):
                raise RuntimeError('Patch spans must preserve length: ' + edit['name'])
            if offset < 0 or offset + len(before) > plan['file_size']:
                raise RuntimeError('Patch is outside the file: ' + edit['name'])
            if edit.get('rva') is not None and pe.get_offset_from_rva(number(edit['rva'])) != offset:
                raise RuntimeError('RVA/file mapping changed: ' + edit['name'])
            intervals.append((offset, offset + len(before)))
        intervals.sort()
        if any(a[1] > b[0] for a, b in zip(intervals, intervals[1:])):
            raise RuntimeError('Overlapping patch spans')
    finally:
        pe.close()
    if args.action != 'check':
        require_stopped(Path(plan.get('host_client', str(path))))
    restoring = args.action == 'revert'
    changed = []
    counts = {'before': 0, 'after': 0}
    with path.open('rb' if args.action == 'check' else 'r+b') as stream:
        for edit in edits:
            offset = number(edit['foa'])
            before, after = bytes.fromhex(edit['before_hex']), bytes.fromhex(edit['after_hex'])
            stream.seek(offset)
            current = stream.read(len(before))
            if current not in (before, after):
                raise RuntimeError('Patch bytes changed: ' + edit['name'])
            counts['before' if current == before else 'after'] += 1
            desired = before if restoring else after
            if current != desired:
                changed.append((edit, current, desired))
        for guard in plan.get('guards', []):
            stream.seek(number(guard['foa']))
            expected = bytes.fromhex(guard['expected_hex'])
            if stream.read(len(expected)) != expected:
                raise RuntimeError('Consumer bytes changed: ' + guard['name'])
        if args.action != 'check':
            # Code/data are made available before callers are redirected.
            order = {'data': 0, 'cave': 1, 'header': 2, 'hook': 3, 'import': 4}
            changed.sort(key=lambda row: order.get(row[0].get('kind'), 3), reverse=restoring)
            for edit, current, desired in changed:
                stream.seek(number(edit['foa']))
                if stream.read(len(current)) != current:
                    raise RuntimeError('Patch bytes changed before write: ' + edit['name'])
            for edit, current, desired in changed:
                stream.seek(number(edit['foa']))
                stream.write(desired)
            stream.flush()
            os.fsync(stream.fileno())
            for edit, current, desired in changed:
                stream.seek(number(edit['foa']))
                if stream.read(len(desired)) != desired:
                    raise RuntimeError('Written bytes differ: ' + edit['name'])
    status = ('restored' if restoring else 'installed') if args.action != 'check' else (
        'installed' if counts['after'] == len(edits) else 'ready' if counts['before'] == len(edits) else 'mixed')
    report = dict(status=status, client=str(path), action=args.action, patches=len(edits),
                  declared_bytes=sum(len(bytes.fromhex(e['after_hex'])) for e in edits),
                  before_count=counts['before'], after_count=counts['after'],
                  written_spans=len(changed) if args.action != 'check' else 0,
                  client_started_by_ai=False)
    if args.report:
        args.report.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(report, ensure_ascii=False))


if __name__ == '__main__':
    main()
