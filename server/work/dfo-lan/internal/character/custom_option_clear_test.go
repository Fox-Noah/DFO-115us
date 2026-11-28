package character

import (
	"bytes"
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"
)

func TestCustomOptionGrowthCommitsWithClearAndDoesNotRepeat(t *testing.T) {
	s := advancementProgressionService(t)
	role := ordinaryAdvancedRole(t, s, 12, 0)
	g := &inventory.CustomOptionGrowth{Thresholds: []uint16{0, 100, 250, 450, 700, 1000, 1400, 1900, 2500, 3200, 4000, 5000, 6200, 7600, 9200},
		ByFamily: map[string][]uint16{}, LevelByID: map[uint16]int{}, ClearExperience: 40, DifficultyExperience: 10}
	options := &inventory.CustomOptionCatalog{Growth: g, Policies: map[uint16]inventory.CustomOptionPolicy{}}
	for level := 1; level <= 15; level++ {
		id := uint16(10000 + level - 1)
		g.ByFamily["white"] = append(g.ByFamily["white"], id)
		g.LevelByID[id] = level
		options.Policies[id] = inventory.CustomOptionPolicy{Job: "all", Family: "white"}
	}
	inventory.SetCustomGrowthSource(options)
	defer inventory.SetCustomGrowthSource(nil)
	row := protocol.OrdinaryItem(12, 100, 0)
	binary.LittleEndian.PutUint16(row[127:], 10000)
	item := inventory.BagEquipment{Slot: 12, Template: 100, Durability: 40, Record: row[:],
		CustomOptionsVersion: 2, CustomOptionsTemplate: 100, CustomOptionExperience: []uint16{90, 0, 0, 0}}
	var err error
	role.State, err = inventory.SaveBag(role.State, inventory.Bag{Version: "ordinary-bag-v1", Worn: []inventory.BagEquipment{item}})
	if err != nil {
		t.Fatal(err)
	}
	store := &difficultyExperienceStore{role: role, receipts: map[string]json.RawMessage{}}
	s.Store = store
	s.Catalog.DifficultyRates = []float32{1.3, 2, 2.5, 3, 4}
	s.Catalog.RankThresholds = []byte{50}
	s.Catalog.ClearRankRates = []float32{0.1}
	s.Catalog.Scripts["n_quest/questparameter.etc"] = catalog.ScriptRecord{Cells: []pvf.Token{{Type: 3, Text: "[exp reward table]"}, {Type: 0, Value: 100}, {Type: 0, Value: -1}}}
	monster := protocol.DungeonMonster{Entity: 1, Template: 100, Level: 15, Rank: 3, Team: 100}
	room := catalog.DungeonRoom{Map: 10, Boss: true}
	run := &dungeon.Session{RunID: "00112233445566778899aabbccddeeff", StartedAt: time.Now().Add(-time.Second),
		Definition: catalog.DungeonDefinition{ID: 3, BasisLevel: 1}, Room: room, Maze: catalog.DungeonMaze{Rooms: []catalog.DungeonRoom{room}},
		Loaded: true, Monsters: []protocol.DungeonMonster{monster}, Dead: map[uint16]bool{1: true}, Visited: map[uint32][]protocol.DungeonMonster{10: {monster}}}
	if err = run.BossCheck(protocol.BossCheckRequest{Actor: role.WireID, Target: 1}, role.WireID); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	next, receipt, applied, err := s.Clear(context.Background(), role, run, 50, now)
	if err != nil || !applied || receipt.CustomOptionExperienceGained != 40 {
		t.Fatalf("clear=%+v applied=%v err=%v", receipt, applied, err)
	}
	bag, err := inventory.ReadBag(next.State)
	if err != nil || bag.Worn[0].CustomOptionExperience[0] != 130 || binary.LittleEndian.Uint16(bag.Worn[0].Record[127:]) != 10001 {
		t.Fatal("clear did not persist the level2 effect and remaining experience", err)
	}
	committed := bytes.Clone(next.State)
	replay, _, applied, err := s.Clear(context.Background(), next, run, 50, now)
	if err != nil || applied || !bytes.Equal(replay.State, committed) || len(store.receipts) != 1 {
		t.Fatal("repeated settlement granted growth twice", err)
	}
}
