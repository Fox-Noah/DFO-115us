"""Translate the native title vending window's exact DSTR keys."""
import argparse
import importlib.util
import re
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
TEXT = {
    '21380': ('黑钻售货机', '称号售货机'),
    '60479': ('dnf_60479', '黑钻硬币不足。'),
    '60490': ('dnf_60490', '称号售货机'),
    '101032087': ('抽取10次', '抽取11次'),
    '101032089': ('Product Info', '称号一览'),
    '101032090': ('可从售货机获得的道具列表', '可从称号售货机获得的称号'),
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=('apply', 'check', 'revert'))
    parser.add_argument('--client', type=Path, default=ROOT)
    args = parser.parse_args()

    codec_path = HERE.parent / 'skill-variation-access/dstr_codec.py'
    spec = importlib.util.spec_from_file_location('dstr_codec', codec_path)
    codec = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(codec)
    target = args.client / 'dstr.dat'
    original = target.read_bytes()
    text, size = codec.unwrap(original)
    updated = text
    for key, (before, after) in TEXT.items():
        pattern = re.compile(rf'(?m)^({key}>)([^\r\n]*)')
        match, = pattern.finditer(updated)
        if match[2] not in (before, after):
            raise ValueError(f'unexpected DSTR value for {key}')
        if args.action == 'check':
            print(match[0])
        else:
            value = before if args.action == 'revert' else after
            updated = updated[:match.start(2)] + value + updated[match.end(2):]
    if updated == text:
        return
    replacement = codec.wrap(updated, size)
    if codec.unwrap(replacement)[0] != updated or target.read_bytes() != original:
        raise ValueError('DSTR readback or before guard failed')
    staging = target.with_name('dstr.title-vending.tmp')
    with staging.open('xb') as stream:
        stream.write(replacement)
    try:
        if target.read_bytes() != original:
            raise ValueError('DSTR changed before deployment')
        staging.replace(target)
    finally:
        staging.unlink(missing_ok=True)
    print(f'Updated {len(TEXT)} exact DSTR keys')


if __name__ == '__main__':
    main()
