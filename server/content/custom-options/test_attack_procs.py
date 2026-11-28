"""Exercise the authored native attack-object data, not a substitute damage formula."""
from pathlib import Path
import json
import re
import unittest

import attack_procs as proc
from growth import render
from skill_catalog import read, SCRIPT


class AttackProcs(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.source = json.loads(read(Path(__file__).with_name('design.json')))
        cls.design = proc.revise_design(cls.source)
        cls.rows = [row for row in render(cls.design) if row[1] in proc.FAMILIES]

    def test_stable_identity_and_non_attack_content(self):
        self.assertTrue(proc.revise_design(self.design) == self.design, 'attack recipes must be idempotent')
        for family, spec in self.source['growth']['families'].items():
            self.assertEqual(self.design['growth']['families'][family]['ids'], spec['ids'], family)
            if family not in proc.FAMILIES:
                self.assertEqual(self.design['growth']['families'][family], spec, family)
        for before, after in zip(self.source['definitions'], self.design['definitions']):
            if before['family'] not in proc.FAMILIES:
                self.assertEqual(before, after, before['family'])

    def test_one_trigger_sends_the_actual_volley(self):
        self.assertEqual(len(self.rows), 30)
        for ident, family, level, body, description, _ in self.rows:
            blocks = list(proc.PO.finditer(body))
            self.assertEqual(len(blocks), proc.quantity(level), ident)
            self.assertEqual(body.count('[cooltime]'), 1, ident)
            self.assertEqual(body.count('[if]'), 1, ident)
            self.assertEqual(body.count('[then]'), 1, ident)
            self.assertEqual(body.count('[probability]'), 1 if family == 'sun_projectile' else 0, ident)
            for block in blocks:
                args = block[0].splitlines()[1].split()
                self.assertEqual(len(args), 6, ident)
                self.assertTrue(all(re.fullmatch(r'-?\d+', value) for value in args), ident)
                self.assertEqual(int(args[0]), proc.SUN_ID if family == 'sun_projectile' else proc.LIGHTNING_ID)
                self.assertEqual([int(args[index]) for index in (1, 3, 4, 5)],
                                 [0, 50, 55, 0] if family == 'sun_projectile' else [0, 0, 99, 0])
            self.assertIn(str(len(blocks)) + ('枚' if family == 'sun_projectile' else '道'), description, ident)
            self.assertIn('70%' if family == 'sun_projectile' else '88%', description, ident)

    def test_fireball_preserves_target_contract_and_explicit_damage(self):
        changes = proc.object_changes()
        obj = changes[proc.SUN_OBJ].decode('utf-8-sig')
        atk = changes[proc.SUN_ATK].decode('utf-8-sig')
        self.assertIn('[team]\n\t100', obj)
        self.assertIn(proc.SUN_ATK, obj)
        self.assertIn('passiveobject/actionobject/spc/_burnfire/action/body.act', obj)
        self.assertIn('[damage bonus new]\n\t70', atk)
        self.assertNotIn('[damage bonus]', atk)
        self.assertIn('[weapon damage apply]\n\t1', atk)
        self.assertIn('[attack enemy]\n\t1', atk)
        self.assertIn('[magic]', atk)
        self.assertEqual(read(SCRIPT / proc.SUN_ATK_SOURCE).replace('[damage bonus]\n\t-30',
                         '[damage bonus new]\n\t70'), atk)

    def test_lightning_damage_is_created_on_its_visible_frame(self):
        changes = proc.object_changes()
        obj = changes[proc.LIGHTNING_OBJ].decode('utf-8-sig')
        action = changes[proc.LIGHTNING_ACT].decode('utf-8-sig')
        self.assertIn(proc.LIGHTNING_ACT, obj)
        self.assertIn('[on end of animation]', obj)
        self.assertIn('[FRAME]\n\t3\t3', action)
        self.assertIn('[DO BEHAVIOR]\n\tME\n\t0', action)
        self.assertNotIn('[DELAY DO BEHAVIOR]', action)
        self.assertIn('[INDEX]\n\t9000043', action)
        self.assertEqual(action.count('[CREATE PASSIVEOBJECT]'), 1)
        self.assertNotIn('[team]', obj)

    def test_private_ids_are_registered_once_without_changing_existing_rows(self):
        changes = proc.object_changes()
        source = (SCRIPT / 'list/passiveobject.lst').read_bytes()
        result = changes.get('list/passiveobject.lst', source)
        self.assertTrue(result.startswith(source))
        rows = re.findall(r'(?m)^\s*(\d+)\s*\n\s*(\S+\.obj)', result.decode('utf-8-sig'))
        for ident, path in ((proc.SUN_ID, proc.SUN_OBJ), (proc.LIGHTNING_ID, proc.LIGHTNING_OBJ)):
            self.assertEqual([(int(key), value.lower()) for key, value in rows if int(key) == ident], [(ident, path)])


if __name__ == '__main__':
    unittest.main()
