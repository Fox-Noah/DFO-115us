package database

import (
	"context"
	"encoding/json"
	"fmt"

	"dfolan/internal/database/sqlcgen"
)

// AvatarOwnedContainer is an existing owned vault locked by the character
// event transaction. Space 2/45 is personal; space 12 is account-shared.
// Inventory rules own the interpretation of its item array.
type AvatarOwnedContainer struct {
	Space byte
	Items json.RawMessage
	Slots uint16
}

// LoadAvatarOwnedContainers locks only existing, opened vaults. Unlike normal
// login initialization it never creates a vault or grants capacity.
func (tx *Tx) LoadAvatarOwnedContainers(ctx context.Context) ([]AvatarOwnedContainer, error) {
	var out []AvatarOwnedContainer
	for _, space := range []byte{2, 45} {
		vault, err := lockPersonalVault(ctx, tx.queries, tx.characterID, space == 45)
		if isNoRows(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if vault.Slots != 0 {
			out = append(out, AvatarOwnedContainer{Space: space, Items: vault.Items, Slots: vault.Slots})
		}
	}
	vault, err := lockSharedVault(ctx, tx.queries, tx.accountID)
	if isNoRows(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if vault.Slots != 0 {
		out = append(out, AvatarOwnedContainer{Space: 12, Items: vault.Items, Slots: vault.Slots})
	}
	return out, nil
}

// SaveAvatarOwnedContainer writes the loaded snapshot's items in the same
// transaction. Capacity, gold and configuration identity remain untouched.
func (tx *Tx) SaveAvatarOwnedContainer(ctx context.Context, snapshot AvatarOwnedContainer) error {
	switch snapshot.Space {
	case 2, 45:
		return savePersonalVaultItems(ctx, tx.queries, tx.characterID, snapshot.Items, snapshot.Space == 45)
	case 12:
		return tx.queries.SaveAccountVaultItems(ctx, sqlcgen.SaveAccountVaultItemsParams{
			AccountID: tx.accountID, Items: snapshot.Items,
		})
	default:
		return fmt.Errorf("unsupported owned avatar container %d", snapshot.Space)
	}
}

// AvatarOwnedMail retains the original envelope state while inventory rules
// normalize its unclaimed item instances. Claimed attachments stay in Assets
// so their IDs, claim flags, gold and ordering can be preserved verbatim.
type AvatarOwnedMail struct {
	ID     int64
	Assets json.RawMessage
	Status int16
}

// LoadAvatarOwnedMails locks live mail with at least one unclaimed attachment.
// The mailbox query also includes the existing status-3 retained-mail path.
func (tx *Tx) LoadAvatarOwnedMails(ctx context.Context) ([]AvatarOwnedMail, error) {
	rows, err := tx.queries.LockMailbox(ctx, sqlcgen.LockMailboxParams{RecipientID: tx.characterID})
	if err != nil {
		return nil, err
	}
	var out []AvatarOwnedMail
	for _, row := range rows {
		var assets []MailAsset
		if err := json.Unmarshal(row.Assets, &assets); err != nil {
			return nil, err
		}
		for _, asset := range assets {
			if !asset.Claimed {
				out = append(out, AvatarOwnedMail{ID: row.ID, Assets: row.Assets, Status: row.Status})
				break
			}
		}
	}
	return out, nil
}

// SaveAvatarOwnedMailAssets preserves the loaded mail's read/retention status;
// it does not send a new mail, allocate IDs, extend expiry or mark claims.
func (tx *Tx) SaveAvatarOwnedMailAssets(ctx context.Context, snapshot AvatarOwnedMail) error {
	affected, err := tx.queries.UpdateMail(ctx, sqlcgen.UpdateMailParams{
		MailID: snapshot.ID, RecipientID: tx.characterID, Assets: snapshot.Assets,
		Status: int32(snapshot.Status), Deleted: false,
	})
	if err != nil {
		return err
	}
	if affected != 1 {
		return fmt.Errorf("owned avatar mail %d no longer exists", snapshot.ID)
	}
	return nil
}
