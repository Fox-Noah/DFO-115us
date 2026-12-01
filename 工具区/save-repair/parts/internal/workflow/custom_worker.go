package workflow

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
)

func RepairOfflineCustomOptions(ctx context.Context, store *database.Store, role database.Character) (database.Character, bool, error) {
	saved, applied, err := store.SaveOfflineCustomOptions(ctx, role.AccountID, role.ID, func(tx *database.Tx, current database.Character) (json.RawMessage, bool, error) {
		next, changed, err := inventory.PrepareOfflineCustomState(current.State)
		if err != nil {
			return nil, false, err
		}
		count := 0
		containers, err := tx.LoadAvatarOwnedContainers(ctx)
		if err != nil {
			return nil, false, err
		}
		for _, container := range containers {
			owner := inventory.CustomOwnerFromState(current.State)
			if container.Space == 12 {
				owner = inventory.CustomOptionOwner{}
			}
			raw, n, err := inventory.PrepareOfflineVault(container.Items, owner)
			if err != nil {
				return nil, false, fmt.Errorf("vault %d: %w", container.Space, err)
			}
			if n > 0 {
				container.Items = raw
				if err = tx.SaveAvatarOwnedContainer(ctx, container); err != nil {
					return nil, false, err
				}
				count += n
			}
		}
		mails, err := tx.LoadAvatarOwnedMails(ctx)
		if err != nil {
			return nil, false, err
		}
		for _, message := range mails {
			raw, n, err := inventory.PrepareOfflineCustomMail(message.Assets, inventory.CustomOwnerFromState(current.State))
			if err != nil {
				return nil, false, fmt.Errorf("mail %d: %w", message.ID, err)
			}
			if n > 0 {
				message.Assets = raw
				if err = tx.SaveAvatarOwnedMailAssets(ctx, message); err != nil {
					return nil, false, err
				}
				count += n
			}
		}
		return next, changed || count > 0, nil
	})
	saved.WireID = role.WireID
	return saved, applied, err
}
