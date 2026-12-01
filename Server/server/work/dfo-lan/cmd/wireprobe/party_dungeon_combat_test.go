package main

import (
	"sync"
	"testing"
)

func TestPartyDungeonDeathDeduplicatesConcurrentReports(t *testing.T) {
	var combat partyDungeonCombat
	var reports sync.WaitGroup
	first := partyDungeonDeath{mapID: 10, entity: 4096}
	for range 8 {
		reports.Go(func() { combat.appendDeath(first, 0) })
	}
	reports.Wait()
	second := partyDungeonDeath{mapID: 10, entity: 4097, unowned: true}
	if !combat.appendDeath(second, 0) {
		t.Fatal("new death rejected")
	}
	for i, want := range []partyDungeonDeath{first, second} {
		if got, ok := combat.eventAt(i); !ok || got.death != want {
			t.Fatalf("death at %d = %v, %v, want %v", i, got, ok, want)
		}
	}
	if _, ok := combat.eventAt(2); ok {
		t.Fatal("duplicate death was queued")
	}
}

func TestPartyDungeonRejectsDeathsFromPreviousRoomRevision(t *testing.T) {
	combat := partyDungeonCombat{roomRevision: 2}
	event := partyDungeonDeath{mapID: 10, entity: 4096}
	if combat.appendDeath(event, 1) {
		t.Fatal("accepted a delayed death after moving back to the same map")
	}
	if !combat.appendDeath(event, 2) {
		t.Fatal("rejected the current room's death")
	}
}

func TestPartyDungeonAllowsSameEntityAfterReturningToRoom(t *testing.T) {
	var combat partyDungeonCombat
	death := partyDungeonDeath{mapID: 10, entity: 4096}
	if !combat.appendDeath(death, 0) {
		t.Fatal("first room death rejected")
	}
	combat.roomRevision = 2
	if !combat.appendDeath(death, 2) {
		t.Fatal("same room/entity death after a new room visit was rejected")
	}
}
