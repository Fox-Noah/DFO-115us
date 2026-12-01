"""Author the female G-series' one-rank forms and G-1-owned growth data."""
from pathlib import Path
import argparse
import json
import re
import zipfile
import content as c

import sys
sys.path.insert(0, str(c.ROOT / '补丁合集/mp-stamina/tools'))
import skill_mp as source

CONFIG = Path(__file__).with_name('g-series.json')


def load():
    return json.loads(CONFIG.read_text('utf-8'))


def members(cfg):
    return cfg['children'] + cfg.get('reference_skills', [])


def plan(row):
    cfg = load()
    if row['job'] != cfg['job'] or row['id'] not in {r['id'] for r in cfg['children']}:
        return row
    result = dict(row)
    result.update(new_cap=1, learnable_cap=1, g_series_source=cfg['source_skill'],
                  mastery_policy=cfg['revision'],
                  reason='G-2/G-3一次投入解锁，原生引用G-1攻击力；不叠加独立伤害成长和形态额外增伤')
    for key in ('new_caps', 'new_awakening'):
        result[key] = [1 if v > 0 else 0 for v in row[key]]
    return result


def remove_form_bonuses(text, cfg, child):
    # The child forms no longer publish their old level[2]/level[3] bonuses.
    text = re.sub(r'\[add level info\]\s*[23]\s*\+\s*79\s+0\s+[6-9]\s*(?:\[/add level info\]\s*)?(?=\[)',
                  '', text)
    # Keep the last playable calculation layout. The level[2]/level[3]
    # sources below are zero, so its old rate records evaluate to identity.
    layout = cfg['native_form_layouts'][Path(child['path']).stem]
    potential = '\n'.join(layout['potential']).rstrip() + '\n'
    pattern = r'\[potential damage info\][\s\S]*?\[/potential damage info\]\s*'
    if re.search(pattern, text):
        text = re.sub(pattern, lambda _: potential, text)
    else:
        position = text.index('[damage info]')
        text = text[:position] + potential + text[position:]
    destinations = '79|81' if child['id'] == 80 else '79|80'
    text = re.sub(r'\[apply character stat\]\s*skill damage rate\s*multiply\s*'
                  rf'[23]\s+1\s+0\.01\s+(?:{destinations})\s+level\s+-1\s+99\s*', '', text)
    stats = '\n'.join(layout['apply_stats']).rstrip() + '\n'
    position = text.index('[current view tab]')
    text = text[:position] + stats + text[position:]

    def tooltip(match):
        lines = [line for line in match[2].split(r'\n')
                 if not re.fullmatch(r'G-[123]\s*(?:科罗纳|旋雷者|捕食者)攻击力增加率 : <quorum>%%', line)]
        template = r'\n'.join(lines).replace(r'\n\n\n', r'\n\n')
        arguments = re.sub(r'\n[ \t]*level\s*\n[ \t]*[23][ \t]+1\.0(?=\s)', '', match[4])
        return match[1] + template + match[3] + arguments + match[5]

    return re.sub(r'(\[tooltip data\]\s*\d+\s+\d+\s*`)([^`]*)(`)([\s\S]*?)(\[/tooltip data\])',
                  tooltip, text)


def reference_damage(body, damage):
    ratios = damage.get('g1_ratios', {})
    if not ratios:
        return body

    def old_reference(match):
        return '' if match[1] in ratios else match[0]

    body = re.sub(r'(?m)^\[reference info\]\s*\n\s*(\w+)\s*\n\s*\d+\s*\n\s*\w+\s*(?=\[|$)',
                  old_reference, body)
    records = ''.join('[reference info]\n\t%s\n\t79\n\tattack1\n' % name for name in ratios)
    insertion = body.index('[/attack list]') + len('[/attack list]')
    body = body[:insertion] + '\n' + records + body[insertion:]

    def attack_group(match):
        values = match[2]
        for name, ratio in ratios.items():
            weight = ratio * damage['reference_hit_divisors'][name]
            values = re.sub(r'(?m)^([ \t]*' + re.escape(name) + r'\s*\n[ \t]*)[-\d.eE]+',
                            lambda m: m[1] + format(weight, '.12g'), values)
        return match[1] + values + match[3]

    return re.sub(r'(\[(?:base|sub) attack\])([\s\S]*?)(\[/(?:base|sub) attack\])', attack_group, body)


def tooltip_text(text, cfg, stem, damage):
    layouts = cfg['tooltips'][stem]
    command = json.loads((c.ROOT / 'Server/server/content/mechanical-command/rules.json').read_text('utf-8'))
    command_values = {
        'cmd_g1_percent': command['g1']['ratio'] * 100,
        'cmd_g1_enhanced_shots': command['g1']['enhanced_shots'],
        'cmd_g2_percent': command['g2']['ratio'] * 100,
        'cmd_g2_ports': command['g2']['ports'],
        'cmd_g2_duration': command['g2']['duration_ms'] / 1000,
        'cmd_g2_hits': command['g2']['hits'],
        'cmd_g2_enhanced_percent': command['g2']['enhanced_ratio'] * 100,
        'cmd_g2_enhanced_hits': command['g2']['enhanced_hits'],
        'cmd_g2_enhanced_total_percent': command['g2']['enhanced_total_ratio'] * 100,
        'cmd_g3_percent': command['g3']['ratio'] * 100,
        'cmd_g3_ports': command['g3']['ports'],
        'cmd_g3_enhanced_percent': command['g3']['enhanced_ratio'] * 100,
    }

    def group(match):
        kind = re.search(r'\[type\]\s*(\w+)', match[0])[1]
        if kind not in layouts:
            return match[0]
        layout = layouts[kind]
        template = layout['text']
        for name, ratio in damage.get('g1_ratios', {}).items():
            template = template.replace('{' + name + '}', format(ratio * 100, '.12g'))
        for name, value in command_values.items():
            template = template.replace('{' + name + '}', format(value, '.12g'))
        arguments = ''.join('\t%s\n\t%s\t%s\n' % tuple(binding) for binding in layout['bindings'])
        replacement = '[tooltip data]\n\t1\t99\n\t`' + template + '`\n' + arguments + '[/tooltip data]'
        return re.sub(r'\[tooltip data\][\s\S]*?\[/tooltip data\]', lambda _: replacement, match[0], count=1)

    return re.sub(r'\[option group\][\s\S]*?\[/option group\]', group, text)


def author(text, cfg, child=None):
    skill_id = child['id'] if child else cfg['source_skill']
    form = skill_id in (80, 81)
    if form:
        text = remove_form_bonuses(text, cfg, child)
    # These touched skills use the same default and dungeon rule, without a
    # PvP-only branch. Keep the existing calculation layout and table widths.
    text = re.sub(r'(?ms)^\[pvp\]\r?\n.*?^\[/pvp\]\s*', '', text)
    edits = []
    for field in source.parse_fields(text):
        if form and not field.context_path and field.name in ('growtype maximum level', 'awakening maximum level'):
            edits.extend((t.start(), t.end(), t.group(), '1') for t in field.tokens if int(t.group()) > 1)
        if skill_id == 266 or field.name != 'level info' or field.mode not in ('global', 'dungeon'):
            continue
        values = [int(v) for v in field.values]
        width = values[0]
        rows = [values[i:i + width] for i in range(1, len(values), width)]
        if form:
            rows = [row[:2] + [0, 0] + row[4:] for row in rows]
        else:
            rows = [row[:3] + [0, 0] + row[5:6] + [0, 0, 0, 0] for row in rows]
            width = 10
        replacement = '\n\t' + '\t'.join(map(str, [width] + [v for row in rows for v in row])) + '\n'
        edits.append((field.start, field.end, text[field.start:field.end], replacement))
    for begin, end, old, new in sorted(edits, reverse=True):
        text = text[:begin] + new + text[end:]
    damage = cfg['pve_damage'][str(skill_id)]
    import damage_budget
    blocks = damage_budget.damage_blocks(text)
    if not any(block['mode'] == 'global' for block in blocks):
        block = next(block for block in blocks if block['mode'] == 'dungeon')
        position = text.index('[dungeon]')
        text = text[:position] + text[block['start']:block['end']] + '\n' + text[position:]
    for block in reversed(damage_budget.damage_blocks(text)):
        if block['mode'] not in ('global', 'dungeon'):
            continue
        if block['value'] not in damage['previous'] + [damage['scalar']]:
            raise ValueError('G-series damage source changed: %s' % block['value'])
        body = text[block['start']:block['end']]
        start, end = block['token_start'] - block['start'], block['token_end'] - block['start']
        body = body[:start] + str(damage['scalar']) + body[end:]
        if skill_id == 81:
            body = re.sub(r'\[damage group\]\s*\[type\]\s*default\s*\[condition\]\s*skill\s*246\s*\[base attack\][\s\S]*?\[/damage group\]\s*', '', body)
        body = reference_damage(body, damage)
        text = text[:block['start']] + body + text[block['end']:]
    stem = Path(child['path'] if child else cfg['source_path']).stem
    for old, new in cfg.get('text_replacements', {}).get(stem, []):
        text = text.replace(old, new)
    for field, value in cfg.get('descriptions', {}).get(stem, {}).items():
        text = re.sub(r'(\[' + re.escape(field) + r'\]\s*`)[^`]*(`)',
                      lambda m: m[1] + value + m[2], text, count=1)
    return tooltip_text(text, cfg, stem, damage)


def apply(work):
    cfg = load()
    work = Path(work)
    work.mkdir(parents=True, exist_ok=True)
    changes = []
    for rel, child in [(cfg['source_path'], None)] + [(v['path'], v) for v in members(cfg)]:
        path = c.SCRIPT / rel
        before = path.read_bytes()
        encoding = 'utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf-8'
        after = author(before.decode(encoding), cfg, child).encode(encoding)
        if after.replace(b'\r\n', b'\n') == before.replace(b'\r\n', b'\n'):
            after = before
        if after != before:
            changes.append((rel, before, after))
    design_raw = c.DESIGN.read_bytes()
    design = json.loads(design_raw.decode('utf-8-sig'))
    design['skills'] = [plan(row) for row in design['skills']]
    design['g_series_config'] = CONFIG.name
    after_design = (json.dumps(design, ensure_ascii=False, separators=(',', ':')) + '\n').encode('utf-8')
    with zipfile.ZipFile(work / 'before-g-series.zip', 'x', zipfile.ZIP_DEFLATED) as saved:
        for rel, before, _ in changes:
            saved.writestr('script/' + rel, before)
        saved.writestr('design.json', design_raw)
    for rel, before, after in changes:
        path = c.SCRIPT / rel
        if path.read_bytes() != before:
            raise ValueError('Concurrent G-series edit: ' + rel)
        path.write_bytes(after)
    if c.DESIGN.read_bytes() != design_raw:
        raise ValueError('Concurrent skill-design edit')
    c.DESIGN.write_bytes(after_design)
    (work / 'paths.txt').write_text('\n'.join(rel for rel, _, _ in changes) + '\n', 'utf-8')
    print(json.dumps(dict(revision=cfg['revision'], modified=len(changes),
                          learnable_cap=1, equipment_cap=20), ensure_ascii=False))


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--work', type=Path, required=True)
    apply(p.parse_args().work)
