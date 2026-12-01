"""Local DNF_Start contract around the upstream native gateway and client host."""
import argparse
import ctypes
import json
import os
import pathlib
import socket
import subprocess
import sys
import time

MODULE = pathlib.Path(__file__).resolve().parent.parent
ROOT = MODULE.parents[2]
TOOLS = MODULE.parent / 'dfo_probe_tools'
NATIVE = MODULE / 'bin' / 'dfolauncher.exe'
FLAGS = getattr(subprocess, 'CREATE_NO_WINDOW', 0)
SESSION_TAG = 'roles_persist_select_actor_town_world_live_detail_dungeon_manual_current_next37'


class ProcessImageUnavailable(RuntimeError):
    """The PID is not proved dead, and its ownership could not be verified."""


def _process_image(pid):
    from ctypes import wintypes
    kernel = ctypes.WinDLL('kernel32', use_last_error=True)
    kernel.OpenProcess.argtypes = [wintypes.DWORD, wintypes.BOOL, wintypes.DWORD]
    kernel.OpenProcess.restype = wintypes.HANDLE
    kernel.QueryFullProcessImageNameW.argtypes = [wintypes.HANDLE, wintypes.DWORD,
                                               wintypes.LPWSTR, ctypes.POINTER(wintypes.DWORD)]
    kernel.QueryFullProcessImageNameW.restype = wintypes.BOOL
    kernel.GetExitCodeProcess.argtypes = [wintypes.HANDLE, ctypes.POINTER(wintypes.DWORD)]
    kernel.GetExitCodeProcess.restype = wintypes.BOOL
    kernel.CloseHandle.argtypes = [wintypes.HANDLE]
    kernel.CloseHandle.restype = wintypes.BOOL
    handle = kernel.OpenProcess(0x1000, False, int(pid))
    if not handle:
        error = ctypes.get_last_error()
        if error == 87:
            return None
        raise ProcessImageUnavailable('Cannot inspect PID %s: OpenProcess failed (Win32 %s).' % (pid, error))
    try:
        size = wintypes.DWORD(32768)
        buffer = ctypes.create_unicode_buffer(size.value)
        if not kernel.QueryFullProcessImageNameW(handle, 0, buffer, ctypes.byref(size)):
            error = ctypes.get_last_error()
            exit_code = wintypes.DWORD()
            # A listener may exit after netstat/OpenProcess. Only a confirmed
            # termination is absence; a failed query is not proof of death.
            if kernel.GetExitCodeProcess(handle, ctypes.byref(exit_code)) and exit_code.value != 259:
                return None
            raise ProcessImageUnavailable(
                'Cannot read image for PID %s: QueryFullProcessImageNameW failed (Win32 %s).' % (pid, error))
        return pathlib.Path(buffer.value).resolve()
    finally:
        kernel.CloseHandle(handle)


def _listeners(port):
    result = subprocess.run(['netstat', '-ano', '-p', 'tcp'], capture_output=True,
                            creationflags=FLAGS, check=True)
    # Numeric TCP rows are ASCII; the system header uses the Windows locale.
    return {int(parts[4]) for line in result.stdout.decode('ascii', errors='ignore').splitlines()
            if len(parts := line.split()) == 5 and parts[0] == 'TCP'
            and parts[3] == 'LISTENING' and parts[1].rsplit(':', 1)[-1] == str(port)}


def _gateway_base_port():
    """基准网关端口：DFO_GATEWAY_PORT > <root>/server/launcher.local.json 的
    gateway_port > 默认 7001（与 dfolauncher/DFO_Start 的自动避让基准一致）。"""
    base = 7001
    try:
        local = json.loads((ROOT / 'server' / 'launcher.local.json').read_text(encoding='utf-8-sig'))
        value = local.get('gateway_port')
        if isinstance(value, int) and not isinstance(value, bool) and 1 <= value <= 65535:
            base = value
    except (OSError, ValueError):
        pass
    try:
        env = int(os.environ.get('DFO_GATEWAY_PORT', '') or 0)
        if 1 <= env <= 65535:
            base = env
    except ValueError:
        pass
    return base


def _all_listeners():
    """一次 netstat 取全部 TCP 监听端口：{port: {pid, ...}}。"""
    result = subprocess.run(['netstat', '-ano', '-p', 'tcp'], capture_output=True,
                            creationflags=FLAGS, check=True)
    listeners = {}
    for line in result.stdout.decode('ascii', errors='ignore').splitlines():
        parts = line.split()
        if len(parts) == 5 and parts[0] == 'TCP' and parts[3] == 'LISTENING':
            try:
                port = int(parts[1].rsplit(':', 1)[-1])
                pid = int(parts[4])
            except ValueError:
                continue
            listeners.setdefault(port, set()).add(pid)
    return listeners


def _existing_server():
    """复用已证本包会话；GUI已选定端口时不再扫描邻近端口。"""
    allowed = (MODULE / 'bin').resolve()
    base = _gateway_base_port()
    try:
        selected = int(os.environ.get('DFO_GATEWAY_PORT', '') or 0)
    except ValueError:
        selected = 0
    ports = [selected] if 1 <= selected <= 65535 else range(base, min(base + 32, 65536))
    listeners = _all_listeners()
    own = {}
    for port in ports:
        verified = set()
        unverified = False
        for pid in listeners.get(port, ()):
            try:
                image = _process_image(pid)
            except ProcessImageUnavailable as error:
                print('Gateway listener not reused: port %s, PID %s; %s' % (port, pid, error),
                      file=sys.stderr)
                unverified = True
                continue
            if image is None:
                continue
            if image is not None and image.is_relative_to(allowed) and (
                    image.name.casefold().startswith('wireprobe') and image.suffix.casefold() == '.exe'):
                verified.add(pid)
            else:
                unverified = True
        if verified and not unverified:
            own[port] = verified
    if not own:
        return None
    for path in sorted((MODULE / 'runtime').glob('roles_*/run.json'),
                       key=lambda p: p.stat().st_mtime, reverse=True):
        state = json.loads(path.read_text(encoding='utf-8-sig'))
        for port, owners in own.items():
            if state.get('server_pid') in owners:
                with socket.create_connection(('127.0.0.1', port)):
                    return path.parent, state
    raise RuntimeError('The package gateway has no matching ready session; use the GUI server restart.')


def _clear_dead_lease():
    config_path = MODULE / 'runtime' / 'storage' / 'local.json'
    config = json.loads(config_path.read_text(encoding='utf-8-sig'))
    database = pathlib.Path(config['sqlite_path'])
    if not database.is_absolute():
        database = config_path.parent / database
    guard = pathlib.Path(str(database.resolve()) + '.admin-guard')
    try:
        with guard.open('rb') as stream:
            original = os.fstat(stream.fileno())
            raw = stream.read()
        pid = int(raw.decode('ascii').strip())
    except (OSError, ValueError):
        return
    if not 1 <= pid <= 0xffffffff:
        raise RuntimeError('Invalid SQLite lease owner PID %s; lease preserved.' % pid)
    try:
        image = _process_image(pid)
    except ProcessImageUnavailable as error:
        raise RuntimeError('Cannot verify SQLite lease owner PID %s; lease preserved. %s' % (pid, error)) from error
    if image is None:
        try:
            current = guard.stat()
            if (not os.path.samestat(original, current) or
                    (original.st_size, original.st_mtime_ns) != (current.st_size, current.st_mtime_ns) or
                    guard.read_bytes() != raw):
                raise RuntimeError('SQLite lease changed during owner inspection; lease preserved.')
        except FileNotFoundError:
            return
        guard.unlink(missing_ok=True)


def _repair_profile():
    """本机可选的 --repair-profile：让 launcher.local.json 覆盖 profile 写死的网关二进制。

    PVF 默认 profile 里 "binary" 写死了 bin/wireprobe-pvf.exe；早先 launcher.local.json
    的 "server_binary" 只在 --json-mode 才生效，导致重建后的网关始终没被启动。
    本机配置加 repair_profile 指向一份同内容的本地 profile（只改 binary），原生宿主
    就会按它选程序；不配置时行为与原来完全一致。
    """
    try:
        local = json.loads((ROOT / 'server' / 'launcher.local.json').read_text(encoding='utf-8-sig'))
    except (OSError, ValueError):
        return None
    value = local.get('repair_profile')
    if not isinstance(value, str) or not value.strip():
        return None
    path = pathlib.Path(value.strip())
    if not path.is_absolute():
        path = ROOT / path
    return path if path.is_file() else None


def _start_server():
    existing = _existing_server()
    if existing:
        return existing
    _clear_dead_lease()
    tag = SESSION_TAG
    out = MODULE / 'runtime' / tag
    out.mkdir(parents=True, exist_ok=True)
    # A new server session replaces the previous logs and readiness state.
    (out / 'run.json').unlink(missing_ok=True)
    argv = [str(NATIVE), 'launch', '--root', str(ROOT),
            '--server-only', '--tag', tag,
            '--owner-pid', str(os.getppid())]
    profile = _repair_profile()
    if profile is not None:
        argv.extend(['--repair-profile', str(profile)])
    with (out / 'native-launch.out').open('wb') as stdout, (out / 'native-launch.err').open('wb') as stderr:
        process = subprocess.Popen(argv, cwd=ROOT,
                                   stdout=stdout, stderr=stderr, stdin=subprocess.DEVNULL,
                                   creationflags=FLAGS)
    # This helper returns after readiness. The GUI (or invoking shell), rather
    # than this short-lived helper, owns the native server session's lifetime.
    # 没有人为的等待上限：派生缓存换代后的冷启动实测超过十分钟，拍秒数只会把
    # 正常推进的启动掐死。结束条件只有两个真实信号——网关就绪文件出现，或
    # 编排进程自己退出（异常）。中途要取消由启动器结束本进程，不靠计时器。
    ready = out / 'run.json'
    while True:
        if ready.is_file():
            return _existing_server()
        if process.poll() is not None:
            details = (out / 'native-launch.err').read_text(encoding='utf-8', errors='replace')
            raise RuntimeError('Gateway startup failed: %s\nLogs: %s' % (details[-4000:], out))
        time.sleep(.1)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--check', action='store_true')
    parser.add_argument('--server-only', action='store_true')
    parser.add_argument('--client-only', action='store_true')
    args = parser.parse_args()
    if args.check:
        return subprocess.run([str(NATIVE), 'launch', '--root', str(ROOT), '--check'],
                              cwd=ROOT, creationflags=FLAGS).returncode
    if args.client_only:
        session = _existing_server()
        if session is None:
            raise RuntimeError('No package-owned gateway is ready.')
    else:
        session = _start_server()
    out, state = session
    if not args.server_only:
        local = json.loads((ROOT / 'server' / 'launcher.local.json').read_text(encoding='utf-8-sig'))
        client = pathlib.Path(local['client_dir'])
        if not client.is_absolute():
            client = (ROOT / 'server' / client).resolve()
        env = os.environ.copy()
        env['DFO_CLIENT_DIR'] = str(client)
        env['DFO_NATIVE_LAUNCHER'] = str(NATIVE)
        with (out / 'client-helper.out').open('wb') as stdout, (out / 'client-helper.err').open('wb') as stderr:
            subprocess.Popen([sys.executable, str(TOOLS / 'channel_probe.py'), str(out), 'interactive'],
                             cwd=ROOT, env=env, stdin=subprocess.DEVNULL, stdout=stdout,
                             stderr=stderr, creationflags=FLAGS)
        print('Client launch requested. UI/gameplay acceptance remains separate.')
    else:
        print('Server ready (server-only mode).')
    print('Logs:', out)
    return 0


if __name__ == '__main__':
    # DNF_Start reads the helper's output as UTF-8, including Chinese errors.
    sys.stdout.reconfigure(encoding='utf-8')
    sys.stderr.reconfigure(encoding='utf-8')
    try:
        sys.exit(main())
    except Exception as exc:
        print('ERROR:', exc, file=sys.stderr)
        sys.exit(1)
