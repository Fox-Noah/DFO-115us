"""Revise only the five stable mana-affix families; preserve IDs and growth."""
import argparse
import json
import re
import zipfile
from pathlib import Path

from gbf import ELEMENTS, mana_effect
from integer_effects import polish_integer
from presentation import quoted
from skill_catalog import SCRIPT

HERE = Path(__file__).parent


def apply(work):
    work.mkdir(parents=True, exist_ok=True)
    design_path = HERE / 'design.json'
    design_before = design_path.read_bytes()
    design = json.loads(design_before)
    families = design['growth']['families']
    changes = []
    before_rows = {}
    for element in (None, *ELEMENTS):
        family = 'gbf_mana' + ('_' + element if element else '')
        spec = families[family]
        before_rows[family] = json.loads(json.dumps(spec))
        for index, (ident, old) in enumerate(zip(spec['ids'], spec['levels'])):
            amount = int(re.search(r'\+(\d+)', old['description'])[1])
            body, description = polish_integer(*mana_effect(amount, element))
            relative = f'etc/newrandomoption/local/option_{ident}.etc'
            path = SCRIPT / relative
            before = path.read_bytes()
            source = before.decode('utf-8-sig')
            if source.count(old['body']) != 1:
                raise ValueError(f'{relative}: old body changed')
            source = source.replace(old['body'], body, 1)
            old_text = quoted(old['description'].replace('%', '%%'))
            new_text = quoted(description.replace('%', '%%'))
            if source.count(old_text) != 2:
                raise ValueError(f'{relative}: old explanation changed')
            source = source.replace(old_text, new_text)
            changes.append((relative, path, before, source.encode('utf-8-sig')))
            spec['levels'][index] = {'body': body, 'description': description}
        spec['allowed_costs'] = ['increased_mp']
        if element is None:
            spec['domain'] = 'skill-attack'
        for anchor in design['definitions']:
            if anchor['family'] == family:
                anchor.update(spec['levels'][{1: 0, 2: 7, 3: 14}[anchor['tier']]])
    if len(changes) != 75:
        raise ValueError('expected exactly 75 option definitions')
    if design_path.read_bytes() != design_before or any(p.read_bytes() != old for _, p, old, _ in changes):
        raise ValueError('production changed during preparation')
    with zipfile.ZipFile(work / 'before-etc.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
        for relative, _, before, _ in changes:
            archive.writestr(relative, before)
    (work / 'before-families.json').write_text(json.dumps(before_rows, ensure_ascii=False, indent=2)+'\n', encoding='utf8')
    for _, path, _, after in changes:
        path.write_bytes(after)
    design_path.write_text(json.dumps(design, ensure_ascii=False, indent=2)+'\n', encoding='utf8')
    (work / 'paths.txt').write_text(''.join(relative+'\n' for relative, *_ in changes), encoding='utf8')
    print(json.dumps({'families': 5, 'modified': len(changes), 'first_level': '技能攻击力 +15% / 技能MP消耗量 +30%',
                      'maximum_level': '技能攻击力 +45% / 技能MP消耗量 +30%'}, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', required=True, type=Path)
    apply(parser.parse_args().work)
