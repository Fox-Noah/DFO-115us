"""Author the current 115 equipment and oath point ladders; emit an explicit PVF list."""
import argparse
import json
import re
import sys
import zipfile
from collections import Counter
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / 'script'


def decode(raw):
    encoding = 'utf-16-le' if b'\0' in raw[:16] else ('utf-8-sig' if raw.startswith(b'\xef\xbb\xbf') else 'utf8')
    return raw.decode(encoding), encoding


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', required=True, type=Path)
    args = parser.parse_args()
    policy = json.loads((HERE / 'design.json').read_text(encoding='utf8'))
    grades = policy['grade_points']
    rates = policy['skill_attack_totals']
    args.work.mkdir(parents=True, exist_ok=True)
    changes = {}
    counts = Counter()

    def load(rel):
        return decode((SCRIPT / rel).read_bytes())[0]

    def save(rel, text):
        before = (SCRIPT / rel).read_bytes()
        _, encoding = decode(before)
        after = text.encode(encoding)
        if after != before:
            changes[rel] = (before, after)

    registry = {int(i): rel.strip('`').replace('\\', '/').lower()
                for i, rel in re.findall(r'(?m)^\s*(\d+)\s*\n\s*([^\r\n]+)', load('list/equipment.lst'))}
    equipment = {}

    def identity(item):
        if item not in equipment:
            rel = registry.get(item)
            if not rel:
                equipment[item] = None
            else:
                text = load(rel)
                rarity = re.search(r'\[rarity\]\s*(\d+)', text)
                kind = re.search(r'\[equipment type\]\s*(`?\[[^\]]+\])', text)
                equipment[item] = (rarity[1], kind[1].strip('`')) if rarity and kind else None
        return equipment[item]

    groups = {}
    for block in re.findall(r'\[ability group\](.*?)\[/ability group\]', load('etc/equipmentgrouping.etc'), re.S):
        index = re.search(r'\[index\]\s*(\d+)', block)
        listing = re.search(r'\[list\](.*?)\[/list\]', block, re.S)
        if index and listing:
            groups[int(index[1])] = [int(v) for v in re.findall(r'\d+', listing[1])]

    def grade_table(text):
        def rewrite(match):
            lines = match[1].splitlines(keepends=True)
            index = 0
            for n, line in enumerate(lines):
                if re.match(r'\s*\d+\s+\d+\s+<37::', line):
                    lines[n] = re.sub(r'^(\s*\d+\s+)\d+', lambda m: m[1] + str(grades[index]), line)
                    index += 1
            if index != len(grades):
                raise ValueError('Expected 21 grade rows')
            return '[grade list]' + ''.join(lines) + '[/grade list]'
        return re.sub(r'\[grade list\](.*?)\[/grade list\]', rewrite, text, flags=re.S)

    rel = 'etc/115lvability/setpointinfo.cos'
    text = load(rel)

    def group_point(match):
        block = match[0]
        group = re.search(r'\[group\]\s*(\d+)', block)
        if not group:
            return block
        identities = {identity(item) for item in groups[int(group[1])]}
        rarities = {row[0] for row in identities if row}
        if len(rarities) != 1 or None in identities:
            raise ValueError('Group has no uniform registered rarity: ' + group[1])
        rarity = next(iter(rarities))
        point = policy['equipment_points_by_rarity'][rarity]
        counts['equipment_group_rows'] += 1
        return re.sub(r'(\[value\]\s*)\d+', lambda m: m[1] + str(point), block)

    text = re.sub(r'\[info\].*?\[/info\]', group_point, text, flags=re.S)
    text = grade_table(text)
    block = re.search(r'\[noti part set points\](.*?)\[/noti part set points\]', text, re.S)
    noti = iter([grades[5], grades[10], grades[15], grades[20]])
    body = re.sub(r'(?m)^(\s*)\d+(\s+`)', lambda m: m[1] + str(next(noti)) + m[2], block[1])
    text = text[:block.start(1)] + body + text[block.end(1):]
    # A full set is a terminal grade. Old post-cap numerical milestones must stop.
    text = re.sub(r'\[add parameters\].*?\[/add parameters\][\r\n]*', '', text, flags=re.S)
    save(rel, text)

    rel = 'etc/115lvability2/oathpointinfo.cos'
    text = load(rel)
    table = re.search(r'\[table\](.*?)\[/table\]', text, re.S)

    def oath_point(match):
        item = int(match[2])
        data = identity(item)
        if not data:
            return match[0]
        rarity, kind = data
        points = policy['oath_points_by_rarity'] if kind == '[oath]' else policy['equipment_points_by_rarity']
        counts['oath_item_rows' if kind == '[oath]' else 'primer_item_rows'] += 1
        return match[1] + match[2] + match[3] + str(points[rarity])

    body = re.sub(r'(?m)^([ \t]*)(\d+)([ \t]+\d+[ \t]+-?\d+[ \t]+)\d+', oath_point, table[1])
    text = text[:table.start(1)] + body + text[table.end(1):]
    text = grade_table(text)
    text = re.sub(r'(\[min oath point\]\s*)\d+', lambda m: m[1] + str(policy['minimum_oath_point']), text)
    save(rel, text)

    # Slot tables are the actual selectors, separately from the cosmetic grade list.
    for set_id in policy['main_sets'] + policy['limited_sets']:
        rel = f'equipment/character/partset6/{set_id}_set_item.equ'
        text = load(rel)
        selected = list(re.finditer(r'(\[piece set point\]\s*)\d+', text))
        points = iter(grades[:len(selected)])
        text = re.sub(r'(\[piece set point\]\s*)\d+', lambda m: m[1] + str(next(points)), text)
        save(rel, text)

    own_effect = re.compile(
        r'\[if\]\r?\n\[time\]\r?\n\t500\t1\t0\r?\n\[/if\]\r?\n'
        r'\[then\]\r?\n\[target\]\r?\n\tmyself\r?\n\t-1\r?\n'
        r'\[equipment duration\]\r?\n\t0\r?\n\[stat by condition\]\r?\n'
        r'\tskill attack bonus rate\r?\n\t%\r?\n\t[\d.]+\r?\n\[/then\]\r?\n')

    def reward(block, rate):
        ending = '\r\n' if '\r\n' in block else '\n'
        effect = '\n'.join(['[if]', '[time]', '\t500\t1\t0', '[/if]', '[then]', '[target]',
                            '\tmyself', '\t-1', '[equipment duration]', '\t0', '[stat by condition]',
                            '\tskill attack bonus rate', '\t%', '\t' + str(rate), '[/then]', ''])
        effect = effect.replace('\n', ending)
        if own_effect.search(block):
            block = own_effect.sub(lambda m: effect, block)
        else:
            block = block.replace('[/parameter]', effect + '[/parameter]')
        # Keep the theme description; change only this author's numerical sentence.
        def explain(match):
            content = re.sub(r'^技能攻击力 \+\d+(?:\.\d+)?%%(?:\\n)?', '', match[2])
            if not content.strip():
                content = ''
            prefix = '技能攻击力 +' + str(rate) + '%%'
            return match[1] + '`' + prefix + ('\\n' + content if content else '') + '`'
        pattern = r'(\[(?:basic|detail) explain\][ \t]*\r?\n[ \t]*)`([^`]*)`'
        block, replacements = re.subn(pattern, explain, block)
        if not replacements:
            insert = '[basic explain]' + ending + '\t`技能攻击力 +' + str(rate) + '%%`' + ending
            block = block.replace('[/parameter]', insert + '[/parameter]')
        return block

    for set_id in policy['main_sets'] + policy['limited_sets']:
        directory = SCRIPT / f'etc/115lvability/equipmentsetpointtable/{set_id}'
        for path in sorted(directory.glob('*.etc')):
            if not path.stem.isdecimal():
                continue
            index = int(path.stem)
            if index >= len(rates):
                continue
            rel = path.relative_to(SCRIPT).as_posix()
            text = re.sub(r'\[parameter\].*?\[/parameter\]', lambda m: reward(m[0], rates[index]), load(rel), flags=re.S)
            save(rel, text)
            counts['set_reward_files'] += 1

    for path in (SCRIPT / 'etc/115lvability2/equipmentoath').rglob('*.etc'):
        rel = path.relative_to(SCRIPT).as_posix()
        text = load(rel)
        if '[oath point]' not in text:
            continue
        index = [0]

        def oath_reward(match):
            block = match[0]
            if '[oath point]' not in block:
                return block
            tier = index[0]
            index[0] += 1
            block = re.sub(r'(\[oath point\]\s*)\d+', lambda m: m[1] + str(grades[tier]), block)
            # Early grades previously contained only the obsolete activation warning.
            if tier < 5:
                block = re.sub(r'(\[basic explain\]\s*)`[^`]*`', r'\1` `', block)
            return reward(block, rates[tier])

        text = re.sub(r'\[parameter\].*?\[/parameter\]', oath_reward, text, flags=re.S)
        if index[0] != 21:
            raise ValueError('Expected 21 oath rewards: ' + rel)
        save(rel, text)
        counts['oath_reward_files'] += 1

    # These are text controls and STR references, not bitmap numerals.
    step = policy['oath_protection_point_step']
    replacements = {
        'oath_window_18': '达成以下积分时，可选择誓约属性。\\n\\n装备套装积分 <tst::primeval>500<tst::default>\\n誓约积分 <tst::amplify_pink>5<tst::default>\\n两套均在500点时达到满档。',
        'Oath_help_01': '- 装备套装积分不足500点时，先用誓约积分补足。\\n- 剩余积分用于誓约套装，两套各500点满档。',
        'Oath_help_03': '- 装备套装积分达到500点、剩余誓约积分达到5点时，可选择誓约属性。\\n- 同套装可从3种属性中选择；不同套装适用基础属性。\\n- 神器档起获得套装特效，通过保存誓约应用选择。',
        'oath_guide_00': '装备套装积分不足500点时，先用誓约积分补足。',
        'oath_guide_01': '补足装备套装后，剩余积分用于誓约套装；各500点满档。',
        'Oath_help_05': '- 根据补正后剩余的誓约积分获得庇护。\\n- 基础庇护在500点时启用，之后每' + str(step) + '点提升1级；其他节点保留各自条件。\\n- 庇护效果与誓约套装种类无关。',
        'oath_guide_02': '基础庇护500点启用，之后每' + str(step) + '点提升。',
    }
    rel = 'string/ui.uv.str'
    text = load(rel)
    for key, value in replacements.items():
        text, number = re.subn(r'(?m)^' + re.escape(key) + r'>[^\r\n]*', lambda m: key + '>' + value, text)
        if number != 1:
            raise ValueError('Expected one UI string: ' + key)
    save(rel, text)

    baseline = args.work / 'before-script.zip'
    with zipfile.ZipFile(baseline, 'a' if baseline.exists() else 'w', zipfile.ZIP_DEFLATED) as archive:
        saved = set(archive.namelist())
        for rel, (before, _) in changes.items():
            if rel not in saved:
                archive.writestr(rel, before)
    for rel, (before, after) in changes.items():
        path = SCRIPT / rel
        if path.read_bytes() != before:
            raise RuntimeError('Concurrent change: ' + rel)
        path.write_bytes(after)
    manifest = args.work / 'paths.txt'
    previous = manifest.read_text(encoding='utf8').splitlines() if manifest.exists() else []
    paths = list(dict.fromkeys(previous + list(changes)))
    manifest.write_text('\n'.join(paths) + '\n', encoding='utf8')
    result = {'version': policy['version'], 'changed_files': len(changes), 'explicit_paths': len(paths),
              'counts': dict(counts), 'grade_points': grades, 'skill_attack_totals': rates}
    (args.work / 'author-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    sys.stdout.reconfigure(encoding='utf8')
    main()
