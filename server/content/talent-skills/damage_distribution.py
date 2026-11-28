"""Native PvE combo shares; the JSON contains each authored group recipe."""
from pathlib import Path
import json
import math
import re

CONFIG = Path(__file__).with_name('damage-distribution.json')
GROUP = re.compile(r'\[damage group\](.*?)\[/damage group\]', re.S)
PAIR = re.compile(r'(?m)^[ \t]*([^\s\[\]]+)[ \t]*\r?\n[ \t]*(-?\d+(?:\.\d+)?)[ \t]*\r?$')
FINISH = re.compile(r'finish|final|ending|last|(?:^|_)end(?:_|\d|$)', re.I)
STATUS = re.compile(r'_(?:burn|electric|poison|bleed|wound|ep)(?:_|\d|$)', re.I)


def load():
    return json.loads(CONFIG.read_text('utf-8'))


def groups(body, field_parser):
    records = []
    for index, match in enumerate(GROUP.finditer(body)):
        text = match[1]
        weights = {}
        for kind in ('base', 'sub'):
            block = re.search(r'\[' + kind + r' attack\](.*?)\[/' + kind + r' attack\]', text, re.S)
            cells = []
            if block:
                for pair in PAIR.finditer(block[1]):
                    offset = match.start(1) + block.start(1) + pair.start(2)
                    cells.append(dict(name=pair[1], value=float(pair[2]), token=pair[2],
                                      start=offset, end=offset + len(pair[2])))
            weights[kind] = cells
        hits = {}
        for field in field_parser(text):
            if field.name != 'multi hit':
                continue
            cells = text[field.start:field.end].split()
            numbers = [(i, int(v)) for i, v in enumerate(cells[1:], 1) if re.fullmatch(r'-?\d+', v)]
            if cells and numbers:
                first, count = numbers[0]
                mode = ' '.join(cells[1:first])
                if mode in ('code', 'default', 'custom', 'use object time') and count > 0:
                    hits[cells[0]] = dict(count=count, mode=mode)
        kind = re.search(r'\[type\]\s*([^\s\[]+)', text)
        records.append(dict(index=index, type=kind[1] if kind else '',
                            base=weights['base'], sub=weights['sub'], hits=hits))
    return records


def rewrite(text, recipe, damage_blocks, field_parser):
    block = next((b for b in damage_blocks(text) if b['mode'] == 'dungeon'), None)
    if block is None:
        raise ValueError('Distribution needs a top-level PvE damage block')
    body = text[block['start']:block['end']]
    current = groups(body, field_parser)
    edits = []
    for target in recipe['groups']:
        group = current[target['index']]
        if group['type'] != target['type']:
            raise ValueError('Combo group changed: ' + recipe['path'])
        for kind in ('base', 'sub'):
            for change in target.get(kind, []):
                cell = next(v for v in group[kind] if v['name'] == change['name'])
                value = cell['value']
                if math.isclose(value, change['after'], rel_tol=0, abs_tol=1e-9):
                    continue
                if not math.isclose(value, change['before'], rel_tol=0, abs_tol=1e-9):
                    raise ValueError('Combo share changed: ' + recipe['path'] + ':' + cell['name'])
                edits.append((block['start'] + cell['start'], block['start'] + cell['end'], change['token']))
    for begin, end, value in sorted(edits, reverse=True):
        text = text[:begin] + value + text[end:]
    return text
