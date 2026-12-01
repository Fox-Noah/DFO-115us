"""Cumulative legacy increments applied only to the GUI-owned staging database."""
import base64
import struct
import json
import os
import pathlib
import sqlite3
import sys

# Shared default-setting author is also used for new installations. Historical
# repairs themselves are owned exclusively by this offline tool.
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "Server/server/work/dfo_probe_tools"))
from sqlite_repairs import (normalize_save_identity, backfill_birth, repair_old_cash_items,
                            active_characters, attempt, patch_state, update_state)

from client_defaults import local_config_path, native_cfg_name


def recipient_config_paths(client):
    template = local_config_path()
    account = os.environ.get('DFO_ACCOUNT')
    if not account:
        profile = client / 'Server/server/work/dfo-lan/configs/pvf-default.json'
        if profile.is_file():
            data = json.loads(profile.read_text(encoding='utf-8-sig'))
            account = data.get('environment', {}).get('DFO_ACCOUNT')
    accounts = {account or 'probe'}
    # Existing account names are used in memory only to locate this package's
    # cfg files. No name or account row is copied into defaults or receipts.
    settings = client / 'Server/server/work/dfo-lan/runtime/storage/local.json'
    if settings.is_file():
        data = json.loads(settings.read_text(encoding='utf-8-sig'))
        driver = str(data.get('driver') or ('sqlite' if data.get('sqlite_path') else '')).lower()
        if driver == 'sqlite' and data.get('sqlite_path'):
            database = pathlib.Path(data['sqlite_path'])
            if not (database.drive and not database.is_absolute()):
                if not database.is_absolute():
                    database = settings.parent / database
                if database.is_file():
                    connection = None
                    try:
                        connection = sqlite3.connect(database.resolve().as_uri() + '?mode=ro', uri=True, timeout=0)
                        accounts.update(row[0] for row in connection.execute('SELECT username FROM accounts')
                                        if isinstance(row[0], str))
                    except sqlite3.DatabaseError:
                        pass  # The database application below reports a busy/unsupported store.
                    finally:
                        if connection is not None:
                            connection.close()
    paths = [template]
    for name in sorted(accounts):
        path = template.with_name(native_cfg_name(name))
        if path.is_file() and path not in paths:
            paths.append(path)
    return paths


def increase_character_slots(connection, target_bonus, pending=None):
    """Only this registered roster update adds its own missing column."""
    pending = [] if pending is None else pending
    if type(target_bonus) is not int or not 0 <= target_bonus <= 65534:
        raise ValueError('正式角色栏扩展值不合法。')
    columns = {row[1] for row in connection.execute('PRAGMA table_info(accounts)')}
    if 'character_slots_bonus' not in columns:
        connection.execute('ALTER TABLE accounts ADD COLUMN character_slots_bonus INTEGER NOT NULL DEFAULT 0')
    changes, kept = [], 0
    for account_id, before in connection.execute('SELECT id,character_slots_bonus FROM accounts').fetchall():
        def repair():
            current = 0 if before is None else int(before)
            if not 0 <= current <= 65534:
                raise ValueError('角色栏扩展值超出范围，保留原值。')
            if current >= target_bonus:
                return
            updated = connection.execute(
                'UPDATE accounts SET character_slots_bonus=? WHERE id=? AND character_slots_bonus IS ?',
                (target_bonus, account_id, before))
            if updated.rowcount != 1:
                raise RuntimeError('角色栏前值已变化。')
            return {'table': 'accounts', 'account_id': account_id,
                    'field': 'character_slots_bonus', 'before': before, 'after': target_bonus}
        changed = attempt(connection, pending, 'character-slots', account_id, repair)
        if changed:
            changes.append(changed)
        else:
            kept += 1
    return {'expanded_accounts': len(changes), 'kept_accounts': kept, 'changes': changes}


def remove_registered_guide_shoes(connection, pending=None):
    pending = [] if pending is None else pending
    changes = []
    adventures = dict(connection.execute('SELECT account_id,data FROM account_adventures'))
    for character, account, before in active_characters(connection, 'id,account_id,state'):
        def repair():
            if account not in adventures:
                return
            data = json.loads(adventures[account])
            if (data.get('collection_equipment') or {}).get('100261068') is not True:
                return
            bag = json.loads(before).get('inventory') or {}
            if bag.get('version') != 'ordinary-bag-v1':
                return
            items = [(index, row.get('slot')) for index, row in enumerate(bag.get('equipment') or [])
                     if row.get('template') == 100261068]
            if not items:
                return
            after = before.decode('utf-8-sig') if isinstance(before, bytes) else before
            for index, _ in reversed(items):
                after, = connection.execute('SELECT json_remove(?,?)',
                    (after, '$.inventory.equipment[%d]' % index)).fetchone()
            update_state(connection, character, before, after)
            return {'table': 'characters', 'character_id': character,
                    'repair': 'registered-adventure-guide-shoe', 'template': 100261068,
                    'removed_slots': [slot for _, slot in items]}
        changed = attempt(connection, pending, 'guide-shoes', character, repair)
        if changed:
            changes.append(changed)
    return changes


def repair_detached_companion_progress(connection, client, pending=None):
    pending = [] if pending is None else pending
    author = client / 'Server/server/work/dfo-lan/internal/inventory/monster_companions.generated.json'
    catalog = json.loads(author.read_text(encoding='utf-8-sig'))
    forms = {row['item'] for row in catalog['forms']} | {catalog['hatchling']}
    changes = []
    for character, before in active_characters(connection):
        def repair():
            bag = json.loads(before).get('inventory') or {}
            progress = bag.get('monster_companions') or {}
            orphan = progress.get('1')
            if not orphan or not orphan.get('experience'):
                return
            owners, candidates = [], []
            rows = [(item, 1) for item in bag.get('worn') or [] if item.get('slot') in (26, 32)]
            rows += [(item, item['slot'] + 2) for item in (bag.get('special_equipment') or {}).get('7') or [] if item['slot'] < 140]
            for item, fallback in rows:
                raw = item.get('record') or ''
                record = base64.b64decode(raw, validate=True) if isinstance(raw, str) else bytes(raw)
                key = (struct.unpack_from('<I', record, 6)[0] if len(record) == 181 else 0) or fallback
                owners.append(key)
                if item['template'] in forms and not (progress.get(str(key)) or {}).get('experience'):
                    candidates.append(key)
            if 1 in owners or len(candidates) != 1:
                return
            key = candidates[0]
            after, = connection.execute('SELECT json_remove(json_set(?, ?, json(?)), ?)',
                (before.decode('utf-8-sig') if isinstance(before, bytes) else before,
                 '$.inventory.monster_companions."' + str(key) + '"', json.dumps(orphan, ensure_ascii=False),
                 '$.inventory.monster_companions."1"')).fetchone()
            update_state(connection, character, before, after)
            return {'table': 'characters', 'character_id': character, 'repair': 'detached-companion-progress',
                    'from_key': 1, 'to_key': key, 'experience': orphan['experience']}
        changed = attempt(connection, pending, 'companion-progress', character, repair)
        if changed:
            changes.append(changed)
    return changes


def restore_earned_awakening(connection, pending=None):
    pending = [] if pending is None else pending
    changes = []
    # Malformed receipts do not invalidate another receipt or another role.
    earned = {}
    for character, outcome in connection.execute(
            "SELECT character_id,outcome FROM character_events WHERE model IN ('system-awakening-v1','system-awakening-v2')"):
        try:
            stage = int(json.loads(outcome).get('stage', 0))
            if 1 <= stage <= 3:
                earned[character] = max(earned.get(character, 0), stage)
        except (ValueError, TypeError, AttributeError):
            pending.append({'character_id': character, 'repair': 'earned-awakening', 'reason': '觉醒凭据无法读取，已保留。'})
    for character, before in active_characters(connection):
        if character not in earned:
            continue
        def repair():
            current = int(json.loads(before).get('awakening') or 0)
            if current >= earned[character]:
                return
            patch_state(connection, character, before, [('$.awakening', earned[character])])
            return {'table': 'characters', 'character_id': character,
                    'repair': 'retain-earned-awakening', 'before': current, 'after': earned[character]}
        changed = attempt(connection, pending, 'earned-awakening', character, repair)
        if changed:
            changes.append(changed)
    return changes


def apply_sqlite_defaults(client, defaults, before_commit, identity, database_override=None):
    from backups import storage_path
    database = pathlib.Path(database_override).resolve() if database_override is not None else storage_path(client)
    result = {'status': 'unchanged', 'added': 0, 'kept': 0, 'changes': [], 'pending': [], 'path': str(database)}
    connection = sqlite3.connect(database.as_uri() + '?mode=rw', uri=True, timeout=0)
    try:
        tables = {row[0] for row in connection.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        # A savepoint surrounds each independent owner/update, not the whole save.
        for section, owners_table, table, owner_column in [
                ('account', 'accounts', 'account_unified_options', 'account_id'),
                ('character', 'characters', 'character_unified_options', 'character_id')]:
            if owners_table not in tables:
                continue
            def options():
                connection.execute('CREATE TABLE IF NOT EXISTS ' + table + '(' + owner_column +
                    ' BIGINT NOT NULL REFERENCES ' + owners_table + '(id), opt_index INTEGER NOT NULL CHECK(opt_index BETWEEN 0 AND 285),'
                    ' value INTEGER NOT NULL, updated_at TIMESTAMP NOT NULL DEFAULT '
                    "(CAST((julianday('now') - 2440587.5) * 86400000000 AS INTEGER)), PRIMARY KEY(" + owner_column + ',opt_index))')
                for (owner,) in connection.execute('SELECT id FROM ' + owners_table).fetchall():
                    for position, value in defaults[section].items():
                        position = int(position)
                        def one():
                            existing = connection.execute('SELECT value FROM ' + table + ' WHERE ' + owner_column + '=? AND opt_index=?',
                                                          (owner, position)).fetchone()
                            if existing is not None:
                                result['kept'] += 1
                                return
                            connection.execute('INSERT INTO ' + table + '(' + owner_column + ',opt_index,value) VALUES(?,?,?)',
                                               (owner, position, value))
                            return {'table': table, owner_column: owner, 'opt_index': position, 'before': None, 'after': value}
                        changed = attempt(connection, result['pending'], section + '-option:' + str(position), owner, one)
                        if changed:
                            result['changes'].append(changed)
                            result['added'] += 1
            attempt(connection, result['pending'], section + '-options', None, options)
        operations = []
        if 'accounts' in tables:
            operations.append(('character-slots', lambda: increase_character_slots(connection, defaults['roster']['target_bonus'], result['pending'])['changes']))
        if 'characters' in tables:
            operations.append(('companion-progress', lambda: repair_detached_companion_progress(connection, client, result['pending'])))
            if 'character_events' in tables:
                operations.append(('earned-awakening', lambda: restore_earned_awakening(connection, result['pending'])))
            if 'account_adventures' in tables:
                operations.append(('guide-shoes', lambda: remove_registered_guide_shoes(connection, result['pending'])))
            operations.append(('birth', lambda: backfill_birth(connection, tables, result['pending'])))
            def cash():
                changes, pending = repair_old_cash_items(connection)
                result['pending'].extend(pending)
                return changes
            operations.append(('cash-items', cash))
        if identity:
            operations.append(('save-identity', lambda: normalize_save_identity(connection, tables, identity, result['pending'])))
        for name, action in operations:
            changes = attempt(connection, result['pending'], name, None, action)
            if changes:
                result['changes'].extend(changes)
        before_commit(result)
        connection.commit()
        result['status'] = 'applied' if result['changes'] else 'unchanged'
        return result
    finally:
        connection.close()
