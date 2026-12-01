"""Maintain the native job-change tooltip and confirmation string keys."""
import argparse
import importlib.util
import json
import re
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]


def replace(text, key, before, after):
    match, = re.finditer(r'(?m)^' + re.escape(key) + r'>([^\r\n]*)', text)
    if match[1] not in (before, after):
        raise ValueError(f'changed job-change text: {key}')
    return text[:match.start(1)] + after + text[match.end(1):]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=('apply', 'check', 'revert'))
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    data = json.loads((HERE / 'text.json').read_text('utf-8'))
    spec = importlib.util.spec_from_file_location('dstr_codec', HERE.parent / 'skill-variation-access/dstr_codec.py')
    codec = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(codec)
    dstr = ROOT / 'dstr.dat'
    original = dstr.read_bytes()
    text, size = codec.unwrap(original)
    updated = text
    for key, before in data['dstr_before'].items():
        updated = replace(updated, key, before, before if args.action == 'revert' else data['text'])
    for key, before in data.get('confirmation_dstr_before', {}).items():
        updated = replace(updated, key, before, before if args.action == 'revert' else data['confirmation_text'])
    uv = ROOT / 'script/string/ui.uv.str'
    uv_before = uv.read_bytes()
    uv_after = replace(uv_before.decode('utf-16le'), data['uv_key'], data['uv_before'],
                       data['uv_before'] if args.action == 'revert' else data['text']).encode('utf-16le')
    if args.action == 'check':
        if text != updated or uv_before != uv_after:
            raise ValueError('job-change tooltip is not deployed')
        print(f"{len(data['dstr_before'])+len(data.get('confirmation_dstr_before',{}))} exact DSTR keys and 1 PVF source key match")
        return
    args.work.mkdir(parents=True, exist_ok=True)
    evidence = args.work / 'text-before.json'
    if not evidence.exists():
        evidence.write_text(json.dumps({'dstr': {k: re.search(r'(?m)^'+k+r'>([^\r\n]*)',text)[1]
                                                for k in {**data['dstr_before'], **data.get('confirmation_dstr_before',{})}},
                                       'uv': re.search(r'(?m)^'+data['uv_key']+r'>([^\r\n]*)',uv_before.decode('utf-16le'))[1]},
                                      ensure_ascii=False, indent=2), encoding='utf-8')
    if updated != text:
        replacement = codec.wrap(updated, size)
        if codec.unwrap(replacement)[0] != updated or dstr.read_bytes() != original:
            raise ValueError('DSTR readback or before guard failed')
        staging = dstr.with_name('dstr.character-utility.tmp')
        with staging.open('xb') as stream:
            stream.write(replacement)
        try:
            if dstr.read_bytes() != original:
                raise ValueError('DSTR changed before deployment')
            staging.replace(dstr)
        finally:
            staging.unlink(missing_ok=True)
    if uv_after != uv_before:
        if uv.read_bytes() != uv_before:
            raise ValueError('PVF source changed before write')
        uv.write_bytes(uv_after)
    (args.work / 'paths.txt').write_text('string/ui.uv.str\n' if uv_after != uv_before else '', encoding='utf-8')
    print('Updated job-change text; PVF source changed=' + str(uv_after != uv_before))


if __name__ == '__main__':
    main()
