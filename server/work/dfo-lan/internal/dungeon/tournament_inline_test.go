package dungeon

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"testing"
)

func TestTournamentAcceptsInlineOpponentNames(t *testing.T) {
	tag := func(s string) pvf.Token { return pvf.Token{Type: 3, Text: s} }
	number := func(v int32) pvf.Token { return pvf.Token{Type: 0, Value: v} }
	for _, name := range []pvf.Token{{Type: 6, Text: "对手"}, {Type: 8, Reference: "<7::opponent>"}} {
		d := catalog.DungeonDefinition{ID: 100, BasisLevel: 15, Script: catalog.ScriptRecord{Cells: []pvf.Token{tag("[limit party count]"), number(1)}}}
		cells := []pvf.Token{tag("[tournament start area]"), number(1), number(0), number(0), number(0), number(1), number(1), number(0), number(0), tag("[tournament enemies]"), number(1), {Type: 6, Text: "[monster]"}}
		for i := int32(1); i <= 15; i++ {
			cells = append(cells, number(1000+i), number(i), name)
		}
		run, monsters, err := newTournamentRun(d, catalog.ScriptRecord{Cells: cells}, 0)
		if err != nil || run == nil || len(monsters) != 4 {
			t.Fatalf("name kind %d: run=%v actors=%d err=%v", name.Type, run, len(monsters), err)
		}
	}
}
