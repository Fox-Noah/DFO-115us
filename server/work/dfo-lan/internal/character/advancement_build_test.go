package character

import (
	"bytes"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/json"
	"reflect"
	"testing"
)

func buildFixture() (*Service, Character, State) {
	definition := func(id uint16, branch, price int32) LearningDefinition {
		return LearningDefinition{ID: id, Fields: map[string][]pvf.Token{
			"[type]":                   {{Type: 3, Text: "[active]"}},
			"[skill fitness growtype]": {{Type: 0, Value: branch}},
			"[purchase cost]":          {{Type: 0, Value: price}},
		}}
	}
	s := &Service{
		Catalog: catalog.Characters{Professions: map[byte]catalog.Profession{0: {
			AdvancementGrowth: map[byte]map[string]float32{1: {"hp": 1}, 2: {"hp": 2}},
		}}},
		Learning: &LearningCatalog{index: map[byte]map[uint16]LearningDefinition{0: {
			101: definition(101, 1, 2), 202: definition(202, 2, 3),
		}}},
	}
	st := State{Level: 40, Advancement: 1, Awakening: 1,
		SkillTreeType: 2, SkillPoints: [2]uint16{17, 18},
		LearnedSkills: [2]map[uint16]byte{{101: 2}, {101: 1}},
		SkillSlots:    [2]map[uint16]uint16{{101: 0}, {101: 5}},
		SkillCommands: []byte{1, 101, 0, 1, 8}, SkillPreset: make([]byte, 14),
	}
	st.SkillPreset[0] = 23
	st.SkillVariations[0].Options = []protocol.SkillVariation{{ID: 101, Choice: 1}}
	return s, Character{Profession: 0}, st
}

func TestAdvancementBuildRestoresPagesAndGrowthWithoutDuplicatingSP(t *testing.T) {
	s, role, st := buildFixture()
	initial := st
	raw, _ := json.Marshal(st)
	var fields map[string]json.RawMessage
	json.Unmarshal(raw, &fields)
	fields["future_number"] = json.RawMessage("18446744073709551615")
	role.State, _ = json.Marshal(fields)
	next, err := s.ApplyAdvancement(role, 2)
	if err != nil {
		t.Fatal(err)
	}
	st = decodeState(t, next)
	if len(st.LearnedSkills[0]) != 0 || st.SkillPoints != [2]uint16{21, 20} {
		t.Fatal("new branch spent foreign allocations", st.LearnedSkills, st.SkillPoints)
	}
	st.LearnedSkills = [2]map[uint16]byte{{202: 3}, {202: 2}}
	st.SkillPoints = [2]uint16{12, 14}
	st.SkillSlots = [2]map[uint16]uint16{{202: 3}, {202: 6}}
	st.SkillCommands = []byte{1, 202, 0, 1, 7}
	st.SkillPreset = bytes.Repeat([]byte{4}, 14)
	// Earn four SP and another awakening while on the destination branch.
	st.Level, st.Awakening = 60, 2
	st.SkillPoints[0] += 4
	st.SkillPoints[1] += 4
	role.State, _ = mergeSkillState(next, st)
	next, err = s.ApplyAdvancement(role, 1)
	if err != nil {
		t.Fatal(err)
	}
	st = decodeState(t, next)
	if !reflect.DeepEqual(st.LearnedSkills, initial.LearnedSkills) ||
		!reflect.DeepEqual(st.SkillSlots, initial.SkillSlots) ||
		!bytes.Equal(st.SkillCommands, initial.SkillCommands) ||
		!bytes.Equal(st.SkillPreset, initial.SkillPreset) || st.SkillTreeType != 2 {
		t.Fatal("outgoing build did not round trip", st)
	}
	if st.Level != 60 || st.Awakening != 2 || st.SkillPoints != [2]uint16{21, 22} || st.TechniquePoints[0] != 2 {
		t.Fatal("branch restore rolled back growth or duplicated points", st)
	}
	if !bytes.Contains(next, []byte(`"future_number":18446744073709551615`)) {
		t.Fatal("unrelated field changed")
	}
	role.State = next
	next, err = s.ApplyAdvancement(role, 2)
	if err != nil {
		t.Fatal(err)
	}
	st = decodeState(t, next)
	if st.LearnedSkills[0][202] != 3 || st.LearnedSkills[1][202] != 2 || st.SkillPoints != [2]uint16{16, 18} {
		t.Fatal("second build lost its allocation", st)
	}
	role.State = next
	unchanged, err := s.ApplyAdvancement(role, 2)
	if err != nil || !bytes.Equal(next, unchanged) {
		t.Fatal("same branch changed state", err)
	}
}

func TestAdvancementBuildKeepsNewlyUnlockedSecondPage(t *testing.T) {
	s, role, st := buildFixture()
	st.SkillTreeType = 0
	role.State, _ = json.Marshal(st)
	next, err := s.ApplyAdvancement(role, 2)
	if err != nil {
		t.Fatal(err)
	}
	st = decodeState(t, next)
	st.SkillTreeType = 2 // expansion purchased on the other branch
	role.State, _ = json.Marshal(st)
	next, err = s.ApplyAdvancement(role, 1)
	if err != nil {
		t.Fatal(err)
	}
	st = decodeState(t, next)
	if st.SkillTreeType != 2 {
		t.Fatal("old snapshot re-locked the purchased page", st.SkillTreeType)
	}
}
