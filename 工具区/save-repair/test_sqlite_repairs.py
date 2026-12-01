import json
from pathlib import Path
import sqlite3
import tempfile
import unittest

from lease import repair_lease
from sqlite_repairs import backfill_birth, normalize_save_identity, repair_old_cash_items


class OfflineRepairs(unittest.TestCase):
    def setUp(self):
        self.db = sqlite3.connect(':memory:')
        self.addCleanup(self.db.close)
        self.db.executescript('''
            CREATE TABLE characters(id INTEGER PRIMARY KEY,state TEXT,deleted_at TEXT,config_version TEXT);
            CREATE TABLE character_birth(character_id INTEGER PRIMARY KEY,stage INTEGER,dungeon INTEGER DEFAULT 0);
            CREATE TABLE character_world(character_id INTEGER PRIMARY KEY,config_version TEXT,position TEXT);
        ''')

    def put(self, number, state):
        self.db.execute('INSERT INTO characters(id,state,config_version) VALUES(?,?,?)',
                        (number, json.dumps(state, ensure_ascii=False), 'old-source'))

    def state(self, number):
        return json.loads(self.db.execute('SELECT state FROM characters WHERE id=?', (number,)).fetchone()[0])

    def test_cash_identity_birth_preserve_and_repeat(self):
        self.put(1, {'private': {'large': 9007199254740993}, 'inventory': {'version': 'ordinary-bag-v1',
            'gold': 777777, 'coin': 12, 'items': [
                {'slot': 65, 'Template': 1, 'Amount': 7},
                {'slot': 66, 'Template': 590722921, 'Amount': 2},
                {'slot': 67, 'Template': 590722922, 'Amount': 3, 'private': {'large': 9007199254740993}},
                {'slot': 121, 'Template': 999, 'Amount': 50, 'private': 'keep'}]}})
        self.put(2, {'level': 115, 'awakening': 3, 'unrelated': [1, 2, 3]})
        self.db.execute('INSERT INTO character_birth(character_id,stage) VALUES(1,1)')
        self.db.execute('INSERT INTO character_world VALUES(?,?,?)', (1, 'old-world', '{"town":1,"private":8}'))
        changes, pending = repair_old_cash_items(self.db)
        self.assertEqual(len(changes), 1)
        self.assertFalse(pending)
        state = self.state(1)
        self.assertEqual(state['private']['large'], 9007199254740993)
        bag = state['inventory']
        self.assertEqual((bag['gold'], bag['coin']), (777777, 19))
        self.assertEqual(len(bag['items']), 8)
        self.assertEqual(bag['items'][0]['private']['large'], 9007199254740993)
        self.assertEqual(bag['items'][1]['private'], 'keep')
        self.assertEqual(repair_old_cash_items(self.db), ([], []))
        tables = {'characters', 'character_world', 'character_birth'}
        self.assertEqual(len(normalize_save_identity(self.db, tables, 'f' * 64)), 3)
        self.assertFalse(normalize_save_identity(self.db, tables, 'f' * 64))
        self.assertEqual(len(backfill_birth(self.db, tables)), 1)
        self.assertEqual(self.db.execute('SELECT stage FROM character_birth WHERE character_id=1').fetchone()[0], 1)
        self.assertFalse(backfill_birth(self.db, tables))
        self.assertEqual(self.state(2), {'level': 115, 'awakening': 3, 'unrelated': [1, 2, 3]})

    def test_full_and_overflow_leave_items_for_retry(self):
        stacks = [{'slot': slot, 'Template': 999, 'Amount': 1} for slot in range(65, 121)]
        self.put(1, {'inventory': {'items': stacks + [{'slot': 64, 'Template': 590722921, 'Amount': 1}]}})
        self.put(2, {'inventory': {'coin': 0xffffffff, 'items': [{'slot': 65, 'Template': 1, 'Amount': 1}]}})
        before = [self.state(1), self.state(2)]
        changes, pending = repair_old_cash_items(self.db)
        self.assertFalse(changes)
        self.assertEqual(len(pending), 2)
        self.assertEqual(before, [self.state(1), self.state(2)])
        fixed = before[0]
        fixed['inventory']['items'] = fixed['inventory']['items'][6:]
        self.db.execute('UPDATE characters SET state=? WHERE id=1', (json.dumps(fixed),))
        changes, pending = repair_old_cash_items(self.db)
        self.assertEqual(len(changes), 1)
        self.assertEqual(len(pending), 1)

    def test_sql_changes_roll_back_as_one_batch(self):
        self.put(1, {'inventory': {'coin': 5, 'items': [{'slot': 65, 'Template': 1, 'Amount': 3}]}})
        self.db.commit()
        before = self.state(1)
        self.db.execute('BEGIN IMMEDIATE')
        repair_old_cash_items(self.db)
        self.db.rollback()
        self.assertEqual(self.state(1), before)

    def test_busy_lease_keeps_existing_owner(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            settings = root / 'Server/server/work/dfo-lan/runtime/storage/local.json'
            settings.parent.mkdir(parents=True)
            database = settings.parent / 'fixture.sqlite'
            database.touch()
            settings.write_text(json.dumps({'driver': 'sqlite', 'sqlite_path': str(database)}), encoding='utf-8')
            guard = Path(str(database) + '.admin-guard')
            with repair_lease(root):
                owner = guard.read_text()
                with self.assertRaises(RuntimeError):
                    with repair_lease(root):
                        self.fail('second repair acquired an owned lease')
                self.assertEqual(guard.read_text(), owner)
            self.assertFalse(guard.exists())


if __name__ == '__main__':
    unittest.main()
