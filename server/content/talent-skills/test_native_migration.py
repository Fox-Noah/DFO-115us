import unittest
import migrate as m

class NativeMigrationTests(unittest.TestCase):
 def test_preserve_purchases_refund_newly_free_ranks_once(self):
  source={'initial':[1,1,1],'advancement':{1:[2,1,1]},'awakening':{1:{3:[4,1]}}}
  managed={sid:{'new_cost':cost,'new_required':1} for sid,cost in [(1,[1]),(2,[2,1]),(3,[1]),(4,[3]),(5,[1])]}
  old={'level':100,'advancement':1,'awakening':3,'talent_skill_version':1,'initial_skill_cells':[1,1,1],
   'skill_points':[70,80],'learned_skills':[{'1':2,'2':3,'3':2,'4':1,'5':1},{'2':1,'3':1,'4':1}],
   'skill_slots':[{'2':6},{'2':8}],'unrelated_inventory':{'preserve':123}}
  out,refund=m.migrate_state(old,managed,source,2)
  self.assertEqual(refund,[5,5]);self.assertEqual(out['skill_points'],[75,85])
  self.assertEqual(out['learned_skills'],[{'1':2,'2':3,'3':2,'5':1},{'3':1}])
  self.assertEqual(out['skill_slots'],old['skill_slots']);self.assertEqual(out['unrelated_inventory'],old['unrelated_inventory'])
  self.assertEqual(old['skill_points'],[70,80]);self.assertIn('4',old['learned_skills'][0])
  self.assertEqual(m.migrate_state(out,managed,source,2),(out,[0,0]))

 def test_initial_conversion_keeps_native_shortcut(self):
  source={'initial':[1,1,1],'advancement':{0:[2,1,1]},'awakening':{}}
  old={'level':17,'skill_points':[900,900],'learned_skills':[{'2':30,'3':20},{}],'skill_slots':[{'2':0,'3':1},{}]}
  out,_=m.migrate_state(old,{2:{'new_required':1},3:{}},source,2)
  self.assertEqual(out['skill_points'],[17,17]);self.assertEqual(out['skill_slots'],[{'2':0},{}])
  self.assertEqual(out['learned_skills'],[{},{}]);self.assertEqual(out['talent_skill_version'],2)

 def test_v3_adds_level_points_preserves_balances_and_caps_paid_ranks(self):
  source={'initial':[1,1,1],'advancement':{1:[2,1,1]},'awakening':{}}
  managed={sid:{'new_cost':[1],'new_required':1} for sid in [1,2,3,5]}
  revisions={2:{'cap':1,'old_costs':[2,1]},3:{'cap':0,'old_costs':[2]}}
  old={'level':19,'advancement':1,'talent_skill_version':2,'initial_skill_cells':[1,1,1],
   'skill_points':[7,9],'learned_skills':[{'2':3,'3':2,'5':1},{'2':2,'3':1}],
   'skill_slots':[{'2':6,'3':7},{'2':8}],'unrelated_inventory':{'preserve':123}}
  out,refunds=m.migrate_state(old,managed,source,3,3,revisions)
  self.assertEqual(out['skill_points'],[47,47]);self.assertEqual(refunds,[4,2])
  self.assertEqual(out['learned_skills'],[{'3':2,'5':1},{'3':1}])
  self.assertEqual(out['skill_slots'],old['skill_slots']);self.assertEqual(out['unrelated_inventory'],old['unrelated_inventory'])
  self.assertEqual(m.migrate_state(out,managed,source,3,3,revisions),(out,[0,0]))

 def test_v1_chains_native_floor_and_v3_without_reset(self):
  source={'initial':[1,1,1],'advancement':{1:[2,1,1]},'awakening':{}}
  managed={sid:{'new_cost':[1],'new_required':1} for sid in [1,2]}
  revisions={2:{'cap':1,'old_costs':[2,1]}}
  old={'level':19,'advancement':1,'talent_skill_version':1,'initial_skill_cells':[1,1,1],
   'skill_points':[7,9],'learned_skills':[{'2':3},{'2':1}],'skill_slots':[{'2':6},{'2':8}]}
  out,refunds=m.migrate_state(old,managed,source,3,3,revisions)
  self.assertEqual(out['skill_points'],[47,47]);self.assertEqual(refunds,[4,2])
  self.assertEqual(out['learned_skills'],[{},{}]);self.assertEqual(out['skill_slots'],old['skill_slots'])

 def test_v4_resets_both_presets_to_two_point_budget_once(self):
  source={'initial':[1,1,1],'advancement':{},'awakening':{}}
  managed={3:{'new_cost':[1],'new_required':1}}
  for previous in (0,1,2,3):
   old={'level':20,'talent_skill_version':previous,'initial_skill_cells':[9,2,1],
    'skill_points':[14,58],'learned_skills':[{'3':2,'65000':1},{'3':3}],
    'skill_slots':[{'1':0,'3':1,'65000':2},{'3':3}],'inventory':{'keep':123}}
   out,refund=m.migrate_state(old,managed,source,4,2,{3:{'cap':0,'old_costs':[3]}})
   self.assertEqual(out['skill_points'],[39,39]);self.assertEqual(out['learned_skills'],[{},{}])
   self.assertEqual(out['skill_slots'],[{'1':0},{}]);self.assertEqual(refund,[0,0])
   self.assertEqual(out['initial_skill_cells'],source['initial']);self.assertEqual(out['inventory'],old['inventory'])
   self.assertEqual(m.migrate_state(out,managed,source,4,2),(out,[0,0]))

if __name__=='__main__':unittest.main()
