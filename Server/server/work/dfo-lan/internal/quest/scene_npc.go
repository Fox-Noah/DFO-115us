package quest

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
)

// Dungeon scenes can declare literal five-cell [NPC] rows, separate from
// monster metadata and town spawns. The gateway supplies its owned run and
// source map; the client carries only the accepted quest identity.
func SceneNPCObjective(d catalog.QuestDefinition, run *dungeon.Session, maps map[uint32]catalog.ScriptRecord) (bool, error) {
	_, model, err := InitialProgress(d)
	if err != nil || model != SingleMeetNPC && model != SeekAndMeetNPC {
		return false, nil
	}
	if run == nil || !run.Loaded || run.Definition.Odyssey ||
		uint32(run.Maze.Quest) != d.ID && (mainQuest(d) == 0 || uint32(run.Maze.Quest) != mainQuest(d)) {
		return true, fmt.Errorf("NPC interaction requires the owned loaded source quest maze")
	}
	npc := uint32(d.ObjectiveCells[0].Value)
	if seek, ok := SeekMeet(d); ok {
		npc = seek.NPC
	}
	script, found := maps[run.Room.Map]
	if found {
		if mapContainsNPC(script, npc) {
			return true, nil
		}
	}
	return true, fmt.Errorf("quest NPC absent from current loaded source map")
}

func (s *Service) SceneNPCTrigger(ctx context.Context, role character.Character, run *dungeon.Session, maps map[uint32]catalog.ScriptRecord, id uint16) ([]protocol.ActiveQuest, error) {
	d, sourceErr := s.Catalog.Definition(uint32(id))
	found := sourceErr == nil
	if !found {
		return nil, nil
	}
	applies, err := SceneNPCObjective(d, run, maps)
	if err != nil || !applies {
		return nil, err
	}
	_, model, _ := InitialProgress(d)
	var check DungeonObjectiveCheck
	if model == SeekAndMeetNPC {
		check.ExpectedProgress = seekMeetNPCPending
		need, _, stackOnly := s.seekMeetStacks(d)
		if !stackOnly {
			return nil, fmt.Errorf("dungeon conversation needs catalog-confirmed stack requirements")
		}
		check.Ready = func(current character.Character, stored json.RawMessage) (bool, error) {
			bag, err := inventory.ReadBag(current.State)
			if err != nil {
				return false, err
			}
			materials, err := inventory.ReadAccountMaterials(stored)
			if err != nil {
				return false, err
			}
			return seekingReady(bag, materials, need), nil
		}
	}
	if parent := s.Index().Entries[mainQuest(d)]; parent != nil && isSequence(parent.Model) {
		plan, err := s.sequencePlan(s.definition(parent.ID))
		if err != nil {
			return nil, err
		}
		check.Sequence = &plan
	}
	if _, err := s.Local.RecordQuestDungeonObjectiveChecked(ctx, role.AccountID, role.ID, run.RunID, run.StartedAt, id, model, check); err != nil {
		return nil, err
	}
	return s.Active(ctx, role)
}
