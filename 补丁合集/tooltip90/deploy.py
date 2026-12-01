"""Own only DNFUI.dll and the fixed 12-byte DNFLog -> DNFUI import span.

Never launches/stops a client, copies an EXE, or writes logger/Lua/PVF files.
"""
from pathlib import Path
import argparse
import hashlib
import json
import os
import shutil
import subprocess
import tempfile
import sys
import zipfile

import pefile

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
from directinput_import import directinput_layout, logger_export

SOURCE = Path(__file__).resolve().parent
ROOT = SOURCE.parents[1]
EXE = ROOT / 'DFO.exe'
MODULE = ROOT / 'DNFUI.dll'
BUILT = SOURCE / 'build/DNFUI.dll'
RECEIPT = SOURCE / 'deployment.json'
LOGGER_RECEIPT = SOURCE.parent / 'client-crash-logger/deployment.json'
OFFSET = None  # Assigned from the current DirectInput descriptor, never a prior PE layout.
BEFORE = bytes.fromhex('444e464c6f672e646c6c0000')
AFTER = bytes.fromhex('444e4655492e646c6c000000')
# DNFLog.dll: 10 chars + NUL + padding. DNFUI.dll: 9 chars + NUL + 2 padding.


def sha(path):
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def span(path=None, offset=None):
    path = EXE if path is None else path
    offset = directinput_layout(path)[0] if offset is None else offset
    with path.open('rb') as stream:
        stream.seek(offset)
        return stream.read(12)


def patch_span(path, offset, before, after):
    """Exact in-place write, with real-before guard; no whole-file rewrite."""
    if len(before) != 12 or len(after) != 12:
        raise RuntimeError('Only the exact 12-byte import span is writable')
    with path.open('r+b') as stream:
        stream.seek(offset)
        if stream.read(12) != before:
            raise RuntimeError('Import bytes changed; no write')
        stream.seek(offset)
        stream.write(after)
        stream.flush()
        os.fsync(stream.fileno())
    if span(path, offset) != after:
        raise RuntimeError('Import readback failed')


def canonical_sha():
    """Read-only digest with our span normalized; shared patches stay untouched."""
    digest = hashlib.sha256()
    with EXE.open('rb') as stream:
        remaining = OFFSET
        while remaining:
            block = stream.read(min(remaining, 1024 * 1024))
            if not block:
                raise RuntimeError('Truncated EXE')
            digest.update(block)
            remaining -= len(block)
        if len(stream.read(12)) != 12:
            raise RuntimeError('Truncated import span')
        digest.update(BEFORE)
        for block in iter(lambda: stream.read(1024 * 1024), b''):
            digest.update(block)
    return digest.hexdigest()


def export(path, forwarder=None):
    pe = pefile.PE(str(path), fast_load=True)
    try:
        if pe.FILE_HEADER.Machine != 0x8664 or pe.OPTIONAL_HEADER.Magic != 0x20b:
            raise RuntimeError(f'Expected PE64 module: {path}')
        pe.parse_data_directories(directories=[0])
        rows = [x for x in pe.DIRECTORY_ENTRY_EXPORT.symbols if x.name == b'DirectInput8Create']
        if len(rows) != 1 or (forwarder is not None and rows[0].forwarder != forwarder):
            raise RuntimeError(f'DirectInput forward contract changed: {path}')
        if path == BUILT and any(x.name and x.name.startswith(b'Tooltip90Test')
                                 for x in pe.DIRECTORY_ENTRY_EXPORT.symbols):
            raise RuntimeError('Synthetic test DLL cannot be deployed')
        return rows[0].forwarder.decode() if rows[0].forwarder else None
    finally:
        pe.close()


def layout():
    global OFFSET
    OFFSET, current = directinput_layout(EXE)
    logger = json.loads(LOGGER_RECEIPT.read_text(encoding='utf-8'))
    if logger['state'] != 'installed' or logger['offset'] != OFFSET or logger['installed_hex'] != BEFORE.hex():
        raise RuntimeError('Current logger deployment does not own the expected import slot')
    pe = pefile.PE(str(EXE), fast_load=True)
    try:
        if pe.FILE_HEADER.Machine != 0x8664 or pe.OPTIONAL_HEADER.Magic != 0x20b:
            raise RuntimeError('Expected PE64 DFO.exe')
        pe.parse_data_directories(directories=[1])
        rows = [r for r in pe.DIRECTORY_ENTRY_IMPORT
                if r.dll in (b'DNFLog.dll', b'DNFUI.dll', b'DNFLua.dll')]
        if len(rows) != 1 or [i.name for i in rows[0].imports] != [b'DirectInput8Create']:
            raise RuntimeError('Unexpected DirectInput import descriptors/symbols')
        if pe.get_offset_from_rva(rows[0].struct.Name) != OFFSET or span() not in (BEFORE, AFTER):
            raise RuntimeError('Import slot offset or padding changed')
    finally:
        pe.close()
    logger_export(ROOT / 'DNFLog.dll', logger)
    export(ROOT / 'DNFLua.dll')
    return current


def user_client_stopped():
    # Observe only exact owned image. Never stop or restart the user's client.
    # CIM can hide ExecutablePath for the running game. Use the limited-info
    # image query in that case; an inaccessible candidate is not proof of exit.
    command = '''$ErrorActionPreference='Stop'
Add-Type -TypeDefinition @'
using System;
using System.Text;
using System.Runtime.InteropServices;
public static class TooltipDeploymentImage {
    [DllImport("kernel32.dll", SetLastError=true)] static extern IntPtr OpenProcess(uint access,bool inherit,uint pid);
    [DllImport("kernel32.dll", CharSet=CharSet.Unicode, SetLastError=true)] static extern bool QueryFullProcessImageName(IntPtr process,uint flags,StringBuilder name,ref uint size);
    [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr handle);
    public static string Read(uint pid) {
        var handle=OpenProcess(0x1000,false,pid);
        if(handle==IntPtr.Zero) throw new System.ComponentModel.Win32Exception(Marshal.GetLastWin32Error());
        try { var name=new StringBuilder(32768); uint length=32768;
            if(!QueryFullProcessImageName(handle,0,name,ref length)) throw new System.ComponentModel.Win32Exception(Marshal.GetLastWin32Error());
            return name.ToString();
        } finally {CloseHandle(handle);}
    }
}
'@
foreach($candidate in Get-CimInstance Win32_Process -Filter "Name='DFO.exe'") {
    $candidatePath=$candidate.ExecutablePath
    if(!$candidatePath){$candidatePath=[TooltipDeploymentImage]::Read($candidate.ProcessId)}
    if($candidatePath -eq '__OWNED_EXE__'){exit 7}
}
'''.replace('__OWNED_EXE__', str(EXE).replace("'", "''"))
    result = subprocess.run(['powershell.exe', '-NoProfile', '-Command', command], capture_output=True)
    if result.returncode:
        raise RuntimeError('Owned DFO.exe is running or process query failed; user owns exit/restart. No write.')


def save(receipt):
    RECEIPT.write_text(json.dumps(receipt, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


def update_owned_module(prior, current, current_hash):
    """Replace only an installed, receipt-owned frontend; never patch the EXE."""
    if not prior or prior.get('schema_version') != 1 or prior.get('state') != 'applied' or current != AFTER:
        raise RuntimeError('Update requires an applied owned DNFUI deployment; no write')
    if not MODULE.exists() or sha(MODULE) != prior.get('module_sha256'):
        raise RuntimeError('Installed DNFUI.dll differs from its receipt; no write')
    chain = ((ROOT / 'DNFLog.dll', 'logger_sha256'), (ROOT / 'DNFLua.dll', 'bridge_sha256'))
    if any(sha(path) != prior.get(key) for path, key in chain):
        raise RuntimeError('Logger/Lua differs from the frontend receipt; no write')
    export(MODULE, b'DNFLog.DirectInput8Create')
    export(BUILT, b'DNFLog.DirectInput8Create')
    built_hash = sha(BUILT)
    if built_hash == prior['module_sha256']:
        print('Owned DNFUI already matches the build; no write.')
        return
    handle, filename = tempfile.mkstemp(prefix='.DNFUI-update-', suffix='.dll', dir=ROOT)
    os.close(handle)
    staged = Path(filename)
    try:
        shutil.copyfile(BUILT, staged)
        if sha(staged) != built_hash:
            raise RuntimeError('Staged module copy readback failed; no installed write')
        user_client_stopped()
        if sha(EXE) != current_hash or span() != AFTER:
            raise RuntimeError('EXE changed before module update; no installed write')
        if sha(MODULE) != prior['module_sha256'] or any(sha(path) != prior[key] for path, key in chain):
            raise RuntimeError('Owned module or forwarding chain changed before update; no installed write')
        os.replace(staged, MODULE)
        if sha(MODULE) != built_hash or sha(EXE) != current_hash:
            raise RuntimeError('Module update readback differs; inspect current files')
        prior['module_sha256'] = built_hash
        save(prior)
    finally:
        staged.unlink(missing_ok=True)
    print('Updated only owned DNFUI.dll and its receipt; EXE/import/shared patches preserved.')



def update_without_readback(work):
    """Update the existing frontend without checks or reading written files."""
    prior = json.loads(RECEIPT.read_text(encoding='utf-8-sig'))
    handle, filename = tempfile.mkstemp(prefix='.DNFUI-update-', suffix='.dll', dir=ROOT)
    os.close(handle)
    staged = Path(filename)
    try:
        shutil.copyfile(BUILT, staged)
        os.replace(staged, MODULE)
        prior.update(module_sha256=None, built_module=str(BUILT),
                     formal_release_module=str(BUILT), local_diagnostics_retained=False,
                     release_role='formal', update_method='no-readback',
                     active_task=work.name, client_started_by_ai=False)
        save(prior)
    finally:
        staged.unlink(missing_ok=True)
    print('Updated the owned DNFUI.dll and receipt without hashes or post-write readback; no client launched.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=['check', 'apply', 'update', 'revert'])
    parser.add_argument('--expect-exe-sha256')
    parser.add_argument('--no-readback', action='store_true', help='Update without hashing or post-write readback')
    parser.add_argument('--work', type=Path, help='Task directory for the previous module')
    args = parser.parse_args()
    if args.no_readback:
        if args.mode != 'update' or args.work is None:
            parser.error('--no-readback requires update and an explicit --work directory')
        update_without_readback(args.work.resolve())
        return
    current = layout()
    current_hash = sha(EXE)
    if args.mode == 'check':
        print(json.dumps({'exe': str(EXE), 'offset': OFFSET, 'offset_hex': hex(OFFSET),
                          'current_hex': current.hex(), 'before_hex': BEFORE.hex(), 'after_hex': AFTER.hex(),
                          'exe_sha256': current_hash,
                          'deployed_module_sha256': sha(MODULE) if MODULE.exists() else None,
                          'built_module_sha256': sha(BUILT) if BUILT.exists() else None,
                          'logger_forward': logger_export(ROOT / 'DNFLog.dll', json.loads(LOGGER_RECEIPT.read_text(encoding='utf-8'))),
                          'receipt': str(RECEIPT), 'client_started_by_ai': False}, ensure_ascii=False, indent=2))
        return
    user_client_stopped()
    if not args.expect_exe_sha256 or args.expect_exe_sha256.lower() != current_hash:
        raise RuntimeError('Exact current --expect-exe-sha256 is required; no write')
    prior = json.loads(RECEIPT.read_text(encoding='utf-8')) if RECEIPT.exists() else None
    if prior and (prior['exe'] != str(EXE) or prior['offset'] != OFFSET or
                  prior['before_hex'] != BEFORE.hex() or prior['after_hex'] != AFTER.hex()):
        raise RuntimeError('Foreign or altered component receipt; no write')
    if args.mode == 'update':
        update_owned_module(prior, current, current_hash)
        return
    unchanged = canonical_sha()
    if args.mode == 'revert':
        if not prior or prior['state'] not in ('prepared', 'applied'):
            raise RuntimeError('No owned deployment to revert')
        if MODULE.exists() and sha(MODULE) != prior['module_sha256']:
            raise RuntimeError('DNFUI.dll changed; no write')
        if sha(EXE) != current_hash:
            raise RuntimeError('EXE changed since check; no write')
        if current == AFTER:
            patch_span(EXE, OFFSET, AFTER, bytes.fromhex(prior['before_hex']))
        elif prior['state'] != 'prepared':
            raise RuntimeError('Installed import is absent; no write')
        if canonical_sha() != unchanged:
            raise RuntimeError('Bytes outside component span changed concurrently')
        if MODULE.exists():
            MODULE.unlink()
        prior.update(state='reverted', exe_reverted_sha256=sha(EXE))
        save(prior)
        print('Reverted only DNFUI import span/module; logger, Lua and all other EXE changes preserved.')
        return
    export(BUILT, b'DNFLog.DirectInput8Create')
    built_hash = sha(BUILT)
    if current == AFTER:
        if prior and prior['state'] == 'applied' and MODULE.exists() and sha(MODULE) == prior['module_sha256'] == built_hash:
            print('Already applied; no write.')
            return
        raise RuntimeError('DNFUI import already present; explicit owned update is required')
    if MODULE.exists() and not (prior and prior['state'] == 'prepared' and sha(MODULE) == prior['module_sha256'] == built_hash):
        raise RuntimeError('Existing DNFUI.dll is not this prepared component; preserved')
    receipt = {'schema_version': 1, 'state': 'prepared', 'exe': str(EXE), 'offset': OFFSET,
               'before_hex': current.hex(), 'after_hex': AFTER.hex(),
               'exe_before_sha256': current_hash, 'module_sha256': built_hash,
               'logger_sha256': sha(ROOT / 'DNFLog.dll'), 'bridge_sha256': sha(ROOT / 'DNFLua.dll'),
               'client_started_by_ai': False}
    save(receipt)
    if sha(EXE) != current_hash:
        raise RuntimeError('EXE changed before write; no write')
    shutil.copyfile(BUILT, MODULE)
    if sha(MODULE) != built_hash:
        raise RuntimeError('Module copy readback failed; receipt remains prepared')
    patch_span(EXE, OFFSET, current, AFTER)
    if canonical_sha() != unchanged:
        raise RuntimeError('Bytes outside component span changed concurrently')
    if sha(ROOT / 'DNFLog.dll') != receipt['logger_sha256'] or sha(ROOT / 'DNFLua.dll') != receipt['bridge_sha256']:
        raise RuntimeError('Logger/Lua changed concurrently; inspect independently')
    receipt.update(state='applied', exe_after_sha256=sha(EXE))
    save(receipt)
    print('DNFUI deployed with exact 12-byte import patch; no client/launcher started.')


if __name__ == '__main__':
    main()
