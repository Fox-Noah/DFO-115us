"""Apply only the explicitly reviewed resource-cost columns in compact-growth.json."""
from pathlib import Path
import argparse
import json
import zipfile

import compact_growth as growth


def apply(work):
    work = Path(work)
    work.mkdir(parents=True, exist_ok=True)
    config = json.loads(growth.CONFIG.read_text('utf8'))
    changes, report = {}, []
    for skill in config['skills']:
        channels = [c for c in skill['channels'] if c.get('repair') == 'resource-cost-20261106']
        if not channels:
            continue
        path = growth.c.SCRIPT / skill['path']
        before = path.read_bytes()
        encoding = 'utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf8'
        text = before.decode(encoding)
        fields = growth.source.parse_fields(text)
        maximum = int(next(f for f in fields if f.name == 'maximum level' and not f.context_path).values[0])
        edits = []
        for channel in channels:
            field = next(f for f in fields if f.name == 'level info' and f.occurrence == channel['occurrence'])
            width, col = int(field.values[0]), channel['column']
            count = (len(field.tokens) - 1) // width
            if field.mode != channel['mode'] or width != channel['width'] or count < maximum:
                raise ValueError('Resource-cost table differs: ' + skill['path'])
            targets = [growth.token_like(field.tokens[1 + rank * width + col].group(),
                                        growth.amount(channel, rank) / channel['scale'])
                       for rank in range(maximum)]
            original = channel['before_values']
            current = [field.tokens[1 + rank * width + col].group() for rank in range(maximum)]
            if current not in (original, targets):
                raise ValueError('Resource-cost before-value guard failed: ' + skill['path'])
            if any(not 0 <= float(t) * channel['scale'] <= 100 for t in targets):
                raise ValueError('Resource-cost percentage out of bounds: ' + skill['path'])
            for rank, target in enumerate(targets):
                token = field.tokens[1 + rank * width + col]
                if token.group() != target:
                    edits.append((token.start(), token.end(), token.group(), target))
            report.append(dict(path=skill['path'], mode=field.mode, column=col,
                               before=current, after=targets, unit='percent'))
        after = growth.source.replace_tokens(text, edits).encode(encoding)
        if after != before:
            changes[skill['path']] = (before, after)
    archive = work / 'before-resource-costs.zip'
    if changes:
        with zipfile.ZipFile(archive, 'a' if archive.exists() else 'w', zipfile.ZIP_DEFLATED) as saved:
            names = set(saved.namelist())
            for rel, (before, _) in changes.items():
                if rel not in names:
                    saved.writestr(rel, before)
        for rel, (before, after) in changes.items():
            target = growth.c.SCRIPT / rel
            if target.read_bytes() != before:
                raise RuntimeError('Shared skill changed during authoring: ' + rel)
            target.write_bytes(after)
            if target.read_bytes() != after:
                raise OSError('Resource-cost write readback failed: ' + rel)
    # Keep the first invocation's packing list when an idempotence check follows.
    paths = work / 'paths.txt'
    prior = set(paths.read_text('utf8').splitlines()) if paths.exists() else set()
    paths.write_text('\n'.join(sorted(prior | set(changes))) + '\n', 'utf8')
    result = dict(modified_scripts=len(changes), reviewed_columns=len(report), rows=report)
    (work / 'resource-cost-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', 'utf8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    apply(parser.parse_args().work)
