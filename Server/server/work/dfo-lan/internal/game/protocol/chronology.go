package protocol

import (
	"encoding/binary"
	"fmt"
)

// ChronologyTableInfo is NOTI2309 CHRONOLOGYCAL_TABLE_INFO, the story
// chronology group set the account has unlocked. Official capture
// 20261006-165615 pushes it once in the login burst (after the account
// tables) and again after every CLEAR_QUEST_TICKET refresh, always as the
// full group-index snapshot: u8 flag (consumed but unused), unsigned LE u16
// count, then LE u32 group indices.
//
// The IDs come from the current PVF n_quest/chronology/chronology.cos
// [group] [index] table, read natively by catalog.NativeChronologyGroups at
// startup. They are not a per-character clear list: the captured set stays
// constant across the whole session, including after ticket clears, so the
// server mirrors the registry the local client reads.
func ChronologyTableInfo(groups []uint32) ([]byte, error) {
	if len(groups) > 0xffff {
		return nil, fmt.Errorf("too many chronology groups")
	}
	p := binary.LittleEndian.AppendUint16([]byte{0}, uint16(len(groups)))
	for _, id := range groups {
		p = binary.LittleEndian.AppendUint32(p, id)
	}
	return p, nil
}
