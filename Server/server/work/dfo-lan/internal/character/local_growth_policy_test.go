package character

import (
	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
	"encoding/json"
	"testing"
)

func TestLocalGrowthCapPreservesOlderHighLevelLedger(t *testing.T) {
	c := catalog.Progression{SkillPoints: map[uint16]uint16{}}
	for level := 2; level <= 115; level++ {
		c.Thresholds = append(c.Thresholds, uint64(level-1)*100)
		c.SkillPoints[uint16(level)] = 3
	}
	r := GrowthRules{LevelCap: 100}
	got, err := AddGrowthExperience(c, r, 1, 0, 100000)
	if err != nil || got.Level != 100 || got.SkillPointGain != 99*3 {
		t.Fatal("new growth did not stop at 100", got, err)
	}
	got, err = AddGrowthExperience(c, r, 115, 11400, 123)
	if err != nil || got.Level != 115 || got.Experience != 11523 || got.SkillPointGain != 0 {
		t.Fatal("older high-level ledger changed", got, err)
	}
}

func TestLocalMonsterPolicyUsesCurrentOneToOneCappedTable(t *testing.T) {
	c := catalog.Progression{MonsterExperience: map[uint16]uint64{100: 100}, DifficultyRates: []float32{1}, MonsterRates: []float32{1}}
	r := GrowthRules{Penalty: map[int]float32{0: 1}, OutsidePenalty: 0, NamedMultiplier: 1}
	got, err := NormalGrowthMonsterGain(c, r, DefaultNormalCombatExperienceRules(), catalog.DungeonDefinition{}, protocol.DungeonMonster{Level: 115}, 100, 0, false)
	if err != nil || got != 100 {
		t.Fatal("current monster rate or level table changed", got, err)
	}
}

func TestLocalGrowthAndAdvancementIgnoreSavedSourceMetadata(t *testing.T) {
	s := advancementProgressionService(t)
	role := ordinaryAdvancedRole(t, s, 12, 1)
	state := decodeState(t, role.State)
	state.SourcePath, state.SourceSHA256 = "historical/old.chr", "historical-sha"
	role.ConfigVersion = "historical-config"
	role.State, _ = json.Marshal(state)
	if _, _, err := s.ApplyGain(role, 1); err != nil {
		t.Fatal("saved source metadata gated growth", err)
	}
	service := Service{Catalog: s.Professions}
	if _, err := service.ApplyAdvancement(role, 4); err != nil {
		t.Fatal("saved source metadata gated advancement", err)
	}
	role.Profession = 255
	if _, _, err := s.ApplyGain(role, 1); err == nil {
		t.Fatal("unknown profession accepted growth")
	}
}

func TestLocalFormalCapAppliesToBothCreationModes(t *testing.T) {
	s, odyssey := odysseyGrowthFixture(t)
	s.Rules.LevelCap = 100
	ordinary := odyssey
	ordinary.Request = nil
	for _, role := range []Character{ordinary, odyssey} {
		var state State
		_ = json.Unmarshal(role.State, &state)
		state.Level = 100
		state.Experience = s.Catalog.Thresholds[98]
		role.State, _ = json.Marshal(state)
		gain := s.Catalog.Thresholds[99] - state.Experience
		next, result, err := s.ApplyGain(role, gain)
		if err != nil || result.Level != 100 || result.SkillPointGain != 0 {
			t.Fatal("formal cap changed by mode", CreatedAsOdyssey(role), result, err)
		}
		_ = json.Unmarshal(next.State, &state)
		if state.Level != 100 || state.Experience != s.Catalog.Thresholds[99] {
			t.Fatal("cap lost accumulated XP", state)
		}
	}
	if _, err := s.ApplyOdysseyTarget(odyssey, 101); err == nil {
		t.Fatal("Odyssey target bypassed formal cap")
	}
}
