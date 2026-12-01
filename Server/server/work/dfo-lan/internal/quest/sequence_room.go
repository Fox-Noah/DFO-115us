package quest

import (
	"context"
	"dfolan/internal/character"
	"dfolan/internal/dungeon"
)

// RoomClear consumes a verified current room event for a source-owned hidden
// sequence step. It never gives a future step a retrospective map clear.
// The gateway settles and publishes that step before sending the next room.
func (s *Service) RoomClear(ctx context.Context, role character.Character, run *dungeon.Session, source string) (bool, error) {
	if run == nil || !run.Loaded || !run.RoomCleared() || run.Maze.Quest == 0 {
		return false, nil
	}
	x := s.Index()
	parent := x.Entries[uint32(run.Maze.Quest)]
	if parent != nil && parent.MainQuest != 0 {
		parent = x.Entries[parent.MainQuest]
	}
	if parent == nil || !parent.Implemented || !isSequence(parent.Model) {
		return false, nil
	}
	plan, err := s.sequencePlan(s.definition(parent.ID))
	if err != nil {
		return false, err
	}
	states, err := s.Store.Quests(ctx, role.AccountID, role.ID)
	if err != nil {
		return false, err
	}
	eligible := map[uint16]bool{}
	for _, id := range x.ByClearMap[run.Room.Map] {
		eligible[id] = true
	}
	for _, q := range states {
		if q.Status != "accepted" || q.Progress != 1 || q.ProgressModel != SingleClearMap {
			continue
		}
		en := x.Entries[uint32(q.ID)]
		if en == nil || !en.Implemented || en.MainQuest != parent.ID || !eligible[q.ID] || en.ID != uint32(run.Maze.Quest) && parent.ID != uint32(run.Maze.Quest) {
			continue
		}
		return s.Local.RecordQuestSequenceRoomClear(ctx, role.AccountID, role.ID, run.RunID, run.Room.Map, SingleClearMap, q.ID, plan, run.StartedAt)
	}
	return false, nil
}
