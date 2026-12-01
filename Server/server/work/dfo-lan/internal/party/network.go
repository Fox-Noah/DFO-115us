package party

// A detached snapshot for owner-side balance refresh after orphan recovery.
// It contains only live selected-role leases, never credentials or sockets.
func (h *Hub) ConnectedLeases() []Lease {
	h.mu.Lock()
	defer h.mu.Unlock()
	ms := make([]Lease, 0, len(h.online))
	for _, m := range h.online {
		ms = append(ms, m.lease)
	}
	return ms
}

// NetworkMembership returns the current party and its membership assignment
// token under Hub.mu. Tokens are nonzero and monotonically unique within this
// Hub, including rejoins with the same Lease and party ID. Notifications do not
// change them. A stale lease, absent party or missing assignment returns (0, 0).
// Queue consumers must compare both values again before authorizing IO.
func (h *Hub) NetworkMembership(l Lease) (partyID uint16, generation uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.valid(l) {
		return 0, 0
	}
	partyID = h.memberParty[l]
	p := h.parties[partyID]
	generation = h.membershipGeneration[l]
	if p == nil || generation == 0 {
		return 0, 0
	}
	if _, ok := p.Seat(l.Actor); !ok {
		return 0, 0
	}
	return partyID, generation
}

// A coherent membership snapshot, including selection generations. No socket
// operations run under Hub.mu. Network consumers must revalidate before IO.
func (h *Hub) NetworkGroup(l Lease) (*Party, []Lease) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.valid(l) {
		return nil, nil
	}
	p := h.parties[h.memberParty[l]]
	if p == nil {
		return nil, nil
	}
	peers := make([]Lease, 0, len(p.Members))
	for _, m := range p.Members {
		v, ok := h.online[actorKey{l.Context, m.WireID}]
		if !ok || h.memberParty[v.lease] != p.ID {
			return nil, nil
		}
		peers = append(peers, v.lease)
	}
	return snapshot(p), peers
}
func (h *Hub) NetworkChanged(l Lease) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.valid(l) {
		return
	}
	if p := h.parties[h.memberParty[l]]; p != nil {
		h.notifyParty(p)
	}
}
