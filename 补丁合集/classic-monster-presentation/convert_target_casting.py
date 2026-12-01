"""Normalize the third native casting route and screen-only classic casts."""
import argparse
import collections
import gzip
import json
from pathlib import Path
import re

BLOCK = re.compile(r'\[(TARGET CASTING|CASTING)\](.*?)\[/\1\]', re.I | re.S)
EX = re.compile(r'\[EX GAUGE MODE\].*?\[/EX GAUGE MODE\]\r?\n?', re.I | re.S)
CIRCLE = re.compile(r'\[CIRCLE GAUGE MODE\].*?\[/CIRCLE GAUGE MODE\]\r?\n?', re.I | re.S)
FIELD = re.compile(r'(?m)^\[([^\]\r\n]+)\]')
PLAYER_ROOTS = ('/character/', '/equipment/', '/equipmentpassiveobject/', '/skill/', '/characterremake/')
TARGET_DROP = {'SCREEN GAUGE COORD POS', 'SCREEN GAUGE COORD TYPE', 'IMG COLOR', 'NAME COLOR',
               'USE NUMBERSET IMAGE DRAW BACKGROUND', 'SET MONSTER FIGHTERS OCCUPY UI'}
CLASSIC_DROP = {'IMG', 'NAME', 'POS', 'DISPLAY SCREEN POS', 'DISPLAY ONLY SCREEN',
                'DISPLAY SCREEN', 'DISPLAY TARGET'}


def fields(body):
    starts = list(FIELD.finditer(body))
    for i, m in enumerate(starts):
        yield m[1].upper(), body[m.start():starts[i+1].start() if i+1<len(starts) else len(body)]


def transform(match, counts):
    route, body = match[1].upper(), match[2]
    old = body
    if route == 'TARGET CASTING':
        ex_count, circle_count = len(EX.findall(body)), len(CIRCLE.findall(body))
        body = EX.sub('', body)
        body = CIRCLE.sub('', body)
        present = re.search(r'(?im)^\[SCREEN GAUGE\]\s*([^\r\n]+)', body)
        screen = present is not None and present[1].strip() != '0'
        drop = TARGET_DROP
    else:
        ex_count = circle_count = 0
        screen = False
        present = None
        drop = CLASSIC_DROP
    starts = list(FIELD.finditer(body))
    kept = [body[:starts[0].start()]] if starts else [body]
    newline = '\r\n' if '\r\n' in body else '\n'
    for key, part in fields(body):
        if key in drop:
            continue
        if route == 'TARGET CASTING' and key == 'SCREEN GAUGE' and screen:
            part = '[SCREEN GAUGE]' + newline + '\t0' + newline
        elif route == 'TARGET CASTING' and key == 'GAUGE COORD TYPE' and (screen or ex_count or circle_count):
            part = '[GAUGE COORD TYPE]' + newline + '\t0' + newline
        kept.append(part)
    body = ''.join(kept)
    if route == 'TARGET CASTING' and present is None and (ex_count or circle_count):
        body += '[SCREEN GAUGE]' + newline + '\t0' + newline
    if old == body:
        return match[0]
    # Real behavior/control fields retain their exact source payloads.
    protected = {'TIME', 'CUSTOM VALUE', '/CUSTOM VALUE', 'NEXT BEHAVIOR', 'NEXT BEHAVIOR NAME',
                 'NEXT BEHAVIOR WHEN STAND', 'MY CASTING GAUGE', 'DESTROY WHEN ACTION CHANGE',
                 'MAINTAIN MOVE MAP', 'MAINTAIN AT FINISH', 'FRAME STOP', 'NO APPLY BULLET TIME'}
    before_control = [(k,v) for k,v in fields(EX.sub('', CIRCLE.sub('', old))) if k in protected]
    after_control = [(k,v) for k,v in fields(body) if k in protected]
    assert before_control == after_control, route
    counts[route.lower().replace(' ', '_') + '_blocks'] += 1
    counts['target_ex_blocks'] += ex_count
    counts['circle_gauge_blocks'] += circle_count
    counts['screen_gauge_blocks'] += int(screen)
    return '['+route+']'+body+'[/'+route+']'


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--root', type=Path, required=True)
    p.add_argument('--paths', type=Path, required=True)
    p.add_argument('--task', type=Path, required=True)
    p.add_argument('--apply', action='store_true')
    a = p.parse_args()
    counts = collections.Counter()
    paths = []
    before_path = a.task/('target_casting_before.jsonl.gz' if a.apply else 'target_casting_plan_before.jsonl.gz')
    with gzip.open(before_path, 'xt', encoding='utf-8') as before_out:
        for name in a.paths.read_text('utf-8').splitlines():
            path = a.root/name.replace('\\', '/')
            relative = path.relative_to(a.root).as_posix()
            if any(x in relative.lower() for x in PLAYER_ROOTS):
                counts['explicit_player_files_retained'] += 1
                continue
            before = path.read_bytes().decode('utf-8')
            after = BLOCK.sub(lambda m: transform(m, counts), before)
            if before == after:
                continue
            assert before.count('[BEHAVIOR]') == after.count('[BEHAVIOR]')
            assert before.count('[TRIGGER]') == after.count('[TRIGGER]')
            assert BLOCK.sub('', before) == BLOCK.sub('', after)
            assert BLOCK.sub(lambda m: transform(m, collections.Counter()), after) == after
            relative = relative.removeprefix('script/')
            before_out.write(json.dumps({'path': relative, 'before': before}, ensure_ascii=False)+'\n')
            paths.append(relative)
            if a.apply:
                path.write_bytes(after.encode('utf-8'))
    (a.task/'target_casting_paths.txt').write_text('\n'.join(paths)+'\n', 'utf-8')
    result = {'applied': a.apply, 'files': len(paths), 'counts': dict(counts)}
    (a.task/'target_casting_result.json').write_text(json.dumps(result, indent=2)+'\n', 'utf-8')
    print(json.dumps(result))


if __name__ == '__main__':
    main()
