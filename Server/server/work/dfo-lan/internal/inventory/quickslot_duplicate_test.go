package inventory

import (
	"testing"

	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
)

func TestGrantMergesIntoQuickSlotStack(t *testing.T) {
	rules, err := LoadBagRules("../../configs/inventory.current37.json")
	if err != nil {
		t.Fatal(err)
	}
	const potion = 10418028
	cat := catalog.LootCatalog{
		Source: pvf.ArchiveSnapshot{Checksum: "7ef2db59331f7e5b18b2f250b8b907526bf2c94b17a7312036cf599644d88e80"},
		Items:  map[uint32]catalog.LootItem{potion: {ID: potion, Kind: "stackable", StackableType: "[waste]"}},
	}
	// 堆整个在 belt（3）上：Add 必须并进它，而不是在消耗品段另起一叠。
	belt := Bag{Version: "ordinary-bag-v1", Items: []BagItem{{Slot: 3, Template: potion, Amount: 12}}}
	out, slot, err := belt.Add(cat, rules, potion, 30)
	if err != nil {
		t.Fatal(err)
	}
	if slot != 3 || len(out.Items) != 1 || out.Items[0].Amount != 42 {
		t.Fatalf("grant must merge into the belt stack: slot=%d items=%+v", slot, out.Items)
	}
	// 商店路径（addStackable）同规则。
	out2, slot, err := out.Buy(rules, potion, 10, 0, "[waste]")
	if err != nil {
		t.Fatal(err)
	}
	if slot != 3 || len(out2.Items) != 1 || out2.Items[0].Amount != 52 {
		t.Fatalf("buy must merge into the belt stack: slot=%d items=%+v", slot, out2.Items)
	}
	// 邮件附件路径（AddMailItem）同规则。
	mail := Bag{Version: "ordinary-bag-v1", Items: []BagItem{{Slot: 3, Template: potion, Amount: 12}}}
	out3, err := mail.AddMailItem(cat, rules, nil, MailItem{Stack: &BagItem{Template: potion, Amount: 30}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out3.Items) != 1 || out3.Items[0].Slot != 3 || out3.Items[0].Amount != 42 {
		t.Fatalf("mail attachment must merge into the belt stack: %+v", out3.Items)
	}
}
