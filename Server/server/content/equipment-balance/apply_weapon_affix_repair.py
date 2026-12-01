"""Apply the explicit 2026-11-02 weapon review, without replaying old designs.

MAIN owns the current EQU/APD output. The review manifest selects only its
reviewed roots and records exact APD preimages. Pack WORK/weapon-paths.txt
separately. This command never starts any client or server.
"""
import argparse
import json
from pathlib import Path
import zipfile

from epic_scope import numeric_shape

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
REQUEST = 'weapon-affix-review-20261102'


def lf(text):
    return text.replace('\r\n', '\n').replace('\r', '\n')


def encode(text, raw):
    newline = '\r\n' if b'\r\n' in raw else '\n'
    return (b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b'') + lf(text).replace('\n', newline).encode('utf-8')


def apply(work):
    manifest = json.loads((HERE / 'weapon-affix-repair-20261102.json').read_text('utf-8-sig'))
    if manifest['request_id'] != REQUEST:
        raise ValueError('This entry applies only the explicit weapon review')
    main = json.loads((HERE / manifest['main']).read_text('utf-8-sig'))
    roots = {entry['root_id']: entry for entry in main['roots']}
    appendages = {entry['id']: entry for entry in main['appendages']}
    plans = {}

    def plan(relative, before, after):
        path = ROOT / 'script' / relative
        raw = path.read_bytes()
        actual = lf(raw.decode('utf-8-sig'))
        if actual == lf(after):
            return
        if actual != lf(before):
            raise ValueError('Current source differs from the reviewed preimage: ' + relative)
        if relative in plans:
            if plans[relative][1] != lf(after):
                raise ValueError('Conflicting reviewed outputs: ' + relative)
            return
        plans[relative] = (raw, lf(after))

    for reference in manifest['roots']:
        entry = roots[reference['id']]
        mode = reference.get('scope_mode', 'refurbishment')
        if entry['scope_review']['mode'] != mode or entry['root_path'] != reference['path']:
            raise ValueError('Weapon review scope mismatch: ' + str(reference['id']))
        if mode == 'refurbishment' and (reference['original_level'] >= 80 or
                not entry['scope_review']['original_performance_poor']):
            raise ValueError('Original weapon is outside the reviewed refurbishment scope')
        changes = entry['changes']
        if len(changes) != 1 or changes[0]['op'] != 'replace':
            raise ValueError('Reviewed MAIN entry must retain one exact source replacement')
        change = changes[0]
        if mode == 'numeric' and numeric_shape(change['before']) != numeric_shape(change['after']):
            raise ValueError('Numeric-only weapon entry changes its mechanism: ' + str(reference['id']))
        plan(entry['root_path'], change['before'], change['after'])
    for reference in manifest['appendages']:
        entry = appendages[reference['id']]
        if entry['path'] != reference['path']:
            raise ValueError('Appendage identity mismatch: ' + str(reference['id']))
        plan(entry['path'], reference['before'], entry['text'])

    work.mkdir(parents=True, exist_ok=True)
    if plans:
        with zipfile.ZipFile(work / 'weapon-repair-before.zip', 'a', zipfile.ZIP_DEFLATED) as archive:
            saved = set(archive.namelist())
            for relative, (raw, after) in plans.items():
                if relative not in saved:
                    archive.writestr(relative, raw)
        for relative, (raw, after) in plans.items():
            if (ROOT / 'script' / relative).read_bytes() != raw:
                raise ValueError('Concurrent source change: ' + relative)
        for relative, (raw, after) in plans.items():
            (ROOT / 'script' / relative).write_bytes(encode(after, raw))
    path_file = work / 'weapon-paths.txt'
    previous = set(path_file.read_text('utf-8').splitlines()) if path_file.exists() else set()
    previous.update(plans)
    path_file.write_text(''.join(relative + '\n' for relative in sorted(previous)), encoding='utf-8')
    result = dict(changed=len(plans), reviewed_roots=len(manifest['roots']),
                  reviewed_appendages=len(manifest['appendages']), paths=str(path_file))
    (work / 'weapon-repair-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    apply(parser.parse_args().work)
