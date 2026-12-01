package database

import (
	"dfolan/internal/quest"
	"encoding/json"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func TestTownArrivalCinematicMigrationUsesAcceptedLifetimeAndBoundClear(t *testing.T) {
	for _, mode := range []string{"unviewed", "clear-only", "wrong-dungeon", "wrong-run", "completed-scene", "old-acceptance", "completed-quest"} {
		t.Run(mode, func(t *testing.T) {
			s, ctx, role := localQuestFixture(t)
			const id = 21029
			_, err := s.AcceptLocalQuestGroups(ctx, role.AccountID, role.ID, id, 1, 115, nil, 0, quest.LookCinematic)
			require.NoError(t, err)
			time.Sleep(2 * time.Millisecond) // SQLite's historical receipt timestamp has millisecond resolution.
			run := strings.Repeat("c", 32)
			if mode != "unviewed" {
				_, err = s.RecordLocalQuestMapClear(ctx, role.AccountID, role.ID, run, 100014294, "single", nil)
				require.NoError(t, err)
			}
			if mode != "unviewed" && mode != "clear-only" {
				dg := 100004400
				if mode == "wrong-dungeon" {
					dg++
				}
				proofRun := run
				if mode == "wrong-run" {
					proofRun = strings.Repeat("d", 32)
				}
				proof, err := json.Marshal(map[string]any{"Run": proofRun, "dungeon_id": dg})
				require.NoError(t, err)
				_, _, err = s.CommitCharacterEvent(ctx, role.AccountID, role.ID, role.ConfigVersion, "clear:"+run, "fixture-clear", func(c Character) (json.RawMessage, json.RawMessage, error) { return c.State, proof, nil })
				require.NoError(t, err)
			}
			if mode == "old-acceptance" {
				time.Sleep(2 * time.Millisecond)
				require.NoError(t, s.AbandonLocalQuest(ctx, role.AccountID, role.ID, id))
				_, err = s.AcceptLocalQuestGroups(ctx, role.AccountID, role.ID, id, 1, 115, nil, 0, quest.LookCinematic)
				require.NoError(t, err)
			}
			if mode == "completed-quest" {
				_, err = s.CommitLocalQuestReward(ctx, role.AccountID, role.ID, id, quest.LookCinematic, "fixture-reward", func(c Character) (json.RawMessage, json.RawMessage, error) {
					return c.State, json.RawMessage(`{}`), nil
				})
				require.NoError(t, err)
			}
			for i := 0; i < 2; i++ {
				require.NoError(t, s.MigrateTownArrivalCinematic(ctx, role.AccountID, role.ID, id, quest.LookCinematic, quest.TownArrivalCinematic, 100004400, []uint32{100014294}))
			}
			states, err := s.Quests(ctx, role.AccountID, role.ID)
			require.NoError(t, err)
			require.Len(t, states, 1)
			if mode == "completed-quest" {
				require.Equal(t, "completed", states[0].Status)
				require.Equal(t, quest.LookCinematic, states[0].ProgressModel)
			} else {
				require.Equal(t, quest.TownArrivalCinematic, states[0].ProgressModel)
				want := uint32(1)
				if mode == "completed-scene" {
					want = 0
				}
				require.Equal(t, want, states[0].Progress)
			}
		})
	}
}
