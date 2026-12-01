package character

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/json"
	"testing"
)

func TestLocalLearningUsesCurrentProfessionAfterSourceRefresh(t *testing.T) {
	ints := func(v ...int32) []pvf.Token {
		out := make([]pvf.Token, len(v))
		for i, n := range v {
			out[i] = pvf.Token{Type: 0, Value: n}
		}
		return out
	}
	d := LearningDefinition{Job: 0, ID: 1, Fields: map[string][]pvf.Token{"[type]": {{Type: 6, Text: "[active]"}}, "[required level]": ints(1), "[required level range]": ints(1), "[maximum level]": ints(5), "[growtype maximum level]": ints(5), "[skill fitness growtype]": ints(0), "[purchase cost]": ints(2)}}
	s := &Service{Catalog: catalog.Characters{Source: pvf.ArchiveSnapshot{Checksum: "current"}, Professions: map[byte]catalog.Profession{0: {Path: "character/current.chr"}}}, Learning: &LearningCatalog{Source: pvf.ArchiveSnapshot{Checksum: "current"}, Rows: []LearningDefinition{d}, index: map[byte]map[uint16]LearningDefinition{0: {1: d}}}}
	role := Character{Profession: 0, ConfigVersion: "previous", State: json.RawMessage(`{"level":15,"skill_points":[10,0],"source_path":"character/previous.chr","source_sha256":"previous","future":true}`)}
	if err := s.PrepareRoleDetails(role); err != nil {
		t.Fatal(err)
	}
	next, err := s.ApplySkillPurchase(role, protocol.SkillPurchase{Entries: []protocol.SkillPurchaseEntry{{ID: 1, Delta: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err = json.Unmarshal(next, &state); err != nil {
		t.Fatal(err)
	}
	if state.LearnedSkills[0][1] != 1 || state.SkillPoints[0] != 8 {
		t.Fatalf("purchase state: %+v", state)
	}
	var fields map[string]json.RawMessage
	json.Unmarshal(next, &fields)
	if string(fields["future"]) != "true" {
		t.Fatal("opaque state lost")
	}
	role.Profession = 1
	if _, err = s.ApplySkillPurchase(role, protocol.SkillPurchase{Entries: []protocol.SkillPurchaseEntry{{ID: 1, Delta: 1}}}); err == nil {
		t.Fatal("unknown profession accepted")
	}
}
