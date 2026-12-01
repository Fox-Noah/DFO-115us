"""Author meaningful compact-rank benefits with separate SP and equipment caps."""
from pathlib import Path
from collections import Counter
from decimal import Decimal, ROUND_HALF_UP
import argparse
import json
import re
import sys
import zipfile

import content as c
import awakening_growth

sys.path.insert(0, str(c.ROOT / '补丁合集/mp-stamina/tools'))
import skill_mp as source

CONFIG = Path(__file__).with_name('compact-growth.json')
NUMERIC = {'numeric_passive', 'numeric_buff'}


def bindings(text):
    c.properties(text)  # Reuse the formal skill-string catalog and tag parser.
    fields = {f.start: f for f in source.parse_fields(text) if f.name == 'tooltip data'}
    found = {}
    for tag, _, begin, end in c.blocks(text):
        if tag != 'tooltip data':
            continue
        stop = text.find('[/tooltip data]', end)
        if stop < 0:
            continue
        body = text[begin:stop]
        match = re.search(r'(?:\{S08\})?<12::([^>]+)>|`(?:\\.|[^`\\])*`', body)
        if not match:
            continue
        template = (c.SKILL_TEXT.get(match[1], '') if match[1] else match[0][1:-1]).replace('\\n', '\n')
        slots = list(re.finditer(r'<(?:quorum|int|float|decimal|integer)[^>]*>', template))
        args = re.findall(r'(?m)^\s*(level|static|damage)\s*\n\s*(\d+)\s+([-\d.]+)', body[match.end():])
        if len(slots) != len(args):
            continue
        mode = fields[begin].mode if begin in fields else 'global'
        for slot, (selector, index, scale) in zip(slots, args):
            if selector != 'level' or float(scale) == 0:
                continue
            name = template[:slot.start()].split('\n')[-1].strip(' :：-')
            suffix = template[slot.end():].split('\n', 1)[0]
            found[mode, int(index)] = (name, float(scale), suffix.lstrip().startswith('%'))
    return found


def model_for(name, percent):
    # Time windows, control, geometry and identifiers keep their authored data.
    if re.search('时间|间隔|持续|范围|半径|距离|高度|蓄气|蓄力|数量|次数|索引|编号|种类|类型|等级|消耗量增加', name):
        if percent and re.search('冷却时间.*减少|冷却时间.*缩减', name):
            return 'remaining_cost'
        return None
    if re.search('所受|受到|承受', name) and '伤害' in name:
        return 'remaining_damage' if percent and re.search('减少|降低', name) else None
    if percent and re.search('消耗.*减少|消耗.*降低|魔法值减少比率', name):
        return 'remaining_cost'
    if re.search('减少|降低|惩罚|代价', name):
        return None
    if percent and re.search('伤害|攻击力', name) and re.search('增加|提高|提升|增幅|加成', name):
        return 'damage_multiplier'
    if percent and re.search('暴击率|命中率|回避率|几率|概率|贯穿率', name):
        return 'probability'
    if re.search('攻击速度|移动速度|施放速度|释放速度|拔枪速度|填装速度|连射速度', name):
        return 'speed_benefit'
    if re.search('增加|提高|提升|变化量|恢复量', name) and re.search(
            '力量|智力|体力|精神|攻击力|防御力|物防|魔防|生命值|魔法值|属性强化|属性抗性|硬直|经验获得', name):
        return 'flat_benefit'
    return None


def amount(channel, rank):
    if 'target_values' in channel:
        value = float(channel['target_values'][rank]) * channel['scale']
        if channel.get('repair') == 'resource-cost-20261106' and not 0 <= value <= 100:
            raise ValueError('Reviewed resource-cost percentage out of bounds: ' + channel['name'])
        return value
    base = float(channel['base_token']) * channel['scale']
    base = channel.get('first_value', base)
    if channel['model'] in ('percentage_points', 'flat_increment'):
        value = base + channel['step'] * rank
        return min(value, channel['upper_bound']) if 'upper_bound' in channel else value
    raise ValueError('Uncalibrated growth model: ' + channel['model'])


def token_like(token, value):
    places = len(token.split('.', 1)[1]) if '.' in token else 0
    places = min(places, 7)
    result = Decimal(str(value)).quantize(Decimal(1).scaleb(-places), rounding=ROUND_HALF_UP)
    return f'{result:.{places}f}' if places else str(int(result))


def apply(work):
    work = Path(work)
    work.mkdir(parents=True, exist_ok=True)
    cfg = json.loads(CONFIG.read_text('utf8'))
    configs = {s['path']: s for s in cfg['skills']}
    design_raw = c.DESIGN.read_bytes()
    design = json.loads(design_raw)
    changes, result_rows, seen, authored_tables = {}, [], set(), {}
    learning_counts, models = Counter(), Counter()
    for row in design['skills']:
        if row.get('mechanic_support_internal'):
            # Solar data remains available to native factory VP2, outside learning.
            continue
        import g_series
        row.update(g_series.plan(row))
        if row['kind'] == 'awakening':
            row.update(awakening_growth.plan(row))
        rel = row['path']
        fixed = row['maximum'] == [1]
        entry = configs.get(rel)
        if fixed:
            learn = 1
        elif row['kind'] == 'awakening':
            learn = row['learnable_cap']
        elif row['kind'] == 'utility':
            learn = 1
        elif row['kind'] in NUMERIC:
            learn = 5 if entry else 1
        else:
            learn = row['new_cap']
        learning_counts[learn] += 1
        raw = (c.SCRIPT / rel).read_bytes()
        encoding = 'utf-8-sig' if raw.startswith(b'\xef\xbb\xbf') else 'utf8'
        text = raw.decode(encoding)
        fields = source.parse_fields(text)
        global_fields = {f.name: f for f in reversed(fields) if not f.context_path}
        cap = int(global_fields['maximum level'].values[0])
        replacements = []
        if row['kind'] == 'awakening' and not fixed:
            field = global_fields['required level range']
            token = field.tokens[0]
            if int(float(token.group())) != row['new_interval']:
                replacements.append((token.start(), token.end(), token.group(), str(row['new_interval'])))
        for tag, key in (('growtype maximum level', 'new_caps'), ('awakening maximum level', 'new_awakening')):
            if tag not in global_fields:
                continue
            field = global_fields[tag]
            values = ([learn if v > 0 else 0 for v in field.values] if row['kind'] == 'awakening' and not fixed else
                      [min(int(v), learn) if v > 0 else 0 for v in field.values])
            replacements += [(t.start(), t.end(), t.group(), str(v)) for t, v in zip(field.tokens, values)
                             if int(t.group()) != v]
            row[key] = values
        row['new_cap'] = learn
        row['learnable_cap'] = learn
        row['equipment_cap'] = cap
        row['mastery_policy'] = (g_series.load()['revision'] if row.get('g_series_source') else
                                 awakening_growth.load()['revision'] if row['kind'] == 'awakening' else cfg['revision'])
        if not fixed and row['kind'] in NUMERIC:
            row['reason'] = ('按技能定位、适用范围、条件和SP投入由compact-growth.json校准每级收益' if entry else
                             '一次学习解锁完整机制，装备精通上限独立')
        if not fixed and row['kind'] in NUMERIC and entry:
            first = row['damage_curve'][0]
            row['damage_curve'] = [first * (1 + cfg['damage_step'] * rank) for rank in range(len(row['damage_curve']))]
        if rel in seen:
            continue
        seen.add(rel)
        channels_by_table = {}
        for channel in entry['channels'] if entry else []:
            channels_by_table.setdefault(channel['occurrence'], []).append(channel)
        descriptions = []
        for field in fields:
            channels = channels_by_table.get(field.occurrence) if field.name == 'level info' else None
            if not channels:
                continue
            width = int(field.values[0])
            count = (len(field.tokens) - 1) // width
            tokens = [t.group() for t in field.tokens]
            for channel in channels:
                col = channel['column']
                first_target = token_like(tokens[1 + col], amount(channel, 0) / channel['scale'])
                if (field.mode != channel['mode'] or width != channel['width'] or
                        tokens[1 + col] not in (channel['base_token'], first_target)):
                    raise ValueError('Fixed first-rank source differs: ' + rel)
                targets = []
                for rank in range(min(count, cap)):
                    token = field.tokens[1 + rank * width + col]
                    target = (channel['base_token'] if rank == 0 and 'first_value' not in channel else
                              token_like(token.group(), amount(channel, rank) / channel['scale']))
                    targets.append(target)
                    if token.group() != target:
                        replacements.append((token.start(), token.end(), token.group(), target))
                if count < cap:
                    raise ValueError('Complete native parameter rows before growth: ' + rel)
                authored_tables[rel, field.mode, field.occurrence, col] = targets
                models[channel['model']] += 1
                descriptions.append({'mode': field.mode, 'name': channel['name'], 'column': col,
                                     'values': [float(v) * channel['scale'] for v in targets[:5]]})
            # Only an explicitly authored first_value can alter the first row.
        after = source.replace_tokens(text, replacements).encode(encoding)
        if after != raw:
            changes[rel] = (raw, after)
        if entry or learn != cap:
            result_rows.append({'path': rel, 'name': row['name'], 'learnable': learn,
                                'equipment_cap': cap, 'benefits': descriptions})
    design['compact_growth_revision'] = cfg['revision']
    design['compact_growth_config'] = CONFIG.name
    design['mastery_policy'] = {'revision': cfg['revision'], 'learning_and_equipment_caps_independent': True,
                               'parameter_author': CONFIG.name, 'author': 'compact_growth.py'}
    design.setdefault('learning_revision', {})['version'] = cfg['talent_policy_version']
    anchor = Path(__file__).with_name('sp-anchor.json')
    anchor_raw = anchor.read_bytes()
    anchor_text = anchor_raw.decode('utf8')
    anchor_new = re.sub(r'("talent_policy_version"\s*:\s*)\d+',
                        lambda m: m[1] + str(cfg['talent_policy_version']), anchor_text, count=1)
    policy_rel = 'etc/talentskillpolicy.etc'
    policy_raw = (c.SCRIPT / policy_rel).read_bytes()
    policy_encoding = 'utf-8-sig' if policy_raw.startswith(b'\xef\xbb\xbf') else 'utf8'
    policy_text = policy_raw.decode(policy_encoding)
    field = next(f for f in source.parse_fields(policy_text) if f.name == 'version')
    t = field.tokens[0]
    policy_new = source.replace_tokens(policy_text, [(t.start(), t.end(), t.group(), str(cfg['talent_policy_version']))]).encode(policy_encoding)
    if policy_new != policy_raw:
        changes[policy_rel] = (policy_raw, policy_new)
    # The short-burst author owns some of these same named numeric columns.
    # Keep its fixed operation arrays in sync so it cannot restore the old slope.
    rules_path = Path(__file__).parent.parent / 'buff-burst/rules.json'
    rules_raw = rules_path.read_bytes()
    rules = json.loads(rules_raw)
    synced = 0
    for rule in rules['files']:
        for op in rule.get('tables', []):
            if op.get('tag') != 'level info' or op.get('kind') != 'level_columns':
                continue
            # Burst ordinals are per mode; resolve the actual table occurrence.
            skill_path = c.SCRIPT / rule['path']
            if rule['path'] not in configs:
                continue
            tables = [f for f in source.parse_fields(skill_path.read_text('utf-8-sig'))
                      if f.name == 'level info' and f.mode == op['scope']]
            if op['ordinal'] >= len(tables):
                continue
            occurrence = tables[op['ordinal']].occurrence
            for column in op['columns']:
                key = rule['path'], op['scope'], occurrence, int(column)
                if key in authored_tables:
                    op['columns'][column] = authored_tables[key]
                    synced += 1
    baseline = work / 'before-compact-growth.zip'
    with zipfile.ZipFile(baseline, 'a' if baseline.exists() else 'w', zipfile.ZIP_DEFLATED) as archive:
        saved = set(archive.namelist())
        for name, data in [('talent-design.json', design_raw), ('sp-anchor.json', anchor_raw), ('buff-rules.json', rules_raw)]:
            if name not in saved:
                archive.writestr(name, data)
        for rel, (raw, _) in changes.items():
            if rel not in saved:
                archive.writestr(rel, raw)
    for rel, (before, after) in changes.items():
        path = c.SCRIPT / rel
        if path.read_bytes() != before:
            raise RuntimeError('Shared source changed during authoring: ' + rel)
        path.write_bytes(after)
        if path.read_bytes() != after:
            raise OSError('Source write readback differs: ' + rel)
    c.DESIGN.write_text(json.dumps(design, ensure_ascii=False, separators=(',', ':')) + '\n', encoding='utf8')
    anchor.write_bytes(anchor_new.encode('utf8'))
    rules_path.write_text(json.dumps(rules, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    c.generate_header(design['skills'])
    (work / 'paths.txt').write_text('\n'.join(sorted(changes)) + '\n', encoding='utf8')
    result = {'modified_scripts': len(changes), 'benefit_skills': len(configs), 'models': dict(models),
              'learnable_identities': dict(learning_counts), 'burst_columns_synced': synced,
              'talent_policy_version': cfg['talent_policy_version'], 'rows': result_rows}
    (work / 'growth-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    print(json.dumps({k: v for k, v in result.items() if k != 'rows'}, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=('apply',))
    parser.add_argument('--work', type=Path)
    args = parser.parse_args()
    if args.work is None:
        parser.error('apply requires --work')
    apply(args.work)
