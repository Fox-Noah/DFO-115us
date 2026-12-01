"""Apply the authored tooltip-label correction without changing option effects."""
from pathlib import Path
import argparse
import json
import re
import zipfile

HERE = Path(__file__).parent
ROOT = HERE.parents[3]


def apply(work):
    policy = json.loads((HERE / 'display-corrections.json').read_text(encoding='utf8'))
    path = HERE / 'design.json'
    before = path.read_bytes()
    design = json.loads(before.decode('utf-8-sig'))
    definitions = {str(d['id']): d for d in design['definitions']}
    families = set()
    for ident, entry in policy['definitions'].items():
        families.add(entry['family'])
        for change in entry['fields']:
            key = change['field']
            base = re.fullmatch(r'definitions\[id=(\d+)\]\.(description(?:_source)?)', key)
            level = re.fullmatch(r'growth\.families\.([^.]+)\.levels\[(\d+)\]\.(description(?:_source)?)', key)
            if base:
                owner, field = definitions[base[1]], base[2]
            elif level:
                owner = design['growth']['families'][level[1]]['levels'][int(level[2])]
                field = level[3]
            else:
                raise ValueError(f'unsupported authored field: {key}')
            if owner[field] not in (change['before'], change['after']):
                raise ValueError(f'authored text has changed: {key}')
            owner[field] = change['after']
    from growth import render
    cell = re.compile(r'(\[(?:basic|detail) explain\]\s*)`(?:\\.|[^`\\])*`')
    writes = []
    for ident, family, level, body, desc, rendered in render(design, families):
        relative = f'etc/newrandomoption/local/option_{ident}.etc'
        target = ROOT / 'script' / relative
        original = target.read_bytes()
        source = original.decode('utf-8-sig')
        replacement = {m[1].strip(): m[0] for m in cell.finditer(rendered)}
        def replace(match):
            return replacement[match[1].strip()]
        result, count = cell.subn(replace, source)
        if count != 2:
            raise ValueError(f'expected basic/detail cells: {relative}')
        encoded = (b'\xef\xbb\xbf' if original.startswith(b'\xef\xbb\xbf') else b'') + result.encode('utf8')
        if encoded != original:
            writes.append((relative, target, original, encoded))
    work = Path(work)
    work.mkdir(parents=True, exist_ok=True)
    # Source-only before image; no PVF/sk.dat copies.
    with zipfile.ZipFile(work / 'before-display.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
        archive.writestr('design.json', before)
        for relative, target, original, encoded in writes:
            archive.writestr(relative, original)
    if path.read_bytes() != before or any(p.read_bytes() != b for _, p, b, _ in writes):
        raise ValueError('source changed during preparation')
    for relative, target, original, encoded in writes:
        target.write_bytes(encoded)
    path.write_text(json.dumps(design, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    (work / 'paths.txt').write_text(''.join(r + '\n' for r, _, _, _ in writes), encoding='utf8')
    print(json.dumps({'families': len(families), 'modified': len(writes), 'work': str(work)}, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--work', required=True)
    apply(parser.parse_args().work)
