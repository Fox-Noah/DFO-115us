package partyudp

import (
	"dfolan/internal/game/protocol"
	"dfolan/internal/party"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func externalFallbackPlan(r *Relay, g *ExternalGroup, self party.Lease) ([]byte, error) {
	r.PlanExternal(g, self)
	r.mu.Lock()
	if s := r.routes[g]; s != nil {
		s.deadline = time.Now().Add(-time.Second)
	}
	r.mu.Unlock()
	return r.PlanExternal(g, self)
}

func TestExternalHostEndpointMatchesAdvertisedRoute(t *testing.T) {
	h := party.NewHub()
	r := New(h, "127.0.0.1")
	defer r.Close()
	valid := true
	g := &ExternalGroup{Valid: func() bool { return valid }}
	for i := 0; i < 2; i++ {
		lease, err := h.Bind([2]byte{1, 1}, uint16(i+7), int64(i+1), "raid")
		if err != nil {
			t.Fatal(err)
		}
		report := protocol.ClientUDPEndpoint115{IP: [4]byte{127, 0, 0, 1}, Port: uint16(30000 + i), MTU: 600}
		if err := r.Register(lease, report, uint32(i+1)); err != nil {
			t.Fatal(err)
		}
		ep := protocol.PartyMemberEndpoint115{PartyPeerEndpoint115: protocol.PartyPeerEndpoint115{Actor: lease.Actor, IP: report.IP, Port: report.Port, MTU: report.MTU, Key: uint32(i + 1)}}
		g.Members = append(g.Members, ExternalMember{Lease: lease, Endpoint: ep})
	}
	guest, host := g.Members[0], g.Members[1] // leader need not occupy seat zero
	if _, err := r.PlanExternal(g, guest.Lease); err != nil {
		t.Fatal(err)
	}
	ip, port, ok := r.PeerEndpointExternal(g, guest.Lease, host.Lease.Actor)
	if !ok || !ip.Equal(net.IP(host.Endpoint.IP[:])) || port != host.Endpoint.Port {
		t.Fatal("direct host differs from N11")
	}
	if _, err := externalFallbackPlan(r, g, guest.Lease); err != nil {
		t.Fatal(err)
	}
	ip, port, ok = r.PeerEndpointExternal(g, guest.Lease, host.Lease.Actor)
	leg := r.legs[key{g, guest.Lease, host.Lease}]
	if !ok || leg == nil || port != leg.port || !ip.Equal(net.ParseIP("127.0.0.1")) {
		t.Fatal("relay host differs from N11")
	}
	_, selfPort, ok := r.PeerEndpointExternal(g, host.Lease, host.Lease.Actor)
	if !ok || selfPort != port {
		t.Fatal("host cannot identify inbound leg")
	}
	valid = false
	if _, _, ok := r.PeerEndpointExternal(g, guest.Lease, host.Lease.Actor); ok {
		t.Fatal("stale generation exposed host")
	}
}

func TestExternalEightSeatDirectSuccessAndStaleTimeout(t *testing.T) {
	h := party.NewHub()
	r := New(h, "127.0.0.1")
	defer r.Close()
	valid := true
	transitions := 0
	g := &ExternalGroup{Valid: func() bool { return valid }, Transition: func() { transitions++ }}
	for i := 0; i < 8; i++ {
		l, err := h.Bind([2]byte{1, 1}, uint16(i+1), int64(i+1), "member")
		if err != nil {
			t.Fatal(err)
		}
		report := protocol.ClientUDPEndpoint115{IP: [4]byte{10, 0, 0, byte(i + 1)}, SecondaryIP: [4]byte{192, 168, 0, byte(i + 1)}, Port: uint16(30000 + i), MTU: 600, NetworkType: 2}
		if err := r.Register(l, report, uint32(i+1)); err != nil {
			t.Fatal(err)
		}
		g.Members = append(g.Members, ExternalMember{Lease: l, Endpoint: protocol.PartyMemberEndpoint115{PartyPeerEndpoint115: protocol.PartyPeerEndpoint115{Actor: l.Actor, IP: report.IP, Port: report.Port, MTU: report.MTU, Key: uint32(i + 1)}, SecondaryIP: report.SecondaryIP, NetworkType: report.NetworkType}})
	}
	for _, a := range g.Members {
		body, err := r.PlanExternal(g, a.Lease)
		if err != nil || len(body) != 155 || len(r.legs) != 0 {
			t.Fatalf("direct eight seats: %x %v", body, err)
		}
		for _, b := range g.Members {
			if a.Lease != b.Lease {
				if err := r.ReceiptExternal(g, a.Lease, b.Lease.Actor, 1); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	r.mu.Lock()
	r.routes[g].deadline = time.Now().Add(-time.Second)
	r.mu.Unlock()
	r.Prune()
	if len(r.legs) != 0 || transitions != 0 {
		t.Fatal("successful direct mesh switched")
	}
	valid = false
	r.Prune()
	if r.routes[g] != nil {
		t.Fatal("stale generation retained timer")
	}
	valid = true
	next := &ExternalGroup{Members: g.Members, Valid: g.Valid, Transition: g.Transition}
	if _, err := r.PlanExternal(next, g.Members[0].Lease); err != nil || len(r.legs) != 0 {
		t.Fatal("new identity inherited mode", err)
	}
	if r.routes[next].relay || len(r.routes[next].receipts) != 0 {
		t.Fatal("new generation inherited receipts")
	}
}

func TestExternalGroupsSharePoolAndPrune(t *testing.T) {
	h := party.NewHub()
	a, err := h.Bind([2]byte{1, 1}, 1, 1, "a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.Bind([2]byte{1, 1}, 2, 2, "b")
	if err != nil {
		t.Fatal(err)
	}
	// Reserve one locally available port: a two-leg external plan must roll back
	// its first socket on exhaustion and return no partial endpoint table.
	probe, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := probe.LocalAddr().(*net.UDPAddr).Port
	probe.Close()
	r, err := NewConfigured(h, Config{Host: "127.0.0.1", PortMin: port, PortMax: port})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	g := &ExternalGroup{Valid: func() bool { return true }}
	for i, l := range []party.Lease{a, b} {
		ep := protocol.PartyMemberEndpoint115{PartyPeerEndpoint115: protocol.PartyPeerEndpoint115{Actor: l.Actor, Port: uint16(30000 + i), Key: uint32(i + 1), MTU: 600}}
		if err := r.Register(l, protocol.ClientUDPEndpoint115{Port: ep.Port, MTU: ep.MTU}, ep.Key); err != nil {
			t.Fatal(err)
		}
		g.Members = append(g.Members, ExternalMember{Lease: l, Endpoint: ep})
	}
	if body, err := externalFallbackPlan(r, g, a); err == nil || body != nil {
		t.Fatal("partial allocation published", err)
	}
	if len(r.legs) != 0 {
		t.Fatal("failed graph leaked ports")
	}
	// An ordinary leg occupies the exact same configured pool.
	r.mu.Lock()
	ordinary, err := r.allocLocked(key{uint16(1), a, b})
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if body, err := externalFallbackPlan(r, g, a); err == nil || body != nil {
		t.Fatal("external plan escaped shared pool")
	}
	r.dropLocked(key{uint16(1), a, b})
	if ordinary.port != uint16(port) {
		t.Fatal("pool mismatch")
	}
	// With dynamic ports, invalidation closes every leg and releases resources.
	r2 := New(h, "127.0.0.1")
	defer r2.Close()
	for i, m := range g.Members {
		if err := r2.Register(m.Lease, protocol.ClientUDPEndpoint115{Port: uint16(30000 + i), MTU: 600}, uint32(i+1)); err != nil {
			t.Fatal(err)
		}
	}
	var valid atomic.Bool
	valid.Store(true)
	g.Valid = func() bool { return valid.Load() }
	if body, err := externalFallbackPlan(r2, g, a); err != nil || body == nil {
		t.Fatal("missing external plan", err)
	}
	if len(r2.legs) != 2 {
		t.Fatal("missing directed graph")
	}
	valid.Store(false)
	r2.Prune()
	if len(r2.legs) != 0 {
		t.Fatal("prune retained invalid group")
	}
}
