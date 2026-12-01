package partyudp

import (
	"dfolan/internal/game/protocol"
	"dfolan/internal/party"
	"fmt"
	"net"
	"slices"
	"time"
)

// ExternalGroup is an immutable, non-reusable network generation owned by an
// external registry. Valid may take that registry's lock, but must never call
// Relay. Conversely, registry code must release its lock before calling Relay.
// Pointer identity isolates these groups from ordinary party room numbers.
type ExternalGroup struct {
	Members []ExternalMember
	Valid   func() bool
	// Transition follows the same Relay -> registry lock order as Valid.
	Transition func()
}

type ExternalMember struct {
	Lease    party.Lease
	Endpoint protocol.PartyMemberEndpoint115
	SourceIP string
}

func (r *Relay) dropRouteLocked(room any) {
	for k := range r.legs {
		if k.room == room {
			r.dropLocked(k)
		}
	}
	delete(r.routes, room)
}

func (r *Relay) routeMatchesLocked(room any, s *routeState, members []party.Lease) bool {
	if s == nil || !slices.Equal(s.members, members) {
		return false
	}
	if id, ordinary := room.(uint16); ordinary {
		for _, member := range members {
			partyID, generation := r.hub.NetworkMembership(member)
			if partyID != id || generation == 0 || s.memberships[member] != generation {
				return false
			}
		}
	}
	return true
}

func (r *Relay) routeLocked(room any, members []party.Lease) *routeState {
	s := r.routes[room]
	if s != nil && !r.routeMatchesLocked(room, s, members) {
		r.dropRouteLocked(room)
		s = nil
	}
	if s == nil {
		s = &routeState{members: slices.Clone(members), deadline: time.Now().Add(InitialDirectAttempt), receipts: map[key]byte{}, pending: map[party.Lease]bool{}, published: map[key]bool{}, checking: map[party.Lease]bool{}}
		if _, ordinary := room.(uint16); ordinary {
			s.memberships = make(map[party.Lease]uint64, len(members))
			for _, member := range members {
				_, s.memberships[member] = r.hub.NetworkMembership(member)
			}
		}
		r.routes[room] = s
	}
	r.advanceLocked(room, s, time.Now())
	return s
}

func (s *routeState) settleDirect(room any) bool {
	for _, a := range s.members {
		for _, b := range s.members {
			if a != b && s.receipts[key{room, a, b}] == 0 {
				return false
			}
		}
	}
	s.settled = true
	return true
}

func (r *Relay) advanceLocked(room any, s *routeState, now time.Time) {
	if s.relay || s.settled || now.Before(s.deadline) {
		return
	}
	complete := true
	for _, a := range s.members {
		for _, b := range s.members {
			if a != b && s.receipts[key{room, a, b}] == 0 {
				complete = false
			}
		}
	}
	if complete {
		s.settled = true
		return
	}
	// Native path2 is selected per edge when coordination is read. Keep all
	// direct evidence and raw candidates; it needs neither UDP legs nor N11/N9
	// replays. Registration may arrive after the deadline.
	if r.nativeTCP != nil {
		return
	}
	// Selection is sticky even when allocation fails: never leak raw candidates.
	s.relay = true
	s.receipts = map[key]byte{}
	var created []key
	for _, a := range s.members {
		for _, b := range s.members {
			if a == b {
				continue
			}
			k := key{room, a, b}
			if r.legs[k] != nil {
				continue
			}
			if _, err := r.allocLocked(k); err != nil {
				for _, x := range created {
					r.dropLocked(x)
				}
				s.err = err
				break
			}
			created = append(created, k)
		}
		if s.err != nil {
			break
		}
	}
	for _, m := range s.members {
		s.pending[m] = true
	}
	if g, ok := room.(*ExternalGroup); ok {
		if g.Transition != nil {
			g.Transition()
		}
	} else if len(s.members) > 0 {
		r.hub.NetworkChanged(s.members[0])
	}
}

// ConsumeTransition is per-recipient; ordinary pumps restart only on route changes.
func (r *Relay) ConsumeTransition(self party.Lease) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.nativeTCP != nil {
		return false
	}
	p, _ := r.hub.NetworkGroup(self)
	if p == nil {
		return false
	}
	s := r.routes[p.ID]
	if s == nil || !s.pending[self] {
		return false
	}
	delete(s.pending, self)
	return s.err == nil
}

// ReceiptExternal is called only after registry authentication and outside its lock.
func (r *Relay) ReceiptExternal(g *ExternalGroup, self party.Lease, actor uint16, mask uint32, accept ...func() error) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || mask == 0 || mask&^3 != 0 {
		return fmt.Errorf("invalid external receipt")
	}
	s := r.routes[g]
	if s == nil || !r.externalValidLocked(g, self, self) {
		return fmt.Errorf("stale external receipt")
	}
	for _, peer := range s.members {
		if peer.Actor != actor || peer == self {
			continue
		}
		k := key{g, self, peer}
		if s.relay && r.nativeTCP == nil {
			l, rev := r.legs[k], r.legs[key{g, peer, self}]
			if l == nil || rev == nil || rev.forwarded == 0 {
				return fmt.Errorf("relay receipt lacks forwarding evidence")
			}
		}
		for _, fn := range accept {
			if err := fn(); err != nil {
				return err
			}
		}
		if s.relay && r.nativeTCP == nil {
			r.legs[k].receipted = true
		} else {
			s.receipts[k] |= byte(mask)
			s.checking[self] = true
			s.settleDirect(g)
		}
		return nil
	}
	return fmt.Errorf("foreign external peer")
}

func (r *Relay) externalValidLocked(g *ExternalGroup, from, to party.Lease) bool {
	if g == nil || g.Valid == nil || !g.Valid() {
		return false
	}
	a, b := false, false
	for _, m := range g.Members {
		ep, ok := r.endpoints[m.Lease]
		if !ok || !r.hub.IsCurrent(m.Lease) || ep.Key != m.Endpoint.Key || ep.Report.Port != m.Endpoint.Port || ep.Report.MTU != m.Endpoint.MTU || ep.Report.IP != m.Endpoint.IP || ep.Report.SecondaryIP != m.Endpoint.SecondaryIP || ep.Report.NetworkType != m.Endpoint.NetworkType || !ep.SourceIP.Equal(net.ParseIP(m.SourceIP)) {
			return false
		}
		a = a || m.Lease == from
		b = b || m.Lease == to
	}
	return a && b
}

// PlanExternal allocates the entire directed graph transactionally from the
// same socket pool as ordinary parties. It only substitutes the two server IPs
// and the recipient's directed port; all other native endpoint fields survive.
// PeerEndpointExternal returns the same endpoint used by PlanExternal, without
// exposing an ordinary-party identity for a raid network generation.
func (r *Relay) PeerEndpointExternal(g *ExternalGroup, self party.Lease, actor uint16) (net.IP, uint16, bool) {
	if r == nil || g == nil {
		return nil, 0, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.routes[g]
	if s == nil || s.err != nil {
		return nil, 0, false
	}
	for _, member := range g.Members {
		if member.Lease.Actor != actor || !r.externalValidLocked(g, self, member.Lease) {
			continue
		}
		if !s.relay || r.nativeTCP != nil {
			return net.IP(member.Endpoint.IP[:]), member.Endpoint.Port, true
		}
		from := self
		if member.Lease == self {
			for _, peer := range g.Members {
				if peer.Lease != self {
					from = peer.Lease
					break
				}
			}
		}
		if leg := r.legs[key{g, from, member.Lease}]; leg != nil {
			return net.ParseIP(r.host).To4(), leg.port, true
		}
	}
	return nil, 0, false
}

func (r *Relay) PlanExternal(g *ExternalGroup, self party.Lease) ([]byte, error) {
	if r == nil || g == nil {
		return nil, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, fmt.Errorf("relay closed")
	}
	r.pruneLocked()
	if len(g.Members) < 2 || !r.externalValidLocked(g, self, self) {
		return nil, nil
	}
	members := make([]party.Lease, 0, len(g.Members))
	for _, m := range g.Members {
		members = append(members, m.Lease)
	}
	s := r.routeLocked(g, members)
	if s.err != nil {
		return nil, s.err
	}
	var ip [4]byte
	copy(ip[:], net.ParseIP(r.host).To4())
	rows := make([]protocol.PartyMemberEndpoint115, 0, len(g.Members)-1)
	for _, m := range g.Members {
		if m.Lease == self {
			continue
		}
		ep := m.Endpoint
		if s.relay && r.nativeTCP == nil {
			ep.IP, ep.SecondaryIP = ip, ip
			ep.Port = r.legs[key{g, self, m.Lease}].port
		}
		rows = append(rows, ep)
	}
	body, err := protocol.PartyMemberEndpoints115(rows)
	if err == nil {
		for _, peer := range s.members {
			if peer != self {
				s.published[key{g, self, peer}] = true
			}
		}
	}
	return body, err
}
