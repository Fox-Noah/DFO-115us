package main

import (
	"bytes"
	"dfolan/internal/catalog"
	"dfolan/internal/database"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/wire"
	"dfolan/internal/world"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func classExperienceFixture(t *testing.T) (*gameConnection, *commandSaveStore, *[]map[string]any) {
	t.Helper()
	cs, store, w := commandRestoreFixture(t)
	projection := *cs
	projection.Store = nil // offline actor projection; the mutation service below counts commits
	w.characters = &projection
	w.role.WireID = 1
	w.level = 60
	w.soloPartyBootstrap = true
	w.state.Position = database.WorldPosition{Town: 38, Area: 2, X: 176, Y: 282}
	w.service = &world.Service{Catalog: catalog.WorldCatalog{Areas: map[string]catalog.WorldArea{
		"38/2": {Town: 38, Area: 2, Walkable: [][4]int32{{0, 0, 2000, 500}}},
	}}}
	// Exact current PVF records, captured through the official CLI. Parse the
	// actual source maze and map instead of inventing a passing empty catalog.
	raw, err := os.ReadFile("testdata/class-experience-source.json")
	require.NoError(t, err)
	var source map[string]catalog.ScriptRecord
	require.NoError(t, json.Unmarshal(raw, &source))
	definition, err := catalog.ParseDungeon(7142, source["dungeon"])
	require.NoError(t, err)
	w.dungeons = &catalog.DungeonCatalog{Dungeons: map[uint32]catalog.DungeonDefinition{7142: definition}, Maps: map[uint32]catalog.ScriptRecord{76032: source["map"]}}
	client, _, events := newDispatchTestClient()
	client.characters = cs
	client.worldState = w
	client.selectedCharacterID = w.role.ID
	return client, store, events
}

func experienceRequest(id uint16, body []byte) *clientRequest {
	return &clientRequest{frame: wire.Frame{Type: 1, ID: id}, verified: true, plaintext: body}
}

func TestClassExperienceNativeEntryLoadExitPreservesOwnedState(t *testing.T) {
	client, store, events := classExperienceFixture(t)
	w := client.worldState
	before := append([]byte(nil), w.role.State...)
	origin := w.state.Position
	gate, _ := hex.DecodeString("e61b000000000000")
	selection, _ := hex.DecodeString("e61b00000000000001ffff000000000000000000000000000000000000000000")
	require.Equal(t, dispatchHandled, client.dispatch(experienceRequest(15, gate)))
	require.True(t, w.classExperience)
	require.Equal(t, dispatchHandled, client.dispatch(experienceRequest(16, selection)))
	require.NotNil(t, w.activeDungeon)
	require.True(t, w.soloPartyReady, "trial party bootstrap must retain normal subsequent entry semantics")
	require.EqualValues(t, 76032, w.activeDungeon.Room.Map)
	require.Equal(t, dispatchHandled, client.dispatch(experienceRequest(37, make([]byte, 16))))
	require.True(t, w.activeDungeon.Loaded)
	require.False(t, w.activeDungeon.Completed(), "empty trial room must not enter normal clear/reward flow")
	for _, event := range *events {
		require.NotContains(t, []string{"dungeon_actor_appearance_sent", "appearance_skills_restored", "skill_commands_refreshed"}, event["kind"], "owned state must not replace the native trial actor")
	}
	// Actual mutations must be intercepted before all persistent handlers.
	for _, id := range []uint16{331, 332, 26, 29, 35, 39, 43, 46, 1421} {
		require.Equal(t, dispatchHandled, client.dispatch(experienceRequest(id, []byte{0})))
	}
	require.Zero(t, store.commits)
	require.True(t, bytes.Equal(before, w.role.State))
	*events = nil
	require.Equal(t, dispatchHandled, client.dispatch(experienceRequest(132, nil)))
	require.False(t, w.classExperience)
	require.Nil(t, w.activeDungeon)
	require.False(t, w.selectingDungeon)
	require.Equal(t, origin, w.state.Position)
	require.True(t, bytes.Equal(before, w.role.State))
	require.Zero(t, store.commits)
	var ids []uint16
	for _, event := range *events {
		if id, ok := event["id"].(uint16); ok {
			ids = append(ids, id)
		} else if id, ok := event["id"].(int); ok {
			ids = append(ids, uint16(id))
		}
	}
	require.GreaterOrEqual(t, len(ids), 2)
	require.Equal(t, []uint16{23, 24}, ids[:2], "native town transition closes the temporary actor")
	require.NotContains(t, ids, uint16(42), "C132 has no C42 acknowledgement")
	require.Contains(t, ids, uint16(19), "owned commands restore after leaving trial")
}

func TestClassExperiencePermanentConfirmationRestoresBeforeNormalTransaction(t *testing.T) {
	client, store, events := classExperienceFixture(t)
	gate, _ := hex.DecodeString("e61b000000000000")
	require.Equal(t, dispatchHandled, client.dispatch(experienceRequest(15, gate)))
	*events = nil
	require.Equal(t, dispatchNext, client.dispatchClassExperience(experienceRequest(777, nil)))
	require.False(t, client.worldState.classExperience)
	require.Nil(t, client.worldState.activeDungeon)
	require.Zero(t, store.commits, "ordinary advancement transaction owns the later explicit change")
	require.EqualValues(t, 23, (*events)[0]["id"])
}

func TestClassExperienceInvalidSelectionReturnsAndOrdinaryGateStaysSeparate(t *testing.T) {
	client, store, _ := classExperienceFixture(t)
	gate, _ := hex.DecodeString("e61b000000000000")
	require.Equal(t, dispatchHandled, client.dispatch(experienceRequest(15, gate)))
	selection, _ := hex.DecodeString("e61b00000000000001ffff000000000000000000000000000000000000000000")
	selection[8] = 0
	require.Equal(t, dispatchHandled, client.dispatch(experienceRequest(16, selection)))
	require.False(t, client.worldState.classExperience)
	require.Nil(t, client.worldState.activeDungeon)
	require.Zero(t, store.commits)
	require.Equal(t, dispatchNext, client.dispatchClassExperience(experienceRequest(15, make([]byte, 8))))
	require.False(t, dungeon.IsClassExperience(*client.worldState.dungeons, 5000))
}

func TestAdvancementResetWithout331RestoresNowAndAllowsNextManualSave(t *testing.T) {
	client, store, events := classExperienceFixture(t)
	w := client.worldState
	before := append([]byte(nil), w.role.State...)
	w.advancementCommandReset.begin(w.role)
	require.Equal(t, dispatchHandled, client.dispatch(experienceRequest(332, nil)))
	require.Zero(t, store.commits)
	require.True(t, bytes.Equal(before, w.role.State))
	var restored bool
	for _, event := range *events {
		restored = restored || event["kind"] == "skill_commands_refreshed"
	}
	require.True(t, restored, "332-only path must not wait for an absent331")
	// The real trial trace's next request was409, not331. That ends cleanup.
	w.advancementCommandReset.beforeRequest(409)
	manual := []byte{1, 7, 0, 1, 8}
	require.Equal(t, dispatchHandled, client.dispatch(experienceRequest(331, manual)))
	require.Equal(t, 1, store.commits, "first later player save must not be discarded")
	require.Equal(t, dispatchHandled, client.dispatch(experienceRequest(332, nil)))
	require.Equal(t, 2, store.commits, "manual all-default must persist even without331")
}
