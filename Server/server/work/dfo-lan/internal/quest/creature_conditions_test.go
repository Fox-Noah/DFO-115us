package quest

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/character"
	"dfolan/internal/inventory"
	"dfolan/internal/testfixture"
	"encoding/json"
	"strings"
	"testing"
)

func TestSourceCreatureQuestEligibility(t *testing.T) {
	q, err := catalog.LoadQuests(testfixture.CatalogPath(t, "quests"))
	if err != nil {
		t.Fatal(err)
	}
	gear, err := inventory.NewEquipmentCatalog(inventory.EquipmentCatalog{Source: q.Source, Rows: []inventory.EquipmentDefinition{
		{ID: 63032, Path: "test/a.equ", SHA256: strings.Repeat("a", 64), Fields: map[string][]pvf.Token{"[creature species]": {{Type: 0, Value: 12}}}},
		{ID: 63033, Path: "test/b.equ", SHA256: strings.Repeat("b", 64), Fields: map[string][]pvf.Token{"[creature species]": {{Type: 0, Value: 13}}}},
	}}, q.Source.Checksum)
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Catalog: q, Inventory: &inventory.Awarder{Equipment: gear}}
	for _, id := range []uint32{2109, 2110} {
		d, err := q.Definition(id)
		if err != nil {
			t.Fatal(err)
		}
		r, err := creatureRequirements(d)
		if err != nil || r.Kind != 13 || r.Level != 35 {
			t.Fatalf("quest %d source requirement=%+v err=%v", id, r, err)
		}
		conditions, err := s.acceptanceConditions(d)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name    string
			bag     inventory.Bag
			allowed bool
		}{
			{"no creature", inventory.Bag{Version: "ordinary-bag-v1"}, false},
			{"wrong kind", inventory.Bag{Version: "ordinary-bag-v1", Worn: []inventory.BagEquipment{{Slot: 26, Template: 63032}}, CreatureExperience: map[uint32]uint32{1: 2000}}, false},
			{"correct creature in bag", inventory.Bag{Version: "ordinary-bag-v1", Special: map[byte][]inventory.BagEquipment{7: {{Slot: 0, Template: 63033}}}, CreatureExperience: map[uint32]uint32{2: 2000}}, false},
			{"level 34", inventory.Bag{Version: "ordinary-bag-v1", Worn: []inventory.BagEquipment{{Slot: 26, Template: 63033}}, CreatureExperience: map[uint32]uint32{1: 1157}}, false},
			{"level 35", inventory.Bag{Version: "ordinary-bag-v1", Worn: []inventory.BagEquipment{{Slot: 26, Template: 63033}}, CreatureExperience: map[uint32]uint32{1: 1158}}, true},
			{"above level 35", inventory.Bag{Version: "ordinary-bag-v1", Worn: []inventory.BagEquipment{{Slot: 26, Template: 63033}}, CreatureExperience: map[uint32]uint32{1: 2000}}, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				state, err := inventory.SaveBag(json.RawMessage(`{"level":12}`), tc.bag)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.creatureEligibility(d, state); (err == nil) != tc.allowed {
					t.Fatalf("availability eligibility: allowed=%v err=%v", tc.allowed, err)
				}
				// This callback receives the current character under the storage
				// row lock; the accept path cannot trust an earlier UI snapshot.
				if err := conditions.CheckRole(character.Character{State: state}); (err == nil) != tc.allowed {
					t.Fatalf("transaction eligibility: allowed=%v err=%v", tc.allowed, err)
				}
			})
		}
	}
	if err := s.creatureEligibility(q.Quests[21650], json.RawMessage(`{}`)); err != nil {
		t.Fatalf("ordinary quest gained a creature gate: %v", err)
	}
}

func TestMalformedCreatureConditionDoesNotDisappear(t *testing.T) {
	d := catalog.QuestDefinition{Script: catalog.ScriptRecord{Cells: []pvf.Token{{Type: 3, Text: "[creature kind]"}, {Type: 6, Text: "13"}}}}
	if _, err := creatureRequirements(d); err == nil {
		t.Fatal("unreadable source condition treated as no gate")
	}
}
