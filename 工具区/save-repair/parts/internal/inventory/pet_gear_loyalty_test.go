package inventory

import (
	"dfolan/internal/catalog/pvf"

	"testing"
)

func TestPetGearPlacementAndOldSaveSweep(t *testing.T) {
	gear := &EquipmentCatalog{index: map[uint32]EquipmentDefinition{
		63501: {ID: 63501, Fields: map[string][]pvf.Token{"[equipment type]": {{Type: 6, Text: "[artifact red]"}}}},
	}}
	bag := Bag{Version: "ordinary-bag-v1", Equipment: []BagEquipment{{Slot: 9, Template: 63501, Durability: 4}},
		Special: map[byte][]BagEquipment{7: {{Slot: 1, Template: 63501, Durability: 5}, {Slot: 0, Template: 63009}}}}
	got, moved, err := SweepPetGear(bag, gear)
	if err != nil || !moved || len(got.Equipment) != 0 || len(got.Special[7]) != 3 {
		t.Fatalf("sweep: %+v, moved=%v, err=%v", got, moved, err)
	}
	if got.Special[7][1].Slot != 320 || got.Special[7][2].Slot != 321 || got.Special[7][1].Durability != 4 || got.Special[7][2].Durability != 5 {
		t.Fatalf("pet gear slots or instances changed: %+v", got.Special[7])
	}
	again, moved, err := SweepPetGear(got, gear)
	if err != nil || moved || len(again.Special[7]) != 3 {
		t.Fatalf("sweep is not idempotent: %+v, %v, %v", again, moved, err)
	}
	if err := WearableBy(map[string][]pvf.Token{"[usable job]": {{Type: 6, Text: "[all]"}}}, "[artifact red]", "[fighter]", 0, 1); err != nil {
		t.Fatalf("artifact without minimum level refused: %v", err)
	}
}
