package main

import (
	"dfolan/internal/character"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"testing"
)

func TestCompanionEvolutionOnlyEmitsSpeciesAndGrowth(t *testing.T) {
	raw, err := inventory.SaveBag(json.RawMessage(`{}`), inventory.Bag{
		Version: "ordinary-bag-v1", Worn: []inventory.BagEquipment{
			{Slot: 3, Template: 517500000},
			{Slot: 12, Template: 101000013},
			{Slot: 26, Template: 65143},
			{Slot: 47, Template: 123000001},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	role := character.Character{WireID: 7, State: raw}
	packets, err := companionGrowthPackets(role, inventory.MonsterCompanionAward{EvolvedTo: 65143})
	if err != nil || len(packets) != 5 {
		t.Fatalf("evolution-only packets: %d %v", len(packets), err)
	}
	var species, growth bool
	for _, packet := range packets {
		if packet.ID == 106 {
			species = binary.LittleEndian.Uint16(packet.Payload) == inventory.MonsterCompanionSpecies(65143)
		}
		growth = growth || packet.ID == 102
		if packet.ID == 14 {
			p := packet.Payload
			if len(p) != 3+protocol.CurrentItemRecordSize || p[0] != 3 || binary.LittleEndian.Uint16(p[1:]) != 1 ||
				binary.LittleEndian.Uint16(p[3:]) != 26 || binary.LittleEndian.Uint32(p[5:]) != 65143 {
				t.Fatalf("evolution must update only the creature slot, without recreating Clone avatars: %x", p)
			}
		}
	}
	if !species || !growth {
		t.Fatalf("missing species or growth update: %+v", packets)
	}
}
