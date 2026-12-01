"""Close only the selected installation before an explicit save operation."""
import ctypes
from contextlib import ExitStack
from ctypes import wintypes
from pathlib import Path
import subprocess
import sys
import time

if __name__ == '__main__':
    sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'Server/server/work/dfo_probe_tools'))

from client_defaults import running_package_images
from report import load_copy


def win_call(dll, name, result, *arguments):
    function = getattr(dll, name)
    function.restype = result
    function.argtypes = arguments
    return function


def close_rows(rows):
    kernel = ctypes.WinDLL('kernel32', use_last_error=True)
    user = ctypes.WinDLL('user32', use_last_error=True)
    dword, handle, boolean = wintypes.DWORD, wintypes.HANDLE, wintypes.BOOL
    open_process = win_call(kernel, 'OpenProcess', handle, dword, boolean, dword)
    close_handle = win_call(kernel, 'CloseHandle', boolean, handle)
    wait = win_call(kernel, 'WaitForSingleObject', dword, handle, dword)
    terminate = win_call(kernel, 'TerminateProcess', boolean, handle, wintypes.UINT)
    query = win_call(kernel, 'QueryFullProcessImageNameW', boolean, handle, dword,
                     wintypes.LPWSTR, ctypes.POINTER(dword))
    get_pid = win_call(user, 'GetWindowThreadProcessId', dword, wintypes.HWND, ctypes.POINTER(dword))
    post = win_call(user, 'PostMessageW', boolean, wintypes.HWND, wintypes.UINT, wintypes.WPARAM, wintypes.LPARAM)
    callback = ctypes.WINFUNCTYPE(boolean, wintypes.HWND, wintypes.LPARAM)
    enum_windows = win_call(user, 'EnumWindows', boolean, callback, wintypes.LPARAM)

    with ExitStack() as stack:
        processes = {}
        controllers = set()
        # Keep the verified handle open through shutdown to avoid PID reuse.
        for row in sorted(rows, key=lambda row: not row['controller']):
            pid = row['pid']
            process = open_process(0x101001, False, pid)  # SYNCHRONIZE | QUERY_LIMITED_INFORMATION | TERMINATE
            if not process:
                error = ctypes.get_last_error()
                if error == 87:  # already exited
                    continue
                raise ctypes.WinError(error)
            stack.callback(close_handle, process)
            if wait(process, 0) == 0:
                continue
            image = ctypes.create_unicode_buffer(32768)
            length = dword(len(image))
            if not query(process, 0, image, ctypes.byref(length)):
                error = ctypes.get_last_error()
                if wait(process, 0) == 0:
                    continue
                raise ctypes.WinError(error)
            if Path(image.value).resolve() == Path(row['image']):
                processes[pid] = process
                if row['controller']:
                    controllers.add(pid)

        posted = set()

        @callback
        def request_close(window, _):
            pid = dword()
            get_pid(window, ctypes.byref(pid))
            # The launcher window's exit handler also terminates bundled Python,
            # which includes this save worker. Request normal exit from the client only.
            if pid.value in processes and pid.value not in controllers and post(window, 0x10, 0, 0):
                posted.add(pid.value)
            return True

        if not processes:
            return
        enum_windows(request_close, 0)
        deadline = time.monotonic() + 2
        for pid in posted:
            wait(processes[pid], max(0, int((deadline - time.monotonic()) * 1000)))
        for process in processes.values():
            if wait(process, 0) != 0 and not terminate(process, 1):
                error = ctypes.get_last_error()
                if wait(process, 0) != 0:
                    raise ctypes.WinError(error)
        deadline = time.monotonic() + 2
        for process in processes.values():
            wait(process, max(0, int((deadline - time.monotonic()) * 1000)))


def close_as_administrator(root):
    class ShellExecuteInfo(ctypes.Structure):
        _fields_ = [('size', wintypes.DWORD), ('mask', wintypes.ULONG), ('window', wintypes.HWND),
                    ('verb', wintypes.LPCWSTR), ('file', wintypes.LPCWSTR), ('arguments', wintypes.LPCWSTR),
                    ('directory', wintypes.LPCWSTR), ('show', ctypes.c_int), ('instance', wintypes.HINSTANCE),
                    ('idlist', ctypes.c_void_p), ('class_name', wintypes.LPCWSTR), ('class_key', wintypes.HKEY),
                    ('hotkey', wintypes.DWORD), ('icon', wintypes.HANDLE), ('process', wintypes.HANDLE)]

    shell = ctypes.WinDLL('shell32', use_last_error=True)
    kernel = ctypes.WinDLL('kernel32', use_last_error=True)
    execute = win_call(shell, 'ShellExecuteExW', wintypes.BOOL, ctypes.POINTER(ShellExecuteInfo))
    wait = win_call(kernel, 'WaitForSingleObject', wintypes.DWORD, wintypes.HANDLE, wintypes.DWORD)
    close = win_call(kernel, 'CloseHandle', wintypes.BOOL, wintypes.HANDLE)
    request = ShellExecuteInfo(size=ctypes.sizeof(ShellExecuteInfo), mask=0x140, verb='runas',
        file=sys.executable, arguments=subprocess.list2cmdline(['-X', 'utf8', '-B', str(Path(__file__).resolve()), str(root)]),
        directory=str(root))
    if not execute(ctypes.byref(request)):
        raise ctypes.WinError(ctypes.get_last_error())
    try:
        wait(request.process, 15000)
    finally:
        close(request.process)


def owned_rows(rows):
    return [row for row in rows if row['owned']]


def stop_runtime(root, notify):
    """Return whether the shared Windows client settings can also be updated."""
    rows = running_package_images(root)
    targets = owned_rows(rows)
    if targets:
        notify('progress', phase='closing_runtime')
        try:
            try:
                close_rows(targets)
            except PermissionError:
                close_as_administrator(root)
            rows = running_package_images(root)
            # An in-flight launch may publish one final child during shutdown.
            if owned_rows(rows):
                close_rows(owned_rows(rows))
                rows = running_package_images(root)
        except OSError as error:
            raise close_error(targets) from error
        if owned_rows(rows):
            raise close_error(owned_rows(rows))
    # Any remaining DFO belongs to another installation or has no readable image.
    return not rows


def close_error(rows):
    processes = '、'.join(f"{Path(row['image']).name} (PID {row['pid']})" for row in rows)
    return RuntimeError(load_copy()['messages']['close_runtime_failed'].format(processes=processes))


if __name__ == '__main__':
    # The elevated worker only closes processes. Save I/O stays in the original worker.
    root = Path(sys.argv[1]).resolve(strict=True)
    if not (root / 'DFO.exe').is_file():
        sys.exit(1)
    for _ in range(2):
        close_rows(owned_rows(running_package_images(root)))
