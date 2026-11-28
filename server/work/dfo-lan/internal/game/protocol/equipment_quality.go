package protocol

import (
	"encoding/binary"
	"fmt"
)

// Native145AE9DA0 writes15 bytes, padded to16: target slot/template/space,
// box slot, operation mode, box container, and the optional selector.
type EquipmentQualityRequest struct {
	Slot           uint16
	Template       uint32
	Space          byte
	BoxSlot        uint16
	Mode, BoxSpace byte
	Selector       uint32
}

func DecodeEquipmentQuality(p []byte) (EquipmentQualityRequest, error) {
	var r EquipmentQualityRequest
	if len(p) != 16 || p[15] != 0 {
		return r, fmt.Errorf("invalid equipment quality request length or padding")
	}
	r = EquipmentQualityRequest{binary.LittleEndian.Uint16(p), binary.LittleEndian.Uint32(p[2:]), p[6], binary.LittleEndian.Uint16(p[7:]), p[9], p[10], binary.LittleEndian.Uint32(p[11:])}
	if r.Template == 0 || r.BoxSlot == 0 || (r.Space != 0 && r.Space != 3) || r.Mode != 0 || r.BoxSpace != 0 || r.Selector != 0 {
		return r, fmt.Errorf("unsupported equipment quality operation")
	}
	return r, nil
}

// 145292FF0 reads the consumed box slot, absolute remaining stack and result1.
// Equipment itself must be refreshed before this callback rebuilds its window.
func EquipmentQualitySuccess(slot uint16, remaining uint32) []byte {
	p := binary.LittleEndian.AppendUint16([]byte{1}, slot)
	p = binary.LittleEndian.AppendUint32(p, remaining)
	return binary.LittleEndian.AppendUint16(p, 1)
}
