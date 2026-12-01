package workflow

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"dfolan/internal/loot"
	"encoding/json"
	"fmt"
	"math"
)

type equipmentEventTxStore interface {
	CommitCharacterEventTx(context.Context, int64, int64, string, string, string, func(*database.Tx, database.Character) (json.RawMessage, json.RawMessage, error)) (database.Character, bool, error)
}

// Legacy pure-state stores still handle ordinary rewards. An automatic voucher
// explicitly requires the real transaction capability and cannot fake credit.
func commitEquipmentEventTx[T any](ctx context.Context, store equipmentEventStore, role database.Character, key, model string, apply func(*database.Tx, database.Character) (json.RawMessage, T, error)) (database.Character, T, error) {
	txStore, ok := store.(equipmentEventTxStore)
	if !ok {
		return commitEquipmentEvent(ctx, store, role, key, model, func(current database.Character) (json.RawMessage, T, error) { return apply(nil, current) })
	}
	var out T
	saved, _, err := txStore.CommitCharacterEventTx(ctx, role.AccountID, role.ID, role.ConfigVersion, key, model,
		func(tx *database.Tx, current database.Character) (json.RawMessage, json.RawMessage, error) {
			next, receipt, err := apply(tx, current)
			if err != nil {
				return nil, nil, err
			}
			encoded, err := json.Marshal(receipt)
			return next, encoded, err
		})
	if err != nil {
		return role, out, err
	}
	receipt, err := store.CharacterEventReceipt(ctx, role.AccountID, role.ID, key)
	if err == nil {
		err = json.Unmarshal(receipt, &out)
	}
	saved.WireID = role.WireID
	return saved, out, err
}

func creditAutomaticClearVoucher(ctx context.Context, tx *database.Tx, cat catalog.LootCatalog, item loot.Award) (inventory.AwardReceipt, bool, error) {
	receipt := inventory.AwardReceipt{Template: item.Template, Amount: item.Amount}
	amount, auto, err := catalog.AutomaticClearVoucherAmount(cat, item.Template)
	if err != nil || !auto {
		return receipt, auto, err
	}
	if tx == nil {
		return receipt, true, fmt.Errorf("automatic clear voucher requires account transaction")
	}
	if item.Amount == 0 || uint64(amount)*uint64(item.Amount) > math.MaxUint32 {
		return receipt, true, fmt.Errorf("automatic clear voucher amount overflow")
	}
	receipt.CeraAdded = amount * item.Amount
	receipt.CeraBalance, err = tx.CreditCera(ctx, receipt.CeraAdded)
	return receipt, true, err
}

func grantClearReward(ctx context.Context, tx *database.Tx, awarder *inventory.Awarder, state json.RawMessage, item loot.Award) (json.RawMessage, inventory.AwardReceipt, error) {
	receipt, auto, err := creditAutomaticClearVoucher(ctx, tx, awarder.Catalog, item)
	if err != nil {
		return nil, receipt, err
	}
	if auto {
		return state, receipt, nil
	}
	return awarder.Grant(state, item.Template, item.Amount)
}
