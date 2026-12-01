package loot

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func mapItemFixture(t *testing.T, rate uint32) (*dungeon.Session, *catalog.DungeonCatalog, catalog.LootCatalog) {
	t.Helper()
	read := func(text string) catalog.ScriptRecord {
		cells, err := pvf.ParseScriptText([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return catalog.ScriptRecord{Path: "fixture", Cells: cells}
	}
	d := &dungeon.Session{RunID: "run", Loaded: true, Room: catalog.DungeonRoom{Map: 10}, NextEntity: 100,
		Definition: catalog.DungeonDefinition{Script: read(fmt.Sprintf("#PVF_File\n[maze info]\n[special passive object item]\n\t0\t-1\t1\t3341\t%d\n[/special passive object item]\n", rate))}}
	maps := &catalog.DungeonCatalog{Maps: map[uint32]catalog.ScriptRecord{10: read("#PVF_File\n[special passive object]\n\t11230\t595\t236\t0\t1\n\t[item]\n\t0\t1\t-1\t-1\t-1\t11231\t588\t289\t0\t1\n\t[item]\n\t0\t1\t-1\t-1\t-1\n[/special passive object]\n")}}
	items := catalog.LootCatalog{Source: pvf.ArchiveSnapshot{Checksum: strings.Repeat("a", 64)}, Items: map[uint32]catalog.LootItem{3341: {ID: 3341, Kind: "stackable", StackableType: "[material]", StackLimit: 10000}}}
	return d, maps, items
}

func TestMapObjectItemsReachOwnedMaterialPickup(t *testing.T) {
	d, maps, items := mapItemFixture(t, 10000)
	rows, err := PlanMapObjectItems(d, maps, items, 1)
	if err != nil || len(rows) != 2 || rows[0].Object != 100 || rows[1].Object != 101 || rows[1].Source != 1 {
		t.Fatalf("plan: %+v %v", rows, err)
	}
	again, err := PlanMapObjectItems(d, maps, items, 999)
	if err != nil || !reflect.DeepEqual(rows, again) || d.NextEntity != 102 {
		t.Fatal("revisit rerolled or reallocated object items")
	}
	s := &Service{Catalog: items, Rules: Rules{Model: "fixture", MaximumPickupX: 100, MaximumPickupY: 100}, BagRules: inventory.BagRules{Source: items.Source.Checksum, Slots: map[string][2]uint16{"[material]": {121, 121}}, MissingStackLimit: 10000}}
	owned := NewSession(items, Tables{}, s.Rules, nil, d.RunID, 7, 9, 9)
	role := Role{AccountID: 7, ID: 9, WireID: 9, ConfigVersion: items.Source.SaveIdentity(), State: json.RawMessage(`{}`)}
	plan, err := s.PlanPickup(role, owned, d, protocol.PickupRequest{Object: 100})
	if err != nil {
		t.Fatal(err)
	}
	next, receipt, err := s.PreparePickup(role, plan)
	if err != nil {
		t.Fatal(err)
	}
	bag, err := inventory.ReadBag(next)
	if err != nil {
		t.Fatal(err)
	}
	var result PickupReceipt
	if err = json.Unmarshal(receipt, &result); err != nil {
		t.Fatal(err)
	}
	if len(bag.Items) != 1 || bag.Items[0].Template != 3341 || bag.Items[0].Amount != 1 || result.Award.Template != 3341 || result.Award.Amount != 1 || result.Destination != 121 {
		t.Fatalf("pickup: %s %s", next, receipt)
	}
	if _, err = s.PlanPickup(role, owned, d, protocol.PickupRequest{Object: 102}); err == nil {
		t.Fatal("accepted unplanned UID")
	}
	d.Room.Map = 11
	if _, err = s.PlanPickup(role, owned, d, protocol.PickupRequest{Object: 100}); err == nil {
		t.Fatal("accepted another room's object")
	}
}

func TestMapObjectItemsPreserveEmptyChanceAndDisabledDrops(t *testing.T) {
	paid := 0
	for seed := uint32(0); seed < 2000; seed++ {
		d, maps, items := mapItemFixture(t, 1500)
		rows, err := PlanMapObjectItems(d, maps, items, seed)
		if err != nil {
			t.Fatal(err)
		}
		paid += len(rows)
	}
	if paid < 450 || paid > 750 {
		t.Fatalf("1500/10000 became guaranteed or renormalized: %d/4000", paid)
	}
	d, maps, items := mapItemFixture(t, 10000)
	d.Definition.Script.Cells = append(d.Definition.Script.Cells, pvf.Token{Type: 3, Text: "[disable drop item]"})
	rows, err := PlanMapObjectItems(d, maps, items, 1)
	if err != nil || len(rows) != 0 || d.NextEntity != 100 {
		t.Fatal("disabled dungeon allocated rewards")
	}
}
