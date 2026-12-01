package protocol

import "fmt"

// CMD34 reply layout, recovered from the native reader at 0x14527AA60 and the
// gf115 20261006-165615 capture:
//
//	u8  status (1 = applied)
//	u16 quest id
//	u8  quest-type flag (the PVF [type] code)
//	u32 experience
//	[u8 count + rows {u8 space, u16 slot, u32 count}]  flag 0 or 25 only
//	u8  sub-operation (0 = none; 1/2/10/20/21/22/29 select extra sections)
//	u8  reward count
//	count x 19-byte rows {u16 slot, u32 template, u32 data, u8, u16, u32, u8, u8}
//
// A flag of 0 or 25 makes the reader consume the spent-item list before the
// sub-operation byte; every other flag skips it, so the flag and the presence
// of that list must be emitted consistently. In a reward row the data field
// carries the stack amount for stackables and the awarded gold increment for the
// slot-0/template-0 wallet row; equipment rows carry the constant marker
// QuestFinishedEquipmentData because the reader forces the displayed count to
// 1 for that kind. The captured responses end with ~5-12 bytes the reader
// never consumes; they are omitted here. The committed NOTI13 refresh that
// follows the reply remains the inventory authority.
const QuestFinishedEquipmentData = 0xB4BA

// QuestFinishedReward is one inline reward row of the CMD34 reply. Slot is the
// destination bag slot (0 for the wallet row), Template the item identity
// (0 = gold), and Data the amount for stackables/gold or the equipment marker.
type QuestFinishedReward struct {
	Slot     uint16
	Template uint32
	Data     uint32
}

// QuestFinishedConsume is one spent-item row of the flag-0/25 consumed list.
// Space selects the client-side manager (0 = ordinary bag), Slot the bag slot
// that held the stack, and Count the amount removed from it.
type QuestFinishedConsume struct {
	Space byte
	Slot  uint16
	Count uint32
}

// QuestFinished emits the terminal completion reply with its inline reward
// rows. flag comes from the quest's PVF [type] via quest.FinishKindFlag; when
// it is 0 or 25 the consumed list is serialized before the sub-operation byte.
func QuestFinished(qid uint16, flag byte, gain uint32, consumed []QuestFinishedConsume, rewards []QuestFinishedReward) ([]byte, error) {
	if qid == 0 || qid == 65535 {
		return nil, fmt.Errorf("invalid finished quest")
	}
	if len(consumed) > 255 || len(rewards) > 255 {
		return nil, fmt.Errorf("quest finish row count out of bounds")
	}
	p := add16([]byte{1}, qid)
	p = add32(append(p, flag), gain)
	if flag == 0 || flag == 25 {
		p = append(p, byte(len(consumed)))
		for _, c := range consumed {
			p = add16(append(p, c.Space), c.Slot)
			p = add32(p, c.Count)
		}
	}
	p = append(p, 0, byte(len(rewards)))
	for _, r := range rewards {
		p = add16(p, r.Slot)
		p = add32(p, r.Template)
		p = append(add32(p, r.Data), 0, 0, 0, 0, 0, 0, 0, 0, 0)
	}
	return p, nil
}
