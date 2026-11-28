package quest

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"reflect"
	"sort"
	"testing"
	"time"
)

type underClearReceiptFixture struct {
	LocalStore
	quests []uint16
	models []string
}

func (s *underClearReceiptFixture) RecordQuestDungeonObjective(_ context.Context, _, _ int64, run string, started time.Time, qid uint16, model string) (bool, error) {
	s.quests = append(s.quests, qid)
	s.models = append(s.models, model)
	return true, nil
}

func TestCurrentStoryUnderClearSourceAndRoute(t *testing.T) {
	// Read both sides from the current archive. The immutable historical quest
	// snapshot has different local levels and an earlier UnderClear consumer.
	quests, err := catalog.ImportQuests(catalog.OpenNativeArchive(t))
	if err != nil {
		t.Fatal(err)
	}
	dungeons := catalog.LoadNativeFullDungeons(t)
	x := BuildIndex(quests)
	var supported []uint32
	for id, q := range quests.Quests {
		if _, ok := ConditionUnderClearObjective(q); ok {
			supported = append(supported, id)
		}
	}
	sort.Slice(supported, func(i, j int) bool { return supported[i] < supported[j] })
	if !reflect.DeepEqual(supported, []uint32{3543, 13130}) {
		t.Fatalf("unexpected subtype-11 source forms: %v", supported)
	}
	for _, id := range supported {
		t.Run(quests.Quests[id].Script.Path, func(t *testing.T) {
			q := quests.Quests[id]
			objective, ok := UnderClear(q)
			en := x.Entries[id]
			if !ok || en == nil || !en.Implemented || !en.RewardUsable || en.Model != objective.Model || en.Initial != 1 || en.MinimumLevel != q.MinimumLevel {
				t.Fatalf("quest %d current source form unavailable: %+v", id, en)
			}
			if q.MinimumLevel == 0 || q.MinimumLevel >= 100 {
				t.Fatalf("quest %d lost the current local story level: %d", id, q.MinimumLevel)
			}
			pre := uint32(3540)
			if id == 13130 {
				pre = 13128
			}
			if !prerequisitesMet(en.PrerequisiteGroups, map[uint32]string{pre: "completed"}) || prerequisitesMet(en.PrerequisiteGroups, map[uint32]string{pre: "accepted"}) {
				t.Fatalf("quest %d completed prerequisite gate changed", id)
			}
			request := protocol.DungeonSelection{ID: objective.Dungeon, Difficulty: 1, Party: 65535, Quest: id}
			accepted := map[uint16]bool{uint16(id): true}
			run, err := dungeon.Select(dungeons, request, 115, accepted)
			if err != nil {
				t.Fatal(err)
			}
			if uint32(run.Maze.Quest) != id || run.Definition.ID != objective.Dungeon {
				t.Fatalf("quest %d selected a foreign source route", id)
			}
			if _, err := dungeon.Select(dungeons, request, 115, nil); err == nil {
				t.Fatal("unaccepted source quest bypassed route gate")
			}
			badDifficulty := request
			badDifficulty.Difficulty = 6
			if _, err := dungeon.Select(dungeons, badDifficulty, 115, accepted); err == nil {
				t.Fatal("unsupported difficulty bypassed route gate")
			}
			receipt := &underClearReceiptFixture{}
			service := &Service{Catalog: quests, Local: receipt}
			role := character.Character{ID: 1, AccountID: 1}
			if _, err := service.MapClear(context.Background(), role, run, quests.Source.SaveIdentity()); err == nil || len(receipt.quests) != 0 {
				t.Fatal("uncompleted run settled objective")
			}
			// Clear fixture rooms through the actual movement API. This preserves
			// server-owned coordinate evidence; assigning Visited map IDs alone does not.
			occupied := map[[2]byte]bool{}
			for _, room := range run.Maze.Rooms {
				if room.Map > 0 {
					occupied[[2]byte{room.X, room.Y}] = true
				}
			}
			visited := map[[2]byte]bool{}
			clearRoom := func() {
				run.Loaded = true
				for _, m := range run.Monsters {
					run.Dead[m.Entity] = true
				}
				visited[[2]byte{run.Room.X, run.Room.Y}] = true
			}
			clearRoom()
			for len(visited) < len(occupied) {
				start := [2]byte{run.Room.X, run.Room.Y}
				queue := [][2]byte{start}
				seen := map[[2]byte]bool{start: true}
				parent := map[[2]byte][2]byte{}
				var target [2]byte
				found := false
				for len(queue) > 0 && !found {
					at := queue[0]
					queue = queue[1:]
					if !visited[at] {
						target = at
						found = true
						break
					}
					for next := range occupied {
						dx, dy := int(next[0])-int(at[0]), int(next[1])-int(at[1])
						if !seen[next] && dx*dx+dy*dy == 1 {
							seen[next] = true
							parent[next] = at
							queue = append(queue, next)
						}
					}
				}
				if !found {
					t.Fatalf("quest %d source route contains unreachable base coordinates", id)
				}
				var path [][2]byte
				for at := target; at != start; at = parent[at] {
					path = append(path, at)
				}
				for i := len(path) - 1; i >= 0; i-- {
					next, err := run.Move(dungeons, path[i])
					if err != nil {
						t.Fatal(err)
					}
					run = next
					clearRoom()
				}
			}
			if run.ClearedBaseRoomCount() != run.OccupiedBaseRoomCount() {
				t.Fatalf("quest %d base evidence incomplete", id)
			}
			run.MarkCompleted()
			need := int(objective.Rooms) + 1
			if objective.Rooms == -1 {
				need = run.OccupiedBaseRoomCount()
			}
			if need < 1 || run.ClearedBaseRoomCount() < need {
				t.Fatalf("quest %d source room condition exceeds its route", id)
			}
			if err := service.settleUnderClear(context.Background(), role, run); err != nil || !reflect.DeepEqual(receipt.quests, []uint16{uint16(id)}) || receipt.models[0] != objective.Model {
				t.Fatalf("quest %d current underClear consumer receipt: %v %v", id, receipt.quests, err)
			}
			for name, changed := range map[string]func(*dungeon.Session){
				"foreign quest":   func(s *dungeon.Session) { s.Maze.Quest++ },
				"foreign dungeon": func(s *dungeon.Session) { s.Definition.ID++ },
				"odyssey":         func(s *dungeon.Session) { s.Definition.Odyssey = true },
				"missing clears": func(s *dungeon.Session) {
					*s = dungeon.Session{Definition: run.Definition, Maze: run.Maze, Room: run.Room, RunID: run.RunID, StartedAt: run.StartedAt, Loaded: true}
					s.MarkCompleted()
				},
			} {
				copy := *run
				changed(&copy)
				receipt.quests = nil
				receipt.models = nil
				if err := service.settleUnderClear(context.Background(), role, &copy); err != nil || len(receipt.quests) != 0 {
					t.Fatalf("quest %d %s run settled: %v %v", id, name, receipt.quests, err)
				}
			}
			// Keep the source-consistency rejection: an impossible required room count
			// must not be satisfied merely because the final boss was completed.
			bad := q
			bad.ObjectiveCells = append(bad.ObjectiveCells[:0:0], q.ObjectiveCells...)
			bad.ObjectiveCells[2].Value = int32(run.OccupiedBaseRoomCount())
			isolated := &Service{Catalog: catalog.QuestCatalog{Quests: map[uint32]catalog.QuestDefinition{id: bad}}, Local: receipt}
			receipt.quests = nil
			if err := isolated.settleUnderClear(context.Background(), role, run); err != nil || len(receipt.quests) != 0 {
				t.Fatalf("quest %d accepted impossible source room requirement", id)
			}
		})
	}
}
