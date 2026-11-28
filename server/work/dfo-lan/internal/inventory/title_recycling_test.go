package inventory

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/json"
	"math/rand"
	"reflect"
	"testing"
)

func TestTitleRecyclingAwardsOnlyFragmentsAndRollsBackFullBag(t *testing.T) {
	installHistoricalDisjointFixture(t)
	c := catalog.LootCatalog{Source: pvf.ArchiveSnapshot{Checksum: "current"},
		Items: map[uint32]catalog.LootItem{TitleFragmentID: {ID: TitleFragmentID, StackableType: "[material]", StackLimit: 10000}}}
	r := BagRules{Source: "current", EquipmentSlots: [2]uint16{11, 56}, Slots: map[string][2]uint16{"[material]": {121, 121}}}
	eq := &EquipmentCatalog{index: map[uint32]EquipmentDefinition{26001: {ID: 26001, Fields: map[string][]pvf.Token{
		"[equipment type]": {{Type: 3, Text: "[title name]"}}, "[rarity]": {{Type: 0, Value: 3}},
	}}}}
	b := Bag{Equipment: []BagEquipment{{Slot: 11, Template: 26001}}}
	next, receipt, err := b.Disjoint(c, r, eq, []uint16{11}, 0xffff)
	if err != nil || len(next.Equipment) != 0 || len(receipt.Rewards) != 1 ||
		receipt.Rewards[0].Template != TitleFragmentID || receipt.Rewards[0].Count < 2 || receipt.Rewards[0].Count > 4 {
		t.Fatal("title did not award exclusive rarity-based fragments", next, receipt, err)
	}
	b.Items = []BagItem{{Slot: 121, Template: TitleFragmentID, Amount: 10000}}
	before := append([]BagItem(nil), b.Items...)
	_, _, err = b.Disjoint(c, r, eq, []uint16{11}, 0xffff)
	if err == nil || len(b.Equipment) != 1 || !reflect.DeepEqual(before, b.Items) {
		t.Fatal("full material bag changed original inventory", b, err)
	}
}

func TestTitleRecyclingRarityRangesAndRandomness(t *testing.T) {
	for rarity, bounds := range map[int32][2]uint32{0: {1, 2}, 1: {1, 2}, 2: {1, 3}, 3: {2, 4}, 4: {3, 5}, 5: {2, 4}, 6: {3, 5}, 7: {4, 5}, 8: {4, 5}} {
		rng := rand.New(rand.NewSource(22))
		seen := map[uint32]bool{}
		for i := 0; i < 256; i++ {
			n := titleFragmentCount(rarity, rng)
			if n < bounds[0] || n > bounds[1] {
				t.Fatal(rarity, n)
			}
			seen[n] = true
		}
		if len(seen) != int(bounds[1]-bounds[0]+1) {
			t.Fatal("range endpoints unreachable", rarity, seen)
		}
	}
}

func TestTitleRecyclingRepeatedCopyUsesNewEventAndFencesReplay(t *testing.T) {
	installHistoricalDisjointFixture(t)
	c := catalog.LootCatalog{Source: pvf.ArchiveSnapshot{Checksum: "current"},
		Items: map[uint32]catalog.LootItem{TitleFragmentID: {ID: TitleFragmentID, StackableType: "[material]", StackLimit: 10000}}}
	s := &ItemService{Catalog: c, BagRules: BagRules{Source: "current", EquipmentSlots: [2]uint16{11, 56}, Slots: map[string][2]uint16{"[material]": {121, 121}}},
		Equipment: &EquipmentCatalog{index: map[uint32]EquipmentDefinition{26001: {ID: 26001, Fields: map[string][]pvf.Token{
			"[equipment type]": {{Type: 3, Text: "[title name]"}}, "[rarity]": {{Type: 0, Value: 3}},
		}}}}}
	b := Bag{Version: "ordinary-bag-v1", Equipment: []BagEquipment{{Slot: 11, Template: 26001}}}
	raw, err := SaveBag(json.RawMessage(`{}`), b)
	if err != nil {
		t.Fatal(err)
	}
	role := Role{ConfigVersion: c.Source.SaveIdentity(), State: raw}
	req := protocol.DisjointItemRequest{ToolSlot: 0xffff, Items: []protocol.DisjointItemEntry{{Slot: 11, Template: 26001}}}
	first, err := s.PlanDisjoint(role, req)
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := s.PrepareDisjoint(role, req, first)
	if err != nil {
		t.Fatal(err)
	}
	b, err = ReadBag(next)
	if err != nil || b.TitleDisjointSeq != 1 {
		t.Fatal(b, err)
	}
	b.Equipment = append(b.Equipment, BagEquipment{Slot: 11, Template: 26001})
	role.State, err = SaveBag(next, b)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.PlanDisjoint(role, req)
	if err != nil || first.Key == second.Key {
		t.Fatal("replacement title replayed the previous event", first, second, err)
	}
	if _, _, err = s.PrepareDisjoint(role, req, first); err == nil {
		t.Fatal("stale plan dismantled a replacement title")
	}
	next, _, err = s.PrepareDisjoint(role, req, second)
	if err != nil {
		t.Fatal(err)
	}
	b, err = ReadBag(next)
	if err != nil || b.TitleDisjointSeq != 2 || len(b.Equipment) != 0 || len(b.Items) != 1 || b.Items[0].Amount < 4 || b.Items[0].Amount > 8 {
		t.Fatal(b, err)
	}
}
