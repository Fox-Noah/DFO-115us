import json
from pathlib import Path
import re
import unittest
from growth import render
from precision import polish
from integer_effects import appendage_source, whole


class EffectPresentation(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.design=json.loads((Path(__file__).parent/'design.json').read_text('utf-8'))
        cls.options=list(render(cls.design))

    def test_all_effect_prose_uses_half_points(self):
        for ident, family, level, body, desc, _ in self.options:
            for token in re.findall(r'[-+]?\d+\.\d+', desc):
                self.assertEqual(float(token)*2, round(float(token)*2), (ident, family, level, token))

    def test_native_rule_values_match_displayed_critical_bonus(self):
        for ident, family, level, body, desc, _ in self.options:
            if family!='gbf_critical_domain':continue
            rule=self.design['native_rules']['critical_domain_l'+str(level)]
            self.assertIn('[appendage]\n\t'+str(rule['id'])+'\n',body)
            self.assertEqual(float(re.search(r'\+([\d.]+)%',desc)[1]),rule['amount'])

    def test_skill_cooldown_prose_matches_effect_not_old_integer_rounding(self):
        for ident, family, level, body, desc, _ in self.options:
            if not family.startswith(('flow_', 'charge_')):continue
            amount=re.search(r'\[skill index cooltime reduce rate\]\s+[^\r\n]+\s+\d+\s+([\d.]+)',body)
            self.assertEqual(float(amount[1]),float(re.search(r'冷却时间 -([\d.]+)%',desc)[1]),ident)

    def test_units_and_non_effect_identifiers(self):
        body='[time]\n\t200\t1\t0\n[cooltime]\n\t2929\n[appendage]\n\t82031\n[move speed]\n\t171\n[skill index attack data rate]\n\tknight\n\t4\t6.643\n[/skill index attack data rate]\n'
        actual,desc=polish(body,'移动速度 +17.1%\n攻击力 +6.643%\n冷却2.929秒')
        self.assertIn('[time]\n\t200\t1\t0\n',actual)
        self.assertIn('[appendage]\n\t82031\n',actual)
        self.assertIn('[cooltime]\n\t3000\n',actual)
        self.assertIn('[move speed]\n\t170\n',actual)
        self.assertIn('knight\n\t4\t7\n',actual)
        self.assertEqual(desc,'移动速度 +17%\n攻击力 +7%\n冷却3秒')
        self.assertEqual(polish(actual,desc),(actual,desc))

    def test_kamui_offense_rounds_but_hp_does_not(self):
        row=next(v for v in self.options if v[0]==28370)
        self.assertIn('[stat by condition]\n\tdark attack\n\t+\n\t12\n',row[3])
        self.assertIn('[stat by condition]\n\thp max\n\t%\n\t11.5\n',row[3])
        self.assertEqual(row[4],'暗属性强化 +12\n最大生命值 +11.5%')

    def test_critical_chance_and_cooldown_remain_fractional(self):
        row=next(v for v in self.options if v[0]==28535)
        self.assertIn('physical critical hit rate\n\t+\n\t5.5\n',row[3])
        self.assertIn('add increase critical damage\n\t%\n\t6\n',row[3])
        self.assertEqual(row[4],'物理、魔法暴击率 +5.5%\n暴击伤害 +6%')
        source='[skill data up]\n\tknight\n\t82031\n\t[all]\n\t[level info]\n\t3\n\t+\n\t6.5\n[/skill data up]\n'
        actual,desc=polish(source,'范围 +6.5%\n冷却时间 -5.5%')
        self.assertEqual(actual,source)
        self.assertEqual(desc,'范围 +6.5%\n冷却时间 -5.5%')

    def test_element_appendage_preserves_float_channel_and_flags(self):
        source='#PVF_File\n[type]\n\tchange status\n[duration]\n\t650\n[string data]\n\t`dark attack`\n[/string data]\n[int data]\n\t0\n[/int data]\n[float data]\n\t22.5\n[/float data]\n'
        after=appendage_source(source)
        self.assertEqual(after,source.replace('22.5','23.0'))
        self.assertEqual(appendage_source(after),after)
        self.assertEqual(whole('13.5'),14)
        self.assertEqual(whole('-13.5'),-14)

    def test_progression_preserves_integer_stage_totals_and_original_cap(self):
        row=next(v for v in self.options if v[0]==28581)
        values=list(map(float,re.findall(r'\[stat by condition\]\s+fire attack\s+\+\s+([\d.]+)',row[3])))
        self.assertEqual(values,[2,3,5,6,8,9,11,12,14,15])
        self.assertEqual(row[4],'每经过10秒，逐步提高所有属性强化\n100秒后达到最大效果，所有属性强化 +15')

    def test_hp_mp_maximum_description_matches_integer_appendage(self):
        entries={v['id']:v for v in self.design['appendages'].values()}
        for ident,family,level,body,desc,_ in self.options:
            if family not in ('low_hp','high_hp','low_mp','gbf_resource_overflow'):continue
            values=[]
            for apd in map(int,re.findall(r'\[appendage\]\s+(\d+)',body)):
                source=entries[apd]['source']
                value=int(re.search(r'\[int data\]\s+(\d+)',source)[1]);values.append(value)
            maximum=float(re.search(r'伤害提高([\d.]+)%',desc)[1])
            self.assertEqual(maximum,max(values),(ident,family,level))


if __name__=='__main__':unittest.main()
