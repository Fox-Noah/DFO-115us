"""Apply 英杰's explicit 0.5%-per-level rule to its stable 25 identities."""
import argparse
import json
import re
import zipfile
from pathlib import Path

from gbf import hero_amount, number
from presentation import quoted
from skill_catalog import SCRIPT

HERE = Path(__file__).parent
RESTORE = re.compile(r'(\[restore\]\s*hp\s*%\s*)-\d+(?:\.\d+)?([ \t]+0)')


def apply(work):
    work.mkdir(parents=True, exist_ok=True)
    path = HERE / 'design.json'
    before_design = path.read_bytes()
    design = json.loads(before_design)
    spec = design['growth']['families']['gbf_hero']
    if len(spec['ids']) != 25 or len(spec['levels']) != 25:
        raise ValueError('expected the installed 25-level 英杰 family')
    before_family = json.loads(json.dumps(spec))
    anchors = [row for row in design['definitions'] if row['family'] == 'gbf_hero']
    before_anchors = json.loads(json.dumps(anchors))
    changes = []
    for level, (ident, row) in enumerate(zip(spec['ids'], spec['levels']), 1):
        body, count = RESTORE.subn(lambda m: m[1] + '-' + number(hero_amount(level)) + m[2], row['body'])
        if count != 1:
            raise ValueError(f'英杰 Lv{level}: expected one maximum-HP subtraction')
        description = re.sub(r'(最大生命值的)\d+(?:\.\d+)?%',
                             lambda m: m[1] + number(hero_amount(level)) + '%', row['description'])
        relative = f'etc/newrandomoption/local/option_{ident}.etc'
        target = SCRIPT / relative
        before = target.read_bytes()
        source = before.decode('utf-8-sig')
        if source.count(row['body']) != 1:
            raise ValueError(f'{relative}: authored effect differs from current script')
        source = source.replace(row['body'], body, 1)
        old_text = quoted(row.get('description_source', row['description']).replace('%', '%%'))
        new_text = quoted(description.replace('%', '%%'))
        if source.count(old_text) != 2:
            raise ValueError(f'{relative}: current explanations differ from author source')
        source = source.replace(old_text, new_text)
        row.update(body=body, description=description)
        row.pop('description_source', None)
        encoding = 'utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf-8'
        after = source.encode(encoding)
        if after != before:
            changes.append((relative, target, before, after))
    for row in anchors:
        row.update(spec['levels'][spec['ids'].index(row['id'])])
        row.pop('description_source', None)
    if path.read_bytes() != before_design or any(target.read_bytes() != before for _, target, before, _ in changes):
        raise RuntimeError('production source changed while preparing 英杰')
    with zipfile.ZipFile(work / 'before-hero-etc.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
        for relative, _, before, _ in changes:
            archive.writestr(relative, before)
    (work / 'before-hero-family.json').write_text(
        json.dumps({'family': before_family, 'anchors': before_anchors}, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    for _, target, _, after in changes:
        target.write_bytes(after)
    path.write_text(json.dumps(design, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    (work / 'hero-paths.txt').write_text(''.join(relative + '\n' for relative, *_ in changes), encoding='utf-8')
    print(json.dumps({'family': 'gbf_hero', 'modified': len(changes),
                      'level_1': '0.5%', 'level_15': '7.5%', 'level_25': '12.5%'}, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', required=True, type=Path)
    apply(parser.parse_args().work)
