package main

import (
	"bytes"
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"encoding/json"
	"testing"
)

type commandSaveStore struct {
	character.Store
	role    database.Character
	commits int
}

func (s *commandSaveStore) CommitCharacterEvent(_ context.Context, _, _ int64, _, _, _ string,
	apply func(character.Character) (json.RawMessage, json.RawMessage, error)) (character.Character, bool, error) {
	raw, _, err := apply(s.role)
	if err != nil {
		return s.role, false, err
	}
	s.role.State = raw
	s.commits++
	return s.role, true, nil
}

func commandRestoreFixture(t *testing.T) (*character.Service, *commandSaveStore, *worldSession) {
	t.Helper()
	st := character.State{Level: 60, Advancement: 4, AdvancementRevision: 6, Awakening: 2,
		InitialSkills:     []int32{7, 1, 1},
		LearnedSkills:     [2]map[uint16]byte{{130: 1}, {130: 1}},
		SkillCommands:     []byte{2, 7, 0, 2, 1, 4, 130, 0, 2, 0, 4},
		AdvancementBuilds: map[byte]character.AdvancementSkillBuild{3: {SkillCommands: []byte{1, 7, 0, 1, 8}}},
	}
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	role := database.Character{ID: 2, AccountID: 1, Profession: 12, State: raw}
	store := &commandSaveStore{role: role}
	cs := &character.Service{Store: store, Catalog: catalog.Characters{Professions: map[byte]catalog.Profession{
		12: {InitialSkills: st.InitialSkills, SkillCommands: map[uint16][]uint32{7: {0, 5}, 130: {3, 4}}},
	}}}
	return cs, store, &worldSession{role: role}
}

func TestAdvancementCommandResetPreservesSavedSnapshotAndThenAllowsEdits(t *testing.T) {
	cs, store, w := commandRestoreFixture(t)
	before := append([]byte(nil), w.role.State...)
	w.advancementCommandReset.begin(w.role)
	if !w.advancementCommandReset.receiveDefault(w.role) {
		t.Fatal("native332 not recognized")
	}
	var session skillSession
	// This is the exact reduced snapshot observed immediately after every777.
	count, stored, err := session.saveCommands(cs, w, []byte{1, 7, 0, 2, 1, 4})
	if err != nil || stored || count != 1 || store.commits != 0 || !bytes.Equal(before, w.role.State) {
		t.Fatal("job-change cleanup overwrote saved commands", count, stored, err, store.commits)
	}
	// The standard refresh after331 has the original command vector available.
	payload, err := cs.EntrySkills(w.role)
	if err != nil || !bytes.Contains(payload, []byte{0x20, 0, 0x20, 4}) {
		t.Fatal("saved command not projected", err)
	}
	manual := []byte{2, 7, 0, 2, 1, 4, 130, 0, 3, 3, 0, 4}
	_, stored, err = session.saveCommands(cs, w, manual)
	if err != nil || !stored || store.commits != 1 {
		t.Fatal("manual edit blocked", stored, err)
	}
	var st character.State
	json.Unmarshal(w.role.State, &st)
	if !bytes.Equal(st.SkillCommands, manual) || !bytes.Equal(st.AdvancementBuilds[3].SkillCommands, []byte{1, 7, 0, 1, 8}) {
		t.Fatal("manual edit or other profession lost", st)
	}
	// A later player-selected all-default operation remains an ordinary empty
	// snapshot. It must not be protected as another automatic reset.
	if w.advancementCommandReset.receiveDefault(w.role) {
		t.Fatal("manual332 treated as transition")
	}
	_, stored, err = session.saveCommands(cs, w, []byte{0})
	if err != nil || !stored || store.commits != 2 {
		t.Fatal("manual default blocked", stored, err)
	}
	st = character.State{}
	json.Unmarshal(w.role.State, &st)
	if !bytes.Equal(st.SkillCommands, []byte{0}) {
		t.Fatal("manual reset did not clear commands")
	}
}

func TestAdvancementCommandResetIsScopedAndRequiresNativePair(t *testing.T) {
	cs, store, w := commandRestoreFixture(t)
	var session skillSession
	w.advancementCommandReset.begin(w.role)
	// No preceding332: this is a normal user save, not a reset to discard.
	_, stored, err := session.saveCommands(cs, w, []byte{1, 7, 0, 1, 8})
	if err != nil || !stored || store.commits != 1 {
		t.Fatal(stored, err)
	}
	w.advancementCommandReset.begin(w.role)
	other := w.role
	other.ID++
	if w.advancementCommandReset.receiveDefault(other) {
		t.Fatal("another character consumed pending reset")
	}
	w.advancementCommandReset.begin(w.role)
	var st character.State
	json.Unmarshal(w.role.State, &st)
	st.AdvancementRevision++
	other = w.role
	other.State, _ = json.Marshal(st)
	if w.advancementCommandReset.receiveDefault(other) {
		t.Fatal("later advancement consumed old reset")
	}
	if !observedGameRequest(331) || !observedGameRequest(332) {
		t.Fatal("native pair falls under unknown-command sampling")
	}
}
