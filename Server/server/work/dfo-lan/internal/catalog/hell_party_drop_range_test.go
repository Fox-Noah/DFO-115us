package catalog

import (
	"strings"
	"testing"

	"dfolan/internal/catalog/pvf"
)

func currentHellDropRangeFixture(rows int) ScriptRecord {
	n := func(v int32) pvf.Token { return pvf.Token{Type: 0, Value: v} }
	h := func(v string) pvf.Token { return pvf.Token{Type: 3, Text: v} }
	s := ScriptRecord{Path: "etc/itemdropinfo_monster_hell.etc", SHA256: strings.Repeat("a", 64)}
	s.Cells = []pvf.Token{h("[drop prob count]"), n(int32(rows)), h("[dungeon difficulty drop prob]")}
	for i := 0; i < rows; i++ {
		s.Cells = append(s.Cells, n(int32(i*10+1)), n(int32(i*10+10)), n(1000), n(875), n(1000), n(1400), n(1000))
	}
	s.Cells = append(s.Cells, h("[basis of rarity dicision]"), n(2))
	for i := 0; i < 2; i++ {
		s.Cells = append(s.Cells, n(0), n(1000000), n(1000000), n(1000000), n(1000000), n(1000001), n(1000001), n(1000002), n(1000003))
	}
	return s
}

func TestHellDropRangesFollowCurrentDeclarations(t *testing.T) {
	s := currentHellDropRangeFixture(201)
	table, err := ParseHellPartyDropTable(s)
	if err != nil || len(table.Probability) != 201 || table.Probability[200][1] != 2010 {
		t.Fatalf("legal current row count/level declaration rejected: %+v %v", table, err)
	}
	for _, edit := range []func(*ScriptRecord){
		func(s *ScriptRecord) { s.Cells[1].Value-- },
		func(s *ScriptRecord) { s.Cells[3].Value = 0 },
		func(s *ScriptRecord) { s.Cells[4].Value = 0 },
		func(s *ScriptRecord) { s.Cells[10].Value = 10 },
		func(s *ScriptRecord) { s.Cells[5].Value = -1 },
	} {
		bad := currentHellDropRangeFixture(201)
		edit(&bad)
		if _, err := ParseHellPartyDropTable(bad); err == nil {
			t.Fatal("malformed count/range/probability accepted")
		}
	}
}
