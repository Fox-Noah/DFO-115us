"""Update Lua within the installed forwarding chain; never patch the EXE."""
from pathlib import Path
import argparse
import hashlib
import json
import os
import shutil
import subprocess
import sys
import pefile

SOURCE = Path(__file__).resolve().parent
ROOT = SOURCE.parents[1]
sys.path.insert(0, str(SOURCE.parent))
from directinput_import import directinput_layout, logger_export
BUILT = SOURCE / 'dist/DNFLua.dll'
MODULE = ROOT / 'DNFLua.dll'
EXE = ROOT / 'DFO.exe'
RECEIPT = SOURCE / 'deployment.json'
DEPENDENCIES = [SOURCE.parent/'tooltip90/deployment.json', SOURCE.parent/'client-crash-logger/deployment.json']


def sha(path):
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def exports(path, native=False):
    image = pefile.PE(str(path), fast_load=True)
    try:
        image.parse_data_directories(directories=[0])
        names = {row.name for row in image.DIRECTORY_ENTRY_EXPORT.symbols}
        required = {b'DirectInput8Create', b'RequestDNFLuaReload', b'StopDNFLuaBridge'}
        if native:
            required |= {b'DNFLuaEvaluateMpRegen', b'DNFLuaNativeRuleDelivered', b'DNFLuaPatchNumber'}
        if image.FILE_HEADER.Machine != 0x8664 or not required <= names:
            raise RuntimeError('Invalid Lua exports/architecture; no write.')
    finally:
        image.close()


def save(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2)+'\n', encoding='utf8')


def stopped():
    command = "$p=Get-CimInstance Win32_Process -Filter \"Name='DFO.exe'\"; foreach($i in $p){if(!$i.ExecutablePath){exit 8};if($i.ExecutablePath -eq '"+str(EXE).replace("'", "''")+"'){exit 7}}"
    if subprocess.run(['powershell.exe', '-NoProfile', '-Command', command], capture_output=True).returncode:
        raise RuntimeError('Owned client running or process query failed; no write.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=['check', 'update'])
    parser.add_argument('--expect-module-sha256')
    parser.add_argument('--candidate', type=Path, default=BUILT)
    args = parser.parse_args()
    offset, name = directinput_layout(EXE)
    if name != b'DNFUI.dll\0\0\0':
        raise RuntimeError('Expected existing DNFUI forwarding chain; no write.')
    rows = [json.loads(p.read_text(encoding='utf8')) for p in DEPENDENCIES]
    old = sha(MODULE)
    snapshots = {p: sha(p) for p in [EXE, ROOT/'DNFUI.dll', ROOT/'DNFLog.dll', ROOT/'lua115/init.lua']}
    for row, module in zip(rows, [ROOT/'DNFUI.dll', ROOT/'DNFLog.dll']):
        if row.get('module_sha256') != snapshots[module] or row.get('bridge_sha256') != old:
            raise RuntimeError('Forwarding dependency differs from receipt; no write.')
    logger_export(ROOT/'DNFLog.dll', rows[1])
    exports(MODULE)
    if args.mode == 'check':
        prior = json.loads(RECEIPT.read_text(encoding='utf8')) if RECEIPT.exists() else None
        if prior:
            if prior.get('state') != 'installed' or prior.get('module_sha256') != old:
                raise RuntimeError('Lua own receipt mismatch.')
            exports(MODULE, native=True)
        print(json.dumps(dict(import_offset=hex(offset), module_sha256=old,
                              source_build_sha256=sha(BUILT) if BUILT.exists() else None,
                              api=prior.get('api') if prior else 'legacy', client_started_by_ai=False), indent=2))
        return
    exports(args.candidate, native=True)
    candidate = sha(args.candidate)
    if not args.expect_module_sha256 or candidate != args.expect_module_sha256.lower():
        raise RuntimeError('Exact candidate hash required; no write.')
    if old == candidate:
        print('Lua already matches build; no write.')
        return
    stopped()
    recovery = SOURCE/'deploy-state/previous-DNFLua.dll'
    recovery.parent.mkdir(exist_ok=True)
    if recovery.exists():
        prior = json.loads(RECEIPT.read_text(encoding='utf8')) if RECEIPT.exists() else {}
        if sha(recovery) != prior.get('recovery_sha256', old):
            raise RuntimeError('Recovery slot contains unrelated data; no write.')
    else:
        shutil.copyfile(MODULE, recovery)
        if sha(recovery) != old:
            raise RuntimeError('Recovery readback failed; no installed write.')
    staged = ROOT/'.DNFLua-update.dll'
    if staged.exists():
        raise RuntimeError('Staging slot occupied; no installed write.')
    shutil.copyfile(args.candidate, staged)
    if sha(staged) != candidate:
        raise RuntimeError('Staging readback failed; no installed write.')
    stopped()
    if sha(MODULE) != old or any(sha(p) != digest for p, digest in snapshots.items()):
        raise RuntimeError('Consumer chain changed before update; no installed write.')
    receipt = dict(schema_version=1, state='prepared', api=12, module_sha256=candidate,
                   previous_module_sha256=old, recovery_sha256=sha(recovery),
                   dependency_receipts_before=rows, import_offset=offset,
                   exe_sha256=snapshots[EXE], client_started_by_ai=False)
    save(RECEIPT, receipt)
    os.replace(staged, MODULE)
    if sha(MODULE) != candidate or any(sha(p) != digest for p, digest in snapshots.items()):
        raise RuntimeError('Lua readback failed; inspect prepared receipt.')
    for path, row in zip(DEPENDENCIES, rows):
        row['bridge_sha256'] = candidate
        row['lua_dependency_update'] = dict(previous_sha256=old, current_sha256=candidate,
                                            exe_sha256_preserved=snapshots[EXE])
        save(path, row)
    receipt['state'] = 'installed'
    save(RECEIPT, receipt)
    print('DNFLua updated; EXE, DNFUI, DNFLog and init.lua preserved.')


if __name__ == '__main__':
    main()
