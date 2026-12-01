package partyudp

import (
	"bytes"
	"dfolan/internal/game/protocol"
	"dfolan/internal/party"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

// relayFallbackPlan explicitly expires the server-policy attempt before relay IO.
func relayFallbackPlan(t *testing.T, r *Relay, self party.Lease) ([]byte, error) {
	t.Helper()
	r.Plan(self)
	r.mu.Lock()
	p, _ := r.hub.NetworkGroup(self)
	if p != nil {
		if s := r.routes[p.ID]; s != nil {
			s.deadline = time.Now().Add(-time.Second)
		}
	}
	r.mu.Unlock()
	return r.Plan(self)
}

// 两个成员各绑一个本机 UDP 套接字，按 CMD2 的形状上报端点；服务端按
// NOTI11 给每个成员一张表，双方把包发到表里的中继端口即可互相收到。
func TestDirectCoordinationPreservesCandidatePaths(t *testing.T) {
	for _, size := range []int{2, 4} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, size)
			if _, err := r.Plan(members[0]); err != nil {
				t.Fatal(err)
			}
			for i, self := range members {
				for j, peer := range members {
					if i == j {
						continue
					}
					seat, _ := relaySeat(t, r.hub, self, peer.Actor)
					mask := uint32(1 + (i*2+j)%3)
					if err := r.Receipt(self, seat, mask); err != nil {
						t.Fatal(err)
					}
				}
			}
			for i, self := range members {
				coord, err := r.Coordination(self)
				if err != nil || len(coord.Final) != 17 || len(coord.Updates) != size-1 {
					t.Fatalf("coordination: %+v %v", coord, err)
				}
				for j, peer := range members {
					if i == j {
						continue
					}
					seat, _ := relaySeat(t, r.hub, self, peer.Actor)
					want := byte(1 + (i*2+j)%3)
					if coord.Final[1+2*int(seat)] != want || coord.Final[2+2*int(seat)] != 1 {
						t.Fatalf("self %d peer %d final=%x want paths=%d", i, j, coord.Final, want)
					}
					found := false
					for _, update := range coord.Updates {
						if binary.LittleEndian.Uint16(update) == seat {
							found = true
							if update[2] != want {
								t.Fatalf("update=%x want paths=%d", update, want)
							}
						}
					}
					if !found {
						t.Fatalf("missing update for seat %d", seat)
					}
				}
			}
			seat, _ := relaySeat(t, r.hub, members[0], members[1].Actor)
			for _, mask := range []uint32{1, 2, 1} {
				if err := r.Receipt(members[0], seat, mask); err != nil {
					t.Fatal(err)
				}
			}
			coord, err := r.Coordination(members[0])
			if err != nil || coord.Final[1+2*int(seat)] != 3 {
				t.Fatalf("candidate receipts did not accumulate: %x %v", coord.Final, err)
			}
		})
	}
}

func TestDirectAttemptReceiptsAndTimeout(t *testing.T) {
	for _, receipts := range []int{0, 1, 2} {
		t.Run(fmt.Sprint(receipts), func(t *testing.T) {
			r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 2)
			a, b := members[0], members[1]
			body, err := r.Plan(a)
			if err != nil || len(r.legs) != 0 || peerRowPort(t, body, b.Actor) != r.endpoints[b].Report.Port {
				t.Fatalf("direct plan %x %v", body, err)
			}
			ip, port, ok := r.PeerEndpoint(a, b.Actor)
			if !ok || !ip.Equal(net.IPv4(10, 99, 88, 77)) || port != r.endpoints[b].Report.Port {
				t.Fatal("op26 did not use reported endpoint")
			}
			for i := 0; i < receipts; i++ {
				seat, _ := relaySeat(t, r.hub, members[i], members[1-i].Actor)
				if err := r.Receipt(members[i], seat, uint32(i+1)); err != nil {
					t.Fatal(err)
				}
			}
			p, _ := r.hub.NetworkGroup(a)
			r.mu.Lock()
			r.routes[p.ID].deadline = time.Now().Add(-time.Second)
			r.mu.Unlock()
			r.Prune()
			coord, _ := r.Coordination(a)
			if receipts == 2 {
				r.ResetReceipts(a)
				r.Prune() // Later scene receipt resets must not undo settled DIRECT.
				if r.routes[p.ID].relay {
					t.Fatal("settled direct flapped on scene reset")
				}
				if len(r.legs) != 0 || coord.Final == nil || r.ConsumeTransition(a) {
					t.Fatal("native direct success required server data or fell back")
				}
			} else {
				if len(r.legs) != 2 || coord.Final != nil || len(coord.Updates) != 0 || !r.ConsumeTransition(a) || r.ConsumeTransition(a) {
					t.Fatal("fallback did not reset receipts exactly once")
				}
				seat, _ := relaySeat(t, r.hub, a, b.Actor)
				if r.Receipt(a, seat, 1) == nil {
					t.Fatal("old direct receipt completed relay without data")
				}
			}
			r.Detach(b)
			if _, err := r.Plan(a); err != nil || len(r.legs) != 0 || r.routes[p.ID].relay {
				t.Fatal("rejoin did not restart DIRECT")
			}
		})
	}
}

func TestRelayPlansEndpointsAndForwardsBothWays(t *testing.T) {
	hub := party.NewHub()
	a, err := hub.Bind([2]byte{1, 7}, 901, 1901, "甲")
	if err != nil {
		t.Fatal(err)
	}
	b, err := hub.Bind([2]byte{1, 7}, 902, 1902, "乙")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = hub.CreateOrdinary(a, party.Settings{Title: "队", Capacity: 4, Variant: 0}, false); err != nil {
		t.Fatal(err)
	}
	id, err := hub.Invite(a, b, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = hub.Respond(b, id, true, time.Now()); err != nil {
		t.Fatal(err)
	}

	sa, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sa.Close()
	sb, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sb.Close()

	relay := New(hub, "127.0.0.1")
	defer relay.Close()
	loop := [4]byte{127, 0, 0, 1}
	if err = relay.Register(a, protocol.ClientUDPEndpoint115{NetworkType: 5, IP: loop, SecondaryIP: loop, Port: uint16(sa.LocalAddr().(*net.UDPAddr).Port), MTU: 512}, 0x0A0A0A0A); err != nil {
		t.Fatal(err)
	}
	// 只有一个端点时还不能发 NOTI11。
	if body, e := relayFallbackPlan(t, relay, a); e != nil || body != nil {
		t.Fatalf("incomplete endpoint table published: %x %v", body, e)
	}
	if err = relay.Register(b, protocol.ClientUDPEndpoint115{NetworkType: 5, IP: loop, SecondaryIP: loop, Port: uint16(sb.LocalAddr().(*net.UDPAddr).Port), MTU: 512}, 0x0B0B0B0B); err != nil {
		t.Fatal(err)
	}

	planA, err := relayFallbackPlan(t, relay, a)
	if err != nil || planA == nil {
		t.Fatalf("plan A: %x %v", planA, err)
	}
	// 表里只有队友：A 的正文只有一行，端口是服务端给 A→B 分配的中继口。
	peerPort := peerRowPort(t, planA, b.Actor)
	if peerPort == 0 {
		t.Fatalf("peer relay port=%d", peerPort)
	}
	planB, err := relayFallbackPlan(t, relay, b)
	if err != nil || planB == nil {
		t.Fatal("plan B missing")
	}
	relayBA := peerRowPort(t, planB, a.Actor)
	if relayBA == 0 {
		t.Fatal("plan B has no peer row")
	}

	// A 先发，B 还没学到时先缓存；B 一发，两个方向都通。
	if _, err = sa.WriteToUDP([]byte("from-a"), &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(peerPort)}); err != nil {
		t.Fatal(err)
	}
	if _, err = sb.WriteToUDP([]byte("from-b"), &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(relayBA)}); err != nil {
		t.Fatal(err)
	}
	if got := readUDP(t, sb); string(got) != "from-a" {
		t.Fatalf("B received %q", got)
	}
	if got := readUDP(t, sa); string(got) != "from-b" {
		t.Fatalf("A received %q", got)
	}

	// 还没收到任何 CMD2116 回执：双向报文已经足够触发 N2372（逐腿可用）。
	// 但 N2373（终态）只在「整队网格全部 receipted 且反向转发证明」的 complete 状态
	// 下才下发；此刻还无人回执，故 Final 必须为 nil——它一定晚于所有 N2372 到达，
	// 不会再于座位被 AddConnection 建好之前清零 state 锁死握手。
	if early, e := relay.Coordination(a); e != nil || len(early.Updates) != 1 || early.Final != nil {
		t.Fatalf("relay traffic must announce via N2372 and suppress N2373 once established: %x %x %v", early.Updates, early.Final, e)
	}

	// 对端报文已实际转发 ⇒ A 对 B 的公共回执有效，N2372 才能宣布。
	seat, ok := relaySeat(t, hub, a, b.Actor)
	if !ok {
		t.Fatal("seat missing")
	}
	if err = relay.Receipt(a, seat, 2); err != nil {
		t.Fatal(err)
	}
	coord, err := relay.Coordination(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(coord.Updates) != 1 || len(coord.Updates[0]) != 6 || binary.LittleEndian.Uint16(coord.Updates[0]) != seat || coord.Updates[0][2] != 2 {
		t.Fatalf("connection update: %x", coord.Updates)
	}
	// 本成员自己的腿已齐（自己的回执 + 对端报文确实转发到本成员），N2372 已宣布
	// 该座位可用；但 N2373 终态一旦下发会把客户端座位 state 清零（实机 12s 死锁根因），
	// 故直连实证后必须压住，绝不能再发。
	if coord.Final != nil {
		t.Fatal("N2373 must be suppressed once the leg is established (would reset client seat state to 0)")
	}
}

// mask 的两位各是一条候选地址的「已连上」回执。重选角色后再加入时，客户端
// 会拿上一支队伍的旧端点行走一轮测试，只报仍然有效的那一位（实机 2026-11-06
// 17:12：甲只报 2、乙只报 1）。任何一位加上真实转发都足以宣布直连可用；
// 只认 2 会让乙永远收不到 N2372/N2373，面板停在 Connecting。
func TestRelayReceiptAcceptsEitherCandidateMask(t *testing.T) {
	hub := party.NewHub()
	a, err := hub.Bind([2]byte{1, 7}, 901, 1901, "甲")
	if err != nil {
		t.Fatal(err)
	}
	b, err := hub.Bind([2]byte{1, 7}, 902, 1902, "乙")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = hub.CreateOrdinary(a, party.Settings{Title: "队", Capacity: 4, Variant: 0}, false); err != nil {
		t.Fatal(err)
	}
	invite, err := hub.Invite(a, b, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = hub.Respond(b, invite, true, time.Now()); err != nil {
		t.Fatal(err)
	}

	sa, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sa.Close()
	sb, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sb.Close()

	relay := New(hub, "127.0.0.1")
	defer relay.Close()
	loop := [4]byte{127, 0, 0, 1}
	if err = relay.Register(a, protocol.ClientUDPEndpoint115{NetworkType: 5, IP: loop, SecondaryIP: loop, Port: uint16(sa.LocalAddr().(*net.UDPAddr).Port), MTU: 512}, 0x0A0A0A0A); err != nil {
		t.Fatal(err)
	}
	if err = relay.Register(b, protocol.ClientUDPEndpoint115{NetworkType: 5, IP: loop, SecondaryIP: loop, Port: uint16(sb.LocalAddr().(*net.UDPAddr).Port), MTU: 512}, 0x0B0B0B0B); err != nil {
		t.Fatal(err)
	}
	planA, err := relayFallbackPlan(t, relay, a)
	if err != nil || planA == nil {
		t.Fatalf("plan A: %x %v", planA, err)
	}
	planB, err := relayFallbackPlan(t, relay, b)
	if err != nil || planB == nil {
		t.Fatalf("plan B: %x %v", planB, err)
	}
	if _, err = sa.WriteToUDP([]byte("from-a"), &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(peerRowPort(t, planA, b.Actor))}); err != nil {
		t.Fatal(err)
	}
	if _, err = sb.WriteToUDP([]byte("from-b"), &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(peerRowPort(t, planB, a.Actor))}); err != nil {
		t.Fatal(err)
	}
	readUDP(t, sb)
	readUDP(t, sa)

	seatB, ok := relaySeat(t, hub, a, b.Actor)
	if !ok {
		t.Fatal("seat missing")
	}
	if err = relay.Receipt(a, seatB, 1); err != nil {
		t.Fatalf("private-candidate receipt rejected: %v", err)
	}
	coord, err := relay.Coordination(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(coord.Updates) != 1 || coord.Final != nil {
		t.Fatalf("one-way receipt announces via N2372; N2373 must stay suppressed: %x final=%x", coord.Updates, coord.Final)
	}

	seatA, ok := relaySeat(t, hub, b, a.Actor)
	if !ok {
		t.Fatal("seat missing")
	}
	if err = relay.Receipt(b, seatA, 1); err != nil {
		t.Fatalf("reverse private-candidate receipt rejected: %v", err)
	}
	coord, err = relay.Coordination(b)
	if err != nil {
		t.Fatal(err)
	}
	// 两边都已回执（哪怕只是私有候选 mask=1）：整队网格 complete → N2373（终态）应发出，
	// 作为「全队已连通」的收口帧。这与 NB139 参考实现一致：Final 只在完全连通时下发。
	if len(coord.Updates) != 1 || coord.Final == nil {
		t.Fatalf("reverse member announces via N2372 and, once whole mesh is receipted, N2373 must fire: %x final=%x", coord.Updates, coord.Final)
	}
}

// 离开再回到**同一支队伍**时，旧通道会被 Prune 摘掉；重新名册发布必须能
// 按仍然有效的 CMD2 端点图重新分配中继口。否则回执会报 "connection receipt
// before endpoint graph"，客户端就停在 Connecting（实机 2026-11-06 06:02：
// 第二、三次进队，CMD2116 全被这样拒绝）。
func TestRelayReplansAndKeepsEndpointsAfterMemberRejoins(t *testing.T) {
	hub := party.NewHub()
	a, err := hub.Bind([2]byte{1, 7}, 901, 1901, "甲")
	if err != nil {
		t.Fatal(err)
	}
	b, err := hub.Bind([2]byte{1, 7}, 902, 1902, "乙")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = hub.CreateOrdinary(a, party.Settings{Title: "队", Capacity: 4, Variant: 0}, false); err != nil {
		t.Fatal(err)
	}
	invite, err := hub.Invite(a, b, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = hub.Respond(b, invite, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	relay := New(hub, "127.0.0.1")
	defer relay.Close()
	loop := [4]byte{127, 0, 0, 1}
	if err = relay.Register(a, protocol.ClientUDPEndpoint115{NetworkType: 5, IP: loop, SecondaryIP: loop, Port: 40101, MTU: 512}, 0x0A0A0A0A); err != nil {
		t.Fatal(err)
	}
	if err = relay.Register(b, protocol.ClientUDPEndpoint115{NetworkType: 5, IP: loop, SecondaryIP: loop, Port: 40102, MTU: 512}, 0x0B0B0B0B); err != nil {
		t.Fatal(err)
	}
	if body, e := relayFallbackPlan(t, relay, a); e != nil || body == nil {
		t.Fatalf("initial plan: %x %v", body, e)
	}

	relay.mu.Lock()
	for k := range relay.legs {
		relay.lastFirstForward[k] = time.Now()
	}
	relay.mu.Unlock()

	// 乙离队：队伍还剩甲，旧的一对通道失效并被定时清理摘掉。
	if _, _, err = hub.Leave(b); err != nil {
		t.Fatal(err)
	}
	relay.Prune()
	relay.mu.Lock()
	legs, throttles := len(relay.legs), len(relay.lastFirstForward)
	relay.mu.Unlock()
	if legs != 0 || throttles != 0 {
		t.Fatalf("pruned legs must release forward throttles: legs=%d throttles=%d", legs, throttles)
	}

	// 乙重新进队（同一支队伍，租约不变），不发新的 CMD2。
	invite, err = hub.Invite(a, b, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = hub.Respond(b, invite, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	body, err := relayFallbackPlan(t, relay, a)
	if err != nil || body == nil {
		t.Fatalf("rejoin must replan from the surviving CMD2 endpoint: %x %v", body, err)
	}
	if port := peerRowPort(t, body, b.Actor); port == 0 {
		t.Fatal("rejoin table has no peer relay port")
	}
}

func TestRelayMultiMemberPlanAndFinalRequiresEveryLeg(t *testing.T) {
	for _, size := range []int{3, 4} {
		t.Run(string(rune('0'+size))+"-members", func(t *testing.T) {
			hub := party.NewHub()
			members := make([]party.Lease, size)
			for i := range members {
				l, err := hub.Bind([2]byte{1, 7}, uint16(901+i), int64(1901+i), "member")
				if err != nil {
					t.Fatal(err)
				}
				members[i] = l
			}
			if _, err := hub.CreateOrdinary(members[0], party.Settings{Title: "mesh", Capacity: 4}, false); err != nil {
				t.Fatal(err)
			}
			for _, member := range members[1:] {
				invite, err := hub.Invite(members[0], member, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				if _, err := hub.Respond(member, invite, true, time.Now()); err != nil {
					t.Fatal(err)
				}
			}
			relay := New(hub, "127.0.0.1")
			defer relay.Close()
			loop := [4]byte{127, 0, 0, 1}
			for i, member := range members {
				if err := relay.Register(member, protocol.ClientUDPEndpoint115{IP: loop, SecondaryIP: loop, Port: uint16(40101 + i), MTU: 512}, uint32(i+1)); err != nil {
					t.Fatal(err)
				}
			}
			p, _ := hub.Of(members[0])
			for _, self := range members {
				body, err := relayFallbackPlan(t, relay, self)
				if err != nil || len(body) != 1+22*(size-1) || int(body[0]) != size-1 {
					t.Fatalf("plan for %d: %x %v", self.Actor, body, err)
				}
				relay.mu.Lock()
				if got := len(relay.legs); got != size*(size-1) {
					relay.mu.Unlock()
					t.Fatalf("Plan must allocate complete directed graph: legs=%d want=%d", got, size*(size-1))
				}
				seen := map[uint16]bool{}
				for row := body[1:]; len(row) > 0; row = row[22:] {
					actor := binary.LittleEndian.Uint16(row)
					var target party.Lease
					for _, member := range members {
						if member.Actor == actor {
							target = member
						}
					}
					l := relay.legs[key{p.ID, self, target}]
					if actor == self.Actor || seen[actor] || l == nil || binary.BigEndian.Uint16(row[10:]) != l.port {
						relay.mu.Unlock()
						t.Fatalf("invalid peer row for %d: %x", self.Actor, row[:22])
					}
					seen[actor] = true
				}
				relay.mu.Unlock()
			}
			// Seed coordination evidence only; this test does not replace UDP/authentication tests.
			relay.mu.Lock()
			for _, l := range relay.legs {
				l.receipted, l.received, l.forwarded = true, 1, 1
			}
			relay.mu.Unlock()
			checkFinal := func(want bool) {
				t.Helper()
				for _, member := range members {
					coord, err := relay.Coordination(member)
					if err != nil || (coord.Final != nil) != want {
						t.Fatalf("actor=%d Final=%x want present=%v error=%v", member.Actor, coord.Final, want, err)
					}
				}
			}
			checkFinal(true)
			// A missing receipt, forwarding proof, or leg anywhere blocks Final for everyone.
			for k, l := range relay.legs {
				relay.mu.Lock()
				l.receipted = false
				relay.mu.Unlock()
				checkFinal(false)
				relay.mu.Lock()
				l.receipted, l.forwarded = true, 0
				relay.mu.Unlock()
				checkFinal(false)
				relay.mu.Lock()
				l.forwarded = 1
				delete(relay.legs, k)
				relay.mu.Unlock()
				checkFinal(false)
				relay.mu.Lock()
				relay.legs[k] = l
				relay.mu.Unlock()
			}
			checkFinal(true)
		})
	}
}

func TestRelayDetachFastRejoinDiscardsOnlyLeaseLegs(t *testing.T) {
	hub := party.NewHub()
	members := make([]party.Lease, 3)
	for i := range members {
		l, err := hub.Bind([2]byte{1, 7}, uint16(901+i), int64(1901+i), "member")
		if err != nil {
			t.Fatal(err)
		}
		members[i] = l
	}
	a, b := members[0], members[1]
	if _, err := hub.CreateOrdinary(a, party.Settings{Title: "detach", Capacity: 4}, false); err != nil {
		t.Fatal(err)
	}
	join := func(l party.Lease) {
		t.Helper()
		invite, err := hub.Invite(a, l, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = hub.Respond(l, invite, true, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	join(b)
	join(members[2])
	relay := New(hub, "127.0.0.1")
	defer relay.Close()
	loop := [4]byte{127, 0, 0, 1}
	for i, member := range members {
		if err := relay.Register(member, protocol.ClientUDPEndpoint115{IP: loop, SecondaryIP: loop, Port: uint16(40101 + i), MTU: 512}, uint32(i+1)); err != nil {
			t.Fatal(err)
		}
	}
	if body, err := relayFallbackPlan(t, relay, a); err != nil || body == nil {
		t.Fatalf("initial plan: %x %v", body, err)
	}
	old := map[key]*leg{}
	relay.mu.Lock()
	for k, l := range relay.legs {
		old[k] = l
		l.learned = &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 41000 + int(k.from.Actor)}
		l.pending = []pending{{body: []byte("old-handshake"), at: time.Now()}}
		l.receipted, l.received, l.forwarded = true, 1, 1
		relay.lastFirstForward[k] = time.Now()
	}
	endpoint := relay.endpoints[b]
	// Keep the periodic Prune out of the leave/rejoin gap: the same room and leases
	// become valid again before it can see the departure. Detach must work without it.
	if _, _, err := hub.Leave(b); err != nil {
		relay.mu.Unlock()
		t.Fatal(err)
	}
	join(b)
	relay.mu.Unlock()

	relay.Detach(b)
	relay.Detach(b) // Idempotent; must not disturb the two surviving A↔C legs.
	relay.mu.Lock()
	if len(relay.legs) != 0 || len(relay.lastFirstForward) != 0 || len(relay.endpoints) != 3 || relay.endpoints[b].Key != endpoint.Key || relay.endpoints[b].Report.Port != endpoint.Report.Port {
		t.Errorf("detach lost endpoints or kept stale legs: legs=%d throttles=%d endpoints=%d", len(relay.legs), len(relay.lastFirstForward), len(relay.endpoints))
	}
	for k, l := range old {
		if k.from == b || k.to == b {
			if relay.legs[k] != nil {
				t.Errorf("stale leg survived: %+v", k)
			}
			if _, err := l.conn.WriteToUDP([]byte("closed"), l.learned); err == nil {
				t.Errorf("detached socket still open: %+v", k)
			}
		} else if relay.legs[k] != nil {
			t.Errorf("group generation retained old leg: %+v", k)
		}
	}
	relay.mu.Unlock()
	if body, err := relayFallbackPlan(t, relay, b); err != nil || body == nil {
		t.Fatalf("rejoin without CMD2 must replan: %x %v", body, err)
	}
	relay.mu.Lock()
	for k, l := range relay.legs {
		if k.from != b && k.to != b {
			continue
		}
		_, throttled := relay.lastFirstForward[k]
		if l == old[k] || l.learned != nil || len(l.pending) != 0 || l.receipted || l.received != 0 || l.forwarded != 0 || throttled {
			t.Errorf("rejoined leg reused handshake evidence: %+v", k)
		}
	}
	relay.mu.Unlock()
	for _, member := range members {
		coord, err := relay.Coordination(member)
		if err != nil || coord.Final != nil {
			t.Fatalf("old handshake must not complete rejoined mesh: actor=%d final=%x err=%v", member.Actor, coord.Final, err)
		}
	}
	relay.Remove(b)
	relay.mu.Lock()
	_, registered := relay.endpoints[b]
	legs := len(relay.legs)
	relay.mu.Unlock()
	if registered || legs != 0 {
		t.Fatalf("Remove must remove endpoint as well as lease legs: registered=%v legs=%d", registered, legs)
	}
}

func configuredRelayGroup(t *testing.T, c Config, size int) (*Relay, []party.Lease) {
	t.Helper()
	h := party.NewHub()
	members := make([]party.Lease, size)
	for i := range members {
		var err error
		members[i], err = h.Bind([2]byte{1, 7}, uint16(901+i), int64(1901+i), "member")
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.CreateOrdinary(members[0], party.Settings{Title: "relay", Capacity: 4}, false); err != nil {
		t.Fatal(err)
	}
	for _, member := range members[1:] {
		id, err := h.Invite(members[0], member, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = h.Respond(member, id, true, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	r, err := NewConfigured(h, c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	for i, member := range members {
		report := protocol.ClientUDPEndpoint115{IP: [4]byte{10, 99, 88, 77}, SecondaryIP: [4]byte{192, 168, 99, 77}, Port: uint16(i + 1), MTU: 512}
		if err := r.RegisterFrom(member, report, uint32(i+1), net.IPv4(127, 0, 0, 1)); err != nil {
			t.Fatal(err)
		}
	}
	return r, members
}

func TestRelayConfiguredHostAndBinding(t *testing.T) {
	for _, host := range []string{"203.0.113.9", "192.168.1.9", "127.0.0.1", "127.0.0.2"} {
		t.Run(host, func(t *testing.T) {
			r, members := configuredRelayGroup(t, Config{Host: host}, 2)
			if r.Host() != host {
				t.Fatalf("Host=%q", r.Host())
			}
			for _, member := range members {
				body, err := relayFallbackPlan(t, r, member)
				if err != nil || len(body) != 23 {
					t.Fatalf("plan: %x %v", body, err)
				}
				ip := net.ParseIP(host).To4()
				if !bytes.Equal(body[3:7], ip) || !bytes.Equal(body[7:11], ip) {
					t.Fatalf("N11 candidates must both be server host: %x", body)
				}
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			for _, l := range r.legs {
				got := l.conn.LocalAddr().(*net.UDPAddr).IP
				if net.ParseIP(host).IsLoopback() {
					if !got.Equal(net.ParseIP(host)) {
						t.Errorf("loopback bind=%v", got)
					}
				} else if !got.IsUnspecified() {
					t.Errorf("public/LAN host must bind wildcard: %v", got)
				}
			}
		})
	}
}

func TestRelayInvalidConfig(t *testing.T) {
	for _, host := range []string{"", "localhost", "bad", "0.0.0.0", "255.255.255.255", "224.0.0.1", "239.1.2.3", "::", "::1", "2001:db8::1"} {
		if r, err := NewConfigured(party.NewHub(), Config{Host: host}); err == nil {
			r.Close()
			t.Errorf("accepted host %q", host)
		}
	}
	for _, ports := range [][2]int{{0, 1}, {1, 0}, {-1, 2}, {2, 1}, {1, 65536}, {65536, 65536}, {-1, -1}} {
		if r, err := NewConfigured(party.NewHub(), Config{Host: "127.0.0.1", PortMin: ports[0], PortMax: ports[1]}); err == nil {
			r.Close()
			t.Errorf("accepted ports %v", ports)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("legacy New must panic for invalid host")
		}
	}()
	New(party.NewHub(), "bad")
}

func TestRelayPortRangeSkipsOccupiedAndRollsBack(t *testing.T) {
	// Reserve three consecutive ports without relying on a fixed free OS port.
	var reserved []*net.UDPConn
	var first int
	for first = 30000; first < 60000; first += 3 {
		for i := 0; i < 3; i++ {
			conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: first + i})
			if err != nil {
				break
			}
			reserved = append(reserved, conn)
		}
		if len(reserved) == 3 {
			break
		}
		for _, conn := range reserved {
			conn.Close()
		}
		reserved = nil
	}
	if len(reserved) != 3 {
		t.Fatal("no free consecutive UDP ports")
	}
	defer reserved[0].Close()
	reserved[1].Close()
	reserved[2].Close()
	r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1", PortMin: first, PortMax: first + 2}, 2)
	body, err := relayFallbackPlan(t, r, members[0])
	if err != nil || body == nil {
		t.Fatalf("range plan: %x %v", body, err)
	}
	r.mu.Lock()
	for _, l := range r.legs {
		if int(l.port) <= first || int(l.port) > first+2 {
			t.Errorf("port %d outside available range", l.port)
		}
	}
	r.mu.Unlock()
	r.Detach(members[0])
	if body, err := relayFallbackPlan(t, r, members[0]); err != nil || body == nil {
		t.Fatalf("range must wrap and reuse released ports: %x %v", body, err)
	}
	r.Close()

	r, members = configuredRelayGroup(t, Config{Host: "127.0.0.1", PortMin: first + 1, PortMax: first + 1}, 2)
	if body, err := relayFallbackPlan(t, r, members[0]); body != nil || err == nil || !strings.Contains(err.Error(), "exhausted") {
		t.Fatalf("single-port graph must exhaust: %x %v", body, err)
	}
	r.mu.Lock()
	if len(r.legs) != 0 {
		t.Error("failed Plan retained newly allocated legs")
	}
	p, _ := r.hub.Of(members[0])
	fixed, err := r.allocLocked(key{p.ID, members[0], members[1]})
	r.mu.Unlock()
	if err != nil || int(fixed.port) != first+1 {
		t.Fatalf("fixed port was not released by rollback: %v", err)
	}
	r.Close()

	r, members = configuredRelayGroup(t, Config{Host: "127.0.0.1", PortMin: first, PortMax: first + 2}, 3)
	p, _ = r.hub.Of(members[0])
	k := key{p.ID, members[0], members[1]}
	r.mu.Lock()
	kept, err := r.allocLocked(k)
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if body, err := relayFallbackPlan(t, r, members[0]); body != nil || err == nil || !strings.Contains(err.Error(), "exhausted") {
		t.Fatalf("expected explicit exhaustion: %x %v", body, err)
	}
	r.mu.Lock()
	if len(r.legs) != 1 || r.legs[k] != kept {
		t.Errorf("rollback must preserve only preexisting leg: %v", r.legs)
	}
	r.mu.Unlock()
}

func TestRelayRegisterFromValidationAndSourceChange(t *testing.T) {
	r, members := configuredRelayGroup(t, Config{Host: "127.0.0.1"}, 2)
	a := members[0]
	report := r.endpoints[a].Report
	for _, ip := range []net.IP{{}, {1, 2}, net.ParseIP("::1"), net.IPv4zero, net.IPv4(224, 0, 0, 1)} {
		if err := r.RegisterFrom(a, report, 1, ip); err == nil {
			t.Errorf("accepted invalid source %v", ip)
		}
	}
	if _, err := relayFallbackPlan(t, r, a); err != nil {
		t.Fatal(err)
	}
	if err := r.RegisterFrom(a, report, 1, net.ParseIP("127.0.0.1").To4()); err != nil || len(r.legs) != 2 {
		t.Fatalf("same source must retain legs: %v", err)
	}
	ip := net.IP{127, 0, 0, 2}
	if err := r.RegisterFrom(a, report, 1, ip); err != nil {
		t.Fatal(err)
	}
	ip[3] = 3
	if len(r.legs) != 0 || !r.endpoints[a].SourceIP.Equal(net.IPv4(127, 0, 0, 2)) {
		t.Fatal("source change must detach and clone source IP")
	}
}

func TestRelayLearnedSourcesAndSamePortReplies(t *testing.T) {
	r, members := configuredRelayGroup(t, Config{Host: "203.0.113.9"}, 2)
	ports := make([]int, 2)
	clients := make([]*net.UDPConn, 2)
	for i, member := range members {
		body, err := relayFallbackPlan(t, r, member)
		if err != nil {
			t.Fatal(err)
		}
		ports[i] = int(peerRowPort(t, body, members[1-i].Actor))
		// Connected UDP sockets only accept replies from the exact relay endpoint dialed.
		clients[i], err = net.DialUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: ports[i]})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { clients[i].Close() })
	}
	// Observe rejection synchronously; no sleeps or polling are needed.
	rejected := make(chan struct{}, 4)
	r.SetEvent(func(event map[string]any) {
		if event["kind"] == "party_udp_datagram_rejected" {
			rejected <- struct{}{}
		}
	})
	waitRejected := func() {
		t.Helper()
		select {
		case <-rejected:
		case <-time.After(2 * time.Second):
			t.Fatal("datagram was not rejected")
		}
	}
	attack := func(i int, ip net.IP) *net.UDPConn {
		t.Helper()
		conn, err := net.DialUDP("udp4", &net.UDPAddr{IP: ip}, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: ports[i]})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		if _, err := conn.Write([]byte("hijack")); err != nil {
			t.Fatal(err)
		}
		waitRejected()
		return conn
	}
	attack(0, net.IPv4(127, 0, 0, 2))
	r.mu.Lock()
	for _, l := range r.legs {
		if l.learned != nil {
			t.Error("unknown source IP occupied a leg")
		}
	}
	r.mu.Unlock()
	send := func(i int, body string) {
		t.Helper()
		if _, err := clients[i].Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	read := func(i int, want string) {
		t.Helper()
		clients[i].SetReadDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, 64)
		n, from, err := clients[i].ReadFromUDP(buf)
		if err != nil || string(buf[:n]) != want || from == nil || from.Port != ports[i] || !from.IP.Equal(net.IPv4(127, 0, 0, 1)) {
			t.Fatalf("client %d got %q from %v, want %q from relay port %d: %v", i, buf[:n], from, want, ports[i], err)
		}
	}
	send(0, "from-a")
	send(1, "from-b")
	read(0, "from-b")
	read(1, "from-a")
	attacker := attack(1, net.IPv4(127, 0, 0, 1))
	send(1, "still-to-a")
	send(0, "still-to-b")
	read(0, "still-to-a")
	read(1, "still-to-b")
	attacker.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, _, err := attacker.ReadFromUDP(make([]byte, 64)); err == nil {
		t.Fatal("attacker received relay traffic")
	} else if e, ok := err.(net.Error); !ok || !e.Timeout() {
		t.Fatalf("attacker read: %v", err)
	}
}

func relaySeat(t *testing.T, hub *party.Hub, l party.Lease, actor uint16) (uint16, bool) {
	t.Helper()
	p, _ := hub.Of(l)
	if p == nil {
		return 0, false
	}
	i, ok := p.Seat(actor)
	return uint16(i), ok
}

func peerRowPort(t *testing.T, body []byte, peer uint16) uint16 {
	t.Helper()
	if len(body) != 1+22 || body[0] != 1 {
		t.Fatalf("NOTI11 must carry exactly the other member: %x", body)
	}
	row := body[1:]
	if actor := binary.LittleEndian.Uint16(row); actor != peer {
		t.Fatalf("NOTI11 row actor=%d want %d", actor, peer)
	}
	return binary.BigEndian.Uint16(row[10:])
}

func readUDP(t *testing.T, conn *net.UDPConn) []byte {
	t.Helper()
	buf := make([]byte, 64)
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := conn.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("udp read: %v", err)
	}
	return buf[:n]
}
