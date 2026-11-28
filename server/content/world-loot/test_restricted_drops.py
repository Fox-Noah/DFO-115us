"""Focused tests for the 2026-10-24 restricted-drop rules."""
import unittest

import purge_restricted_drops as purge
from eligibility import source_restricted


def equip(name, kind='[weapon]', impossible=''):
    block = ''
    if impossible is not None:
        block = '[impossible contents]\n\t' + impossible + '\n[/impossible contents]\n'
    return '#PVF_File\n[name]\n\t`' + name + '`\n' + block + '[equipment type]\n\t' + kind + '\n'


class SourceRuleTest(unittest.TestCase):
    def test_disjoint_is_dismantle_restriction(self):
        self.assertEqual(source_restricted(equip('测试护甲', '[coat]', 'disjoint')), 'impossible-dismantle')

    def test_other_impossible_contents_are_not_dismantle(self):
        self.assertEqual(source_restricted(equip('测试护甲', '[coat]', 'trade')), '')

    def test_strongleg_name(self):
        self.assertEqual(source_restricted(equip('通法[强者之路]')), 'strongleg-event')

    def test_dragon_rise_is_weapon_only(self):
        self.assertEqual(source_restricted(equip('龙跃之短剑[3星] - 剑神')), 'dragon-rise-growth')
        self.assertEqual(source_restricted(equip('龙跃之息腰带', '[waist]')), '')
        self.assertEqual(source_restricted(equip('龙跃之息卷轴', '')), '')

    def test_plain_gear_is_untouched(self):
        self.assertEqual(source_restricted(equip('普通短剑')), '')


class PruneTest(unittest.TestCase):
    def policy(self):
        return dict(version=3, level_cap=1, weights=[[0, 0, 10000, 0, 0, 0, 0, 0, 0]],
                    equipment_chance=[800, 2000, 3500, 10000],
                    common_equipment_percent=[65, 45, 25, 0], common_weights=[40, 60],
                    difficulty_rarities=[[3, 6]] * 5, difficulty_rolls=[1, 1, 1, 2, 3],
                    affinity_bonus=[1, 3, 3], continents=[[0, 1]],
                    regions=[dict(id=1, name='测试', continent=0, theme=1, kinds=[0])],
                    dungeons=[dict(id=1, base=1, region=1, continent=0, theme=1, focus=0, items=[1, 2])],
                    equipment=[dict(id=1, rarity=2, level=1, kind=0, themes=0, set=0, common=False, **{'global': True}),
                               dict(id=2, rarity=2, level=1, kind=0, themes=0, set=0, common=False, **{'global': True})])

    def test_removes_global_and_featured_but_keeps_probabilities(self):
        before = self.policy()
        after, world, featured = purge.prune(before, {1})
        self.assertEqual([r['id'] for r in after['equipment']], [2])
        self.assertEqual(after['dungeons'][0]['items'], [2])
        self.assertEqual((world, featured), (1, 1))
        for key in ('weights', 'equipment_chance', 'common_equipment_percent', 'common_weights',
                    'difficulty_rarities', 'difficulty_rolls', 'affinity_bonus'):
            self.assertEqual(before[key], after[key])
        purge.invariants(before, after, {1}, [])

    def test_replay_is_noop(self):
        after, _, _ = purge.prune(self.policy(), {1})
        again, world, featured = purge.prune(after, {1})
        self.assertEqual(again, after)
        self.assertEqual((world, featured), (0, 0))

    def test_refill_preserves_complete_sets_and_valid_existing_lists(self):
        policy = self.policy()
        policy['equipment'] = [dict(id=i, rarity=(3, 6, 4, 3)[(i - 1) // 8], level=1, kind=0, themes=1,
                                   set=(i - 1) // 8 + 1, common=False, **{'global': True})
                               for i in range(1, 33)]
        second = dict(policy['dungeons'][0], id=2, items=list(range(1, 33)))
        policy['dungeons'][0]['items'] = list(range(1, 17))
        policy['dungeons'].append(second)
        changed = purge.refill_featured(policy)
        self.assertEqual([d['id'] for d in changed], [1])
        self.assertEqual(len(policy['dungeons'][0]['items']), 24)
        self.assertEqual({policy['equipment'][i-1]['rarity'] for i in policy['dungeons'][0]['items']}, {3, 4, 6})
        self.assertEqual(policy['dungeons'][1]['items'], list(range(1, 33)))
        self.assertEqual(purge.refill_featured(policy), [])

    def test_definition_survives_for_rewards(self):
        # A restricted drop keeps its equipment definition for quest/GM/special grants.
        self.assertTrue((purge.SCRIPT / 'equipment/character/swordman/weapon/ssword/101000044.equ').exists())


if __name__ == '__main__':
    unittest.main()
