package inventory

import (
	"bytes"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"testing"
)

func TestReadingExistingBagDoesNotRepairStoredItems(t *testing.T) {
	raw := json.RawMessage(`{"private":{"large":9007199254740993},"inventory":{"version":"ordinary-bag-v1","gold":9,"items":[{"slot":65,"Template":10361512,"Amount":3}],"equipment":[{"slot":9,"template":63501,"durability":4}],"worn":[{"slot":26,"template":65080}],"monster_companions":{"1":{"experience":1234}}}}`)
	bag, err := ReadBag(raw)
	if err != nil {
		t.Fatal(err)
	}
	if bag.Items[0].Template != 10361512 || len(bag.Equipment) != 1 || len(bag.Special[7]) != 0 || bag.Worn[0].Template != 65080 || bag.MonsterCompanions[1].Experience != 1234 {
		t.Fatal("ordinary read performed a historical repair")
	}
	saved, err := SaveBag(raw, bag)
	if err != nil {
		t.Fatal(err)
	}
	next, err := ReadBag(saved)
	if err != nil {
		t.Fatal(err)
	}
	if next.Items[0].Template != 10361512 || len(next.Equipment) != 1 || next.Worn[0].Template != 65080 || !bytes.Contains(saved, []byte("9007199254740993")) {
		t.Fatalf("ordinary save repaired unrelated data: %s", saved)
	}
}

func TestNormalPetGearAwardUsesPetEquipmentBand(t *testing.T) {
	gear := &EquipmentCatalog{index: map[uint32]EquipmentDefinition{63501: {ID: 63501, Fields: map[string][]pvf.Token{"[equipment type]": {{Type: 6, Text: "[artifact red]"}}, "[rarity]": {{Type: 0, Value: 0}}}}}}
	awarder := Awarder{Catalog: catalog.LootCatalog{}, Rules: sortRules(), Equipment: gear}
	raw, _, err := awarder.Grant(json.RawMessage(`{"inventory":{"version":"ordinary-bag-v1","gold":77,"items":[]}}`), 63501, 1)
	if err != nil {
		t.Fatal(err)
	}
	bag, err := ReadBag(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(bag.Equipment) != 0 || len(bag.Special[7]) != 1 || bag.Special[7][0].Slot < PetGearFirst || bag.Special[7][0].Slot > PetGearLast || bag.Gold != 77 {
		t.Fatalf("pet gear awarded outside its owned container: %+v", bag)
	}
}
