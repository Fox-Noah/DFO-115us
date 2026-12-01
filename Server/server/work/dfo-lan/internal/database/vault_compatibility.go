package database

import (
	"context"
	"dfolan/internal/database/sqlcgen"
	"dfolan/internal/inventory"
	"fmt"
)

// LoadVaultWithRules restores a personal vault using its current data contract.
// Historical provenance (including absent PG-import columns) is not a gameplay
// eligibility check. Validate stored items before raising a legacy capacity to
// the configured default and normalizing the identity; contents are untouched.
func (s *Store) LoadVaultWithRules(ctx context.Context, account, id int64, rules inventory.VaultRules, space byte) (VaultState, error) {
	var v VaultState
	secondary, err := secondaryPersonalVault([]byte{space})
	if err != nil {
		return v, err
	}
	initial := rules.InitialSlots
	if secondary && rules.InitialSecondarySlots != 0 {
		initial = rules.InitialSecondarySlots
	}
	if !rules.Allows(initial) {
		return v, fmt.Errorf("invalid vault rules")
	}
	tx, err := s.engine.begin(ctx)
	if err != nil {
		return v, err
	}
	defer tx.rollback(ctx)
	q := tx.queries()
	if secondary {
		err = q.EnsureSecondaryVault(ctx, sqlcgen.EnsureSecondaryVaultParams{AccountID: account, CharacterID: id, Slots: int32(initial), ConfigVersion: rules.SourceSHA256})
	} else {
		err = q.EnsurePrimaryVault(ctx, sqlcgen.EnsurePrimaryVaultParams{AccountID: account, CharacterID: id, Slots: int32(initial), ConfigVersion: rules.SourceSHA256})
	}
	if err != nil {
		return v, err
	}
	var row sqlcgen.OwnedPrimaryVaultRow
	if secondary {
		r, e := q.OwnedSecondaryVault(ctx, sqlcgen.OwnedSecondaryVaultParams{AccountID: account, CharacterID: id})
		row, err = sqlcgen.OwnedPrimaryVaultRow(r), e
	} else {
		row, err = q.OwnedPrimaryVault(ctx, sqlcgen.OwnedPrimaryVaultParams{AccountID: account, CharacterID: id})
	}
	if err != nil {
		return v, storageError(err)
	}
	// Check the SQL integer before narrowing: a legacy 65536 must not wrap
	// into a legal uint16 capacity and hide an invalid stored value.
	if row.Slots <= 0 || row.Slots > 65535 {
		return v, fmt.Errorf("vault capacity %d is not allowed by current rules", row.Slots)
	}
	v = VaultState{Slots: uint16(row.Slots), Items: row.Items, ConfigVersion: row.ConfigVersion}
	if _, err = inventory.ReadExtendedVault(v); err != nil {
		return VaultState{}, err
	}
	if v.Slots < initial {
		if secondary {
			err = q.SaveSecondaryVaultSlots(ctx, sqlcgen.SaveSecondaryVaultSlotsParams{CharacterID: id, Slots: int32(initial)})
		} else {
			err = q.SavePrimaryVaultSlots(ctx, sqlcgen.SavePrimaryVaultSlotsParams{CharacterID: id, Slots: int32(initial)})
		}
		if err != nil {
			return VaultState{}, err
		}
		v.Slots = initial
	}

	if err = tx.commit(ctx); err != nil {
		return VaultState{}, err
	}
	return v, nil
}
