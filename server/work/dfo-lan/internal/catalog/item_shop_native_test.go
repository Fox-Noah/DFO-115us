package catalog

import (
	"dfolan/internal/catalog/pvf"
	"strings"
	"testing"
)

func nativeShopFixture() ScriptRecord {
	return ScriptRecord{Path: "itemshop/source.shp", SHA256: strings.Repeat("a", 64), Cells: []pvf.Token{
		{Type: 3, Text: "[NPC]"}, {Value: 50}, {Type: 3, Text: "[type]"}, {Type: 6, Text: "[etc shop]"}, {Type: 3, Text: "[tab]"}, {Type: 3, Text: "[sell item list]"},
		{Type: 3, Text: "[item]"}, {Value: 0}, {Type: 3, Text: "[index]"}, {Value: 900}, {Type: 3, Text: "[/item]"},
		{Type: 3, Text: "[item]"}, {Value: 1}, {Type: 3, Text: "[index]"}, {Value: 900}, {Type: 3, Text: "[purchase amount]"}, {Value: 7}, {Type: 3, Text: "[need material]"}, {Value: 800}, {Value: 10}, {Type: 3, Text: "[/need material]"}, {Type: 3, Text: "[/item]"},
		{Type: 3, Text: "[item]"}, {Value: 2}, {Type: 3, Text: "[index]"}, {Value: 900}, {Type: 3, Text: "[need material]"}, {Value: 801}, {Value: 20}, {Type: 3, Text: "[/need material]"}, {Type: 3, Text: "[/item]"}, {Type: 3, Text: "[/sell item list]"},
	}}
}
func TestNativeItemShopKeepsSourceRowsAndFirstPayableOffer(t *testing.T) {
	shop, err := ParseNativeItemShop(nativeShopFixture())
	if err != nil || shop.Npc != 50 || len(shop.Offers) != 3 || shop.Offers[0].PurchaseAmount != 1 || shop.Offers[1].Materials[0].Count != 10 {
		t.Fatal(shop, err)
	}
	raw := ItemShops{Model: ItemShopModel, Source: pvf.ArchiveSnapshot{Checksum: strings.Repeat("a", 64)}, Shops: map[string]ItemShop{"40": shop}}
	s, err := NewItemShops(raw)
	if err != nil {
		t.Fatal(err)
	}
	materials, listed, paid := s.Materials(40, 900)
	if !listed || !paid || materials[0].Template != 800 || s.PurchaseAmount(40, 900) != 7 {
		t.Fatal("first payable policy changed")
	}
	raw.Shops["40"].Offers[1].Materials[0].Count = 999
	raw.Shops["40"].Offers[1].PurchaseAmount = 999
	delete(raw.Shops, "40")
	materials, _, _ = s.Materials(40, 900)
	if materials[0].Count != 10 || s.PurchaseAmount(40, 900) != 7 {
		t.Fatal("external source aliases lookup")
	}
}

func TestNativeItemShopPathsFollowDeclarationsAcrossContentRoots(t *testing.T) {
	for _, name := range []string{"itemshop/a.shp", "live/event/jpn/2022/0713_beckyadventurerequest/300000057_beckeyshop.shp", "contents/local/new_vendor.shp"} {
		if !validItemShopScriptPath(name) {
			t.Fatal("current declared SHP root refused", name)
		}
	}
	for _, name := range []string{"../outside.shp", "/absolute.shp", "itemshop/../a.shp", "itemshop\\a.shp", "itemshop/A.shp", "itemshop/a.stk", ""} {
		if validItemShopScriptPath(name) {
			t.Fatal("malformed SHP source binding accepted", name)
		}
	}
}
func TestNativeItemShopRefusesPartialPaymentsAndUnclosedItems(t *testing.T) {
	for _, tag := range []string{"[/item]", "[/need material]", "[/sell item list]"} {
		t.Run(tag, func(t *testing.T) {
			s := nativeShopFixture()
			for n, c := range s.Cells {
				if c.Text == tag {
					s.Cells = append(s.Cells[:n:n], s.Cells[n+1:]...)
					break
				}
			}
			if _, err := ParseNativeItemShop(s); err == nil {
				t.Fatal("malformed source accepted")
			}
		})
	}
}

func TestNativeItemShopRetainsAdmissionForSourceTabWithoutListOpener(t *testing.T) {
	script := nativeShopFixture()
	script.Cells = append(script.Cells, pvf.Token{Type: 3, Text: "[tab]"}, pvf.Token{Type: 3, Text: "[item]"}, pvf.Token{Value: 31}, pvf.Token{Type: 3, Text: "[index]"}, pvf.Token{Value: 901}, pvf.Token{Type: 3, Text: "[/item]"}, pvf.Token{Type: 3, Text: "[/sell item list]"})
	shop, err := ParseNativeItemShop(script)
	if err != nil || len(shop.Offers) != 3 {
		t.Fatal("previously excluded source tab became enabled", err)
	}
}

func TestNativeItemShopRoutesFollowCurrentListAndExplicitAliases(t *testing.T) {
	entries := []IndexEntry{{ID: 10, Path: "itemshop/a.shp"}, {ID: 20, Path: "itemshop/b.shp"}, {ID: 30, Path: "itemshop/new.shp"}}
	routes, err := currentItemShopRoutes(entries, []ItemShopRoute{{ServerShopID: 20, NativeShopID: 10}, {ServerShopID: 99, ScriptPath: "itemshop/local.shp"}})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[uint32]ItemShopRoute{}
	for _, r := range routes {
		if _, exists := byID[r.ServerShopID]; exists {
			t.Fatal("duplicate routing key", r)
		}
		byID[r.ServerShopID] = r
	}
	if len(byID) != 4 || byID[30].NativeShopID != 30 || byID[20].NativeShopID != 10 || byID[99].ScriptPath != "itemshop/local.shp" {
		t.Fatal("current native shops or explicit alias were lost", byID)
	}
	if routes, err = currentItemShopRoutes(entries[:1], nil); err != nil || len(routes) != 1 || routes[0].NativeShopID != 10 {
		t.Fatal("an override file must not be required for current native routes", routes, err)
	}
	for _, bad := range [][]ItemShopRoute{
		{{ServerShopID: 20, NativeShopID: 10}, {ServerShopID: 20, NativeShopID: 30}},
		{{ServerShopID: 0, NativeShopID: 10}},
		{{ServerShopID: 20, NativeShopID: 10, ScriptPath: "itemshop/a.shp"}},
	} {
		if _, err := currentItemShopRoutes(entries, bad); err == nil {
			t.Fatal("malformed alias policy accepted", bad)
		}
	}
}

func TestNativeItemShopAllowsCurrentEmptyOffersAndEmptyCatalog(t *testing.T) {
	s := nativeShopFixture()
	s.Cells = append(append([]pvf.Token(nil), s.Cells[:6]...), pvf.Token{Type: 3, Text: "[/sell item list]"})
	shop, err := ParseNativeItemShop(s)
	if err != nil || len(shop.Offers) != 0 {
		t.Fatal("valid empty shop was refused", shop, err)
	}
	c := ItemShops{Model: ItemShopModel, Source: pvf.ArchiveSnapshot{Checksum: strings.Repeat("f", 64)}, Shops: map[string]ItemShop{"40": shop}}
	shops, err := NewItemShops(c)
	if err != nil {
		t.Fatal(err)
	}
	if _, listed, _ := shops.Materials(40, 900); listed {
		t.Fatal("empty current shop invented an offer")
	}
	c.Shops = nil
	if shops, err = NewItemShops(c); err != nil || len(shops.Shops) != 0 {
		t.Fatal("valid current empty shop catalog rejected", err)
	}
}
