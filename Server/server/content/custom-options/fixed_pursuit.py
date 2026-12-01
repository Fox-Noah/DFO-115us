"""Native fixed pursuit; amounts remain owned by final_damage policy."""
import json
from pathlib import Path
from author import passive, tag
HERE=Path(__file__).parent


def fixed_body(kind, element, amount, rows):
    effect = tag('add absolute damage buff', -1, element, '+', amount)
    if kind == 'basic':
        effect += tag('appendage control', 'add condition add absolute damage',
                      'string', 5, '`-1`', 'multi my attack state',
                      'attack', 'jump attack', 'dash attack')
    elif kind in ('skill', 'skill_pure'):
        values = ['`-1`', 'skill attack']
        for job, ident in rows:
            values.extend((job, f'`{ident}`'))
        effect += tag('appendage control', 'add condition add absolute damage',
                      'string', len(values), *values)
    return passive(effect)


def recipe(kind, element, level):
    from final_damage import fixed_amount
    copy=json.loads((HERE/'final-damage-copy.json').read_text(encoding='utf8'))['fixed_damage']
    element=element or 'none'
    amount=fixed_amount(kind,element,level)
    return amount,copy['descriptions'][kind].format(attribute=copy['attribute_labels'][element],amount=amount,level=level)
