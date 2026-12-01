package character

import (
	"dfolan/internal/catalog"

	"encoding/json"
	"reflect"
	"testing"
)

func TestCompactTalentAllocationAllJobsAndBothPresets(t *testing.T) {
	for job := byte(0); job < 17; job++ {
		policy := &TalentPolicy{Version: 1, Initial: 1, Managed: map[byte]map[uint16]bool{job: {1: true, 2: true}}}
		s := &Service{Catalog: catalog.Characters{Professions: map[byte]catalog.Profession{job: {InitialSkills: []int32{1, 1, 1}}}}, Learning: &LearningCatalog{Talent: policy}}
		for _, level := range []byte{1, 16, 50, 100, 115} {
			st := State{Level: level, SkillPoints: [2]uint16{9000, 7777}, InitialSkills: []int32{1, 30, 1},
				LearnedSkills:   [2]map[uint16]byte{{1: 40, 2: 50, 3: 1}, {2: 30}},
				SkillSlots:      [2]map[uint16]uint16{{1: 0, 2: 1, 3: 2}, {2: 3}},
				TechniquePoints: [2]uint16{3, 4}, Attributes: map[string]float32{"[hp max]": 900}, Awakening: 3}
			raw, _ := json.Marshal(st)
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(raw, &fields)
			fields["equipment"] = json.RawMessage(`{"owned":123}`)
			fields["future"] = json.RawMessage(`"preserve"`)
			raw, _ = json.Marshal(fields)
			role := Character{Profession: job, State: raw}
			got, changed, err := s.CompactSkillState(role)
			if err != nil || !changed {
				t.Fatalf("job%d: %v", job, err)
			}
			var out State
			_ = json.Unmarshal(got, &out)
			if out.SkillPoints != [2]uint16{uint16(level), uint16(level)} || out.TalentSkillVersion != 1 {
				t.Fatalf("wrong budget job%d level%d: %+v", job, level, out.SkillPoints)
			}
			if len(out.LearnedSkills[0]) != 1 || out.LearnedSkills[0][3] != 1 || len(out.LearnedSkills[1]) != 0 || out.SkillSlots[0][1] != 0 || len(out.SkillSlots[1]) != 0 {
				t.Fatal("old paid allocations survived or baseline slots lost")
			}
			if !reflect.DeepEqual(out.InitialSkills, []int32{1, 1, 1}) || out.Awakening != 3 || out.TechniquePoints != st.TechniquePoints || !reflect.DeepEqual(out.Attributes, st.Attributes) {
				t.Fatal("non-SP progression changed")
			}
			var after map[string]json.RawMessage
			_ = json.Unmarshal(got, &after)
			if string(after["equipment"]) != string(fields["equipment"]) || string(after["future"]) != string(fields["future"]) {
				t.Fatal("unrelated fields changed")
			}
			role.State = got
			again, repeated, err := s.CompactSkillState(role)
			if err != nil || repeated || string(again) != string(got) {
				t.Fatal("migration repeated")
			}
		}
	}
}
