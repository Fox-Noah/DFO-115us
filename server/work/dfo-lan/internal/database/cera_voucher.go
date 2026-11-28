package database

import (
	"context"
	"dfolan/internal/database/sqlcgen"
	"fmt"
	"math"
)

// CreditCera belongs to the same character transaction as spending the voucher.
// Existing account balances are incremented, never replaced by an item value.
func (t *Tx) CreditCera(ctx context.Context, amount uint32) (uint32, error) {
	if amount == 0 {
		return 0, fmt.Errorf("empty Cera voucher")
	}
	if err := t.queries.EnsureAccountCurrency(ctx, t.accountID); err != nil {
		return 0, err
	}
	before, err := t.queries.LockAccountCurrency(ctx, t.accountID)
	if err != nil {
		return 0, err
	}
	if before < 0 || uint64(before)+uint64(amount) > math.MaxInt32 {
		return 0, fmt.Errorf("Cera voucher exceeds native balance range")
	}
	after := before + int64(amount)
	if err := t.queries.SaveAccountCurrency(ctx, sqlcgen.SaveAccountCurrencyParams{AccountID: t.accountID, Cera: after}); err != nil {
		return 0, err
	}
	return uint32(after), nil
}
