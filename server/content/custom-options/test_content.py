"""Content checks for harmful effects hidden behind otherwise positive prose."""
from pathlib import Path
import json
import re
import unittest
from growth import render
from presentation import SKILL_FAMILIES, skill_titles


class PositiveContent(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.design=json.loads((Path(__file__).parent/'design.json').read_text('utf-8'))
        cls.options=list(render(cls.design))

    def test_damage_and_cooldown_channels(self):
        for ident,family,level,body,description,_ in self.options:
            for block in re.findall(r'\[skill (?:index attack data rate|attack data rate|index cooltime reduce rate|cooltime reduce rate)\](.*?)\[/skill [^\]]+\]',body,re.S):
                for line in block.strip().splitlines():
                    if re.search(r'\d',line):
                        self.assertGreaterEqual(float(line.split()[-1]),0,(ident,family,level,block))
            self.assertNotRegex(description,r'攻击力\s*-|冷却时间\s*\+|所受.*伤害\s*\+|抗性\s*-')

    def test_shape_parameters_have_only_timing_reductions(self):
        for ident,family,_,body,_,_ in self.options:
            reductions=re.findall(r'\[(?:static|level)\]\s+\d+\s+[%+]\s+(-\d+(?:\.\d+)?)',body)
            self.assertTrue(not reductions or family.startswith('tempo_'),(ident,family,reductions))

    def test_no_extra_charge_or_damage_appendage(self):
        for ident,family,_,body,_,_ in self.options:
            self.assertNotIn('[consume item]',body,ident)
            for bad in range(5274,5278):
                self.assertNotIn('[appendage]\n\t'+str(bad)+'\n',body,ident)
            if family=='native_50104':
                self.assertNotIn('[target]\n\tmyself',body,ident)

    def test_growth_and_mechanism_names(self):
        families=self.design['growth']['families']
        self.assertEqual(len(self.options),len(families)*25)
        self.assertEqual(self.design['growth']['maximum_level'],25)
        self.assertEqual(families['yellow_conflict']['name'],'无之攻刃')
        self.assertEqual(families['yellow_additive']['name'],'无之攻刃')
        for family,spec in families.items():
            self.assertEqual(len(set(spec['ids'])),25,family)
            self.assertNotRegex(spec['name'],r'破势攻刃|初阶|精良|极致|·$')

    def test_specific_skill_is_named_in_each_effect(self):
        for ident,family,_,_,description,_ in self.options:
            if family.split('_')[0] not in SKILL_FAMILIES:
                continue
            spec=self.design['growth']['families'][family]
            self.assertEqual(spec['name'],'技能强化',family)
            target='「'+spec['skill_name']+'」'
            for line in description.splitlines():
                self.assertTrue(line.startswith(target),(ident,line))
                self.assertEqual(re.findall('「([^」]+)」',line),[spec['skill_name']],(ident,line))
                self.assertNotIn('该技能',line,ident)
        snapshot=json.dumps(self.design,ensure_ascii=False,sort_keys=True)
        self.assertEqual(json.dumps(skill_titles(self.design),ensure_ascii=False,sort_keys=True),snapshot)

    def test_level_bonuses_have_a_separate_draw_budget(self):
        self.assertEqual(self.design['category_weights'],
                         {'general':70,'skill':20,'rare':10})
        levels=[(family,spec) for family,spec in self.design['growth']['families'].items()
                if family.startswith('skill_levels_')]
        self.assertEqual(len(levels),9)
        for family,spec in levels:
            self.assertEqual(spec['category'],'general',family)
            self.assertEqual(spec['job'],'all',family)
            descriptions=[row[4] for row in self.options if row[1]==family]
            self.assertIn('等级+1',descriptions[0],family)
            self.assertIn('等级+3',descriptions[-1],family)

    def test_authored_gbf_mechanisms_and_costs(self):
        families=self.design['growth']['families']
        names={s['name'] for s in families.values()}
        expected='守护 神威 防御 刚健 坚守 暴君 乱舞 急袭 浑身 背水 进境 刹那 技巧 修罗 咒印 锐锋 秘奥 必杀 英杰 血怒 逝魔 魔剑 袭刃 神醒 冲破 战技 冴手 贯破'.split()
        self.assertTrue(set(expected)<=names,set(expected)-names)
        for prefix in ('无','红莲','雾水','雷霆','奈落'):
            for mechanism in ('技炼','极破','约定'):
                self.assertIn(prefix+'之'+mechanism,names)
        for ident,family,_,body,description,_ in self.options:
            self.assertNotRegex(description,r'\\[nr]|实现|兼容|客户端|服务端|算法|补丁')
            if family.startswith('gbf_'):
                costs=families[family]['allowed_costs']
                if re.search(r'\[restore\]\s+(?:hp|mp)\s+%\s+-',body) and family!='gbf_hero':
                    self.assertTrue(costs,(ident,family))

    def test_ten_hp_bands_and_apd_integer_parameters(self):
        for family in ('low_hp','high_hp','gbf_stamina_defense','gbf_enmity_defense'):
            maximums=[]
            for ident,f,_,body,_,_ in self.options:
                if f!=family:continue
                lower=list(map(int,re.findall(r'\[stat change\]\s+hp\s+>\s+%\s+(\d+)',body)))
                upper=list(map(int,re.findall(r'\[stat change\]\s+hp\s+<=\s+%\s+(\d+)',body)))
                self.assertEqual(lower,list(range(0,100,10)),ident)
                self.assertEqual(upper,list(range(10,101,10)),ident)
                maximums.append(body)
            self.assertEqual(len(set(maximums)),25,family)
        for key,apd in self.design['appendages'].items():
            for block in re.findall(r'\[int data\](.*?)\[/int data\]',apd['source'],re.S):
                self.assertTrue(all(re.fullmatch(r'-?\d+',v) for v in block.split()),key)

    def test_actual_skill_catalog_and_lightning_carrier(self):
        from gbf import attack_catalog,skill_filter
        active,basic,awakening=attack_catalog()
        self.assertEqual(len(basic),92)
        self.assertGreater(len(awakening),150)
        families=self.design['growth']['families']
        lightning=next(body for _,family,level,body,_,_ in self.options
                       if family=='gbf_lightning' and level==1)
        self.assertIn(skill_filter(active),lightning)
        from attack_procs import LIGHTNING_ID, LIGHTNING_ACT, object_changes
        self.assertIn(str(LIGHTNING_ID),lightning)
        self.assertIn('9000043',object_changes()[LIGHTNING_ACT].decode('utf-8-sig'))
        self.assertIn(skill_filter(awakening),families['gbf_hero']['levels'][0]['body'])
        for kind,rows in [('skill',active),('basic',basic)]:
            self.assertIn(skill_filter(rows),families['gbf_fixed_'+kind+'_none']['levels'][0]['body'])

    def test_native_job_tokens_are_not_server_path_stems(self):
        from skill_catalog import registry,SCRIPT,read,field
        jobs={field(read(SCRIPT/p),'job').strip('[]') for _,p in registry(SCRIPT/'list/character.lst','chr')}
        for ident,_,_,body,_,_ in self.options:
            for job in re.findall(r'\[skill index (?:attack data|cooltime reduce) rate\]\s*\n\s*([^\n]+)',body):
                self.assertIn(job.strip(),jobs,(ident,job))

    def test_resource_builds_cover_zero_mp_and_expiring_benefits(self):
        families=self.design['growth']['families']
        for key in ('low_mp','gbf_resource_overflow'):
            for level in families[key]['levels']:
                body=level['body']
                self.assertIn('[stat change]\n\tmp\n\t>=\n\t%\n\t0\n',body)
                self.assertEqual(len(re.findall(r'\[stat change\]\s+mp\s+<=\s+%',body)),10)
                self.assertNotIn('每降低10%',level['description'])
        for level in families['gbf_resource_incineration']['levels']:
            self.assertIn('\tmp\n\t>\n\t%\n\t20\n',level['body'])
            self.assertIn('[restore]\n\tmp\n\t%\n\t-1\t0\n',level['body'])
        for key,apd in self.design['appendages'].items():
            if key.startswith('resource_incineration_'):
                self.assertIn('[duration]\n\t1100\n',apd['source'])
        for key in ('gbf_resource_spirit_heal','gbf_resource_blood_wine'):
            self.assertTrue(families[key]['allowed_costs'])
        for _,family,_,_,description,_ in self.options:
            if family in ('low_hp','high_hp','gbf_stamina_defense','gbf_enmity_defense'):
                self.assertNotIn('每降低10%',description)
                self.assertNotIn('每提高10%',description)
                self.assertIn('达到最大效果',description)

    def test_retired_seal_effects_have_complete_curated_coverage(self):
        seal=json.loads((Path(__file__).parents[4]/'补丁合集/magic-seal/design.json').read_text('utf-8'))
        coverage=self.design['retired_magic_seal']['coverage']
        self.assertEqual(set(coverage),{str(x['id']) for x in seal['affixes']})
        families=self.design['growth']['families']
        for family in ('yellow_conflict','yellow_additive'):
            self.assertFalse(families[family]['draw_enabled'])
        for row in coverage.values():
            for family in row['families']:self.assertIn(family,families)
        for _,family,_,body,description,_ in self.options:
            if family in ('yellow_conflict','yellow_additive','gbf_attack'):
                self.assertTrue(description.startswith('物理、魔法、独立攻击力 +'))
                self.assertNotIn('[unique increase damage]',body)
                for key in ('equipment physical attack','equipment magical attack','separate attack'):
                    self.assertIn(key+'\n\t%',body)
            if family.startswith('seal_hunt_'):
                self.assertIn('target type',body)
                self.assertIn('[add absolute damage buff]',body)


if __name__=='__main__':
    unittest.main()
