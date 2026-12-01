package character

import (
	"dfolan/internal/savecontract"
	"encoding/json"
	"fmt"
)

// Fixture-only advancement for historical gift/slot tests. The runtime has no
// target top-up or login catch-up; it uses first-clear fixed stage awards.
func (s *ProgressionService) ApplyOdysseyTarget(role Character, target byte) (Character, error) {
	if s.Odyssey == nil || !OdysseyRole(role) || role.ConfigVersion != savecontract.Identity() || target < 2 || target > 115 || target > s.Rules.LevelCap || int(target)-2 >= len(s.Catalog.Thresholds) {
		return role, fmt.Errorf("invalid Odyssey fixture target/source/role")
	}
	var state State
	if err := json.Unmarshal(role.State, &state); err != nil {
		return role, err
	}
	if state.Level >= target {
		return applyOdysseySlotActions(role, s.Odyssey, state.Level)
	}
	threshold := s.Catalog.Thresholds[int(target)-2]
	total, _, _ := RebaseGrowthExperience(s.Catalog, s.Rules, state.Level, state.Experience, state.ExperienceBasis)
	next, result, err := s.ApplyGain(role, threshold-total)
	if err != nil {
		return role, err
	}
	if result.Level != target {
		return role, fmt.Errorf("Odyssey fixture target mismatch")
	}
	return applyOdysseySlotActions(next, s.Odyssey, target)
}

var (
	AutomaticSkillFixtureForTest = autoSkillFixture
	BuffFixtureForTest           = buffFixture
	OdysseyGrowthFixtureForTest  = odysseyGrowthFixture
	AwakeningGrantFixtureForTest = loadAwakeningGrantFixture
	// 第三关 VP 的存储回归复用同一份源钉住的分配序列，不再另建一套 fixture。
	BoostVPFixtureForTest = boostVPFixture
)

func KnownSkillsForTest(s *Service, role Character, state State, tree int) (map[uint16]byte, error) {
	return s.knownSkills(role, state, tree)
}

func DependentSkillForTest(s *Service, st State, known map[uint16]byte) (uint16, int) {
	var dependent uint16
	var cost int
	for id, d := range s.Learning.index[11] {
		pre := d.Ints("[pre required skill]")
		for i := 0; i+1 < len(pre); i += 2 {
			if pre[i] == 62 && known[id] == 0 {
				if c, e := d.costForState(st, 1, known); e == nil && (dependent == 0 || id < dependent) {
					dependent, cost = id, c
				}
			}
		}
	}
	return dependent, cost
}
