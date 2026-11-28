package main

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/testfixture"
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDungeonClearGrowthLeavesCloneAvatarsAttached(t *testing.T) {
	client, _ := townArrivalCompletionClient(t)
	w := client.worldState
	pc, err := catalog.LoadProgression(testfixture.ProgressionPath(t))
	require.NoError(t, err)
	pc.Source = w.quests.Catalog.Source
	professions, err := catalog.LoadCharacters("../../configs/characters.skycastle-release.json")
	require.NoError(t, err)
	professions.Source = pc.Source
	rules, err := character.LoadGrowthRules("../../configs/experience.compat90.json")
	require.NoError(t, err)
	w.progression = &character.ProgressionService{Store: w.store, Catalog: pc, Professions: professions, Rules: rules}
	w.quests = nil
	growth := &inventory.CustomOptionGrowth{Thresholds: []uint16{0, 100, 250}, ByFamily: map[string][]uint16{"white": {10000, 10001, 10002}},
		LevelByID: map[uint16]int{10000: 1, 10001: 2, 10002: 3}, ClearExperience: 40, DifficultyExperience: 10}
	options := &inventory.CustomOptionCatalog{Growth: growth, Policies: map[uint16]inventory.CustomOptionPolicy{}}
	for _, id := range []uint16{10000, 10001, 10002} {
		options.Policies[id] = inventory.CustomOptionPolicy{Job: "all", Family: "white"}
	}
	inventory.SetCustomGrowthSource(options)
	t.Cleanup(func() { inventory.SetCustomGrowthSource(nil) })
	state := character.State{SourcePath: professions.Professions[0].Path, SourceSHA256: professions.Professions[0].RawSHA256,
		InitialSkills: professions.Professions[0].InitialSkills, Level: 22, Experience: pc.Thresholds[20], Attributes: professions.Professions[0].InitialAttributes}
	raw, err := json.Marshal(state)
	require.NoError(t, err)
	row := protocol.OrdinaryItem(12, 100, 0)
	binary.LittleEndian.PutUint16(row[127:], 10000)
	raw, err = inventory.SaveBag(raw, inventory.Bag{Version: "ordinary-bag-v1", Worn: []inventory.BagEquipment{
		{Slot: 3, Template: 517500000},
		{Slot: 12, Template: 100, Durability: 40, Record: row[:], CustomOptionsVersion: 2, CustomOptionsTemplate: 100, CustomOptionGrowthVersion: 3, CustomOptionExperience: []uint16{99, 0, 0, 0}},
	}})
	require.NoError(t, err)
	role, _, err := w.store.CommitCharacterEvent(context.Background(), w.account, w.role.ID, w.role.ConfigVersion, "fixture:clear-growth", "fixture-v1",
		func(database.Character) (json.RawMessage, json.RawMessage, error) {
			return raw, json.RawMessage(`{}`), nil
		})
	require.NoError(t, err)
	role.WireID = w.role.WireID
	w.role = role
	monster := protocol.DungeonMonster{Entity: 1, Template: 100, Level: 15, Rank: 3, Team: 100}
	room := catalog.DungeonRoom{Map: 10, Boss: true}
	w.activeDungeon = &dungeon.Session{RunID: "00112233445566778899aabbccddeeff", StartedAt: time.Now().Add(-time.Second), Loaded: true,
		Definition: catalog.DungeonDefinition{ID: 3, BasisLevel: 1, NoFatigue: true}, Room: room, Maze: catalog.DungeonMaze{Rooms: []catalog.DungeonRoom{room}},
		Monsters: []protocol.DungeonMonster{monster}, Dead: map[uint16]bool{1: true}, Visited: map[uint32][]protocol.DungeonMonster{10: {monster}}}
	require.NoError(t, w.activeDungeon.BossCheck(protocol.BossCheckRequest{Actor: role.WireID, Target: 1}, role.WireID))
	w.completionSent = true
	request := make([]byte, 113)
	request[3] = 1
	binary.LittleEndian.PutUint16(request[4:], role.WireID)
	plan, err := w.dungeonResult(request)
	require.NoError(t, err)
	found := false
	for _, packet := range plan {
		if packet.Name != "custom_option_growth_worn" {
			continue
		}
		found = true
		p := packet.Payload
		require.Len(t, p, 3+protocol.CurrentItemRecordSize)
		require.Equal(t, byte(3), p[0])
		require.Equal(t, uint16(1), binary.LittleEndian.Uint16(p[1:]))
		require.Equal(t, uint16(12), binary.LittleEndian.Uint16(p[3:]))
		require.Equal(t, uint16(10001), binary.LittleEndian.Uint16(p[3+127:]))
	}
	require.True(t, found, "clear must publish the grown option on ordinary equipment")
	bag, err := inventory.ReadBag(w.role.State)
	require.NoError(t, err)
	require.Equal(t, uint32(517500000), bag.Worn[0].Template)
	require.Equal(t, uint16(100), bag.Worn[1].CustomOptionExperience[0])
}
