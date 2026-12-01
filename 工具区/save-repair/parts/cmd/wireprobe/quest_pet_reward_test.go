package main

import (
	"context"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestQuestPetEggRewardSortAndHatch(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(strconv.FormatBool(legacy), func(t *testing.T) {
			source := strings.Repeat("1", 64)
			equipment, err := inventory.NewEquipmentCatalog(inventory.EquipmentCatalog{Source: pvf.ArchiveSnapshot{Checksum: source},
				Rows: []inventory.EquipmentDefinition{{ID: 65080, Path: "equipment/creature/local_monster_companions/65080.equ", SHA256: source,
					Fields: map[string][]pvf.Token{"[equipment type]": {{Type: 6, Text: "[creature]"}}, "[rarity]": {{Type: 0}}}}}}, source)
			if err != nil {
				t.Fatal(err)
			}
			bag := inventory.Bag{Version: "ordinary-bag-v1", Gold: 123,
				Special: map[byte][]inventory.BagEquipment{7: {{Slot: 0, Template: 63000}}}}
			if legacy {
				row := protocol.OrdinaryItem(9, 65080, 0)
				row[40] = 77
				bag.Equipment = []inventory.BagEquipment{{Slot: 9, Template: 65080, Record: row[:]}}
				bag, _, err = inventory.SweepPetCreatures(bag, equipment)
				if err != nil {
					t.Fatal(err)
				}
			}
			raw, err := inventory.SaveBag(json.RawMessage(`{"quest_marker":9150}`), bag)
			if err != nil {
				t.Fatal(err)
			}
			if !legacy {
				award := inventory.Awarder{Equipment: equipment}
				raw, _, err = award.Grant(raw, 65080, 1)
				if err != nil {
					t.Fatal(err)
				}
			}
			bag, err = inventory.ReadBag(raw)
			if err != nil {
				t.Fatal(err)
			}
			perm := make([]uint16, 432)
			for i := range perm {
				perm[i] = uint16(i)
			}
			perm[1], perm[5] = 5, 1
			bag, err = inventory.SortItems(bag, inventory.BagRules{}, protocol.SortItemRequest{List: 7, Slots: perm})
			if err != nil {
				t.Fatal(err)
			}
			raw, err = inventory.SaveBag(raw, bag)
			if err != nil {
				t.Fatal(err)
			}
			w := &worldSession{role: database.Character{ID: 1, AccountID: 1, ConfigVersion: source, State: raw}}
			store := &mockHatchStore{state: raw}
			packets, err := w.hatchCreature(context.Background(), store, 102, []byte{7, 5, 0}, []byte{1, 102, 7, 5, 0})
			if err != nil {
				t.Fatal(err)
			}
			got, err := inventory.ReadBag(w.role.State)
			if err != nil || len(got.Equipment) != 0 || len(got.Special[7]) != 2 || got.Gold != 123 || got.Special[7][0].Template != 63000 {
				t.Fatalf("hatch changed unrelated assets: %+v, %v", got, err)
			}
			pet := got.Special[7][1]
			key := binary.LittleEndian.Uint32(pet.Record[6:10])
			if pet.Slot != 5 || pet.Template != 65081 || key < 1000000 || len(got.MonsterCompanions) != 1 {
				t.Fatalf("wrong hatch or growth instance: %+v", pet)
			}
			if legacy && pet.Record[40] != 77 {
				t.Fatal("legacy instance bytes lost on hatch")
			}
			if len(packets) != 3 || packets[1].ID != 14 || packets[1].Payload[0] != 7 || packets[2].ID != 105 {
				t.Fatalf("hatch did not refresh the pet container and creature list: %+v", packets)
			}
		})
	}
}
