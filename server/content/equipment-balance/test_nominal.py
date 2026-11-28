import unittest
from nominal import collect,gain,proposal,immutable_text
from eligibility import restricted_purpose
from flat_features import correct
from repair_weapons import growth,elemental

class NominalTests(unittest.TestCase):
    def test_unexamined_growth_and_external_effects_are_not_zero(self):
        text='[level section ability]\n\t20\n[physical critical hit]\n\t100\n[/level section ability]\n[combat info]\n\t1\n[equipment awakening option]\n\t2\n'
        affixes,unknown=collect(text,True)
        self.assertEqual(gain(affixes),0)
        self.assertTrue({'level section ability','combat info','equipment awakening option'}<=set(unknown))
        self.assertIn('physical critical hit',collect('[physical critical hit]\n\t100\n',True)[1])
    def test_real_percent_axes_choose_one_attack_route_and_final_once(self):
        text='[level linear ability]\n\t1\t100\n[physical attack]\n\t1\t18\n[magical attack]\n\t1\t18\n[/level linear ability]\n[if]\n[time]\n\t500\t1\t500\n[stat change]\n\thp\n\t>\n\t%\n\t0\n[/if]\n[then]\n'
        for axis,value in [('physical attack',17),('magical attack',17),('equipment physical attack',18),('equipment magical attack',18),('separate attack',18),('all attack bonus rate',1)]:
            text+='[stat by condition]\n\t'+axis+'\n\t%\n\t'+str(value)+'\n'
        text+='[/then]\n'
        self.assertAlmostEqual(gain(collect(text,True)[0]),(1+18/250+.17)*1.18*1.01*100-100)
    def test_unmodelled_native_action_remains_unclosed(self):
        text='[if]\n[attack success]\n\t1\n[/if]\n[then]\n[HP reduction]\n\t20\n[/then]\n'
        self.assertIn('unmodelled action: HP reduction',collect(text,True)[1])
    def test_highest_element_is_one_full_time_extra_hit(self):
        def branch(element):
            return '[if]\n[attack success]\n\t1\n[compare stat]\n[compare target stat]\n\t`'+element+' attack`\n\t`maximum`\n[/compare stat]\n[/if]\n[then]\n[add absolute damage]\n\t`'+element+'`\n\t`%`\n\t12\n[/then]\n'
        text=''.join(branch(k) for k in ('fire','water','light','dark'))
        self.assertAlmostEqual(gain(collect(text,True)[0]),24)
        self.assertEqual(len(collect(text,True)[0]),4)
    def test_empty_growth_block_cannot_shadow_weapon_attacks(self):
        first='[level linear ability]\n\t1\t100\n[grade]\n\t1\t100\n[/level linear ability]\n'
        full='[level linear ability]\n\t1\t100\n[grade]\n\t1\t100\n[equipment physical attack]\n\t80\t60\t1000\t800\n[equipment magical attack]\n\t70\t50\t900\t700\n[separate attack]\n\t40\t20\t500\t300\n[/level linear ability]\n'
        tail='[icon]\n\tx.img\n\t3\n'
        result,added=growth(first+tail+full)
        self.assertEqual(result.count('[level linear ability]'),1)
        self.assertIn('[equipment physical attack]\n\t80\t60\t1000\t800',result)
        self.assertIn(tail,result);self.assertEqual(len(added),3)
        self.assertEqual(growth(result)[0],result)
    def test_dedicated_recipe_weapon_is_drop_only_restricted(self):
        self.assertTrue(restricted_purpose('',4,109040355).startswith('exclusive-weapon:'))
        self.assertTrue(restricted_purpose('',4,104000802).startswith('exclusive-weapon:'))
        self.assertEqual(restricted_purpose('',4,101040485),'')
    def test_unconditional_on_hit_elemental_extra_has_no_uptime_discount(self):
        text='[if]\n[attack success]\n\t1\n[/if]\n[then]\n[add absolute damage]\n\t`light`\n\t`%`\n\t10\n[/then]\n'
        self.assertAlmostEqual(gain(collect(text,True)[0]),20)
    def test_clean_reference(self):
        self.assertAlmostEqual(gain(collect('[physical attack]\n\t50\n',False)[0]),20)
        self.assertAlmostEqual(gain(collect('[dark attack]\n\t40\n',False)[0]),40/220*100)
        self.assertAlmostEqual(gain(collect('[stat]\n\tphysical attack\n\t%\n\t25\n',False)[0]),25)
    def test_native_weapon_panel_is_not_affix(self):
        t='[level linear ability]\n\t1\t100\n[equipment physical attack]\n\t80\t60\t1500\t1300\n[/level linear ability]\n'
        self.assertEqual(gain(collect(t,True)[0]),0)
        self.assertEqual(proposal(t,True,4)[0],t)
    def test_high_fixed_primary_gets_native_growth(self):
        t='#PVF_File\n[level linear ability]\n\t1\t100\n[grade]\n\t1\t100\n[/level linear ability]\n[physical attack]\n\t1050\n[magical attack]\n\t1050\n[if]\n[time]\n\t500\t1\t500\n[/if]\n[then]\n[appendage]\n\t682\n[/then]\n'
        a,z=proposal(t,False,4)
        self.assertEqual(immutable_text(t),immutable_text(a));self.assertEqual(z['migrated'],2)
        self.assertLess(z['after'],25.01);self.assertIn('[appendage]\n\t682',a)
        self.assertNotIn('1050',a)
    def test_add_primary_never_migrates_or_duplicates_tail(self):
        t='[level linear ability]\n\t1\t100\n[magical attack]\n\t84\t900\n[/level linear ability]\n[add physical attack]\n\t844\n[icon]\n\tx.img\n\t7\n'
        a,z=proposal(t,False,4)
        self.assertEqual(a.count('[icon]'),1);self.assertIn('[add physical attack]',a)
        self.assertEqual(immutable_text(a),immutable_text(t))
    def test_nested_combat_linear_is_not_root_growth(self):
        t='[magical attack]\n\t120\n[combat specific info]\n[level linear ability]\n\t1\t100\n[magical attack]\n\t20\t80\n[/level linear ability]\n[/combat specific info]\n'
        a,z=proposal(t,True,6);self.assertEqual(z['migrated'],0)
        self.assertEqual(immutable_text(a),immutable_text(t));self.assertIn('\t20\t80',a)
    def test_exclusive_stack_and_unique_weapon_branches(self):
        def branch(cond,value,kind='stat by condition'):
            return '[if]\n'+cond+'[/if]\n[then]\n['+kind+']\n\tmagical attack\n\t+\n\t'+str(value)+'\n[/then]\n'
        t=branch('[my appendage count]\n\t682\t1\n',40)+branch('[my appendage count]\n\t682\t2\n',80)
        self.assertAlmostEqual(gain(collect(t,False)[0]),16) # half-covered maximum 80, not 40+80
        t=''.join(branch('[any body equipped]\n[indexes]\n\t'+str(i)+'\n[/indexes]\n[/any body equipped]\n',50,'unique stat by condition') for i in range(10))
        self.assertAlmostEqual(gain(collect(t,False)[0]),10)
    def test_conditions_and_names_are_immutable(self):
        t='[name]\n\t`神奇[physical attack]20项链`\n[physical attack]\n\t1000\n[if]\n[attack success]\n\t1\n[/if]\n[then]\n[probability]\n\t20\n[stat by condition]\n\tphysical attack\n\t+\n\t50\n[/then]\n'
        a,_=proposal(t,False,4);self.assertEqual(immutable_text(t),immutable_text(a))
        self.assertIn('`神奇[physical attack]20项链`',a)
    def test_purpose_requires_two_sources(self):
        self.assertEqual(restricted_purpose('[channel type apply]\n\t75\n',4),'')
        self.assertEqual(restricted_purpose('只能在永恒大陆穿戴',4),'')
        self.assertEqual(restricted_purpose('[channel type apply]\n\t75\n`只能在永恒大陆穿戴`',4),'eternal-island-only')
        self.assertEqual(restricted_purpose('[stat by another world event]\n`力量+5000`',7),'')
        self.assertEqual(restricted_purpose('[stat by another world event]\n`强化数值 * 200；强化80时激活`',0),'another-world-event-key')
    def test_flat_buff_prose_does_not_scale_other_skill_buff(self):
        t='[basic explain]\n\t`[炫纹融合]Buff智力 +160；施放时增加150点力量，持续60秒`\n[if]\n[event use skill]\n\t1\n[/event use skill]\n[/if]\n[then]\n[stat by condition]\n\tphysical attack\n\t+\n\t315\n[equipment duration]\n\t60000\n[/then]\n'
        a,z=correct(t,True,4,106010306)
        self.assertIn('Buff智力 +160',a);self.assertIn('\t60000',a)
        self.assertNotIn('150点力量',a);self.assertLessEqual(z['after'],50.5)

if __name__=='__main__':unittest.main()
