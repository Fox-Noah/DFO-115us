"""Author native command-only MP and cooldown advantages without base changes."""
import argparse
import json
from pathlib import Path
import re
import sys
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / 'script'
sys.path.insert(0, str(HERE.parent / 'custom-options'))
sys.path.insert(0, str(ROOT / '补丁合集/mp-stamina/tools'))
from skill_catalog import registry, is_active_skill  # noqa: E402
import skill_mp as source  # noqa: E402


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    args.work.mkdir(parents=True, exist_ok=True)
    cfg = json.loads((HERE / 'command-advantage.json').read_text('utf8'))
    values = [cfg['cooldown_reduction_percent'] * cfg['native_units_per_percent'],
              cfg['mp_reduction_percent'] * cfg['native_units_per_percent']]
    catalog = {}
    for job, character in registry(SCRIPT / 'list/character.lst', 'chr'):
        stem = Path(character).stem
        index = SCRIPT / 'skill' / (stem + 'skill.lst')
        if not index.exists():
            index = SCRIPT / 'skill' / (stem + '.lst')
        for ident, rel in registry(index, 'skl'):
            catalog.setdefault('skill/' + rel, []).append([job, ident])
    changes, authored, rows = {}, [], []
    relocated = []
    for rel, identities in sorted(catalog.items()):
        path = SCRIPT / rel
        before = path.read_bytes()
        encoding = 'utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf8'
        text = before.decode(encoding)
        if not is_active_skill(text.replace('\r\n', '\n')):
            continue
        anchors = list(re.finditer(r'(?m)^\[(?:consume MP|cool time)\][ \t]*\r?\n[ \t]*([^\r\n]*)', text))
        if not any(any(float(v) > 0 for v in re.findall(r'-?\d+(?:\.\d+)?', anchor[1])) for anchor in anchors):
            continue
        ending = '\r\n' if '\r\n' in text else '\n'
        tag = re.compile(r'(?m)^\[skill command advantage\][ \t]*\r?\n[ \t]*(-?\d+)[ \t]+(-?\d+)[ \t]*\r?\n?')
        matches = list(tag.finditer(text))
        if len(matches) > 1:
            raise ValueError('Duplicate native command advantage in ' + rel)
        block = '[skill command advantage]' + ending + '\t' + '\t'.join(map(str, values)) + ending
        if matches:
            match = matches[0]
            field = next(f for f in source.parse_fields(text) if f.name == cfg['native_field'])
            old = [int(match[1]), int(match[2])]
            if not field.context_path:
                after_text = text[:match.start()] + block + text[match.end():]
            else:
                # A reference-skill block has its own restricted grammar.
                # Command advantage belongs to the skill root; an inner MP/CD
                # field must never be used as the metadata insertion anchor.
                bare = text[:match.start()] + text[match.end():]
                icon = next(f for f in source.parse_fields(bare)
                            if f.name == 'icon' and not f.context_path)
                anchor = bare.rfind('[', 0, icon.start)
                after_text = bare[:anchor] + block + bare[anchor:]
                relocated.append(dict(path=rel, before_context=field.context_path))
        else:
            icon = next(f for f in source.parse_fields(text)
                        if f.name == 'icon' and not f.context_path)
            anchor = text.rfind('[', 0, icon.start)
            after_text = text[:anchor] + block + text[anchor:]
            old = None
        # This author owns only this one metadata field, never MP/CD tables,
        # inputs, mode blocks, names, skill mechanics or rank data.
        if tag.sub('', after_text, count=1) != tag.sub('', text, count=1):
            raise ValueError('Outside command field changed in ' + rel)
        after = after_text.encode(encoding)
        authored.append(rel)
        rows.append(dict(path=rel, identities=identities, before=old, after=values))
        if after != before:
            changes[rel] = (before, after)
    if args.apply:
        with zipfile.ZipFile(args.work / 'before-sources.zip', 'a', zipfile.ZIP_DEFLATED) as archive:
            saved = set(archive.namelist())
            for rel, (before, _) in changes.items():
                if rel not in saved:
                    archive.writestr(rel, before)
        if any((SCRIPT / rel).read_bytes() != before for rel, (before, _) in changes.items()):
            raise RuntimeError('Skill source changed during authoring; no write')
        for rel, (_, after) in changes.items():
            (SCRIPT / rel).write_bytes(after)
            if (SCRIPT / rel).read_bytes() != after:
                raise OSError('Command advantage write differs ' + rel)
    report = dict(applied=args.apply, eligible_scripts=len(authored),
                  modified_scripts=len(changes), native_values=values,
                  relocated_nested_fields=relocated, rows=rows)
    (args.work / 'command-advantage.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    # Preserve cumulative actual edits for this work directory, including an
    # interrupted earlier batch, without repacking unchanged eligible skills.
    paths = set(changes)
    baseline = args.work / 'before-sources.zip'
    if baseline.exists():
        with zipfile.ZipFile(baseline) as archive:
            paths.update(archive.namelist())
    (args.work / 'paths.txt').write_text('\n'.join(sorted(paths)) + '\n', encoding='utf8')
    print(json.dumps({key: value for key, value in report.items() if key != 'rows'}, ensure_ascii=False))


if __name__ == '__main__':
    main()
