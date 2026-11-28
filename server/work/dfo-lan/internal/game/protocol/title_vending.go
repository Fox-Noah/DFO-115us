package protocol

import (
	"encoding/binary"
	"fmt"
)

const TitleVendingCommand = 215

// The type-5 machine sender 1466EB3E0 writes table 6, group 1, the
// coin's inventory slot and the number of draws, in that order.
func DecodeTitleVending(p []byte) (slot uint16, draws byte, err error) {
	if len(p) != 11 && len(p) != 16 {
		return 0, 0, fmt.Errorf("invalid vending request size %d", len(p))
	}
	if binary.LittleEndian.Uint32(p) != 6 || binary.LittleEndian.Uint32(p[4:]) != 1 {
		return 0, 0, fmt.Errorf("unsupported vending table or group")
	}
	slot, draws = binary.LittleEndian.Uint16(p[8:]), p[10]
	if slot < 2 || slot >= 0x8000 || (draws != 1 && draws != 10) {
		return 0, 0, fmt.Errorf("invalid vending slot or draw count")
	}
	return slot, draws, nil
}

// The ACK router consumes only the status byte on success. The ACK215 reader
// 1452A0850 then reads the currency slot, remaining count and reward rows.
// Each title row ends with the drawn quantity and an extra u32 for type <= 11.
func TitleVendingSuccess(slot uint16, remaining uint32, rewards [][CurrentItemRecordSize]byte) []byte {
	p := add16([]byte{1}, slot)
	p = binary.LittleEndian.AppendUint32(p, remaining)
	p = add16(p, uint16(len(rewards)))
	for _, reward := range rewards {
		p = append(p, 0)
		p = append(p, reward[:]...)
		p = binary.LittleEndian.AppendUint32(p, 1)
		p = binary.LittleEndian.AppendUint32(p, 0)
	}
	return p
}
