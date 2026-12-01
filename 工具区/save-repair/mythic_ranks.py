"""Explicit offline repair for missing ranks of the approved mythic."""
import base64
import binascii
import json
import secrets
import sqlite3

ITEM = 100060773
SIZE = 181
RANK_OFFSET = 0x67
RANK_LIMITS = (10, 10, 10)


def record_value(gear):
    raw = gear.get('record')
    if raw is None or raw == '' or raw == []:
        record = bytearray(SIZE)
    elif isinstance(raw, str):
        try:
            record = bytearray(base64.b64decode(raw, validate=True))
        except (ValueError, binascii.Error) as error:
            raise ValueError('装备实例记录无法读取') from error
    elif isinstance(raw, list) and all(type(n) is int and 0 <= n <= 255 for n in raw):
        record = bytearray(raw)
    else:
        raise ValueError('装备实例记录格式不支持')
    if len(record) != SIZE:
        raise ValueError('装备实例记录长度无效')
    changed = False
    for index, limit in enumerate(RANK_LIMITS):
        old = record[RANK_OFFSET + index]
        if old == 0:
            record[RANK_OFFSET + index] = secrets.randbelow(limit) + 1
            changed = True
        elif old > limit:
            raise ValueError('原有神话档位超出可承接范围')
    if not changed:
        return None
    return list(record) if isinstance(raw, list) else base64.b64encode(record).decode('ascii')


def targets(document, kind):
    if kind == 'character':
        inventory = document.get('inventory', {}) if isinstance(document, dict) else {}
        for container in ('equipment', 'worn'):
            rows = inventory.get(container, []) if isinstance(inventory, dict) else []
            if not isinstance(rows, list):
                continue
            for index, gear in enumerate(rows):
                if isinstance(gear, dict) and gear.get('template') == ITEM:
                    yield gear, f'$.inventory.{container}[{index}]', None
    elif kind == 'vault':
        if not isinstance(document, list):
            return
        for index, row in enumerate(document):
            if not isinstance(row, dict) or row.get('template') != ITEM or row.get('is_equip') is not True:
                continue
            gear = row.get('equipment')
            if gear is None:
                gear = {'slot': row.get('slot', 0), 'template': ITEM,
                        'durability': row.get('durability', 0)}
                yield gear, f'$[{index}].equipment', 'new'
            elif isinstance(gear, dict) and gear.get('template') == ITEM:
                yield gear, f'$[{index}].equipment', None
            else:
                yield None, f'$[{index}].equipment', 'invalid'
    elif kind == 'mail':
        if not isinstance(document, list):
            return
        for index, asset in enumerate(document):
            if not isinstance(asset, dict) or asset.get('claimed'):
                continue
            mail_item = asset.get('item')
            gear = mail_item.get('equipment') if isinstance(mail_item, dict) else None
            if isinstance(gear, dict) and gear.get('template') == ITEM:
                yield gear, f'$[{index}].item.equipment', None


def repair_mythic_ranks(connection):
    changes, pending = [], []
    # Fixed table and column names: no data-dependent identifiers enter SQL.
    sources = (
        ('characters', 'id', 'state', 'character'),
        ('character_vaults', 'character_id', 'items', 'vault'),
        ('character_secondary_vaults', 'character_id', 'items', 'vault'),
        ('account_vaults', 'account_id', 'items', 'vault'),
        ('character_mail', 'id', 'assets', 'mail'),
    )
    existing = {row[0] for row in connection.execute("SELECT name FROM sqlite_master WHERE type='table'")}
    for table, key, column, kind in sources:
        if table not in existing:
            continue
        fields = {row[1] for row in connection.execute(f'PRAGMA table_info({table})')}
        if not {key, column} <= fields:
            continue
        where = ' WHERE deleted_at IS NULL' if kind in ('character', 'mail') and 'deleted_at' in fields else ''
        if kind == 'vault' and key == 'character_id' and 'characters' in existing:
            character_fields = {row[1] for row in connection.execute('PRAGMA table_info(characters)')}
            if {'id', 'deleted_at'} <= character_fields:
                where = ' WHERE character_id IN (SELECT id FROM characters WHERE deleted_at IS NULL)'
        for owner, before in connection.execute(f'SELECT {key},{column} FROM {table}{where}').fetchall():
            if before is None:
                continue
            try:
                text = before.decode('utf-8-sig') if isinstance(before, bytes) else before
                if str(ITEM) not in text:
                    continue
                document = json.loads(text)
            except (TypeError, ValueError, UnicodeDecodeError) as error:
                pending.append({'repair': 'death-shadow-mythic-ranks', 'reason': f'{table} 数据无法读取：{error}'})
                continue
            after = text
            count = 0
            for gear, path, mode in targets(document, kind):
                try:
                    if mode == 'invalid':
                        raise ValueError('仓库装备实例与外层物品不一致')
                    value = record_value(gear)
                    if value is None:
                        continue
                    if mode == 'new':
                        gear = dict(gear)
                        gear['record'] = value
                        target, value = path, gear
                    else:
                        target = path + '.record'
                    after, = connection.execute('SELECT json_set(?, ?, json(?))',
                        (after, target, json.dumps(value, ensure_ascii=False, allow_nan=False))).fetchone()
                    count += 1
                except (ValueError, sqlite3.Error) as error:
                    pending.append({'repair': 'death-shadow-mythic-ranks',
                                    'reason': f'{table} 的一个装备未处理：{error}'})
            if not count:
                continue
            encoded = after.encode('utf-8') if isinstance(before, bytes) else after
            try:
                if connection.execute(f'UPDATE {table} SET {column}=? WHERE {key}=? AND {column} IS ?',
                                      (encoded, owner, before)).rowcount != 1:
                    raise RuntimeError('原始记录已变化')
                changes.extend({'repair': 'death-shadow-mythic-ranks'} for _ in range(count))
            except (sqlite3.Error, RuntimeError) as error:
                pending.append({'repair': 'death-shadow-mythic-ranks', 'reason': f'{table} 未处理：{error}'})
    return {'changes': changes, 'pending': pending}
