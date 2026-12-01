package partyudp

import (
	"bytes"
	"dfolan/internal/party"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

func nativeTCPTestFrame(kind uint16, src, dst, reserved uint32, payload []byte) []byte {
	b := make([]byte, nativeTCPHeader+len(payload))
	binary.LittleEndian.PutUint16(b, kind)
	binary.LittleEndian.PutUint32(b[2:], uint32(len(b)))
	binary.LittleEndian.PutUint32(b[6:], src)
	binary.LittleEndian.PutUint32(b[10:], dst)
	binary.LittleEndian.PutUint32(b[14:], reserved)
	copy(b[18:], payload)
	return b
}

func nativeTCPTestRelay(t *testing.T, auth func(uint32, net.IP) bool, allow func(uint32, uint32) bool) *nativeTCPRelay {
	t.Helper()
	r, err := listenNativeTCP(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}, auth, func(a, b uint32) (nativeTCPRoute, bool) { return nativeTCPRoute{}, allow(a, b) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

func nativeTCPTestDial(t *testing.T, r *nativeTCPRelay) *net.TCPConn {
	t.Helper()
	c, err := net.DialTCP("tcp", nil, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(r.Port())})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(3 * time.Second))
	return c
}

func nativeTCPTestWrite(t *testing.T, c *net.TCPConn, b []byte) {
	t.Helper()
	for len(b) > 0 {
		n, err := c.Write(b)
		if err != nil {
			t.Fatal(err)
		}
		b = b[n:]
	}
}

func nativeTCPTestWait(t *testing.T, r *nativeTCPRelay, predicate func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		r.mu.Lock()
		ok := predicate()
		r.mu.Unlock()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("relay state timed out")
		}
		time.Sleep(time.Millisecond)
	}
}

func nativeTCPTestRegister(t *testing.T, r *nativeTCPRelay, key uint32) *net.TCPConn {
	t.Helper()
	c := nativeTCPTestDial(t, r)
	nativeTCPTestWrite(t, c, nativeTCPTestFrame(0, key, key, 0, nil))
	nativeTCPTestWait(t, r, func() bool { return r.peers[key] != nil })
	return c
}

func nativeTCPTestClosed(t *testing.T, c *net.TCPConn) {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var b [1]byte
	n, err := c.Read(b[:])
	if n != 0 || err == nil {
		t.Fatalf("expected closed connection, n=%d err=%v", n, err)
	}
	if e, ok := err.(net.Error); ok && e.Timeout() {
		t.Fatal("connection remained open")
	}
}

func TestNativeTCPControlSampleScopeAndLimit(t *testing.T) {
	payload, err := hex.DecodeString("0201f00a00000800a4a4a4ac84acbca40fbc5ccd")
	if err != nil {
		t.Fatal(err)
	}
	frame := nativeTCPTestFrame(1, 1, 2, 0, payload)
	r := &nativeTCPRelay{event: func(map[string]any) {}}
	p := &nativeTCPPeer{}
	route := nativeTCPRoute{room: uint16(1)}
	if r.sampleControlLocked(p, route, frame) || p.controlSamples != 0 {
		t.Fatal("ordinary party must not be sampled")
	}
	route.room = &ExternalGroup{}
	for _, candidate := range [][]byte{nil, frame[:18], append([]byte(nil), frame...)} {
		if len(candidate) == len(frame) {
			candidate[24] = 7
		}
		if r.sampleControlLocked(p, route, candidate) {
			t.Fatal("unrelated frame sampled")
		}
	}
	for i := 0; i < 64; i++ {
		if !r.sampleControlLocked(p, route, frame) {
			t.Fatalf("sample %d refused", i)
		}
	}
	if r.sampleControlLocked(p, route, frame) || p.controlSamples != 64 {
		t.Fatal("capture limit not enforced")
	}
	r.event = nil
	if r.sampleControlLocked(&nativeTCPPeer{}, route, frame) {
		t.Fatal("sampling without event sink")
	}
}

func TestNativeTCPControlSampleForwarding(t *testing.T) {
	payload, err := hex.DecodeString("0201f00a00000800a4a4a4ac84acbca40fbc5ccd")
	if err != nil {
		t.Fatal(err)
	}
	group := &ExternalGroup{}
	events := make(chan map[string]any, 8)
	r, err := listenNativeTCP(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}, func(uint32, net.IP) bool { return true }, func(a, b uint32) (nativeTCPRoute, bool) {
		return nativeTCPRoute{from: party.Lease{Actor: uint16(a), Generation: 1}, to: party.Lease{Actor: uint16(b), Generation: 1}, room: group}, true
	}, func(e map[string]any) {
		if e["kind"] == "raid_native_tcp_control_sample" {
			events <- e
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	a, b := nativeTCPTestRegister(t, r, 1), nativeTCPTestRegister(t, r, 2)
	frame := nativeTCPTestFrame(1, 1, 2, 0, payload)
	nativeTCPTestWrite(t, a, frame)
	got, err := readNativeTCPFrame(b)
	if err != nil || !bytes.Equal(got, frame) {
		t.Fatalf("capture changed forwarding: %x, %v", got, err)
	}
	stages := map[any]bool{}
	for len(stages) < 2 {
		select {
		case e := <-events:
			if e["hex"] != hex.EncodeToString(frame) || e["from_actor"] != uint16(1) || e["to_actor"] != uint16(2) {
				t.Fatalf("wrong sample: %+v", e)
			}
			stages[e["stage"]] = true
		case <-time.After(3 * time.Second):
			t.Fatal("missing capture stage")
		}
	}
	if !stages["received"] || !stages["written"] {
		t.Fatalf("wrong stages: %+v", stages)
	}
}

func TestNativeTCPFramingAndBidirectional(t *testing.T) {
	var r *nativeTCPRelay
	auth := func(k uint32, ip net.IP) bool {
		r.mu.Lock()
		r.mu.Unlock()
		return (k == 11 || k == 22) && ip.IsLoopback()
	}
	allow := func(a, b uint32) bool {
		r.mu.Lock()
		r.mu.Unlock()
		return (a == 11 && b == 22) || (a == 22 && b == 11)
	}
	r = nativeTCPTestRelay(t, auth, allow)
	b := nativeTCPTestRegister(t, r, 22)
	a := nativeTCPTestDial(t, r)
	reg := nativeTCPTestFrame(0, 11, 11, 0xabcdef01, nil)
	first := nativeTCPTestFrame(1, 11, 22, 0xffffffff, []byte{0, 1, 2, 255})
	second := nativeTCPTestFrame(1, 11, 22, 7, bytes.Repeat([]byte{0x91}, nativeTCPMaxDataFrame-nativeTCPHeader))
	nativeTCPTestWrite(t, a, reg[:3])
	nativeTCPTestWrite(t, a, reg[3:13])
	// Coalesce the registration tail with multiple frames, splitting the last body.
	wire := append(append(append([]byte{}, reg[13:]...), first...), second...)
	nativeTCPTestWrite(t, a, wire[:len(wire)-3])
	nativeTCPTestWrite(t, a, wire[len(wire)-3:])
	for _, want := range [][]byte{first, second} {
		got, err := readNativeTCPFrame(b)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatal("forward modified frame")
		}
	}
	reverse := nativeTCPTestFrame(1, 22, 11, 99, []byte("opaque encrypted bytes"))
	nativeTCPTestWrite(t, b, reverse)
	got, err := readNativeTCPFrame(a)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, reverse) {
		t.Fatal("reverse forward modified frame or fabricated ACK")
	}
}

func TestNativeTCPHeartbeatAndOpaqueAggregate(t *testing.T) {
	r := nativeTCPTestRelay(t, func(uint32, net.IP) bool { return true }, func(a, b uint32) bool { return a != b })
	a := nativeTCPTestRegister(t, r, 1)
	ping := nativeTCPTestFrame(4, 1, 1, 0, []byte{0x78, 0x56, 0x34, 0x12})
	nativeTCPTestWrite(t, a, ping)
	if got, err := readNativeTCPFrame(a); err != nil || !bytes.Equal(got, ping) {
		t.Fatalf("native heartbeat echo: %x %v", got, err)
	}
	b := nativeTCPTestRegister(t, r, 2)
	aggregate := nativeTCPTestFrame(5, 1, 2, 3, bytes.Repeat([]byte{0x9a}, nativeTCPMaxFrame-nativeTCPHeader))
	nativeTCPTestWrite(t, a, aggregate)
	if got, err := readNativeTCPFrame(b); err != nil || !bytes.Equal(got, aggregate) {
		t.Fatalf("opaque aggregate forwarding changed: bytes=%d %v", len(got), err)
	}
}

func TestNativeTCPRejects(t *testing.T) {
	cases := []struct {
		name       string
		registered bool
		frame      []byte
	}{
		{"unauthorized", false, nativeTCPTestFrame(0, 99, 99, 0, nil)},
		{"zero_key", false, nativeTCPTestFrame(0, 0, 0, 0, nil)},
		{"registration_destination", false, nativeTCPTestFrame(0, 1, 2, 0, nil)},
		{"registration_payload", false, nativeTCPTestFrame(0, 1, 1, 0, []byte{1})},
		{"forward_before_registration", false, nativeTCPTestFrame(1, 1, 2, 0, nil)},
		{"different_team", true, nativeTCPTestFrame(1, 1, 3, 0, nil)},
		{"spoof_source", true, nativeTCPTestFrame(1, 2, 1, 0, nil)},
		{"empty_aggregate_type5", true, nativeTCPTestFrame(5, 1, 2, 0, nil)},
		{"short_ping", true, nativeTCPTestFrame(4, 1, 1, 0, nil)},
		{"foreign_ping", true, nativeTCPTestFrame(4, 1, 2, 0, make([]byte, 4))},
		{"oversized_data", true, nativeTCPTestFrame(1, 1, 2, 0, make([]byte, nativeTCPMaxDataFrame-nativeTCPHeader+1))},
		{"unknown_type", true, nativeTCPTestFrame(19, 1, 2, 0, nil)},
		{"second_registration", true, nativeTCPTestFrame(0, 1, 1, 0, nil)},
	}
	for _, size := range []uint32{0, 17, nativeTCPMaxFrame + 1, 0xffffffff} {
		f := nativeTCPTestFrame(1, 1, 2, 0, nil)
		binary.LittleEndian.PutUint32(f[2:], size)
		cases = append(cases, struct {
			name       string
			registered bool
			frame      []byte
		}{fmt.Sprintf("length_%d", size), true, f})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := nativeTCPTestRelay(t, func(k uint32, ip net.IP) bool { return k >= 1 && k <= 3 && ip.IsLoopback() }, func(a, b uint32) bool { return a == 1 && b == 2 })
			var c *net.TCPConn
			if tc.registered {
				c = nativeTCPTestRegister(t, r, 1)
			} else {
				c = nativeTCPTestDial(t, r)
			}
			nativeTCPTestWrite(t, c, tc.frame)
			nativeTCPTestClosed(t, c)
		})
	}
}

func TestNativeTCPDuplicateDisconnectAndReplacement(t *testing.T) {
	r := nativeTCPTestRelay(t, func(uint32, net.IP) bool { return true }, func(uint32, uint32) bool { return true })
	original := nativeTCPTestRegister(t, r, 1)
	duplicate := nativeTCPTestDial(t, r)
	nativeTCPTestWrite(t, duplicate, nativeTCPTestFrame(0, 1, 1, 42, nil))
	nativeTCPTestClosed(t, duplicate)
	target := nativeTCPTestRegister(t, r, 2)
	frame := nativeTCPTestFrame(1, 1, 2, 55, []byte("still original"))
	nativeTCPTestWrite(t, original, frame)
	if got, err := readNativeTCPFrame(target); err != nil || !bytes.Equal(got, frame) {
		t.Fatalf("duplicate evicted original: %v", err)
	}
	r.mu.Lock()
	old := r.peers[1]
	r.mu.Unlock()
	r.Disconnect(1)
	nativeTCPTestClosed(t, original)
	replacement := nativeTCPTestRegister(t, r, 1)
	r.remove(old) // Late cleanup must not erase the replacement.
	nativeTCPTestWrite(t, replacement, frame)
	if got, err := readNativeTCPFrame(target); err != nil || !bytes.Equal(got, frame) {
		t.Fatalf("replacement lost: %v", err)
	}
}

func TestNativeTCPCloseAllConnections(t *testing.T) {
	r := nativeTCPTestRelay(t, func(uint32, net.IP) bool { return true }, func(uint32, uint32) bool { return true })
	registered := nativeTCPTestRegister(t, r, 1)
	pending := nativeTCPTestDial(t, r)
	nativeTCPTestWrite(t, pending, []byte{0, 0, 18})
	nativeTCPTestWait(t, r, func() bool { return len(r.conns) == 2 })
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); r.Close() }()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not join workers")
	}
	nativeTCPTestClosed(t, registered)
	nativeTCPTestClosed(t, pending)
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.peers) != 0 || len(r.conns) != 0 || len(r.pending) != 0 {
		t.Fatal("Close retained connections")
	}
}

func TestNativeTCPRegistrationDeadlineAndAdmission(t *testing.T) {
	r := nativeTCPTestRelay(t, func(uint32, net.IP) bool { return true }, func(uint32, uint32) bool { return true })
	for i := 0; i < nativeTCPPendingLimit; i++ {
		nativeTCPTestDial(t, r)
	}
	nativeTCPTestWait(t, r, func() bool { return len(r.conns) == nativeTCPPendingLimit })
	excess := nativeTCPTestDial(t, r)
	nativeTCPTestClosed(t, excess)
	// No registration bytes: the fixed five-second deadline must release admission.
	nativeTCPTestWaitDeadline := time.Now().Add(nativeTCPRegisterTimeout + 2*time.Second)
	for {
		r.mu.Lock()
		n := len(r.conns)
		r.mu.Unlock()
		if n == 0 {
			break
		}
		if time.Now().After(nativeTCPTestWaitDeadline) {
			t.Fatal("registration deadline did not release pending connections")
		}
		time.Sleep(10 * time.Millisecond)
	}
	nativeTCPTestRegister(t, r, 1)
}

func TestNativeTCPDisconnectDuringAuthorization(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	r := nativeTCPTestRelay(t, func(uint32, net.IP) bool { close(entered); <-release; return true }, func(uint32, uint32) bool { return true })
	c := nativeTCPTestDial(t, r)
	nativeTCPTestWrite(t, c, nativeTCPTestFrame(0, 1, 1, 0, nil))
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("authorization not called")
	}
	r.Disconnect(1)
	close(release)
	nativeTCPTestClosed(t, c)
	nativeTCPTestWait(t, r, func() bool { return len(r.conns) == 0 && len(r.peers) == 0 })
}

func TestNativeTCPRevokesQueuedForward(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	r := nativeTCPTestRelay(t, func(uint32, net.IP) bool { return true }, func(uint32, uint32) bool { mu.Lock(); defer mu.Unlock(); calls++; return calls == 1 })
	source := nativeTCPTestRegister(t, r, 1)
	target := nativeTCPTestRegister(t, r, 2)
	nativeTCPTestWrite(t, source, nativeTCPTestFrame(1, 1, 2, 0, []byte("revoked")))
	target.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	var b [1]byte
	if n, err := target.Read(b[:]); n != 0 || err == nil {
		t.Fatal("forward survived lease revocation")
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 2 {
		t.Fatalf("allowForward calls=%d", calls)
	}
}

func TestNativeTCPBoundedQueueAndEvents(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	dropped := make(chan struct{}, 1)
	var once sync.Once
	var mu sync.Mutex
	calls := 0
	r, err := listenNativeTCP(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)},
		func(uint32, net.IP) bool { return true },
		func(uint32, uint32) (nativeTCPRoute, bool) {
			mu.Lock()
			calls++
			n := calls
			mu.Unlock()
			if n == 2 {
				close(entered)
				<-release
			}
			return nativeTCPRoute{}, true
		},
		func(event map[string]any) {
			// Transport evidence is structured but never includes wire identities
			// or payloads (the separately scoped control sample is unchanged).
			nativeTCPTestSafeEvent(t, event)
			if event["state"] == "forward_dropped" {
				select {
				case dropped <- struct{}{}:
				default:
				}
			}
		})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	// Unblock callbacks before cleanup waits for workers, including on failure.
	defer once.Do(func() { close(release) })
	source := nativeTCPTestRegister(t, r, 1)
	target := nativeTCPTestRegister(t, r, 2)
	frame := nativeTCPTestFrame(1, 1, 2, 0, []byte("bounded"))
	nativeTCPTestWrite(t, source, frame)
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("writer did not enter callback")
	}
	for i := 0; i < nativeTCPQueueLimit+1; i++ {
		nativeTCPTestWrite(t, source, frame)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("full queue did not drop excess frame")
	}
	r.mu.Lock()
	queued := len(r.peers[2].out)
	r.mu.Unlock()
	if queued != nativeTCPQueueLimit {
		t.Fatalf("queue length = %d", queued)
	}
	once.Do(func() { close(release) })
	for i := 0; i < nativeTCPQueueLimit+1; i++ {
		got, err := readNativeTCPFrame(target)
		if err != nil || !bytes.Equal(got, frame) {
			t.Fatalf("queued frame %d: %v", i, err)
		}
	}
}

func TestNativeTCPDropsQueuedFrameAcrossMembershipGeneration(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	generation, calls := uint64(1), 0
	r, err := listenNativeTCP(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)},
		func(uint32, net.IP) bool { return true },
		func(uint32, uint32) (nativeTCPRoute, bool) {
			mu.Lock()
			calls++
			n := calls
			mu.Unlock()
			if n == 2 {
				close(entered)
				<-release
			}
			mu.Lock()
			defer mu.Unlock()
			return nativeTCPRoute{room: uint16(2), fromGeneration: generation, toGeneration: generation}, true
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	var once sync.Once
	defer once.Do(func() { close(release) })
	a := nativeTCPTestRegister(t, r, 1)
	b := nativeTCPTestRegister(t, r, 2)
	nativeTCPTestWrite(t, a, nativeTCPTestFrame(1, 1, 2, 0, []byte("old party")))
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("writer did not reach generation check")
	}
	mu.Lock()
	generation++
	mu.Unlock()
	once.Do(func() { close(release) })
	current := nativeTCPTestFrame(1, 1, 2, 0, []byte("new party"))
	nativeTCPTestWrite(t, a, current)
	if got, err := readNativeTCPFrame(b); err != nil || !bytes.Equal(got, current) {
		t.Fatalf("stale delivery survived or current delivery lost: %x %v", got, err)
	}
}

func TestNativeTCPTruncatedFrame(t *testing.T) {
	r := nativeTCPTestRelay(t, func(uint32, net.IP) bool { return true }, func(uint32, uint32) bool { return true })
	c := nativeTCPTestRegister(t, r, 1)
	frame := nativeTCPTestFrame(1, 1, 2, 0, []byte{1, 2})
	nativeTCPTestWrite(t, c, frame[:len(frame)-1])
	c.CloseWrite()
	nativeTCPTestClosed(t, c)
	if _, err := readNativeTCPFrame(bytes.NewReader(frame[:len(frame)-1])); err != io.ErrUnexpectedEOF {
		t.Fatalf("truncated error=%v", err)
	}
}

// Explicit field allowlists catch accidental logging of wire keys, addresses,
// ciphertext or arbitrary errors containing endpoints.
func nativeTCPTestSafeEvent(t *testing.T, e map[string]any) {
	t.Helper()
	allowed := " kind state "
	switch e["kind"] {
	case "party_native_tcp":
	case "party_native_tcp_frame":
		allowed += "stage reason connection_id from_connection_id to_connection_id correlation frame_seq frame_kind size flow from_actor to_actor from_generation to_generation from_route_generation to_route_generation "
	case "party_native_tcp_summary":
		allowed += "reason connection_id rx_frames rx_bytes routed_frames routed_bytes tx_frames tx_bytes written_frames written_bytes heartbeat_rx heartbeat_tx rejected_frames dropped_frames write_failures reasons "
	default:
		t.Errorf("unexpected transport event kind: %v", e["kind"])
	}
	for k := range e {
		if !bytes.Contains([]byte(allowed), []byte(" "+k+" ")) {
			t.Errorf("unexpected transport field %s", k)
		}
	}
}

type nativeTCPTestEvidence struct {
	mu     sync.Mutex
	events []map[string]any
	wake   chan struct{}
}

func (s *nativeTCPTestEvidence) record(e map[string]any) {
	s.mu.Lock()
	s.events = append(s.events, e)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *nativeTCPTestEvidence) snapshot() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any(nil), s.events...)
}

func (s *nativeTCPTestEvidence) wait(t *testing.T, predicate func(map[string]any) bool) map[string]any {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		for _, e := range s.snapshot() {
			if predicate(e) {
				return e
			}
		}
		select {
		case <-s.wake:
		case <-timer.C:
			t.Fatal("transport evidence timed out")
		}
	}
}

func nativeTCPTestEvidenceRelay(t *testing.T, route func(uint32, uint32) (nativeTCPRoute, bool)) (*nativeTCPRelay, *nativeTCPTestEvidence) {
	t.Helper()
	s := &nativeTCPTestEvidence{wake: make(chan struct{}, 1)}
	var r *nativeTCPRelay
	var err error
	r, err = listenNativeTCP(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}, func(uint32, net.IP) bool { return true }, route, func(e map[string]any) {
		// Exercise callback re-entry for every new frame and summary event.
		r.mu.Lock()
		r.mu.Unlock()
		nativeTCPTestSafeEvent(t, e)
		s.record(e)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r, s
}

func nativeTCPTestRoute(a, b uint32) (nativeTCPRoute, bool) {
	return nativeTCPRoute{
		from:           party.Lease{Actor: uint16(a + 100), Generation: 7},
		to:             party.Lease{Actor: uint16(b + 100), Generation: 9},
		fromGeneration: 11, toGeneration: 13, room: uint16(1),
	}, true
}

func TestNativeTCPTransportEvidenceBidirectional(t *testing.T) {
	r, s := nativeTCPTestEvidenceRelay(t, nativeTCPTestRoute)
	a, b := nativeTCPTestRegister(t, r, 10101), nativeTCPTestRegister(t, r, 20202)
	r.mu.Lock()
	aID, bID := r.peers[10101].id, r.peers[20202].id
	r.mu.Unlock()
	if aID == 0 || bID == 0 || aID == bID || aID == 10101 || bID == 20202 {
		t.Fatal("connection IDs must be distinct relay-local IDs")
	}
	for _, kind := range []uint16{1, 5} {
		for _, dir := range []struct {
			from, to *net.TCPConn
			src, dst uint32
		}{
			{a, b, 10101, 20202}, {b, a, 20202, 10101},
		} {
			frame := nativeTCPTestFrame(kind, dir.src, dir.dst, 42, []byte("non-38-byte opaque frame"))
			nativeTCPTestWrite(t, dir.from, frame)
			if got, err := readNativeTCPFrame(dir.to); err != nil || !bytes.Equal(got, frame) {
				t.Fatalf("forward: %x %v", got, err)
			}
		}
	}
	ping := nativeTCPTestFrame(4, 10101, 10101, 0, make([]byte, 4))
	nativeTCPTestWrite(t, a, ping)
	if got, err := readNativeTCPFrame(a); err != nil || !bytes.Equal(got, ping) {
		t.Fatalf("heartbeat: %x %v", got, err)
	}
	r.Close()
	events := s.snapshot()
	stages := map[string]map[string]map[string]any{}
	for _, e := range events {
		if e["kind"] != "party_native_tcp_frame" {
			continue
		}
		id := e["correlation"].(string)
		if stages[id] == nil {
			stages[id] = map[string]map[string]any{}
		}
		stage := e["stage"].(string)
		if stages[id][stage] != nil {
			t.Fatalf("duplicate frame event: %+v", e)
		}
		stages[id][stage] = e
	}
	dataTX, heartbeatTX := 0, 0
	for _, byStage := range stages {
		tx := byStage["tx"]
		if tx == nil {
			continue // Registration has rx only; never a fabricated ACK.
		}
		rx := byStage["rx"]
		if rx == nil || rx["size"] != tx["size"] || rx["frame_kind"] != tx["frame_kind"] || rx["connection_id"] != tx["connection_id"] {
			t.Fatalf("rx/tx correlation mismatch: %+v", byStage)
		}
		if tx["frame_kind"] == uint16(4) {
			heartbeatTX++
			if tx["flow"] != "heartbeat" || byStage["route"] != nil || tx["to_connection_id"] != tx["from_connection_id"] {
				t.Fatalf("heartbeat mistaken for forwarding: %+v", byStage)
			}
			continue
		}
		dataTX++
		route := byStage["route"]
		if route == nil || tx["flow"] != "data" {
			t.Fatalf("missing route evidence: %+v", byStage)
		}
		for _, field := range []string{"from_connection_id", "to_connection_id", "from_actor", "to_actor", "from_generation", "to_generation", "from_route_generation", "to_route_generation", "size"} {
			if route[field] != tx[field] {
				t.Fatalf("route/tx %s mismatch: %+v", field, byStage)
			}
		}
		src, dst := uint32(10101), uint32(20202)
		wantTo := bID
		if tx["connection_id"] == bID {
			src, dst, wantTo = dst, src, aID
		}
		if tx["to_connection_id"] != wantTo || tx["from_actor"] != uint16(src+100) || tx["to_actor"] != uint16(dst+100) || tx["from_generation"] != uint64(7) || tx["to_generation"] != uint64(9) {
			t.Fatalf("wrong actor lease or connection: %+v", tx)
		}
	}
	if dataTX != 4 || heartbeatTX != 1 {
		t.Fatalf("data tx=%d heartbeat tx=%d", dataTX, heartbeatTX)
	}
	for _, id := range []uint64{aID, bID} {
		summary := s.wait(t, func(e map[string]any) bool {
			return e["kind"] == "party_native_tcp_summary" && e["reason"] == "closed" && e["connection_id"] == id
		})
		if summary["tx_frames"] != uint64(2) || summary["routed_frames"] != uint64(2) || summary["write_failures"] != uint64(0) {
			t.Fatalf("wrong final counts: %+v", summary)
		}
		wantHeartbeat := uint64(0)
		if id == aID {
			wantHeartbeat = 1
		}
		if summary["heartbeat_tx"] != wantHeartbeat || summary["heartbeat_rx"] != wantHeartbeat || summary["rx_frames"] != 3+wantHeartbeat || summary["written_frames"] != 2+wantHeartbeat || summary["written_bytes"] != summary["tx_bytes"].(uint64)+uint64(len(ping))*wantHeartbeat {
			t.Fatalf("heartbeat/registration counts: %+v", summary)
		}
	}
}

func TestNativeTCPTransportEvidenceLimitAndSummary(t *testing.T) {
	r, s := nativeTCPTestEvidenceRelay(t, nativeTCPTestRoute)
	a, b := nativeTCPTestRegister(t, r, 1), nativeTCPTestRegister(t, r, 2)
	r.mu.Lock()
	id := r.peers[1].id
	r.mu.Unlock()
	const count = nativeTCPSummaryInterval + 9
	frame := nativeTCPTestFrame(5, 1, 2, 0, []byte("opaque"))
	for i := 0; i < count; i++ {
		nativeTCPTestWrite(t, a, frame)
		if got, err := readNativeTCPFrame(b); err != nil || !bytes.Equal(got, frame) {
			t.Fatalf("frame %d: %v", i, err)
		}
	}
	// A post-limit drop must also be counted even without a detailed event.
	nativeTCPTestWrite(t, a, nativeTCPTestFrame(1, 1, 3, 0, []byte("missing")))
	periodic := s.wait(t, func(e map[string]any) bool {
		return e["kind"] == "party_native_tcp_summary" && e["connection_id"] == id && e["reason"] == "periodic" && e["rx_frames"].(uint64) > nativeTCPDetailLimit
	})
	if periodic["rx_bytes"].(uint64) == 0 {
		t.Fatal("periodic summary lost byte counts")
	}
	// Read-side EOF follows the last complete frame, avoiding a close/read race.
	a.CloseWrite()
	summary := s.wait(t, func(e map[string]any) bool {
		return e["kind"] == "party_native_tcp_summary" && e["connection_id"] == id && e["reason"] == "closed"
	})
	r.Close()
	if summary["rx_frames"] != uint64(count+2) || summary["rx_bytes"] != uint64(nativeTCPHeader+count*len(frame)+nativeTCPHeader+len("missing")) || summary["routed_frames"] != uint64(count) || summary["routed_bytes"] != uint64(count*len(frame)) || summary["tx_frames"] != uint64(count) || summary["tx_bytes"] != uint64(count*len(frame)) || summary["dropped_frames"] != uint64(1) || summary["reasons"].(map[string]uint64)["target_missing"] != 1 {
		t.Fatalf("unsampled totals inaccurate: %+v", summary)
	}
	counts := map[string]int{}
	finals := 0
	for _, e := range s.snapshot() {
		if e["connection_id"] != id {
			continue
		}
		if e["kind"] == "party_native_tcp_frame" {
			counts[e["stage"].(string)]++
			if e["frame_seq"].(uint64) > nativeTCPDetailLimit {
				t.Fatal("detail cap exceeded")
			}
		}
		if e["kind"] == "party_native_tcp_summary" && e["reason"] == "closed" {
			finals++
		}
	}
	if counts["rx"] != nativeTCPDetailLimit || counts["route"] != nativeTCPDetailLimit-1 || counts["tx"] != nativeTCPDetailLimit-1 || finals != 1 {
		t.Fatalf("detail/final event counts: %+v finals=%d", counts, finals)
	}
}

func TestNativeTCPTransportEvidenceFailures(t *testing.T) {
	for _, mode := range []string{"route_denied", "target_missing", "route_changed", "identity_replaced", "write_failed", "writer_route_denied", "invalid_frame"} {
		t.Run(mode, func(t *testing.T) {
			var r *nativeTCPRelay
			var mu sync.Mutex
			calls := 0
			routeFn := func(a, b uint32) (nativeTCPRoute, bool) {
				mu.Lock()
				calls++
				n := calls
				mu.Unlock()
				route, allowed := nativeTCPTestRoute(a, b)
				if mode == "route_denied" || (mode == "writer_route_denied" && n == 2) {
					return nativeTCPRoute{}, false
				}
				if n == 2 {
					switch mode {
					case "route_changed":
						route.fromGeneration++
					case "identity_replaced":
						r.Disconnect(a)
					case "write_failed":
						r.mu.Lock()
						p := r.peers[b]
						r.mu.Unlock()
						// Shut down only the server's write half. Its reader and
						// identity remain active, making Write fail deterministically.
						if err := p.conn.CloseWrite(); err != nil {
							t.Errorf("CloseWrite: %v", err)
						}
					}
				}
				return route, allowed
			}
			var s *nativeTCPTestEvidence
			r, s = nativeTCPTestEvidenceRelay(t, routeFn)
			a := nativeTCPTestRegister(t, r, 1)
			if mode != "target_missing" {
				nativeTCPTestRegister(t, r, 2)
			}
			r.mu.Lock()
			id := r.peers[1].id
			r.mu.Unlock()
			kind := uint16(1)
			if mode == "invalid_frame" {
				kind = 19
			}
			frame := nativeTCPTestFrame(kind, 1, 2, 0, []byte("opaque failure case"))
			nativeTCPTestWrite(t, a, frame)
			reason := mode
			if mode == "writer_route_denied" {
				reason = "route_denied"
			}
			failure := s.wait(t, func(e map[string]any) bool {
				return e["kind"] == "party_native_tcp_frame" && e["reason"] == reason
			})
			if failure["size"] != len(frame) || failure["connection_id"] != id {
				t.Fatalf("bad failure evidence: %+v", failure)
			}
			r.Close()
			summary := s.wait(t, func(e map[string]any) bool {
				return e["kind"] == "party_native_tcp_summary" && e["reason"] == "closed" && e["connection_id"] == id
			})
			wantReject, wantDrop, wantWrite, wantRoute := uint64(0), uint64(1), uint64(0), uint64(1)
			if mode == "route_denied" || mode == "invalid_frame" {
				wantReject, wantDrop, wantRoute = 1, 0, 0
			} else if mode == "target_missing" {
				wantRoute = 0
			} else if mode == "write_failed" {
				wantWrite = 1
			}
			if summary["rx_frames"] != uint64(2) || summary["rx_bytes"] != uint64(nativeTCPHeader+len(frame)) || summary["rejected_frames"] != wantReject || summary["dropped_frames"] != wantDrop || summary["routed_frames"] != wantRoute || summary["write_failures"] != wantWrite || summary["tx_frames"] != uint64(0) || summary["tx_bytes"] != uint64(0) || summary["reasons"].(map[string]uint64)[reason] != 1 {
				t.Fatalf("bad failure counters: %+v", summary)
			}
			for _, e := range s.snapshot() {
				if e["kind"] == "party_native_tcp_frame" && e["stage"] == "tx" {
					t.Fatalf("failure produced tx: %+v", e)
				}
			}
		})
	}
}

func TestNativeTCPTransportEvidenceUnsampledFailures(t *testing.T) {
	for _, reason := range []string{"route_denied", "write_failed"} {
		t.Run(reason, func(t *testing.T) {
			var r *nativeTCPRelay
			var mu sync.Mutex
			calls := 0
			routeFn := func(a, b uint32) (nativeTCPRoute, bool) {
				mu.Lock()
				calls++
				n := calls
				mu.Unlock()
				if reason == "route_denied" && n == 2*nativeTCPDetailLimit+1 {
					return nativeTCPRoute{}, false
				}
				if reason == "write_failed" && n == 2*nativeTCPDetailLimit+2 {
					r.mu.Lock()
					p := r.peers[b]
					r.mu.Unlock()
					if err := p.conn.CloseWrite(); err != nil {
						t.Errorf("CloseWrite: %v", err)
					}
				}
				return nativeTCPTestRoute(a, b)
			}
			var s *nativeTCPTestEvidence
			r, s = nativeTCPTestEvidenceRelay(t, routeFn)
			a, b := nativeTCPTestRegister(t, r, 1), nativeTCPTestRegister(t, r, 2)
			r.mu.Lock()
			id := r.peers[1].id
			r.mu.Unlock()
			frame := nativeTCPTestFrame(5, 1, 2, 0, []byte("past detail cap"))
			for i := 0; i < nativeTCPDetailLimit; i++ {
				nativeTCPTestWrite(t, a, frame)
				if _, err := readNativeTCPFrame(b); err != nil {
					t.Fatal(err)
				}
			}
			nativeTCPTestWrite(t, a, frame)
			state := "forward_rejected"
			if reason == "write_failed" {
				state = "write_failed"
			}
			s.wait(t, func(e map[string]any) bool { return e["state"] == state })
			r.Close()
			summary := s.wait(t, func(e map[string]any) bool {
				return e["kind"] == "party_native_tcp_summary" && e["connection_id"] == id && e["reason"] == "closed"
			})
			if summary["rx_frames"] != uint64(nativeTCPDetailLimit+2) || summary["rx_bytes"] != uint64(nativeTCPHeader+(nativeTCPDetailLimit+1)*len(frame)) || summary["tx_frames"] != uint64(nativeTCPDetailLimit) || summary["tx_bytes"] != uint64(nativeTCPDetailLimit*len(frame)) || summary["reasons"].(map[string]uint64)[reason] != 1 {
				t.Fatalf("unsampled failure totals: %+v", summary)
			}
			if reason == "write_failed" && summary["write_failures"] != uint64(1) || reason == "route_denied" && summary["rejected_frames"] != uint64(1) {
				t.Fatalf("unsampled failure not counted: %+v", summary)
			}
			for _, e := range s.snapshot() {
				if e["kind"] == "party_native_tcp_frame" && e["reason"] == reason {
					t.Fatalf("failure after detail cap should only appear in summary: %+v", e)
				}
			}
		})
	}
}

func TestNativeTCPTransportEvidenceQueueFullAndClose(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	calls := 0
	r, s := nativeTCPTestEvidenceRelay(t, func(a, b uint32) (nativeTCPRoute, bool) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 2 {
			close(entered)
			<-release
		}
		return nativeTCPTestRoute(a, b)
	})
	defer once.Do(func() { close(release) })
	a := nativeTCPTestRegister(t, r, 1)
	nativeTCPTestRegister(t, r, 2)
	r.mu.Lock()
	id := r.peers[1].id
	r.mu.Unlock()
	frame := nativeTCPTestFrame(1, 1, 2, 0, []byte("bounded evidence"))
	nativeTCPTestWrite(t, a, frame)
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("writer not blocked")
	}
	for i := 0; i < nativeTCPQueueLimit+1; i++ {
		nativeTCPTestWrite(t, a, frame)
	}
	// The queue-full frame is beyond the detail cap; synchronize with the legacy
	// state event and verify the unsampled reason in the final summary.
	s.wait(t, func(e map[string]any) bool { return e["state"] == "forward_dropped" })
	r.Disconnect(2)
	once.Do(func() { close(release) })
	r.Close()
	summary := s.wait(t, func(e map[string]any) bool {
		return e["kind"] == "party_native_tcp_summary" && e["reason"] == "closed" && e["connection_id"] == id
	})
	reasons := summary["reasons"].(map[string]uint64)
	if summary["rx_frames"] != uint64(nativeTCPQueueLimit+3) || summary["routed_frames"] != uint64(nativeTCPQueueLimit+1) || summary["dropped_frames"] != uint64(nativeTCPQueueLimit+2) || summary["tx_frames"] != uint64(0) || reasons["queue_full"] != 1 || reasons["identity_replaced"] < 1 || reasons["identity_replaced"]+reasons["connection_closed"] != nativeTCPQueueLimit+1 {
		t.Fatalf("queue/drain counts wrong: %+v", summary)
	}
}
