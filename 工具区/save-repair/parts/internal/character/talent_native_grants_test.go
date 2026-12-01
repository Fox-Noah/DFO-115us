package character

import (
	"encoding/json"

	"testing"
)

func TestNativeTalentMigrationPreservesAllocationAndRefundsFreePortion(t *testing.T) {
	for job := byte(0); job < 17; job++ {
		s, adv := nativeTalentFixture(job)
		st := State{Level: 100, Advancement: adv, Awakening: 3, TalentSkillVersion: 1,
			InitialSkills: []int32{1, 1, 1}, SkillPoints: [2]uint16{70, 80},
			LearnedSkills: [2]map[uint16]byte{{1: 2, 2: 3, 3: 2, 4: 1, 5: 1}, {2: 1, 3: 1, 4: 1}},
			SkillSlots:    [2]map[uint16]uint16{{2: 6, 3: 7}, {2: 8}}, TechniquePoints: [2]uint16{4, 3}}
		raw, _ := json.Marshal(st)
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(raw, &fields)
		fields["unrelated_inventory"] = json.RawMessage(`{"preserve":123}`)
		raw, _ = json.Marshal(fields)
		role := Character{Profession: job, State: raw}
		next, changed, err := s.CompactSkillState(role)
		if err != nil || !changed {
			t.Fatalf("job%d: %v", job, err)
		}
		var out State
		_ = json.Unmarshal(next, &out)
		if out.SkillPoints != [2]uint16{75, 85} || out.TalentSkillVersion != 2 || out.LearnedSkills[0][2] != 3 || out.LearnedSkills[0][3] != 2 || out.LearnedSkills[0][5] != 1 || out.LearnedSkills[0][1] != 2 || out.LearnedSkills[0][4] != 0 || out.LearnedSkills[1][2] != 0 {
			t.Fatalf("job%d: wrong refund or allocation: %+v", job, out)
		}
		if out.SkillSlots[0][2] != 6 || out.SkillSlots[1][2] != 8 || out.TechniquePoints != st.TechniquePoints || out.Awakening != 3 {
			t.Fatal("shortcut or non-SP progression changed")
		}
		var after map[string]json.RawMessage
		_ = json.Unmarshal(next, &after)
		if string(after["unrelated_inventory"]) != string(fields["unrelated_inventory"]) {
			t.Fatal("unrelated save data changed")
		}
		for tree := 0; tree < 2; tree++ {
			known, err := s.knownSkills(role, out, tree)
			if err != nil || known[2] == 0 || known[4] != 1 {
				t.Fatal("restored native grant absent", err)
			}
		}
		role.State = next
		again, changed, err := s.CompactSkillState(role)
		if err != nil || changed || string(again) != string(next) {
			t.Fatal("native refund repeated")
		}
	}
}
