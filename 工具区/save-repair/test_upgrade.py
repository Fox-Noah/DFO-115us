from contextlib import closing
import json
from pathlib import Path
import sqlite3
import tempfile
import unittest
from unittest import mock

from backups import connect, list_original, read_original, storage_path, original_backup
from normalize import repair_missing_attributes
from upgrade import restore, upgrade


class FixtureNative:
    fail = False
    pending = False
    alter_original = False

    def __init__(self, root, stage):
        self.root, self.stage = root, stage

    def metadata(self):
        return {'save_identity': 'f' * 64}

    def reference(self, connection):
        return {'roles': {str(number): {'attributes': {'[hp max]': 1000, '[mp max]': 500}}
                          for number, in connection.execute('SELECT id FROM characters')}}

    def repair(self):
        if self.fail:
            raise RuntimeError('injected worker failure')
        if self.alter_original:
            with closing(connect(storage_path(self.root), writable=True)) as db:
                db.execute("UPDATE characters SET state=json_set(state,'$.experience',999) WHERE id=1")
                db.commit()
        return {'status': 'partial' if self.pending else 'applied',
                'pending': [{'repair': 'fixture', 'reason': 'bag full'}] if self.pending else [],
                'applied': {}}


class UpgradeTests(unittest.TestCase):
    def setUp(self):
        FixtureNative.fail = FixtureNative.pending = FixtureNative.alter_original = False
        temporary = tempfile.TemporaryDirectory(prefix='115us-upgrade-test-')
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        module = self.root / 'Server/server/work/dfo-lan'
        settings = module / 'runtime/storage/local.json'
        settings.parent.mkdir(parents=True)
        self.database = settings.parent / 'fixture.sqlite'
        settings.write_text(json.dumps({'driver': 'sqlite', 'sqlite_path': 'fixture.sqlite'}), encoding='utf-8')
        (self.root / 'DFO.exe').touch()
        author = module / 'internal/inventory/monster_companions.generated.json'
        author.parent.mkdir(parents=True)
        author.write_text(json.dumps({'forms': [], 'hatchling': 65080}), encoding='utf-8')
        with closing(sqlite3.connect(self.database)) as db:
            db.executescript("""
                CREATE TABLE accounts(id INTEGER PRIMARY KEY,character_slots_bonus INTEGER);
                CREATE TABLE characters(id INTEGER PRIMARY KEY,account_id INTEGER,name TEXT,profession INTEGER,
                    state BLOB,config_version TEXT,deleted_at TEXT);
                CREATE TABLE character_events(character_id INTEGER,model TEXT,outcome BLOB,config_version TEXT);
                CREATE TABLE character_birth(character_id INTEGER PRIMARY KEY,stage INTEGER,dungeon INTEGER DEFAULT 0);
                CREATE TABLE private_future_table(id INTEGER PRIMARY KEY,data BLOB);
                INSERT INTO accounts VALUES(1,120);
                INSERT INTO private_future_table VALUES(1,x'000102FF');
            """)
            state = {'level': 14, 'experience': 98765, 'awakening': 2, 'attributes': None,
                     'inventory': {'version': 'ordinary-bag-v1', 'gold': 12345, 'items': []},
                     'future': {'integer': 9007199254740993}, 'skill_pages': [1, 2, 3, 4]}
            raw = (json.dumps(state)[:-1] + ',"future_decimal":0.1234567890123456789012345}').encode()
            db.execute("INSERT INTO characters VALUES(1,1,'fixture',0,?,'old',NULL)", (raw,))
            db.commit()
        self.before = self.raw()
        self.notify = lambda *args, **kwargs: None

    def raw(self, number=1):
        with closing(connect(self.database)) as db:
            return db.execute('SELECT state FROM characters WHERE id=?', (number,)).fetchone()[0]

    def run_upgrade(self):
        with mock.patch('runtime_stop.running_package_images', return_value=[]):
            return upgrade(self.root, native_factory=FixtureNative, notify=self.notify, settings=False)

    def test_blob_upgrade_scoped_fields_repeat_and_restore(self):
        result = self.run_upgrade()
        self.assertEqual(result['status'], 'updated')
        raw = self.raw()
        self.assertIsInstance(raw, bytes)
        state = json.loads(raw)
        self.assertEqual((state['level'], state['experience'], state['awakening']), (14, 98765, 2))
        self.assertTrue(state['attributes'])
        self.assertEqual(state['skill_pages'], [1, 2, 3, 4])
        self.assertIn(b'0.1234567890123456789012345', raw)
        self.assertEqual(state['future']['integer'], 9007199254740993)
        lines = []
        self.notify = lambda kind, **data: lines.append(data['line']) if kind == 'line' else None
        with closing(connect(self.database)) as live:
            version = live.execute('PRAGMA data_version').fetchone()[0]
            second = self.run_upgrade()
            self.assertEqual(second['status'], 'verified')
            self.assertEqual(live.execute('PRAGMA data_version').fetchone()[0], version)
        self.assertTrue(any('正在核对' in line for line in lines))
        self.assertFalse(any('跳过' in line or '写回' in line or '已处理' in line for line in lines))
        self.assertEqual(self.raw(), raw)
        self.assertEqual(second['attributes']['changes'], [])
        with closing(connect(self.database)) as db:
            self.assertEqual(db.execute('SELECT character_slots_bonus FROM accounts').fetchone()[0], 120)
            self.assertEqual(db.execute('SELECT data FROM private_future_table').fetchone()[0], bytes([0, 1, 2, 255]))
        self.assertEqual(list_original(self.root), [{'id': 'original'}])
        restore(self.root, self.notify)
        self.assertEqual(self.raw(), self.before)
        self.assertEqual({path.name for path in (self.root / '存档备份').iterdir()}, {'原始存档.sqlite3','处理记录.txt'})

    def test_text_and_blob_noop_do_not_encode_bytes(self):
        raw = self.before.replace(b'"attributes": null', b'"attributes": {"[hp max]": 777}')
        with closing(connect(self.database, writable=True)) as db:
            db.execute('UPDATE characters SET state=? WHERE id=1', (raw,))
            db.execute("INSERT INTO characters VALUES(2,1,'text',0,?,'old',NULL)", (raw.decode(),))
            db.commit()
        result = self.run_upgrade()
        self.assertEqual(result['status'], 'updated')
        self.assertEqual(self.raw(1), raw)
        self.assertEqual(self.raw(2), raw.decode())

    def test_bad_role_does_not_block_healthy_role_or_other_updates(self):
        with closing(connect(self.database, writable=True)) as db:
            db.execute("INSERT INTO characters VALUES(2,1,'bad',0,?,'old',NULL)", (b'{invalid json',))
            db.execute("INSERT INTO character_events VALUES(2,'system-awakening-v1',?,'old')", (b'bad receipt',))
            db.execute('UPDATE accounts SET character_slots_bonus=NULL')
            db.commit()
        result = self.run_upgrade()
        self.assertEqual(result['status'], 'updated')
        self.assertTrue(result['pending'])
        self.assertTrue(json.loads(self.raw())['attributes'])
        self.assertEqual(self.raw(2), b'{invalid json')
        with closing(connect(self.database)) as db:
            self.assertEqual(db.execute('SELECT character_slots_bonus FROM accounts').fetchone()[0], 76)
            self.assertGreater(db.execute('SELECT count(*) FROM character_unified_options').fetchone()[0], 0)
        self.assertTrue(read_original(self.root).is_file())

    def test_worker_failure_and_pending_still_output_successful_increments(self):
        for mode, expected_status in (('fail', 'updated'), ('pending', 'verified')):
            FixtureNative.fail = mode == 'fail'
            FixtureNative.pending = mode == 'pending'
            result = self.run_upgrade()
            self.assertEqual(result['status'], expected_status)
            self.assertTrue(result['pending'])
            self.assertTrue(read_original(self.root).is_file())
            self.assertTrue(json.loads(self.raw())['attributes'])

    def test_missing_optional_tables_and_old_column_are_local_updates(self):
        with closing(connect(self.database, writable=True)) as db:
            db.execute('DROP TABLE character_events')
            db.execute('DROP TABLE character_birth')
            db.execute('ALTER TABLE accounts DROP COLUMN character_slots_bonus')
            db.commit()
        result = self.run_upgrade()
        self.assertEqual(result['status'], 'updated')
        with closing(connect(self.database)) as db:
            self.assertEqual(db.execute('SELECT character_slots_bonus FROM accounts').fetchone()[0], 76)
            self.assertIsNone(db.execute("SELECT name FROM sqlite_master WHERE name='character_events'").fetchone())
            self.assertEqual(db.execute('SELECT stage FROM character_birth WHERE character_id=1').fetchone()[0], 3)

    def test_changed_original_keeps_latest_and_output(self):
        FixtureNative.alter_original = True
        result = self.run_upgrade()
        self.assertEqual(result['status'], 'not_applied')
        self.assertEqual(json.loads(self.raw())['experience'], 999)
        saved = read_original(self.root)
        with closing(connect(saved)) as db:
            self.assertEqual(json.loads(db.execute('SELECT state FROM characters WHERE id=1').fetchone()[0])['experience'], 98765)

    def test_occupied_store_still_generates_output(self):
        guard = Path(str(self.database) + '.admin-guard')
        guard.write_text('another owner')
        self.addCleanup(guard.unlink)
        result = self.run_upgrade()
        self.assertEqual(result['status'], 'not_applied')
        self.assertEqual(self.raw(), self.before)
        self.assertTrue(read_original(self.root).is_file())
        self.assertEqual(guard.read_text(), 'another owner')

    def test_corrupted_checkpoint_does_not_restore(self):
        result = self.run_upgrade()
        saved = read_original(self.root)
        with saved.open('r+b') as stream:
            stream.write(b'broken sqlite header')
        before = self.raw()
        with self.assertRaises(sqlite3.DatabaseError):
            restore(self.root, self.notify)
        self.assertEqual(self.raw(), before)

    def test_common_file_settings_use_real_writer_without_overwriting_choice(self):
        from client_defaults import load_defaults
        cfg = self.root / 'fixture.cfg'
        key, default = next(iter(load_defaults()['common'].items()))
        original = ('[DNF COMMON]\r\n%s=%d\r\n[PRIVATE]\r\nKEEP=1\r\n' % (key, default)).encode('ascii')
        cfg.write_bytes(original)
        with mock.patch('upgrade.recipient_config_paths', return_value=[cfg]), mock.patch('runtime_stop.running_package_images', return_value=[]):
            result = upgrade(self.root, native_factory=FixtureNative, notify=self.notify)
        self.assertEqual(result['status'], 'updated')
        self.assertIn(('[PRIVATE]\r\nKEEP=1\r\n').encode('ascii'), cfg.read_bytes())
        self.assertIn(('%s=%d' % (key, default)).encode('ascii'), cfg.read_bytes())
        self.assertEqual(len(result['settings']), 1)

    def test_single_original_never_overwritten_and_one_txt(self):
        self.run_upgrade()
        backup = read_original(self.root)
        first = backup.read_bytes()
        stamp = backup.stat().st_mtime_ns
        for _ in range(2):
            self.run_upgrade()
            restore(self.root, self.notify)
        self.assertEqual(backup.read_bytes(), first)
        self.assertEqual(backup.stat().st_mtime_ns, stamp)
        self.assertEqual({path.name for path in backup.parent.iterdir()}, {'原始存档.sqlite3','处理记录.txt'})
        text = (backup.parent / '处理记录.txt').read_text(encoding='utf-8-sig')
        self.assertEqual(text.count('时间：'), 1)
        self.assertNotIn('"event"', text)

    def test_existing_timestamp_backups_keep_earliest_and_remove_old_files(self):
        folder = self.root / '存档备份'
        folder.mkdir()
        names = ['20261106T100000_aaaaaaaaaaaa', '20261106T110000_bbbbbbbbbbbb']
        for name in names:
            with closing(connect(self.database)) as source, closing(sqlite3.connect(folder / (name + '.sqlite3'))) as destination:
                source.backup(destination)
                destination.execute('PRAGMA journal_mode=WAL')
            (folder / (name + '.json')).write_text('{}')
            (folder / (name + '.report.json')).write_text('{}')
            (folder / (name + '.sqlite3-wal')).touch()
            (folder / (name + '.sqlite3-shm')).write_bytes(b'old sidecar')
        first = (folder / (names[0] + '.sqlite3')).read_bytes()
        kept = original_backup(self.root)
        self.assertEqual(kept.read_bytes(), first)
        self.run_upgrade()
        restore(self.root, self.notify)
        self.assertEqual({path.name for path in folder.iterdir()}, {'原始存档.sqlite3','处理记录.txt'})
        self.assertEqual(kept.read_bytes(), first)


if __name__ == '__main__':
    unittest.main()
