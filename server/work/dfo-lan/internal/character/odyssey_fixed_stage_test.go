package character

import (
	"bytes"
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"encoding/json"
	"slices"
	"testing"
)

func completedOdysseyRun(t *testing.T, id uint32, runID string) *dungeon.Session {
	t.Helper()
	run := &dungeon.Session{RunID: runID, Loaded: true,
		Definition: catalog.DungeonDefinition{ID: id, Odyssey: true},
		Room:       catalog.DungeonRoom{Boss: true}, Monsters: []protocol.DungeonMonster{{Entity: 4096, Rank: 3}},
		Dead: map[uint16]bool{}, Unowned: map[uint16]bool{}}
	if _, err := run.ConfirmDeath(4096, 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := run.BossCheck(protocol.BossCheckRequest{Actor: 1, Target: 4096}, 1); err != nil {
		t.Fatal(err)
	}
	return run
}

func TestOdysseyFixedStagePreservesExtraExperienceAndPaysOnceAcrossRuns(t *testing.T) {
	s, role := odysseyGrowthFixture(t)
	s.Rules.LevelCap = 100
	s.Odyssey.EntryLevels = map[uint32]byte{100004934: 1}
	s.Odyssey.ClearLevels = map[uint32]byte{100004934: 3}
	role = completionState(t, role, map[string]any{"experience": uint64(100), "untouched": "keep"})
	f := &completionStore{role: role, paid: map[string]bool{}}
	s.Store = f
	run := completedOdysseyRun(t, 100004934, "0123456789abcdef0123456789abcdef")
	// The caller is stale; only the row inside the transaction supplies EXP.
	stale := completionState(t, role, map[string]any{"experience": uint64(0)})
	next, applied, err := s.OdysseyClear(context.Background(), stale, run)
	if err != nil || !applied {
		t.Fatal(applied, err)
	}
	var state State
	_ = json.Unmarshal(next.State, &state)
	if state.Level != 3 || state.Experience != s.Catalog.Thresholds[1]+100 {
		t.Fatal("stage consumed existing progress as a top-up", state.Level, state.Experience)
	}
	run.RunID = "fedcba9876543210fedcba9876543210"
	// Current rule edits and a new owned run must not reopen a paid stage.
	s.Odyssey.ClearLevels[100004934] = 10
	again, applied, err := s.OdysseyClear(context.Background(), stale, run)
	if err != nil || applied || !bytes.Equal(next.State, again.State) || len(f.paid) != 1 {
		t.Fatal("stage replay paid twice", applied, err)
	}
	if !f.paid["odyssey-stage-reward:100004934"] {
		t.Fatal("stage receipt was keyed by run")
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(again.State, &fields)
	if string(fields["untouched"]) != `"keep"` {
		t.Fatal("unrelated saved state lost")
	}
	run.Loaded = false
	if _, _, err = s.OdysseyClear(context.Background(), stale, run); err == nil {
		t.Fatal("unloaded run accepted")
	}
}

func TestOdysseyJournalPreservesHistoricalClears(t *testing.T) {
	s, role := odysseyGrowthFixture(t)
	s.Odyssey.EntryLevels = map[uint32]byte{100004934: 1, 100004936: 3}
	s.Odyssey.ClearLevels = map[uint32]byte{100004934: 3, 100004936: 10}
	role = completionState(t, role, map[string]any{
		"odyssey_completed_dungeons": []uint32{100004934, 100004935},
		"dungeon_best_times":         map[string]uint32{"100004935:normal:solo": 1234}, "untouched": 42,
	})
	p, err := s.OdysseyProgressPayload(role)
	if err != nil || binary.LittleEndian.Uint32(p) != 100004934 || binary.LittleEndian.Uint32(p[4:]) != 0 {
		t.Fatal("retired encounter leaked into current journal", p, err)
	}
	role.State, err = s.saveOdysseyCompletion(role, 100004936)
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Completed []uint32          `json:"odyssey_completed_dungeons"`
		Times     map[string]uint32 `json:"dungeon_best_times"`
		Untouched int               `json:"untouched"`
	}
	_ = json.Unmarshal(role.State, &state)
	if !slices.Equal(state.Completed, []uint32{100004934, 100004935, 100004936}) || state.Times["100004935:normal:solo"] != 1234 || state.Untouched != 42 {
		t.Fatal("journal projection rewrote saved history", state)
	}
	// Restoring a historical encounter to the source makes it visible again;
	// its saved completion still prevents the new fixed reward from paying.
	s.Odyssey.EntryLevels[100004935], s.Odyssey.ClearLevels[100004935] = 1, 3
	p, err = s.OdysseyProgressPayload(role)
	if err != nil || binary.LittleEndian.Uint32(p[4:]) != 100004935 {
		t.Fatal("restored encounter lost its saved completion", p, err)
	}
	next, gain, err := s.ApplyOdysseyStage(role, 100004935)
	if err != nil || gain != 0 || !bytes.Equal(next.State, role.State) {
		t.Fatal("restored completed encounter paid again", gain, err)
	}
}

func TestOdysseyGraduationRequiresWholeCurrentStoryAndKeepsLegacyGraduate(t *testing.T) {
	s, role := currentOdysseyRewardFixture(t, 100)
	s.Odyssey.ClearLevels = map[uint32]byte{98: 90, 99: 100}
	s.Chapters.Chapters[0].Dungeons = []uint32{98, 99}
	// The final alone does not stand in for the journal's earlier encounters.
	if ready, err := s.OdysseyGraduationReady(role); err != nil || ready {
		t.Fatal("early cap/final bypassed story", ready, err)
	}
	if _, _, err := s.ApplyOdysseyGraduation(role); err == nil {
		t.Fatal("incomplete story graduated")
	}
	if _, _, _, err := s.ApplyOdysseyHonorMail(role, false); err == nil {
		t.Fatal("incomplete story received honor")
	}
	role = completionState(t, role, map[string]any{"odyssey_completed_dungeons": []uint32{98, 99}})
	if ready, err := s.OdysseyGraduationReady(role); err != nil || !ready {
		t.Fatal("complete current route blocked", ready, err)
	}
	legacy := completionState(t, role, map[string]any{"level": 115, "odyssey_graduated": true, "odyssey_completed_dungeons": []uint32{77}})
	if ready, err := s.OdysseyGraduationReady(legacy); err != nil || !ready {
		t.Fatal("paid legacy graduate required replay", ready, err)
	}
	if _, _, _, err := s.ApplyOdysseyHonorMail(legacy, true); err != nil {
		t.Fatal("legacy paid receipt rejected", err)
	}
	s.Chapters = nil
	if ready, err := s.OdysseyGraduationReady(role); err == nil || ready {
		t.Fatal("missing current journal guessed completion", ready, err)
	}
}
