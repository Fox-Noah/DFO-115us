package protocol

import (
	"encoding/binary"
	"fmt"
)

// CNRDUdpIdentify::sendIdentyfyPacket, 14663C4EE..14663C5F6, writes
// C2: network type u8, two IPv4 values, network-order port, MTU u32,
// then a u32-length byte string (146D76080). The string is opaque and
// must never authorize a session, character, or party.
type ClientUDPEndpoint115 struct {
	NetworkType byte
	IP          [4]byte
	SecondaryIP [4]byte
	Port        uint16
	MTU         uint32
	Label       []byte
}

func DecodeClientUDPEndpoint115(p []byte) (ClientUDPEndpoint115, error) {
	var r ClientUDPEndpoint115
	if len(p) < 19 {
		return r, fmt.Errorf("short native UDP identification")
	}
	n := uint64(binary.LittleEndian.Uint32(p[15:19]))
	if n > uint64(len(p)-19) {
		return r, fmt.Errorf("invalid native UDP identification string")
	}
	if err := raidBodySize(p, 19+int(n)); err != nil {
		return r, err
	}
	r.NetworkType = p[0]
	copy(r.IP[:], p[1:5])
	copy(r.SecondaryIP[:], p[5:9])
	r.Port = binary.BigEndian.Uint16(p[9:11])
	r.MTU = binary.LittleEndian.Uint32(p[11:15])
	r.Label = append([]byte(nil), p[19:19+int(n)]...)
	return r, nil
}
