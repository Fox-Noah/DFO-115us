"""Resolve the live DirectInput descriptor and its exact 12-byte DLL name span."""
from pathlib import Path
import hashlib

import pefile

DIRECTINPUT_NAMES = (b'dinput8.dll', b'DNFLua.dll', b'Diag115.dll', b'DNFLog.dll', b'DNFUI.dll')
ORIGINAL_SPANS = (b'DNFLua.dll\0\0', b'dinput8.dll\0')


def logger_export(path, receipt):
    """Accept the legacy forwarder or the exact receipted DNFLua wrapper."""
    path = Path(path)
    image = pefile.PE(str(path), fast_load=True)
    try:
        if image.FILE_HEADER.Machine != 0x8664 or image.OPTIONAL_HEADER.Magic != 0x20b:
            raise RuntimeError('Expected PE64 logger; no write.')
        image.parse_data_directories(directories=[0])
        rows = [row for row in image.DIRECTORY_ENTRY_EXPORT.symbols
                if row.name == b'DirectInput8Create']
        if len(rows) != 1:
            raise RuntimeError('Logger DirectInput export changed; no write.')
        row = rows[0]
        if row.forwarder == b'DNFLua.DirectInput8Create':
            return 'DNFLua.DirectInput8Create'
        section = image.get_section_by_rva(row.address)
        if (row.forwarder is not None or section is None or
                not section.Characteristics & 0x20000000 or
                receipt.get('forward_contract') != 'dnflua-wrapper-v1'):
            raise RuntimeError('Unsupported logger DirectInput contract; no write.')
        with path.open('rb') as stream:
            digest = hashlib.file_digest(stream, 'sha256').hexdigest()
        if digest != receipt.get('module_sha256'):
            raise RuntimeError('Logger wrapper differs from its receipt; no write.')
        return 'wrapper → DNFLua.DirectInput8Create'
    finally:
        image.close()


def directinput_layout(path):
    image = pefile.PE(str(path), fast_load=True)
    try:
        if image.FILE_HEADER.Machine != 0x8664 or image.OPTIONAL_HEADER.Magic != 0x20b:
            raise RuntimeError('Expected PE64 DirectInput host; no write.')
        image.parse_data_directories(directories=[1])
        rows = [row for row in image.DIRECTORY_ENTRY_IMPORT
                if any(item.name == b'DirectInput8Create' for item in row.imports)]
        if (len(rows) != 1 or rows[0].dll not in DIRECTINPUT_NAMES or
                [item.name for item in rows[0].imports] != [b'DirectInput8Create']):
            raise RuntimeError('Unsupported DirectInput import descriptor/symbols; no write.')
        row = rows[0]
        offset = image.get_offset_from_rva(row.struct.Name)
        with Path(path).open('rb') as stream:
            stream.seek(offset)
            current = stream.read(12)
        expected = row.dll + b'\0' * (12 - len(row.dll))
        if current != expected:
            raise RuntimeError('DirectInput DLL-name span or padding changed; no write.')
        return offset, current
    finally:
        image.close()
