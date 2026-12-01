"""Run the shipped Python CLI and real helper against an isolated save copy.

The live save is opened read-only. Script.pvf is read in place, never copied.
Only the temporary game's SQLite database can be upgraded or restored.
"""
from contextlib import closing
import hashlib
import json
from pathlib import Path
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import unittest

from backups import connect, storage_path

HERE = Path(__file__).resolve().parent
PROJECT = HERE.parents[1]


class NativePipeline(unittest.TestCase):
    def test_actual_cli_mixed_storage_bad_role_repeat_and_recovery(self):
        with tempfile.TemporaryDirectory(prefix='115us-real-helper-') as temporary:
            root = Path(temporary).resolve()
            self.assertNotEqual(root, PROJECT)
            module = root / 'Server/server/work/dfo-lan'
            live = storage_path(PROJECT)
            database = module / 'runtime/storage/fixture.sqlite3'
            database.parent.mkdir(parents=True)
            with closing(connect(live)) as original, closing(sqlite3.connect(database)) as copied:
                original.backup(copied)
            (database.parent / 'local.json').write_text(json.dumps(
                {'driver': 'sqlite', 'sqlite_path': 'fixture.sqlite3'}), encoding='utf-8')
            (root / 'DFO.exe').touch()
            for relative in ('configs/inventory.current37.json', 'configs/equipment-wear.current35.json',
                             'configs/pvf-box-policy.json', 'internal/inventory/monster_companions.generated.json'):
                target = module / relative
                target.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(PROJECT / 'Server/server/work/dfo-lan' / relative, target)
            (module / 'configs/pvf-default.json').write_text(json.dumps(
                {'environment': {'DFO_PVF_ARCHIVE': str(PROJECT / 'Script.pvf')}}), encoding='utf-8')
            with closing(sqlite3.connect(database)) as db:
                db.row_factory = sqlite3.Row
                template = dict(db.execute('SELECT * FROM characters WHERE deleted_at IS NULL LIMIT 1').fetchone())
                first = db.execute('SELECT max(id)+100 FROM characters').fetchone()[0]
                wire = db.execute('SELECT max(wire_id)+100 FROM characters WHERE account_id=?',
                                  (template['account_id'],)).fetchone()[0]
                state = json.loads(template['state'])
                state['attributes'] = None
                state['inventory'] = {'version': 'ordinary-bag-v1', 'gold': 555, 'items': [],
                    'equipment': [{'slot': 9, 'template': 63501}], 'worn': [], 'special_equipment': {}}
                state['future_skill_pages'] = [1, 2, 3, 4]
                raw = json.dumps(state)[:-1] + ',"future_decimal":0.1234567890123456789012345}'
                db.execute('PRAGMA ignore_check_constraints=ON')
                for offset, payload in enumerate((b'{bad legacy json', raw.encode(), raw)):
                    row = dict(template, id=first + offset, wire_id=wire + offset,
                               name='__save_tool_fixture_%d' % offset, state=payload)
                    db.execute('INSERT INTO characters(' + ','.join(row) + ') VALUES(' +
                               ','.join('?' for _ in row) + ')', tuple(row.values()))
                db.commit()

            def cli(operation, *extra):
                completed = subprocess.run([sys.executable, '-X', 'utf8', '-B', str(HERE / 'upgrade.py'),
                    operation, '--root', str(root), '--no-settings', *extra],
                    capture_output=True, text=True, encoding='utf-8', timeout=240)
                self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)
                events = [json.loads(line) for line in completed.stdout.splitlines()]
                return events[-1]

            result = cli('correct')
            self.assertEqual(result['status'], 'updated')
            text = Path(result['report_path']).read_text(encoding='utf-8-sig')
            self.assertIn('宠物装备', text)
            self.assertNotIn('rule_checksum', text)
            original_bytes = (root / '存档备份/原始存档.sqlite3').read_bytes()
            first_output = {}
            with closing(connect(database)) as db:
                self.assertEqual(db.execute('SELECT state FROM characters WHERE id=?', (first,)).fetchone()[0], b'{bad legacy json')
                for number in (first + 1, first + 2):
                    value = db.execute('SELECT state FROM characters WHERE id=?', (number,)).fetchone()[0]
                    first_output[number] = value
                    repaired = json.loads(value)
                    self.assertTrue(repaired['attributes'])
                    self.assertEqual(repaired['level'], state['level'])
                    self.assertEqual(repaired['experience'], state['experience'])
                    self.assertEqual(repaired['inventory']['gold'], 555)
                    self.assertEqual(repaired['future_skill_pages'], [1, 2, 3, 4])
                    self.assertIn('0.1234567890123456789012345', value.decode() if isinstance(value, bytes) else value)
                    pet = repaired['inventory']['special_equipment']['7']
                    self.assertEqual([(row['template'], row['slot']) for row in pet], [(63501, 320)])
            with closing(connect(database)) as live:
                version = live.execute('PRAGMA data_version').fetchone()[0]
                self.assertEqual(cli('correct')['status'], 'verified')
                self.assertEqual(live.execute('PRAGMA data_version').fetchone()[0], version)
            with closing(connect(database)) as db:
                for number, value in first_output.items():
                    self.assertEqual(db.execute('SELECT state FROM characters WHERE id=?', (number,)).fetchone()[0], value)
            self.assertEqual(cli('list')['backups'], [{'id':'original'}])
            cli('restore')
            with closing(connect(database)) as db:
                self.assertEqual(db.execute('SELECT state FROM characters WHERE id=?', (first + 1,)).fetchone()[0], raw.encode())
            self.assertEqual((root / '存档备份/原始存档.sqlite3').read_bytes(), original_bytes)
            self.assertEqual({p.name for p in (root / '存档备份').iterdir()}, {'原始存档.sqlite3','处理记录.txt'})
            # An unrelated local rule file is bad: pet placement still runs.
            (module / 'configs/pvf-box-policy.json').write_text('{invalid', encoding='utf-8')
            with closing(connect(database, writable=True)) as db:
                db.execute('UPDATE characters SET state=? WHERE id=?', (raw.encode(), first + 1))
                db.execute('INSERT OR IGNORE INTO character_events(character_id,event_key,config_version,model,outcome) VALUES(?,?,?,?,?)',
                           (first + 1, 'offline-inventory:pet-equipment:' + hashlib.sha256(raw.encode()).hexdigest(),
                            template['config_version'], 'offline-inventory-v1', b'{"relocated":true}'))
                db.commit()
            partial = cli('correct')
            text = Path(partial['report_path']).read_text(encoding='utf-8-sig')
            self.assertIn('礼盒奖励',text)
            with closing(connect(database)) as db:
                repaired = json.loads(db.execute('SELECT state FROM characters WHERE id=?',(first+1,)).fetchone()[0])
                self.assertEqual(repaired['inventory']['special_equipment']['7'][0]['template'],63501)
            self.assertEqual((root / '存档备份/原始存档.sqlite3').read_bytes(),original_bytes)
            self.assertEqual({p.name for p in (root / '存档备份').iterdir()}, {'原始存档.sqlite3','处理记录.txt'})



if __name__ == '__main__':
    unittest.main()
