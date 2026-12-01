"""Apply anonymous client defaults without replacing existing user preferences."""
import ctypes
import json
import os
import pathlib


# This list is restricted to current native group-0 (COMMON) preferences.
# Server/character selection, history and account/character sections stay private.
COMMON_LIMITS = {
    'CONFIG_COMMON_CONFIG_VERSION': (3, 3),
    'CONFIG_COMMON_SCREEN_MODE': (0, 29),
    'CONFIG_UI_BICUBIC_MODE': (0, 1),
    'CONFIG_TEXTURE_POST_PROCESSING': (0, 1),
    'CONFIG_QUEST_GUIDE_WINDOW_STYLE': (0, 1),
    'CONFIG_COMMON_FULLSCREEN_V_SYNC_MODE': (0, 1),
    'CONFIG_COMMON_RESIZE_WIDTH': (1, 65535),
    'CONFIG_COMMON_RESIZE_HEIGHT': (1, 65535),
    'COFNIG_LIMIT_FRAME_RATE': (60, 300),
    'CONFIG_BRIGHTNESS_INTENCITY': (0, 100),
    'CONFIG_CONTRAST_INTENCITY': (0, 100),
    'CONFIG_GAMMA_INTENCITY': (0, 100),
    'CONFIG_SATURATION_INTENCITY': (0, 100),
    'CONFIG_COLORBLINDESS_FILTER_MODE': (0, 3),
    'CONFIG_COLORBLINDESS_FILTER_INTENCITY': (0, 100),
    'CONFIG_FPS_OPTIMIZATION': (0, 1),
    'CONFIG_USE_FLUSH_FILE': (0, 1),
    'CONFIG_OPTIMIZATION_DUNGEON_IMAGE_FORCE_RELEASE': (0, 1),
    'CONFIG_OPTIMIZATION_IMAGE_RELEASE_SPEED': (0, 1),
    'CONFIG_UPDATE_TIME_TRAINING_SHORT_CUT': (0, 1),
    'CONFIG_ITEM_TOOLTIP_IS_DETAIL': (0, 1),
    'CONFIG_ENABLE_POSTPROCESSEFFECT_WHILE_CAPTURING': (0, 1),
}


def local_config_path():
    """Resolve Windows' LocalAppDataLow known folder, including relocation."""
    class GUID(ctypes.Structure):
        _fields_ = [('data1', ctypes.c_uint32), ('data2', ctypes.c_uint16),
                    ('data3', ctypes.c_uint16), ('data4', ctypes.c_ubyte * 8)]

    local_low = GUID(0xA520A1A4, 0x1780, 0x4FF6,
                     (ctypes.c_ubyte * 8)(0xBD, 0x18, 0x16, 0x73, 0x43, 0xC5, 0xAF, 0x16))
    target = ctypes.c_wchar_p()
    shell = ctypes.WinDLL('shell32', use_last_error=True)
    get_folder = shell.SHGetKnownFolderPath
    get_folder.argtypes = [ctypes.POINTER(GUID), ctypes.c_uint32, ctypes.c_void_p,
                          ctypes.POINTER(ctypes.c_wchar_p)]
    get_folder.restype = ctypes.c_long
    result = get_folder(ctypes.byref(local_low), 0, None, ctypes.byref(target))
    if result < 0:
        raise OSError('Cannot resolve the client settings folder.')
    try:
        folder = pathlib.Path(target.value)
    finally:
        free = ctypes.WinDLL('ole32').CoTaskMemFree
        free.argtypes = [ctypes.c_void_p]
        free.restype = None
        free(ctypes.cast(target, ctypes.c_void_p))
    return folder / 'DNF' / 'DFO_UNIV.cfg'


def native_cfg_name(account):
    """Match 144ED1E70 -> 1403BE150, including the native long-ID fallback."""
    raw = account.encode('utf-16-le', errors='surrogatepass')
    if len(raw) // 2 >= 31:
        raw = 'invalid_id'.encode('utf-16-le')
    units = [int.from_bytes(raw[index:index + 2], 'little') for index in range(0, len(raw), 2)]
    value = 0
    for unit in units:
        value = (value * 0x1003F + unit) & 0xFFFFFFFF
    if units and value == 0:
        value = 1
    return '%d%d%d.cfg' % (value, units[0] if units else 0, len(units))


def merge_common(raw, defaults):
    """Insert missing ASCII COMMON keys while retaining every original byte."""
    if raw.startswith((b'\xef\xbb\xbf', b'\xff\xfe', b'\xfe\xff')) or b'\0' in raw:
        raise ValueError('已有 cfg 编码不是本基线的 ANSI 格式，已保留原件。')
    lines = raw.splitlines(keepends=True)
    if sum(line.strip().upper() == b'[DNF COMMON]' for line in lines) > 1:
        raise ValueError('已有 cfg 包含重复 COMMON 段，已保留原件。')
    begin = None
    end = len(lines)
    for index, line in enumerate(lines):
        item = line.strip()
        if item.upper() == b'[DNF COMMON]':
            if begin is None:
                begin = index
            continue
        if begin is not None and item.startswith(b'['):
            end = index
            break
    existing = set()
    if begin is not None:
        for line in lines[begin + 1:end]:
            key, separator, _ = line.partition(b'=')
            if separator:
                existing.add(key.strip().upper())
                if key.strip().upper() == b'CONFIG_COMMON_CONFIG_VERSION' and line.partition(b'=')[2].strip() != b'3':
                    raise ValueError('已有 cfg 版本不是 3，未修改不兼容配置。')
    missing = [(key, value) for key, value in defaults.items()
               if key.encode('ascii') not in existing]
    if not missing:
        return raw, 0
    newline = b'\r\n' if b'\r\n' in raw or not raw else b'\n'
    additions = b''.join(key.encode('ascii') + b'=' + str(value).encode('ascii') + newline
                         for key, value in missing)
    if begin is None:
        return b'[DNF COMMON]' + newline + additions + raw, len(missing)
    prefix = b''.join(lines[:end])
    if prefix and not prefix.endswith((b'\r', b'\n')):
        prefix += newline
    return prefix + additions + b''.join(lines[end:]), len(missing)


def load_defaults():
    source = pathlib.Path(__file__).with_name('client-defaults.json')
    config = json.loads(source.read_text(encoding='utf-8'))
    defaults = config.get('common')
    if config.get('schema') != 1 or not isinstance(defaults, dict):
        raise ValueError('Invalid client defaults schema.')
    for key, value in defaults.items():
        if key not in COMMON_LIMITS or type(value) is not int:
            raise ValueError('Client defaults contain an unsupported field.')
        minimum, maximum = COMMON_LIMITS[key]
        if not minimum <= value <= maximum:
            raise ValueError('Client defaults contain an out-of-range value.')
    for section, maximum in [('account', 286), ('character', 173)]:
        values = config.get(section)
        if not isinstance(values, dict):
            raise ValueError('Missing anonymous system option defaults.')
        for key, value in values.items():
            if not key.isascii() or not key.isdecimal() or not 0 <= int(key) < maximum:
                raise ValueError('System option position is out of range.')
            if type(value) is not int or not 0 <= value < 65535:
                raise ValueError('System option value is out of range.')
    roster = config.get('roster')
    if not isinstance(roster, dict):
        raise ValueError('Missing character slot defaults.')
    base = roster.get('base_characters')
    bonus = roster.get('target_bonus')
    maximum = roster.get('native_max_characters')
    if (any(type(value) is not int for value in [base, bonus, maximum])
            or base < 1 or bonus < 0 or base + bonus != maximum or maximum > 65534):
        raise ValueError('Character slot defaults do not match the declared native maximum.')
    return config


def apply_common_file(path, defaults, before_write):
    existed = path.exists()
    before = path.read_bytes() if existed else b''
    after, count = merge_common(before, defaults)
    result = {'path': str(path), 'common_added': count, 'created': not existed,
              'status': 'unchanged' if count == 0 else 'prepared',
              'changes': []}
    for key, value in defaults.items():
        # Only new fields are recorded; the private sections never enter a receipt.
        _, changed = merge_common(before, {key: value})
        if changed:
            result['changes'].append({'key': key, 'before': None, 'after': value})
    if count == 0:
        return result
    before_write(result)
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_name(path.name + '.115us-defaults-' + str(os.getpid()) + '.tmp')
    try:
        with temporary.open('xb') as stream:
            stream.write(after)
        if existed:
            if path.read_bytes() != before:
                raise RuntimeError('Client settings changed while defaults were being prepared.')
            os.replace(temporary, path)
        else:
            # Windows rename refuses an existing target; a newly created user
            # configuration cannot be replaced by this first-launch path.
            os.rename(temporary, path)
    finally:
        if temporary.exists():
            temporary.unlink()
    result['status'] = 'applied'
    return result


def running_package_images(client):
    """Read process identity only; never terminate or start another process."""
    class PROCESSENTRY32W(ctypes.Structure):
        _fields_ = [('dwSize', ctypes.c_uint32), ('cntUsage', ctypes.c_uint32),
                    ('th32ProcessID', ctypes.c_uint32), ('th32DefaultHeapID', ctypes.c_size_t),
                    ('th32ModuleID', ctypes.c_uint32), ('cntThreads', ctypes.c_uint32),
                    ('th32ParentProcessID', ctypes.c_uint32), ('pcPriClassBase', ctypes.c_int32),
                    ('dwFlags', ctypes.c_uint32), ('szExeFile', ctypes.c_wchar * 260)]

    kernel = ctypes.WinDLL('kernel32', use_last_error=True)
    snapshot = kernel.CreateToolhelp32Snapshot
    snapshot.argtypes = [ctypes.c_uint32, ctypes.c_uint32]
    snapshot.restype = ctypes.c_void_p
    first = kernel.Process32FirstW
    next_process = kernel.Process32NextW
    for function in [first, next_process]:
        function.argtypes = [ctypes.c_void_p, ctypes.POINTER(PROCESSENTRY32W)]
        function.restype = ctypes.c_int
    open_process = kernel.OpenProcess
    open_process.argtypes = [ctypes.c_uint32, ctypes.c_int, ctypes.c_uint32]
    open_process.restype = ctypes.c_void_p
    query = kernel.QueryFullProcessImageNameW
    query.argtypes = [ctypes.c_void_p, ctypes.c_uint32, ctypes.c_wchar_p,
                      ctypes.POINTER(ctypes.c_uint32)]
    query.restype = ctypes.c_int
    close = kernel.CloseHandle
    close.argtypes = [ctypes.c_void_p]
    close.restype = ctypes.c_int
    handle = snapshot(2, 0)
    if handle == ctypes.c_void_p(-1).value:
        raise OSError('无法读取运行进程，未应用任何修改。')
    names = {'dfo.exe', 'dnf_start.exe', 'dfolauncher.exe', 'probe.exe', 'probe-rebuilt.exe'}
    bin_dir = client / 'Server/server/work/dfo-lan/bin'
    probe_dir = client / 'Server/server/work/dfo_probe_tools'
    configured_image = None
    launcher = client / 'Server/server/launcher.local.json'
    if launcher.is_file():
        data = json.loads(launcher.read_text(encoding='utf-8-sig'))
        if data.get('server_binary'):
            image = pathlib.Path(data['server_binary'])
            if not image.is_absolute():
                image = launcher.parent / image
            image = image.resolve()
            if image.is_relative_to(client / 'Server'):
                configured_image = image
                names.add(image.name.lower())
    blocking = []
    try:
        entry = PROCESSENTRY32W()
        entry.dwSize = ctypes.sizeof(entry)
        more = first(handle, ctypes.byref(entry))
        if not more and ctypes.get_last_error() != 18:
            raise OSError('无法读取运行进程，未应用任何修改。')
        while more:
            name = entry.szExeFile.lower()
            launcher_name = name == 'dnf_start.exe' or (name.startswith('dnf_start.') and name.endswith('.exe'))
            gateway_name = name.startswith('wireprobe') and name.endswith('.exe')
            if name in names or launcher_name or gateway_name:
                process = open_process(0x1000, False, entry.th32ProcessID)
                image = None
                if process:
                    try:
                        buffer = ctypes.create_unicode_buffer(32768)
                        size = ctypes.c_uint32(len(buffer))
                        if query(process, 0, buffer, ctypes.byref(size)):
                            image = pathlib.Path(buffer.value).resolve()
                    finally:
                        close(process)
                owned = image is not None and (
                    image == client / 'DFO.exe'
                    or (launcher_name and image.is_relative_to(client))
                    or (name == 'dfolauncher.exe' and image.parent == bin_dir)
                    or (gateway_name and image.is_relative_to(bin_dir))
                    or (name in ('probe.exe', 'probe-rebuilt.exe') and image.parent == probe_dir)
                    or image == configured_image)
                if owned or name == 'dfo.exe':
                    blocking.append({'pid': entry.th32ProcessID, 'image': str(image or entry.szExeFile),
                                     'owned': owned, 'controller': launcher_name or name == 'dfolauncher.exe'})
            more = next_process(handle, ctypes.byref(entry))
    finally:
        close(handle)
    return blocking
