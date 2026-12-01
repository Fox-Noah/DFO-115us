package main

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"testing"
)

type monsterCollectionReceiptStore struct {
	role database.Character
	keys map[string]json.RawMessage
}

func (s *monsterCollectionReceiptStore) CommitCharacterEvent(_ context.Context, _, _ int64, _, key, _ string, apply func(database.Character) (json.RawMessage, json.RawMessage, error)) (database.Character, bool, error) {
	if _, ok := s.keys[key]; ok {
		return s.role, false, nil
	}
	state, receipt, err := apply(s.role)
	if err != nil {
		return s.role, false, err
	}
	if !json.Valid(state) || !json.Valid(receipt) {
		return s.role, false, fmt.Errorf("invalid event JSON")
	}
	s.role.State, s.keys[key] = state, receipt
	return s.role, true, nil
}

func TestMonsterCollectionMultipleUpgradeStagesAndSavedStateReplay(t *testing.T) {
	initial := json.RawMessage(`{"monster_collection":{"levels":{},"pieces":{"10":20}},"future":{"keep":true}}`)
	store := &monsterCollectionReceiptStore{role: database.Character{ID: 7, AccountID: 3, State: initial}, keys: map[string]json.RawMessage{}}
	w := &worldSession{role: store.role, mcollection: &catalog.MonsterCollection{Collections: []catalog.MonsterCollectionEntry{{No: 1, Grades: []catalog.MonsterCollectionGrade{{Piece: 10, Count: 5}, {Piece: 10, Count: 6}}}}, Pieces: []catalog.MonsterCollectionPiece{{No: 10, Collection: 1}}}}
	r := make([]byte, 8)
	binary.LittleEndian.PutUint32(r, 1)
	for _, wantLevel := range []uint32{1, 2} {
		plan, err := w.monsterCollectionUpgrade(store, r)
		if err != nil || len(plan) != 3 || plan[2].Payload[0] != 1 || binary.LittleEndian.Uint32(plan[2].Payload[5:]) != wantLevel {
			t.Fatalf("stage %d: %v %v", wantLevel, plan, err)
		}
	}
	beforeReplay := store.role.State
	w.role.State = initial // reconnect callback using the same earlier revision
	plan, err := w.monsterCollectionUpgrade(store, r)
	if err != nil || len(plan) != 2 || plan[0].ID != 2201 || binary.LittleEndian.Uint32(plan[1].Payload[5:]) != 2 {
		t.Fatalf("replay: %v %v", plan, err)
	}
	if string(store.role.State) != string(beforeReplay) {
		t.Fatal("replay consumed another piece")
	}
	s, err := readMonsterCollectionState(w.role.State)
	if err != nil || s.pieces(10) != 9 || s.level(1) != 2 {
		t.Fatalf("state: %+v %v", s, err)
	}
}

func TestMonsterCollectionClaimsLaterTierAndReplaysWithoutGrant(t *testing.T) {
	initial := json.RawMessage(`{"inventory":{"version":"ordinary-bag-v1"},"monster_collection":{"levels":{"1":1}}}`)
	store := &monsterCollectionReceiptStore{role: database.Character{ID: 7, AccountID: 3, State: initial}, keys: map[string]json.RawMessage{}}
	w := &worldSession{role: store.role, mcollection: &catalog.MonsterCollection{Groups: []catalog.MonsterCollectionGroup{{No: 1, Reward: 1, Collections: []uint32{1}}}, Rewards: map[uint32][]catalog.MonsterCollectionRewardTier{1: {{At: 1, Count: 5}, {At: 2, Count: 10}}}}}
	r := make([]byte, 8)
	binary.LittleEndian.PutUint32(r, 1)
	awarder := &inventory.Awarder{}
	if _, err := w.monsterCollectionReward(store, awarder, r); err != nil {
		t.Fatal(err)
	}
	s, err := readMonsterCollectionState(w.role.State)
	if err != nil || !s.claimed(1, 1) {
		t.Fatalf("first claim: %+v %v", s, err)
	}
	s.Levels["1"] = 2
	store.role.State, err = writeMonsterCollectionState(store.role.State, s)
	if err != nil {
		t.Fatal(err)
	}
	w.role = store.role
	if _, err := w.monsterCollectionReward(store, awarder, r); err != nil {
		t.Fatal(err)
	}
	bag, err := inventory.ReadBag(w.role.State)
	if err != nil || bag.Gold != 15 {
		t.Fatalf("later tier: %+v %v", bag, err)
	}
	w.role.State = initial
	plan, err := w.monsterCollectionReward(store, awarder, r)
	if err != nil || len(plan) != 2 || plan[0].ID != 2202 {
		t.Fatalf("replay: %v %v", plan, err)
	}
	bag, err = inventory.ReadBag(w.role.State)
	if err != nil || bag.Gold != 15 {
		t.Fatalf("replay grant: %+v %v", bag, err)
	}
}
