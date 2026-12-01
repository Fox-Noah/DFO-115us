package protocol

import (
	"encoding/binary"
	"fmt"
)

// EnchantStoreRequest is the C2S body of CMD593
// (ENUM_CMDPACKET_USE_ENCHANT_STORE). Capture gf115_20261006-175258 frame
// ~31990 shows a single 16-byte request:
//
//	27 dd | 99 d1 98 00 | 02 | 00 | 0a 00 | 00 | ea 00 | 00 00 00
//
//	u16 storeRef  - the summoned store/doll handle the UI holds; the server
//	                owns no such object yet, so the value is parsed but not
//	                interpreted (the observed 0xdd27 is not echoed back).
//	u32 recipe    - the recipe scroll id (observed 10015129, the
//	                "[enchant]" expertjob recipe stackable).
//	u8  mode      - matches the recipe's [int data] cell (observed 2).
//	u8  reserved  - 0.
//	u16 target    - equipment bag slot to enchant (observed 10).
//	u8  reserved  - 0.
//	u16 card      - stackable bag slot holding the monster card (234).
//	3B  zero tail.
type EnchantStoreRequest struct {
	StoreRef   uint16
	RecipeID   uint32
	Mode       byte
	TargetSlot uint16
	CardSlot   uint16
}

func DecodeEnchantStoreRequest(p []byte) (EnchantStoreRequest, error) {
	var r EnchantStoreRequest
	if len(p) != 16 {
		return r, fmt.Errorf("invalid enchant store request length")
	}
	r.StoreRef = binary.LittleEndian.Uint16(p[0:2])
	r.RecipeID = binary.LittleEndian.Uint32(p[2:6])
	r.Mode = p[6]
	r.TargetSlot = binary.LittleEndian.Uint16(p[8:10])
	r.CardSlot = binary.LittleEndian.Uint16(p[11:13])
	if r.RecipeID == 0 || r.TargetSlot == 0 || r.CardSlot == 0 {
		return r, fmt.Errorf("invalid enchant store request")
	}

	return r, nil
}

// EnchantStoreSuccess builds the 24-byte S2C593 body observed in the same
// capture:
//
//	01 | 01 | 23 0e 00 00 | 00 | 2a 01 00 00 | 01 00 00 00 | 00 00 00 00 | tail
//
//	u8 status=1        - dispatcher-consumed success flag (a2).
//	u8 applied=1       - v15: nonzero shows the success dialog (dstr 11009).
//	u32 card           - the consumed monster card id (observed 3619).
//	u8 reserved=0.
//	u32 endurance      - v13: written into the store object and the store UI;
//	                     observed 298 = 300 initial endurance minus one roll.
//	u32 level          - v14: current enchanter level shown by the result
//	                     widget (observed 1).
//	u32 zero           - v12: appended to a result list; observed 0.
//	5B tail            - the capture shows a nonzero trailer (83 93 74 4f 3f)
//	                     the client never reads; emitted as zeros like the
//	                     other loot replies' unread tails.
func EnchantStoreSuccess(card, endurance, level uint32) ([]byte, error) {
	if card == 0 {
		return nil, fmt.Errorf("invalid enchant result card")
	}
	buf := make([]byte, 0, 24)
	buf = append(buf, 1, 1)
	buf = binary.LittleEndian.AppendUint32(buf, card)
	buf = append(buf, 0)
	buf = binary.LittleEndian.AppendUint32(buf, endurance)
	buf = binary.LittleEndian.AppendUint32(buf, level)
	buf = binary.LittleEndian.AppendUint32(buf, 0)
	return append(buf, 0, 0, 0, 0, 0), nil
}
