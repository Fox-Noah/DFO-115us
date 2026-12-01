package quest

import (
	"context"
	"dfolan/internal/character"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
)

// Native147656500 unpacks three 9-bit condition slots. Kind25's collection
// consumer144F5AE80 sends row0 (mask0x10); NPC consumer144F62570 requires that
// slot zero, then sends row1 (mask0x20). Each source condition starts at one.
const seekMeetItemsPending uint32 = 1
const seekMeetNPCPending uint32 = 1 << 9
const seekMeetInitial = seekMeetItemsPending | seekMeetNPCPending

func seekMeetProgress(progress uint32) (uint32, error) {
	// The former flat model stored pending as1. Preserve its model identity
	// and migrate that unfinished value only; zero never reopens a reward.
	if progress == 1 {
		return seekMeetInitial, nil
	}
	switch progress {
	case 0, seekMeetNPCPending, seekMeetInitial:
		return progress, nil
	}
	return 0, fmt.Errorf("seek-and-meet trigger requires progress migration")
}

func seekMeetReady(current character.Character, stored json.RawMessage, need []ItemNeed) (bool, error) {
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

func seekMeetTransition(progress, mask uint32, ready, npcVerified bool) (uint32, error) {
	p, err := seekMeetProgress(progress)
	if err != nil {
		return 0, err
	}
	if !ready {
		return 0, fmt.Errorf("seek-and-meet source items are incomplete")
	}
	switch mask {
	case 0x10:
		return p &^ seekMeetItemsPending, nil
	case 0x20:
		if !npcVerified || p&seekMeetItemsPending != 0 {
			return 0, fmt.Errorf("seek-and-meet NPC conversation requires collected items and source NPC")
		}
		return p &^ seekMeetNPCPending, nil
	default:
		return 0, fmt.Errorf("unsupported seek-and-meet condition row")
	}
}

// The request identifies a source condition row, never a desired trigger.
// Inventory is read under the owner lock; the gateway verifies NPC presence
// against the owned town area or loaded source dungeon map.
func (s *Service) SeekMeetInteraction(ctx context.Context, role character.Character, id uint16, mask, npc uint32) error {
	d, sourceErr := s.Catalog.Definition(uint32(id))
	ok := sourceErr == nil
	need, target, stackOnly := s.seekMeetStacks(d)
	if !ok || !stackOnly {
		return fmt.Errorf("seek-and-meet source stack requirements unavailable")
	}
	check := QuestTriggerObjective{ID: id, Model: SeekAndMeetNPC, Advance: func(current character.Character, stored json.RawMessage, progress uint32) (uint32, error) {
		ready, err := seekMeetReady(current, stored, need)
		if err != nil {
			return 0, err
		}
		return seekMeetTransition(progress, mask, ready, npc == target)
	}}
	_, err := s.Local.RefreshQuestTriggerObjectives(ctx, role.AccountID, role.ID, []QuestTriggerObjective{check})
	return err
}

func (s *Service) refreshSeekMeet(ctx context.Context, role character.Character, states []QuestState, only uint16) ([]uint16, error) {
	var checks []QuestTriggerObjective
	for _, q := range states {
		if q.Status != "accepted" || q.ProgressModel != SeekAndMeetNPC || only != 0 && q.ID != only {
			continue
		}
		need, _, ok := s.seekMeetStacks(s.definition(uint32(q.ID)))
		if !ok {
			return nil, fmt.Errorf("seek-and-meet source stack requirements unavailable")
		}
		checks = append(checks, QuestTriggerObjective{ID: q.ID, Model: SeekAndMeetNPC, Advance: func(current character.Character, stored json.RawMessage, progress uint32) (uint32, error) {
			p, err := seekMeetProgress(progress)
			if err != nil {
				return 0, err
			}
			ready, err := seekMeetReady(current, stored, need)
			if err != nil {
				return 0, err
			}
			if !ready {
				return seekMeetInitial, nil
			}
			return p, nil
		}})
	}
	return s.Local.RefreshQuestTriggerObjectives(ctx, role.AccountID, role.ID, checks)
}
