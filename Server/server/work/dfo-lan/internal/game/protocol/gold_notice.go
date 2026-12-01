package protocol

import (
	"fmt"
)

// GoldGainNotice builds the NOTI544 (ENUM_NOTIPACKET_UPDATE_GOLD_ONLY) body:
// a single u16 gold gain.
//
// The current DFO.exe registers this reader (0x1452bb5bc -> 0x1459a3dd0 ->
// 0x1452ba440) for NOTI 0x220=544; it consumes only a u16, then feeds the
// system channel (0x145fef4c0, r9d=0x11) with dstr 1177 ("%u" gold). The
// thousand-separator formatter is 0x146ea1f20. Values outside 1..32767 are
// refused because the reader compares u16 (`jl` at 0x1452ba483) and the
// sign-aware range cannot carry the whole wallet; larger gains sync through
// the transaction ACK balance field instead.
func GoldGainNotice(amount uint32) ([]byte, error) {
	if amount == 0 || amount > 0x7fff {
		return nil, fmt.Errorf("gold gain notice requires 1..32767, got %d", amount)
	}
	return add16(nil, uint16(amount)), nil
}
