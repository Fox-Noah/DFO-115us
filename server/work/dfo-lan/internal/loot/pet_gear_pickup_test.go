package loot

import (
	"bytes"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestPetGearPickupUsesReservedEquipmentRange(t *testing.T) {
	for n, kind := range []string{"[artifact red]", "[artifact blue]", "[artifact green]"} {
		t.Run(kind, func(t *testing.T) {
			id := uint32(63500 + n)
			version := strings.Repeat("a", 64)
			equipment, err := inventory.NewEquipmentCatalog(inventory.EquipmentCatalog{Source: pvf.ArchiveSnapshot{Checksum: version},
				Rows: []inventory.EquipmentDefinition{{ID: id, Path: "fixture.equ", SHA256: version,
					Fields: map[string][]pvf.Token{"[rarity]": {{Type: 0, Value: 2}}, "[equipment type]": {{Type: 6, Text: kind}}}}}}, version)
			if err != nil {
				t.Fatal(err)
			}
			bag := inventory.Bag{Version: "ordinary-bag-v1", Equipment: []inventory.BagEquipment{{Slot: 10, Template: 200}},
				Special: map[byte][]inventory.BagEquipment{7: {{Slot: 0, Template: 65080}, {Slot: 320, Template: 63503}}}}
			raw, err := inventory.SaveBag(json.RawMessage(`{"future":{"keep":17}}`), bag)
			if err != nil {
				t.Fatal(err)
			}
			original := bytes.Clone(raw)
			record := protocol.OrdinaryItem(7, id, 0)
			record[88] = 0x6d
			item := inventory.BagEquipment{Slot: 7, Template: id, Record: record[:]}
			s := &Service{Equipment: equipment, BagRules: inventory.BagRules{EquipmentSlots: [2]uint16{10, 10}}}
			plan := PickupPlan{Drop: Drop{Run: "run", Map: 10, Object: 11, Award: Award{Template: id, Amount: 1}, Equipment: &item}}
			next, receipt, err := s.PreparePickup(Role{State: raw}, plan)
			if err != nil {
				t.Fatal(err)
			}
			var r PickupReceipt
			if err = json.Unmarshal(receipt, &r); err != nil {
				t.Fatal(err)
			}
			got, err := inventory.ReadBag(next)
			if err != nil {
				t.Fatal(err)
			}
			if !r.PetGear || r.Destination != 321 || len(got.Equipment) != 1 || len(got.Special[7]) != 3 {
				t.Fatalf("pet gear routing: receipt=%+v bag=%+v", r, got)
			}
			placed := got.Special[7][2]
			if placed.Slot != 321 || placed.Template != id || placed.Record[88] != 0x6d ||
				binary.LittleEndian.Uint32(placed.Record[2:]) != id || !bytes.Equal(raw, original) || item.Slot != 7 {
				t.Fatal("pet gear instance or caller state changed")
			}
			bag.Special[7] = nil
			for slot := inventory.PetGearFirst; slot <= inventory.PetGearLast; slot++ {
				bag.Special[7] = append(bag.Special[7], inventory.BagEquipment{Slot: slot, Template: 63503})
			}
			full, err := inventory.SaveBag(json.RawMessage(`{}`), bag)
			if err != nil {
				t.Fatal(err)
			}
			state, outcome, err := s.PreparePickup(Role{State: full}, plan)
			if !errors.Is(err, inventory.ErrPetContainerFull) || state != nil || outcome != nil {
				t.Fatalf("full pet equipment range must refuse without ordinary-bag fallback: %v", err)
			}
		})
	}
}
