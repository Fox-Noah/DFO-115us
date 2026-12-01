package character

import (
	"bytes"
	"dfolan/internal/game/protocol"
	"encoding/json"
	"testing"
)

func TestEntrySkillsPreservePayloadAcrossProfessionHashChange(t *testing.T) {
	s, role, state := autoSkillFixture(t)
	state.SkillSlots[0] = map[uint16]uint16{62: 200}
	state.SkillSlots[1] = map[uint16]uint16{62: 201}
	var err error
	role.State, err = json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	saved := append([]byte(nil), role.State...)
	want, err := s.EntrySkills(role)
	if err != nil {
		t.Fatal(err)
	}
	prof := s.Catalog.Professions[role.Profession]
	prof.RawSHA256 = "rebuilt-string-pool"
	s.Catalog.Professions[role.Profession] = prof
	got, err := s.EntrySkills(role)
	if err != nil {
		t.Fatalf("same profession reference rejected after hash change: %v", err)
	}
	if !bytes.Equal(got, want) || !bytes.Equal(role.State, saved) {
		t.Fatal("resource hash change altered skill payload or saved state")
	}
}

func TestEntrySkillsPreservePayloadAcrossSavedProvenanceChange(t *testing.T) {
	s, role, state := autoSkillFixture(t)
	role.State, _ = json.Marshal(state)
	want, err := s.EntrySkills(role)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"character/wrong.chr", ""} {
		state.SourcePath = path
		state.SourceSHA256 = "previous-resource-hash"
		role.ConfigVersion = "previous-catalog"
		role.State, err = json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		saved := append([]byte(nil), role.State...)
		got, err := s.EntrySkills(role)
		if err != nil || !bytes.Equal(got, want) || !bytes.Equal(role.State, saved) {
			t.Fatalf("saved provenance %q changed current profession skills: %v", path, err)
		}
	}
}

func TestEntrySkillsRejectUnknownProfession(t *testing.T) {
	s, role, state := autoSkillFixture(t)
	// Exercise skillRows' current profession membership guard independently
	// of automatic grants and the saved source metadata.
	s.Learning = nil
	role.Profession = 255
	role.State, _ = json.Marshal(state)
	if _, err := s.EntrySkills(role); err == nil {
		t.Fatal("accepted unknown current profession")
	}
}

func TestEntrySkillsKeepLedgerAndSkipSkillMissingFromCurrentProfession(t *testing.T) {
	s, role, state := autoSkillFixture(t)
	if _, ok, err := s.Learning.Definition(role.Profession, 65535); err != nil || ok {
		t.Fatalf("invalid missing-skill fixture: %v %v", ok, err)
	}
	role.State, _ = json.Marshal(state)
	want, err := s.EntrySkills(role)
	if err != nil {
		t.Fatal(err)
	}
	state.InitialSkills = append(state.InitialSkills, 65535, 1, 1)
	state.LearnedSkills[0] = map[uint16]byte{65535: 3}
	state.SkillSlots[0] = map[uint16]uint16{65535: 1}
	role.State, _ = json.Marshal(state)
	before := append([]byte(nil), role.State...)
	if err := s.PrepareRoleDetails(role); err != nil {
		t.Fatalf("legacy missing skill refused selection prewarm: %v", err)
	}
	got, err := s.EntrySkills(role)
	if err != nil || !bytes.Equal(got, want) || !bytes.Equal(role.State, before) {
		t.Fatalf("retired skill altered current projection or ledger: %v", err)
	}
	if _, err := s.ApplySkillPurchase(role, protocol.SkillPurchase{Entries: []protocol.SkillPurchaseEntry{{ID: 65535, Delta: 1}}}); err == nil {
		t.Fatal("retired skill became purchasable")
	}
}
