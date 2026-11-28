"""Apply the authored HP cells and PVE control cooldown endpoints once."""
import argparse
import json
import re
import zipfile
from pathlib import Path

from boss_base import boss_cell

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT/'script'
NUM = re.compile(r'-?\d+(?:\.\d+)?')


def hp_source(source, row):
    cells = list(re.finditer(r'-?\d+', source[source.index('\n')+1:]))
    offset = source.index('\n')+1
    assert len(cells) == 5000
    edits = {r['index']:r for r in row['edits']}
    for index, edit in reversed(list(edits.items())):
        m = cells[index]
        assert int(m[0]) in (edit['before'], edit['after']), (row['path'], index)
        source = source[:offset+m.start()]+str(edit['after'])+source[offset+m.end():]
    return source


def cooldown_source(source, row):
    blocks = list(re.finditer(r'\[([^\]]+)\]([^\[]*)', source))
    edits = {r['ordinal']:r for r in row['edits']}
    ordinal = 0
    spans = []
    for m in blocks:
        if m[1] != 'cool time':
            continue
        if ordinal in edits:
            e = edits[ordinal]
            values = [float(v) for v in NUM.findall(m[2])]
            assert values in (e['before'], e['after']), (row['path'], ordinal, values)
            assert len(values) == len(e['after'])
            spans.append((m.start(2), m.end(2), '\n\t'+'\t'.join(format(v, 'g') for v in e['after'])+'\n'))
        ordinal += 1
    assert len(spans) == len(edits)
    for begin, end, value in reversed(spans):
        source = source[:begin]+value+source[end:]
    return source


def boss_source(source, policy):
    common=(SCRIPT/policy['source']).read_text('utf-8-sig')
    values=list(map(int,re.findall(r'-?\d+',common[common.index('\n')+1:])))
    offset=source.index('\n')+1
    cells=list(re.finditer(r'-?\d+',source[offset:]))
    assert len(values)==len(cells)==policy['levels']*policy['row_width']
    assert values[::policy['row_width']]==list(range(1,policy['levels']+1))
    targets={row*policy['row_width']+int(column):boss_cell(
                 values[row*policy['row_width']+int(column)],policy,row+1,int(column))
             for row in range(policy['levels']) for column in policy['column_multipliers']}
    hp_plan = json.loads((HERE/'hp-growth-cells.json').read_text('utf-8'))
    if hp_plan['policy'].get('post_cell_scale'):
        common_hp = {e['index']: e['after'] for e in hp_plan['edits'] if e['rank'] == 'common'}
        for edit in hp_plan['edits']:
            if edit['rank'] == 'boss' and values[edit['index']] == common_hp[edit['index']]:
                targets[edit['index']] = edit['after']
    for index,target in sorted(targets.items(),reverse=True):
        cell=cells[index]
        source=source[:offset+cell.start()]+str(target)+source[offset+cell.end():]
    return source


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--apply', action='store_true')
    p.add_argument('--boss-only', action='store_true', help='Apply current Common-derived Boss cells without replaying historical HP or skill cooldown edits')
    p.add_argument('--work', type=Path, required=True)
    a = p.parse_args()
    design = json.loads((HERE/'design.json').read_text('utf-8'))
    changes = {}
    before = {}
    kinds=[] if a.boss_only else [('hp',hp_source),('controls',cooldown_source)]
    for kind, transform in kinds:
        for row in design[kind]:
            if kind=='hp' and row['path']==design['boss_base']['target']:
                continue
            path = SCRIPT/row['path']
            raw = path.read_bytes()
            source = raw.decode('utf-8-sig').replace('\r\n', '\n')
            result = transform(source, row)
            if result != source:
                before[row['path']] = raw
                changes[row['path']] = result.encode('utf-8-sig')
    row=design['boss_base']
    raw=(SCRIPT/row['target']).read_bytes()
    source=raw.decode('utf-8-sig')
    result=boss_source(source,row)
    if result!=source:
        before[row['target']]=raw
        changes[row['target']]=result.encode('utf-8-sig')
    a.work.mkdir(exist_ok=True)
    if a.apply:
        for path, raw in before.items():
            if (SCRIPT/path).read_bytes()!=raw:
                raise ValueError('source changed during preparation: '+path)
        archive = a.work/'before-combat.zip'
        if before and not archive.exists():
            with zipfile.ZipFile(archive, 'w', zipfile.ZIP_DEFLATED) as z:
                for path, raw in before.items():
                    z.writestr(path, raw)
        for path, raw in changes.items():
            if (SCRIPT/path).read_bytes()!=before[path]:
                raise ValueError('source changed before write: '+path)
            (SCRIPT/path).write_bytes(raw)
        manifest = a.work/'paths.txt'
        paths = set(manifest.read_text('utf-8').splitlines()) if manifest.exists() else set()
        manifest.write_text('\n'.join(sorted(paths|set(changes)))+'\n', 'utf-8')
    result = dict(apply=a.apply, paths=len(changes), boss_only=a.boss_only,
                  boss_levels=row['levels'], boss_columns=row['column_multipliers'],
                  boss_level_ramp=row.get('level_ramp'),
                  hp_cells=0 if a.boss_only else sum(e['before']!=e['after'] for r in design['hp'] if r['path']!=row['target'] for e in r['edits']),
                  control_skills=0 if a.boss_only else len(design['controls']), cooldown_endpoints=0 if a.boss_only else sum(len(e['after']) for r in design['controls'] for e in r['edits']))
    (a.work/'combat-result.json').write_text(json.dumps(result, indent=2)+'\n','utf-8')
    print(json.dumps(result))


if __name__ == '__main__':
    main()
