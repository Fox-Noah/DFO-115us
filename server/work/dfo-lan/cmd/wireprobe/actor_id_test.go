package main

import (
	"testing"

	"dfolan/internal/party"
)

func TestConcurrentLANConnectionsReceiveDistinctPartyActorIDs(t *testing.T) {
	var ids actorIDAllocator
	first, err := ids.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	second, err := ids.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("concurrent actor IDs collided: %d", first)
	}

	hub := party.NewHub()
	context := [2]byte{0, 0}
	if _, err := hub.Bind(context, first, 2, "host"); err != nil {
		t.Fatalf("bind host: %v", err)
	}
	if _, err := hub.Bind(context, second, 3, "guest"); err != nil {
		t.Fatalf("bind guest: %v", err)
	}
}

func TestActorIDAllocatorReusesReleasedID(t *testing.T) {
	var ids actorIDAllocator
	id, err := ids.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	ids.Release(id)

	reused, err := ids.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if reused != id {
		t.Fatalf("reused actor ID = %d, want %d", reused, id)
	}
}
