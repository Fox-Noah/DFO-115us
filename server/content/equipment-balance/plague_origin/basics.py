"""Shared base-attribute transformations for the approved Plague jewelry.

The final author must also attach the approved status and set effects before
these transformations are applied to the live script tree.
"""

import re


PIECES = {
    'necklace': 'equipment/character/common/amulet/100310811.equ',
    'bracelet': 'equipment/character/common/wrist/100310552.equ',
    'ring': 'equipment/character/common/ring/100320624.equ',
}
SET = 'equipment/character/partset2/set_item_11129.equ'


def _add_linear_stat(section, field, previous, amount):
    pattern = r'(?m)^\[' + re.escape(field) + r'\]\n\t(-?\d+)\t(-?\d+)\n'
    desired = tuple(value + amount for value in (previous or (0, 0)))
    value = f'[{field}]\n\t{desired[0]}\t{desired[1]}\n'
    if re.search(pattern, section):
        return re.sub(pattern, lambda _: value, section, count=1)
    marker = '[equipment magical defense]\n'
    return section.replace(marker, value + marker, 1)


def _replace_value(text, field, current):
    new = f'[{field}]\n\t{current}\n'
    pattern = r'(?m)^\[' + re.escape(field) + r'\]\n\t-?\d+\n'
    return re.sub(pattern, lambda _: new, text, count=1)


def base_attributes(source, piece):
    """Preserve existing linear values and add the approved fixed attributes."""
    text = source.replace('\r\n', '\n')
    before, begin, remainder = text.partition('[level linear ability]\n')
    section, end, after = remainder.partition('[/level linear ability]\n')
    # In this version the linear physical/magical attack fields are STR/INT.
    before_linear = {
        'necklace': {'physical attack': None, 'magical attack': (4, 50)},
        'bracelet': {'physical attack': (4, 50), 'magical attack': None},
        'ring': {'physical attack': (4, 50), 'magical attack': (4, 50)},
    }
    for field, previous in before_linear[piece].items():
        section = _add_linear_stat(section, field, previous, 150)
    text = before + begin + section + end + after
    if piece == 'necklace':
        text = _replace_value(text, 'add cast speed', 100)
    elif piece == 'bracelet':
        for field in ('add physical critical hit', 'add magical critical hit'):
            text = _replace_value(text, field, 10)
    elif piece == 'ring':
        for field in ('add attack speed', 'add move speed'):
            text = _replace_value(text, field, 60)
    return text


def remove_upgrade_conditions(source):
    """Remove only the old upgrade/amplification-dependent effect blocks."""
    pattern = r'(?ms)^\[if\]\n.*?^\[/then\]\n'
    blocks = list(re.finditer(pattern, source))
    selected = [match for match in blocks if '[equipment upgrade]\n' in match[0]]
    for match in reversed(selected):
        source = source[:match.start()] + source[match.end():]
    return source
