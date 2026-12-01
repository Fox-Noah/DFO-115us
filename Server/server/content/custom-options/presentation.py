"""Player-facing option text and its PVF source representation."""
import re
from decimal import Decimal


COOLDOWN_SECONDS = re.compile(
    r'(?:冷却(?:时间)?|CD)\s*(?:[:：]|为)?\s*(?:约为?|大约|~|≈)?\s*'
    r'(?P<amount>\d+(?:\.\d+)?)\s*(?P<unit>毫秒|秒|分钟)', re.I)


def cooldown_prose(text):
    """Equipment proc timers below five seconds are internal, not tooltip text."""
    def replace(match):
        seconds = Decimal(match['amount']) * {'毫秒': Decimal('.001'),
                                                '秒': 1, '分钟': 60}[match['unit']]
        if seconds < 5:
            return ''
        return re.sub(r'约为?|大约|[~≈]', '', match[0])
    after = COOLDOWN_SECONDS.sub(replace, text)
    if after == text:
        return text
    after = re.sub(r'[（(]\s*[)）]', '', after)
    after = re.sub(r'[,，;；]\s*([。.!！]|$)', r'\1', after)
    after = re.sub(r'[,，;；]\s*\n', '\n', after)
    return '\n'.join(line.rstrip() for line in after.splitlines() if line.strip()).strip()


DISPLAY_TAGS = frozenset(('basic explain', 'detail explain', 'explain',
                         'buff basic explain', 'buff detail explain',
                         'buff detail str', 'detail str', 'remodel explain'))
DISPLAY_CELLS = re.compile(r'(?m)^\[(?P<tag>[^\]\r\n]+)\]|`(?:\\.|[^`\\])*`')


def format_equipment_script(source):
    """Rewrite display cells only; leave all event and cooldown tokens exact."""
    active = ''
    def replace(match):
        nonlocal active
        if match['tag'] is not None:
            active = match['tag']
            return match[0]
        if active not in DISPLAY_TAGS:
            return match[0]
        inner = match[0][1:-1]
        text = re.sub(r'\\([\\rnt`])',
                      lambda m: {'r':'\r', 'n':'\n', 't':'\t'}.get(m[1], m[1]), inner)
        after = cooldown_prose(text)
        return match[0] if after == text else quoted(after)
    return DISPLAY_CELLS.sub(replace, source)


def line_breaks(text):
    return re.sub(r'\\+(r\\+n|n|r)', lambda m: '\r' if m[1] == 'r' else '\n', text)


def without_final_period(text):
    """Keep sentence separators and trailing line breaks in an option description."""
    return re.sub(r'(?:。|(?<!\.)\.)(?=(?:\\[rnt]|\s)*\Z)', '', text)


def prose(option):
    family = option['family']
    text = line_breaks(option['description']).replace('%%', '%')
    if family.startswith(('yellow_', 'critical_', 'element_white_')):
        text = text.split('；', 1)[0].split('\n', 1)[0].rstrip('。；')
    elif family == 'combo_damage':
        values = re.search(r'提高([\d/]+)%', text)
        if values:
            text = '\n'.join(f'{count}连击：技能攻击力 +{value}%'
                             for count, value in zip((10, 30, 60), values[1].split('/')))
    elif family.startswith('low_'):
        text = text.split('；', 1)[0]
    text = text.replace('代价：', '').replace('[', '「').replace(']', '」')
    return text.replace('；\n', '\n').replace('；', '\n').strip()


SKILL_FAMILIES = frozenset(('charge', 'flow', 'area', 'focus', 'duration',
                            'tempo', 'volley', 'legacy'))


def skill_effects(text, skill_name):
    target = '「' + skill_name + '」'
    lines = []
    for line in text.splitlines():
        # Imported equipment may list both gender/advancement aliases. Each
        # generated family binds one concrete job/skill, so show its own name.
        leading = re.match(r'(?:「[^」]+」[、,， ]*)+', line)
        if leading:
            line = line[leading.end():].removeprefix('的').lstrip()
        line = line.replace('该技能', '').replace('技能攻击力', '攻击力')
        if line.startswith(skill_name):
            line = line[len(skill_name):].removeprefix('的').lstrip()
        lines.append(target + line)
    return '\n'.join(lines)


def skill_titles(design):
    for option in design['definitions']:
        family = option['family']
        if family.split('_')[0] not in SKILL_FAMILIES:
            continue
        skill_name = option.get('skill_name')
        if skill_name is None:
            skill_name = option['name'].split('·', 1)[1]
            option['skill_name'] = skill_name
        option['name'] = '技能强化'
        option['description'] = skill_effects(prose(option), skill_name)
        spec = design['growth']['families'][family]
        spec.update(name='技能强化', skill_name=skill_name)
    return design


def revise(option):
    option['name'] = option['name'].removesuffix('·原生')
    option['description'] = prose(option)
    return option


def value(option):
    text = cooldown_prose(line_breaks(option['description']))
    return without_final_period(text).replace('%', '%%')


def quoted(text):
    return '`' + (text.replace('\\', '\\\\').replace('\r', '\\r')
                  .replace('\n', '\\n').replace('\t', '\\t').replace('`', '\\`')) + '`'


def explain_sections(option):
    text = quoted(value(option))
    return '[basic explain]\n\t' + text + '\n[detail explain]\n\t' + text + '\n'
