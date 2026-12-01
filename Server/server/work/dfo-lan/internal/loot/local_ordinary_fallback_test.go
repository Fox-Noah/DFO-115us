package loot

import (
	"dfolan/internal/catalog"
	"dfolan/internal/inventory"
	"testing"
)

func TestLocalOrdinaryRarityFallbackRetainsSourceRoll(t *testing.T) {
	tables := Tables{Probability: []float64{1, 200, 0, 0, 10000, 0, 0}, Gold: []float64{60, 100, 0}, Grade: []float64{60, 0, 1}, Rank: make([]float64, 20), Rarity: make([]float64, 36), Difficulty: make([]float64, 25)}
	for i := range tables.Rank {
		tables.Rank[i] = 1
	}
	for i := range tables.Difficulty {
		tables.Difficulty[i] = 1
	}
	tables.Rarity[0] = 1000000 // high-level local pool has rarity 1 only
	for i := 1; i < 9; i++ {
		tables.Rarity[i] = 1000000
	}
	rules := Rules{Denominator: 10000, DifficultyBonus: []float64{1, 1, 1, 1, 1}, SupportedKinds: []string{"equipment"}}
	pool := []inventory.EquipmentDrop{{ID: 10, Grade: 60, Rarity: 1, Weight: 1}}
	without, err := RollOrdinary(catalog.LootCatalog{}, tables, rules, pool, 17, 60, 0, 0, 0)
	if err != nil || len(without.Awards) != 0 || without.ItemBudget != 1 {
		t.Fatal(without, err)
	}
	rules.LocalOrdinaryEquipmentFallback = true
	with, err := RollOrdinary(catalog.LootCatalog{}, tables, rules, pool, 17, 60, 0, 0, 0)
	if err != nil || len(with.Awards) != 1 || with.Awards[0].Template != 10 || with.ItemBudget != without.ItemBudget {
		t.Fatal(with, err)
	}
	// No fallback target remains an empty pool; it never invents a template.
	empty, err := RollOrdinary(catalog.LootCatalog{}, tables, rules, nil, 17, 60, 0, 0, 0)
	if err != nil || len(empty.Awards) != 0 {
		t.Fatal(empty, err)
	}
}
