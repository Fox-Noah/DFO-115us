package character

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/inventory"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func currentOdysseyRewardFixture(t *testing.T, level byte) (*ProgressionService, Character) {
	t.Helper()
	raw := json.RawMessage(`{"level":100,"inventory":{"version":"ordinary-bag-v1","gold":321},"future":"keep","creation_mode":2}`)
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	fields["level"], _ = json.Marshal(level)
	raw, _ = json.Marshal(fields)
	req := append([]byte{0, 4, 0, 0, 0}, []byte("test")...)
	req = append(req, 0, 0, 0, 0, 0, 0, 255, 0, 1, 0, 2, 0)
	for len(req)%8 != 0 {
		req = append(req, 0)
	}
	items := map[uint32]catalog.LootItem{
		8101: {ID: 8101, Kind: "stackable", StackableType: "[waste]", StackLimit: 9, Grade: 27, Rarity: 3, Script: catalog.ScriptRecord{Path: "current/waste.stk"}},
		8102: {ID: 8102, Kind: "stackable", StackableType: "[booster selection]", StackLimit: 5},
		8200: {ID: 8200, Kind: "stackable", StackableType: "[waste]", StackLimit: 9},
		8300: {ID: 8300, Kind: "stackable", StackableType: "[booster]", StackLimit: 1},
	}
	s := &ProgressionService{Rules: GrowthRules{LevelCap: 100}, Odyssey: &catalog.OdysseyGrowth{ClearLevels: map[uint32]byte{99: 115}, Gifts: map[byte]uint32{20: 8101, 40: 8102}, GraduateReward: 8200}, CompletionRewards: &catalog.OdysseyCompletionRewards{Honor: catalog.OdysseyCompletionItem{Template: 8300, Count: 1}}, CompletionAwarder: &inventory.Awarder{Catalog: catalog.LootCatalog{Items: items}, Rules: inventory.BagRules{Slots: map[string][2]uint16{"[waste]": {65, 66}, "[booster selection]": {67, 68}, "[booster]": {69, 70}}, EquipmentSlots: [2]uint16{10, 20}, MissingStackLimit: 1}}}
	s.Chapters = &catalog.OdysseyChapters{Chapters: []catalog.OdysseyChapter{{Number: 1, Dungeons: []uint32{99}, Final: 99}}}
	role := Character{WireID: 1, ConfigVersion: "historical-source-metadata", Request: req, State: raw}
	return s, completionState(t, role, map[string]any{"odyssey_completed_dungeons": []uint32{99}})
}

func TestOdysseyCurrentGraduationTargetAndPreservedLegacy(t *testing.T) {
	for _, tc := range []struct{ native, cap, want byte }{{115, 100, 100}, {80, 100, 80}, {100, 90, 90}} {
		s, role := currentOdysseyRewardFixture(t, tc.want)
		s.Odyssey.ClearLevels = map[uint32]byte{1: 20, 2: tc.native}
		s.Chapters = &catalog.OdysseyChapters{Chapters: []catalog.OdysseyChapter{{Number: 1, Dungeons: []uint32{1, 2}, Final: 2}}}
		role = completionState(t, role, map[string]any{"odyssey_completed_dungeons": []uint32{1, 2}})
		s.Rules.LevelCap = tc.cap
		got, err := s.OdysseyGraduationTarget()
		if err != nil || got != tc.want {
			t.Fatal(got, err)
		}
		raw, _, err := s.ApplyOdysseyGraduation(role)
		if err != nil {
			t.Fatal("metadata gated graduation", err)
		}
		var state State
		_ = json.Unmarshal(raw, &state)
		if !state.OdysseyGraduated || state.Level != tc.want {
			t.Fatal(state)
		}
		low := completionState(t, role, map[string]any{"level": tc.want - 1})
		if _, _, err = s.ApplyOdysseyGraduation(low); err == nil {
			t.Fatal("graduated too early")
		}
	}
	s, role := currentOdysseyRewardFixture(t, 115)
	if _, _, err := s.ApplyOdysseyGraduation(role); err != nil {
		t.Fatal("legacy 115 rejected", err)
	}
	s.Odyssey.ClearLevels = nil
	if _, err := s.OdysseyGraduationTarget(); err == nil {
		t.Fatal("missing native targets guessed")
	}
}

func TestOdysseyCurrentGiftAndGraduationUseActualItems(t *testing.T) {
	s, role := currentOdysseyRewardFixture(t, 100)
	c, err := OdysseyGiftCatalog(s.Odyssey, s.CompletionAwarder.Catalog)
	if err != nil || !reflect.DeepEqual(c.Items[8101], s.CompletionAwarder.Catalog.Items[8101]) {
		t.Fatal("current gift metadata replaced", err)
	}
	for _, row := range []struct {
		level byte
		id    uint32
	}{{20, 8101}, {40, 8102}} {
		raw, _, err := s.ApplyOdysseyGift(role, row.level, row.id)
		if err != nil {
			t.Fatal(err)
		}
		role.State = raw
	}
	raw, _, err := s.ApplyOdysseyGraduation(role)
	if err != nil {
		t.Fatal(err)
	}
	role.State = raw
	raw, _, err = s.ApplyOdysseyGraduationReward(role)
	if err != nil {
		t.Fatal(err)
	}
	bag, err := inventory.ReadBag(raw)
	if err != nil || len(bag.Items) != 3 || bag.Items[0].Template != 8101 || bag.Items[1].Template != 8102 || bag.Items[2].Template != 8200 {
		t.Fatal("native reward type not granted", bag, err)
	}
	if bag.Items[0].Slot != 65 || bag.Items[1].Slot != 67 || bag.Items[2].Slot != 66 {
		t.Fatal("fake booster slots used", bag.Items)
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	if string(fields["future"]) != `"keep"` || bag.Gold != 321 {
		t.Fatal("unrelated save lost")
	}
	// Current native equipment is a real equipment award, not a synthetic box.
	gear, err := inventory.NewEquipmentCatalog(inventory.EquipmentCatalog{Rows: []inventory.EquipmentDefinition{{ID: 8400, Path: "current/weapon.equ", SHA256: strings.Repeat("a", 64), Fields: map[string][]pvf.Token{"[equipment type]": {{Type: 6, Text: "[weapon]"}}, "[rarity]": {{Type: 0, Value: 3}}, "[durability]": {{Type: 0, Value: 55}}}}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.CompletionAwarder.Equipment = gear
	s.CompletionAwarder.Catalog.Items[8400] = catalog.LootItem{ID: 8400, Kind: "equipment"}
	s.Odyssey.GraduateReward = 8400
	raw, _, err = s.ApplyOdysseyGraduationReward(role)
	if err != nil {
		t.Fatal(err)
	}
	bag, _ = inventory.ReadBag(raw)
	if len(bag.Equipment) != 1 || bag.Equipment[0].Template != 8400 || bag.Equipment[0].Durability != 55 {
		t.Fatal("equipment consumer bypassed", bag)
	}
	s.Odyssey.GraduateReward = 8999
	if _, _, err = s.ApplyOdysseyGraduationReward(role); err == nil || !strings.Contains(err.Error(), "8999") {
		t.Fatal("unknown current reward ignored", err)
	}
}

func TestOdysseyCurrentHonorPolicyIsIndependent(t *testing.T) {
	s, role := currentOdysseyRewardFixture(t, 100)
	raw, proof, mail, err := s.ApplyOdysseyHonorMail(role, false)
	if err != nil {
		t.Fatal("local honor blocked by native different template", err)
	}
	var attachment inventory.MailItem
	_ = json.Unmarshal(mail, &attachment)
	if attachment.Stack.Template != 8300 || attachment.Stack.Amount != 1 {
		t.Fatal(attachment)
	}
	var detail struct{ Level, GraduationTarget byte }
	// Inspect the actual proof fields rather than source provenance.
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(proof, &fields)
	_ = json.Unmarshal(fields["level"], &detail.Level)
	_ = json.Unmarshal(fields["graduation_target"], &detail.GraduationTarget)
	if detail.Level != 100 || detail.GraduationTarget != 100 {
		t.Fatal(string(proof))
	}
	_ = json.Unmarshal(raw, &fields)
	if string(fields["future"]) != `"keep"` {
		t.Fatal("honor lost state")
	}
	_, _, mail, err = s.ApplyOdysseyHonorMail(role, true)
	if err != nil || len(mail) != 0 {
		t.Fatal("matching legacy payment repeated", err)
	}
}
