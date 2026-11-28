package inventory

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func currentLevelDefinition(id uint32, kind string, level int32) EquipmentDefinition {
	return EquipmentDefinition{ID: id, Fields: map[string][]pvf.Token{
		"[equipment type]": {{Type: 6, Text: kind}}, "[minimum level]": {{Type: 0, Value: level}},
	}}
}

func TestCurrentEnhancementEmptyClassesAndRowPayments(t *testing.T) {
	oldGold, oldAmp := goldRules, amplifyUpgradeRules
	oldTickets, oldAmpTickets := reinforcementTickets, amplifyTickets
	oldBooks, oldPure, oldBeads := amplifyGrimoires, pureGrimoireTemplates, enchantBeadCards
	t.Cleanup(func() {
		goldRules, amplifyUpgradeRules = oldGold, oldAmp
		reinforcementTickets, amplifyTickets = oldTickets, oldAmpTickets
		amplifyGrimoires, pureGrimoireTemplates, enchantBeadCards = oldBooks, oldPure, oldBeads
	})
	sha := strings.Repeat("1", 64)
	c := &EnhancementCatalog{}
	c.Grimoires.Version, c.Grimoires.Source = 1, sha
	c.Enchant.Version, c.Enchant.Source = 1, sha
	c.Gold.Version, c.Gold.Source, c.Gold.MaxUpgradeLevel = 1, sha, 15
	c.Gold.Levels = []goldLevelRule{{Level: 0, MaterialTemplate: 9001, MaterialCount: 2}, {Level: 1, MaterialTemplate: 9002, MaterialCount: 3}}
	c.Gold.MaterialsPendingSafePath = []goldMaterialDefinition{{Template: 99999}}
	c.Gold.Gold.BaseByEquipLevel = []uint32{1}
	c.Gold.Gold.RarityWeight = []float64{1}
	c.Gold.Gold.RarityWeight100Lv = []float64{1}
	rows, weight := appendRuleRow(c.Gold.Gold.LevelWeight)
	c.Gold.Gold.LevelWeight = rows
	weight.Weights = []float64{1}
	c.Amplify.Version, c.Amplify.Source = 1, sha
	for i, id := range []uint32{9002, 9001} {
		rows, row := appendRuleRow(c.Amplify.Levels)
		c.Amplify.Levels = rows
		row.Level, row.MaterialTemplate, row.MaterialCount = i, id, uint32(i+1)
	}
	index := catalog.ItemIndex{Items: map[uint32]catalog.ItemIndexEntry{}}
	for _, id := range []uint32{9001, 9002} {
		index.Items[id] = catalog.ItemIndexEntry{ID: id, Kind: "stackable", Path: fmt.Sprintf("stackable/%d.stk", id), StackableType: "[material]"}
	}
	if err := c.bindCurrentMaterials(index); err != nil {
		t.Fatal("pending material became startup gate", err)
	}
	if len(c.Gold.Materials) != 2 || c.Gold.MaterialsPendingSafePath[0].Path != "" {
		t.Fatal(c.Gold.Materials)
	}
	if err := c.Activate(); err != nil {
		t.Fatal("valid empty classes refused", err)
	}
	if len(reinforcementTickets) != 0 || len(amplifyTickets) != 0 || len(amplifyGrimoires.Grimoires) != 0 || len(enchantBeadCards) != 0 {
		t.Fatal("empty source classes restored old rows")
	}
	for level, id := range []uint32{9001, 9002} {
		if got, ok := GoldMaterialTemplate(level); !ok || got != id {
			t.Fatal(level, got, ok)
		}
	}
	for level, id := range []uint32{9002, 9001} {
		if got, ok := AmplifyMaterialTemplate(level); !ok || got != id {
			t.Fatal(level, got, ok)
		}
	}
	c.Gold.Failure.PlayerMeasured.SuccessRatePercentByLevel = map[string]int{"default": 100}
	c.Amplify.Official.SuccessRatePercentByLevel = map[string]int{"default": 100}
	d := currentLevelDefinition(77, "[coat]", 1)
	d.Fields["[rarity]"] = []pvf.Token{{Type: 0, Value: 0}}
	svc := &WearService{Catalog: &EquipmentCatalog{index: map[uint32]EquipmentDefinition{77: d}}}
	roleFor := func(material uint32, amp bool) Role {
		rec := EquipmentRow(BagEquipment{Template: 77, Slot: 11})
		if amp {
			rec[amplifyTypeOffset] = 1
		}
		bag := Bag{Version: "ordinary-bag-v1", Gold: 10, Equipment: []BagEquipment{{Template: 77, Slot: 11, Record: rec[:]}}, Items: []BagItem{{Template: material, Slot: 121, Amount: 5}}}
		raw, e := SaveBag(json.RawMessage(`{"level":100}`), bag)
		if e != nil {
			t.Fatal(e)
		}
		return Role{State: raw}
	}
	request := protocol.ReinforcementRequest{EquipmentSpace: 0, EquipmentSlot: 11, EquipmentTemplate: 77, TicketSpace: 0, TicketSlot: 121, MaterialSlot: 0xffff}
	if next, _, _, err := svc.ApplyGoldReinforcement(roleFor(9002, false), json.RawMessage(`{}`), "wrong-row", request); err == nil || next != nil {
		t.Fatal("other-level gold material paid current row", err)
	}
	next, _, receipt, err := svc.ApplyGoldReinforcement(roleFor(9001, false), json.RawMessage(`{}`), "current-row", request)
	if err != nil || receipt.MaterialSpent != 2 || receipt.GoldSpent != 1 {
		t.Fatal(receipt, err)
	}
	bag, err := ReadBag(next)
	if err != nil || bag.Gold != 9 || len(bag.Items) != 1 || bag.Items[0].Amount != 3 {
		t.Fatal(bag, err)
	}
	request.Mode = 1
	if next, _, err := svc.ApplyAmplifyUpgrade(roleFor(9001, true), request); err == nil || next != nil {
		t.Fatal("other-level amplify material paid current row", err)
	}
	next, ampReceipt, err := svc.ApplyAmplifyUpgrade(roleFor(9002, true), request)
	if err != nil || ampReceipt.MaterialSpent != 1 {
		t.Fatal(ampReceipt, err)
	}
	bag, err = ReadBag(next)
	if err != nil || len(bag.Items) != 1 || bag.Items[0].Amount != 4 {
		t.Fatal(bag, err)
	}
	delete(index.Items, 9002)
	if err := c.bindCurrentMaterials(index); err == nil {
		t.Fatal("real enabled payment material missing but accepted")
	}
}

func TestCurrentJournalUsesExplicitPolicyWithoutWidening(t *testing.T) {
	rules, err := catalog.ParseEquipmentJournalRules(journalRulesSample)
	if err != nil {
		t.Fatal(err)
	}
	d := currentLevelDefinition(77, "[weapon]", 100)
	d.Fields["[rarity]"] = []pvf.Token{{Type: 0, Value: 4}}
	c := &EquipmentCatalog{index: map[uint32]EquipmentDefinition{77: d}}
	if _, ok := JournalLimit(c, &rules, 77); ok {
		t.Fatal("UI/source inferred unrestricted eligibility")
	}
	p := filepath.Join(t.TempDir(), "journal-policy.json")
	if err = os.WriteFile(p, []byte(`{"minimum_level":100,"rarities":[4]}`), 0600); err != nil {
		t.Fatal(err)
	}
	policy, err := catalog.ReadJournalEligibilityPolicy(p)
	if err != nil {
		t.Fatal(err)
	}
	rules.LocalEligibility = &policy
	if limit, ok := JournalLimit(c, &rules, 77); !ok || limit != 99 {
		t.Fatal(limit, ok)
	}
	d.Fields["[rarity]"][0].Value = 2
	if _, ok := JournalLimit(c, &rules, 77); ok {
		t.Fatal("explicit rarity policy ignored")
	}
}

func TestCurrentOathLevelUsesDefinitionAcrossConsumers(t *testing.T) {
	d := currentLevelDefinition(10, "[oath]", 100)
	gear := &EquipmentCatalog{index: map[uint32]EquipmentDefinition{10: d}}
	validate := OathEquipmentEligibility(gear)
	if err := validate(10, 100); err != nil {
		t.Fatal(err)
	}
	s := &ItemService{Equipment: gear}
	role := Role{State: json.RawMessage(`{"level":100}`)}
	if err := s.primerSlotReject(role, "[oath]", 10, 47); err != "" {
		t.Fatal(err)
	}
	if err := validate(10, 99); err == nil {
		t.Fatal("source minimum ignored")
	}
	d.Fields["[minimum level]"][0].Value = 110
	if err := validate(10, 100); err == nil {
		t.Fatal("current source change ignored")
	}
	if err := s.primerSlotReject(role, "[oath]", 10, 47); err == "" {
		t.Fatal("transform ignored current source")
	}
	d.Fields["[equipment type]"][0].Text = "[weapon]"
	if err := validate(10, 200); err == nil {
		t.Fatal("non-oath accepted")
	}
}

func TestCurrentClearCubeAndShieldDeclarations(t *testing.T) {
	previous := clearCubeSourceChecksum
	t.Cleanup(func() { clearCubeSourceChecksum = previous })
	source := strings.Repeat("1", 64)
	SetClearCubeSource(source)
	item := catalog.LootItem{ID: 3037, Kind: "stackable", StackableType: "[material]", Script: catalog.ScriptRecord{Path: "stackable/current_cube.stk", SHA256: strings.Repeat("2", 64)}}
	if _, e := WithClearCubeItem(catalog.LootCatalog{Source: pvf.ArchiveSnapshot{Checksum: source}}, item); e != nil {
		t.Fatal("legal current hash refused", e)
	}
	item.Kind = "equipment"
	if _, e := WithClearCubeItem(catalog.LootCatalog{Source: pvf.ArchiveSnapshot{Checksum: source}}, item); e == nil {
		t.Fatal("invalid cube accepted")
	}
	c := &KnightShields{Source: pvf.ArchiveSnapshot{Checksum: source}, WearSource: source, WindowSHA256: strings.Repeat("2", 64), Chain: "etc/character/knight/currentwindow.etc"}
	for _, count := range []int{0, 2, 26} {
		c.Rows = nil
		for i := 0; i < count; i++ {
			c.Rows = append(c.Rows, KnightShieldRow{Position: uint16(i + 1), Item: uint32(i + 1), EquSHA256: strings.Repeat("3", 64), WearSlot: 24, Condition: "level", RequiredLevel: 1})
		}
		if e := c.Validate(source); e != nil {
			t.Fatal("current row count refused", count, e)
		}
	}
	if protocol.KnightDeckSize != 5 {
		t.Fatal("wire slot contract changed")
	}
	c.Rows[0].Item = c.Rows[1].Item
	if e := c.Validate(source); e == nil {
		t.Fatal("duplicate current shield accepted")
	}
}

func TestCurrentDisjointInstallationChangesRewardsAndRetainsEmpty(t *testing.T) {
	previous := activeDisjointRules.Load()
	t.Cleanup(func() { activeDisjointRules.Store(previous) })
	r := &catalog.DisjointRules{Source: pvf.ArchiveSnapshot{Checksum: strings.Repeat("1", 64)}, Script: catalog.ScriptRecord{Path: catalog.DisjointRulesPath, SHA256: strings.Repeat("2", 64)}, CubeTemplates: []uint32{9001}, Events: map[uint32]catalog.DisjointEventReward{}, ExcludeExpand: map[uint32]bool{}, Groups: []catalog.DisjointRuleGroup{{MinLevel: 10, MaxLevel: 20, CubeBase: 10, CubeRarityMultipliers: []float64{1}, AdditionalResult: [][]uint32{{9100, 9100}}, AdditionalConst: []catalog.DisjointAdditionalConst{{Divisor1: 4, Divisor2: 4}}}}}
	if e := InstallDisjointRules(r); e != nil {
		t.Fatal(e)
	}
	r.Groups[0].AdditionalResult[0][0] = 9200
	r.Groups[0].AdditionalResult[0][1] = 9200
	info := DisjointEquipmentInfo{Template: 77, MinimumLevel: 12, Rarity: 0, Value: 100}
	want := []DisjointRewardItem{{Template: 9001, Count: 2}, {Template: 9100, Count: 3}}
	if got := CalculateDisjointRewards(info, rand.New(rand.NewSource(1))); !reflect.DeepEqual(got, want) {
		t.Fatal(got, want)
	}
	if got := CalculateExtractionRewards(info); !reflect.DeepEqual(got, []DisjointRewardItem{{Template: 3227, Count: 1}, {Template: 9100, Count: 1}}) {
		t.Fatal(got)
	}
	if e := InstallDisjointRules(r); e != nil {
		t.Fatal(e)
	}
	if got := CalculateDisjointRewards(info, rand.New(rand.NewSource(1))); got[1].Template != 9200 {
		t.Fatal("new source ignored", got)
	}
	info.MinimumLevel = 9
	if got := CalculateDisjointRewards(info, rand.New(rand.NewSource(1))); len(got) != 0 {
		t.Fatal("old group fallback", got)
	}
	r.Groups = nil
	r.Events = map[uint32]catalog.DisjointEventReward{}
	if e := InstallDisjointRules(r); e != nil {
		t.Fatal(e)
	}
	info.MinimumLevel = 12
	if got := CalculateDisjointRewards(info, rand.New(rand.NewSource(1))); len(got) != 0 {
		t.Fatal("removed source restored", got)
	}
}
