package party

import (
	"testing"
	"time"
)

func TestHubKickAndTransferLeader(t *testing.T) {
	h := NewHub()
	a := bindTest(t, h, 601, 1)
	b := bindTest(t, h, 602, 1)
	c := bindTest(t, h, 603, 1)
	now := time.Unix(100, 0)
	id, e := h.Invite(a, b, now)
	if e != nil {
		t.Fatal(e)
	}
	p, e := h.Respond(b, id, true, now)
	if e != nil {
		t.Fatal(e)
	}
	id, e = h.Invite(a, c, now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = h.Respond(c, id, true, now); e != nil {
		t.Fatal(e)
	}

	if _, e = h.Kick(b, c.Actor); e == nil {
		t.Fatal("nonleader expelled a member")
	}
	if _, e = h.Kick(a, a.Actor); e == nil {
		t.Fatal("leader expelled itself")
	}
	if _, e = h.Kick(a, 999); e == nil {
		t.Fatal("expelled a nonmember")
	}
	if _, e = h.TransferLeader(b, c.Actor); e == nil {
		t.Fatal("nonleader appointed a leader")
	}
	if _, e = h.TransferLeader(a, 999); e == nil {
		t.Fatal("appointed a nonmember")
	}
	if _, e = h.TransferLeader(a, a.Actor); e == nil {
		t.Fatal("appointed the current leader")
	}

	updated, e := h.TransferLeader(a, c.Actor)
	if e != nil || updated.Leader != c.Actor || len(updated.Members) != 3 || updated.ID != p.ID {
		t.Fatalf("leader change: %+v, %v", updated, e)
	}
	if seat, ok := updated.Seat(c.Actor); !ok || seat != 2 {
		t.Fatalf("leader seat moved: %d %v", seat, ok)
	}
	if _, e = h.Kick(a, b.Actor); e == nil {
		t.Fatal("former leader kept expel rights")
	}

	remaining, e := h.Kick(c, a.Actor)
	if e != nil || len(remaining.Members) != 2 || remaining.Leader != c.Actor || remaining.ID != updated.ID {
		t.Fatalf("expel after delegation: %+v, %v", remaining, e)
	}
	if seat, ok := remaining.Seat(a.Actor); ok {
		t.Fatalf("expelled member kept seat %d", seat)
	}
	if _, ok := h.Of(a); ok {
		t.Fatal("expelled member still resolves a party")
	}
	if current, ok := h.Of(c); !ok || current.ID != remaining.ID {
		t.Fatal("leader lost the party after expelling")
	}
}
