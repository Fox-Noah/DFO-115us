package protocol

import (
	"encoding/binary"
	"fmt"
)

type QuestInteractionRequest struct {
	ID       uint16
	Answer   byte
	GoalMask uint32
}

// 144f69530 writes marker33, u16 quest, u32 zero and the zero-based answer.
// The nine logical bytes occupy a padded16-byte request. Ordinary triggers
// use the same command with answer zero. The kind-6 death consumer instead
// calls1451a0370 with one source row bit (0x10,0x20,0x40), then zero extra
// and zero tail bytes. Kind25's collection/NPC consumers also use row0/row1
// through144F67ED0; GoalMask is a condition row, not exclusively a hunt hit.
func DecodeQuestInteraction(p []byte) (QuestInteractionRequest, error) {
	var r QuestInteractionRequest
	if len(p) != 16 || binary.LittleEndian.Uint16(p) != 33 {
		return r, fmt.Errorf("unsupported quest check request")
	}
	r.ID = binary.LittleEndian.Uint16(p[2:])
	r.GoalMask = binary.LittleEndian.Uint32(p[4:])
	r.Answer = p[8]
	if r.ID == 0 || r.ID == 65535 {
		return r, fmt.Errorf("invalid quest check ID")
	}
	if r.GoalMask != 0 && (r.GoalMask != 0x10 && r.GoalMask != 0x20 && r.GoalMask != 0x40 || r.Answer != 0) {
		return r, fmt.Errorf("unsupported quest goal hit fields")
	}
	for _, v := range p[9:] {
		if v != 0 {
			return r, fmt.Errorf("unsupported quest check fields")
		}
	}
	return r, nil
}
