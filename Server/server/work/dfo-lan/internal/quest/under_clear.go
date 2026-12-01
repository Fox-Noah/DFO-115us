package quest

import (
	"context"
	"crypto/sha256"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/dungeon"
	"encoding/json"
	"fmt"
)

const BaseRoomsUnderClearPrefix = "completed-run-cleared-base-rooms-v1:"

type BaseUnderClearObjective struct {
	Dungeon uint32
	Rooms   int32
	Model   string
}

// Native subtype11 resolves -1 to the selected maze's positive base grid
// count; an explicit N requires N+1. Its native event is map construction,
// not clearing. This compatibility model deliberately requires verified
// cleared coordinates plus whole-run completion to match the source goal.
func UnderClear(d catalog.QuestDefinition) (BaseUnderClearObjective, bool) {
	c := d.ObjectiveCells
	if len(d.Pending) > 0 || d.Kind != "[condition under clear]" || reachSubtype(d) != 11 || len(c) != 3 {
		return BaseUnderClearObjective{}, false
	}
	for _, t := range c {
		if t.Type != 0 {
			return BaseUnderClearObjective{}, false
		}
	}
	if c[0].Value <= 0 || c[1].Value != -1 || c[2].Value < -1 || c[2].Value > 65534 {
		return BaseUnderClearObjective{}, false
	}
	raw, _ := json.Marshal([]int32{c[0].Value, c[1].Value, c[2].Value})
	return BaseUnderClearObjective{uint32(c[0].Value), c[2].Value, fmt.Sprintf("%s%x", BaseRoomsUnderClearPrefix, sha256.Sum256(raw))}, true
}

func (s *Service) settleUnderClear(ctx context.Context, role character.Character, run *dungeon.Session) error {
	for _, id := range s.Index().Ordered {
		d := s.definition(id)
		o, ok := UnderClear(d)
		if !ok || o.Dungeon != run.Definition.ID || run.Definition.Odyssey || uint32(run.Maze.Quest) != id {
			continue
		}
		need := int(o.Rooms) + 1
		if o.Rooms == -1 {
			need = run.OccupiedBaseRoomCount()
		}
		if need < 1 || run.ClearedBaseRoomCount() < need {
			continue
		}
		if _, err := s.Local.RecordQuestDungeonObjective(ctx, role.AccountID, role.ID, run.RunID, run.StartedAt, uint16(id), o.Model); err != nil {
			return err
		}
	}
	return nil
}
