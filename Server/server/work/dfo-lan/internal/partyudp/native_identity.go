package partyudp

import (
	"bytes"
	"dfolan/internal/party"
	"fmt"
	"net"
)

func (r *Relay) ListenNativeTCP(port uint16) (uint16, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.nativeTCP != nil {
		return 0, fmt.Errorf("native relay already started or closed")
	}
	transport, err := listenNativeTCP(&net.TCPAddr{IP: r.bindIP, Port: int(port)}, r.authorizeNativeLogin, r.nativeForwardRoute, func(v map[string]any) {
		r.mu.Lock()
		event := r.event
		r.mu.Unlock()
		if event != nil {
			event(v)
		}
	})
	if err != nil {
		return 0, err
	}
	r.nativeTCP = transport
	return transport.Port(), nil
}

func (r *Relay) NativeTCPPort() uint16 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.nativeTCP == nil {
		return 0
	}
	return r.nativeTCP.Port()
}

func (r *Relay) BindLogin(routingKey uint32, sourceIP net.IP) error {
	if r == nil || routingKey == 0 || sourceIP.To4() == nil {
		return fmt.Errorf("invalid native relay login identity")
	}
	ips := []net.IP{bytes.Clone(sourceIP.To4())}
	if sourceIP.IsLoopback() {
		addrs, err := net.InterfaceAddrs()
		if err != nil {
			return err
		}
		for _, addr := range addrs {
			if local, ok := addr.(*net.IPNet); ok && local.IP.To4() != nil {
				ips = append(ips, bytes.Clone(local.IP.To4()))
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return fmt.Errorf("relay closed")
	}
	if _, exists := r.logins[routingKey]; exists {
		return fmt.Errorf("native relay login identity already bound")
	}
	r.logins[routingKey] = ips
	return nil
}

func (r *Relay) UnbindLogin(routingKey uint32) {
	if r == nil || routingKey == 0 {
		return
	}
	r.mu.Lock()
	delete(r.logins, routingKey)
	transport := r.nativeTCP
	r.mu.Unlock()
	if transport != nil {
		transport.Disconnect(routingKey)
	}
}

func (r *Relay) authorizeNativeLogin(routingKey uint32, sourceIP net.IP) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return false
	}
	for _, ip := range r.logins[routingKey] {
		if ip.Equal(sourceIP) {
			return true
		}
	}
	return false
}

func (r *Relay) allowNativeForward(from, to uint32) bool {
	_, ok := r.nativeForwardRoute(from, to)
	return ok
}

func (r *Relay) nativeForwardRoute(from, to uint32) (nativeTCPRoute, bool) {
	r.mu.Lock()
	var reason string
	var a, b party.Lease
	defer func() {
		var diagnostic map[string]any
		event := r.event
		if reason != "" && event != nil {
			diagnostic = r.nativeRouteRejectedLocked(reason, from, to, a, b)
		}
		r.mu.Unlock()
		if diagnostic != nil {
			event(diagnostic)
		}
	}()
	if r.closed {
		reason = "closed"
		return nativeTCPRoute{}, false
	}
	if from == to {
		reason = "self_route"
		return nativeTCPRoute{}, false
	}
	if len(r.logins[from]) == 0 || len(r.logins[to]) == 0 {
		reason = "login_unbound"
		return nativeTCPRoute{}, false
	}
	for member, ep := range r.endpoints {
		if ep.Key == from && r.hub.IsCurrent(member) {
			a = member
		}
		if ep.Key == to && r.hub.IsCurrent(member) {
			b = member
		}
	}
	if a.Generation == 0 || b.Generation == 0 || a == b {
		switch {
		case a.Generation == 0:
			reason = "source_endpoint_missing"
		case b.Generation == 0:
			reason = "target_endpoint_missing"
		default:
			reason = "same_endpoint"
		}
		return nativeTCPRoute{}, false
	}
	pa, ga := r.hub.NetworkMembership(a)
	pb, gb := r.hub.NetworkMembership(b)
	if pa != 0 && pa == pb && r.valid(key{pa, a, b}) {
		return nativeTCPRoute{from: a, to: b, room: pa, fromGeneration: ga, toGeneration: gb}, true
	}
	for room := range r.routes {
		if g, ok := room.(*ExternalGroup); ok && r.externalValidLocked(g, a, b) {
			return nativeTCPRoute{from: a, to: b, room: g}, true
		}
	}
	reason = "no_shared_group"
	return nativeTCPRoute{}, false
}

// nativeRouteRejectedLocked snapshots identities, never routing keys or payloads.
// A stale endpoint is retained as diagnostic evidence, not authorization.
func (r *Relay) nativeRouteRejectedLocked(reason string, from, to uint32, a, b party.Lease) map[string]any {
	v := map[string]any{"kind": "party_native_tcp_route_rejected", "reason": reason}
	for _, side := range []struct {
		name   string
		key    uint32
		member party.Lease
	}{{"from", from, a}, {"to", to, b}} {
		member := side.member
		present := false
		for candidate, ep := range r.endpoints {
			if ep.Key != side.key {
				continue
			}
			present = true
			if member.Generation == 0 || r.hub.IsCurrent(candidate) {
				member = candidate
			}
		}
		partyID, generation := r.hub.NetworkMembership(member)
		v[side.name+"_actor"] = member.Actor
		v[side.name+"_generation"] = member.Generation
		v[side.name+"_party_id"] = partyID
		v[side.name+"_membership_generation"] = generation
		v[side.name+"_login"] = len(r.logins[side.key]) != 0
		v[side.name+"_endpoint"] = present
		v[side.name+"_endpoint_current"] = present && r.hub.IsCurrent(member)
	}
	return v
}
