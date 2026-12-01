package partyudp

import (
	"dfolan/internal/game/protocol"
	"dfolan/internal/party"
	"fmt"
	"time"
)

// Receipt accepts authenticated native CMD2116 masks 1/2 in DIRECT mode,
// where the server cannot observe peer traffic. In RELAY mode a fresh receipt
// additionally requires actual reverse forwarding; old direct receipts are cleared.
//
// mask 的两位各是一条候选地址的「已连上」回执（私网/公网）。两位都认：
// 重选角色后再加入时，客户端会带着上一支队伍的旧端点行走一轮测试，只报
// 仍然有效的那一位（实机 2026-11-06 17:12：同一支队伍里乙重选角色后加入，
// 乙只报 1、甲只报 2，旧逻辑只认 2 ⇒ 乙永远等不到 N2372，面板一直 Connecting）。
func (r *Relay) Receipt(self party.Lease, seat uint16, mask uint32) error {
	if r == nil {
		return fmt.Errorf("relay unavailable")
	}
	r.mu.Lock()
	p, peers := r.hub.NetworkGroup(self)
	var target party.Lease
	if p != nil && int(seat) < len(p.Seats) {
		for _, peer := range peers {
			if peer.Actor == p.Seats[seat] {
				target = peer
				break
			}
		}
	}
	if r.closed || target.Generation == 0 || target == self || mask == 0 || mask&^uint32(3) != 0 {
		r.mu.Unlock()
		return fmt.Errorf("stale/foreign connection receipt")
	}
	k := key{p.ID, self, target}
	s := r.routes[p.ID]
	if s != nil && !r.routeMatchesLocked(p.ID, s, peers) {
		r.mu.Unlock()
		return fmt.Errorf("stale connection route")
	}
	if s != nil && (!s.relay || r.nativeTCP != nil) {
		s.receipts[k] |= byte(mask)
		s.checking[self] = true
		s.settleDirect(p.ID)
		r.mu.Unlock()
		r.hub.NetworkChanged(self)
		return nil
	}
	l := r.legs[k]
	reverse := r.legs[key{p.ID, target, self}]
	if l == nil || reverse == nil {
		r.mu.Unlock()
		return fmt.Errorf("connection receipt before endpoint graph")
	}
	if reverse.forwarded == 0 {
		r.mu.Unlock()
		return fmt.Errorf("connection receipt lacks UDP forwarding evidence")
	}
	changed := !l.receipted
	l.receipted = true
	r.mu.Unlock()
	if changed {
		r.hub.NetworkChanged(self)
	}
	return nil
}

// directUsable 判断「本成员经这条腿到 peer」能不能宣布直连可用。
//
// 第一证据是本成员的 CMD2116 回执（mask 任一位）。但 N11 发给客户端的是
// **服务端中继端口**，所以本成员只要有报文到达中继（received>0），它就真的
// 拨通了端点表里那一格——与回执等价；对端报文则必须确实被写回给本成员
// （reverse.forwarded>0）。客户端不回报检查结果时靠这两格中继计量宣布，
// 否则它会一直停在 Connecting（实机 2026-11-06 18:22：重选角色加入后
// 客户端连一帧 stage1 CMD2116 都不发，双向 UDP 其实一直在转发）。
func directUsable(l, reverse *leg) bool {
	if l == nil || reverse == nil || reverse.forwarded == 0 {
		return false
	}
	return l.receipted || l.received > 0
}

func (r *Relay) usableLocked(k key) bool {
	if s := r.routes[k.room]; s != nil && !s.relay {
		return s.receipts[k] != 0
	}
	return directUsable(r.legs[k], r.legs[key{k.room, k.to, k.from}])
}

type Coordination struct {
	Updates [][]byte
	Final   []byte
	// Ready means the entire directed mesh, not just this recipient, is usable.
	Ready bool
}

// Coordination 返回该成员此刻应写出的 N2372 逐座位更新，以及（仅当整队 P2P 网格
// 已全部实证连通时）N2373 终态。没有证据的座位一律不写。
//
// 以 NB139 参考实现为准：N2373（final）是「全队都已连通」的终态信号，只在该成员
// 视角下每一条有序腿都已被 CMD2116 回执证实（receipted）且反向确有报文经中继转发
// （reverse.forwarded>0）时才下发——即「最后发」，而不是「连接前的提前放行」。
// 过早下发 N2373 正是 12s/Connecting 死锁的根因：其客户端读者 sub_14665A830 会把
// 座位 state 写回 0/3，把 AddConnection（N9 名册）已 seed 的 4 清零，锁死 kind=4
// 握手（见 docs/protocol/party-p2p-rootcause-final-20261110.md）。
//
// N2372（update）则按每条已可用的腿（directUsable：收到过对端报文或客户端已回执）
// 立即逐条宣布，使面板尽早走到每座可用；终态汇总交给 N2373 在最后统一收口。
func (r *Relay) Coordination(self party.Lease) (Coordination, error) {
	var out Coordination
	if r == nil {
		return out, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	p, peers := r.hub.NetworkGroup(self)
	if r.closed || p == nil || len(peers) < 2 {
		return out, nil
	}
	selfSlot := -1
	var present [4]bool
	for _, a := range peers {
		i, ok := p.Seat(a.Actor)
		if !ok {
			return out, fmt.Errorf("network member has no native seat")
		}
		present[i] = true
		if a == self {
			selfSlot = i
		}
	}
	if selfSlot < 0 {
		return out, fmt.Errorf("self is not inside its own network group")
	}
	if r.nativeTCP != nil {
		if s := r.routes[p.ID]; !r.routeMatchesLocked(p.ID, s, peers) {
			return out, nil
		}
		var seats [8]party.Lease
		for _, peer := range peers {
			i, _ := p.Seat(peer.Actor)
			seats[i] = peer
		}
		return r.nativeCoordinationLocked(p.ID, self, selfSlot, seats)
	}
	var paths [4]byte
	// N2372：逐腿可用即宣布（relay 收到过对端报文或客户端已回执）。
	for _, peer := range peers {
		if peer == self {
			continue
		}
		if r.usableLocked(key{p.ID, self, peer}) {
			i, ok := p.Seat(peer.Actor)
			if !ok {
				return out, fmt.Errorf("network peer has no native seat")
			}
			paths[i] = 2
			if s := r.routes[p.ID]; s != nil && !s.relay {
				paths[i] = s.receipts[key{p.ID, self, peer}]
			}
			body, err := protocol.PartyConnectionUpdate115(uint16(i), paths[i])
			if err != nil {
				return out, err
			}
			out.Updates = append(out.Updates, body)
		}
	}
	// N2373：仅当整队网格全部实证连通（每条有序腿都 receipted 且反向 forwarded>0）。
	// 这一条件只在客户端把各自 CMD2116 回执回报、且中继确已双向转发时才为真，
	// 因此 N2373 一定晚于所有 N2372 到达——座位早已被 AddConnection 建好，
	// 随后即使读者把它暂时写回 0/3，活着的 UDP 流量也会立刻重建，不会再锁死握手。
	complete := true
	for _, a := range peers {
		for _, b := range peers {
			if a == b {
				continue
			}
			l := r.legs[key{p.ID, a, b}]
			reverse := r.legs[key{p.ID, b, a}]
			s := r.routes[p.ID]
			if s != nil && !s.relay {
				if s.receipts[key{p.ID, a, b}] == 0 {
					complete = false
				}
			} else if l == nil || reverse == nil || !l.receipted || reverse.forwarded == 0 {
				complete = false
			}
		}
	}
	if complete {
		final, err := protocol.PartyConnectionFinalSeats115(present, selfSlot, paths)
		if err != nil {
			return out, err
		}
		out.Final = final
		out.Ready = true
	}
	return out, nil
}

func (r *Relay) notifyNativeOrdinaryLocked(room any, s *routeState) {
	id, ordinary := room.(uint16)
	if r.nativeTCP == nil || !ordinary || len(s.members) < 2 {
		return
	}
	p, peers := r.hub.NetworkGroup(s.members[0])
	if p == nil || p.ID != id || !r.routeMatchesLocked(room, s, peers) {
		return
	}
	var seats [8]party.Lease
	for _, member := range peers {
		seat, ok := p.Seat(member.Actor)
		if !ok {
			return
		}
		seats[seat] = member
	}
	if s.nativeFinal == nil {
		s.nativeFinal = make(map[party.Lease]string)
	}
	changed := false
	for seat, member := range seats {
		if member.Generation == 0 {
			continue
		}
		c, err := r.nativeCoordinationLocked(room, member, seat, seats)
		if err != nil {
			continue
		}
		final := string(c.Final)
		if s.nativeFinal[member] != final {
			s.nativeFinal[member] = final
			changed = true
		}
	}
	if changed {
		r.hub.NetworkChanged(s.members[0])
	}
}

// BeginCheck records an authenticated CMD2116 stage0 for the current ordinary
// group. It never creates a route: callers publish Plan before starting checks.
func (r *Relay) BeginCheck(self party.Lease) error {
	if r == nil {
		return fmt.Errorf("relay unavailable")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	p, peers := r.hub.NetworkGroup(self)
	if r.closed || p == nil || len(peers) < 2 || !r.hub.IsCurrent(self) {
		return fmt.Errorf("stale connection check")
	}
	s := r.routes[p.ID]
	if !r.routeMatchesLocked(p.ID, s, peers) {
		return fmt.Errorf("connection check before endpoint graph")
	}
	s.checking[self] = true
	return nil
}

// BeginCheckExternal is the external-generation counterpart of BeginCheck.
// Registry locks must be released before calling it, as with PlanExternal.
func (r *Relay) BeginCheckExternal(g *ExternalGroup, self party.Lease) error {
	if r == nil {
		return fmt.Errorf("relay unavailable")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || !r.externalValidLocked(g, self, self) || r.routes[g] == nil {
		return fmt.Errorf("stale external connection check")
	}
	r.routes[g].checking[self] = true
	return nil
}

// nativeFallbackLocked deliberately checks transport registration last. Neither
// a connected TCP socket nor elapsed time proves that peer setup has started.
func (r *Relay) nativeFallbackLocked(k key, s *routeState) bool {
	if r.nativeTCP == nil || s == nil || time.Now().Before(s.deadline) ||
		!s.published[k] || !s.published[key{k.room, k.to, k.from}] ||
		!s.checking[k.from] || !s.checking[k.to] {
		return false
	}
	a, aOK := r.endpoints[k.from]
	b, bOK := r.endpoints[k.to]
	return aOK && bOK && r.nativeTCP.Registered(a.Key) && r.nativeTCP.Registered(b.Key)
}

// nativeCoordinationLocked also serves external UDP groups. The caller has
// authenticated the immutable generation and validated the absolute seat map.
func (r *Relay) nativeCoordinationLocked(room any, self party.Lease, selfSeat int, seats [8]party.Lease) (Coordination, error) {
	var out Coordination
	s := r.routes[room]
	if s == nil {
		return out, nil
	}
	var present [8]bool
	var paths [8]byte
	var relaySeatMask byte
	complete := true
	for i, a := range seats {
		if a.Generation == 0 {
			continue
		}
		present[i] = true
		for j, b := range seats {
			if b.Generation == 0 || a == b {
				continue
			}
			k := key{room, a, b}
			var direct byte
			if r.nativeTCP != nil || !s.relay {
				direct = s.receipts[k]
			} else if r.usableLocked(k) {
				direct = 2
			}
			fallback := direct == 0 && r.nativeFallbackLocked(k, s)
			ready := direct != 0 || fallback
			if r.nativeTCP == nil && s.relay {
				l, reverse := r.legs[k], r.legs[key{room, b, a}]
				ready = l != nil && reverse != nil && l.receipted && reverse.forwarded > 0
			}
			complete = complete && ready
			if a != self {
				continue
			}
			paths[j] = direct
			if fallback {
				relaySeatMask |= 1<<selfSeat | 1<<j
			}
			if direct != 0 {
				body, err := protocol.PartyConnectionUpdate115(uint16(j), direct)
				if err != nil {
					return out, err
				}
				out.Updates = append(out.Updates, body)
			}
		}
	}
	if complete {
		body, err := protocol.PartyConnectionRoutes115(present, selfSeat, paths, relaySeatMask)
		if err != nil {
			return out, err
		}
		out.Final, out.Ready = body, true
	}
	return out, nil
}

// CoordinationExternal takes absolute native seats, including self. Every
// nonempty seat must name exactly one immutable group member. No registry-owned
// report map is retained or modified; submit direct reports via ReceiptExternal.
// Ready/Final describe the whole mesh. Call outside the registry lock.
func (r *Relay) CoordinationExternal(g *ExternalGroup, self party.Lease, selfSeat int, seats [8]party.Lease) (Coordination, error) {
	var out Coordination
	if r == nil || g == nil {
		return out, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || !r.externalValidLocked(g, self, self) {
		return out, fmt.Errorf("stale external coordination")
	}
	if selfSeat < 0 || selfSeat >= len(seats) || seats[selfSeat] != self {
		return out, fmt.Errorf("invalid external self seat")
	}
	seen := map[party.Lease]bool{}
	for _, member := range seats {
		if member.Generation == 0 {
			continue
		}
		if seen[member] || !r.externalValidLocked(g, self, member) {
			return out, fmt.Errorf("invalid external seat member")
		}
		seen[member] = true
	}
	if len(seen) != len(g.Members) {
		return out, fmt.Errorf("incomplete external seat map")
	}
	return r.nativeCoordinationLocked(g, self, selfSeat, seats)
}

// DirectUsable 报告本成员到队内所有对端的直连是否已由中继实证可用。
//
// 仅作只读查询用：Coordination 现在用「整队 complete（每条有序腿都 receipted 且
// 反向 forwarded>0）」来决定是否下发 N2373 终态，不再依赖本方法的队长/队员语义。
// 本方法回答的仍是「本成员是否被中继证明直连可用」，供其它需要该结论的调用点使用。
func (r *Relay) DirectUsable(self party.Lease) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return false
	}
	p, peers := r.hub.NetworkGroup(self)
	if p == nil || len(peers) < 2 {
		return false
	}
	for _, peer := range peers {
		if peer == self {
			continue
		}
		if !r.usableLocked(key{p.ID, self, peer}) {
			return false
		}
	}
	return true
}
