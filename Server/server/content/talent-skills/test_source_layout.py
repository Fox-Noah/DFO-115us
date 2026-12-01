import unittest
import content as c


class SourceLayoutTests(unittest.TestCase):
    def test_native_grants_keep_starters_and_passives_but_awakenings_stay_paid(self):
        plans={1:{'kind':'rotation','new_required':1},2:{'kind':'numeric_passive','new_required':1},3:{'kind':'awakening','new_required':50}}
        self.assertEqual(c.native_grant_cells('1 1 5 9 7 1','skill',plans),[1,1,1,9,7,1])
        self.assertEqual(c.native_grant_cells('2 1 3 1','awakening skill',plans),[2,1])

    def test_blank_tags_and_empty_strings_are_different(self):
        text='#PVF_File\n[name]\n\t`a\n\nb`\n\n[sound]\n\t\n[next]\n\t1\n'
        expected='#PVF_File\n[name]\n\t`a\n\nb`\n[sound]\n\t\n[next]\n\t1\n'
        self.assertEqual(c.clean_blank_records(text),expected)

    def test_new_metadata_precedes_open_dungeon_and_has_no_empty_tag(self):
        original='#PVF_File\n[required level]\n\t1\n[type]\n\t[active]\n[dungeon]\n[consume MP]\n\t20\t20\n'
        result=c.replace_meta(original,{'required level':[1],'required level range':[10]})
        self.assertIn('[required level]\n\t1\n[required level range]\n\t10\n[type]',result)
        self.assertNotIn('\n\n',result)

    def test_existing_late_metadata_repair_preserves_effects(self):
        original='#PVF_File\n[required level]\n\t1\n[type]\n\t[active]\n[dungeon]\n[consume MP]\n\t20\t20\n[/dungeon]\n'
        bad=original+'\n[required level range]\n\t10\n'
        fixed=c.relocate_added_learning_fields(bad,original)
        self.assertIn('[consume MP]\n\t20\t20\n',fixed)
        self.assertLess(fixed.index('[required level range]'),fixed.index('[dungeon]'))
        self.assertNotIn('\n\n',fixed)
        self.assertEqual(c.relocate_added_learning_fields(fixed,original),fixed)

    def test_rank_scaling_preserves_awakening_only_channels(self):
        row={'caps':[0]*6,'awakening':[0]*13+[40]+[0]*4,'maximum':[50]}
        base,stages=c.learning_caps(row,7)
        self.assertEqual(base,[0]*6)
        self.assertEqual(stages,[0]*13+[7]+[0]*4)
        row.update(caps=[],awakening=[])
        self.assertEqual(c.learning_caps(row,1),([],[]))
        fit=c.meta('[skill fitness growtype]\n\t2\n')
        self.assertEqual(c.learning_caps(row,1,fit),([0,0,1,0,0,0],[]))
        row['awakening']=[0]*13+[40]+[0]*4
        self.assertEqual(c.learning_caps(row,1,fit),([],[0]*13+[1]+[0]*4))

    def test_restore_stage_gate_preserves_authored_effects(self):
        prefix='#PVF_File\n[required level]\n\t1\n[growtype maximum level]\n\t0\t0\n[awakening maximum level]\n\t0\t0\t0\t0\t0\t40\n[/awakening maximum level]\n'
        original=prefix+'[enable by third awakening quest]\n\t2\t1\n[/enable by third awakening quest]\n[dungeon]\n[level info]\n\t1\t100\n'
        broken=original.replace('[enable by third awakening quest]\n\t2\t1\n','').replace('\t0\t0\n[awakening','\t0\t7\n[awakening').replace('\t1\t100','\t1\t777')
        plan={'new_caps':[0,0],'new_awakening':[0,0,0,0,0,7]}
        fixed=c.restore_learning_eligibility(broken,original,plan)
        self.assertIn('[enable by third awakening quest]\n\t2\t1\n[/enable by third awakening quest]\n[dungeon]',fixed)
        self.assertIn('[level info]\n\t1\t777\n',fixed)
        self.assertEqual(c.ints(c.meta(fixed),'growtype maximum level'),[0,0])
        self.assertEqual(c.restore_learning_eligibility(fixed,original,plan),fixed)

    def test_restore_repeated_and_mode_local_stage_declarations(self):
        original='#PVF_File\n[required level]\n\t50\n[awakening]\n\t3\n[dungeon]\n[static data]\n\t20\n[/static data]\n[awakening]\n\t3\n[level info]\n\t1\t100\n'
        broken=original.replace('[awakening]\n\t3\n','').replace('\t50\n','\t100\n').replace('\t1\t100','\t1\t777')
        fixed=c.restore_learning_eligibility(broken,original,{'new_caps':[],'new_awakening':[]})
        self.assertEqual(fixed,original.replace('\t50\n','\t100\n').replace('\t1\t100','\t1\t777'))
        self.assertEqual(c.restore_learning_eligibility(fixed,original,{'new_caps':[],'new_awakening':[]}),fixed)


if __name__=='__main__':unittest.main()
