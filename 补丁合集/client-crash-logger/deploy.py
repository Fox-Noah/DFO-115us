"""Install the package's persistent passive logger without starting the client."""
from pathlib import Path
import argparse
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile

import pefile

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
from directinput_import import directinput_layout, logger_export, ORIGINAL_SPANS

SOURCE = Path(__file__).resolve().parent
ROOT = SOURCE.parents[1]
EXE = ROOT / 'DFO.exe'
MODULE = ROOT / 'DNFLog.dll'
BUILT = SOURCE / 'build/DNFLog.dll'
RECEIPT = SOURCE / 'deployment.json'
LOG = ROOT / '日志/客户端闪退.jsonl'
ORIGINAL = b'DNFLua.dll\0\0'
INSTALLED = b'DNFLog.dll\0\0'
LEGACY = b'Diag115.dll\0'
FRONTEND = b'DNFUI.dll\0\0\0'
FRONTEND_MODULE = ROOT / 'DNFUI.dll'
FRONTEND_RECEIPT = SOURCE.parent / 'tooltip90/deployment.json'


def sha(path):
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def receipt_matches_exe(receipt):
    path = receipt.get('exe')
    return isinstance(path, str) and bool(path) and (ROOT / path).resolve() == EXE


def stopped():
    command = ("$p=Get-CimInstance Win32_Process -Filter \"Name='DFO.exe'\" | "
               "Where-Object {!$_.ExecutablePath -or $_.ExecutablePath -eq '" + str(EXE).replace("'", "''") + "'}; if($p){exit 7}")
    result = subprocess.run(['powershell.exe', '-NoProfile', '-Command', command], capture_output=True)
    if result.returncode:
        raise RuntimeError('Client running or ownership check failed; user owns exit/restart. No write.')


def forwarding_export(path, expected):
    image = pefile.PE(str(path), fast_load=True)
    try:
        image.parse_data_directories(directories=[0])
        exports = [entry for entry in image.DIRECTORY_ENTRY_EXPORT.symbols
                   if entry.name == b'DirectInput8Create']
        if (image.FILE_HEADER.Machine != 0x8664 or image.OPTIONAL_HEADER.Magic != 0x20b or
                len(exports) != 1 or exports[0].forwarder != expected):
            raise RuntimeError(f'Frontend/logger forwarding contract changed: {path}; no write.')
    finally:
        image.close()


def owned_frontend(offset):
    """Recognize only the independently receipted frontend; never adopt its slot."""
    if not FRONTEND_RECEIPT.exists() or not RECEIPT.exists():
        raise RuntimeError('DNFUI frontend or logger ownership receipt is absent; no write.')
    frontend = json.loads(FRONTEND_RECEIPT.read_text(encoding='utf-8'))
    logger = json.loads(RECEIPT.read_text(encoding='utf-8'))
    if (frontend.get('state') != 'applied' or not receipt_matches_exe(frontend) or
            frontend.get('offset') != offset or frontend.get('before_hex') != INSTALLED.hex() or
            frontend.get('after_hex') != FRONTEND.hex() or not FRONTEND_MODULE.exists() or
            sha(FRONTEND_MODULE) != frontend.get('module_sha256')):
        raise RuntimeError('DNFUI frontend differs from its tooltip90 receipt; no write.')
    if (logger.get('state') != 'installed' or not receipt_matches_exe(logger) or
            logger.get('offset') != offset or logger.get('original_hex') not in tuple(x.hex() for x in ORIGINAL_SPANS) or
            logger.get('installed_hex') != INSTALLED.hex() or not MODULE.exists() or
            sha(MODULE) != logger.get('module_sha256') or
            sha(MODULE) != frontend.get('logger_sha256')):
        raise RuntimeError('Existing logger ownership differs under DNFUI frontend; no write.')
    forwarding_export(FRONTEND_MODULE, b'DNFLog.DirectInput8Create')
    logger_export(MODULE, logger)


def import_layout():
    offset, current = directinput_layout(EXE)
    if current == FRONTEND:
        owned_frontend(offset)
    return offset, current


def canonical_sha(offset, original=ORIGINAL):
    digest = hashlib.sha256()
    with EXE.open('rb') as stream:
        remaining = offset
        while remaining:
            block = stream.read(min(remaining, 1024 * 1024))
            if not block:
                raise RuntimeError('Truncated executable')
            digest.update(block)
            remaining -= len(block)
        stream.read(12)
        digest.update(original)
        for block in iter(lambda: stream.read(1024 * 1024), b''):
            digest.update(block)
    return digest.hexdigest()


def save(receipt):
    RECEIPT.write_text(json.dumps(receipt, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


def patch_import(offset, before, after):
    with EXE.open('r+b') as stream:
        stream.seek(offset)
        if stream.read(12) != before:
            raise RuntimeError('Import changed since inspection; no write.')
        stream.seek(offset)
        stream.write(after)
        stream.flush()
        os.fsync(stream.fileno())
    if import_layout()[1] != after:
        raise RuntimeError('Import readback failed')


def update_module(offset, current, current_sha, candidate, expected_module_sha):
    """Update only our DLL and dependency receipts; keep the frontend and EXE."""
    prior = json.loads(RECEIPT.read_text(encoding='utf-8'))
    old_sha = sha(MODULE)
    if (prior.get('state') != 'installed' or not receipt_matches_exe(prior) or
            prior.get('offset') != offset or prior.get('installed_hex') != INSTALLED.hex() or
            old_sha != prior.get('module_sha256') or current not in (INSTALLED, FRONTEND)):
        raise RuntimeError('Update requires a currently owned logger; no write.')
    if not expected_module_sha or sha(candidate) != expected_module_sha.lower():
        raise RuntimeError('Exact candidate --expect-module-sha256 is required; no write.')
    contract = {'forward_contract': 'dnflua-wrapper-v1', 'module_sha256': expected_module_sha.lower()}
    logger_export(candidate, contract)
    bridge_before = sha(ROOT / 'DNFLua.dll')
    if bridge_before != prior.get('bridge_sha256'):
        raise RuntimeError('Existing DNFLua differs from the logger receipt; no write.')
    frontend = json.loads(FRONTEND_RECEIPT.read_text(encoding='utf-8')) if current == FRONTEND else None
    frontend_before = sha(FRONTEND_MODULE) if frontend else None
    stopped()
    handle, filename = tempfile.mkstemp(prefix='.DNFLog-update-', suffix='.dll', dir=ROOT)
    os.close(handle)
    staged = Path(filename)
    try:
        shutil.copyfile(candidate, staged)
        if sha(staged) != contract['module_sha256']:
            raise RuntimeError('Candidate copy readback failed; no installed write.')
        stopped()
        if (sha(EXE) != current_sha or sha(MODULE) != old_sha or
                sha(ROOT / 'DNFLua.dll') != bridge_before or
                (frontend and sha(FRONTEND_MODULE) != frontend_before)):
            raise RuntimeError('Current consumer chain changed before update; no installed write.')
        os.replace(staged, MODULE)
        if (sha(MODULE) != contract['module_sha256'] or sha(EXE) != current_sha or
                sha(ROOT / 'DNFLua.dll') != bridge_before or
                (frontend and sha(FRONTEND_MODULE) != frontend_before)):
            raise RuntimeError('Logger update readback failed; inspect current chain.')
        prior.update(contract, previous_module_sha256=old_sha,
                     module_update_exe_sha256=current_sha, client_started_by_ai=False)
        save(prior)
        if frontend:
            frontend['logger_sha256'] = contract['module_sha256']
            frontend['logger_dependency_update'] = {
                'previous_sha256': old_sha, 'current_sha256': contract['module_sha256'],
                'exe_sha256_readback': current_sha, 'frontend_sha256_preserved': frontend_before,
                'client_started_by_ai': False,
            }
            FRONTEND_RECEIPT.write_text(json.dumps(frontend, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    finally:
        staged.unlink(missing_ok=True)
    import_layout()
    print('Updated only DNFLog.dll and dependency receipts; EXE, DNFUI and DNFLua preserved.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=['check', 'install', 'update', 'revert'])
    parser.add_argument('--expect-exe-sha256')
    parser.add_argument('--expect-module-sha256')
    parser.add_argument('--candidate', type=Path)
    parser.add_argument('--legacy-receipt', type=Path)
    args = parser.parse_args()
    offset, before = import_layout()
    current_sha = sha(EXE)
    if args.mode == 'check':
        print(json.dumps({'import': before.rstrip(b'\0').decode(), 'exe_sha256': current_sha,
                          'module_sha256': sha(MODULE) if MODULE.exists() else None,
                          'fixed_log': str(LOG), 'receipt': str(RECEIPT),
                          'frontend_receipt': str(FRONTEND_RECEIPT) if before == FRONTEND else None,
                          'forward_chain': ['DNFUI.dll', 'DNFLog.dll', 'DNFLua.dll']
                          if before == FRONTEND else None}, ensure_ascii=False))
        return
    if args.mode == 'update':
        if not args.expect_exe_sha256 or current_sha != args.expect_exe_sha256.lower():
            raise RuntimeError('Current EXE hash must match --expect-exe-sha256; no write.')
        update_module(offset, before, current_sha, args.candidate or BUILT, args.expect_module_sha256)
        return
    if before == FRONTEND:
        raise RuntimeError('Owned DNFUI frontend is active. Revert tooltip90 first with '
                           '补丁合集/tooltip90/deploy.py revert, then maintain logger; no write.')
    stopped()
    if not args.expect_exe_sha256 or current_sha != args.expect_exe_sha256:
        raise RuntimeError('Current EXE hash must match --expect-exe-sha256; no write.')
    prior = json.loads(RECEIPT.read_text(encoding='utf-8')) if RECEIPT.exists() else None
    if args.mode == 'revert':
        if (not prior or not receipt_matches_exe(prior) or prior.get('offset') != offset or
                prior.get('original_hex') not in tuple(x.hex() for x in ORIGINAL_SPANS) or
                before != INSTALLED or sha(MODULE) != prior['module_sha256']):
            raise RuntimeError('Installed logger changed; no restoration.')
        patch_import(offset, INSTALLED, bytes.fromhex(prior['original_hex']))
        MODULE.unlink()
        prior.update(state='reverted', exe_reverted_sha256=sha(EXE))
        save(prior)
        print('Restored original 12-byte import; fixed log retained; no game launch.')
        return
    legacy = None
    if before == LEGACY:
        if not args.legacy_receipt:
            raise RuntimeError('Legacy logger migration needs its exact deployment receipt.')
        legacy = json.loads(args.legacy_receipt.read_text(encoding='utf-8'))
        if (legacy['state'] != 'deployed' or legacy['offset'] != offset or
                legacy['old_hex'] != ORIGINAL.hex() or legacy['exe_after_sha256'] != current_sha or
                sha(ROOT / 'Diag115.dll') != legacy['module_sha256']):
            raise RuntimeError('Legacy logger identity mismatch; no write.')
    if MODULE.exists() and (not prior or sha(MODULE) != prior['module_sha256']):
        raise RuntimeError('Existing DNFLog.dll is not owned by this installer; preserved.')
    if before == INSTALLED and (not prior or not receipt_matches_exe(prior) or
            prior.get('offset') != offset or
            prior.get('original_hex') not in tuple(x.hex() for x in ORIGINAL_SPANS)):
        raise RuntimeError('Installed import differs from its logger receipt; no write.')
    logger_export(BUILT, {'forward_contract': 'dnflua-wrapper-v1', 'module_sha256': sha(BUILT)})
    original = before if before in ORIGINAL_SPANS else (bytes.fromhex(prior['original_hex'])
               if before == INSTALLED and prior and prior.get('offset') == offset else ORIGINAL)
    receipt = {'schema_version': 1, 'state': 'prepared', 'exe': str(EXE), 'offset': offset,
               'original_hex': original.hex(), 'installed_hex': INSTALLED.hex(),
               'original_exe_sha256': canonical_sha(offset, original), 'exe_before_sha256': current_sha,
               'module_sha256': sha(BUILT), 'bridge_sha256': sha(ROOT / 'DNFLua.dll'),
               'dstr_sha256': sha(ROOT / 'dstr.dat'), 'fixed_log': str(LOG),
               'forward_contract': 'dnflua-wrapper-v1',
               'client_started_by_ai': False}
    save(receipt)
    LOG.parent.mkdir(exist_ok=True)
    LOG.touch(exist_ok=True)
    if sha(EXE) != current_sha:
        raise RuntimeError('Executable changed before deployment; no write.')
    shutil.copyfile(BUILT, MODULE)
    if sha(MODULE) != receipt['module_sha256']:
        raise RuntimeError('Module readback failed')
    patch_import(offset, before, INSTALLED)
    receipt.update(state='installed', exe_after_sha256=sha(EXE))
    save(receipt)
    if sha(ROOT / 'DNFLua.dll') != receipt['bridge_sha256'] or sha(ROOT / 'dstr.dat') != receipt['dstr_sha256']:
        raise RuntimeError('Existing bridge or translation changed concurrently; inspect before proceeding.')
    if legacy:
        (ROOT / 'Diag115.dll').unlink()
        legacy.update(state='migrated_to_fixed_logger', fixed_receipt=str(RECEIPT))
        args.legacy_receipt.write_text(json.dumps(legacy, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print('Installed persistent passive logger. Fixed log:', LOG)
    print('No client or launcher started. EXE SHA256:', receipt['exe_after_sha256'])


if __name__ == '__main__':
    main()
