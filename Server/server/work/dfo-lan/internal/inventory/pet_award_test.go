package inventory

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func petRewardAwarder(t *testing.T) *Awarder {
	t.Helper()
	source := strings.Repeat("1", 64)
	var rows []EquipmentDefinition
	for _, id := range []uint32{65080, 65081, 63006, 63000} {
		rows = append(rows, EquipmentDefinition{ID: id, Path: "equipment/creature/test.equ", SHA256: source,
			Fields: map[string][]pvf.Token{
				"[equipment type]": {{Type: 6, Text: "[creature]"}, {Type: 0}},
				"[rarity]":         {{Type: 0}},
			}})
	}
	rows = append(rows, EquipmentDefinition{ID: 20002, Path: "equipment/normal.equ", SHA256: source,
		Fields: map[string][]pvf.Token{
			"[equipment type]": {{Type: 6, Text: "[weapon]"}},
			"[rarity]":         {{Type: 0}},
			"[durability]":     {{Type: 0, Value: 50}},
		}})
	equipment, err := NewEquipmentCatalog(EquipmentCatalog{Source: pvf.ArchiveSnapshot{Checksum: source}, Rows: rows}, source)
	if err != nil {
		t.Fatal(err)
	}
	return &Awarder{Catalog: catalog.LootCatalog{Source: equipment.Source}, Rules: sortRules(), Equipment: equipment}
}

func TestCreatureRewardUsesPetContainer(t *testing.T) {
	for _, template := range []uint32{65080, 65081, 63006} {
		t.Run(strconv.FormatUint(uint64(template), 10), func(t *testing.T) {
			a := petRewardAwarder(t)
			bag := Bag{Version: "ordinary-bag-v1", Special: map[byte][]BagEquipment{7: {{Slot: 0, Template: 63000}}}}
			for slot := uint16(9); slot <= 64; slot++ {
				bag.Equipment = append(bag.Equipment, BagEquipment{Slot: slot, Template: 20002})
			}
			raw, err := SaveBag(json.RawMessage(`{"quest_marker":9150}`), bag)
			if err != nil {
				t.Fatal(err)
			}
			state, receipt, err := a.Grant(raw, template, 2)
			if err != nil {
				t.Fatal(err)
			}
			got, err := ReadBag(state)
			if err != nil || !reflect.DeepEqual(receipt.Slots, []uint16{1, 2}) || len(got.Special[7]) != 3 || !reflect.DeepEqual(got.Equipment, bag.Equipment) {
				t.Fatalf("reward placement: %+v, %v", receipt, err)
			}
			for _, item := range got.Special[7][1:] {
				if item.Template != template || item.Period != 0 {
					t.Fatalf("creature reward changed template or expiration: %+v", item)
				}
			}
			if sorted, err := SortItems(got, a.Rules, protocol.SortItemRequest{List: 0, Slots: permutation(380, [2]int{9, 10})}); err != nil || !reflect.DeepEqual(sorted.Special, got.Special) {
				t.Fatalf("ordinary sorting moved pet rewards: %v", err)
			}
			petBody, err := PetContainerBody(got, true)
			if err != nil || petBody[0] != 7 || binary.LittleEndian.Uint16(petBody[1:3]) != 3 {
				t.Fatalf("pet restore: %x, %v", petBody, err)
			}
		})
	}
}
