"""Keep the paid-revive quote equal to the user-specified 100-CERA charge."""
import argparse
import importlib.util
import re
from pathlib import Path

HERE = Path(__file__).resolve().parent
codec_path = HERE.parent / 'skill-variation-access/dstr_codec.py'
spec = importlib.util.spec_from_file_location('revive_dstr_codec', codec_path)
codec = importlib.util.module_from_spec(spec)
spec.loader.exec_module(codec)

ROWS = {
    '39335': (
        r'购买复活币。 (15点券)\n该道具购买后立即生效。\n确定要购买吗？ ',
        r'购买复活币。 (100点券)\n该道具购买后立即生效。\n确定要购买吗？ ',
    ),
}
SOURCE_ROWS = {
    'use_coin_window_text_01': ('复活币价格\u00a0:\u00a015点券', '复活币价格\u00a0:\u00a0100点券'),
}


def rewrite(text, rows, action):
    for ident, (before, after) in rows.items():
        pattern = re.compile(rf'(?m)^({re.escape(ident)}>)([^\r\n]*)')
        found = list(pattern.finditer(text))
        if len(found) != 1 or found[0][2] not in (before, after):
            raise RuntimeError(f'Unexpected text at {ident}; no write')
        if action == 'check':
            print(f'{ident}>{found[0][2]}')
        else:
            value = before if action == 'revert' else after
            text = pattern.sub(lambda match: match[1] + value, text)
    return text


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['apply', 'revert', 'check'])
    parser.add_argument('--client', type=Path, default=HERE.parents[1])
    args = parser.parse_args()
    dstr = args.client / 'dstr.dat'
    raw = dstr.read_bytes()
    text, size = codec.unwrap(raw)
    updated = rewrite(text, ROWS, args.action)
    source = args.client / 'script/string/ui.uv.str'
    source_raw = source.read_bytes()
    source_text = source_raw.decode('utf-16le')
    source_updated = rewrite(source_text, SOURCE_ROWS, args.action)
    if args.action == 'check':
        return
    # Check both inputs before writing either; preserve every unrelated entry.
    if dstr.read_bytes() != raw or source.read_bytes() != source_raw:
        raise RuntimeError('Text changed during edit; no write')
    if updated != text:
        result = codec.wrap(updated, size)
        with dstr.open('r+b') as stream:
            if stream.read() != raw:
                raise RuntimeError('dstr changed before write')
            stream.seek(0)
            stream.write(result)
        if codec.unwrap(dstr.read_bytes())[0] != updated:
            raise RuntimeError('dstr write readback differs')
        print('Updated dstr 39335; preserved file size and unrelated decoded text.')
    if source_updated != source_text:
        if source.read_bytes() != source_raw:
            raise RuntimeError('Script source changed before write')
        source.write_bytes(source_updated.encode('utf-16le'))
        if source.read_bytes().decode('utf-16le') != source_updated:
            raise RuntimeError('Script source write readback differs')
        print('Updated string/ui.uv.str; package this path explicitly.')


if __name__ == '__main__':
    import sys
    sys.stdout.reconfigure(encoding='utf-8')
    main()
