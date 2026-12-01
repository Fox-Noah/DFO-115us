"""Apply/check/revert the equipment-tooltip fame line hide patch.

Writes only the manifest-declared byte ranges, guarded by exact original
bytes. No EXE copy is kept; rollback is `revert` using before_hex.
"""
from __future__ import annotations

import json
import argparse
import hashlib
import os
import subprocess
from pathlib import Path

HERE = Path(__file__).resolve().parent
MANIFEST = json.loads((HERE / "manifest.json").read_text(encoding="utf-8"))


def read_range(path: Path, foa: int, n: int) -> bytes:
    with path.open("rb") as f:
        f.seek(foa)
        return f.read(n)


def state(path: Path, patches=None) -> str:
    patches = MANIFEST['patches'] if patches is None else patches
    patched = unpatched = 0
    for p in patches:
        cur = read_range(path, int(p["foa"], 16), len(bytes.fromhex(p["before_hex"]))).hex()
        patched += cur == p["after_hex"]
        unpatched += cur == p["before_hex"]
    n = len(patches)
    if patched == n:
        return "applied"
    if unpatched == n:
        return "original"
    return f"mixed (patched={patched} original={unpatched} of {n})"


def digest(path: Path) -> str:
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def require_client_stopped(target: Path) -> None:
    env = dict(os.environ, FAME_PATCH_TARGET=str(target.resolve()))
    script = "$expected=$env:FAME_PATCH_TARGET; $ids=@(Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -and [string]::Equals([IO.Path]::GetFullPath($_.ExecutablePath),$expected,[StringComparison]::OrdinalIgnoreCase) } | ForEach-Object {$_.ProcessId}); ConvertTo-Json -InputObject $ids -Compress"
    result = subprocess.run(['powershell.exe', '-NoProfile', '-Command', script],
                            env=env, capture_output=True, check=True)
    if json.loads(result.stdout.decode('utf-8-sig')):
        raise RuntimeError('The package client is running; preserve it and apply after the user exits')


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', nargs='?', choices=('check', 'apply', 'revert'), default='check')
    parser.add_argument('target', nargs='?', type=Path, default=Path(MANIFEST['target']))
    parser.add_argument('--expect-exe-sha256')
    parser.add_argument('--report', type=Path)
    parser.add_argument('--new-only', action='store_true', help='Only the 20261010 additions; keep the earlier generic fix')
    args = parser.parse_args()
    cmd, target = args.action, args.target
    patches = [p for p in MANIFEST['patches'] if not args.new_only or p.get('introduced') == '20261010']
    before_hash = digest(target)
    if cmd == "check":
        print(json.dumps(dict(state=state(target, patches), sha256=before_hash, patches=len(patches))))
        return 0
    if not args.expect_exe_sha256 or before_hash != args.expect_exe_sha256.lower():
        raise RuntimeError('Supply the current --expect-exe-sha256; shared EXE changes are preserved')
    require_client_stopped(target)
    edits = []
    for p in patches:
        foa = int(p["foa"], 16)
        before = bytes.fromhex(p["before_hex"])
        after = bytes.fromhex(p["after_hex"])
        src, dst = (before, after) if cmd == "apply" else (after, before)
        if len(src) != len(dst):
            raise RuntimeError('Patch must preserve instruction span length')
        current = read_range(target, foa, len(src))
        if current == dst:
            continue  # already in target state
        if current != src:
            raise RuntimeError(f"REFUSE: {p['va']} bytes drifted, expected {src.hex()} got {current.hex()}")
        edits.append((foa, src, dst))
    # Validate every owned range before the first write, then change only those
    # ranges. There is no whole-EXE rewrite, backup, temporary EXE or replacement.
    with target.open('r+b') as stream:
        for offset, src, dst in edits:
            stream.seek(offset)
            if stream.read(len(src)) != src:
                raise RuntimeError('Bytes changed after validation; no further writes')
            stream.seek(offset)
            stream.write(dst)
        stream.flush()
        os.fsync(stream.fileno())
    result = dict(action=cmd, state=state(target, patches), new_only=args.new_only, before_sha256=before_hash,
                  after_sha256=digest(target), changed_ranges=len(edits),
                  changed_bytes=sum(len(dst) for _, _, dst in edits))
    if result['state'] != ('applied' if cmd == 'apply' else 'original'):
        raise RuntimeError('Patch readback did not reach the requested state')
    if args.report:
        args.report.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
