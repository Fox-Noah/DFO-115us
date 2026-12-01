"""Keep AIC skill ranks in the compact talent skill domain.

The frozen plan records individual old/new numeric fields. Applying it again
does not map an already compact rank a second time, and unrelated AIC fields
remain byte-for-byte unchanged. Runtime creation and stats are separate work.
"""
from pathlib import Path
import argparse
import importlib.util
import json
import re
import zipfile

ROOT = Path(__file__).resolve().parents[4]
HERE = Path(__file__).resolve().parent
TAGS = re.compile(r'(?m)^\[([^\]\r\n]+)\][ \t]*\r?$')
NUMBER = re.compile(r'(?<![\w.])-?\d+(?:\.\d+)?')
WIDTHS = {'skill': 2, 'quick skill': 2, 'custom skill level': 4}


def canonical(path):
    return '/'.join(part for part in path.replace('\\', '/').lower().split('/') if part)


def registry(script):
    # A registered filename contains a space, so consume complete source
    # lines instead of a non-whitespace filename regular expression.
    lines = [s.strip().strip('`') for s in (script / 'list/aicharacter.lst').read_text('utf-8-sig').splitlines()
             if s.strip() and s.strip() != '#PVF_File']
    return [(int(lines[i]), canonical(lines[i + 1])) for i in range(0, len(lines) - 1, 2)]


def blocks(text):
    tags = list(TAGS.finditer(text))
    counts = {}
    for i, match in enumerate(tags):
        tag = match[1].lower()
        ordinal = counts.get(tag, 0)
        counts[tag] = ordinal + 1
        start, end = match.end(), tags[i + 1].start() if i + 1 < len(tags) else len(text)
        # Official // comments do not create script numeric cells.
        comments = [(m.start() + start, m.end() + start)
                    for m in re.finditer(r'//[^\r\n]*', text[start:end])]
        tokens = [m for m in NUMBER.finditer(text, start, end)
                  if not any(a <= m.start() < b for a, b in comments)]
        yield tag, ordinal, start, end, tokens


def profile(text):
    body = next(text[a:b] for tag, _, a, b, _ in blocks(text) if tag == 'minimum info')
    lines = [line.strip() for line in body.splitlines() if line.strip()]
    values = [int(m[0]) for m in NUMBER.finditer('\n'.join(lines[1:]))]
    return values[0]


def pve_capacity(text):
    """Select an explicit dungeon table, or shared fallback; ignore PvP."""
    mode = 'shared'
    tables = []
    for tag, ordinal, _, _, tokens in blocks(text):
        if tag in ('dungeon', 'pvp'):
            mode = tag
        elif tag in ('/dungeon', '/pvp'):
            mode = 'shared'
        elif tag == 'level info' and mode != 'pvp' and tokens:
            width = int(tokens[0][0])
            if width > 0:
                if (len(tokens) - 1) % width:
                    raise ValueError('Malformed native level-info table')
                tables.append((mode, (len(tokens) - 1) // width))
    dungeon = [size for mode, size in tables if mode == 'dungeon']
    shared = [size for mode, size in tables if mode == 'shared']
    selected = dungeon or shared
    if len(selected) > 1:
        raise ValueError('Ambiguous duplicate native PvE level-info tables')
    return selected[0] if selected else None


def slots(text):
    result = {}
    for tag, ordinal, _, _, tokens in blocks(text):
        width = WIDTHS.get(tag)
        if not width:
            continue
        if len(tokens) % width:
            raise ValueError(f'{tag}: {len(tokens)} cells do not fit {width}')
        for i in range(0, len(tokens), width):
            skill, level = int(tokens[i][0]), tokens[i + 1]
            result[(tag, ordinal, i // width)] = (skill, level)
    return result


def prepare(script):
    design_path = HERE.parent / 'talent-skills/design.json'
    design = json.loads(design_path.read_text('utf-8'))
    spec = importlib.util.spec_from_file_location('talent_content', HERE.parent / 'talent-skills/content.py')
    content = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(content)
    managed = {(r['job'], r['id']): r for r in design['skills']}
    capacities = {}
    for key, row in managed.items():
        capacities[key] = pve_capacity((script / row['path']).read_text('utf-8-sig'))
    files = []
    by_path = {}
    for aic, path in registry(script):
        text = (script / path).read_bytes().decode('utf-8')
        job = profile(text)
        edits = []
        for (tag, ordinal, row_index), (sid, token) in slots(text).items():
            level = int(token[0])
            skill = managed.get((job, sid))
            if not skill or level <= 0 or not skill['samples']:
                continue
            count = len(skill['samples'])
            if capacities[(job, sid)] is not None:
                count = min(count, capacities[(job, sid)])
            if count <= 0:
                continue
            mapped = min(range(1, count + 1), key=lambda rank: (abs(skill['samples'][rank - 1] - level), rank))
            if mapped != level:
                edits.append([tag, ordinal, row_index, sid, level, mapped])
        if edits:
            if path in by_path:
                prior = by_path[path]
                if prior['job'] != job or prior['edits'] != edits:
                    raise ValueError(f'{path}: registered aliases disagree')
                prior['ids'].append(aic)
            else:
                row = {'ids': [aic], 'path': path, 'job': job, 'edits': edits}
                files.append(row)
                by_path[path] = row
    return {'schema': 1, 'policy': 'nearest original rank in talent samples; bounded by actual PvE level table; lower rank wins ties',
            'registered_aics': len(registry(script)), 'files': files}


def project(text, file_plan, restoring=False):
    found = slots(text)
    edits = []
    for tag, ordinal, index, sid, before, after in file_plan['edits']:
        skill, token = found[(tag, ordinal, index)]
        if skill != sid:
            raise ValueError(f'{file_plan["path"]}: skill identity changed')
        source, target = (after, before) if restoring else (before, after)
        current = int(token[0])
        if current == target:
            continue
        if current != source:
            raise ValueError(f'{file_plan["path"]}: skill {sid} has another current rank {current}')
        edits.append((token.start(), token.end(), str(target)))
    for a, b, value in sorted(edits, reverse=True):
        text = text[:a] + value + text[b:]
    return text


def masked(text, file_plan):
    found = slots(text)
    spans = [found[(tag, ordinal, index)][1].span() for tag, ordinal, index, *_ in file_plan['edits']]
    for a, b in sorted(spans, reverse=True):
        text = text[:a] + '<AIC_SKILL_RANK>' + text[b:]
    return text


def apply(script, plan, restoring=False, before_zip=None):
    changes = []
    for row in plan['files']:
        path = script / row['path']
        before = path.read_bytes()
        original = before.decode('utf-8')
        if profile(original) != row['job']:
            raise ValueError(f'{row["path"]}: profession changed')
        result = project(original, row, restoring)
        if masked(original, row) != masked(result, row):
            raise ValueError(f'{row["path"]}: unrelated bytes changed')
        if before != result.encode('utf-8'):
            changes.append((row['path'], before, result.encode('utf-8')))
    if changes and before_zip and not before_zip.exists():
        with zipfile.ZipFile(before_zip, 'w', zipfile.ZIP_DEFLATED) as archive:
            for path, before, _ in changes:
                archive.writestr(path, before)
    for path, _, after in changes:
        (script / path).write_bytes(after)
    # Read actual source again, rather than treating the projected strings as
    # deployment evidence. The opposite projection must recover every field.
    for row in plan['files']:
        current = (script / row['path']).read_bytes().decode('utf-8')
        if project(current, row, restoring) != current:
            raise ValueError(f'{row["path"]}: source readback differs')
    return {'files_modified': len(changes), 'files_managed': len(plan['files']),
            'rank_fields_managed': sum(len(r['edits']) for r in plan['files']),
            'unrelated_byte_differences': 0, 'source_readback': True,
            'paths': [r['path'] for r in plan['files']]}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('action', choices=('prepare', 'apply', 'restore'))
    parser.add_argument('--script', type=Path, default=ROOT / 'script')
    parser.add_argument('--plan', type=Path, default=HERE / 'skill_changes.json')
    parser.add_argument('--receipt', type=Path)
    parser.add_argument('--paths', type=Path)
    parser.add_argument('--before-zip', type=Path)
    args = parser.parse_args()
    if args.action == 'prepare':
        if args.plan.exists():
            raise ValueError('Preserve the frozen rank migration plan; do not prepare from compacted AIC ranks')
        plan = prepare(args.script)
        args.plan.write_text(json.dumps(plan, ensure_ascii=False, separators=(',', ':')) + '\n', encoding='utf-8')
        print(json.dumps({'files': len(plan['files']), 'rank_fields': sum(len(r['edits']) for r in plan['files'])}))
        return
    result = apply(args.script, json.loads(args.plan.read_text('utf-8')), args.action == 'restore', args.before_zip)
    if args.receipt:
        receipt = {k: v for k, v in result.items() if k != 'paths'}
        if args.paths:
            receipt['paths_file'] = str(args.paths)
        args.receipt.write_text(json.dumps(receipt, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    if args.paths:
        args.paths.write_text('\n'.join(result['paths']) + '\n', encoding='utf-8')
    print(json.dumps({k: v for k, v in result.items() if k != 'paths'}, ensure_ascii=False))


if __name__ == '__main__':
    main()
