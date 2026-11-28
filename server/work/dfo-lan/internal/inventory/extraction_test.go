package inventory

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"testing"
)

// testExtractCatalog mirrors the disjoint fixtures: a minimal loot catalog
// carrying the material rows the extractor yields plus the rules the real
// bag uses.
func testExtractCatalog(t *testing.T) (catalog.LootCatalog, BagRules) {
	t.Helper()
	return testBagCatalog(t)
}

// A rare (rarity 2) equipment pays solvent + low elemental crystal, matching
// the captured CMD408 replies for the same rarity band.
func TestBagExtractRareEquipmentPaysSolventAndCrystal(t *testing.T) {
	c, rules := testExtractCatalog(t)
	eq := testEquipmentCatalog(t, rules.Source)
	b := Bag{
		Equipment: []BagEquipment{
			{Slot: 11, Template: 100050209, Durability: 20}, // rarity 2, level 75
		},
		Items: []BagItem{
			{Slot: 121, Template: MagicPowerSolventID, Amount: 3},
		},
	}

	updated, res, err := b.Extract(c, rules, eq, 11)
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}
	if len(updated.Equipment) != 0 {
		t.Fatalf("expected equipment slot 11 removed, got len=%d", len(updated.Equipment))
	}
	if len(res.DeletedSlots) != 1 || res.DeletedSlots[0] != 11 {
		t.Fatalf("expected deleted slot 11, got %v", res.DeletedSlots)
	}
	if len(res.Rewards) != 2 {
		t.Fatalf("expected solvent + crystal rows, got %+v", res.Rewards)
	}
	var solvent, crystal *DisjointReward
	for i := range res.Rewards {
		switch res.Rewards[i].Template {
		case MagicPowerSolventID:
			solvent = &res.Rewards[i]
		case LowGradeElementalCrystalID:
			crystal = &res.Rewards[i]
		}
	}
	if solvent == nil || solvent.Count != 1 {
		t.Fatalf("expected 1 magic power solvent, got %+v", res.Rewards)
	}
	if crystal == nil || crystal.Count != 1 {
		t.Fatalf("expected 1 low elemental crystal, got %+v", res.Rewards)
	}
	// The solvent stacked onto the existing pile at slot 121.
	if solvent.Slot != 121 {
		t.Fatalf("expected solvent credit at slot 121, got %d", solvent.Slot)
	}
}

// A current common-rarity definition has an empty additional bucket.
// The captured solvent-only result does not authorize an invented definition.
func TestBagExtractCurrentEmptyBucketPaysSolventOnly(t *testing.T) {
	c, rules := testExtractCatalog(t)
	b := Bag{
		Equipment: []BagEquipment{
			{Slot: 15, Template: 27054, Durability: 35},
		},
	}

	updated, res, err := b.Extract(c, rules, extractionCommonDefinition(), 15)
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}
	if len(updated.Equipment) != 0 {
		t.Fatalf("expected equipment removed, got %+v", updated.Equipment)
	}
	if len(res.Rewards) != 1 || res.Rewards[0].Template != MagicPowerSolventID || res.Rewards[0].Count != 1 {
		t.Fatalf("expected a single solvent row, got %+v", res.Rewards)
	}
}

// The machine only takes equipment: stackable slots and empty slots are
// refused, as are out-of-range and missing items.
func TestBagExtractRejectsBadSlots(t *testing.T) {
	c, rules := testExtractCatalog(t)
	b := Bag{
		Equipment: []BagEquipment{{Slot: 11, Template: 27054}},
		Items:     []BagItem{{Slot: 121, Template: MagicPowerSolventID, Amount: 5}},
	}
	for _, slot := range []uint32{0, 0x10000, 99, 121} {
		if _, _, err := b.Extract(c, rules, nil, slot); err == nil {
			t.Fatalf("slot %d must fail", slot)
		}
	}
}

func TestBagExtractAllowsSourceChangesAndStillOwnsSlot(t *testing.T) {
	c, rules := testExtractCatalog(t)
	rules.Source = "bogus"
	b := Bag{Equipment: []BagEquipment{{Slot: 11, Template: 27054}}}
	updated, result, err := b.Extract(c, rules, extractionCommonDefinition(), 11)
	if err != nil || len(updated.Equipment) != 0 || len(result.DeletedSlots) != 1 || result.DeletedSlots[0] != 11 {
		t.Fatal("source change prevented owned extraction", result, err)
	}
	if _, _, err := b.Extract(c, rules, extractionCommonDefinition(), 12); err == nil {
		t.Fatal("empty slot accepted after source change")
	}
}

func TestBagExtractUsesCurrentCategoryDestinations(t *testing.T) {
	c, rules := testExtractCatalog(t)
	rules.Slots["[material]"] = [2]uint16{121, 176}
	// The current category exposes its entire configured range at tier zero.
	// Neither an old expansion gate nor a same-template row in another tab
	// changes where this reward belongs.
	b := Bag{Expansion: 0, Equipment: []BagEquipment{{Slot: 11, Template: 27054}}, Items: []BagItem{
		{Slot: 65, Template: MagicPowerSolventID, Amount: 3},
		{Slot: 176, Template: MagicPowerSolventID, Amount: 4},
	}}
	updated, result, err := b.Extract(c, rules, extractionCommonDefinition(), 11)
	if err != nil || len(result.Rewards) != 1 || result.Rewards[0].Slot != 176 {
		t.Fatal(result, err)
	}
	if len(updated.Items) != 2 || updated.Items[0].Amount != 3 || updated.Items[1].Amount != 5 {
		t.Fatal("extraction escaped its current material category", updated.Items)
	}
	for _, slot := range []uint16{0, 65, 120, 177, 65535} {
		if extractionRewardSlot([2]uint16{121, 176}, slot) {
			t.Fatalf("out-of-category slot %d accepted", slot)
		}
	}
}

func extractionCommonDefinition() *EquipmentCatalog {
	d := currentLevelDefinition(27054, "[weapon]", 1)
	d.Fields["[rarity]"] = []pvf.Token{{Type: 0, Value: 0}}
	return &EquipmentCatalog{index: map[uint32]EquipmentDefinition{27054: d}}
}

func TestBagExtractMissingCurrentDefinitionPreservesEquipment(t *testing.T) {
	previous := activeDisjointRules.Load()
	t.Cleanup(func() { activeDisjointRules.Store(previous) })
	installHistoricalDisjointFixture(t)
	b := Bag{Equipment: []BagEquipment{{Slot: 11, Template: 27054}}}
	rules := BagRules{Slots: map[string][2]uint16{"[material]": {121, 176}}}
	for _, eq := range []*EquipmentCatalog{nil, {index: map[uint32]EquipmentDefinition{}}} {
		got, res, err := b.Extract(catalog.LootCatalog{}, rules, eq, 11)
		if err == nil || len(res.DeletedSlots) != 0 || len(got.Equipment) != 1 {
			t.Fatal("missing current definition consumed equipment", got, res, err)
		}
	}
}
