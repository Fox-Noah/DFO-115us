"""Keep the explicit upgrade exclusive with the normal gateway and GM tools."""
from contextlib import contextmanager
import json
import os
from pathlib import Path
import threading


def _reclaim_exited_guard(guard):
    """Read and delete the same Windows file only after its owner exited."""
    if os.name != 'nt':
        return False
    import ctypes
    from ctypes import wintypes

    kernel = ctypes.WinDLL('kernel32', use_last_error=True)
    kernel.CreateFileW.argtypes = [wintypes.LPCWSTR, wintypes.DWORD, wintypes.DWORD,
                                  wintypes.LPVOID, wintypes.DWORD, wintypes.DWORD, wintypes.HANDLE]
    kernel.CreateFileW.restype = wintypes.HANDLE
    kernel.ReadFile.argtypes = [wintypes.HANDLE, wintypes.LPVOID, wintypes.DWORD,
                               ctypes.POINTER(wintypes.DWORD), wintypes.LPVOID]
    kernel.ReadFile.restype = wintypes.BOOL
    kernel.OpenProcess.argtypes = [wintypes.DWORD, wintypes.BOOL, wintypes.DWORD]
    kernel.OpenProcess.restype = wintypes.HANDLE
    kernel.WaitForSingleObject.argtypes = [wintypes.HANDLE, wintypes.DWORD]
    kernel.WaitForSingleObject.restype = wintypes.DWORD
    kernel.SetFileInformationByHandle.argtypes = [wintypes.HANDLE, ctypes.c_int,
                                                 wintypes.LPVOID, wintypes.DWORD]
    kernel.SetFileInformationByHandle.restype = wintypes.BOOL
    kernel.CloseHandle.argtypes = [wintypes.HANDLE]
    kernel.CloseHandle.restype = wintypes.BOOL
    # Share reads/writes (renewal), but never deletion/replacement while this
    # handle owns the exact file being inspected. DELETE is required below.
    handle = kernel.CreateFileW(str(guard), 0x80000000 | 0x10000, 1 | 2,
                                None, 3, 0, None)
    if handle == wintypes.HANDLE(-1).value:
        return False
    try:
        data = ctypes.create_string_buffer(128)
        count = wintypes.DWORD()
        if not kernel.ReadFile(handle, data, len(data), ctypes.byref(count), None):
            return False
        raw = data.raw[:count.value].strip()
        if not raw or count.value == len(data) or not raw.isdigit():
            return False
        pid = int(raw)
        if not 0 < pid <= 0xffffffff:
            return False
        process = kernel.OpenProcess(0x100000 | 0x1000, False, pid)
        if process:
            try:
                exited = kernel.WaitForSingleObject(process, 0) == 0
            finally:
                kernel.CloseHandle(process)
        else:
            exited = ctypes.get_last_error() == 87  # invalid PID, not access denied
        if not exited:
            return False
        disposition = ctypes.c_ubyte(1)  # FILE_DISPOSITION_INFO.DeleteFile
        return bool(kernel.SetFileInformationByHandle(handle, 4, ctypes.byref(disposition),
                                                      ctypes.sizeof(disposition)))
    finally:
        kernel.CloseHandle(handle)


@contextmanager
def repair_lease(client, database_override=None):
    settings = client / 'Server/server/work/dfo-lan/runtime/storage/local.json'
    if not settings.is_file():
        yield
        return
    config = json.loads(settings.read_text(encoding='utf-8-sig'))
    path = Path(config.get('sqlite_path') or '')
    if not config.get('sqlite_path') or (path.drive and not path.is_absolute()):
        yield
        return
    if not path.is_absolute():
        path = settings.parent / path
    path = Path(database_override).resolve() if database_override is not None else path.resolve()
    if not path.is_file():
        yield
        return
    guard = Path(str(path) + '.admin-guard')
    identity = str(os.getpid())
    for attempt in range(2):
        try:
            with guard.open('x', encoding='ascii') as stream:
                stream.write(identity)
            break
        except FileExistsError:
            if attempt == 0 and _reclaim_exited_guard(guard):
                continue
            raise RuntimeError('存档管理锁正在占用，未执行修复；请退出游戏和管理工具后重试。')
    stop = threading.Event()

    def refresh():
        while not stop.wait(10):
            if guard.is_file() and guard.read_text(encoding='ascii') == identity:
                os.utime(guard, None)

    thread = threading.Thread(target=refresh, daemon=True)
    thread.start()
    previous = os.environ.get('DFO_SAVE_REPAIR_PARENT')
    os.environ['DFO_SAVE_REPAIR_PARENT'] = identity
    try:
        yield
    finally:
        stop.set()
        thread.join()
        if guard.is_file() and guard.read_text(encoding='ascii') == identity:
            guard.unlink()
        if previous is None:
            os.environ.pop('DFO_SAVE_REPAIR_PARENT', None)
        else:
            os.environ['DFO_SAVE_REPAIR_PARENT'] = previous
