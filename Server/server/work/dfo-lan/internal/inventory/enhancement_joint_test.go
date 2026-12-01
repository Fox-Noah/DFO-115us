package inventory

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"testing"
)

func TestJointEnhancementConsumerSkipsFallbackAndRejectsBrokenWeights(t *testing.T) {
	broken := []pvf.Token{{Type: 3, Text: "[amplification random value]"}, {Type: 0, Value: 5}}
	// A non-STK projection is not an enhancement source, even if a caller
	// supplies enhancement-looking cells. Exact=false alone means native (r)
	// resolution within the current archive, not an old exported projection.
	for _, item := range []catalog.ItemIndexEntry{
		{ID: 7, Kind: "equipment", Path: "equipment/ticket.equ"},
		{ID: 7, Kind: "stackable", Path: "stackable/ticket.json"},
	} {
		b := &EnhancementItemImport{c: &EnhancementCatalog{}}
		if err := b.Consume(catalog.ItemScript{Item: item, Cells: broken}); err != nil || len(b.c.Grimoires.Grimoires) != 0 {
			t.Fatal("non-STK fallback entered enhancement projection", item, err)
		}
	}
	for _, exact := range []bool{false, true} {
		b := &EnhancementItemImport{c: &EnhancementCatalog{}}
		s := catalog.ItemScript{Item: catalog.ItemIndexEntry{ID: 7, Kind: "stackable", Path: "stackable/ticket.stk"}, Exact: exact, Cells: broken}
		if err := b.Consume(s); err == nil || len(b.c.Grimoires.Grimoires) != 0 {
			t.Fatal("accepted or retained incomplete current weight pair", exact, err)
		}
		s.Cells = append(append([]pvf.Token(nil), broken...), pvf.Token{Type: 0, Value: 100})
		if err := b.Consume(s); err != nil {
			t.Fatal("legal current STK weights refused", exact, err)
		}
		rows := b.c.Grimoires.Grimoires
		if len(rows) != 1 || rows[0].Template != 7 || rows[0].Path != s.Item.Path || len(rows[0].Random) != 1 || rows[0].Random[0].Value != 5 || rows[0].Random[0].Weight != 100 {
			t.Fatal("current native weights changed", exact, rows)
		}
	}
}
