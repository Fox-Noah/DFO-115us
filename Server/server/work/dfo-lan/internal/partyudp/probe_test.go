package partyudp

import (
	"encoding/hex"
	"net"
	"testing"
	"time"
)

func TestNativeProbeObservedEndpoint(t *testing.T) {
	p, err := ListenProbe(&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.Allow(net.IPv4(127, 0, 0, 1))
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, server := range p.conns {
		if _, err = c.WriteToUDP([]byte{1}, server.LocalAddr().(*net.UDPAddr)); err != nil {
			t.Fatal(err)
		}
		_ = c.SetReadDeadline(time.Now().Add(time.Second))
		var body [32]byte
		n, _, e := c.ReadFromUDP(body[:])
		if e != nil {
			t.Fatal(e)
		}
		port := c.LocalAddr().(*net.UDPAddr).Port
		want := []byte{2, 1, 0, 0, 127, byte(port), byte(port >> 8)}
		if hex.EncodeToString(body[:n]) != hex.EncodeToString(want) {
			t.Fatalf("reply %x want %x", body[:n], want)
		}
	}
	for _, body := range [][]byte{{}, {1, 1}, {5}, {6}, {2}, make([]byte, 4096)} {
		_, _ = c.WriteToUDP(body, p.conns[0].LocalAddr().(*net.UDPAddr))
	}
	_ = c.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	var buf [32]byte
	if _, _, err = c.ReadFromUDP(buf[:]); err == nil {
		t.Fatal("replied to unsupported probe")
	}
}

func TestNativeProbeRequiresGameConnection(t *testing.T) {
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
	_, _ = c.Write([]byte{1})
	_ = c.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	var buf [32]byte
	if _, err = c.Read(buf[:]); err == nil {
		t.Fatal("unregistered source received a reply")
	}
}
