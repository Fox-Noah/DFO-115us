package protocol

import (
	"encoding/binary"
	"fmt"
)

// CMD429 sender145AE95E0: u16 slot, u8 inventory space, u16 zero,
// u8 selected option. Caller145147E80 supplies space0 (bag) or3 (worn).
// ACK handler145146BD0 consumes only the shared status/error convention.
type MagicSealChangeRequest struct {
	Slot   uint16
	Space  byte
	Option byte
}

func DecodeMagicSealChange(p []byte) (MagicSealChangeRequest, error) {
	var r MagicSealChangeRequest
	if len(p) < 6 || len(p) > 21 {
		return r, fmt.Errorf("magic seal change requires six bytes and zero padding")
	}
	if binary.LittleEndian.Uint16(p[3:5]) != 0 {
		return r, fmt.Errorf("magic seal change reserved field")
	}

	r = MagicSealChangeRequest{binary.LittleEndian.Uint16(p), p[2], p[5]}
	if r.Slot == 0xffff || (r.Space != 0 && r.Space != 3) || r.Option >= 3 {
		return r, fmt.Errorf("invalid magic seal change target")
	}
	return r, nil
}
