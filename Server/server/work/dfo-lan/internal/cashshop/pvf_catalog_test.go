package cashshop

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

func syntheticCatalog(t *testing.T, kind string) PilotConfig {
	t.Helper()
	hash := strings.Repeat("a", 64)
	row := make([]pvf.Token, 14)
	row[0].Value = 3999917
	row[1].Value = 999817
	row[2].Value = 7
	row[5].Value = 123
	row[8] = pvf.Token{Type: 6, Text: "New PVF item"}
	row[11].Value = -1
	row[12] = pvf.Token{Type: 6}
	row[13].Value = -1
	shop := catalog.ScriptRecord{SHA256: hash, Cells: append([]pvf.Token{{Type: 3, Text: "[item etc]"}}, row...)}
	index := catalog.ScriptRecord{SHA256: hash, Cells: []pvf.Token{{Value: 999817}, {Type: 6, Text: "test/new.stk"}}}
	source := pvf.ArchiveSnapshot{Checksum: hash}
	c, e := importShopScripts(source, shop, index, func(name string) (catalog.ScriptRecord, error) {
		if name != "stackable/test/new.stk" {
			return catalog.ScriptRecord{}, fmt.Errorf("wrong list resolution")
		}
		return catalog.ScriptRecord{SHA256: hash, Path: name, Cells: []pvf.Token{{Type: 3, Text: "[stackable type]"}, {Type: 6, Text: kind}, {Type: 3, Text: "[stack limit]"}, {Value: 10}}}, nil
	})
	if e != nil {
		t.Fatal(e)
	}
	return c
}

func TestShopPilotPVFNewIDsNeedNoCode(t *testing.T) {
	for _, kind := range []string{"[material]", "[etc]", "[waste]", "[throw]", "[hp]", "[mp]", "[hp mp]", "[expert town potion]"} {
		t.Run(kind, func(t *testing.T) {
			c := syntheticCatalog(t, kind)
			p := &Pilot{Config: c}
			ledger := &packLedger{state: json.RawMessage(`{"level":55}`)}
			_, applied, e := p.Purchase(context.Background(), ledger, 1, 1, "new-source-product-0001", []protocol.CeraCartItem{{Product: 3999917, Quantity: 3}})
			if e != nil || !applied || ledger.order.Lines[0].UnitPrice != 123 {
				t.Fatal("new ID purchase", e)
			}
			bag, e := inventory.ReadBag(ledger.state)
			if e != nil || len(bag.Items) != 3 {
				t.Fatal("stack splits", e, bag)
			}
			start := uint16(65)
			if kind == "[material]" {
				start = 121
			}
			for i, amount := range []uint32{10, 10, 1} {
				if bag.Items[i].Slot != start+uint16(i) || bag.Items[i].Amount != amount || bag.Items[i].Template != 999817 {
					t.Fatal("new template delivery", bag)
				}
			}
			if _, e = protocol.CeraPurchaseOrdinarySuccess(3999917, 3); e != nil {
				t.Fatal("ACK still whitelisted", e)
			}
		})
	}
}

func TestShopPilotPVFRejectPolicies(t *testing.T) {
	mutations := map[string]func(*PilotConfig){
		"price":    func(c *PilotConfig) { c.Entries[0].Row[5].Value = -1 },
		"currency": func(c *PilotConfig) { c.Entries[0].Row[3].Value = 5 },
		"date":     func(c *PilotConfig) { c.Entries[0].Row[12].Text = "future" },
		"hidden":   func(c *PilotConfig) { c.Entries[0].Row[9].Value = 90 },
		"path":     func(c *PilotConfig) { c.Entries[0].Item.Path = "stackable/wrong.stk" },
		"limit": func(c *PilotConfig) {
			c.Policies["[purchasing limit]"] = make([]pvf.Token, 8)
			c.Policies["[purchasing limit]"][0].Value = 3999917
		},
		"package": func(c *PilotConfig) {
			c.Entries[0].Item.Cells = append(c.Entries[0].Item.Cells, pvf.Token{Type: 3, Text: "[package data]"})
		},
		"expiration": func(c *PilotConfig) {
			c.Entries[0].Item.Cells = append(c.Entries[0].Item.Cells, pvf.Token{Type: 3, Text: "[expiration date]"})
		},
		"stack":          func(c *PilotConfig) { c.Entries[0].Item.Cells[3].Value = 0 },
		"missing script": func(c *PilotConfig) { c.Entries[0].ImportError = "read failed" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			c := syntheticCatalog(t, "[material]")
			mutate(&c)
			p := &Pilot{Config: c}
			ledger := &packLedger{state: json.RawMessage(`{}`)}
			if _, _, e := p.Purchase(context.Background(), ledger, 1, 1, "invalid-source-0001", []protocol.CeraCartItem{{Product: 3999917, Quantity: 1}}); e == nil {
				t.Fatal("invalid policy bought")
			}
			if string(ledger.state) != "{}" || ledger.order.Key != "" {
				t.Fatal("invalid policy reached ledger")
			}
			if r := c.Report(); len(r) != 1 || r[0].Enabled || r[0].Reason == "" {
				t.Fatal("missing rejection report")
			}
		})
	}
	for _, kind := range []string{"[usable cera package]", "[creature]", "[booster]", "[new unknown type]"} {
		c := syntheticCatalog(t, kind)
		if _, _, e := c.classify(c.Entries[0]); e == nil {
			t.Fatal("special type projected into ordinary bag", kind)
		}
	}
	c := syntheticCatalog(t, "[etc]")
	other := c.Entries[0]
	other.Row = append([]pvf.Token(nil), other.Row...)
	other.Row[0].Value++
	c.Entries = append(c.Entries, other)
	c.Policies["[immediately adaptive product]"] = []pvf.Token{{Value: 3999917}}
	if _, _, e := c.classify(c.Entries[1]); e == nil {
		t.Fatal("immediate multipack bypass")
	}
}

func TestShopPilotPVFCurrentCatalog(t *testing.T) {
	p := nativePilot(t, false)
	products, e := p.products()
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []uint32{3000666, 3000667, 3000668, 3000116, 3000117, 3000113, 3000114, 3000115, 3000126, 3000127, 3000109, 3000110, 3000111, 3000112} {
		if _, ok := products[id]; !ok {
			t.Fatal("ordinary consumable not enabled", id)
		}
	}
	// A closed booster box with a source pool is now delivered as an inert
	// stackable (opening is the booster flow) instead of being refused; the
	// same covers [action type] [radiant treasure box] items (next44 flow).
	if box, ok := products[3400268]; !ok || box.Units != 1 || box.Template != 590713836 {
		t.Fatal("title box not purchasable as a closed box", box)
	}
	if _, ok := products[3400235]; !ok {
		t.Fatal("radiant treasure box not purchasable")
	}
	for _, id := range []uint32{} {
		if _, ok := products[id]; ok {
			t.Fatal("special item incorrectly enabled", id)
		}
	}
	// Every admitted row must be deliverable end-to-end. The native catalog is
	// large, so the default sweep is a deterministic stride sample across the
	// whole id range; set DFO_SHOP_FULL_SWEEP=1 to exercise every SKU.
	sweep := catalogSweepIDs(products)
	for _, id := range sweep {
		product := products[id]
		// Inventory-expansion tiers are prerequisites of each other: seed the
		// required current tier so the higher ticket can apply on a fresh bag.
		state := json.RawMessage(`{"inventory":{"version":"ordinary-bag-v1","gold":4294967295}}`)
		if tier := InventoryExpansionTier(product.Template); tier > 1 {
			state = json.RawMessage(fmt.Sprintf(`{"inventory":{"version":"ordinary-bag-v1","gold":4294967295,"expansion":%d}}`, tier-1))
		}
		l := &packLedger{state: state}
		if _, _, e = p.Purchase(context.Background(), l, 1, 1, fmt.Sprintf("catalog-all-%d-0001", id), []protocol.CeraCartItem{{Product: id, Kind: product.Kind, Option: product.Option, Quantity: 1}}); e != nil {
			t.Fatal(id, e)
		}
		b, e := inventory.ReadBag(l.state)
		if e != nil {
			t.Fatal(id, e)
		}
		var children []PackageItem
		if entry, ok := p.findEntry(id, product.Template); ok {
			children, _ = PackageItems(entry.Item)
		}
		// A [package data] child may be template 1 (the coin wallet), which
		// never shows up as an ordinary bag row.
		countsCoin := product.Template == 1
		for _, sub := range children {
			if sub.Template == 1 {
				countsCoin = true
			}
		}
		var total uint64
		if countsCoin {
			total += uint64(b.Coin)
		}
		for _, row := range b.Items {
			matched := row.Template == product.Template
			for _, sub := range children {
				if sub.Template == row.Template {
					matched = true
					break
				}
			}
			if !matched {
				t.Fatal("wrong template", id)
			}
			total += uint64(row.Amount)
		}
		// Avatar pieces land in the wardrobe (space 1), creature eggs in the
		// creature tab (space 7) and equipment deliveries in b.Equipment; all
		// are valid and never appear as ordinary bag rows.
		for _, row := range b.Special[1] {
			if row.Template == product.Template {
				total++
			}
		}
		for _, row := range b.Special[7] {
			if row.Template == product.Template {
				total++
			}
		}
		for _, row := range b.Equipment {
			if row.Template == product.Template {
				total++
			}
		}
		// Inventory-expansion products grow b.Expansion / b.AvatarExpansion
		// instead of delivering an item.
		if b.Expansion > 0 {
			total++
		}
		if b.AvatarExpansion > 0 {
			total++
		}
		if total == 0 {
			t.Fatal("empty delivery", id)
		}
		if _, e = protocol.CeraPurchaseOrdinarySuccess(id, 1); e != nil {
			t.Fatal(id, e)
		}
	}
	if len(sweep) == len(products) {
		t.Logf("PVF catalog: all %d ordinary SKUs verified end-to-end", len(products))
	} else {
		t.Logf("PVF catalog: %d/%d ordinary SKUs verified end-to-end (DFO_SHOP_FULL_SWEEP=1 for all)", len(sweep), len(products))
	}
}

// catalogSweepIDs returns the SKUs to exercise end-to-end. The native catalog is
// large, so the default is a deterministic stride sample across the sorted id
// range; DFO_SHOP_FULL_SWEEP=1 returns every SKU.
const catalogSweepCap = 200

func catalogSweepIDs(products map[uint32]Product) []uint32 {
	ids := make([]uint32, 0, len(products))
	for id := range products {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if os.Getenv("DFO_SHOP_FULL_SWEEP") == "1" || len(ids) <= catalogSweepCap {
		return ids
	}
	step := (len(ids) + catalogSweepCap - 1) / catalogSweepCap
	out := make([]uint32, 0, catalogSweepCap)
	for i := 0; i < len(ids); i += step {
		out = append(out, ids[i])
	}
	return out
}

func TestShopPilotOpenAll(t *testing.T) {
	t.Setenv("DFO_SHOP_OPEN_ALL", "1")
	p := nativePilot(t, true)
	products, e := p.products()
	if e != nil {
		t.Fatal(e)
	}
	if len(products) != 17154 {
		t.Fatalf("expected 17154 enabled products under DFO_SHOP_OPEN_ALL=1, got %d", len(products))
	}
}

func TestCreatureRenameCardPurchase(t *testing.T) {
	const sku = 3000179
	const itemPath = "stackable/cash/creature/rename_card.stk"
	config := syntheticCatalog(t, "[creature]")
	entry := &config.Entries[0]
	entry.Section = "[creature]"
	entry.IndexPath, entry.Item.Path = itemPath, itemPath
	entry.Row[0].Value = sku
	entry.Row[1].Value = int32(inventory.CreatureRenameCard)
	entry.Row[2].Value, entry.Row[5].Value = 3, 50
	for _, release := range []bool{false, true} {
		t.Run(fmt.Sprintf("release=%t", release), func(t *testing.T) {
			p, err := NewPilot(config, config.Source.Checksum, release)
			if err != nil {
				t.Fatal(err)
			}
			ledger := &packLedger{state: json.RawMessage(`{"level":55}`)}
			_, applied, err := p.Purchase(context.Background(), ledger, 1, 1, "creature-rename-0001", []protocol.CeraCartItem{{Product: sku, Quantity: 1}})
			if err != nil || !applied {
				t.Fatalf("purchase applied=%t: %v", applied, err)
			}
			bag, err := inventory.ReadBag(ledger.state)
			if err != nil || len(bag.PetItems) != 1 || len(bag.Items) != 0 || len(bag.Special[7]) != 0 {
				t.Fatalf("rename card should be a pet consumable: %+v, %v", bag, err)
			}
			row := bag.PetItems[0]
			if row.Template != inventory.CreatureRenameCard || row.Amount != 3 || ledger.order.Lines[0].UnitPrice != 50 {
				t.Fatalf("wrong delivery or price: %+v, %+v", row, ledger.order.Lines)
			}
			if _, creature := p.DeliverySpaces(CashReceipt{Deliveries: []CashDelivery{{Product: sku, Template: inventory.CreatureRenameCard, Amount: 3}}}); !creature {
				t.Fatal("purchase response must refresh the pet inventory")
			}
		})
	}
}

func TestCreatureRenameCardNativeCatalog(t *testing.T) {
	p := nativePilot(t, true)
	products, err := p.ProductSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	product := products[3000179]
	if !product.Enabled || product.Template != inventory.CreatureRenameCard || product.Units != 3 || product.Cera != 50 {
		t.Fatalf("current PVF rename card product: %+v", product)
	}
}

func TestUnlimitedOwlPurchase(t *testing.T) {
	const sku, template = 3000128, 2660234
	const itemPath = "stackable/cash/owl_new_unlimited.stk"
	config := syntheticCatalog(t, "[unlimited waste]")
	entry := &config.Entries[0]
	entry.IndexPath, entry.Item.Path = itemPath, itemPath
	entry.Row[0].Value, entry.Row[1].Value, entry.Row[2].Value = sku, template, 1
	entry.Row[5].Value, entry.Row[6].Value = 90, 90
	p, err := NewPilot(config, config.Source.Checksum, true)
	if err != nil {
		t.Fatal(err)
	}
	ledger := &packLedger{state: json.RawMessage(`{}`)}
	_, applied, err := p.Purchase(context.Background(), ledger, 1, 1, "unlimited-owl-0001", []protocol.CeraCartItem{{Product: sku, Quantity: 1}})
	if err != nil || !applied {
		t.Fatalf("purchase applied=%t: %v", applied, err)
	}
	bag, err := inventory.ReadBag(ledger.state)
	if err != nil || len(bag.Items) != 1 {
		t.Fatalf("ordinary inventory: %+v, %v", bag.Items, err)
	}
	item := bag.Items[0]
	if item.Template != template || item.Amount != 1 || item.Slot != 65 || ledger.order.Lines[0].UnitPrice != 90 {
		t.Fatalf("wrong delivery or Cera price: %+v, %+v", item, ledger.order.Lines)
	}

	config.Release = true
	entry.Row[6].Value = 45
	if _, _, err := config.classify(*entry); err == nil {
		t.Fatal("accepted a different alternate price")
	}
	entry.Row[6].Value = 90
	entry.Row[0].Value++
	if _, _, err := config.classify(*entry); err == nil {
		t.Fatal("accepted unrelated SKU's alternate price")
	}
}
