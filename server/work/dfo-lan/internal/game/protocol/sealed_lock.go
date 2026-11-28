package protocol

import (
	"encoding/binary"
	"fmt"
)

// DecodeSealedLockUse reads the native CMD208 two-slot request.
func DecodeSealedLockUse(p []byte) (uint16, uint16, error) {
	if len(p) < 4 {
		return 0, 0, fmt.Errorf("sealed lock request too short")
	}

	slot, materialSlot := binary.LittleEndian.Uint16(p), binary.LittleEndian.Uint16(p[2:])
	if slot < 2 || slot == 0xffff || materialSlot != 0xffff {
		return 0, 0, fmt.Errorf("invalid sealed lock source or material slot")
	}
	return slot, materialSlot, nil
}

// SealedLockSuccess is CMD208's native result sequence. Each row is a
// display-only item with slot FFFF; the actual items are committed separately.
// The shared CMD reader consumes just the status byte on success (1459A1D11).
func SealedLockSuccess(sourceSlot, materialSlot uint16, rewards []BoosterGrantedItem) ([]byte, error) {
	if sourceSlot < 2 || sourceSlot == 0xffff || materialSlot != 0xffff || len(rewards) != 2 {
		return nil, fmt.Errorf("invalid sealed lock result")
	}
	p := []byte{1}
	p = add16(p, sourceSlot)
	p = add16(p, materialSlot)
	p = add16(p, uint16(len(rewards)))
	for _, reward := range rewards {
		if reward.Template == 0 || reward.Count == 0 {
			return nil, fmt.Errorf("invalid sealed lock reward")
		}
		row := OrdinaryItem(0xffff, reward.Template, reward.Count)
		p = append(p, row[:]...)
	}
	return append(p, 0), nil
}
