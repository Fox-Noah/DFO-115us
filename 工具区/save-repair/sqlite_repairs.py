"""Historical SQL repairs, called only by the explicit GUI-owned staging transaction."""
import json


def refund_female_mechanic_starters(connection, unspent):
    """Refund ranks made free by the current female Mechanic advancement."""
    changes, pending = [], []
    step = 'female-g-series'
    fields = {row[1] for row in connection.execute('PRAGMA table_info(characters)')}
    if not {'id', 'profession', 'state'} <= fields:
        return {'changes': changes, 'pending': pending}
    for character, profession, initial in active_characters(connection, 'id,profession,state'):
        if str(profession) != '5':
            continue

        def record(reason):
            pending.append({'character_id': character, 'repair': step, 'reason': reason})

        try:
            state = json.loads(initial)
            scopes = []
            if state.get('advancement') == 3:
                scopes.append(('$', state, True))
            saved = state.get('advancement_skill_builds')
            if isinstance(saved, dict) and '3' in saved:
                scopes.append(('$.advancement_skill_builds."3"', saved['3'], False))
            legacy = state.get('legacy_advancement_skill_build')
            if isinstance(legacy, dict):
                scopes.append(('$.legacy_advancement_skill_build', legacy, False))
        except (TypeError, ValueError, AttributeError) as error:
            record(str(error))
            continue

        for prefix, build, active in scopes:
            if not isinstance(build, dict) or 'learned_skills' not in build:
                continue
            learned = build['learned_skills']
            if learned is None:
                continue
            if isinstance(learned, list):
                pages = [(i, page, f'[{i}]') for i, page in enumerate(learned[:2])]
            elif isinstance(learned, dict):
                pages = [(i, learned[str(i)], f'."{i}"') for i in range(2) if str(i) in learned]
            else:
                record('技能页无法读取，保留该配置。')
                continue
            for page, skills, page_path in pages:
                def repair():
                    if skills is None:
                        return
                    if not isinstance(skills, dict):
                        raise ValueError('技能页格式不支持，保留该页。')
                    root = prefix + '.learned_skills' + page_path
                    remove, refund = [], 0
                    command = skills.get('411', 0)
                    if type(command) is int and command == 1:
                        remove.append(root + '."411"')
                        refund = 1
                    elif type(command) is not int or command != 0:
                        record('机械指令的旧付费等级无法确认，保留原值。')

                    starters = {}
                    for skill, name in (('79', 'G-1科罗纳'), ('247', '电能转换')):
                        rank = skills.get(skill, 0)
                        if type(rank) is not int or not 0 <= rank <= 255:
                            record(f'{name}的旧付费等级无法确认，保留原值。')
                        elif rank:
                            starters[skill] = rank
                    free_entries = [root + f'."{skill}"' for skill, rank in starters.items() if rank == 1]
                    if not remove and not starters:
                        return
                    if active:
                        if type(state.get('talent_skill_version')) is not int or state['talent_skill_version'] < 6:
                            raise ValueError('旧技能政策尚未转换，保留原有等级和SP。')
                        points = state.get('skill_points')
                        balance = (points[page] if isinstance(points, list) and page < len(points) else
                                   points.get(str(page)) if isinstance(points, dict) else None)
                        if type(balance) is not int or not 0 <= balance <= 65535:
                            raise ValueError('技能点余额缺失或超出范围，保留该页等级与余额。')
                        if starters:
                            expected = unspent.get(str(character), [None, None])[page]
                            gap = expected - balance - refund if type(expected) is int else None
                            if gap is not None and 0 <= gap <= len(starters):
                                refund += gap
                                remove.extend(free_entries)
                            else:
                                record(f'第{page + 1}页的G-1科罗纳或电能转换首级付费无法由原有技能点确认，保留该项。')
                        if balance + refund > 65535:
                            raise ValueError('技能点返还后超出上限，保留该页等级与余额。')
                        point_path = f'[{page}]' if isinstance(points, list) else f'."{page}"'
                        patches = [('$.skill_points' + point_path, balance + refund)] if refund else []
                    else:
                        remove.extend(free_entries)
                        patches, refund = [], 0
                    before, = connection.execute('SELECT state FROM characters WHERE id=?', (character,)).fetchone()
                    if patch_state(connection, character, before, patches, remove=remove):
                        return {'character_id': character, 'repair': step, 'configuration': prefix,
                                'page': page, 'refunded_sp': refund}
                changed = attempt(connection, pending, step, character, repair)
                if changed:
                    changes.append(changed)
    return {'changes': changes, 'pending': pending}


def consolidate_female_g_series(connection):
    """Registered Mechanic rank retirements; only the explicit offline stage calls this."""
    changes, pending = [], []
    fields = {row[1] for row in connection.execute('PRAGMA table_info(characters)')}
    if not {'id', 'profession', 'state'} <= fields:
        return {'changes': [], 'pending': [{'repair': 'female-g-series', 'reason': '缺少职业或技能存档字段，未处理女机械师技能点。'}]}
    for character, profession, initial in active_characters(connection, 'id,profession,state'):
        if str(profession) != '5':
            continue
        try:
            state = json.loads(initial)
            scopes = [('', state, True)]
            saved = state.get('advancement_skill_builds')
            if isinstance(saved, dict):
                scopes += [('$.advancement_skill_builds.' + json.dumps(str(key)), value, False)
                           for key, value in saved.items()]
            legacy = state.get('legacy_advancement_skill_build')
            if legacy is not None:
                scopes.append(('$.legacy_advancement_skill_build', legacy, False))
        except Exception as error:
            pending.append({'character_id': character, 'repair': 'female-g-series', 'reason': str(error)})
            continue
        for prefix, build, active in scopes:
            if not isinstance(build, dict) or 'learned_skills' not in build:
                continue
            learned = build['learned_skills']
            if learned is None:
                continue
            if isinstance(learned, list):
                pages = [(index, value, '[' + str(index) + ']') for index, value in enumerate(learned[:2])]
            elif isinstance(learned, dict):
                pages = [(int(key), value, '.' + json.dumps(str(key))) for key, value in learned.items() if str(key) in ('0', '1')]
            else:
                pending.append({'character_id': character, 'repair': 'female-g-series', 'reason': '技能页无法读取，保留该配置。'})
                continue
            for page, skills, page_path in pages:
                def repair():
                    if skills is None:
                        return
                    if not isinstance(skills, dict):
                        raise ValueError('技能页格式不支持，保留该页。')
                    patches, refund = [], 0
                    for skill, cost, cap in (('80', 1, 1), ('81', 2, 1), ('247', 1, 1), ('263', 2, 0)):
                        rank = skills.get(skill, 0)
                        if type(rank) is not int or not 0 <= rank <= 255:
                            raise ValueError('技能已学等级无法确认，保留该页。')
                        if rank > cap:
                            patches.append(((prefix or '$') + '.learned_skills' + page_path + '.' + json.dumps(skill), cap))
                            refund += (rank - cap) * cost
                    if not patches:
                        return
                    # The existing native v6 update runs before this stage.
                    # Earlier prices are handled by that original update.
                    if type(state.get('talent_skill_version')) is not int or state['talent_skill_version'] < 6:
                        raise ValueError('旧技能配置尚未校正，保留该页等级，完成校正后重试。')
                    if active:
                        points = state.get('skill_points')
                        balance = (points[page] if isinstance(points, list) and page < len(points) else
                                   points.get(str(page)) if isinstance(points, dict) else None)
                        if type(balance) is not int or not 0 <= balance <= 65535 - refund:
                            raise ValueError('技能点余额缺失或超出范围，保留该页等级与余额。')
                        point_path = '[' + str(page) + ']' if isinstance(points, list) else '.' + json.dumps(str(page))
                        patches.append(('$.skill_points' + point_path, balance + refund))
                    before, = connection.execute('SELECT state FROM characters WHERE id=?', (character,)).fetchone()
                    patch_state(connection, character, before, patches)
                    return {'character_id': character, 'repair': 'female-g-series',
                            'configuration': prefix or 'active', 'page': page,
                            'refunded_sp': refund if active else 0}
                changed = attempt(connection, pending, 'female-g-series', character, repair)
                if changed:
                    changes.append(changed)
    return {'changes': changes, 'pending': pending}


def active_characters(connection, columns='id,state'):
    fields = {row[1] for row in connection.execute('PRAGMA table_info(characters)')}
    where = ' WHERE deleted_at IS NULL' if 'deleted_at' in fields else ''
    return connection.execute('SELECT ' + columns + ' FROM characters' + where).fetchall()


def attempt(connection, pending, step, owner, action):
    """Keep each successful update; roll back only the failing unit."""
    connection.execute('SAVEPOINT save_update')
    try:
        result = action()
        connection.execute('RELEASE save_update')
        return result
    except Exception as error:
        connection.execute('ROLLBACK TO save_update')
        connection.execute('RELEASE save_update')
        pending.append({'character_id': owner, 'repair': step, 'reason': str(error)})
        return None


def patch_state(connection, character, before, patches, remove=()):
    if not patches and not remove:
        return False
    after = before.decode('utf-8-sig') if isinstance(before, bytes) else before
    for path, value in patches:
        after, = connection.execute('SELECT json_set(?, ?, json(?))',
            (after, path, json.dumps(value, ensure_ascii=False, allow_nan=False))).fetchone()
    for path in remove:
        after, = connection.execute('SELECT json_remove(?, ?)', (after, path)).fetchone()
    return update_state(connection, character, before, after)


def update_state(connection, character, before, after):
    if isinstance(before, bytes) and isinstance(after, str):
        after = after.encode('utf-8')
    if after == before:
        return False
    if connection.execute('UPDATE characters SET state=? WHERE id=? AND state IS ?',
                          (after, character, before)).rowcount != 1:
        raise RuntimeError('角色前值已变化，本项保留原值。')
    return True


def normalize_save_identity(connection, tables, identity, pending=None):
    changes = []
    pending = [] if pending is None else pending
    columns = [('characters', 'config_version'), ('character_world', 'config_version'),
               ('character_quests', 'config_version'), ('character_events', 'config_version'),
               ('character_map_clears', 'source_version'), ('character_quest_rewards', 'source_version')]
    for table, column in columns:
        if table not in tables:
            continue
        fields = {row[1] for row in connection.execute('PRAGMA table_info(' + table + ')')}
        if column not in fields:
            continue
        for rowid, before in connection.execute(
                f'SELECT rowid,{column} FROM {table} WHERE {column} IS NOT ?', (identity,)).fetchall():
            def repair():
                updated = connection.execute(f'UPDATE {table} SET {column}=? WHERE rowid=? AND {column} IS ?',
                                             (identity, rowid, before))
                if updated.rowcount != 1:
                    raise RuntimeError('存档身份前值已变化，本项保留原值。')
                return {'table': table, 'rowid': rowid, 'field': column, 'before': before, 'after': identity}
            changed = attempt(connection, pending, 'save-identity:' + table, rowid, repair)
            if changed:
                changes.append(changed)
    return changes


def backfill_birth(connection, tables, pending=None):
    if 'characters' not in tables:
        return []
    if 'character_birth' not in tables:
        # This table belongs to this registered update, not a global schema walk.
        connection.execute("CREATE TABLE character_birth(character_id BIGINT PRIMARY KEY REFERENCES characters(id),"
                           "stage SMALLINT NOT NULL CHECK(stage BETWEEN 0 AND 3),"
                           "dungeon BIGINT NOT NULL DEFAULT 0 CHECK(dungeon>=0),"
                           "updated_at TIMESTAMP NOT NULL DEFAULT (CAST((julianday('now') - 2440587.5) * 86400000000 AS INTEGER)))")
    changes = []
    pending = [] if pending is None else pending
    rows = connection.execute('SELECT c.id FROM characters c LEFT JOIN character_birth b '
                              'ON b.character_id=c.id WHERE b.character_id IS NULL').fetchall()
    for (character,) in rows:
        def repair():
            connection.execute('INSERT INTO character_birth(character_id,stage) VALUES(?,3)', (character,))
            return {'table': 'character_birth', 'character_id': character, 'before': None, 'stage': 3}
        changed = attempt(connection, pending, 'birth', character, repair)
        if changed:
            changes.append(changed)
    return changes


def field(row, name, fallback=None):
    return next((value for key, value in row.items() if key.lower() == name.lower()), fallback)


def field_name(row, name):
    return next((key for key in row if key.lower() == name.lower()), name)


def repair_old_cash_items(connection):
    changes, pending = [], []
    children = (590722922, 590722923, 590722926, 590722927, 590722928, 590722929)
    for character, before in active_characters(connection):
        try:
            text = before.decode('utf-8-sig') if isinstance(before, bytes) else before
            # Go's nil item slice is JSON null. json_each emits one scalar row for it.
            rows = connection.execute("""SELECT value FROM json_each(?, '$.inventory.items')
                WHERE type != 'null' OR key IS NOT NULL""", (text,)).fetchall()
            parsed = [(raw, json.loads(raw)) for (raw,) in rows]
            coin = sum(field(row, 'Amount', 0) for _, row in parsed if field(row, 'Template') == 1)
            packages = sum(field(row, 'Amount', 0) for _, row in parsed if field(row, 'Template') == 590722921)
            needs_expiry = any(field(row, 'Template') in children and not field(row, 'expire_time', 0) for _, row in parsed)
            if not coin and not packages and not needs_expiry:
                continue
            balance, = connection.execute("SELECT coalesce(json_extract(?,'$.inventory.coin'),0)", (before,)).fetchone()
            if not 0 <= coin <= 0xffffffff or not 0 <= packages <= 0xffffffff or balance + coin > 0xffffffff:
                raise ValueError('旧商城数量或硬币余额溢出，保留原物品。')
            for _, row in parsed:
                if field(row, 'Template') in (1, 590722921) and any(
                        key.lower() not in ('slot', 'template', 'amount', 'expire_time') for key in row):
                    raise ValueError('旧商城占位物品有未知实例字段，保留待核对。')
            kept = [(raw, row) for raw, row in parsed if field(row, 'Template') not in (1, 590722921)]
            occupied = {field(row, 'slot') for _, row in kept}
            free = [slot for slot in range(65, 121) if slot not in occupied]
            if packages and len(free) < len(children):
                raise ValueError('旧礼包展开需要6个空格，原礼包保留，整理后重试。')
            result = []
            for raw, row in kept:
                if field(row, 'Template') in children and not field(row, 'expire_time', 0):
                    raw, = connection.execute('SELECT json_set(?, ?, ?)',
                        (raw, '$.' + field_name(row, 'expire_time'), 0x7fffffff)).fetchone()
                result.append(raw)
            if packages:
                result.extend(json.dumps({'slot': slot, 'Template': template, 'Amount': packages,
                                           'expire_time': 0x7fffffff}) for slot, template in zip(free, children))
            array = '[' + ','.join(result) + ']'
            after, = connection.execute("SELECT json_set(?, '$.inventory.items', json(?), '$.inventory.coin', ?)",
                                         (before, array, balance + coin)).fetchone()
            if isinstance(before, bytes) and isinstance(after, str):
                after = after.encode('utf-8')
            if connection.execute('UPDATE characters SET state=? WHERE id=? AND state=?',
                                  (after, character, before)).rowcount != 1:
                raise RuntimeError('旧商城物品前值已变化，未提交。')
            changes.append({'table': 'characters', 'character_id': character, 'repair': 'legacy-cash-items',
                            'coins': coin, 'packages': packages})
        except Exception as error:
            pending.append({'character_id': character, 'repair': 'legacy-cash-items', 'reason': str(error)})
    return changes, pending
