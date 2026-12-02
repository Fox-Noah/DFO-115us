package main

import (
	"testing"

	"dfolan/internal/database"
)

func TestNetworkRoleRestoresAllocatedActorIDAfterReload(t *testing.T) {
	w := &worldSession{
		actorServerID: 4242,
		role:          database.Character{ID: 7, WireID: 7},
	}
	if got := w.networkRole().WireID; got != 4242 {
		t.Fatalf("network role WireID = %d, want allocated actor id 4242", got)
	}
	if w.role.WireID != 7 {
		t.Fatalf("networkRole mutated durable session role: %d", w.role.WireID)
	}
}

func TestNetworkRoleKeepsStoredIDWithoutAllocation(t *testing.T) {
	w := &worldSession{role: database.Character{ID: 7, WireID: 9}}
	if got := w.networkRole().WireID; got != 9 {
		t.Fatalf("network role WireID = %d, want stored 9", got)
	}
}

func TestNetworkRoleForUsesCommittedAppearanceAndLiveID(t *testing.T) {
	w := &worldSession{actorServerID: 4242, role: database.Character{ID: 7, WireID: 7}}
	saved := database.Character{ID: 7, WireID: 9, Name: "Updated"}
	got := w.networkRoleFor(saved)
	if got.WireID != 4242 || got.Name != "Updated" || saved.WireID != 9 {
		t.Fatalf("committed role projection: %+v", got)
	}
}
