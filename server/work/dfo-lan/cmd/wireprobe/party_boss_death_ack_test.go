package main

import (
	"testing"

	"dfolan/internal/dungeon"
)

// A peer that only got the boss check (CMD117) must still receive a native N38
// so its client clears the remaining boss-room monsters. Single-player is not
// affected because the killer's own N38 is emitted directly.
func TestPrependPartyBossDeathAckEmitsAndIsIdempotent(t *testing.T) {
	const boss uint16 = 4096
	base := []outboundPacket{{"boss_check_confirmed", 0, 115, []byte{1}}}
	w := &worldSession{
		activeDungeon: &dungeon.Session{Dead: map[uint16]bool{}, Unowned: map[uint16]bool{}},
	}

	// First call: boss not yet dead, no N38 sent on this connection -> prepend one.
	got := w.prependPartyBossDeathAck(boss, base)
	if len(got) != len(base)+1 {
		t.Fatalf("expected an extra N38, got %d packets", len(got))
	}
	if got[0].Kind != 0 || got[0].ID != 38 || got[0].Name != "monster_death_confirmed" {
		t.Fatalf("first packet is not N38 death confirm: %+v", got[0])
	}
	if len(got[0].Payload) < 2 || uint16(got[0].Payload[0])|uint16(got[0].Payload[1])<<8 != boss {
		t.Fatalf("N38 does not carry boss entity %d: % x", boss, got[0].Payload)
	}
	if !w.activeDungeon.Dead[boss] {
		t.Fatal("boss was not confirmed dead on this connection")
	}
	if !w.deathSent[boss] {
		t.Fatal("deathSent was not marked for the boss")
	}

	// Second call: deathSent now set -> no duplicate N38.
	got2 := w.prependPartyBossDeathAck(boss, base)
	if len(got2) != len(base) {
		t.Fatalf("duplicate N38 emitted on repeated boss check: %d packets", len(got2))
	}
}

func TestPrependPartyBossDeathAckSkipsInvalidTargets(t *testing.T) {
	base := []outboundPacket{{"boss_check_confirmed", 0, 115, []byte{1}}}
	for _, target := range []uint16{0, 65535} {
		w := &worldSession{activeDungeon: &dungeon.Session{Dead: map[uint16]bool{}, Unowned: map[uint16]bool{}}}
		got := w.prependPartyBossDeathAck(target, base)
		if len(got) != len(base) {
			t.Fatalf("target %d should not get an N38, got %d packets", target, len(got))
		}
	}
	// No active dungeon: no-op.
	w := &worldSession{}
	got := w.prependPartyBossDeathAck(4096, base)
	if len(got) != len(base) {
		t.Fatalf("missing dungeon should not get an N38, got %d packets", len(got))
	}
}
