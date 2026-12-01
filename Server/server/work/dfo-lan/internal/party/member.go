package party

import "fmt"

// Kick removes actor from the party led by leader. Only the authenticated leader
// may expel another member; the party keeps its id, settings and native seats.
func (h *Hub) Kick(leader Lease, actor uint16) (*Party, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.valid(leader) {
		return nil, fmt.Errorf("stale party session")
	}
	p := h.parties[h.memberParty[leader]]
	if p == nil || p.Leader != leader.Actor {
		return nil, fmt.Errorf("only the party leader can expel a member")
	}
	if p.Raid.Key != 0 {
		return nil, fmt.Errorf("raid party membership must use campaign ownership")
	}
	if actor == 0 || actor == 65535 || actor == leader.Actor {
		return nil, fmt.Errorf("invalid party expel target")
	}
	seat, ok := p.Seat(actor)
	if !ok {
		return nil, fmt.Errorf("target is not a party member")
	}
	p.Seats[seat] = 0
	for i, m := range p.Members {
		if m.WireID == actor {
			p.Members = append(p.Members[:i], p.Members[i+1:]...)
			break
		}
	}
	if target, ok := h.online[actorKey{leader.Context, actor}]; ok {
		h.setMembership(target.lease, 0)
		delete(h.accepted, target.lease)
		h.notify(target.lease)
		for id, v := range h.invites {
			if v.from == target.lease || v.to == target.lease {
				delete(h.invites, id)
			}
		}
	}
	h.notifyParty(p)
	h.notifyDirectory(leader.Context)
	return snapshot(p), nil
}

// TransferLeader hands the party to another seated member. Seats and admission
// order stay put: the roster's leader index is what moves.
func (h *Hub) TransferLeader(leader Lease, actor uint16) (*Party, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.valid(leader) {
		return nil, fmt.Errorf("stale party session")
	}
	p := h.parties[h.memberParty[leader]]
	if p == nil || p.Leader != leader.Actor {
		return nil, fmt.Errorf("only the party leader can appoint a leader")
	}
	if p.Raid.Key != 0 {
		return nil, fmt.Errorf("raid party leadership must use campaign ownership")
	}
	if actor == 0 || actor == 65535 || actor == leader.Actor {
		return nil, fmt.Errorf("invalid party leader target")
	}
	if _, ok := p.Seat(actor); !ok {
		return nil, fmt.Errorf("target is not a party member")
	}
	p.Leader = actor
	h.notifyParty(p)
	h.notifyDirectory(leader.Context)
	return snapshot(p), nil
}
