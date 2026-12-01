package loot

import (
	"testing"

	"dfolan/internal/inventory"
)

func TestLocalOrdinaryLinearGradeScope(t *testing.T) {
	linear := &inventory.EquipmentLinearGrade{MinLevel: 1, MaxLevel: 100, MinGrade: 1, MaxGrade: 100}
	pool := []inventory.EquipmentDrop{{ID: 1, Grade: 100, Rarity: 1, Weight: 1, LocalLinearGrade: linear}, {ID: 2, Grade: 100, Rarity: 1, Weight: 1}}
	rules := Rules{LocalOrdinaryLinearGrade: true, LocalOrdinaryLevelCap: 100}
	window := []float64{0, 0, 1}
	for _, level := range []byte{5, 15, 55, 100, 115} {
		found := ordinaryEquipmentCandidates(pool, 1, level, window, window, rules)
		if len(found) == 0 || found[0].ID != 1 {
			t.Fatalf("local LLA grade unavailable at %d: %+v", level, found)
		}
		if level != 100 && len(found) != 1 {
			t.Fatalf("non-LLA raw grade window broadened at %d: %+v", level, found)
		}
		if level != 100 && len(equipmentCandidates(pool, 1, level, window)) != 0 {
			t.Fatal("native default began consuming local metadata")
		}
	}
	pool[0].LocalLinearGrade = &inventory.EquipmentLinearGrade{MinLevel: 20, MaxLevel: 80, MinGrade: 20, MaxGrade: 80}
	for _, level := range []byte{5, 100, 115} {
		found := ordinaryEquipmentCandidates(pool[:1], 1, level, window, window, rules)
		if len(found) != 0 {
			t.Fatalf("LLA interval extended at %d: %+v", level, found)
		}
	}
	rules.LocalOrdinaryLevelCap = 0
	if len(ordinaryEquipmentCandidates(pool[:1], 1, 55, window, window, rules)) != 0 {
		t.Fatal("LLA accepted without formal cap")
	}
}
