package character

import (
	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
	"fmt"
	"math"
)

// These pure helpers consume the current local policy; they do not inspect
// source provenance, active quests, or change combat levels.
type NormalCombatExperienceRules struct {
	MonsterXPLevelCap      byte   `json:"monster_xp_level_cap"`
	ClearXPBasisCap        uint32 `json:"clear_xp_basis_cap"`
	MonsterRateNumerator   uint64 `json:"monster_rate_numerator"`
	MonsterRateDenominator uint64 `json:"monster_rate_denominator"`
	ClearRateNumerator     uint64 `json:"clear_rate_numerator"`
	ClearRateDenominator   uint64 `json:"clear_rate_denominator"`
}

func DefaultNormalCombatExperienceRules() NormalCombatExperienceRules {
	return NormalCombatExperienceRules{100, 100, 1, 1, 1, 1}
}

func (r NormalCombatExperienceRules) Validate() error {
	if r.MonsterXPLevelCap == 0 || r.MonsterXPLevelCap > 100 || r.ClearXPBasisCap == 0 || r.ClearXPBasisCap > 100 ||
		r.MonsterRateDenominator == 0 || r.MonsterRateNumerator > r.MonsterRateDenominator ||
		r.ClearRateDenominator == 0 || r.ClearRateNumerator > r.ClearRateDenominator {
		return fmt.Errorf("invalid ordinary combat experience source or rate")
	}
	return nil
}

func normalScaleExperience(value, numerator, denominator uint64) (uint64, error) {
	if denominator == 0 || numerator > denominator || numerator != 0 && value > math.MaxUint64/numerator {
		return 0, fmt.Errorf("ordinary experience scaling overflow or invalid rate")
	}
	return value * numerator / denominator, nil
}

func NormalGrowthMonsterGain(c catalog.Progression, compatibility GrowthRules, ordinary NormalCombatExperienceRules,
	d catalog.DungeonDefinition, monster protocol.DungeonMonster, characterLevel, difficulty byte, growthContract bool) (uint64, error) {
	if err := ordinary.Validate(); err != nil {
		return 0, err
	}
	effective := monster
	if effective.Level > ordinary.MonsterXPLevelCap {
		effective.Level = ordinary.MonsterXPLevelCap
	}
	// MonsterGain uses this same effective level both for its table row and gap.
	gain, err := GrowthMonsterGain(c, compatibility, d, effective, characterLevel, difficulty)
	if err != nil {
		return 0, err
	}
	if growthContract {
		if gain > math.MaxUint64/20 {
			return 0, fmt.Errorf("ordinary growth contract multiplication overflow")
		}
		bonus := gain * 20 / 100
		if gain > math.MaxUint64-bonus {
			return 0, fmt.Errorf("ordinary growth contract addition overflow")
		}
		gain += bonus
	}
	return normalScaleExperience(gain, ordinary.MonsterRateNumerator, ordinary.MonsterRateDenominator)
}

func NormalGrowthDungeonClear(c catalog.Progression, ordinary NormalCombatExperienceRules,
	d catalog.DungeonDefinition, difficulty, rank byte) (GrowthClearGain, error) {
	if err := ordinary.Validate(); err != nil {
		return GrowthClearGain{}, err
	}
	effective := d
	if effective.BasisLevel > ordinary.ClearXPBasisCap {
		effective.BasisLevel = ordinary.ClearXPBasisCap
	}
	result, err := GrowthDungeonClear(c, effective, difficulty, rank)
	if err != nil {
		return result, err
	}
	base, err := normalScaleExperience(uint64(result.Base), ordinary.ClearRateNumerator, ordinary.ClearRateDenominator)
	if err != nil {
		return GrowthClearGain{}, err
	}
	score, err := normalScaleExperience(uint64(result.Score), ordinary.ClearRateNumerator, ordinary.ClearRateDenominator)
	if err != nil || base > math.MaxUint32 || score > math.MaxUint32 || base+score > math.MaxUint32 {
		return GrowthClearGain{}, fmt.Errorf("ordinary clear experience exceeds result fields")
	}
	result.Base, result.Score = uint32(base), uint32(score)
	return result, nil
}
