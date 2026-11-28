package main

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
	"dfolan/internal/loot"
)

// An empty/exhausted phase still advances the native result UI, but it did
// not change Cera. Only an actual automatic voucher in this frozen reward
// list owns a balance notification. A replay uses the same list and reads
// the current wallet, even when purchases have spent its balance down to 0.
func (w *worldSession) clearVoucherAwardBalancePackets(ctx context.Context, awards ...loot.Award) ([]outboundPacket, error) {
	if w == nil || w.loot == nil {
		return nil, nil
	}
	for _, award := range awards {
		if award.Amount == 0 {
			continue
		}
		_, auto, err := catalog.AutomaticClearVoucherAmount(w.loot.Catalog, award.Template)
		if err != nil {
			return nil, err
		}
		if auto {
			return w.clearVoucherBalancePackets(ctx)
		}
	}
	return nil, nil
}

// Always project the current wallet, including receipt replay after a purchase.
// Historical receipt balances are audit values, never client wallet authority.
func (w *worldSession) clearVoucherBalancePackets(ctx context.Context) ([]outboundPacket, error) {
	if w == nil || w.store == nil || w.role.AccountID == 0 {
		return nil, nil
	}
	balance, err := w.store.AccountCera(ctx, w.role.AccountID)
	if err != nil {
		return nil, err
	}
	body, err := protocol.CeraBalance(uint64(balance))
	if err != nil {
		return nil, err
	}
	return []outboundPacket{{"clear_voucher_balance", 0, 53, body}}, nil
}
