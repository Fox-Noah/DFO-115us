package character

import (
	"context"
	"dfolan/internal/boostup"
	"dfolan/internal/catalog"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

type ProgressionService struct {
	NormalCombat      *NormalCombatExperienceRules
	JournalRoutes     *catalog.OdysseyJournalRoutes
	Odyssey           *catalog.OdysseyGrowth
	Chapters          *catalog.OdysseyChapters
	CompletionRewards *catalog.OdysseyCompletionRewards
	MaxLevelReward    *catalog.MaxLevelReward
	CompletionAwarder *inventory.Awarder
	Store             ProgressionStore
	Catalog           catalog.Progression
	Professions       catalog.Characters
	Rules             GrowthRules
	// Boost 是活动 662 的源目录；为 nil 时通关事件不带活动计数。
	Boost *boostup.Catalog
}

func (s *ProgressionService) Monster(ctx context.Context, role Character, run *dungeon.Session, entity uint16) (Character, bool, error) {
	if run == nil || !run.Loaded || !run.Dead[entity] {
		return role, false, fmt.Errorf("experience requires owned confirmed source monster")
	}
	b, e := hex.DecodeString(run.RunID)
	if e != nil || len(b) != 16 {
		return role, false, fmt.Errorf("invalid experience run")
	}
	difficulty, e := growthDifficultyIndex(run.Difficulty)
	if e != nil {
		return role, false, e
	}
	var monster protocol.DungeonMonster
	found := false
	for _, m := range run.Monsters {
		if m.Entity == entity {
			monster = m
			found = true
			break
		}
	}
	if !found {
		return role, false, fmt.Errorf("experience target absent from current room")
	}
	if run.Definition.ExperienceDisabled() || monster.NonCombat {
		return role, false, nil
	}
	// This independent read must finish before opening the event transaction.
	// Its callback is pure: requesting a second pool connection while other
	// transactions wait on the character lock can exhaust the whole pool.
	hasGrowth, _ := s.Store.HasGrowthPremium(ctx, role.AccountID, time.Now())
	key := fmt.Sprintf("monster:%s:%d:%d", run.RunID, run.Room.Map, entity)
	saved, applied, e := s.Store.CommitCharacterEvent(ctx, role.AccountID, role.ID, s.Catalog.Source.SaveIdentity(), key, s.Rules.Model, func(current Character) (json.RawMessage, json.RawMessage, error) {
		var state State
		if e := json.Unmarshal(current.State, &state); e != nil {
			return nil, nil, e
		}
		gain, e := GrowthMonsterGain(s.Catalog, s.Rules, run.Definition, monster, state.Level, difficulty)
		if s.NormalCombat != nil && !CreatedAsOdyssey(current) {
			gain, e = NormalGrowthMonsterGain(s.Catalog, s.Rules, *s.NormalCombat, run.Definition, monster, state.Level, difficulty, false)
		}
		if e != nil {
			return nil, nil, e
		}
		if hasGrowth {
			gain = gain + gain*20/100
		}
		gain, equipmentPercent, e := s.equipmentMonsterExperience(current, gain)
		if e != nil {
			return nil, nil, e
		}
		updated, result, e := s.ApplyGain(current, gain)
		if e != nil {
			return nil, nil, e
		}
		proof, e := json.Marshal(map[string]any{"gain": gain, "equipment_exp_advantage_percent": equipmentPercent, "level": result.Level, "experience": result.Experience, "skill_point_gain": result.SkillPointGain, "monster": monster.Template, "source_map": run.Room.Map, "reference_sha256": s.Rules.ReferenceSHA256})
		return updated.State, proof, e
	})
	if e != nil {
		return saved, applied, e
	}
	return saved, applied, nil
}

func ExperiencePayload(role Character) ([]byte, error) {
	var state State
	if e := json.Unmarshal(role.State, &state); e != nil {
		return nil, e
	}
	return protocol.ExperienceState(protocol.ExperienceUpdate{Level: state.Level, Total: state.Experience, SP: state.SkillPoints, TP: state.TechniquePoints, CurrencySlot2: state.CurrencySlot2})
}
