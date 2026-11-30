package main

import (
	"bytes"
	"crypto/rand"
	"dfolan/internal/game/wire"
	"encoding/binary"
	"fmt"
	"net"
	"sync"
)

var loginRoutingKeys = struct {
	sync.Mutex
	owners map[uint32]*gameConnection
}{owners: make(map[uint32]*gameConnection)}

func (client *gameConnection) prepareLoginRoutingKey(raw []byte) ([]byte, error) {
	loginRoutingKeys.Lock()
	defer loginRoutingKeys.Unlock()
	key := client.loginRoutingKey
	if key == 0 {
		for {
			var material [4]byte
			if _, err := rand.Read(material[:]); err != nil {
				return nil, err
			}
			key = binary.LittleEndian.Uint32(material[:])
			if key != 0 && loginRoutingKeys.owners[key] == nil {
				break
			}
		}
	}
	response, err := rewriteLoginResponse(client.keys, raw, func(payload []byte) error {
		if len(payload) < 9 {
			return fmt.Errorf("short native login routing identity")
		}
		binary.LittleEndian.PutUint32(payload[5:9], key)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if client.gatewayRuntime != nil && client.partyUDP != nil {
		if port := client.partyUDP.NativeTCPPort(); port != 0 {
			response, err = nativeRelayLoginResponse(client.keys, response, client.partyUDP.Host(), port)
			if err != nil {
				return nil, err
			}
		}
	}
	loginRoutingKeys.owners[key] = client
	client.loginRoutingKey = key

	return response, nil
}

// nativeRelayLoginResponse replaces only the first native string and TCP port.
// Like socialLoginResponse, it rebuilds the encrypted frame when the string grows
// or shrinks, retaining the original opaque tail and envelope reserved bytes.
func nativeRelayLoginResponse(keys, raw []byte, host string, port uint16) ([]byte, error) {
	ip := net.ParseIP(host).To4()
	if ip == nil || ip.String() != host || ip.IsUnspecified() || ip.IsMulticast() || ip.Equal(net.IPv4bcast) || port == 0 {
		return nil, fmt.Errorf("invalid native relay login endpoint %q:%d", host, port)
	}
	if err := wire.ValidateServer(raw); err != nil {
		return nil, err
	}
	if raw[0] != 1 || binary.LittleEndian.Uint16(raw[1:]) != 1 || raw[11] != wire.Checksum(raw[16:]) {
		return nil, fmt.Errorf("expected native relay login frame")
	}
	p, err := wire.DecryptPayload(keys, 1, raw[16:])
	if err != nil {
		return nil, err
	}
	if len(p) < 40 || p[0] != 1 {
		return nil, fmt.Errorf("short successful native relay login payload")
	}
	n := binary.LittleEndian.Uint32(p[9:13])
	if n >= 128 || int(n) > len(p)-40 {
		return nil, fmt.Errorf("invalid native relay login host length")
	}
	oldPort := 13 + int(n)
	m := binary.LittleEndian.Uint32(p[oldPort+8 : oldPort+12])
	if m >= 128 || int(m) > len(p)-40-int(n) {
		return nil, fmt.Errorf("invalid native relay login secondary string length")
	}
	body := append([]byte{}, p[:9]...)
	body = binary.LittleEndian.AppendUint32(body, uint32(len(host)))
	body = append(body, host...)
	body = binary.LittleEndian.AppendUint32(body, uint32(port))
	body = append(body, p[oldPort+4:]...)
	cipher, err := wire.EncryptPayload(keys, 1, body)
	if err != nil {
		return nil, err
	}
	frame, err := wire.ServerFrame(1, 1, cipher)
	if err != nil {
		return nil, err
	}
	copy(frame[7:11], raw[7:11])
	copy(frame[12:16], raw[12:16])
	return frame, nil
}

func (client *gameConnection) bindLoginRoutingKey() error {
	if client.gatewayRuntime == nil || client.partyUDP == nil || client.loginRoutingBound {
		return nil
	}
	host, _, err := net.SplitHostPort(client.peer)
	if err != nil {
		return fmt.Errorf("native relay game source: %w", err)
	}
	if err := client.partyUDP.BindLogin(client.loginRoutingKey, net.ParseIP(host)); err != nil {
		return err
	}
	client.loginRoutingBound = true
	return nil
}

func (client *gameConnection) releaseLoginRoutingKey() {
	if client.loginRoutingBound && client.gatewayRuntime != nil && client.partyUDP != nil {
		client.partyUDP.UnbindLogin(client.loginRoutingKey)
		client.loginRoutingBound = false
	}
	loginRoutingKeys.Lock()
	defer loginRoutingKeys.Unlock()
	if loginRoutingKeys.owners[client.loginRoutingKey] == client {
		delete(loginRoutingKeys.owners, client.loginRoutingKey)
	}
	client.loginRoutingKey = 0

}

func rewriteLoginResponse(keys, raw []byte, patch func(payload []byte) error) ([]byte, error) {
	if err := wire.ValidateServer(raw); err != nil {
		return nil, err
	}
	if raw[0] != 1 || binary.LittleEndian.Uint16(raw[1:]) != 1 || raw[11] != wire.Checksum(raw[16:]) {
		return nil, fmt.Errorf("expected login response frame")
	}
	p, err := wire.DecryptPayload(keys, 1, raw[wire.ServerHeaderSize:])
	if err != nil {
		return nil, err
	}
	if len(p) < 5 || p[0] != 1 {
		return nil, fmt.Errorf("expected successful login payload")
	}
	if e := patch(p); e != nil {
		return nil, e
	}
	encrypted, err := wire.EncryptPayload(keys, 1, p)
	if err != nil {
		return nil, err
	}
	out := bytes.Clone(raw)
	copy(out[16:], encrypted)
	out[11] = wire.Checksum(encrypted)
	return out, nil
}
