package character

import (
	"context"
	"dfolan/internal/dungeon"
	"dfolan/internal/inventory"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// MonsterCompanionRoom awards a physical room only once per owned run. Record
// an empty award too so returning to an already-cleared room cannot move its XP
// to a pet newly equipped after the fight.
func (s *ProgressionService) MonsterCompanionRoom(ctx context.Context, role Character, run *dungeon.Session) (Character, inventory.MonsterCompanionAward, error) {
	var award inventory.MonsterCompanionAward
	if run == nil || run.Definition.ExperienceDisabled() {
		return role, award, nil
	}
	room := [4]uint32{uint32(run.Maze.Index), uint32(run.Room.X), uint32(run.Room.Y), run.Room.Map}
	if _, committed := run.CompanionRoomAwards[room]; committed || !run.RoomCleared() {
		return role, award, nil
	}
	if raw, err := hex.DecodeString(run.RunID); err != nil || len(raw) != 16 {
		return role, award, fmt.Errorf("invalid monster companion room run identity")
	}
	difficulty, err := growthDifficultyIndex(run.Difficulty)
	if err != nil {
		return role, award, err
	}
	var defeated []uint32
	for _, m := range run.Monsters {
		if !m.NonCombat && !m.APC && run.Dead[m.Entity] {
			defeated = append(defeated, m.Template)
		}
	}
	key := fmt.Sprintf("companion-room:%s:%d:%d:%d:%d", run.RunID, run.Maze.Index, run.Room.X, run.Room.Y, run.Room.Map)
	saved, applied, err := s.Store.CommitCharacterEvent(ctx, role.AccountID, role.ID, s.Catalog.Source.SaveIdentity(), key, "companion-room-v1", func(current Character) (json.RawMessage, json.RawMessage, error) {
		next, result, _, err := inventory.AwardMonsterCompanion(current.State, run.Definition.ID, difficulty+1, false, false, defeated)
		if err != nil {
			return nil, nil, err
		}
		award = result
		receipt, err := json.Marshal(result)
		return next, receipt, err
	})
	if err != nil {
		return role, inventory.MonsterCompanionAward{}, err
	}
	if run.CompanionRoomAwards == nil {
		run.CompanionRoomAwards = make(map[[4]uint32]struct{})
	}
	run.CompanionRoomAwards[room] = struct{}{}
	if !applied {
		return role, inventory.MonsterCompanionAward{}, nil
	}
	saved.WireID = role.WireID
	return saved, award, nil
}
