import unittest
from offense_integers import normalize, amount_cells


class IntegerOffenseTests(unittest.TestCase):
    def test_unique_id_timing_and_nonoffensive_half_points_stay(self):
        text = ('[if]\n[cooltime]\n\t500\n[/if]\n[then]\n'
                '[unique stat by condition]\n\t17\n\tskill attack bonus rate\n\t%\n\t9.5\n'
                '[stat by condition]\n\thp max\n\t%\n\t11.5\n'
                '[equipment duration]\n\t12500\n[/then]\n')
        actual, changes = normalize(text)
        self.assertEqual(actual, text.replace('\t9.5\n', '\t10\n'))
        self.assertEqual(len(changes), 1)

    def test_native_percentage_points_and_negative_cost_are_distinct(self):
        text = ('[stat]\n\t`equipment physical attack`\n\t`%`\n\t0.5\n'
                '[stat]\n\t`all attack bonus rate`\n\t`%`\n\t0.3\n'
                '[skill index attack data rate]\n\t72\n\t-3.84\n'
                '[damage amplification multiplier]\n\t1.135\n')
        actual, _ = normalize(text)
        self.assertIn('\t1\n', actual); self.assertIn('\t0\n', actual)
        self.assertIn('\t-3.84\n', actual); self.assertIn('\t1.135\n', actual)

    def test_white_damage_keeps_its_type_selector(self):
        text = ('[add absolute damage]\n\t`dark`\n\t`%`\n\t5.5\n'
                '[add absolute damage buff]\n\t`all`\n\t`%`\n\t6.5\n')
        actual, changes = normalize(text)
        self.assertEqual(actual, text.replace('5.5', '6').replace('6.5', '7'))
        self.assertEqual(len(changes), 2)

    def test_weapon_endpoints_and_quoted_fake_tags_are_not_amounts(self):
        text = ('[name]\n\t`外观\n[stat]\nall attack bonus rate\n%\n9.5`\n'
                '[level linear ability]\n\t1\t100\n[equipment physical attack]\n'
                '\t8\t7\t1024.5\t900\n[/level linear ability]\n')
        self.assertEqual(normalize(text)[0], text)
        self.assertEqual(list(amount_cells(text)), [])

    def test_prose_binds_offense_and_keeps_hp_speed_costs(self):
        text = ('[basic explain]\n\t`技能攻击力增幅提高至2.5%%；增加20.5%%的物理攻击力；'
                '增加26.5%%的伤害；最大HP +11.5%%；攻击速度 +4.5%%；冷却0.1秒`\n')
        actual, _ = normalize(text)
        for value in ['提高至3%%', '增加21%%的物理攻击力', '增加27%%的伤害',
                      '最大HP +11.5%%', '攻击速度 +4.5%%', '冷却0.1秒']:
            self.assertIn(value, actual)
        self.assertEqual(normalize(actual)[0], actual)

    def test_known_old_description_uses_actual_final_damage(self):
        text = '[basic explain]\n\t`技能伤害 +9.5%%`\n'
        actual, _ = normalize(text, 100220717)
        self.assertEqual(actual, '[basic explain]\n\t`最终伤害 +33%%`\n')

    def test_stage_descriptions_do_not_inflate_a_nonuniform_cap(self):
        text = ('[basic explain]\n\t`攻击时， 附加17%%的伤害。\\n'
                '暴击攻击时， 额外增加5%%的暴击伤害， 效果持续100秒。`\n')
        actual, _ = normalize(text, 114020123)
        self.assertIn('攻击命中时', actual)
        self.assertIn('+4%%、 +8%%、 +11%%、 +15%%、 +19%%、 +23%%、 +26%%、 +30%%', actual)
        self.assertIn('效果持续100秒', actual)
        self.assertEqual(normalize(actual, 114020123)[0], actual)


if __name__ == '__main__': unittest.main()
