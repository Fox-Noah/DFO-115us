package cashshop

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"os"
	"runtime"
	"sort"
	"strconv"
	"testing"
	"time"
)

// Run against the deployed archive after the wardrobe source has been packed.
// The expected count comes from the independently audited player-avatar scope.
func TestWardrobeCurrentCatalog(t *testing.T) {
	wantText := os.Getenv("DFO_WARDROBE_EXPECTED_PIECES")
	if wantText == "" {
		t.Skip("set DFO_WARDROBE_EXPECTED_PIECES and DFO_PVF_CORE_TEST_ARCHIVE for the deployed wardrobe")
	}
	wantPieces, err := strconv.Atoi(wantText)
	if err != nil || wantPieces <= 0 {
		t.Fatal("invalid independently audited avatar count", wantText)
	}
	started := time.Now()
	a := catalog.OpenNativeArchive(t)
	opened := time.Now()
	c, err := ImportPilot(a)
	if err != nil {
		t.Fatal(err)
	}
	imported := time.Now()
	p, err := NewPilot(c, c.Source.Checksum, true)
	if err != nil {
		t.Fatal(err)
	}
	// The live server supplements the delivery catalog with the item index so a
	// package that auto-opens into avatars routes them to the wardrobe
	// (Special[1]) instead of the "[etc]" consumable fallback
	// (bootstrap: shopPilot.SupplementItemKinds from the booster/item index).
	kinds := make(map[uint32]ItemInfo)
	for _, v := range c.Entries {
		if v.Section != "[package]" {
			continue
		}
		items, ok := PackageItems(v.Item)
		if !ok {
			continue
		}
		for _, item := range items {
			kinds[item.Template] = ItemInfo{ID: item.Template, Kind: "avatar"}
		}
	}
	p.SupplementItemKinds(kinds)
	ready := time.Now()
	products, err := p.ProductSnapshot()
	if err != nil || len(products) != len(c.Entries) {
		t.Fatal("a source product was not enabled", err, len(products), len(c.Entries))
	}
	direct := make(map[uint32]OrdinaryProduct, wantPieces)
	// Templates delivered by an outfit. The single-piece section keeps only the
	// pieces no outfit delivers, so the two sets must not overlap.
	packaged := make(map[uint32]bool)
	var pieceSKUs, packageSKUs []uint32
	for _, v := range c.Entries {
		if v.ImportError != "" {
			t.Fatal("source item failed to resolve", v.Row[0].Value, v.ImportError)
		}
		product := products[uint32(v.Row[0].Value)]
		if product.Units != 1 || product.Gold != 0 || HasExpiration(v.Item) {
			t.Fatal("non-permanent or alternative-currency wardrobe offer", product)
		}
		switch v.Section {
		case "[dont trade avatar]":
			if product.Cera != 500 {
				t.Fatal("avatar price", product)
			}
			if _, duplicate := direct[product.Template]; duplicate {
				t.Fatal("duplicate single-piece template", product.Template)
			}
			direct[product.Template] = v
			pieceSKUs = append(pieceSKUs, product.ID)
		case "[package]":
			if product.Cera != 3000 {
				t.Fatal("outfit price", product)
			}
			packageSKUs = append(packageSKUs, product.ID)
		default:
			t.Fatal("non-avatar merchandise remains on sale", v.Section, product)
		}
	}
	if len(direct) != wantPieces || len(packageSKUs) == 0 {
		t.Fatal("wardrobe coverage", len(direct), wantPieces, "outfits", len(packageSKUs))
	}
	for _, v := range c.Entries {
		if v.Section != "[package]" {
			continue
		}
		actual, ok := PackageItems(v.Item)
		preview := wardrobeDisplayItems(v.Item.Cells)
		if !ok || len(actual) < 8 || len(actual) != len(preview) {
			t.Fatal("incomplete outfit or preview", v.Row[0].Value, actual, preview)
		}
		seen := map[uint32]bool{}
		for n, item := range actual {
			if item != preview[n] || item.Count != 1 || seen[item.Template] {
				t.Fatal("preview differs from the single delivered outfit", v.Row[0].Value, actual, preview)
			}
			// Package contents must not also be on sale as single pieces: the
			// single-piece section now keeps only the pieces no package delivers,
			// so overlap would sell the same appearance twice.
			if _, onSale := direct[item.Template]; onSale {
				t.Fatal("outfit item is also sold as a single piece", v.Row[0].Value, item.Template)
			}
			packaged[item.Template] = true
			seen[item.Template] = true
		}
	}
	// The permanent wardrobe now sells an outfit only through its package, so no
	// delivered template may also appear as a single piece.
	for template := range packaged {
		if _, onSale := direct[template]; onSale {
			t.Fatal("a packaged avatar stays on sale as a single piece", template)
		}
	}
	sort.Slice(pieceSKUs, func(i, j int) bool { return pieceSKUs[i] < pieceSKUs[j] })
	sort.Slice(packageSKUs, func(i, j int) bool { return packageSKUs[i] < packageSKUs[j] })
	// Exercise source-to-delivery at the last single-piece SKU, beyond 65535
	// products, and one whole outfit. Neither operation touches a real save.
	for _, sku := range []uint32{pieceSKUs[len(pieceSKUs)-1], packageSKUs[len(packageSKUs)/2]} {
		product := products[sku]
		ledger := &packLedger{state: json.RawMessage(`{}`)}
		purchaseStarted := time.Now()
		_, applied, err := p.Purchase(context.Background(), ledger, 1, 1, "wardrobe-current-"+strconv.FormatUint(uint64(sku), 10), []protocol.CeraCartItem{{Kind: product.Kind, Product: sku, Quantity: 1}})
		if err != nil || !applied {
			t.Fatal("wardrobe purchase", sku, err, applied)
		}
		if len(ledger.order.Lines) != 1 || ledger.order.Lines[0].Product != sku || ledger.order.Lines[0].UnitPrice != product.Cera || ledger.order.Lines[0].Quantity != 1 || ledger.order.Lines[0].GoldUnitPrice != 0 {
			t.Fatal("wardrobe charged order", sku, ledger.order)
		}
		want := map[uint32]bool{product.Template: true}
		if product.Cera == 3000 {
			for _, entry := range c.Entries {
				if uint32(entry.Row[0].Value) == sku {
					items, ok := PackageItems(entry.Item)
					if !ok {
						t.Fatal("selected outfit contents", sku)
					}
					want = map[uint32]bool{}
					for _, item := range items {
						want[item.Template] = true
					}
					break
				}
			}
		}
		// This shared in-memory ledger stores the committed bag in state; its
		// intentionally empty CashReceipt is not a persisted character readback.
		bag, err := inventory.ReadBag(ledger.state)
		if err != nil || len(bag.Items) != 0 || len(bag.Special[1]) != len(want) {
			t.Fatal("wardrobe delivery space", sku, err, bag)
		}
		for _, item := range bag.Special[1] {
			if !want[item.Template] {
				t.Fatal("unexpected or duplicated wardrobe delivery", sku, item.Template)
			}
			delete(want, item.Template)
			if item.Period != 0 {
				t.Fatal("a purchased avatar is timed", sku, item)
			}
		}
		t.Logf("purchase sku=%d price=%d wardrobe_items=%d elapsed=%s", sku, product.Cera, len(bag.Special[1]), time.Since(purchaseStarted))
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	t.Logf("pieces=%d outfits=%d enabled=%d archive_open=%s import=%s pilot=%s total=%s heap_live_mib=%.1f go_sys_mib=%.1f allocated_mib=%.1f", len(pieceSKUs), len(packageSKUs), len(products), opened.Sub(started), imported.Sub(opened), ready.Sub(imported), time.Since(started), float64(mem.Alloc)/(1<<20), float64(mem.Sys)/(1<<20), float64(mem.TotalAlloc)/(1<<20))
}

func wardrobeDisplayItems(cells []pvf.Token) []PackageItem {
	for n, c := range cells {
		if c.Type != 3 || c.Text != "[cs display only]" {
			continue
		}
		var out []PackageItem
		for at := n + 1; at+1 < len(cells) && cells[at].Type != 3; at += 2 {
			if cells[at].Type != 0 || cells[at+1].Type != 0 {
				return nil
			}
			out = append(out, PackageItem{Template: uint32(cells[at].Value), Count: uint32(cells[at+1].Value)})
		}
		return out
	}
	return nil
}
