package workflow

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
)

func (s *WearService) RerollCustomOptions(ctx context.Context, role database.Character, key string, r protocol.CustomOptionRerollRequest) (database.Character, inventory.AccountMaterials, []inventory.MaterialCost, error) {
	var out inventory.AccountMaterials
	if s == nil || s.Store == nil || s.Catalog == nil {
		return role, out, nil, fmt.Errorf("custom option service unavailable")
	}
	var costs []inventory.MaterialCost
	saved, counts, applied, err := s.Store.CommitAccountMaterialEvent(ctx, role.AccountID, role.ID, role.ConfigVersion, key, "custom-option-reroll-v1",
		func(current database.Character, raw json.RawMessage) (json.RawMessage, json.RawMessage, error) {
			bag, e := inventory.ReadBag(current.State)
			if e != nil {
				return nil, nil, e
			}
			costs, e = s.Catalog.CustomOptionRerollCost(bag, r)
			if e != nil {
				return nil, nil, e
			}
			materials, e := inventory.ReadAccountMaterials(raw)
			if e != nil {
				return nil, nil, e
			}
			for _, cost := range costs {
				materials, _, e = materials.Spend(cost.Template, cost.Count)
				if e != nil {
					return nil, nil, e
				}
			}
			bag, e = bag.RerollCustomOptions(s.Catalog, r)
			if e != nil {
				return nil, nil, e
			}
			state, e := inventory.SaveBag(current.State, bag)
			if e != nil {
				return nil, nil, e
			}
			next, e := materials.Save()
			return state, next, e
		})
	if err != nil {
		return role, out, nil, err
	}
	if !applied {
		// The receipt does not retain costs. A replay can follow later inventory
		// changes, so refresh all four possible soul slots from current counts.
		costs = []inventory.MaterialCost{{Template: 10099773}, {Template: 10099774}, {Template: 10099775}, {Template: 10158124}}
	}
	out, err = inventory.ReadAccountMaterials(counts)
	saved.WireID = role.WireID
	return saved, out, costs, err
}
