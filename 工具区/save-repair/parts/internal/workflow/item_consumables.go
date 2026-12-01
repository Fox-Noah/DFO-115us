package workflow

import (
	"context"
	"crypto/sha256"

	"dfolan/internal/database"

	"encoding/json"
	"fmt"
)

// RepairBoxRewards repairs old rewards only when the explicit upgrade tool is run.
func (s *ItemService) RepairBoxRewards(ctx context.Context, role database.Character) (database.Character, bool, error) {
	needed, err := s.Items.NeedsBoxRewardRepair(InventoryRole(role), resolveItemContract)
	if err != nil || !needed {
		return role, false, err
	}
	saved, applied, err := s.Store.CommitCharacterPremiumEvent(ctx, role.AccountID, role.ID, s.Items.Catalog.Source.SaveIdentity(), fmt.Sprintf("offline-box-reward:%x", sha256.Sum256(role.State)), s.Items.Model,
		func(current database.Character) (json.RawMessage, json.RawMessage, []database.CashPremiumActivation, error) {
			state, receipt, premiums, err := s.Items.PrepareBoxRewardRepair(InventoryRole(current), resolveItemContract)
			return state, receipt, itemPremiumActivations(premiums), err
		})
	saved.WireID = role.WireID
	return saved, applied, err
}
