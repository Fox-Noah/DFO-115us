package main

import (
	"bytes"
	"dfolan/internal/catalog"
	"dfolan/internal/dungeon"
	"dfolan/internal/loot"
	"encoding/binary"
	"testing"
)

// CMD43 refusal must carry the item template so the client can match the
// ground item and clear entity+0x2e79. Carrying the scene object instead
// leaves the reward stuck on the ground after the "bag full" prompt.
func TestPickupRefusalResolvesOwnedDropTemplate(t *testing.T) {
	const (
		object   uint32 = 4096
		template uint32 = 700
		runID           = "pickup-refusal-run"
	)
	run := &dungeon.Session{RunID: runID, Loaded: true, Room: catalog.DungeonRoom{Map: 1}}
	drops := loot.NewSession(catalog.LootCatalog{}, loot.Tables{}, loot.Rules{}, nil, runID, 1, 2, 3)
	drops.Objects[object] = loot.Drop{
		Run: runID, Map: 1, Owner: 3, Object: object,
		Award: loot.Award{Template: template, Amount: 1},
	}
	w := &worldSession{
		account:        1,
		activeDungeon: run,
		drops:        drops,
	}
	w.role.ID = 2
	w.role.WireID = 3

	request := make([]byte, 24)
	binary.LittleEndian.PutUint32(request, object)
	body, err := w.pickupRefusal(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(body) != 7 || !bytes.Equal(body[:3], []byte{0, 4, 0}) || binary.LittleEndian.Uint32(body[3:]) != template {
		t.Fatal("refusal must carry the authoritative drop template", body)
	}

	unknown := append([]byte(nil), request...)
	binary.LittleEndian.PutUint32(unknown, object+1)
	body, err = w.pickupRefusal(unknown)
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(body[3:]) != 0 {
		t.Fatal("unverified object must not leak a template index", body)
	}
}
