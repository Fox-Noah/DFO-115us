package partyudp

import (
	"net"
	"testing"
	"time"
)

func TestNativeProbeRenewsAtCapacity(t *testing.T) {
	p := &Probe{allowed: make(map[string]time.Time)}
	until := time.Now().Add(time.Second)
	for i := 0; i < 8192; i++ {
		p.allowed[net.IPv4(10, 0, byte(i>>8), byte(i)).String()] = until
	}
	p.Allow(net.IPv4(10, 0, 0, 1))
	if !p.allowed["10.0.0.1"].After(until) {
		t.Fatal("existing source was not renewed at capacity")
	}
	p.Allow(net.IPv4(192, 0, 2, 1))
	if len(p.allowed) != 8192 {
		t.Fatal("allowlist exceeded capacity")
	}
	if _, ok := p.allowed["192.0.2.1"]; ok {
		t.Fatal("new source admitted at capacity")
	}
}

func TestNativeProbeExpiredAndRateLimited(t *testing.T) {
	p, err := ListenProbe(&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	c, err := net.DialUDP("udp4", nil, p.conns[0].LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, expired := range []bool{true, false} {
		p.mu.Lock()
		p.window, p.replies = time.Now(), 256
		if expired {
			p.allowed["127.0.0.1"] = time.Now().Add(-time.Second)
			p.replies = 0
		} else {
			p.allowed["127.0.0.1"] = time.Now().Add(time.Minute)
		}
		p.mu.Unlock()
		_, _ = c.Write([]byte{1})
		_ = c.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		var body [8]byte
		if _, err = c.Read(body[:]); err == nil {
			t.Fatalf("replied despite expired=%v", expired)
		}
	}
}
