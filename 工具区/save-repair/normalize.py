"""Registered repair for missing growth attributes, not a schema normalizer."""
import json

from sqlite_repairs import active_characters, attempt, patch_state


def missing_attributes(state):
    return isinstance(state, dict) and state.get('attributes') in (None, {})


def requests(connection):
    roles = []
    columns = {row[1] for row in connection.execute('PRAGMA table_info(characters)')}
    if not {'id', 'profession', 'state'} <= columns:
        return {'roles': roles}
    for number, profession, raw in active_characters(connection, 'id,profession,state'):
        try:
            state = json.loads(raw)
            if not missing_attributes(state):
                continue
            level, advancement = int(state['level']), int(state.get('advancement') or 0)
            if not 1 <= level <= 255 or not 0 <= advancement <= 255 or not 0 <= int(profession) <= 255:
                continue
            roles.append({'id': number, 'profession': int(profession), 'level': level,
                          'advancement': advancement})
        except (KeyError, ValueError, TypeError, OverflowError):
            continue
    return {'roles': roles}


def repair_missing_attributes(connection, reference):
    changes, pending = [], []
    for number, raw in active_characters(connection):
        def repair():
            state = json.loads(raw)
            if not isinstance(state, dict):
                raise ValueError('角色数据不是对象，保留原值。')
            if not missing_attributes(state):
                return
            native = reference.get('roles', {}).get(str(number), {})
            attributes = native.get('attributes')
            if not attributes:
                raise ValueError(native.get('error') or '缺少可确认的职业成长属性，保留原值。')
            if patch_state(connection, number, raw, [('$.attributes', attributes)]):
                return {'character_id': number, 'repair': 'missing-growth-attributes'}
        changed = attempt(connection, pending, 'missing-growth-attributes', number, repair)
        if changed:
            changes.append(changed)
    return {'changes': changes, 'pending': pending}
