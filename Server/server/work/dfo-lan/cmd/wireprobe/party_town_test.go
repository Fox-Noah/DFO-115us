package main

import "testing"

func TestTownPartyTargetScope(t *testing.T) {
	h := newLanHub()
	self := &lanPeer{actorID: 101, channel: 1, town: 10, area: 20, placed: true, info: []byte{1}}
	target := &lanPeer{actorID: 102, channel: 2, town: 10, area: 20, placed: true, info: []byte{2}}
	h.add(self)
	h.add(target)
	if got := h.partyPeer(self, target.actorID, true); got != nil {
		t.Fatal("target from another channel was visible")
	}

	h.publish(target, 1, 10, 20, 0, 0, [3]byte{}, true)
	if got := h.partyPeer(self, target.actorID, true); got != nil {
		t.Fatal("target in a private scene was visible")
	}

	h.publish(target, 1, 10, 20, 0, 0, [3]byte{}, false)
	if got := h.partyPeer(self, target.actorID, true); got != target {
		t.Fatal("target in the same public area was not found")
	}
}
