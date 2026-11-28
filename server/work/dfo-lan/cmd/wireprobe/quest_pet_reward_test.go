package main

import (
	"bytes"
	"context"

	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"

	"testing"
)

func TestLegacyPetEggHatchRebasesExistingRecord(t *testing.T) {
	row := protocol.OrdinaryItem(0, 63006, 17)
	row[40] = 61
	raw, err := inventory.SaveBag(json.RawMessage(`{}`), inventory.Bag{Version: "ordinary-bag-v1",
		Special: map[byte][]inventory.BagEquipment{7: {{Slot: 0, Template: 63006, Record: row[:]}}}})
	if err != nil {
		t.Fatal(err)
	}
	w := &worldSession{role: database.Character{ID: 1, AccountID: 1, ConfigVersion: "test", State: raw}}
	store := &mockHatchStore{state: raw}
	if _, err = w.hatchCreature(context.Background(), store, 102, []byte{7, 0, 0}, []byte{1, 102, 7, 0, 0}); err != nil {
		t.Fatal(err)
	}
	got, err := inventory.ReadBag(w.role.State)
	if err != nil || got.Special[7][0].Template != 63000 || got.Special[7][0].Record[40] != 61 || binary.LittleEndian.Uint32(got.Special[7][0].Record[6:10]) != 17 {
		t.Fatalf("hatch did not preserve/rebase the existing record: %+v, %v", got, err)
	}
	want := row
	binary.LittleEndian.PutUint32(want[2:6], 63000)
	if !bytes.Equal(got.Special[7][0].Record, want[:]) {
		t.Fatal("hatch changed instance bytes outside the template field")
	}
}
