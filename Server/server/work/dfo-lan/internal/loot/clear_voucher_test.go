package loot

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func clearVoucherFixture() *Service {
	s := &Service{Catalog: catalog.LootCatalog{Source: pvf.ArchiveSnapshot{Checksum: strings.Repeat("a", 64)}, Rules: map[string]catalog.ScriptRecord{}, Items: map[uint32]catalog.LootItem{}}, BagRules: inventory.BagRules{Slots: map[string][2]uint16{"[throw]": {65, 80}, "[etc]": {100, 110}}, MissingStackLimit: 10000}}
	cell := []pvf.Token{{Type: 3, Text: "[local clear voucher rewards]"}}
	for _, v := range [][3]int32{{199991050, 5000, 50}, {199991100, 3500, 100}, {199991500, 1000, 500}, {199992000, 500, 1000}} {
		cell = append(cell, pvf.Token{Type: 0, Value: v[0]}, pvf.Token{Type: 0, Value: v[1]})
		s.Catalog.Items[uint32(v[0])] = catalog.LootItem{ID: uint32(v[0]), Kind: "stackable", StackableType: "[waste]", StackLimit: 10000, Script: catalog.ScriptRecord{Cells: []pvf.Token{{Type: 3, Text: "[local cera voucher]"}, {Type: 0, Value: v[2]}}}}
	}
	s.Catalog.Rules["etc/itemdropinfo_clearreward.etc"] = catalog.ScriptRecord{Cells: cell}
	return s
}

func TestClearVoucherOnePerRunSourceWeightsAndExistingList(t *testing.T) {
	s := clearVoucherFixture()
	role := Role{AccountID: 1, ID: 2, ConfigVersion: s.Catalog.Source.SaveIdentity()}
	counts := map[uint32]int{}
	for i := 0; i < 20000; i++ {
		run := fmt.Sprintf("run-%d", i)
		first, err := s.ClearVoucher(role, run)
		if err != nil || first.Amount != 1 {
			t.Fatal(first, err)
		}
		again, err := s.ClearVoucher(role, run)
		if err != nil || first != again {
			t.Fatal("draw rerolled", first, again, err)
		}
		counts[first.Template]++
	}
	for id, want := range map[uint32]int{199991050: 10000, 199991100: 7000, 199991500: 2000, 199992000: 1000} {
		if got := counts[id]; got < want-400 || got > want+400 {
			t.Fatal("source weights distorted", counts)
		}
	}
	s.Catalog.Items[17] = catalog.LootItem{Kind: "stackable", StackableType: "[etc]", StackLimit: 10000}
	s.BagRules.Source = s.Catalog.Source.SaveIdentity()
	voucher, err := s.ClearVoucher(role, "preserve-original-list")
	if err != nil {
		t.Fatal(err)
	}
	plan := CardPlan{Run: "preserve-original-list", Source: role.ConfigVersion, Gold: 120, Items: [8]Award{{Template: 17, Amount: 4}}, Voucher: voucher}
	role.State = json.RawMessage(`{"inventory":{"version":"ordinary-bag-v1","gold":5},"unrelated":"keep"}`)
	state, _, err := s.PrepareFrozenCard(role, plan, 0)
	if err != nil {
		t.Fatal(err)
	}
	bag, err := inventory.ReadBag(state)
	if err != nil || bag.Gold != 125 || len(bag.Items) != 2 {
		t.Fatal("original card rewards were replaced", bag, err)
	}
	if !strings.Contains(string(state), `"unrelated":"keep"`) {
		t.Fatal("unrelated state lost")
	}
}

func TestConquestVoucherUsesExistingConsumablePageAndPreservesRows(t *testing.T) {
	s := clearVoucherFixture()
	// The normal production bag declares the consumables page as throw/etc;
	// waste is the native cash-voucher type, not a separate inventory page.
	s.BagRules.Slots = map[string][2]uint16{"[throw]": {65, 120}, "[etc]": {65, 120}}
	s.Catalog.Items[17] = catalog.LootItem{Kind: "stackable", StackableType: "[etc]", StackLimit: 10000}
	role := Role{AccountID: 1, ID: 2, ConfigVersion: s.Catalog.Source.SaveIdentity()}
	plan := MoonRewardPlan{Run: "conquest-voucher", Source: role.ConfigVersion, Grants: []MoonRewardGrant{{Template: 17, Count: 3}}}
	if err := s.appendMoonVoucher(role, &plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Grants) != 2 || plan.Grants[0].Template != 17 || len(plan.WireRows()) != 2 {
		t.Fatal("conquest original rows changed", plan)
	}
	state, err := s.ApplyMoonRewards(json.RawMessage(`{"inventory":{"version":"ordinary-bag-v1","gold":15}}`), plan)
	if err != nil {
		t.Fatal(err)
	}
	bag, err := inventory.ReadBag(state)
	if err != nil || len(bag.Items) != 2 || bag.Gold != 15 {
		t.Fatal("conquest award was not delivered", bag, err)
	}
	for _, item := range bag.Items {
		if item.Slot < 65 || item.Slot > 120 {
			t.Fatal("voucher landed outside consumables page", bag)
		}
	}
}
