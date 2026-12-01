package protocol

import (
	"encoding/binary"
	"fmt"
)

// ExpertExtractionRequest is the C2S body of CMD408
// (ENUM_CMDPACKET_EXPERT_EXTRACTION). Capture gf115_20261006-175258 shows
// seven 16-byte requests issued back to back at the expert-job store:
//
//	01 42 00 00 | u32 slot | zeros
//
// The first u16 (0x4201 = u8 mode 1 + u8 0x42) selects the extraction
// machine context; only one variant was observed, so the byte is parsed but
// not interpreted. The u32 names the bag slot holding the item to extract.
type ExpertExtractionRequest struct {
	Mode byte
	Tool byte
	Slot uint32
}

func DecodeExpertExtraction(p []byte) (ExpertExtractionRequest, error) {
	var r ExpertExtractionRequest
	if len(p) < 8 {
		return r, fmt.Errorf("short expert extraction request")
	}
	r.Mode = p[0]
	r.Tool = p[1]
	r.Slot = binary.LittleEndian.Uint32(p[4:8])
	if r.Slot == 0 {
		return r, fmt.Errorf("invalid expert extraction slot")
	}

	return r, nil
}

// ExpertExtractionSuccess builds the S2C408 body observed in the capture:
//
//	u8 status=1 + u8 0 + u16 source slot + u8 reward count
//	+ count x (u16 destination slot + u32 template + u32 count)
//	+ u32 tag + u8 tail, zero-padded to a 32-byte minimum.
//
// The destination slot is where the rewarded stack actually lives after the
// commit (bag slot, or the fixed account-storage slot for pinned materials).
// The tag/tail pair is the same unread random trailer other loot replies
// carry; the client never consumes it, so it stays zeroed.
func ExpertExtractionSuccess(slot uint32, rewards []DisjointRewardEntry) ([]byte, error) {
	if slot == 0 || slot > 0xFFFF {
		return nil, fmt.Errorf("invalid expert extraction slot")
	}
	if len(rewards) == 0 || len(rewards) > 255 {
		return nil, fmt.Errorf("invalid expert extraction rewards")
	}
	buf := []byte{1, 0}
	buf = add16(buf, uint16(slot))
	buf = append(buf, byte(len(rewards)))
	for _, rw := range rewards {
		buf = add16(buf, rw.Slot)
		buf = add32(buf, rw.Template)
		buf = add32(buf, rw.Count)
	}
	buf = append(buf, 0, 0, 0, 0, 0) // u32 tag + u8 tail, zeroed
	for len(buf) < 32 {
		buf = append(buf, 0)
	}
	return buf, nil
}
