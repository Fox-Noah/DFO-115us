package character

import (
	"bytes"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func localEntryFixture(t *testing.T) (*Service, Character, State) {
	t.Helper()
	ints := func(v ...int32) []pvf.Token {
		out := make([]pvf.Token, len(v))
		for i, n := range v {
			out[i] = pvf.Token{Type: 0, Value: n}
		}
		return out
	}
	source := pvf.ArchiveSnapshot{Checksum: strings.Repeat("a", 64)}
	d := LearningDefinition{Job: 0, ID: 1, Path: "skill/local.skl", SHA256: strings.Repeat("b", 64), Fields: map[string][]pvf.Token{
		"[type]": {{Type: 6, Text: "[active]"}}, "[required level]": ints(1), "[maximum level]": ints(5),
		"[growtype maximum level]": ints(5), "[purchase cost]": ints(2),
	}}
	learning, err := newLearningCatalog(LearningCatalog{Source: source, Rows: []LearningDefinition{d}}, source.Checksum)
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Catalog: catalog.Characters{Source: source, Professions: map[byte]catalog.Profession{0: {ID: 0, InitialSkills: []int32{1, 1, 1}, InitialSkillSlots: map[uint16]uint16{1: 0}}}}, Learning: learning}
	state := State{Level: 15, InitialSkills: []int32{1, 1, 1}, SourceSHA256: "historical-source",
		Attributes: map[string]float32{"[hp max]": 520, "[mp max]": 480}, SkillPoints: [2]uint16{10, 10}}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return s, Character{ID: 1, AccountID: 1, WireID: 1, Name: "Local", Profession: 0, State: raw}, state
}

func TestLocalEntryAcceptsEmptyProvenanceWithoutChangingAttributes(t *testing.T) {
	s, role, state := localEntryFixture(t)
	want, err := s.EntryAddition(role)
	if err != nil {
		t.Fatal(err)
	}
	tag, err := s.TagCharacterSnapshot(role)
	if err != nil {
		t.Fatal(err)
	}
	state.SourceSHA256, state.SourcePath = "", ""
	role.State, _ = json.Marshal(state)
	before := append([]byte(nil), role.State...)
	got, err := s.EntryAddition(role)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("empty provenance altered native details: %v", err)
	}
	currentTag, err := s.TagCharacterSnapshot(role)
	if err != nil || !reflect.DeepEqual(currentTag, tag) || !bytes.Equal(role.State, before) {
		t.Fatalf("empty provenance altered tag or save: %v", err)
	}
	state.Attributes["[hp max]"] = -1
	role.State, _ = json.Marshal(state)
	if _, err := s.EntryAddition(role); err == nil {
		t.Fatal("out-of-range native attribute accepted")
	}
}

func TestLocalEntryKeepsCurrentCatalogPairingAndWireSlotBounds(t *testing.T) {
	s, role, state := localEntryFixture(t)
	if _, err := newLearningCatalog(*s.Learning, strings.Repeat("c", 64)); err == nil {
		t.Fatal("different current archive and learning catalog were paired")
	}
	state.SkillSlots[0] = map[uint16]uint16{1: 255}
	role.State, _ = json.Marshal(state)
	if _, err := s.EntrySkills(role); err == nil {
		t.Fatal("native slot sentinel was accepted as a saved position")
	}
	state.LearnedSkills[0] = map[uint16]byte{2: 1}
	state.SkillSlots[0] = map[uint16]uint16{1: 0, 2: 0}
	d := s.Learning.index[0][1]
	d.ID = 2
	s.Learning.index[0][2] = d
	role.State, _ = json.Marshal(state)
	if _, err := s.EntrySkills(role); err == nil {
		t.Fatal("duplicate current saved slots accepted")
	}
}

func TestLocalEntryFiltersRetiredSkillsAndPreservesLedgerOnPurchase(t *testing.T) {
	s, role, state := localEntryFixture(t)
	state.InitialSkills = append(state.InitialSkills, 65535, 1, 1)
	state.LearnedSkills[0] = map[uint16]byte{65535: 4}
	state.SkillSlots[0] = map[uint16]uint16{65535: 99}
	role.State, _ = json.Marshal(state)
	before := append([]byte(nil), role.State...)
	if err := s.PrepareRoleDetails(role); err != nil {
		t.Fatal(err)
	}
	rows, err := s.skillRows(role, state, 0)
	if err != nil || len(rows) != 1 || rows[0].ID != 1 || !bytes.Equal(before, role.State) {
		t.Fatalf("retired skill was projected or ledger mutated: %+v %v", rows, err)
	}
	if _, err := s.ApplySkillPurchase(role, protocol.SkillPurchase{Entries: []protocol.SkillPurchaseEntry{{ID: 65535, Delta: 1}}}); err == nil {
		t.Fatal("retired skill purchase accepted")
	}
	next, err := s.ApplySkillPurchase(role, protocol.SkillPurchase{Entries: []protocol.SkillPurchaseEntry{{ID: 1, Delta: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	var saved State
	if err := json.Unmarshal(next, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.LearnedSkills[0][65535] != 4 || saved.SkillSlots[0][65535] != 99 || saved.LearnedSkills[0][1] != 2 || saved.SkillPoints[0] != 8 {
		t.Fatalf("ordinary purchase lost retired ledger: %+v", saved)
	}
	// Restoring a local definition revives the old rank and position without
	// reconstructing it from a historical catalog or writing the save.
	d := s.Learning.index[0][1]
	d.ID = 65535
	s.Learning.index[0][65535] = d
	rows, err = s.skillRows(role, saved, 0)
	if err != nil || len(rows) != 2 || rows[1].ID != 65535 || rows[1].Level != 4 || rows[1].Slot != 99 {
		t.Fatalf("restored definition lost historical progress: %+v %v", rows, err)
	}
}
