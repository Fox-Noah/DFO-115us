"""Keep ACT/MOB casting logic while selecting the classic overhead gauge."""
import argparse
import json
from pathlib import Path
import re

EX_ACT = re.compile(r'\[CASTING EX\](.*?)\[/CASTING EX\]', re.I | re.S)
EX_MOB = re.compile(r'\[ex gauge mode\].*?\[/ex gauge mode\]\r?\n?', re.I | re.S)
FIELD = re.compile(r'(?m)^\[[^\]\r\n]+\]')
PRESENTATION = {'IMG', 'NAME', 'POS', 'DISPLAY SCREEN POS',
                'DISPLAY ONLY SCREEN', 'DISPLAY SCREEN', 'DISPLAY TARGET'}


def classic_act(match):
    body = match[1]
    starts = list(FIELD.finditer(body))
    kept = [body[:starts[0].start()]] if starts else [body]
    for i, start in enumerate(starts):
        end = starts[i + 1].start() if i + 1 < len(starts) else len(body)
        if start[0][1:-1].upper() not in PRESENTATION:
            kept.append(body[start.start():end])
    return '[CASTING]' + ''.join(kept) + '[/CASTING]'


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, required=True)
    parser.add_argument('--act-paths', type=Path, required=True)
    parser.add_argument('--mob-paths', type=Path, required=True)
    parser.add_argument('--receipt', type=Path, required=True)
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    if args.receipt.exists():
        raise FileExistsError('Keep the previous receipt; choose a new task receipt path')
    changes = []
    counts = {'act_files': 0, 'act_blocks': 0, 'mob_files': 0, 'mob_blocks': 0}
    for kind, pathlist, regex, transform in (
        ('act', args.act_paths, EX_ACT, classic_act),
        ('mob', args.mob_paths, EX_MOB, lambda _: '')):
        for relative in pathlist.read_text('utf-8-sig').splitlines():
            path = args.root / relative.replace('\\', '/')
            before = path.read_bytes().decode('utf-8')
            edits = []
            for match in regex.finditer(before):
                ordinal = len(re.findall(r'\[CASTING(?: EX)?\]', before[:match.start()], re.I))
                if kind == 'mob':
                    ordinal -= 1  # The ex metadata is inside its casting block.
                edits.append({'before': match[0], 'after': transform(match), 'casting_ordinal': ordinal})
            if not edits:
                continue
            after = regex.sub(transform, before)
            # All changes are confined to the two presentation blocks. In MOB,
            # casting time, action indices, interrupt flags and overhead settings
            # lie outside ex-gauge metadata and remain byte-identical.
            assert not regex.search(after)
            changes.append({'path': relative.replace('\\', '/').removeprefix('script/'),
                            'kind': kind, 'edits': edits})
            counts[kind + '_files'] += 1
            counts[kind + '_blocks'] += len(edits)
            if args.apply:
                path.write_bytes(after.encode('utf-8'))
    args.receipt.write_text(json.dumps({'applied': args.apply, 'counts': counts, 'changes': changes},
                                      ensure_ascii=False, indent=2) + '\n', 'utf-8')
    print(json.dumps({'applied': args.apply, **counts}))


if __name__ == '__main__':
    main()
