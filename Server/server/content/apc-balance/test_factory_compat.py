import unittest
import factory_compat as compat


class FactoryCompatibilityTests(unittest.TestCase):
    def test_native_ragged_map_line_and_idempotent_restore(self):
        text='[ai character]\r\n\t100023 214 266 0\r\n[monster]\r\n[normal]\r\n\t0 0 100022 514 309 0\r\n[monster]\r\n[boss]\r\n\t0 0\r\n[/ai character]\r\n'
        plan={'path':'map/test.map','kind':'map','edits':[['0:0',[214,266,0],100023,29895],['0:1',[514,309,0],100022,29896]]}
        changed=compat.project(text,plan)
        self.assertIn('0 0 29896 514 309 0',changed)
        self.assertEqual(compat.mask(text,plan),compat.mask(changed,plan))
        self.assertEqual(changed,compat.project(changed,plan))
        self.assertEqual(text,compat.project(changed,plan,True))

    def test_another_template_or_coordinates_are_not_overwritten(self):
        text='[ai character]\n100023 214 266 0\n[/ai character]\n'
        plan={'path':'test','kind':'map','edits':[['0:0',[214,266,0],100023,29895]]}
        with self.assertRaises(ValueError):compat.project(text.replace('214','215'),plan)
        with self.assertRaises(ValueError):compat.project(text.replace('100023','100024'),plan)


if __name__=='__main__':unittest.main()
