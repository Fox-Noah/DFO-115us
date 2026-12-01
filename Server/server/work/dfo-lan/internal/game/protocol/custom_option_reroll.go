package protocol

import (
	"encoding/binary"
	"fmt"
)

const CustomOptionRerollOpcode uint16 = 2054

// Native 142037E40/142038194 sends a 21-byte body, including an
// uninitialized 13-byte prefix before space, slot, template and lock mask.
// CMD2054 encryption rounds that body to 24 bytes.
// Its ACK callback 14202A710 consumes the common status/error reply only.
type CustomOptionRerollRequest struct {
	Space    byte
	Slot     uint16
	Template uint32
	Locked   byte
}

func DecodeCustomOptionReroll(p []byte) (CustomOptionRerollRequest, error) {
	var r CustomOptionRerollRequest
	if len(p) != 24 {
		return r, fmt.Errorf("custom option reroll requires 24 decrypted bytes")
	}
	r = CustomOptionRerollRequest{p[13], binary.LittleEndian.Uint16(p[14:16]), binary.LittleEndian.Uint32(p[16:20]), p[20]}
	if (r.Space != 0 && r.Space != 3) || r.Slot == 0xffff || r.Template == 0 || r.Locked&0xc0 != 0 {
		return r, fmt.Errorf("invalid custom option reroll target")
	}
	return r, nil
}
