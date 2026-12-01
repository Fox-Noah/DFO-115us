package partyudp

import (
	"bytes"
	"dfolan/internal/game/protocol"
	"dfolan/internal/party"
	"net"
	"testing"
	"time"
)

func TestNativeRelayRequiresAuthenticatedCurrentParty(t *testing.T) {
	r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 2)
	a, b := members[0], members[1]
	ka, kb := r.endpoints[a].Key, r.endpoints[b].Key
	ip := net.IPv4(127, 0, 0, 1)
	if err := r.BindLogin(ka, ip); err != nil {
		t.Fatal(err)
	}
	if err := r.BindLogin(kb, ip); err != nil {
		t.Fatal(err)
	}
	if !r.authorizeNativeLogin(ka, ip) || r.authorizeNativeLogin(ka, net.IPv4(192, 0, 2, 3)) || r.authorizeNativeLogin(42, ip) {
		t.Fatal("native relay source binding failed")
	}
	if err := r.BindLogin(ka, ip); err == nil {
		t.Fatal("duplicate login identity accepted")
	}
	if _, err := r.Plan(a); err != nil {
		t.Fatal(err)
	}
	if !r.allowNativeForward(ka, kb) {
		t.Fatal("native connection checks cannot reach current party peer")
	}
	p, _ := r.hub.NetworkGroup(a)
	r.mu.Lock()
	r.routes[p.ID].deadline = time.Now().Add(-time.Second)
	r.mu.Unlock()
	r.Prune()
	if !r.allowNativeForward(ka, kb) || !r.allowNativeForward(kb, ka) || r.allowNativeForward(ka, ka) {
		t.Fatal("current party relay authorization failed")
	}
	r.UnbindLogin(ka)
	if r.authorizeNativeLogin(ka, ip) || r.allowNativeForward(kb, ka) {
		t.Fatal("revoked login retained relay access")
	}
	if err := r.BindLogin(ka, ip); err != nil {
		t.Fatal(err)
	}
	r.hub.Unbind(b)
	if r.allowNativeForward(ka, kb) {
		t.Fatal("stale character lease retained relay access")
	}
}

func TestNativeRelayRealTCPRevokesLoginAndLease(t *testing.T) {
	for _, revoke := range []string{"login", "lease"} {
		t.Run(revoke, func(t *testing.T) {
			r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 2)
			ka, kb := r.endpoints[members[0]].Key, r.endpoints[members[1]].Key
			for _, key := range []uint32{ka, kb} {
				if err := r.BindLogin(key, net.IPv4(127, 0, 0, 1)); err != nil {
					t.Fatal(err)
				}
			}
			rejections := make(chan map[string]any, 8)
			r.event = func(v map[string]any) {
				if v["kind"] == "party_native_tcp_route_rejected" {
					r.NativeTCPPort()
					rejections <- v
				}
			}
			if _, err := r.ListenNativeTCP(0); err != nil {
				t.Fatal(err)
			}
			a := nativeTCPTestRegister(t, r.nativeTCP, ka)
			b := nativeTCPTestRegister(t, r.nativeTCP, kb)
			frame := nativeTCPTestFrame(1, ka, kb, 0, []byte{1, 2, 3})
			nativeTCPTestWrite(t, a, frame)
			if got, err := readNativeTCPFrame(b); err != nil || !bytes.Equal(got, frame) {
				t.Fatalf("authenticated forwarding: %x %v", got, err)
			}
			select {
			case v := <-rejections:
				t.Fatalf("successful socket forwarding emitted rejection: %v", v)
			default:
			}
			if revoke == "login" {
				r.UnbindLogin(ka)
			} else {
				r.hub.Unbind(members[0])
				nativeTCPTestWrite(t, a, frame)
			}
			nativeTCPTestClosed(t, a)
			if r.allowNativeForward(ka, kb) {
				t.Fatal("revoked source can still forward")
			}
			select {
			case v := <-rejections:
				want := "login_unbound"
				if revoke == "lease" {
					want = "source_endpoint_missing"
				}
				if v["reason"] != want || v["from_actor"] != members[0].Actor || v["to_actor"] != members[1].Actor {
					t.Fatalf("socket rejection diagnostic: %v", v)
				}
			case <-time.After(time.Second):
				t.Fatal("missing socket rejection diagnostic")
			}
		})
	}
}

func TestNativeRelayRouteChangesOnSamePartyRejoin(t *testing.T) {
	r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 2)
	a, b := members[0], members[1]
	ka, kb := r.endpoints[a].Key, r.endpoints[b].Key
	for _, k := range []uint32{ka, kb} {
		if err := r.BindLogin(k, net.IPv4(127, 0, 0, 1)); err != nil {
			t.Fatal(err)
		}
	}
	before, ok := r.nativeForwardRoute(ka, kb)
	if !ok {
		t.Fatal("initial route unavailable")
	}
	if _, _, err := r.hub.Leave(b); err != nil {
		t.Fatal(err)
	}
	id, err := r.hub.Invite(a, b, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.hub.Respond(b, id, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	after, ok := r.nativeForwardRoute(ka, kb)
	if !ok || before == after || before.room != after.room || before.from != after.from || before.to != after.to {
		t.Fatalf("same party rejoin did not fence old queued traffic: before=%+v after=%+v allowed=%v", before, after, ok)
	}
}

func TestNativeRouteRejectedDiagnostics(t *testing.T) {
	for _, scenario := range []string{
		"closed", "self_route", "source_login_unbound", "target_login_unbound",
		"source_endpoint_missing", "target_endpoint_missing", "source_endpoint_stale", "target_endpoint_stale",
		"no_shared_group", "ordinary_success", "external_success", "external_invalid",
	} {
		t.Run(scenario, func(t *testing.T) {
			r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 2)
			a, b := members[0], members[1]
			ka, kb := r.endpoints[a].Key, r.endpoints[b].Key
			for _, k := range []uint32{ka, kb} {
				if err := r.BindLogin(k, net.IPv4(127, 0, 0, 1)); err != nil {
					t.Fatal(err)
				}
			}
			reason := scenario
			fromEndpoint, toEndpoint, fromCurrent, toCurrent := true, true, true, true
			fromLogin, toLogin := true, true
			switch scenario {
			case "closed":
				// Keep the identity snapshot intact to exercise closed precedence.
				r.closed = true
				t.Cleanup(func() { r.closed = false })
			case "self_route":
				kb, b = ka, a
			case "source_login_unbound":
				delete(r.logins, ka)
				reason, fromLogin = "login_unbound", false
			case "target_login_unbound":
				delete(r.logins, kb)
				reason, toLogin = "login_unbound", false
			case "source_endpoint_missing":
				delete(r.endpoints, a)
				a, fromEndpoint, fromCurrent = party.Lease{}, false, false
			case "target_endpoint_missing":
				delete(r.endpoints, b)
				b, toEndpoint, toCurrent = party.Lease{}, false, false
			case "source_endpoint_stale":
				r.hub.Unbind(a)
				reason, fromCurrent = "source_endpoint_missing", false
			case "target_endpoint_stale":
				r.hub.Unbind(b)
				reason, toCurrent = "target_endpoint_missing", false
			case "no_shared_group", "external_success", "external_invalid":
				if _, _, err := r.hub.Leave(b); err != nil {
					t.Fatal(err)
				}
				reason = "no_shared_group"
				if scenario != "no_shared_group" {
					g := &ExternalGroup{Valid: func() bool { return scenario == "external_success" }}
					for _, m := range members {
						ep := r.endpoints[m]
						g.Members = append(g.Members, ExternalMember{Lease: m, SourceIP: ep.SourceIP.String(), Endpoint: protocol.PartyMemberEndpoint115{PartyPeerEndpoint115: protocol.PartyPeerEndpoint115{Actor: m.Actor, IP: ep.Report.IP, Port: ep.Report.Port, MTU: ep.Report.MTU, Key: ep.Key}, SecondaryIP: ep.Report.SecondaryIP, NetworkType: ep.Report.NetworkType}})
					}
					r.routes[g] = &routeState{members: []party.Lease{a, b}}
				}
			}
			var events []map[string]any
			r.event = func(v map[string]any) {
				if !r.mu.TryLock() {
					t.Error("event callback holds Relay.mu")
					return
				}
				r.mu.Unlock()
				r.NativeTCPPort() // Reenter a real Relay method that takes mu.
				events = append(events, v)
			}
			_, ok := r.nativeForwardRoute(ka, kb)
			if scenario == "ordinary_success" || scenario == "external_success" {
				if !ok || len(events) != 0 {
					t.Fatalf("successful route: ok=%v events=%v", ok, events)
				}
				return
			}
			if ok || len(events) != 1 {
				t.Fatalf("rejected route: ok=%v events=%v", ok, events)
			}
			pa, ga := r.hub.NetworkMembership(a)
			pb, gb := r.hub.NetworkMembership(b)
			want := map[string]any{
				"kind": "party_native_tcp_route_rejected", "reason": reason,
				"from_actor": a.Actor, "to_actor": b.Actor,
				"from_generation": a.Generation, "to_generation": b.Generation,
				"from_party_id": pa, "to_party_id": pb,
				"from_membership_generation": ga, "to_membership_generation": gb,
				"from_login": fromLogin, "to_login": toLogin,
				"from_endpoint": fromEndpoint, "to_endpoint": toEndpoint,
				"from_endpoint_current": fromCurrent, "to_endpoint_current": toCurrent,
			}
			if len(events[0]) != len(want) {
				t.Fatalf("unexpected diagnostic fields (must not contain keys/body): %v", events[0])
			}
			for k, value := range want {
				if events[0][k] != value {
					t.Errorf("%s=%v, want %v", k, events[0][k], value)
				}
			}
			// Writer-side revalidation may call the same function repeatedly.
			if _, ok := r.nativeForwardRoute(ka, kb); ok || len(events) != 2 {
				t.Fatalf("revalidation changed rejection: ok=%v events=%v", ok, events)
			}
		})
	}
}

func TestNativeRelayCloseAndInvalidLogin(t *testing.T) {
	r, _ := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 2)
	if err := r.BindLogin(0, net.IPv4(127, 0, 0, 1)); err == nil {
		t.Fatal("zero routing key accepted")
	}
	if err := r.BindLogin(1, nil); err == nil {
		t.Fatal("missing game source accepted")
	}
	port, err := r.ListenNativeTCP(0)
	if err != nil || port == 0 || r.NativeTCPPort() != port {
		t.Fatalf("listener: %d %v", port, err)
	}
	if _, err := r.ListenNativeTCP(0); err == nil {
		t.Fatal("second listener accepted")
	}
	r.Close()
	if err := r.BindLogin(1, net.IPv4(127, 0, 0, 1)); err == nil {
		t.Fatal("closed relay accepted login")
	}
}
