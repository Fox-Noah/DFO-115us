package workflow

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
)

// FeedCustomOptionSouls spends quality souls from the account store and converts
// them into custom-option experience on the target equipment. Equipment state and
// soul storage commit in one transaction, so a replay cannot double-charge.
func (s *WearService) FeedCustomOptionSouls(ctx context.Context, role database.Character, key string, r protocol.CustomOptionFeedRequest) (database.Character, inventory.AccountMaterials, []inventory.MaterialCost, error) {
	var out inventory.AccountMaterials
	if s == nil || s.Store == nil || s.Catalog == nil || s.Catalog.Full == nil {
		return role, out, nil, fmt.Errorf("custom option service unavailable")
	}
	var costs []inventory.MaterialCost
	saved, counts, _, err := s.Store.CommitAccountMaterialEvent(ctx, role.AccountID, role.ID, role.ConfigVersion, key, "custom-option-feed-v1",
		func(current database.Character, raw json.RawMessage) (json.RawMessage, json.RawMessage, error) {
			bag, e := inventory.ReadBag(current.State)
			if e != nil {
				return nil, nil, e
			}
			materials, e := inventory.ReadAccountMaterials(raw)
			if e != nil {
				return nil, nil, e
			}
			options, e := s.Catalog.Full.CustomOptionCatalog()
			if e != nil {
				return nil, nil, e
			}
			bag, costs, _, e = bag.FeedCustomOptionSouls(options, r)
			if e != nil {
				return nil, nil, e
			}
			for _, cost := range costs {
				materials, _, e = materials.Spend(cost.Template, cost.Count)
				if e != nil {
					return nil, nil, e
				}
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
	out, err = inventory.ReadAccountMaterials(counts)
	saved.WireID = role.WireID
	return saved, out, costs, err
}
