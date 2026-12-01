package protocol

import (
	"encoding/binary"
	"fmt"
)

// Monster collection wire contract, recovered from official capture
// 20261006-165615 (gf115) and confirmed field-by-field against the PVF
// monstercollection source tables:
//
//	CMD2023  MONSTER_COLLECTION_UPGRADE_PROCESS request:
//	         u32 collection_no + u32 zero (8 bytes total).
//	CMD2023  reply: u8 status + u32 collection_no + u32 new_level + 7-byte
//	         trailer. The trailer is session noise the client never reads
//	         (same shape as the CMD34 tail), so it is emitted as zeros.
//	NOTI2204 UPDATE_MONSTER_PIECE_DATA (32 bytes): u32 flag=1 +
//	         u32 collection_no + u32 piece_no + u32 consumed_count +
//	         u32 zero + 12-byte trailer. piece_no/consumed_count are the
//	         grade row the upgrade just spent (e.g. coll 442 level 1->2
//	         consumed piece 2207 x5 and the frame carries 2207/5).
//	NOTI2201 UPDATE_MONSTER_COLLECTION_INFO: u32 collection_no + u32 level +
//	         u32 piece_rows + piece_rows * (u32 piece_no, u32 held_count) +
//	         trailer padding the frame to a 16-byte boundary. Rows list every
//	         held piece of the collection, not only the changed one.
//	NOTI2200 MONSTER_COLLECTION_INFO: u32 record_count + records of
//	         u32 collection_no + u32 level + u32 piece_rows +
//	         piece_rows * (u32 piece_no, u32 held_count). Only collections
//	         with progress (level>0 or any held piece) appear; the captured
//	         snapshot had 277 of 489 catalogued collections.
//	NOTI2202 MONSTER_COLLECTION_GROUP_REWARD_INFO: u32 row_count + rows of
//	         u32 group_no + u8 tier_rows + tier_rows * (u8 claimed, u8 tier)
//	         + u8 flag. Only groups with at least one achieved reward tier
//	         appear (verified: captured rows matched sum(levels)>=threshold
//	         exactly for all 14 groups).

type MonsterCollectionPieceCount struct {
	Piece uint32
	Count uint32
}

type MonsterCollectionRecord struct {
	Collection uint32
	Level      uint32
	Pieces     []MonsterCollectionPieceCount
}

// DecodeMonsterCollectionUpgrade reads the CMD2023 request body.
func DecodeMonsterCollectionUpgrade(p []byte) (uint32, error) {
	if len(p) < 8 {
		return 0, fmt.Errorf("monster collection upgrade request too short")
	}
	return binary.LittleEndian.Uint32(p), nil
}

// MonsterCollectionUpgradeReply is the CMD2023 reply: status, the collection
// and the level it now stands at, then a zeroed 7-byte trailer matching the
// 16-byte official frame.
func MonsterCollectionUpgradeReply(ok bool, collection, level uint32) []byte {
	p := make([]byte, 16)
	if ok {
		p[0] = 1
	}
	binary.LittleEndian.PutUint32(p[1:], collection)
	binary.LittleEndian.PutUint32(p[5:], level)
	return p
}

// UpdateMonsterPieceData is NOTI2204: which piece the last upgrade consumed
// and how much it cost.
func UpdateMonsterPieceData(collection, piece, consumed uint32) []byte {
	p := make([]byte, 32)
	binary.LittleEndian.PutUint32(p, 1)
	binary.LittleEndian.PutUint32(p[4:], collection)
	binary.LittleEndian.PutUint32(p[8:], piece)
	binary.LittleEndian.PutUint32(p[12:], consumed)
	return p
}

// UpdateMonsterCollectionInfo is NOTI2201: the refreshed per-collection row.
// The body carries the same unread trailer the CMD34/2023 frames do - a
// random stamp followed by zeros - but it is padded so the whole frame lands
// on a 16-byte boundary while always leaving room for the 5-byte stamp: the
// captured 3-row body is 48B (36+12), the 4-row body 64B (44+20) and the
// 5-row body 64B (52+12). Emitting zeros reproduces the length exactly.
func UpdateMonsterCollectionInfo(collection, level uint32, pieces []MonsterCollectionPieceCount) []byte {
	p := make([]byte, 0, 16+8*len(pieces)+21)
	p = binary.LittleEndian.AppendUint32(p, collection)
	p = binary.LittleEndian.AppendUint32(p, level)
	p = binary.LittleEndian.AppendUint32(p, uint32(len(pieces)))
	for _, row := range pieces {
		p = binary.LittleEndian.AppendUint32(p, row.Piece)
		p = binary.LittleEndian.AppendUint32(p, row.Count)
	}
	pad := 16 - len(p)%16
	if pad < 5 {
		pad += 16
	}
	return append(p, make([]byte, pad)...)
}

// MonsterCollectionInfo is NOTI2200: the full progress snapshot pushed in the
// character-entry burst. Only progressed records are passed in.
func MonsterCollectionInfo(records []MonsterCollectionRecord) []byte {
	n := 4
	for _, r := range records {
		n += 12 + 8*len(r.Pieces)
	}
	p := make([]byte, 0, n)
	p = binary.LittleEndian.AppendUint32(p, uint32(len(records)))
	for _, r := range records {
		p = binary.LittleEndian.AppendUint32(p, r.Collection)
		p = binary.LittleEndian.AppendUint32(p, r.Level)
		p = binary.LittleEndian.AppendUint32(p, uint32(len(r.Pieces)))
		for _, row := range r.Pieces {
			p = binary.LittleEndian.AppendUint32(p, row.Piece)
			p = binary.LittleEndian.AppendUint32(p, row.Count)
		}
	}
	return p
}

// MonsterCollectionGroupReward is one NOTI2202 row: the tiers a group has
// achieved and whether each is already claimed.
type MonsterCollectionGroupReward struct {
	Group uint32
	// Tiers pairs (claimed, tier) for every achieved tier in ascending order.
	Tiers [][2]byte
}

// MonsterCollectionGroupRewardInfo is NOTI2202.
func MonsterCollectionGroupRewardInfo(rows []MonsterCollectionGroupReward) []byte {
	n := 4
	for _, r := range rows {
		n += 6 + 2*len(r.Tiers)
	}
	p := make([]byte, 0, n)
	p = binary.LittleEndian.AppendUint32(p, uint32(len(rows)))
	for _, r := range rows {
		p = binary.LittleEndian.AppendUint32(p, r.Group)
		p = append(p, byte(len(r.Tiers)))
		for _, t := range r.Tiers {
			p = append(p, t[0], t[1])
		}
		p = append(p, 0)
	}
	return p
}
