package workflow

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
	"sync/atomic"
)

// ExtractionReceipt mirrors DisjointReceipt for the expert-extraction
// machine (CMD408): the consumed slot and the reward rows the client ack
// lists. Account-pinned materials sweep into the shared storage inside the
// same commit, exactly like the disassembly flow does.
type ExtractionReceipt struct {
	DeletedSlots []uint16                   `json:"deleted_slots"`
	Rewards      []inventory.DisjointReward `json:"rewards"`
	EventKey     string                     `json:"event_key"`
}

// Extract commits one expert extraction (CMD408): the requested item leaves
// the bag, solvent/crystal yields land through the shared reward placement,
// account-pinned materials sweep into the shared storage, and the event row
// persists in the same transaction. A fresh event key lets a later item in
// the same slot be extracted; the consumed slot is checked under the
// character lock so a retry cannot pay again for a removed item.
func (s *ItemService) Extract(
	ctx context.Context,
	role database.Character,
	slot uint32,
) (database.Character, inventory.AccountMaterials, ExtractionReceipt, bool, error) {
	var result ExtractionReceipt
	var empty inventory.AccountMaterials
	fail := func(e error) (database.Character, inventory.AccountMaterials, ExtractionReceipt, bool, error) {
		return role, empty, result, false, e
	}
	if slot == 0 || slot > 0xFFFF {
		return fail(fmt.Errorf("invalid extraction slot"))
	}
	seq := atomic.AddUint64(&shopEventSeq, 1)
	key := shopEventKey("extraction", seq, slot)
	saved, counts, applied, e := s.Store.CommitAccountMaterialEvent(ctx, role.AccountID, role.ID, role.ConfigVersion,
		key, "extraction-account-materials-v1",
		func(current database.Character, rawCounts json.RawMessage) (json.RawMessage, json.RawMessage, error) {
			materials, e := inventory.ReadAccountMaterials(rawCounts)
			if e != nil {
				return nil, nil, e
			}
			b, e := inventory.ReadBag(current.State)
			if e != nil {
				return nil, nil, e
			}
			b, res, e := b.Extract(s.Items.Catalog, s.Items.BagRules, s.Items.Equipment, slot)
			if e != nil {
				return nil, nil, e
			}
			var deltas []inventory.AccountMaterialDelta
			b, deltas, e = inventory.SweepAccountMaterials(b)
			if e != nil {
				return nil, nil, e
			}
			materials, e = materials.ApplyDeltas(deltas)
			if e != nil {
				return nil, nil, e
			}
			state, e := inventory.SaveBag(current.State, b)
			if e != nil {
				return nil, nil, e
			}
			updated, e := materials.Save()
			if e != nil {
				return nil, nil, e
			}
			result = ExtractionReceipt{DeletedSlots: res.DeletedSlots, Rewards: res.Rewards, EventKey: key}
			return state, updated, nil
		})
	if e != nil {
		return fail(e)
	}
	materials, e := inventory.ReadAccountMaterials(counts)
	if e != nil {
		return fail(e)
	}
	if applied {
		result.EventKey = key
	}
	saved.WireID = role.WireID
	return saved, materials, result, applied, nil
}
