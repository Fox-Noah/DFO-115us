package workflow

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
)

func (s *WearService) TransferCustomOptionGrowth(ctx context.Context, role database.Character, key string, r protocol.CustomOptionTransferRequest) (database.Character, inventory.AccountMaterials, []inventory.MaterialCost, error) {
	var out inventory.AccountMaterials
	if s == nil || s.Store == nil || s.Catalog == nil || s.Catalog.Full == nil {
		return role, out, nil, fmt.Errorf("custom growth service unavailable")
	}
	var costs []inventory.MaterialCost
	saved, raw, _, err := s.Store.CommitAccountMaterialEvent(ctx, role.AccountID, role.ID, role.ConfigVersion, key, "custom-growth-transfer-v3", func(current database.Character, counts json.RawMessage) (json.RawMessage, json.RawMessage, error) {
		bag, e := inventory.ReadBag(current.State)
		if e != nil {
			return nil, nil, e
		}
		materials, e := inventory.ReadAccountMaterials(counts)
		if e != nil {
			return nil, nil, e
		}
		options, e := s.Catalog.Full.CustomOptionCatalog()
		if e != nil {
			return nil, nil, e
		}
		costs, e = s.Catalog.CustomOptionTransferCost(bag, r)
		if e != nil {
			return nil, nil, e
		}
		bag, e = bag.TransferCustomOptionGrowth(options, r)
		if e != nil {
			return nil, nil, e
		}
		bag, materials, e = inventory.SpendCustomOptionCosts(bag, materials, costs)
		if e != nil {
			return nil, nil, e
		}
		state, e := inventory.SaveBag(current.State, bag)
		if e != nil {
			return nil, nil, e
		}
		updated, e := materials.Save()
		return state, updated, e
	})
	if err != nil {
		return role, out, nil, err
	}
	out, err = inventory.ReadAccountMaterials(raw)
	saved.WireID = role.WireID
	return saved, out, costs, err
}
