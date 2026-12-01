import copy
import unittest
from update import apply_record, cells, round_attack, target_tokens

def rank_text():
    values=[]
    for level in range(1,201):
        row=[level]+[level*100+col for col in range(1,25)]
        values.append('\t'+'\t'.join(map(str,row)))
    return '\ufeff#PVF_File\r\n'+'\r\n'.join(values)+'\r\n'

def record(text,kind):
    before=[m[0] for m in target_tokens(text,kind)]
    after=[str(round_attack(int(v))) for v in before] if kind=='rank_attack' else ['1.0','1.1','1.3','1.4','1.5']
    return dict(path='fixture',kind=kind,before=before,after=after)

class AttackPolicyTests(unittest.TestCase):
    def test_current_ranks_round_independently(self):
        self.assertEqual([round_attack(v) for v in (386,578,675)],[309,462,540])
        self.assertEqual(round_attack(0),0)
    def test_only_two_columns_change_and_stay_i32(self):
        text=rank_text();r=record(text,'rank_attack');after=apply_record(text,r)
        old,new=cells(text),cells(after)
        for i,(a,b) in enumerate(zip(old,new)):
            self.assertEqual(b,(0,round_attack(a[1])) if i%25 in (7,9) else a)
        self.assertTrue(after.startswith('\ufeff#PVF_File\r\n'))
        self.assertEqual(apply_record(after,r),after)
    def test_later_hp_and_last_column_cannot_be_rolled_back(self):
        text=rank_text();r=record(text,'rank_attack')
        current=text.replace('\t105\t','\t999999\t',1).replace('\t124\r\n','\t777\r\n',1)
        actual=apply_record(current,r)
        self.assertEqual(cells(actual)[5],(0,999999))
        self.assertEqual(cells(actual)[24],(0,777))
    def test_only_global_attack_group_and_f32_type_change(self):
        text='#PVF_File\n\t'+'\t'.join('1.0' for _ in range(234))+'\n[normal]\n\t19\t675\n[/normal]\n'
        r=record(text,'global_difficulty_attack');after=apply_record(text,r)
        old,new=cells(text),cells(after)
        self.assertTrue(all(a==b for i,(a,b) in enumerate(zip(old,new)) if i not in range(40,45)))
        self.assertTrue(all(t==2 for t,_ in new[:234]))
        self.assertEqual([m[0] for m in target_tokens(after,r['kind'])],r['after'])
        self.assertEqual(apply_record(after,r),after)
    def test_changed_attack_targets_are_rejected_without_partial_edit(self):
        text=rank_text();r=record(text,'rank_attack')
        changed=text.replace('\t107\t','\t999\t',1)
        with self.assertRaises(AssertionError):apply_record(changed,r)
    def test_float_in_integer_base_is_rejected(self):
        with self.assertRaises(AssertionError):target_tokens(rank_text().replace('\t107\t','\t107.0\t',1),'rank_attack')
    def test_integer_difficulty_vector_is_rejected(self):
        text='#PVF_File\n\t'+'\t'.join('1' for _ in range(234))+'\n[normal]\n'
        with self.assertRaises(AssertionError):target_tokens(text,'global_difficulty_attack')

if __name__=='__main__':unittest.main()
