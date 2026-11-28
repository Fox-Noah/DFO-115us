package main

import (
	"bytes"
	"context"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/loot"
	"encoding/binary"
	"encoding/json"
	"testing"
)

func TestPetGearPickupUpdatesPetEquipmentContainer(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		petFlag, applied, acknowledge bool
	}{
		{"manual", true, true, true},
		{"legacy_receipt", false, false, true},
		{"automatic", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := protocol.OrdinaryItem(320, 63502, 0)
			row[88] = 0x7d
			state, err := inventory.SaveBag(json.RawMessage(`{}`), inventory.Bag{
				Version: "ordinary-bag-v1",
				Special: map[byte][]inventory.BagEquipment{7: {{Slot: 320, Template: 63502, Record: row[:]}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			role := database.Character{ID: 7, WireID: 503, State: state}
			w := &worldSession{role: role}
			receipt := loot.PickupReceipt{Object: 11, Destination: 320, PetGear: tc.petFlag,
				Award: loot.Award{Template: 63502, Amount: 1}}
			plan, err := w.finishPickup(context.Background(), role, receipt, tc.applied, tc.acknowledge)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, packet := range plan {
				if packet.Kind != 0 || packet.ID != 14 {
					continue
				}
				p := packet.Payload
				if len(p) != 3+protocol.CurrentItemRecordSize || p[0] != 7 || binary.LittleEndian.Uint16(p[1:]) != 1 ||
					binary.LittleEndian.Uint16(p[3:]) != 320 || binary.LittleEndian.Uint32(p[5:]) != 63502 || p[3+88] != 0x7d {
					t.Fatalf("pet equipment must update list7/slot320 with its instance: %x", p)
				}
				found = true
			}
			if !found {
				t.Fatal("missing live pet equipment update")
			}
			if !bytes.Equal(w.role.State, state) {
				t.Fatal("notification changed committed inventory")
			}
		})
	}
}
