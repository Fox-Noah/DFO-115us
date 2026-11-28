"""Apply explicitly authored PvE first-rank damage budgets, without replaying growth.

Base integers and explicitly registered combo shares are authored together.
Native hit counts, references, SP, cooldown, MP and PvP keep their owners.
"""
from pathlib import Path
import argparse
import json
import re
import sys
import zipfile
import damage_distribution

ROOT = Path(__file__).resolve().parents[4]
CONFIG = Path(__file__).with_name('damage-budget.json')
sys.path.insert(0, str(ROOT / '补丁合集/mp-stamina/tools'))
import skill_mp as source


def damage_blocks(text):
    fields = source.parse_fields(text)
    result = []
    for match in re.finditer(r'(?m)^\[damage info\]\r?$', text):
        end = text.find('[/damage info]', match.end())
        if end < 0:
            raise ValueError('Unclosed damage info')
        end += len('[/damage info]')
        values = [f for f in fields if f.name == 'damage' and
                  match.end() <= f.start < end and
                  not any(k == 'reference skill' for k, _ in f.context_path)]
        if len(values) == 1 and len(values[0].tokens) == 1:
            field = values[0]
            token = field.tokens[0]
            result.append(dict(mode=field.mode, start=match.start(), end=end,
                               value=int(token.group()), token_start=token.start(),
                               token_end=token.end()))
    return result


def replace_pve(text, before, after):
    blocks = damage_blocks(text)
    existing = next((b for b in blocks if b['mode'] == 'dungeon'), None)
    current = existing or next((b for b in blocks if b['mode'] == 'global'), None)
    if current is None:
        raise ValueError('No scalar PvE damage source')
    if existing and current['value'] == after:
        return text
    accepted = before if isinstance(before, list) else [before]
    if current['value'] not in accepted:
        raise ValueError(f"Damage source changed: {current['value']} != {before}")
    if current['mode'] == 'dungeon':
        return text[:current['token_start']] + str(after) + text[current['token_end']:]
    # A global damage-info block is also a PvP fallback. Keep it intact and
    # override only the dungeon mode, using the same complete native group.
    body = text[current['start']:current['end']]
    a = current['token_start'] - current['start']
    b = current['token_end'] - current['start']
    body = body[:a] + str(after) + body[b:]
    fields = source.parse_fields(text)
    closing = next((f for f in fields if f.name == '/dungeon' and
                    not any(k == 'reference skill' for k, _ in f.context_path)), None)
    if closing:
        insertion = text.rfind('[/dungeon]', 0, closing.start)
        opened = any(f.name == 'dungeon' and f.start < insertion and
                     not any(k == 'reference skill' for k, _ in f.context_path) for f in fields)
        prefix = '' if opened else '[dungeon]\n'
        return text[:insertion] + prefix + body + '\n' + text[insertion:]
    pvp = next((f for f in fields if f.name == 'pvp' and
                not any(k == 'reference skill' for k, _ in f.context_path)), None)
    insertion = text.rfind('[pvp]', 0, pvp.start) if pvp else None
    if insertion is None:
        insertion = current['end']
        if text[insertion:insertion + 2] == '\r\n':
            insertion += 2
        elif text[insertion:insertion + 1] == '\n':
            insertion += 1
    separator = '' if text[:insertion].endswith('\n') else '\n'
    return text[:insertion] + separator + '[dungeon]\n' + body + '\n[/dungeon]\n' + text[insertion:]


def apply(work, paths=None):
    config = json.loads(CONFIG.read_text('utf-8'))
    distribution = {row['path']: row for row in damage_distribution.load()['skills']}
    edits = []
    for row in config['skills']:
        if paths is not None and row['path'] not in paths:
            continue
        if row['before'] == row['after'] and not row.get('pve_scale_basis') and row['path'] not in distribution and not row.get('g_series_config'):
            continue
        path = ROOT / 'script' / row['path']
        old = path.read_bytes()
        bom = old.startswith(b'\xef\xbb\xbf')
        text = old.decode('utf-8-sig')
        new = replace_pve(text, [row['before']] + row.get('previous_targets', []), row['after'])
        if row['path'] in distribution:
            new = damage_distribution.rewrite(new, distribution[row['path']], damage_blocks, source.parse_fields)
        if row.get('g_series_config'):
            import g_series
            cfg = g_series.load()
            child = next((v for v in g_series.members(cfg) if v['path'] == row['path']), None)
            new = g_series.author(new, cfg, child)
        if new != text:
            data = new.encode('utf-8-sig' if bom else 'utf-8')
            edits.append((path, old, data))
    work.mkdir(parents=True, exist_ok=True)
    if edits:
        snapshot = work / 'skill-damage-before.zip'
        if snapshot.exists():
            raise ValueError('Use a new work directory for a new author batch')
        with zipfile.ZipFile(snapshot, 'w', zipfile.ZIP_DEFLATED) as saved:
            for path, old, _ in edits:
                saved.writestr(path.relative_to(ROOT).as_posix(), old)
        for path, old, data in edits:
            if path.read_bytes() != old:
                raise ValueError('Concurrent change: ' + str(path))
            path.write_bytes(data)
    paths = [path.relative_to(ROOT / 'script').as_posix() for path, _, _ in edits]
    (work / 'paths.txt').write_text('\n'.join(paths) + ('\n' if paths else ''), 'utf-8')
    print(json.dumps(dict(revision=config['revision'], modified=len(edits),
                          paths=str(work / 'paths.txt')), ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--paths', type=Path, help='Restrict this author batch to explicit script-relative paths')
    args = parser.parse_args()
    selected = set(args.paths.read_text('utf-8-sig').splitlines()) if args.paths else None
    apply(args.work, selected)
