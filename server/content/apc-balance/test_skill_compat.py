import importlib.util
from pathlib import Path
import unittest

SPEC = importlib.util.spec_from_file_location('apc_skill_compat', Path(__file__).with_name('skill_compat.py'))
compat = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(compat)


class CompatibilityTests(unittest.TestCase):
    def setUp(self):
        self.text = '#PVF_File\r\n[minimum info]\r\n\t`测试APC`\r\n\t0 1 0 0 19 0\r\n[skill]\r\n\t58 18 175 0 // 9999 注释\r\n[/skill]\r\n[quick skill]\r\n\t5 -1 58 18\r\n[/quick skill]\r\n[custom skill level]\r\n\t58 18 1 40\r\n[/custom skill level]\r\n[attack damage rate]\r\n\t0.038\r\n'
        self.plan = {'path': 'test.aic', 'job': 0, 'edits': [['skill', 0, 0, 58, 18, 4], ['quick skill', 0, 1, 58, 18, 4], ['custom skill level', 0, 0, 58, 18, 4]]}

    def test_only_exact_rank_cells(self):
        changed = compat.project(self.text, self.plan)
        self.assertEqual(changed.count('58 4'), 3)
        self.assertEqual(compat.masked(self.text, self.plan), compat.masked(changed, self.plan))
        self.assertIn('175 0 // 9999 注释', changed)
        self.assertIn('5 -1', changed)
        self.assertIn('58 4 1 40', changed)
        self.assertIn('\t0.038\r\n', changed)

    def test_replay_and_restore(self):
        changed = compat.project(self.text, self.plan)
        self.assertEqual(changed, compat.project(changed, self.plan))
        self.assertEqual(self.text, compat.project(changed, self.plan, True))

    def test_identity_and_other_rank_are_not_overwritten(self):
        with self.assertRaises(ValueError):
            compat.project(self.text.replace('58 18', '59 18', 1), self.plan)
        with self.assertRaises(ValueError):
            compat.project(self.text.replace('58 18', '58 19', 1), self.plan)

    def test_other_evolution_preserved(self):
        updated = self.text.replace('0.038', '0.07')
        self.assertIn('0.07', compat.project(updated, self.plan))
        self.assertEqual(updated, compat.project(compat.project(updated, self.plan), self.plan, True))

    def test_pvp_order_does_not_set_dungeon_capacity(self):
        text = '[pvp]\n[level info]\n1 10\n[/level info]\n[/pvp]\n[dungeon]\n[level info]\n1 10 20 30\n[/level info]\n[/dungeon]\n'
        self.assertEqual(compat.pve_capacity(text), 3)
        self.assertIsNone(compat.pve_capacity('[pvp]\n[level info]\n1 10\n[/level info]\n[/pvp]\n'))
        self.assertEqual(compat.pve_capacity('[level info]\n2 10 20 30 40\n[/level info]\n'), 2)


if __name__ == '__main__':
    unittest.main()
