package database

import (
	"context"
	"dfolan/internal/database/sqlcgen"
	"encoding/json"
)

// Tx offers only the persistence operations needed by a transaction callback.
// SQL, generated types, driver handles and transaction completion stay private.
// A callback cannot commit independently of its character save and receipt.
//
// It holds the engine-neutral query surface rather than a driver handle, which is
// what lets one callback signature serve both engines.
type Tx struct {
	queries     querySet
	accountID   int64
	characterID int64
}

// SetCharacterProfession changes the owning job column inside the same
// audited giveaway transaction as the character state write.
func (t *Tx) SetCharacterProfession(ctx context.Context, profession byte) error {
	return t.queries.UpdateCharacterProfession(ctx, sqlcgen.UpdateCharacterProfessionParams{
		Profession:  int32(profession),
		CharacterID: t.characterID,
	})
}

func newTx(q querySet, account, character int64) *Tx {
	return &Tx{queries: q, accountID: account, characterID: character}
}

// LockAccountMaterials returns the account's material counts row inside the
// caller's transaction, initializing it on first use — the same primitive
// commitAccountMaterialEvent uses, exposed so CommitCharacterEventTx
// callbacks (enchant, extraction-style flows) can keep bag and account
// storage atomic in one commit.
func (t *Tx) LockAccountMaterials(ctx context.Context) (json.RawMessage, error) {
	if e := t.queries.InitializeAccountMaterials(ctx, t.accountID); e != nil {
		return nil, e
	}
	return t.queries.LockAccountMaterials(ctx, t.accountID)
}

// SaveAccountMaterials writes the counts row back inside the same
// transaction. It only makes sense paired with LockAccountMaterials.
func (t *Tx) SaveAccountMaterials(ctx context.Context, counts json.RawMessage) error {
	return t.queries.SaveAccountMaterials(ctx, sqlcgen.SaveAccountMaterialsParams{AccountID: t.accountID, Counts: counts})
}
