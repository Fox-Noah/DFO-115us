package party

import (
	"testing"
	"time"
)

func requireNetworkMembership(t *testing.T, h *Hub, l Lease, wantID uint16) uint64 {
	t.Helper()
	id, generation := h.NetworkMembership(l)
	if id != wantID || (generation == 0) != (wantID == 0) {
		t.Fatalf("membership = (%d, %d), want party %d with matching token validity", id, generation, wantID)
	}
	return generation
}

func joinNetworkMember(t *testing.T, h *Hub, leader, member Lease) *Party {
	t.Helper()
	now := time.Unix(100, 0)
	invite, err := h.Invite(leader, member, now)
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.Respond(member, invite, true, now)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNetworkMembershipSameLeaseSamePartyRejoin(t *testing.T) {
	for _, kick := range []bool{false, true} {
		name := "leave"
		if kick {
			name = "kick"
		}
		t.Run(name, func(t *testing.T) {
			h := NewHub()
			a := bindTest(t, h, 501, 1)
			b := bindTest(t, h, 502, 1)
			requireNetworkMembership(t, h, b, 0)
			p := joinNetworkMember(t, h, a, b)
			leaderToken := requireNetworkMembership(t, h, a, p.ID)
			old := requireNetworkMembership(t, h, b, p.ID)
			if old <= leaderToken {
				t.Fatal("assignments did not receive unique increasing tokens")
			}
			if kick {
				if _, err := h.Kick(a, b.Actor); err != nil {
					t.Fatal(err)
				}
			} else if _, _, err := h.Leave(b); err != nil {
				t.Fatal(err)
			}
			requireNetworkMembership(t, h, b, 0)
			q := joinNetworkMember(t, h, a, b)
			if q.ID != p.ID || requireNetworkMembership(t, h, b, p.ID) <= old {
				t.Fatal("same lease/party rejoin reused authorization")
			}
			if requireNetworkMembership(t, h, a, p.ID) != leaderToken {
				t.Fatal("survivor membership changed")
			}
		})
	}
}

func TestNetworkMembershipNewSelectionAndRapidRemake(t *testing.T) {
	h := NewHub()
	a := bindTest(t, h, 501, 1)
	b := bindTest(t, h, 502, 1)
	p := joinNetworkMember(t, h, a, b)
	oldA := requireNetworkMembership(t, h, a, p.ID)
	oldB := requireNetworkMembership(t, h, b, p.ID)
	for i := 0; i < 8; i++ {
		for _, l := range []Lease{b, a} {
			if _, _, err := h.Leave(l); err != nil {
				t.Fatal(err)
			}
			requireNetworkMembership(t, h, l, 0)
		}
		// Force immediate reuse of the numeric party ID, without consuming IDs
		// or relying on time to distinguish two memberships.
		h.nextParty = p.ID
		q := joinNetworkMember(t, h, a, b)
		newA := requireNetworkMembership(t, h, a, p.ID)
		newB := requireNetworkMembership(t, h, b, p.ID)
		if q.ID != p.ID || newA <= oldB || newB <= newA || newA == oldA {
			t.Fatal("rapid same-member remake reused membership tokens")
		}
		oldA, oldB = newA, newB
	}
	h.Unbind(b)
	requireNetworkMembership(t, h, b, 0)
	fresh := bindTest(t, h, b.Actor, 1)
	if fresh == b {
		t.Fatal("selection generation did not change")
	}
	requireNetworkMembership(t, h, fresh, 0)
	joinNetworkMember(t, h, a, fresh)
	if requireNetworkMembership(t, h, fresh, p.ID) <= oldB {
		t.Fatal("new selection reused membership token")
	}
	h.Unbind(b)
	requireNetworkMembership(t, h, b, 0)
	requireNetworkMembership(t, h, fresh, p.ID)
}

func TestNetworkMembershipNotificationsStable(t *testing.T) {
	h := NewHub()
	a := bindTest(t, h, 501, 1)
	b := bindTest(t, h, 502, 1)
	c := bindTest(t, h, 503, 1)
	p := joinNetworkMember(t, h, a, b)
	beforeA := requireNetworkMembership(t, h, a, p.ID)
	beforeB := requireNetworkMembership(t, h, b, p.ID)
	for i := 0; i < 4; i++ {
		if _, err := h.Watch(a); err != nil {
			t.Fatal(err)
		}
		h.NetworkChanged(a)
		h.WakeMembers([]Lease{a, b})
		h.NetworkGroup(a)
		h.Of(a)
		h.ConnectedLeases()
		h.Accepted(a)
		h.AcknowledgeAccepted(a, nil)
		if _, err := h.Create(a); err != nil {
			t.Fatal(err)
		}
		settings := Settings{Title: "updated", Mode: 1, Capacity: 4}
		if _, err := h.CreateConfigured(a, settings, true); err != nil {
			t.Fatal(err)
		}
		now := time.Unix(100, 0)
		invite, err := h.Invite(a, c, now)
		if err != nil {
			t.Fatal(err)
		}
		h.Incoming(c, now)
		if _, err = h.Respond(c, invite, false, now); err != nil {
			t.Fatal(err)
		}
		if _, err = h.TransferLeader(a, b.Actor); err != nil {
			t.Fatal(err)
		}
		if _, err = h.TransferLeader(b, a.Actor); err != nil {
			t.Fatal(err)
		}
		if requireNetworkMembership(t, h, a, p.ID) != beforeA || requireNetworkMembership(t, h, b, p.ID) != beforeB {
			t.Fatal("ordinary traffic or notification changed membership tokens")
		}
	}
	requireNetworkMembership(t, h, Lease{}, 0)
}

func TestNetworkMembershipRaidAssignments(t *testing.T) {
	h := NewHub()
	a := bindTest(t, h, 501, 9)
	b := bindTest(t, h, 502, 9)
	key := uint32(9<<16 | 1)
	projection := RaidProjection{key, 1, 1}
	groups := []RaidSubparty{{Group: 1, Members: []Lease{a, b}}}
	ps, err := h.ProjectRaidSubparties(key, 1, groups)
	if err != nil {
		t.Fatal(err)
	}
	id := ps[1].ID
	oldA := requireNetworkMembership(t, h, a, id)
	oldB := requireNetworkMembership(t, h, b, id)
	if _, err = h.ProjectRaidSubparties(key, 1, groups); err != nil {
		t.Fatal(err)
	}
	if requireNetworkMembership(t, h, a, id) != oldA || requireNetworkMembership(t, h, b, id) != oldB {
		t.Fatal("idempotent projection changed tokens")
	}
	if _, _, err = h.LeaveRaidMember(b, key, 1); err != nil {
		t.Fatal(err)
	}
	requireNetworkMembership(t, h, b, 0)
	if _, err = h.AttachRaidRoomMember(projection, id, []Lease{a}, b, int64(b.Actor), 1); err != nil {
		t.Fatal(err)
	}
	attached := requireNetworkMembership(t, h, b, id)
	if attached <= oldB {
		t.Fatal("raid reentry reused token")
	}
	if _, _, err = h.LeaveRaidMember(b, key, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = h.RestoreRaidCampGroup(key, 1, 1, []Lease{a, b}); err != nil {
		t.Fatal(err)
	}
	camp := requireNetworkMembership(t, h, b, id)
	if camp <= attached || requireNetworkMembership(t, h, a, id) != oldA {
		t.Fatal("camp restoration did not distinguish returner and survivor")
	}
	if _, err = h.RestoreRaidCampGroup(key, 1, 1, []Lease{a, b}); err != nil {
		t.Fatal(err)
	}
	if requireNetworkMembership(t, h, b, id) != camp {
		t.Fatal("idempotent camp restoration changed token")
	}
	p, err := h.RebuildIdleRaidHomeGroup(projection, []Lease{a, b})
	if err != nil {
		t.Fatal(err)
	}
	rebuiltA := requireNetworkMembership(t, h, a, p.ID)
	rebuiltB := requireNetworkMembership(t, h, b, p.ID)
	if rebuiltA <= camp || rebuiltB <= rebuiltA {
		t.Fatal("home rebuild reused tokens")
	}
	h.ReleaseRaidSubparties(key, 1)
	requireNetworkMembership(t, h, a, 0)
	requireNetworkMembership(t, h, b, 0)
	p, err = h.RestoreRaidHomeGroup(projection, []Lease{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if requireNetworkMembership(t, h, a, p.ID) <= rebuiltB || requireNetworkMembership(t, h, b, p.ID) <= rebuiltB {
		t.Fatal("home recovery reused tokens")
	}
}
