package main

import (
	"context"
	"dfolan/internal/adventure"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/loot"
	"dfolan/internal/savecontract"
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"
)

func TestBleedingMineCurrentTimeoutAndRevivalConsumer(t *testing.T) {
	now := time.Unix(1800000000, 0)
	w := &worldSession{channelType: 106, bleedingMineStart: &bleedingMineStart{Dungeon: 100}, activeDungeon: &dungeon.Session{Definition: catalog.DungeonDefinition{ID: 100, TimeoutSeconds: 123}, Loaded: true}, loot: &loot.Service{BleedingMine: &loot.BleedingMineRewards{RevivalSeconds: 17}}}
	packets := w.bleedingMineTimer(now)
	if len(packets) != 1 || binary.LittleEndian.Uint32(packets[0].Payload) != 123000 {
		t.Fatal("current DGN timeout did not reach actual timer")
	}
	if _, err := w.reviveBleedingMine(nil, []byte{1}, now); err != nil {
		t.Fatal(err)
	}
	if w.bleedingMineStart.Deadline.Sub(now) != 106*time.Second {
		t.Fatal("current CTP revival cost not consumed")
	}
	if packets, err := w.reviveBleedingMine(nil, []byte{1}, now); err != nil || len(packets) != 0 {
		t.Fatal("replayed revive charged again")
	}
}

func TestBleedingMineCurrentStageAndMaximumConsumers(t *testing.T) {
	ctx := context.Background()
	fixture, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fixture.Close() })
	store := fixture.Storage()
	if err = store.MigrateBleedingMine(ctx); err != nil {
		t.Fatal(err)
	}
	account, err := store.DevelopmentAccount(ctx, "mine-current")
	if err != nil {
		t.Fatal(err)
	}
	role, err := store.CreateCharacter(ctx, database.Character{AccountID: account, Name: "MineCurrent", ConfigVersion: savecontract.Identity(), State: json.RawMessage(`{"level":100,"future":{"keep":true}}`), Request: []byte{0}}, 24)
	if err != nil {
		t.Fatal(err)
	}
	r := &loot.BleedingMineRewards{Groups: []loot.BleedingMineGroup{{Difficulty: "local", Dungeons: []uint32{100, 101}, Fame: []uint32{0, 0}, StageBoxes: []uint32{80, 81}, GroupBox: 82, CombineChance: 6}}, Items: map[uint32]catalog.LootItem{42: {ID: 42, Kind: "stackable", StackableType: "[etc]", StackLimit: 1000}}, Boxes: map[uint32][]loot.BleedingMineDraw{81: {{Draws: 1, Candidates: []loot.BleedingMineChoice{{Template: 42, Count: 1, Weight: 1}}}}}}
	r.Combine.Maximum = 7
	r.Combine.Stackable = map[string][]uint32{"rare list": {42}, "rare rate": {50, 0, 0, 0}}
	w := &worldSession{account: account, role: role, store: store, characters: &character.Service{Store: store}, channelType: 106, loot: &loot.Service{BleedingMine: r, Catalog: catalog.LootCatalog{Items: r.Items}}, bleedingMineRoster: []int64{role.ID}, bleedingMineStart: &bleedingMineStart{Group: 0, Stage: 1, Dungeon: 101, Week: adventure.SeasonWeek(time.Now()), Members: [4]int64{role.ID}, StageStarted: time.Now().Add(-time.Second), Deadline: time.Now().Add(time.Minute)}, activeDungeon: &dungeon.Session{Definition: catalog.DungeonDefinition{ID: 101}}}
	w.activeDungeon.MarkCompleted()
	if _, err = w.completeBleedingMineStage(); err != nil {
		t.Fatal(err)
	}
	if len(w.bleedingMineStart.StageResult) != 26 || w.bleedingMineStart.StageResult[13] != 1 {
		t.Fatal("two-stage current route did not end at stage1")
	}
	if err = w.freezeBleedingMineStage(ctx); err != nil {
		t.Fatal(err)
	}
	s, err := w.updateBleedingMineRewards(ctx, func(s *bleedingMineRewardState) ([]database.MailAsset, error) { return nil, nil })
	if err != nil || len(s.Cards) != 1 || s.Cards[0].Template != 42 || !s.Stages[0][1] {
		t.Fatalf("current typed stage box/once guard lost: %v", err)
	}
	w.bleedingMineStart = nil
	w.activeDungeon = nil
	_, err = w.updateBleedingMineRewards(ctx, func(s *bleedingMineRewardState) ([]database.MailAsset, error) {
		s.Cards = append(s.Cards, s.Cards[0])
		s.Completed[0] = true
		s.CombineEarned = 7
		s.CombineUsed = 6
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	p := make([]byte, 21)
	binary.LittleEndian.PutUint32(p[17:], 1)
	packets, err := w.composeBleedingMineRewards(ctx, p, []byte{4})
	if err != nil {
		t.Fatal(err)
	}
	var profile []byte
	for _, packet := range packets {
		if packet.ID == 2703 {
			profile = packet.Payload
		}
	}
	if len(profile) != 194 || binary.LittleEndian.Uint32(profile[185:]) != 0 || binary.LittleEndian.Uint32(profile[189:]) != 7 {
		t.Fatal("source maximum7 did not reach composition/profile consumer")
	}
	if _, err = w.composeBleedingMineRewards(ctx, p, []byte{4}); err != nil {
		t.Fatal("saved composition replay refused")
	}
	if _, err = w.composeBleedingMineRewards(ctx, p, []byte{5}); err == nil {
		t.Fatal("source maximum did not limit new composition")
	}
	// A legitimate lower current maximum must preserve old earned/cards state,
	// while projecting zero remaining current-policy attempts.
	r.Combine.Maximum = 2
	s, err = w.updateBleedingMineRewards(ctx, func(s *bleedingMineRewardState) ([]database.MailAsset, error) { return nil, nil })
	if err != nil || s.CombineEarned != 7 || s.CombineUsed != 7 {
		t.Fatal("changed current maximum destroyed old progress")
	}
	profile = protocol.BleedingMineProfile([3]protocol.BleedingMineTeam{})
	bleedingMineRewardProfile(profile, s, r.Combine.Maximum)
	if binary.LittleEndian.Uint32(profile[185:]) != 0 {
		t.Fatal("current maximum projected impossible remaining attempts")
	}
}
