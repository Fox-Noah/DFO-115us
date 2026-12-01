// Package partyudp 是普通队伍的 UDP 直连中继。
//
// 客户端开局用 CMD2 上报自己的 UDP 端点（IP/端口/MTU），组队后用 NOTI11 拿到
// 每个队友的端点，然后自己与队友互发移动/战斗同步报文。服务端在这里为每一对
// 成员开一条有界的 UDP 通道并把端口写进 NOTI11：
//
//	客户端 A ──> 中继端口(A→B) ──> 客户端 B 的实际源地址（首包学习后钉住）
//
// 只接受本队成员，向首包学习并钉住的地址从其主动访问的中继端口返回报文。
package partyudp

import (
	"bytes"
	"dfolan/internal/game/protocol"
	"dfolan/internal/party"
	"encoding/hex"
	"fmt"
	"net"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Host    string
	PortMin int
	PortMax int
}

type Endpoint struct {
	Report   protocol.ClientUDPEndpoint115
	Key      uint32
	SourceIP net.IP
}

type key struct {
	room     any // uint16 for ordinary parties; *ExternalGroup for isolated external generations
	from, to party.Lease
}

type pending struct {
	body []byte
	at   time.Time
}

type leg struct {
	conn                         *net.UDPConn
	port                         uint16
	learned                      *net.UDPAddr
	pending                      []pending
	window                       time.Time
	received, forwarded, dropped uint64
	burst                        int
	// receipted 表示本成员已回报「能连上对端」且反向确有报文经中继到达。
	// 客户端可能只报私网或公网其中一个候选（重选角色后旧端点行作废），
	// 两位都算这条直连可用的证据。
	receipted bool
	// sizeHist 按报文长度计数：心跳 / 连接测试 / 走位同步的长度分布不同，
	// 收尾时打出来才能判断「某一侧根本不发走位包」还是「发了但内容不对」。
	sizeHist map[int]int
	// smallLogged 限制小报文逐条日志的条数：连接检查/握手报文都在 ≤64 字节，
	// 进本那几秒的握手序列是定位「谁没发探包」的唯一证据。
	smallLogged int
}

func (l *leg) noteSize(n int) {
	if l.sizeHist == nil {
		l.sizeHist = map[int]int{}
	}
	l.sizeHist[n]++
}

// sizeSummary 返回 top5 的「长度:条数」列表（按条数降序）。
func (l *leg) sizeSummary() string {
	if len(l.sizeHist) == 0 {
		return ""
	}
	type row struct{ size, count int }
	rows := make([]row, 0, len(l.sizeHist))
	for s, c := range l.sizeHist {
		rows = append(rows, row{s, c})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].count != rows[j].count {
			return rows[i].count > rows[j].count
		}
		return rows[i].size < rows[j].size
	})
	if len(rows) > 5 {
		rows = rows[:5]
	}
	var b strings.Builder
	for i, r := range rows {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%d:%d", r.size, r.count)
	}
	return b.String()
}

// InitialDirectAttempt is server policy, not a recovered client constant.
const InitialDirectAttempt = 3 * time.Second

type routeState struct {
	members     []party.Lease
	deadline    time.Time
	relay       bool
	settled     bool
	err         error
	receipts    map[key]byte
	pending     map[party.Lease]bool
	published   map[key]bool
	checking    map[party.Lease]bool
	memberships map[party.Lease]uint64
	nativeFinal map[party.Lease]string
}

type Relay struct {
	routes    map[any]*routeState
	mu        sync.Mutex
	hub       *party.Hub
	host      string
	bindIP    net.IP
	portMin   int
	portMax   int
	nextPort  int
	endpoints map[party.Lease]Endpoint
	logins    map[uint32][]net.IP
	nativeTCP *nativeTCPRelay
	legs      map[key]*leg
	closed    bool
	done      chan struct{}
	wg        sync.WaitGroup
	event     func(map[string]any)
	// firstForward 在任意一条腿成功把对端报文转发给本端时异步触发，参数为该腿
	// 的 from / to 两个 lease。用途：中继一旦证明「这条直连可用」，立刻让
	// Coordination 用新鲜证据重算并重发 N2372/N2373，而不是干等客户端回执或定时
	// 泵——进本后若不这样，N2373 终态帧会一直拖到 12s 超时点才发，队长卡在
	// 「连接中」、成员也跟着 12s（实机 2026-11-10 02:28 日志：+0.4s 中继已双向
	// 转发，但 N2373 直到 +12s 才到）。
	//
	// 注意：不只是「首次」。进本后的 requireReceipt 窗口（5s）内客户端不回报
	// stage1 回执，Coordination 据此禁止 N2373 抢发（否则会把刚种子成的 seat
	// state=4 打回 0/3）。窗口过期后必须靠「中继持续证明连通」反复触发重算，否则
	// 第一次触发落在窗口内、之后再无机会，N2373 仍会拖到客户端 12s 超时兜底。
	// lastFirstForward 用来给这条高频回调做每腿 1s 节流，避免转发风暴。
	firstForward     func(party.Lease)
	lastFirstForward map[key]time.Time
}

// New 保留旧入口；需要处理配置错误的调用方使用 NewConfigured。
func New(h *party.Hub, host string) *Relay {
	r, err := NewConfigured(h, Config{Host: host})
	if err != nil {
		panic(err)
	}
	return r
}

func NewConfigured(h *party.Hub, c Config) (*Relay, error) {
	ip := net.ParseIP(c.Host).To4()
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() || ip.Equal(net.IPv4bcast) {
		return nil, fmt.Errorf("invalid relay host %q: expected non-unspecified, non-multicast IPv4", c.Host)
	}
	if (c.PortMin != 0 || c.PortMax != 0) && (c.PortMin < 1 || c.PortMax > 65535 || c.PortMin > c.PortMax) {
		return nil, fmt.Errorf("invalid relay port range %d..%d", c.PortMin, c.PortMax)
	}
	bindIP := net.IPv4zero
	if ip.IsLoopback() {
		bindIP = ip
	}
	r := &Relay{
		hub:              h,
		host:             ip.String(),
		bindIP:           bytes.Clone(bindIP),
		portMin:          c.PortMin,
		portMax:          c.PortMax,
		nextPort:         c.PortMin,
		routes:           map[any]*routeState{},
		endpoints:        map[party.Lease]Endpoint{},
		logins:           map[uint32][]net.IP{},
		legs:             map[key]*leg{},
		lastFirstForward: map[key]time.Time{},
		done:             make(chan struct{}),
	}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		tick := time.NewTicker(500 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-r.done:
				return
			case <-tick.C:
				r.Prune()
			}
		}
	}()
	return r, nil
}

// Host 返回中继对外广播的服务器 IPv4 地址。
func (r *Relay) Host() string {
	if r == nil {
		return "127.0.0.1"
	}
	return r.host
}

// SetEvent 由网关在共享 events.jsonl 就绪后注入；中继事件永远不含原始密钥。
func (r *Relay) SetEvent(event func(map[string]any)) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.event = event
	r.mu.Unlock()
}

// SetFirstForwardHook 注册「任意腿首次成功转发对端报文」的回调。回调以该腿的
// from / to 两个 lease 各调用一次；由调用方决定如何用它（通常是触发
// hub.NetworkChanged 让 Coordination 重算并重发 N2372/N2373）。回调在独立的
// goroutine 里触发，避免与转发路径持有的 r.mu 产生死锁。
func (r *Relay) SetFirstForwardHook(fn func(party.Lease)) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.firstForward = fn
	r.mu.Unlock()
}

func (r *Relay) log(kind string, k key, l *leg) {
	if r.event == nil {
		return
	}
	room := k.room
	if g, ok := room.(*ExternalGroup); ok {
		room = fmt.Sprintf("external:%p", g)
	}
	r.event(map[string]any{"kind": kind, "room": room, "owner": k.from.Actor, "peer_actor": k.to.Actor, "port": l.port, "received": l.received, "forwarded": l.forwarded, "dropped": l.dropped, "sizes": l.sizeSummary()})
}

func (r *Relay) valid(k key) bool {
	if g, ok := k.room.(*ExternalGroup); ok {
		return r.externalValidLocked(g, k.from, k.to)
	}
	p, peers := r.hub.NetworkGroup(k.from)
	if p == nil || p.ID != k.room {
		return false
	}
	for _, l := range peers {
		if l == k.to {
			return true
		}
	}
	return false
}

func (r *Relay) dropLocked(k key) {
	l := r.legs[k]
	if l == nil {
		return
	}
	delete(r.legs, k)
	delete(r.lastFirstForward, k)
	l.conn.Close()
	r.log("party_udp_closed", k, l)
}

func (r *Relay) pruneLocked() {
	now := time.Now()
	for k := range r.legs {
		if !r.valid(k) {
			r.dropLocked(k)
			continue
		}
		l := r.legs[k]
		kept := l.pending[:0]
		for _, q := range l.pending {
			if now.Sub(q.at) <= 1500*time.Millisecond {
				kept = append(kept, q)
			} else {
				l.dropped++
			}
		}
		l.pending = kept
	}
	for room, s := range r.routes {
		valid := len(s.members) > 1
		if g, ok := room.(*ExternalGroup); ok {
			valid = valid && r.externalValidLocked(g, s.members[0], s.members[0])
		} else if valid {
			p, peers := r.hub.NetworkGroup(s.members[0])
			valid = p != nil && p.ID == room && r.routeMatchesLocked(room, s, peers)
			for i := range peers {
				if !valid || peers[i] != s.members[i] {
					valid = false
					break
				}
			}
		}
		if !valid {
			r.dropRouteLocked(room)
		} else {
			r.advanceLocked(room, s, now)
			r.notifyNativeOrdinaryLocked(room, s)
		}
	}
	for l := range r.endpoints {
		if !r.hub.IsCurrent(l) {
			delete(r.endpoints, l)
		}
	}
}

func (r *Relay) Prune() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closed {
		r.pruneLocked()
	}
}

// Register 记下某个成员的 UDP 端点。CMD2 的端口不要求等于真正发包的套接字，
// 后者在首包到达时学习；这里只校验端点本身合法。
func (r *Relay) Register(l party.Lease, report protocol.ClientUDPEndpoint115, routingKey uint32) error {
	return r.RegisterFrom(l, report, routingKey, nil)
}

// RegisterFrom 将 UDP 首包来源限定为已认证 TCP 连接的来源 IPv4。
func (r *Relay) RegisterFrom(l party.Lease, report protocol.ClientUDPEndpoint115, routingKey uint32, sourceIP net.IP) error {
	if sourceIP != nil {
		sourceIP = sourceIP.To4()
		if sourceIP == nil || sourceIP.IsUnspecified() || sourceIP.IsMulticast() {
			return fmt.Errorf("invalid authenticated UDP source IPv4")
		}
	}
	if r == nil {
		return fmt.Errorf("relay unavailable")
	}
	if report.Port == 0 || report.MTU < 512 || report.MTU > 65507 || routingKey == 0 {
		return fmt.Errorf("invalid authenticated UDP endpoint")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || !r.hub.IsCurrent(l) {
		return fmt.Errorf("stale UDP selection")
	}
	// CMD2 尾部那个字符串只是客户端标签，不能授权任何东西，也不留在内存里。
	report.Label = nil
	e := Endpoint{Report: report, Key: routingKey, SourceIP: bytes.Clone(sourceIP)}
	old, had := r.endpoints[l]
	if had && old.Report.IP == e.Report.IP && old.Report.SecondaryIP == e.Report.SecondaryIP && old.Report.NetworkType == e.Report.NetworkType && old.Report.Port == e.Report.Port && old.Report.MTU == e.Report.MTU && old.Key == e.Key && old.SourceIP.Equal(e.SourceIP) {
		return nil
	}
	// 换了 UDP 套接字/选择：旧的已学地址不能再复用。
	for room, s := range r.routes {
		for _, member := range s.members {
			if member == l {
				r.dropRouteLocked(room)
				break
			}
		}
	}
	for k := range r.legs {
		if k.from == l || k.to == l {
			r.dropLocked(k)
		}
	}
	r.endpoints[l] = e
	return nil
}

// Detach 清掉涉及该精确租约的所有队内通道，保留连接的 CMD2 端点。
// 离队时同步调用，避免同租约快速重入赶在 Prune 前复用旧握手证据。
func (r *Relay) Detach(l party.Lease) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for room, s := range r.routes {
		for _, member := range s.members {
			if member == l {
				r.dropRouteLocked(room)
				break
			}
		}
	}
	for k := range r.legs {
		if k.from == l || k.to == l {
			r.dropLocked(k)
		}
	}
}

func (r *Relay) Remove(l party.Lease) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.endpoints, l)
	for room, s := range r.routes {
		for _, member := range s.members {
			if member == l {
				r.dropRouteLocked(room)
				break
			}
		}
	}
	for k := range r.legs {
		if k.from == l || k.to == l {
			r.dropLocked(k)
		}
	}
}

func (r *Relay) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	for k := range r.legs {
		r.dropLocked(k)
	}
	transport := r.nativeTCP
	r.mu.Unlock()
	if transport != nil {
		transport.Close()
	}
	close(r.done)
	r.wg.Wait()
}

func (r *Relay) allocLocked(k key) (*leg, error) {
	if l := r.legs[k]; l != nil {
		return l, nil
	}
	var conn *net.UDPConn
	var err error
	if r.portMin == 0 {
		conn, err = net.ListenUDP("udp4", &net.UDPAddr{IP: r.bindIP})
	} else {
		for attempts := 0; attempts <= r.portMax-r.portMin; attempts++ {
			port := r.nextPort
			r.nextPort++
			if r.nextPort > r.portMax {
				r.nextPort = r.portMin
			}
			conn, err = net.ListenUDP("udp4", &net.UDPAddr{IP: r.bindIP, Port: port})
			if err == nil {
				break
			}
		}
		if err != nil {
			return nil, fmt.Errorf("relay UDP port range %d..%d exhausted: %w", r.portMin, r.portMax, err)
		}
	}
	if err != nil {
		return nil, err
	}
	l := &leg{conn: conn, port: uint16(conn.LocalAddr().(*net.UDPAddr).Port)}
	r.legs[k] = l
	r.wg.Add(1)
	go r.read(k, l)
	r.log("party_udp_bound", k, l)
	return l, nil
}

// Ready 报告整队的 UDP 端点是否都已上报（NOTI11 现在能不能写出来）。
// 只读：不分配通道，供名册压单判断用。
func (r *Relay) Ready(self party.Lease) bool {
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
	for _, l := range peers {
		if _, ok := r.endpoints[l]; !ok {
			return false
		}
	}
	return true
}

// Plan 先为整张队内图分配全部通道，再返回 NOTI11 正文。
// 任何一个成员的端点还没上报时返回 nil（调用方等下一次发布）。
//
// 表里只列**队友**：原生读者按 actor 建远端端点，自己那一份来自本机 CMD2
// （已实机的攻坚小队表同样只写非 self 座位）。
func (r *Relay) Plan(self party.Lease) ([]byte, error) {
	if r == nil {
		return nil, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, fmt.Errorf("relay closed")
	}
	r.pruneLocked()
	p, peers := r.hub.NetworkGroup(self)
	if p == nil || len(peers) < 2 {
		return nil, nil
	}
	for _, l := range peers {
		if _, ok := r.endpoints[l]; !ok {
			return nil, nil
		}
	}
	s := r.routeLocked(p.ID, peers)
	if s.err != nil {
		return nil, s.err
	}
	rows := make([]protocol.PartyMemberEndpoint115, 0, len(peers)-1)
	for _, l := range peers {
		if l == self {
			continue
		}
		ep := r.endpoints[l]
		if !s.relay || r.nativeTCP != nil {
			rows = append(rows, protocol.PartyMemberEndpoint115{PartyPeerEndpoint115: protocol.PartyPeerEndpoint115{Actor: l.Actor, IP: ep.Report.IP, Port: ep.Report.Port, Key: ep.Key, MTU: ep.Report.MTU}, SecondaryIP: ep.Report.SecondaryIP, NetworkType: ep.Report.NetworkType})
			continue
		}
		port := r.legs[key{p.ID, self, l}].port
		mtu := ep.Report.MTU
		if mtu < 512 {
			mtu = 512
		}
		if mtu > 1500 {
			mtu = 1500
		}
		ip := net.ParseIP(r.host).To4()
		if ip == nil {
			return nil, fmt.Errorf("invalid relay host")
		}
		var v4 [4]byte
		copy(v4[:], ip)
		rows = append(rows, protocol.PartyMemberEndpoint115{
			PartyPeerEndpoint115: protocol.PartyPeerEndpoint115{Actor: l.Actor, IP: v4, Port: port, Key: ep.Key, MTU: mtu},
			SecondaryIP:          v4,
			NetworkType:          0,
		})
	}
	body, err := protocol.PartyMemberEndpoints115(rows)
	if err == nil {
		for _, peer := range peers {
			if peer != self {
				s.published[key{p.ID, self, peer}] = true
			}
		}
	}
	return body, err
}

// ResetReceipts 清掉本成员出发的所有腿的回执状态。
//
// 换场景后上一场景的 stage1 不能当作新场景的握手证据：实机 21:37 进本窗口里，
// 城镇那条回执让 N2373 提前发出，把客户端刚建好的 state=4 打回 0。
// PeerEndpoint 返回本成员视角下某个队友**实际被通告的** UDP 端点（relay host +
// 本成员到该队友的那条腿端口）。op26（UDP_HOST）要写真实地址，不能回放官服
// 抓包里的公网常量。
func (r *Relay) PeerEndpoint(self party.Lease, actor uint16) (net.IP, uint16, bool) {
	if r == nil {
		return nil, 0, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	p, peers := r.hub.NetworkGroup(self)
	if p == nil {
		return nil, 0, false
	}
	for _, peer := range peers {
		if peer.Actor != actor {
			continue
		}
		s := r.routes[p.ID]
		if s == nil || !s.relay || r.nativeTCP != nil {
			ep, ok := r.endpoints[peer]
			return net.IP(ep.Report.IP[:]), ep.Report.Port, ok
		}
		if s.err != nil {
			return nil, 0, false
		}
		l := r.legs[key{p.ID, self, peer}]
		if peer == self {
			// 主机自己那份 op26：别人要用「队友→主机」那条腿的端口才能找到我。
			for k, leg := range r.legs {
				if k.to == self && k.from != self && leg != nil {
					if ip := net.ParseIP(r.host).To4(); ip != nil {
						return ip, leg.port, true
					}
				}
			}
			continue
		}
		if l == nil {
			return nil, 0, false
		}
		if ip := net.ParseIP(r.host).To4(); ip != nil {
			return ip, l.port, true
		}
		return nil, 0, false
	}
	return nil, 0, false
}

func (r *Relay) ResetReceipts(self party.Lease) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.routes {
		if r.nativeTCP != nil && slices.Contains(s.members, self) {
			delete(s.checking, self)
			s.settled = false
			s.deadline = time.Now().Add(InitialDirectAttempt)
		}
		for k := range s.receipts {
			if k.from == self {
				delete(s.receipts, k)
			}
		}
	}
	for k, l := range r.legs {
		if l == nil {
			continue
		}
		if k.from == self {
			// 清掉「自→对端」方向的所有旧场景证据：回执、收到计数、转发计数。
			// 否则 directUsable 会凭 l.received>0（城镇残留的 relay 计量）误判已连，
			// 让 N2373 在客户端刚把 seat state 种子成 4 后又把它打回终态 0/3（实机 21:37）。
			l.receipted = false
			l.received = 0
			l.forwarded = 0
		}
		if k.to == self {
			// 清掉「对端→自」方向的转发计数：directUsable 查的是 reverse.forwarded，
			// 这条腿在 map 里以 self 为 to，须在此一并清零，否则仍被当作新场景已连证据。
			l.forwarded = 0
		}
	}
}

func (r *Relay) forwardLocked(k key, l, reverse *leg, body []byte) {
	reverse.conn.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
	if _, err := reverse.conn.WriteToUDP(body, reverse.learned); err != nil {
		l.dropped++
		return
	}
	l.forwarded++
	if l.forwarded == 1 {
		r.log("party_udp_first_forward", k, l)
	}
	if fn := r.firstForward; fn != nil {
		// 节流：每腿每秒最多触发一次。窗口过期后第一次转发（≤1s 内）就会让
		// pump 重算 Coordination——那时 requireReceipt 已为 false、directUsable 已真，
		// N2373 终态帧立即补发给队长，不再等到 12s 客户端超时兜底。
		now := time.Now()
		if t, ok := r.lastFirstForward[k]; !ok || now.Sub(t) >= time.Second {
			r.lastFirstForward[k] = now
			from, to := k.from, k.to
			go func() {
				fn(from)
				fn(to)
			}()
		}
	}
}

func (r *Relay) read(k key, l *leg) {
	defer r.wg.Done()
	buf := make([]byte, 2049)
	for {
		n, addr, err := l.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		now := time.Now()
		r.mu.Lock()
		if r.closed || r.legs[k] != l {
			r.mu.Unlock()
			return
		}
		ep, registered := r.endpoints[k.from]
		// CMD2 上报的端口不一定是真正发包的套接字：只在本通道学习的第一个
		// 来源上钉住，且同一来源不能顶替另一个成员的通道。
		sourceOK := addr.Port > 0 && (ep.SourceIP == nil || ep.SourceIP.Equal(addr.IP))
		if l.learned != nil {
			sourceOK = sourceOK && l.learned.IP.Equal(addr.IP) && l.learned.Port == addr.Port
		}
		if l.learned == nil && sourceOK {
			for otherKey, other := range r.legs {
				if otherKey.from != k.from && other.learned != nil && other.learned.IP.Equal(addr.IP) && other.learned.Port == addr.Port {
					sourceOK = false
					break
				}
			}
		}
		if !registered || !r.valid(k) || !sourceOK || n == 0 || n > 2048 {
			l.dropped++
			if l.dropped == 1 && r.event != nil {
				r.event(map[string]any{"kind": "party_udp_datagram_rejected", "owner": k.from.Actor, "peer_actor": k.to.Actor, "source_ip": addr.IP.String(), "source_port": addr.Port, "bytes": n})
			}
			r.mu.Unlock()
			continue
		}
		if now.Sub(l.window) >= time.Second {
			l.window = now
			l.burst = 0
		}
		l.burst++
		if l.burst > 256 {
			l.dropped++
			r.mu.Unlock()
			continue
		}
		l.received++
		l.noteSize(n)
		// 报文采样：前 3 条 + 之后每 500 条记一条长度与前 24 字节；≤64 字节的
		// 小报文（连接检查/握手/ACK）逐条记前 32 字节，单腿上限 200 条。
		// 只记采样，用来判定两侧各自在发什么（心跳/连接测试/走位），不参与转发逻辑。
		logSmall := n <= 64 && l.smallLogged < 200
		if logSmall {
			l.smallLogged++
		}
		if r.event != nil && (logSmall || l.received <= 3 || l.received%500 == 0) {
			head := n
			if head > 32 {
				head = 32
			}
			r.event(map[string]any{"kind": "party_udp_packet", "owner": k.from.Actor, "peer_actor": k.to.Actor, "port": l.port, "seq": l.received, "bytes": n, "prefix": hex.EncodeToString(buf[:head])})
		}
		if l.learned == nil {
			l.learned = &net.UDPAddr{IP: bytes.Clone(addr.IP), Port: addr.Port}
			r.log("party_udp_endpoint_learned", k, l)
			if r.event != nil {
				r.event(map[string]any{"kind": "party_udp_source_pinned", "owner": k.from.Actor, "peer_actor": k.to.Actor, "actual_ip": addr.IP.String(), "actual_port": addr.Port})
			}
		}
		reverse := r.legs[key{k.room, k.to, k.from}]
		if reverse == nil {
			l.dropped++
			r.mu.Unlock()
			continue
		}
		// 对端首个报文到达后，把这一侧启动期缓存的有界积压补发出去。
		for _, q := range reverse.pending {
			if now.Sub(q.at) <= 1500*time.Millisecond {
				r.forwardLocked(key{k.room, k.to, k.from}, reverse, l, q.body)
			} else {
				reverse.dropped++
			}
		}
		reverse.pending = nil
		if reverse.learned != nil {
			r.forwardLocked(k, l, reverse, append([]byte(nil), buf[:n]...))
			r.mu.Unlock()
			continue
		}
		if len(l.pending) >= 64 {
			l.dropped++
			r.mu.Unlock()
			continue
		}
		l.pending = append(l.pending, pending{body: append([]byte(nil), buf[:n]...), at: now})
		r.mu.Unlock()
	}
}
