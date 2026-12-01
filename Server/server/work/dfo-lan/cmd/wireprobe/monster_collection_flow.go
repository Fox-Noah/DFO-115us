package main

import (
	"context"
	"crypto/sha256"
	"dfolan/internal/catalog"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"time"
)

// Monster collection state lives inside the character JSON under
// "monster_collection": per-collection upgrade levels, per-piece held counts
// and per-group claimed reward tiers. Pieces are collection-side counters,
// not bag items: the linked stackable ids never appear in any captured
// packet, and the official upgrade path consumes pieces without a NOTI13/14
// inventory update.
type monsterCollectionState struct {
	Levels  map[string]uint32   `json:"levels,omitempty"`
	Pieces  map[string]uint32   `json:"pieces,omitempty"`
	Claimed map[string][]uint32 `json:"claimed,omitempty"`
}

func monsterCollectionKey(no uint32) string { return strconv.FormatUint(uint64(no), 10) }

func readMonsterCollectionState(raw json.RawMessage) (monsterCollectionState, error) {
	var s monsterCollectionState
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return s, err
	}
	if fields == nil {
		return s, fmt.Errorf("character state is not an object")
	}
	if v := fields["monster_collection"]; v != nil {
		if err := json.Unmarshal(v, &s); err != nil {
			return s, err
		}
	}
	if s.Levels == nil {
		s.Levels = map[string]uint32{}
	}
	if s.Pieces == nil {
		s.Pieces = map[string]uint32{}
	}
	if s.Claimed == nil {
		s.Claimed = map[string][]uint32{}
	}
	return s, nil
}

func writeMonsterCollectionState(raw json.RawMessage, s monsterCollectionState) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, fmt.Errorf("character state is not an object")
	}
	v, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	fields["monster_collection"] = v
	return json.Marshal(fields)
}

func (s monsterCollectionState) level(no uint32) uint32 { return s.Levels[monsterCollectionKey(no)] }
func (s monsterCollectionState) pieces(no uint32) uint32 {
	return s.Pieces[monsterCollectionKey(no)]
}
func (s monsterCollectionState) claimed(group, tier uint32) bool {
	for _, t := range s.Claimed[monsterCollectionKey(group)] {
		if t == tier {
			return true
		}
	}
	return false
}

// heldPieces lists a collection's pieces with count>0, ascending by piece no,
// matching the NOTI2201 row order in the capture.
func heldCollectionPieces(c *catalog.MonsterCollection, s monsterCollectionState, coll uint32) []protocol.MonsterCollectionPieceCount {
	var out []protocol.MonsterCollectionPieceCount
	for _, p := range c.CollectionPieces(coll) {
		if n := s.pieces(p.No); n > 0 {
			out = append(out, protocol.MonsterCollectionPieceCount{Piece: p.No, Count: n})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Piece < out[j].Piece })
	return out
}

// groupRewardRows builds the NOTI2202 rows: for each catalog group, progress
// is the sum of collection levels; a tier is achieved when progress reaches
// its threshold. Groups with no achieved tier are omitted - the capture shows
// exactly that set.
func groupRewardRows(c *catalog.MonsterCollection, s monsterCollectionState) []protocol.MonsterCollectionGroupReward {
	var out []protocol.MonsterCollectionGroupReward
	for _, g := range c.Groups {
		tiers := c.Rewards[g.Reward]
		if len(tiers) == 0 {
			continue
		}
		var progress uint32
		for _, no := range g.Collections {
			progress += s.level(no)
		}
		var achieved [][2]byte
		for i, t := range tiers {
			if progress < t.At {
				break
			}
			tier := uint32(i + 1)
			var claimed byte
			if s.claimed(g.No, tier) {
				claimed = 1
			}
			achieved = append(achieved, [2]byte{claimed, byte(tier)})
		}
		if len(achieved) > 0 {
			out = append(out, protocol.MonsterCollectionGroupReward{Group: g.No, Tiers: achieved})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Group < out[j].Group })
	return out
}

// monsterCollectionRestore builds the entry-burst NOTI2200/2202 bodies. Only
// collections with progress appear in 2200, matching the captured snapshot.
func monsterCollectionRestore(raw json.RawMessage, c *catalog.MonsterCollection) (info, rewards []byte, err error) {
	if c == nil {
		return nil, nil, nil
	}
	s, err := readMonsterCollectionState(raw)
	if err != nil {
		return nil, nil, err
	}
	var records []protocol.MonsterCollectionRecord
	for _, e := range c.Collections {
		level := s.level(e.No)
		pieces := heldCollectionPieces(c, s, e.No)
		if level == 0 && len(pieces) == 0 {
			continue
		}
		records = append(records, protocol.MonsterCollectionRecord{Collection: e.No, Level: level, Pieces: pieces})
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Collection < records[j].Collection })
	return protocol.MonsterCollectionInfo(records), protocol.MonsterCollectionGroupRewardInfo(groupRewardRows(c, s)), nil
}

// monsterCollectionStore is the narrow commit surface the collection flows
// need - the same CommitCharacterEvent contract booster_flow uses.
type monsterCollectionStore interface {
	CommitCharacterEvent(ctx context.Context, account, id int64, version, key, model string, apply func(database.Character) (json.RawMessage, json.RawMessage, error)) (database.Character, bool, error)
}

// monsterCollectionUpgrade handles CMD2023 MONSTER_COLLECTION_UPGRADE_PROCESS.
// The server owns every check: the collection must exist, must not be maxed,
// and the piece cost of the current level must be held. All state changes
// commit inside the row-locked event transaction, and only then does the
// official packet order go out: NOTI2204 piece spend, NOTI2201 collection row,
// CMD2023 reply last.
func (w *worldSession) monsterCollectionUpgrade(store monsterCollectionStore, p []byte) ([]outboundPacket, error) {
	coll, err := protocol.DecodeMonsterCollectionUpgrade(p)
	if err != nil {
		return nil, err
	}
	reply := func(ok bool, level uint32) []outboundPacket {
		return []outboundPacket{
			{Name: "monster_collection_upgrade_reply", Kind: 1, ID: 2023, Payload: protocol.MonsterCollectionUpgradeReply(ok, coll, level)},
		}
	}
	if w == nil || w.role.ID == 0 || w.mcollection == nil || store == nil {
		return reply(false, 0), nil
	}
	entry, ok := w.mcollection.Collection(coll)
	if !ok {
		return reply(false, 0), nil
	}
	before, err := readMonsterCollectionState(w.role.State)
	if err != nil {
		return nil, err
	}
	expectedLevel := before.level(coll)
	var newLevel, usedPiece, usedCount uint32
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saved, applied, err := store.CommitCharacterEvent(ctx, w.role.AccountID, w.role.ID, w.role.ConfigVersion,
		fmt.Sprintf("monster-collection-upgrade:%d:%d", coll, expectedLevel), "monster-collection-upgrade-v1",
		func(current database.Character) (json.RawMessage, json.RawMessage, error) {
			s, err := readMonsterCollectionState(current.State)
			if err != nil {
				return nil, nil, err
			}
			level := s.level(coll)
			if level != expectedLevel {
				return nil, nil, fmt.Errorf("collection %d changed before upgrade", coll)
			}
			if int(level) >= len(entry.Grades) {
				return nil, nil, fmt.Errorf("collection %d already at max level", coll)
			}
			grade := entry.Grades[level]
			if s.pieces(grade.Piece) < grade.Count {
				return nil, nil, fmt.Errorf("collection %d: piece %d requires %d, holds %d", coll, grade.Piece, grade.Count, s.pieces(grade.Piece))
			}
			s.Pieces[monsterCollectionKey(grade.Piece)] -= grade.Count
			s.Levels[monsterCollectionKey(coll)] = level + 1
			usedPiece, usedCount, newLevel = grade.Piece, grade.Count, level+1
			state, err := writeMonsterCollectionState(current.State, s)
			if err != nil {
				return nil, nil, err
			}
			receipt, err := json.Marshal(map[string]uint32{"collection": coll, "level": newLevel, "piece": usedPiece, "count": usedCount})
			return state, receipt, err
		})
	if err != nil {
		return reply(false, 0), nil
	}
	saved.WireID = w.role.WireID
	w.role = saved
	s, err := readMonsterCollectionState(saved.State)
	if err != nil {
		return nil, err
	}
	var plan []outboundPacket
	if applied {
		plan = append(plan, outboundPacket{Name: "monster_piece_data_updated", Kind: 0, ID: 2204, Payload: protocol.UpdateMonsterPieceData(coll, usedPiece, usedCount)})
	}
	return append(plan,
		outboundPacket{Name: "monster_collection_info_updated", Kind: 0, ID: 2201, Payload: protocol.UpdateMonsterCollectionInfo(coll, s.level(coll), heldCollectionPieces(w.mcollection, s, coll))},
		outboundPacket{Name: "monster_collection_upgrade_reply", Kind: 1, ID: 2023, Payload: protocol.MonsterCollectionUpgradeReply(true, coll, s.level(coll))},
	), nil
}

// decodeMonsterCollectionGroupReward reads the CMD2024 GROUP_REWARD request.
// The family request shape mirrors CMD2023 (u32 + u32); the second field is
// the reward tier to claim, 0 meaning every achieved-but-unclaimed tier. This
// shape is inferred - no GROUP_REWARD request appeared in the capture - and
// the handler treats anything beyond the first u32 as optional.
func decodeMonsterCollectionGroupReward(p []byte) (group, tier uint32, err error) {
	if len(p) < 4 {
		return 0, 0, fmt.Errorf("monster collection reward request too short")
	}
	group = uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16 | uint32(p[3])<<24
	if len(p) >= 8 {
		tier = uint32(p[4]) | uint32(p[5])<<8 | uint32(p[6])<<16 | uint32(p[7])<<24
	}
	return group, tier, nil
}

// monsterCollectionReward handles CMD2024 MONSTER_COLLECTION_GROUP_REWARD:
// claims achieved-but-unclaimed reward tiers for a group. Rewards are granted
// into the bag through the shared award path inside the same committed event;
// the client then receives the NOTI14 slot updates, the refreshed NOTI2202
// and the reply.
func (w *worldSession) monsterCollectionReward(store monsterCollectionStore, awarder *inventory.Awarder, p []byte) ([]outboundPacket, error) {
	group, wantTier, err := decodeMonsterCollectionGroupReward(p)
	if err != nil {
		return nil, err
	}
	reply := func(ok bool, value uint32) []outboundPacket {
		body := make([]byte, 16)
		if ok {
			body[0] = 1
		}
		body[1] = byte(group)
		body[2] = byte(group >> 8)
		body[3] = byte(group >> 16)
		body[4] = byte(group >> 24)
		body[5] = byte(value)
		body[6] = byte(value >> 8)
		body[7] = byte(value >> 16)
		body[8] = byte(value >> 24)
		return []outboundPacket{
			{Name: "monster_collection_reward_reply", Kind: 1, ID: 2024, Payload: body},
		}
	}
	if w == nil || w.role.ID == 0 || w.mcollection == nil || store == nil || awarder == nil {
		return reply(false, 0), nil
	}
	var tiers []catalog.MonsterCollectionRewardTier
	var groupNo uint32
	for _, g := range w.mcollection.Groups {
		if g.No == group {
			groupNo = g.No
			tiers = w.mcollection.Rewards[g.Reward]
			break
		}
	}
	if groupNo == 0 || len(tiers) == 0 {
		return reply(false, 0), nil
	}
	var progress uint32
	var claimed []uint32
	var slots []uint16
	before, err := readMonsterCollectionState(w.role.State)
	if err != nil {
		return nil, err
	}
	// A group can be claimed again after reaching a later reward tier. Use
	// the server-owned claimed set as its revision, not a fabricated nonce.
	beforeClaimed := append([]uint32(nil), before.Claimed[monsterCollectionKey(group)]...)
	sort.Slice(beforeClaimed, func(i, j int) bool { return beforeClaimed[i] < beforeClaimed[j] })
	revision, err := json.Marshal(beforeClaimed)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saved, applied, err := store.CommitCharacterEvent(ctx, w.role.AccountID, w.role.ID, w.role.ConfigVersion,
		fmt.Sprintf("monster-collection-reward:%d:%d:%x", group, wantTier, sha256.Sum256(revision)), "monster-collection-reward-v1",
		func(current database.Character) (json.RawMessage, json.RawMessage, error) {
			s, err := readMonsterCollectionState(current.State)
			if err != nil {
				return nil, nil, err
			}
			currentClaimed := append([]uint32(nil), s.Claimed[monsterCollectionKey(group)]...)
			sort.Slice(currentClaimed, func(i, j int) bool { return currentClaimed[i] < currentClaimed[j] })
			currentRevision, err := json.Marshal(currentClaimed)
			if err != nil || string(currentRevision) != string(revision) {
				return nil, nil, fmt.Errorf("group %d changed before reward claim", group)
			}
			var g catalog.MonsterCollectionGroup
			for _, grp := range w.mcollection.Groups {
				if grp.No == group {
					g = grp
					break
				}
			}
			for _, no := range g.Collections {
				progress += s.level(no)
			}
			state := current.State
			for i, t := range tiers {
				tier := uint32(i + 1)
				if progress < t.At || s.claimed(group, tier) {
					continue
				}
				if wantTier != 0 && wantTier != tier {
					continue
				}
				if awarder != nil {
					var receipt inventory.AwardReceipt
					state, receipt, err = awarder.Grant(state, t.Item, t.Count)
					if err != nil {
						return nil, nil, fmt.Errorf("group %d tier %d grant: %w", group, tier, err)
					}
					slots = append(slots, receipt.Slots...)
				}
				s.Claimed[monsterCollectionKey(group)] = append(s.Claimed[monsterCollectionKey(group)], tier)
				claimed = append(claimed, tier)
			}
			if len(claimed) == 0 {
				return nil, nil, fmt.Errorf("group %d: nothing claimable", group)
			}
			state, err = writeMonsterCollectionState(state, s)
			if err != nil {
				return nil, nil, err
			}
			receipt, err := json.Marshal(map[string]any{"group": group, "tiers": claimed, "slots": slots})
			return state, receipt, err
		})
	if err != nil {
		return reply(false, 0), nil
	}
	saved.WireID = w.role.WireID
	w.role = saved
	var packets []outboundPacket
	if len(slots) > 0 {
		b, err := inventory.ReadBag(saved.State)
		if err == nil {
			var rows [][protocol.CurrentItemRecordSize]byte
			for _, slot := range slots {
				if row, ok := b.RowAt(slot); ok {
					rows = append(rows, row)
				}
			}
			if len(rows) > 0 {
				if body, err := protocol.InventoryUpdate(rows); err == nil {
					packets = append(packets, outboundPacket{Name: "monster_collection_reward_items", Kind: 0, ID: 14, Payload: body})
				}
			}
		}
	}
	s, err := readMonsterCollectionState(saved.State)
	if err != nil {
		return nil, err
	}
	if !applied {
		// Replay restores the actual persisted claimed set without granting
		// or reporting item deltas a second time.
		claimed = s.Claimed[monsterCollectionKey(group)]
	}
	if len(claimed) == 0 {
		return reply(false, 0), nil
	}
	packets = append(packets,
		outboundPacket{Name: "monster_collection_group_rewards", Kind: 0, ID: 2202, Payload: protocol.MonsterCollectionGroupRewardInfo(groupRewardRows(w.mcollection, s))},
		outboundPacket{Name: "monster_collection_reward_reply", Kind: 1, ID: 2024, Payload: func() []byte {
			body := make([]byte, 16)
			body[0] = 1
			for i := 0; i < 4; i++ {
				body[1+i] = byte(group >> (8 * i))
				body[5+i] = byte(claimed[len(claimed)-1] >> (8 * i))
			}
			return body
		}()},
	)
	return packets, nil
}
