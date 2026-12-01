package character

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/savecontract"
	"encoding/json"
	"fmt"
	"sort"
)

func OdysseyGiftCatalog(r *catalog.OdysseyGrowth, current catalog.LootCatalog) (catalog.LootCatalog, error) {
	c := current
	c.Items = map[uint32]catalog.LootItem{}
	if r == nil {
		return c, fmt.Errorf("Odyssey gift source missing")
	}
	for _, id := range r.Gifts {
		item, ok := current.Items[id]
		if !ok || item.ID != id || (item.Kind != "stackable" && item.Kind != "equipment") {
			return c, fmt.Errorf("Odyssey gift %d has no supported current item binding", id)
		}
		c.Items[id] = item
	}
	return c, nil
}

func (s *ProgressionService) ApplyOdysseyGift(role Character, level byte, id uint32) (json.RawMessage, json.RawMessage, error) {
	if s.Odyssey == nil || !OdysseyRole(role) || id == 0 || s.Odyssey.Gifts[level] != id {
		return nil, nil, fmt.Errorf("invalid Odyssey milestone")
	}
	var state State
	if e := json.Unmarshal(role.State, &state); e != nil {
		return nil, nil, e
	}
	if state.Level < level {
		return nil, nil, fmt.Errorf("Odyssey milestone level not reached")
	}
	if s.CompletionAwarder == nil {
		return nil, nil, fmt.Errorf("Odyssey gift %d current award source missing", id)
	}
	item, ok := s.CompletionAwarder.Catalog.Items[id]
	if !ok || item.ID != id || (item.Kind != "stackable" && item.Kind != "equipment") {
		return nil, nil, fmt.Errorf("Odyssey gift %d has no supported current item binding", id)
	}
	raw, receipt, e := s.CompletionAwarder.Grant(role.State, id, 1)
	if e != nil {
		return nil, nil, e
	}
	proof, e := json.Marshal(receipt)
	return raw, proof, e
}

// Each milestone has an independent receipt. A full bag does not roll back
// completed growth, and the unpaid gift is retried at the next login/clear.
func (s *ProgressionService) OdysseyGifts(ctx context.Context, role Character) (Character, bool, []error) {
	if s.Odyssey == nil || !OdysseyRole(role) {
		return role, false, nil
	}
	var state State
	if e := json.Unmarshal(role.State, &state); e != nil {
		return role, false, []error{e}
	}
	var levels []int
	for level := range s.Odyssey.Gifts {
		if state.Level >= level {
			levels = append(levels, int(level))
		}
	}
	sort.Ints(levels)
	changed := false
	var pending []error
	for _, n := range levels {
		level := byte(n)
		id := s.Odyssey.Gifts[level]
		next, applied, e := s.Store.CommitCharacterEvent(ctx, role.AccountID, role.ID, savecontract.Identity(), fmt.Sprintf("odyssey-level-gift:%d:%d", level, id), "odyssey-source-gift-v1", func(current Character) (json.RawMessage, json.RawMessage, error) {
			return s.ApplyOdysseyGift(current, level, id)
		})
		if e != nil {
			pending = append(pending, fmt.Errorf("gift %d remains owed: %w", id, e))
			continue
		}
		next.WireID = role.WireID
		role = next
		changed = changed || applied
	}
	return role, changed, pending
}
