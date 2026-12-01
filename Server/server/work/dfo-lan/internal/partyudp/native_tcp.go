package partyudp

import (
	"dfolan/internal/party"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// Wire sizes are from the current client's path2 contract. Queue, timeout and
// admission limits below are transport policy, not recovered client constants.
const (
	nativeTCPHeader          = 18
	nativeTCPMaxFrame        = 32768
	nativeTCPMaxDataFrame    = 8192
	nativeTCPPendingLimit    = 64
	nativeTCPQueueLimit      = 32
	nativeTCPRegisterTimeout = 5 * time.Second
	nativeTCPWriteTimeout    = 5 * time.Second
	nativeTCPDetailLimit     = 32
	nativeTCPSummaryInterval = 256 // Transport observations, including unsampled frames.
)

type nativeTCPPeer struct {
	conn           *net.TCPConn
	key            uint32 // guarded by relay.mu
	out            chan nativeTCPDelivery
	done           chan struct{}
	controlSamples int    // guarded by relay.mu
	id             uint64 // immutable relay-local ID, unrelated to wire identities
	evidence       nativeTCPEvidence
}

// Evidence is attributed to the receiving source connection, including the
// eventual write outcome on its destination. Pending deliveries keep the final
// source summary open until every queued frame has an outcome.
type nativeTCPEvidence struct {
	mu                               sync.Mutex
	authorized, summarized           bool
	workers, pending                 int
	observations                     uint64
	rxFrames, rxBytes                uint64
	routedFrames, routedBytes        uint64
	txFrames, txBytes                uint64 // forwarded data only
	writtenFrames, writtenBytes      uint64 // includes heartbeat echoes
	heartbeatRX, heartbeatTX         uint64
	rejected, dropped, writeFailures uint64
	reasons                          map[string]uint64
}

type nativeTCPRoute struct {
	from, to                     party.Lease
	room                         any
	fromGeneration, toGeneration uint64
}

type nativeTCPDelivery struct {
	source     *nativeTCPPeer
	target     *nativeTCPPeer
	frame      []byte
	route      nativeTCPRoute
	sample     bool
	routeKnown bool // actor leases exist only after the route callback allows it
	seq        uint64
}

// Callbacks run outside mu and must return promptly. They must not call Close
// synchronously (Close waits for the calling worker). Events contain no wire
// identities or payloads; registration is not proof of a client handshake.
type nativeTCPRelay struct {
	listener     *net.TCPListener
	authorize    func(uint32, net.IP) bool
	forwardRoute func(uint32, uint32) (nativeTCPRoute, bool)
	event        func(map[string]any)
	mu           sync.Mutex
	peers        map[uint32]*nativeTCPPeer
	conns        map[*nativeTCPPeer]bool
	pending      chan struct{}
	closed       bool
	nextID       uint64 // guarded by mu; never derived from key or address
	closeOnce    sync.Once
	wg           sync.WaitGroup
}

func listenNativeTCP(addr *net.TCPAddr, authorize func(uint32, net.IP) bool, forwardRoute func(uint32, uint32) (nativeTCPRoute, bool), event func(map[string]any)) (*nativeTCPRelay, error) {
	if authorize == nil || forwardRoute == nil {
		return nil, fmt.Errorf("native TCP requires authorization and forwarding callbacks")
	}
	listener, err := net.ListenTCP("tcp", addr)
	if err != nil {
		return nil, err
	}
	r := &nativeTCPRelay{listener: listener, authorize: authorize, forwardRoute: forwardRoute, event: event, peers: make(map[uint32]*nativeTCPPeer), conns: make(map[*nativeTCPPeer]bool), pending: make(chan struct{}, nativeTCPPendingLimit)}
	// Keep a positive count throughout accept: worker Add cannot race a zero Wait.
	r.wg.Add(1)
	go r.accept()
	return r, nil
}

func (r *nativeTCPRelay) Port() uint16 { return uint16(r.listener.Addr().(*net.TCPAddr).Port) }

func (r *nativeTCPRelay) Registered(key uint32) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.closed && r.peers[key] != nil
}

func (r *nativeTCPRelay) emit(state string) {
	if r.event != nil {
		r.event(map[string]any{"kind": "party_native_tcp", "state": state})
	}
}

// All event callbacks run with neither relay.mu nor evidence.mu held.
func (r *nativeTCPRelay) transportEvent(e map[string]any) {
	if r.event != nil {
		r.event(e)
	}
}

func (p *nativeTCPPeer) summaryLocked(reason string) map[string]any {
	s := &p.evidence
	reasons := make(map[string]uint64, len(s.reasons))
	for k, v := range s.reasons {
		reasons[k] = v
	}
	return map[string]any{
		"kind": "party_native_tcp_summary", "reason": reason, "connection_id": p.id,
		"rx_frames": s.rxFrames, "rx_bytes": s.rxBytes,
		"routed_frames": s.routedFrames, "routed_bytes": s.routedBytes,
		"tx_frames": s.txFrames, "tx_bytes": s.txBytes,
		"written_frames": s.writtenFrames, "written_bytes": s.writtenBytes,
		"heartbeat_rx": s.heartbeatRX, "heartbeat_tx": s.heartbeatTX,
		"rejected_frames": s.rejected, "dropped_frames": s.dropped,
		"write_failures": s.writeFailures, "reasons": reasons,
	}
}

// observe always counts; only the first detailLimit complete frames per source
// produce per-frame events. Type 4 writes are heartbeat echoes, not forwarding.
func (r *nativeTCPRelay) observe(d nativeTCPDelivery, stage, reason string) nativeTCPDelivery {
	p := d.source
	kind := binary.LittleEndian.Uint16(d.frame[:2])
	s := &p.evidence
	s.mu.Lock()
	s.observations++
	size := uint64(len(d.frame))
	switch stage {
	case "rx":
		s.rxFrames++
		s.rxBytes += size
		d.seq = s.rxFrames
		if kind == 4 {
			s.heartbeatRX++
		}
	case "route":
		s.routedFrames++
		s.routedBytes += size
	case "tx":
		s.writtenFrames++
		s.writtenBytes += size
		if kind == 4 {
			s.heartbeatTX++
		} else {
			s.txFrames++
			s.txBytes += size
		}
	case "reject":
		s.rejected++
	case "drop":
		s.dropped++
	case "write_failed":
		s.writeFailures++
		s.dropped++
	}
	if reason != "" {
		if s.reasons == nil {
			s.reasons = make(map[string]uint64)
		}
		s.reasons[reason]++
	}
	var summary map[string]any
	if s.observations%nativeTCPSummaryInterval == 0 {
		summary = p.summaryLocked("periodic")
	}
	s.mu.Unlock()
	if d.seq <= nativeTCPDetailLimit {
		flow := "data"
		if kind == 4 {
			flow = "heartbeat"
		} else if kind != 1 && kind != 5 {
			flow = "other"
		}
		e := map[string]any{
			"kind": "party_native_tcp_frame", "stage": stage, "reason": reason,
			"connection_id": p.id, "from_connection_id": p.id,
			"correlation": fmt.Sprintf("%d:%d", p.id, d.seq), "frame_seq": d.seq,
			"frame_kind": kind, "size": len(d.frame), "flow": flow,
		}
		if d.target != nil {
			e["to_connection_id"] = d.target.id
		}
		if d.routeKnown {
			e["from_actor"], e["to_actor"] = d.route.from.Actor, d.route.to.Actor
			e["from_generation"], e["to_generation"] = d.route.from.Generation, d.route.to.Generation
			e["from_route_generation"], e["to_route_generation"] = d.route.fromGeneration, d.route.toGeneration
		}
		r.transportEvent(e)
	}
	if summary != nil {
		r.transportEvent(summary)
	}
	return d
}

// adjustEvidence is also used while enqueueing under relay.mu; only releases
// (always outside relay.mu) can emit the final summary.
func (r *nativeTCPRelay) adjustEvidence(p *nativeTCPPeer, workers, pending int) {
	s := &p.evidence
	s.mu.Lock()
	s.workers += workers
	s.pending += pending
	var summary map[string]any
	if s.authorized && !s.summarized && s.workers == 0 && s.pending == 0 {
		s.summarized = true
		summary = p.summaryLocked("closed")
	}
	s.mu.Unlock()
	if summary != nil {
		r.transportEvent(summary)
	}
}

func (r *nativeTCPRelay) sampleControlLocked(p *nativeTCPPeer, route nativeTCPRoute, frame []byte) bool {
	if r.event == nil || p.controlSamples >= 64 {
		return false
	}
	if _, external := route.room.(*ExternalGroup); !external {
		return false
	}
	// The encrypted body is only a control candidate, not handshake evidence.
	if len(frame) != 38 || binary.LittleEndian.Uint16(frame[:2]) != 1 || frame[18] != 2 || binary.LittleEndian.Uint16(frame[24:26]) != 8 {
		return false
	}
	p.controlSamples++
	return true
}

func (r *nativeTCPRelay) controlSample(d nativeTCPDelivery, stage string) {
	r.event(map[string]any{
		"kind": "raid_native_tcp_control_sample", "stage": stage,
		"from_actor": d.route.from.Actor, "to_actor": d.route.to.Actor,
		"from_generation": d.route.from.Generation, "to_generation": d.route.to.Generation,
		"hex": hex.EncodeToString(d.frame),
	})
}

func (r *nativeTCPRelay) accept() {
	defer r.wg.Done()
	for {
		conn, err := r.listener.AcceptTCP()
		if err != nil {
			return
		}
		select {
		case r.pending <- struct{}{}:
		default:
			conn.Close()
			r.emit("admission_rejected")
			continue
		}
		p := &nativeTCPPeer{conn: conn, out: make(chan nativeTCPDelivery, nativeTCPQueueLimit), done: make(chan struct{})}
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			<-r.pending
			conn.Close()
			return
		}
		r.nextID++
		p.id = r.nextID
		p.evidence.workers = 1
		r.conns[p] = true
		r.wg.Add(1)
		r.mu.Unlock()
		go r.read(p)
	}
}

func readNativeTCPFrame(conn io.Reader) ([]byte, error) {
	var header [nativeTCPHeader]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return nil, err
	}
	size := binary.LittleEndian.Uint32(header[2:6])
	if size < nativeTCPHeader || size > nativeTCPMaxFrame {
		return nil, fmt.Errorf("invalid native TCP length")
	}
	frame := make([]byte, int(size))
	copy(frame, header[:])
	_, err := io.ReadFull(conn, frame[nativeTCPHeader:])
	return frame, err
}

func (r *nativeTCPRelay) read(p *nativeTCPPeer) {
	defer r.wg.Done()
	defer func() {
		r.remove(p)
		r.adjustEvidence(p, -1, 0)
	}()
	pending := true
	defer func() {
		if pending {
			<-r.pending
		}
	}()
	p.conn.SetReadDeadline(time.Now().Add(nativeTCPRegisterTimeout))
	frame, err := readNativeTCPFrame(p.conn)
	if err != nil {
		r.emit("registration_rejected")
		return
	}
	key := binary.LittleEndian.Uint32(frame[6:10])
	if binary.LittleEndian.Uint16(frame[:2]) != 0 || len(frame) != nativeTCPHeader || key == 0 || key != binary.LittleEndian.Uint32(frame[10:14]) {
		r.emit("registration_rejected")
		return
	}
	// Publish the claimed key before the callback so Disconnect can also cancel
	// an in-flight registration after its game identity has been revoked.
	r.mu.Lock()
	p.key = key
	r.mu.Unlock()
	if !r.authorize(key, p.conn.RemoteAddr().(*net.TCPAddr).IP) {
		r.emit("authorization_rejected")
		return
	}
	r.mu.Lock()
	if r.closed || !r.conns[p] || r.peers[key] != nil {
		r.mu.Unlock()
		r.emit("registration_rejected")
		return
	}
	r.peers[key] = p
	p.evidence.mu.Lock()
	p.evidence.authorized = true
	p.evidence.workers++
	p.evidence.mu.Unlock()
	r.wg.Add(1)
	r.mu.Unlock()
	go r.write(p)
	<-r.pending
	pending = false
	p.conn.SetReadDeadline(time.Time{})
	r.emit("registered") // Intentionally no ACK and no handshake-complete event.
	r.observe(nativeTCPDelivery{source: p, frame: frame}, "rx", "")
	for {
		frame, err = readNativeTCPFrame(p.conn)
		if err != nil {
			return
		}
		delivery := r.observe(nativeTCPDelivery{source: p, frame: frame}, "rx", "")
		kind := binary.LittleEndian.Uint16(frame[:2])
		if binary.LittleEndian.Uint32(frame[6:10]) != key {
			r.observe(delivery, "reject", "source_mismatch")
			r.emit("frame_rejected")
			return
		}
		dst := binary.LittleEndian.Uint32(frame[10:14])
		if kind == 4 {
			if len(frame) != 22 || dst != key {
				r.observe(delivery, "reject", "invalid_heartbeat")
				r.emit("frame_rejected")
				return
			}
			delivery.target = p
			r.mu.Lock()
			active := r.peers[key] == p
			queued := false
			if active {
				r.adjustEvidence(p, 0, 1)
				select {
				case p.out <- delivery:
					queued = true
				default:
				}
			}
			r.mu.Unlock()
			if !active {
				r.observe(delivery, "drop", "identity_replaced")
				return
			}
			if !queued {
				r.observe(delivery, "drop", "queue_full")
				r.adjustEvidence(p, 0, -1)
				r.emit("forward_dropped")
			}
			continue
		}
		if (kind != 1 && kind != 5) || (kind == 1 && len(frame) > nativeTCPMaxDataFrame) || (kind == 5 && len(frame) <= nativeTCPHeader) {
			r.observe(delivery, "reject", "invalid_frame")
			r.emit("frame_rejected")
			return
		}
		route, allowed := r.forwardRoute(key, dst)
		if !allowed {
			r.observe(delivery, "reject", "route_denied")
			r.emit("forward_rejected")
			return
		}
		delivery.route = route
		delivery.routeKnown = true
		r.mu.Lock()
		target := r.peers[dst]
		active := r.peers[key] == p
		queued := false
		delivery.target = target
		if active && target != nil {
			delivery.sample = r.sampleControlLocked(p, route, frame)
			r.adjustEvidence(p, 0, 1)
			select {
			case target.out <- delivery:
				queued = true
			default:
			}
		}
		r.mu.Unlock()
		if !active {
			r.observe(delivery, "drop", "identity_replaced")
			return
		}
		if delivery.sample {
			r.controlSample(delivery, "received")
		}
		if queued {
			r.observe(delivery, "route", "")
		} else {
			reason := "target_missing"
			if target != nil {
				reason = "queue_full"
			}
			r.observe(delivery, "drop", reason)
			if target != nil {
				r.adjustEvidence(p, 0, -1)
			}
			r.emit("forward_dropped")
		}
	}
}

func (r *nativeTCPRelay) write(p *nativeTCPPeer) {
	defer r.wg.Done()
	defer func() {
		// Stop producers before draining, so every held delivery gets an outcome.
		r.remove(p)
		for {
			select {
			case d := <-p.out:
				r.observe(d, "drop", "connection_closed")
				r.adjustEvidence(d.source, 0, -1)
			default:
				r.adjustEvidence(p, -1, 0)
				return
			}
		}
	}()
	for {
		select {
		case <-p.done:
			return
		case d := <-p.out:
			if !r.writeDelivery(p, d) {
				return
			}
		}
	}
}

func (r *nativeTCPRelay) writeDelivery(p *nativeTCPPeer, d nativeTCPDelivery) bool {
	defer r.adjustEvidence(d.source, 0, -1)
	if binary.LittleEndian.Uint16(d.frame[:2]) == 4 {
		if d.source != p || !r.authorize(p.key, p.conn.RemoteAddr().(*net.TCPAddr).IP) {
			r.observe(d, "drop", "heartbeat_authorization_denied")
			return true
		}
	} else {
		route, allowed := r.forwardRoute(d.source.key, p.key)
		if !allowed || route != d.route {
			reason := "route_denied"
			if allowed {
				reason = "route_changed"
			}
			r.observe(d, "drop", reason)
			r.emit("forward_dropped")
			return true
		}
	}
	r.mu.Lock()
	active := r.peers[p.key] == p && r.peers[d.source.key] == d.source
	r.mu.Unlock()
	if !active {
		r.observe(d, "drop", "identity_replaced")
		return true
	}
	p.conn.SetWriteDeadline(time.Now().Add(nativeTCPWriteTimeout))
	frame := d.frame
	for len(frame) > 0 {
		n, err := p.conn.Write(frame)
		if err != nil || n == 0 {
			r.observe(d, "write_failed", "write_failed")
			r.emit("write_failed")
			return false
		}
		frame = frame[n:]
	}
	// A successful Write is transport evidence, not proof of client consumption.
	r.observe(d, "tx", "")
	if d.sample {
		r.controlSample(d, "written")
	}
	return true
}

// removeLocked compares instances: an old reader/writer must not erase a replacement.
func (r *nativeTCPRelay) removeLocked(p *nativeTCPPeer) {
	if !r.conns[p] {
		return
	}
	delete(r.conns, p)
	if r.peers[p.key] == p {
		delete(r.peers, p.key)
	}
	close(p.done)
	p.conn.Close()
}

func (r *nativeTCPRelay) remove(p *nativeTCPPeer) {
	r.mu.Lock()
	r.removeLocked(p)
	r.mu.Unlock()
}

func (r *nativeTCPRelay) Disconnect(key uint32) {
	r.mu.Lock()
	for p := range r.conns {
		if p.key == key {
			r.removeLocked(p)
		}
	}
	r.mu.Unlock()
}

func (r *nativeTCPRelay) Close() {
	r.closeOnce.Do(func() {
		r.mu.Lock()
		r.closed = true
		r.listener.Close()
		for p := range r.conns {
			r.removeLocked(p)
		}
		r.mu.Unlock()
	})
	r.wg.Wait()
}
