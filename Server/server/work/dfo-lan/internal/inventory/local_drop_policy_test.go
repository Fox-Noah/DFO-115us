package inventory

import (
	"dfolan/internal/catalog/pvf"
	"testing"
)

func localTestDefinition(id uint32, rarity int32, attach string) EquipmentDefinition {
	return EquipmentDefinition{ID: id, Path: "equipment/fixture.equ", Fields: map[string][]pvf.Token{
		"[grade]": {{Type: 0, Value: 10}}, "[rarity]": {{Type: 0, Value: rarity}},
		"[equipment type]": {{Type: 6, Text: "[weapon]"}}, "[attach type]": {{Type: 6, Text: attach}},
		"[durability]": {{Type: 0, Value: 35}}, "[minimum level]": {{Type: 0, Value: 1}},
	}}
}

func TestLocalDropPolicyScopeAndCurrentEligibility(t *testing.T) {
	t.Setenv("DFO_ALLOW_TRADE_EQUIPMENT", "1")
	c := &EquipmentCatalog{index: map[uint32]EquipmentDefinition{}, HellPartyPool: []EquipmentDrop{{ID: 4, Rarity: 4, Weight: 99}}}
	for _, row := range []EquipmentDefinition{localTestDefinition(1, 1, "[free]"), localTestDefinition(2, 1, "[free]"), localTestDefinition(3, 2, "[free]"), localTestDefinition(4, 4, "[trade]"), localTestDefinition(5, 1, "[free]")} {
		c.index[row.ID] = row
	}
	p := LocalDropPolicy{Version: 1, SelectionIDs: []uint32{1, 2, 3, 4, 6}, ExcludedEquipmentIDs: []uint32{2}}
	if err := ApplyLocalDropPolicy(c, p); err != nil {
		t.Fatal(err)
	}
	if pool := c.OrdinaryDropPool(); len(pool) != 1 || pool[0].ID != 1 || pool[0].Weight != 1 {
		t.Fatal(pool)
	}
	if len(c.HellPartyPool) != 1 || c.HellPartyPool[0].ID != 4 {
		t.Fatal("ordinary policy changed Hell")
	}
	if _, err := c.Reward(2); err != nil {
		t.Fatal("excluded initial gear stopped being grantable", err)
	}
	if _, err := c.Reward(5); err != nil {
		t.Fatal("unselected current gear stopped being grantable", err)
	}
	c.index[1] = localTestDefinition(1, 2, "[free]")
	if err := ApplyLocalDropPolicy(c, p); err != nil || len(c.DropPool()) != 0 {
		t.Fatal("old metadata overrode current eligibility", err)
	}
}
