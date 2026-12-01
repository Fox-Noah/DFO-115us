package inventory

import (
	"testing"

	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
)

func TestEquipmentDefinitionLinearFieldsIsolated(t *testing.T) {
	d := equipmentDefinitionFromScript(10, catalog.ScriptRecord{Cells: []pvf.Token{
		{Type: 3, Text: "[grade]"}, {Type: 0, Value: 100},
		{Type: 3, Text: "[minimum level]"}, {Type: 0, Value: 1},
		{Type: 3, Text: "[level linear ability]"}, {Type: 0, Value: 1}, {Type: 0, Value: 100},
		{Type: 3, Text: "[grade]"}, {Type: 0, Value: 1}, {Type: 0, Value: 100},
		{Type: 3, Text: "[minimum level]"}, {Type: 0, Value: 2}, {Type: 0, Value: 100},
		{Type: 3, Text: "[/level linear ability]"},
		{Type: 3, Text: "[durability]"}, {Type: 0, Value: 60},
	}})
	for key, want := range map[string]int32{"[grade]": 100, "[minimum level]": 1, "[durability]": 60} {
		if cells := d.Fields[key]; len(cells) != 1 || cells[0].Value != want {
			t.Fatalf("linear fields contaminated root %s: %+v", key, cells)
		}
	}
	if cells := d.fameFields["[grade]"]; len(cells) != 1 || cells[0].Value != 100 {
		t.Fatalf("native layered fame projection lost: %+v", cells)
	}
	if d.linearGrade == nil {
		t.Fatal("current native linear interval lost")
	}
	if grade, ok := d.linearGrade.AtLevel(15); !ok || grade != 15 {
		t.Fatal(grade, ok)
	}
	if _, ok := d.linearGrade.AtLevel(115); ok {
		t.Fatal("linear interval silently extended")
	}
}
