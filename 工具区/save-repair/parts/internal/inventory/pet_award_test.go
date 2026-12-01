package inventory

import (
	"bytes"

	"dfolan/internal/game/protocol"
	"encoding/binary"
	"encoding/json"
	"reflect"

	"testing"
)

func TestSweepPetCreatureRewardsPreservesInstances(t *testing.T) {
	a := petRewardAwarder(t)
	row := protocol.OrdinaryItem(10, 65081, 1000007)
	binary.LittleEndian.PutUint32(row[24:28], 1000007)
	row[40] = 91
	pet := BagEquipment{Slot: 10, Template: 65081, Record: row[:], Period: 4321, CreatureNickname: "保留昵称",
		ExtraFields: map[string]json.RawMessage{"private_pet_field": json.RawMessage(`{"value":7}`)}}
	bag := Bag{Version: "ordinary-bag-v1", Gold: 1234,
		Equipment:         []BagEquipment{{Slot: 9, Template: 65080}, pet, {Slot: 11, Template: 20002}},
		Special:           map[byte][]BagEquipment{7: {{Slot: 0, Template: 63000}, {Slot: PetGearFirst, Template: 99}}},
		MonsterCompanions: map[uint32]MonsterCompanionProgress{1000007: {Experience: 4567}}}
	fixed, moved, err := SweepPetCreatures(bag, a.Equipment)
	if err != nil || !moved || len(fixed.Equipment) != 1 || len(fixed.Special[7]) != 4 {
		t.Fatalf("relocation: %+v, %v, %v", fixed, moved, err)
	}
	want := pet
	want.Slot = 2
	if !reflect.DeepEqual(fixed.Special[7][3], want) || fixed.Gold != bag.Gold || !reflect.DeepEqual(fixed.MonsterCompanions, bag.MonsterCompanions) {
		t.Fatal("relocation changed pet identity, private fields, progress or gold")
	}
	if len(bag.Equipment) != 3 || len(bag.Special[7]) != 2 || !bytes.Equal(bag.Equipment[1].Record, row[:]) {
		t.Fatal("relocation mutated the input bag")
	}
	raw, err := SaveBag(json.RawMessage(`{"unrelated":{"keep":true}}`), fixed)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := ReadBag(raw)
	if err != nil || !reflect.DeepEqual(restored.Special[7][3], want) || restored.MonsterCompanions[1000007].Experience != 4567 || !bytes.Contains(raw, []byte(`"unrelated"`)) {
		t.Fatalf("saved relocation lost state: %s, %v", raw, err)
	}
	again, moved, err := SweepPetCreatures(restored, a.Equipment)
	if err != nil || moved || !reflect.DeepEqual(again, restored) {
		t.Fatalf("repeated relocation was not idempotent: %v, %v", moved, err)
	}
}

func TestPetRewardFullContainerPreservesOriginal(t *testing.T) {
	a := petRewardAwarder(t)
	bag := Bag{Version: "ordinary-bag-v1", Equipment: []BagEquipment{{Slot: 9, Template: 65080}, {Slot: 10, Template: 65080}},
		Special: map[byte][]BagEquipment{7: {}}}
	for slot := PetCreatureFirst; slot < PetCreatureLast; slot++ {
		bag.Special[7] = append(bag.Special[7], BagEquipment{Slot: slot, Template: 63000})
	}
	fixed, moved, err := SweepPetCreatures(bag, a.Equipment)
	if err == nil || moved || !reflect.DeepEqual(fixed, bag) || len(bag.Special[7]) != 139 {
		t.Fatal("partial relocation changed the original full bag")
	}
	raw, err := SaveBag(json.RawMessage(`{}`), bag)
	if err != nil {
		t.Fatal(err)
	}
	if state, _, err := a.Grant(raw, 65080, 2); err == nil || state != nil {
		t.Fatal("partial reward must not commit")
	}
	bag.Special[7] = bag.Special[7][1:]
	fixed, moved, err = SweepPetCreatures(bag, a.Equipment)
	if err != nil || !moved || len(fixed.Equipment) != 0 || len(fixed.Special[7]) != 140 {
		t.Fatalf("relocation did not retry after freeing space: %v, %v", moved, err)
	}
}
