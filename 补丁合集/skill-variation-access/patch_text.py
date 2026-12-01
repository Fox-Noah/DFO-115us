"""Precisely update the skill-feature lock hints in the active dstr.dat."""
import argparse
import re
from pathlib import Path
from dstr_codec import unwrap, wrap

ROWS = {
    101037656: ('三次觉醒后可以使用技能进化功能。', '20级后可以使用技能进化功能。'),
    101037657: ('三次觉醒后可以使用技能突破。', '完成一次觉醒后可以使用技能突破。'),
    101037704: ('可以在三次自我觉醒后， 使用技能进化。', '20级后可以使用技能进化功能。'),
    101037705: ('可以在三次自我觉醒后， 使用技能突破。', '完成一次觉醒后可以使用技能突破。'),
    101038192: ('三次觉醒后可以使用技能进化/突破功能。\\n可以根据游戏习惯自行设置\\n或使用系统预设。', '20级开放技能进化。\\n一次觉醒后开放技能突破。\\n可自行设置或使用系统预设。'),
    101038193: ('三次觉醒后可以使用技能进化/突破功能。\\n可以根据游戏习惯自行设置\\n或使用系统预设。', '20级开放技能进化。\\n一次觉醒后开放技能突破。\\n可自行设置或使用系统预设。'),
}
SOURCE_ROWS = {
    'auto_skill_result_04': ('三次觉醒后可以学习', r'进化：20级\n突破：一次觉醒'),
    'Improve_auto_skill_vp_guide_02': tuple(
        text.replace(chr(92) * 2, chr(92)) for text in ROWS[101038192]),
}


def rewrite(text, rows, action):
    for ident, (before, after) in rows.items():
        pattern = re.compile(rf'(?m)^({ident}>)([^\r\n]*)')
        matches = list(pattern.finditer(text))
        if len(matches) != 1 or matches[0][2] not in (before, after):
            raise RuntimeError(f'Unexpected current text at {ident}; no write')
        if action == 'check':
            print(f'{ident}>{matches[0][2]}')
        else:
            value = before if action == 'revert' else after
            text = pattern.sub(lambda m: m[1] + value, text)
    return text


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['apply', 'revert', 'check'])
    parser.add_argument('--client', type=Path, default=Path(__file__).resolve().parents[2])
    args = parser.parse_args()
    path = args.client / 'dstr.dat'
    raw = path.read_bytes()
    text, size = unwrap(raw)
    updated = rewrite(text, ROWS, args.action)
    source_path = args.client / 'script/string/ui.uv.str'
    source_raw = source_path.read_bytes()
    source_text = source_raw.decode('utf-16le')
    source_updated = rewrite(source_text, SOURCE_ROWS, args.action)
    if args.action != 'check' and updated != text:
        result = wrap(updated, size)
        with path.open('r+b') as stream:
            if stream.read() != raw:
                raise RuntimeError('dstr changed during edit; no write')
            stream.seek(0)
            stream.write(result)
            stream.truncate()
        actual, _ = unwrap(path.read_bytes())
        if actual != updated:
            raise RuntimeError('Written text differs')
        print(f'Updated {len(ROWS)} guarded entries; all other decoded text preserved.')
    if args.action != 'check' and source_updated != source_text:
        if source_path.read_bytes() != source_raw:
            raise RuntimeError('Script source changed during edit; no source write')
        source_path.write_bytes(source_updated.encode('utf-16le'))
        if source_path.read_bytes().decode('utf-16le') != source_updated:
            raise RuntimeError('Written script text differs')
        print('Updated 2 guarded source entries; package string/ui.uv.str with explicit paths.')


if __name__ == '__main__':
    import sys
    sys.stdout.reconfigure(encoding='utf-8')
    main()
