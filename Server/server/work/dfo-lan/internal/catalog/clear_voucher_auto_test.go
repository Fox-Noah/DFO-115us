package catalog

import (
	"dfolan/internal/catalog/pvf"
	"testing"
)

func TestAutomaticClearVoucherRequiresOwnedTemplateValueAndNativeFlag(t *testing.T) {
	script := ScriptRecord{Cells: []pvf.Token{{Type: 3, Text: "[auto use on drop]"}, {Type: 3, Text: "[local cera voucher]"}, {Type: 0, Value: 500}}}
	c := LootCatalog{Items: map[uint32]LootItem{199991500: {Kind: "stackable", Script: script}, 900: {Kind: "stackable", Script: script}}}
	if amount, auto, err := AutomaticClearVoucherAmount(c, 199991500); err != nil || !auto || amount != 500 {
		t.Fatal(amount, auto, err)
	}
	if _, auto, err := AutomaticClearVoucherAmount(c, 900); err != nil || auto {
		t.Fatal("unrelated native automatic item was generalized", auto, err)
	}
	item := c.Items[199991500]
	item.Script.Cells = item.Script.Cells[1:]
	c.Items[199991500] = item
	if _, auto, err := AutomaticClearVoucherAmount(c, 199991500); err != nil || auto {
		t.Fatal("manual legacy voucher changed", auto, err)
	}
	item.Script.Cells = []pvf.Token{{Type: 3, Text: "[auto use on drop]"}}
	c.Items[199991500] = item
	if _, _, err := AutomaticClearVoucherAmount(c, 199991500); err == nil {
		t.Fatal("missing value treated as valid automatic voucher")
	}
}
