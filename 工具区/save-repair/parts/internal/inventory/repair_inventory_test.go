package inventory

import (
	"bytes"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"reflect"
	"testing"
)

func TestOfflinePetGearPlacementPreservesAndRetries(t *testing.T) {
	gear := &EquipmentCatalog{index: map[uint32]EquipmentDefinition{63501: {ID: 63501, Fields: map[string][]pvf.Token{"[equipment type]": {{Type: 6, Text: "[artifact red]"}}}}}}
	wear := &WearService{Catalog: gear, BagRules: sortRules()}
	items := &ItemService{Catalog: catalog.LootCatalog{Items: map[uint32]catalog.LootItem{}}, Equipment: gear, BagRules: sortRules()}
	raw := json.RawMessage(`{"private":{"large":9007199254740993},"inventory":{"version":"ordinary-bag-v1","gold":88,"items":[{"slot":65,"Template":123,"Amount":4,"private_stack":{"integer":9007199254740993}}],"equipment":[{"slot":9,"template":63501,"durability":4,"private_pet":{"integer":9007199254740993}}],"monster_companions":{"42":{"experience":98765}},"private_bag":17}}`)
	fixed, changed, err := PrepareOfflineInventory(raw, wear, items)
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	bag, err := ReadBag(fixed)
	if err != nil {
		t.Fatal(err)
	}
	if len(bag.Equipment) != 0 || len(bag.Special[7]) != 1 || bag.Special[7][0].Slot != PetGearFirst || bag.Gold != 88 || bag.MonsterCompanions[42].Experience != 98765 {
		t.Fatalf("bad relocation: %+v", bag)
	}
	for _, private := range [][]byte{[]byte(`"private_pet"`), []byte(`"private_stack"`), []byte(`"private_bag"`), []byte("9007199254740993")} {
		if !bytes.Contains(fixed, private) {
			t.Fatalf("lost %s", private)
		}
	}
	repeated, changed, err := PrepareOfflineInventory(fixed, wear, items)
	if err != nil || changed || !bytes.Equal(fixed, repeated) {
		t.Fatal("repeated repair changed the save", changed, err)
	}
	full, err := ReadBag(raw)
	if err != nil {
		t.Fatal(err)
	}
	full.Special = map[byte][]BagEquipment{7: {}}
	for slot := PetGearFirst; slot <= PetGearLast; slot++ {
		full.Special[7] = append(full.Special[7], BagEquipment{Slot: slot, Template: 63501})
	}
	blocked, err := SaveBag(raw, full)
	if err != nil {
		t.Fatal(err)
	}
	result, moved, err := PrepareOfflineInventory(blocked, wear, items)
	if err == nil || moved || result != nil {
		t.Fatal("full pet gear container did not abort", moved, err)
	}
	unchanged, err := ReadBag(blocked)
	if err != nil || !reflect.DeepEqual(unchanged.Equipment, full.Equipment) {
		t.Fatal("failed repair changed original ownership")
	}
	full.Special[7] = full.Special[7][1:]
	retry, err := SaveBag(raw, full)
	if err != nil {
		t.Fatal(err)
	}
	if _, changed, err := PrepareOfflineInventory(retry, wear, items); err != nil || !changed {
		t.Fatal("repair did not retry after freeing space", changed, err)
	}
}
