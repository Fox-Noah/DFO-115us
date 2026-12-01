package protocol

import (
	"encoding/binary"
	"fmt"
)

// AirshipActionRequest is the current native CMD507 action206 request.
// It carries a protected container and an owned slot, not a template or
// destination. Slot zero can be a real quick-use belt slot; ownership belongs
// to the locked inventory check. Decoding proves neither movement nor quest use.
type AirshipActionRequest struct {
	Slot      uint16
	Container byte
}

// DecodeAirshipAction follows sender145960b70: 59 meaningful bytes. The
// existing transport can expose five trailing alignment bytes, all zero.
func DecodeAirshipAction(p []byte) (AirshipActionRequest, error) {
	var r AirshipActionRequest
	if len(p) != 59 && len(p) != 64 {
		return r, fmt.Errorf("airship action length")
	}
	r.Slot = binary.LittleEndian.Uint16(p)
	r.Container = p[2]
	if binary.LittleEndian.Uint32(p[7:11]) != 206 {
		return AirshipActionRequest{}, fmt.Errorf("unsupported airship action")
	}
	for i, b := range p {
		if i < 3 || i >= 7 && i < 11 {
			continue
		}
		if b != 0 {
			return AirshipActionRequest{}, fmt.Errorf("unsupported airship action fields")
		}
	}
	return r, nil
}
