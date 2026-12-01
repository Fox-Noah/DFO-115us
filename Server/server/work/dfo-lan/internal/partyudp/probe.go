package partyudp

import (
	"encoding/binary"
	"net"
	"sync"
	"time"
)

type Probe struct {
	conns   [2]*net.UDPConn
	mu      sync.Mutex
	allowed map[string]time.Time
	wg      sync.WaitGroup
	window  time.Time
	replies int
}

func ListenProbe(first, second *net.UDPAddr) (*Probe, error) {
	p := &Probe{allowed: make(map[string]time.Time)}
	for i, addr := range []*net.UDPAddr{first, second} {
		conn, err := net.ListenUDP("udp4", addr)
		if err != nil {
			p.Close()
			return nil, err
		}
		p.conns[i] = conn
		p.wg.Add(1)
		go p.read(conn)
	}
	return p, nil
}

func (p *Probe) Ports() (uint16, uint16) {
	return uint16(p.conns[0].LocalAddr().(*net.UDPAddr).Port), uint16(p.conns[1].LocalAddr().(*net.UDPAddr).Port)
}

func (p *Probe) Allow(ip net.IP) {
	if ip.To4() == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for key, until := range p.allowed {
		if !now.Before(until) {
			delete(p.allowed, key)
		}
	}
	ips := []net.IP{ip}
	if ip.IsLoopback() {
		addrs, _ := net.InterfaceAddrs()
		for _, addr := range addrs {
			if local, ok := addr.(*net.IPNet); ok && local.IP.To4() != nil {
				ips = append(ips, local.IP)
			}
		}
	}
	for _, candidate := range ips {
		key := candidate.String()
		if _, exists := p.allowed[key]; exists || len(p.allowed) < 8192 {
			p.allowed[key] = now.Add(time.Minute)
		}
	}
}

func (p *Probe) read(conn *net.UDPConn) {
	defer p.wg.Done()
	buf := make([]byte, 65535)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if n != 1 || buf[0] != 1 || addr.IP.To4() == nil {
			continue
		}
		p.mu.Lock()
		now := time.Now()
		until := p.allowed[addr.IP.String()]
		if now.Sub(p.window) >= time.Second {
			p.window, p.replies = now, 0
		}
		allowed := now.Before(until) && p.replies < 256
		if allowed {
			p.replies++
		}
		p.mu.Unlock()
		if !allowed {
			continue
		}
		var reply [7]byte
		reply[0] = 2
		// Native 14663B390 applies htonl/htons after reading little-endian integers.
		binary.LittleEndian.PutUint32(reply[1:5], binary.BigEndian.Uint32(addr.IP.To4()))
		binary.LittleEndian.PutUint16(reply[5:], uint16(addr.Port))
		_, _ = conn.WriteToUDP(reply[:], addr)
	}
}

func (p *Probe) Close() {
	for _, conn := range p.conns {
		if conn != nil {
			_ = conn.Close()
		}
	}
	p.wg.Wait()
}
