package database

import (
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/savecontract"
	"encoding/json"
	"errors"
	"testing"
)

func TestGrowthRebaseSQLiteCommitReplayAndRollback(t *testing.T) {
	store, ctx := sqlcTestStore(t)
	account, err := store.DevelopmentAccount(ctx, "growth-rebase")
	if err != nil {
		t.Fatal(err)
	}
	role, err := store.CreateCharacter(ctx, Character{AccountID: account, Name: "GrowthRebase", Request: []byte("growth"), ConfigVersion: savecontract.Identity(), State: json.RawMessage(`{"level":2,"experience":150,"experience_basis":{"level":2,"floor":100,"next":200},"attributes":{"[hp max]":100,"[mp max]":100},"skill_points":[7,9],"inventory":{"gold":321},"future":"keep"}`)}, 24)
	if err != nil {
		t.Fatal(err)
	}
	c := catalog.Progression{SkillPoints: map[uint16]uint16{}}
	for level := 2; level <= 100; level++ {
		c.Thresholds = append(c.Thresholds, uint64(level-1)*200)
		c.SkillPoints[uint16(level)] = 3
	}
	svc := character.ProgressionService{Catalog: c, Rules: character.GrowthRules{LevelCap: 100}, Professions: catalog.Characters{Professions: map[byte]catalog.Profession{0: {BaseGrowth: map[string]float32{"[hp max]": 1}}}}}
	calls := 0
	apply := func(current Character) (json.RawMessage, json.RawMessage, error) {
		calls++
		next, result, err := svc.ApplyGain(current, 100)
		if err != nil {
			return nil, nil, err
		}
		if result.Level != 3 || result.Experience != 400 || result.SkillPointGain != 3 {
			t.Fatalf("wrong award %+v", result)
		}
		return next.State, json.RawMessage(`{"gain":100}`), nil
	}
	for attempt := 0; attempt < 2; attempt++ {
		next, applied, err := store.CommitCharacterEvent(ctx, account, role.ID, savecontract.Identity(), "growth-rebase-event", "growth-rebase-v1", apply)
		if err != nil || applied != (attempt == 0) {
			t.Fatal(applied, err)
		}
		var state character.State
		if err = json.Unmarshal(next.State, &state); err != nil {
			t.Fatal(err)
		}
		if state.Level != 3 || state.Experience != 400 || state.AdventureEarnedExperience != 100 || state.SkillPoints != [2]uint16{10, 12} || state.ExperienceRebase == nil || state.ExperienceRebase.PreviousExperience != 150 {
			t.Fatal(state)
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(next.State, &fields)
		if string(fields["inventory"]) != `{"gold":321}` || string(fields["future"]) != `"keep"` {
			t.Fatal("save fields lost")
		}
		role = next
	}
	if calls != 1 {
		t.Fatal("receipt replay recomputed growth", calls)
	}
	before := append([]byte(nil), role.State...)
	// A further table edit must roll back both the adaptation and its award
	// when the owning reward transaction fails.
	for i := range svc.Catalog.Thresholds {
		svc.Catalog.Thresholds[i] *= 2
	}
	_, applied, err := store.CommitCharacterEvent(ctx, account, role.ID, savecontract.Identity(), "growth-rebase-failure", "growth-rebase-v1", func(current Character) (json.RawMessage, json.RawMessage, error) {
		if _, _, err := svc.ApplyGain(current, 10); err != nil {
			return nil, nil, err
		}
		return nil, nil, errors.New("fixture reward failure")
	})
	if err == nil || applied {
		t.Fatal("failed transaction committed", err)
	}
	db := store.engine.(*sqliteEngine).db
	var after []byte
	if err = db.QueryRowContext(ctx, `SELECT state FROM characters WHERE id=?`, role.ID).Scan(&after); err != nil || string(after) != string(before) {
		t.Fatal("growth rollback lost original save", err)
	}
	var receipts int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM character_events WHERE character_id=? AND event_key='growth-rebase-failure'`, role.ID).Scan(&receipts); err != nil || receipts != 0 {
		t.Fatal("failed reward retained receipt", receipts, err)
	}
}
