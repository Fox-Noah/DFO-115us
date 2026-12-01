package partyudp

import (
	"bytes"
	"dfolan/internal/game/protocol"
	"dfolan/internal/party"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func nativeCoordinationListener(t *testing.T, r *Relay, members []party.Lease) {
	t.Helper()
	for _, m := range members {
		if err := r.BindLogin(r.endpoints[m].Key, net.IPv4(127, 0, 0, 1)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.ListenNativeTCP(0); err != nil {
		t.Fatal(err)
	}
}

func nativeCoordinationExpire(r *Relay, room any) {
	r.mu.Lock()
	r.routes[room].deadline = time.Now().Add(-time.Second)
	r.mu.Unlock()
}

func TestNativeCoordinationDeadlineWakesOrdinaryMembers(t *testing.T) {
	r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 2)
	nativeCoordinationListener(t, r, members)
	wake, err := r.hub.Watch(members[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if _, err := r.Plan(m); err != nil {
			t.Fatal(err)
		}
		if err := r.BeginCheck(m); err != nil {
			t.Fatal(err)
		}
		nativeTCPTestRegister(t, r.nativeTCP, r.endpoints[m].Key)
	}
	p, _ := r.hub.NetworkGroup(members[0])
	nativeCoordinationExpire(r, p.ID)
	r.Prune()
	select {
	case <-wake:
	case <-time.After(time.Second):
		t.Fatal("native deadline did not wake party publication")
	}
	c, err := r.Coordination(members[0])
	if err != nil || !c.Ready {
		t.Fatalf("deadline result: %+v %v", c, err)
	}
	r.Prune()
	select {
	case <-wake:
		t.Fatal("unchanged native result repeatedly woke party")
	default:
	}
}

func TestNativeCoordinationRejoinDiscardsOldEvidence(t *testing.T) {
	r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 2)
	nativeCoordinationListener(t, r, members)
	a, b := members[0], members[1]
	for _, m := range members {
		if _, err := r.Plan(m); err != nil {
			t.Fatal(err)
		}
		if err := r.BeginCheck(m); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := r.hub.NetworkGroup(a)
	as, _ := p.Seat(a.Actor)
	bs, _ := p.Seat(b.Actor)
	if err := r.Receipt(a, uint16(bs), 3); err != nil {
		t.Fatal(err)
	}
	if err := r.Receipt(b, uint16(as), 3); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.hub.Leave(b); err != nil {
		t.Fatal(err)
	}
	id, err := r.hub.Invite(a, b, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.hub.Respond(b, id, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	c, err := r.Coordination(a)
	if err != nil || c.Ready || len(c.Updates) != 0 {
		t.Fatal("rejoin reused old direct evidence")
	}
	if err := r.BeginCheck(a); err == nil {
		t.Fatal("rejoin reused old publication")
	}
	if _, err := r.Plan(a); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	s := r.routes[p.ID]
	stale := len(s.receipts) != 0 || len(s.checking) != 0
	r.mu.Unlock()
	if stale {
		t.Fatal("new route retained old check state")
	}
}

func TestNativeCoordinationEvidenceAndRawCandidates(t *testing.T) {
	r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 2)
	a, b := members[0], members[1]
	nativeCoordinationListener(t, r, members)
	if err := r.BeginCheck(a); err == nil {
		t.Fatal("check accepted before route publication")
	}
	raw, err := r.Plan(a)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := r.hub.NetworkGroup(a)
	nativeTCPTestRegister(t, r.nativeTCP, r.endpoints[a].Key)
	nativeTCPTestRegister(t, r.nativeTCP, r.endpoints[b].Key)
	nativeCoordinationExpire(r, p.ID)
	assertWaiting := func() {
		t.Helper()
		c, err := r.Coordination(a)
		if err != nil || c.Ready || c.Final != nil {
			t.Fatalf("premature final: %+v %v", c, err)
		}
	}
	assertWaiting() // Registration alone is not setup/check evidence.
	if err := r.BeginCheck(a); err != nil {
		t.Fatal(err)
	}
	if err := r.BeginCheck(b); err != nil {
		t.Fatal(err)
	}
	assertWaiting() // The reverse peer table has not been published.
	if _, err := r.Plan(b); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.routes[p.ID].deadline = time.Now().Add(time.Hour)
	r.mu.Unlock()
	assertWaiting() // Even fully registered/checking clients try P2P first.
	nativeCoordinationExpire(r, p.ID)
	r.Prune()
	c, err := r.Coordination(a)
	as, _ := p.Seat(a.Actor)
	bs, _ := p.Seat(b.Actor)
	if err != nil || !c.Ready || len(c.Final) != 17 || c.Final[0] != byte(1<<as|1<<bs) || c.Final[1+2*bs] != 0 || len(c.Updates) != 0 {
		t.Fatalf("path2: %+v %v", c, err)
	}
	again, err := r.Plan(a)
	ip, port, ok := r.PeerEndpoint(a, b.Actor)
	endpoint := r.endpoints[b]
	if err != nil || !bytes.Equal(raw, again) || !ok || !ip.Equal(net.IP(endpoint.Report.IP[:])) || port != r.endpoints[b].Report.Port {
		t.Fatal("native fallback changed candidates")
	}
	r.mu.Lock()
	legs := len(r.legs)
	r.mu.Unlock()
	if legs != 0 || r.ConsumeTransition(a) || r.ConsumeTransition(b) {
		t.Fatal("native fallback allocated UDP or requested replay")
	}
	// A late direct result takes precedence without losing either candidate bit.
	for _, mask := range []uint32{1, 2} {
		if err := r.Receipt(a, uint16(bs), mask); err != nil {
			t.Fatal(err)
		}
	}
	c, err = r.Coordination(a)
	if err != nil || !c.Ready || c.Final[0] != 0 || c.Final[1+2*bs] != 3 || len(c.Updates) != 1 || c.Updates[0][2] != 3 {
		t.Fatalf("late direct lost: %+v %v", c, err)
	}
	r.ResetReceipts(a)
	c, err = r.Coordination(a)
	if err != nil || c.Ready {
		t.Fatal("scene reset reused check evidence")
	}
	r.Detach(b)
	if err := r.BeginCheck(a); err == nil {
		t.Fatal("detached route reused")
	}
}

func TestNativeCoordinationMixedMeshAndRegistration(t *testing.T) {
	r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 4)
	nativeCoordinationListener(t, r, members)
	for _, m := range members {
		if _, err := r.Plan(m); err != nil {
			t.Fatal(err)
		}
		nativeTCPTestRegister(t, r.nativeTCP, r.endpoints[m].Key)
	}
	p, _ := r.hub.NetworkGroup(members[0])
	// Everyone but the last member reports all its direct edges. Such receipts
	// also establish check-start, without any special mode1/self mask4 report.
	for i, a := range members[:3] {
		for j, b := range members {
			if a == b || (i == 0 && j == 3) {
				continue
			}
			seat, _ := p.Seat(b.Actor)
			if err := r.Receipt(a, uint16(seat), uint32(1+(i+j)%3)); err != nil {
				t.Fatal(err)
			}
		}
	}
	nativeCoordinationExpire(r, p.ID)
	c, err := r.Coordination(members[0])
	if err != nil || c.Ready || len(c.Updates) != 2 {
		t.Fatalf("incomplete mesh: %+v %v", c, err)
	}
	if err := r.BeginCheck(members[3]); err != nil {
		t.Fatal(err)
	}
	c, err = r.Coordination(members[0])
	if err != nil || !c.Ready || c.Final[0] != 9 {
		t.Fatalf("mixed member final: %+v %v", c, err)
	}
	for j, b := range members[1:3] {
		seat, _ := p.Seat(b.Actor)
		if c.Final[1+2*seat] != byte(1+(j+1)%3) {
			t.Fatal("deadline discarded successful direct bits")
		}
	}
	lastSeat, _ := p.Seat(members[3].Actor)
	if c.Final[1+2*lastSeat] != 0 || len(c.Updates) != 2 {
		t.Fatal("fallback overwrote direct updates or announced direct success")
	}
	c, err = r.Coordination(members[3])
	if err != nil || !c.Ready || c.Final[0] != 15 || len(c.Updates) != 0 {
		t.Fatalf("fallback member: %+v %v", c, err)
	}
	r.UnbindLogin(r.endpoints[members[3]].Key)
	c, err = r.Coordination(members[0])
	if err != nil || c.Ready {
		t.Fatal("unregistered peer completed mesh")
	}
	r.hub.Unbind(members[0])
	if err := r.BeginCheck(members[0]); err == nil {
		t.Fatal("stale lease accepted")
	}
}

func TestNativeCoordinationExternalEightSeatMesh(t *testing.T) {
	h := party.NewHub()
	r := New(h, "127.0.0.1")
	t.Cleanup(r.Close)
	g := &ExternalGroup{Valid: func() bool { return true }}
	var seats [8]party.Lease
	for i := range seats {
		m, err := h.Bind([2]byte{1, 1}, uint16(i+1), int64(i+1), "member")
		if err != nil {
			t.Fatal(err)
		}
		seats[i] = m
		report := protocol.ClientUDPEndpoint115{IP: [4]byte{10, 0, 0, byte(i + 1)}, Port: uint16(30000 + i), MTU: 600}
		if err := r.Register(m, report, uint32(i+1)); err != nil {
			t.Fatal(err)
		}
		g.Members = append(g.Members, ExternalMember{Lease: m, Endpoint: protocol.PartyMemberEndpoint115{PartyPeerEndpoint115: protocol.PartyPeerEndpoint115{Actor: m.Actor, IP: report.IP, Port: report.Port, MTU: report.MTU, Key: uint32(i + 1)}}})
	}
	nativeCoordinationListener(t, r, seats[:])
	for _, m := range seats {
		if _, err := r.PlanExternal(g, m); err != nil {
			t.Fatal(err)
		}
		if err := r.BeginCheckExternal(g, m); err != nil {
			t.Fatal(err)
		}
		nativeTCPTestRegister(t, r.nativeTCP, r.endpoints[m].Key)
	}
	nativeCoordinationExpire(r, g)
	for i, m := range seats {
		c, err := r.CoordinationExternal(g, m, i, seats)
		if err != nil || !c.Ready || len(c.Final) != 17 || c.Final[0] != 255 || len(c.Updates) != 0 {
			t.Fatalf("eight-seat fallback: %+v %v", c, err)
		}
	}
	// One direct edge keeps both bits even when all other edges need TCP.
	if err := r.ReceiptExternal(g, seats[0], seats[7].Actor, 3); err != nil {
		t.Fatal(err)
	}
	c, err := r.CoordinationExternal(g, seats[0], 0, seats)
	if err != nil || !c.Ready || c.Final[0] != 127 || c.Final[15] != 3 || len(c.Updates) != 1 {
		t.Fatalf("eight-seat mixed routes: %+v %v", c, err)
	}
	r.mu.Lock()
	legs := len(r.legs)
	r.mu.Unlock()
	if legs != 0 {
		t.Fatal("eight-seat native graph allocated UDP legs")
	}
}

func TestNativeCoordinationExternalSeatsAndGeneration(t *testing.T) {
	r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 2)
	nativeCoordinationListener(t, r, members)
	var valid atomic.Bool
	valid.Store(true)
	var transitions atomic.Int32
	g := &ExternalGroup{Valid: valid.Load, Transition: func() { transitions.Add(1) }}
	var seats [8]party.Lease
	seats[2], seats[7] = members[0], members[1]
	for _, m := range members {
		ep := r.endpoints[m]
		g.Members = append(g.Members, ExternalMember{Lease: m, SourceIP: ep.SourceIP.String(), Endpoint: protocol.PartyMemberEndpoint115{PartyPeerEndpoint115: protocol.PartyPeerEndpoint115{Actor: m.Actor, IP: ep.Report.IP, Port: ep.Report.Port, MTU: ep.Report.MTU, Key: ep.Key}, SecondaryIP: ep.Report.SecondaryIP, NetworkType: ep.Report.NetworkType}})
	}
	a, b := members[0], members[1]
	raw, err := r.PlanExternal(g, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.PlanExternal(g, b); err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		nativeTCPTestRegister(t, r.nativeTCP, r.endpoints[m].Key)
	}
	nativeCoordinationExpire(r, g)
	c, err := r.CoordinationExternal(g, a, 2, seats)
	if err != nil || c.Ready {
		t.Fatal("registration alone completed external mesh")
	}
	if err := r.BeginCheckExternal(g, b); err != nil {
		t.Fatal(err)
	}
	if err := r.ReceiptExternal(g, a, b.Actor, 2); err != nil {
		t.Fatal(err)
	}
	c, err = r.CoordinationExternal(g, a, 2, seats)
	if err != nil || !c.Ready || c.Final[0] != 0 || c.Final[15] != 2 {
		t.Fatalf("external direct: %+v %v", c, err)
	}
	c, err = r.CoordinationExternal(g, b, 7, seats)
	if err != nil || !c.Ready || c.Final[0] != 132 || c.Final[5] != 0 {
		t.Fatalf("external fallback: %+v %v", c, err)
	}
	again, err := r.PlanExternal(g, a)
	r.mu.Lock()
	legs := len(r.legs)
	r.mu.Unlock()
	if err != nil || !bytes.Equal(raw, again) || legs != 0 || transitions.Load() != 0 {
		t.Fatal("external native route mutated endpoints or requested replay")
	}
	bad := seats
	bad[0] = a
	if _, err := r.CoordinationExternal(g, a, 2, bad); err == nil {
		t.Fatal("duplicate seat accepted")
	}
	valid.Store(false)
	if _, err := r.CoordinationExternal(g, a, 2, seats); err == nil {
		t.Fatal("stale generation coordinated")
	}
	if err := r.BeginCheckExternal(g, a); err == nil {
		t.Fatal("stale generation checked")
	}
	valid.Store(true)
	next := &ExternalGroup{Members: append([]ExternalMember(nil), g.Members...), Valid: valid.Load}
	if _, err := r.PlanExternal(next, a); err != nil {
		t.Fatal(err)
	}
	nativeCoordinationExpire(r, next)
	c, err = r.CoordinationExternal(next, a, 2, seats)
	if err != nil || c.Ready || len(c.Updates) != 0 {
		t.Fatal("new generation inherited setup or direct receipts")
	}
}
