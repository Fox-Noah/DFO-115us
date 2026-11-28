"""Integer offense, other half points, native tenths and milliseconds."""
from decimal import Decimal, ROUND_HALF_UP
import re
from integer_effects import polish_integer


def half(value):
    return float((Decimal(str(value))*2).quantize(Decimal('1'), rounding=ROUND_HALF_UP)/2)


def number(value):
    return format(value, 'g')


DECIMAL = re.compile(r'[-+]?\d+\.\d+')
SCALARS = {'stat by condition', 'skill index cooltime reduce rate',
           'skill index attack data rate', 'then probability', 'probability',
           'restore', 'defense ignore rate', 'add absolute damage buff',
           'unique increase damage', 'skill cooltime reduce rate'}
TENTHS = {'move speed', 'attack speed', 'cast speed', 'all activestatus resistance'}


def polish(body, description):
    # Only amounts in known effect fields change. IDs, flags, skill parameter
    # indices, ranges and polling/lifetime machinery retain their native units.
    seconds = {int(Decimal(m[0])*1000) for m in re.finditer(r'\d+\.\d+(?=秒)', description)}

    def field(match):
        tag, value = match[1], match[2]
        if tag in SCALARS:
            value = DECIMAL.sub(lambda m: ('+' if m[0].startswith('+') else '')+number(half(m[0])), value)
        if tag in TENTHS or (tag == 'unique stat by condition' and
                            re.search(r'\b(?:attack|move|cast) speed\b', value)):
            tokens = list(re.finditer(r'[-+]?\d+(?:\.\d+)?', value))
            token = tokens[-1]
            value = value[:token.start()]+number(half(float(token[0])/10)*10)+value[token.end():]
        if tag in ('cooltime', 'duration', 'equipment duration'):
            value = re.sub(r'\d+', lambda m: str(int(half(int(m[0])/1000)*1000))
                           if int(m[0]) in seconds else m[0], value)
        return '['+tag+']'+value

    body = re.sub(r'\[([^\]]+)\]([^\[]*)', field, body)
    description = DECIMAL.sub(lambda m: ('+' if m[0].startswith('+') else '')+number(half(m[0])), description)
    # Legacy flow recipes rounded prose to integers while retaining fractional
    # cooldown effects. Derive that sentence from the effective amount.
    cooldown = re.search(r'\[skill index cooltime reduce rate\]\s+[^\r\n]+\s+\d+\s+([-+\d.]+)', body)
    if cooldown:
        description = re.sub(r'(冷却时间 -)\d+(?:\.\d+)?%',
                             lambda m: m[1]+number(float(cooldown[1]))+'%', description)
    return polish_integer(body, description)
