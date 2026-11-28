package workflow

import (
	"context"
	"dfolan/internal/adventure"
	"dfolan/internal/cashshop"
	"dfolan/internal/catalog"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
)

func resolveItemContract(template uint32) (inventory.PremiumActivation, bool) {
	contract, ok := cashshop.ResolveContractItem(template)
	return inventory.PremiumActivation{Type: contract.Type, DurationSecond: contract.DurationSecond}, ok
}

func itemPremiumActivations(values []inventory.PremiumActivation) []database.CashPremiumActivation {
	if values == nil {
		return nil
	}
	out := make([]database.CashPremiumActivation, len(values))
	for i, v := range values {
		out[i] = database.CashPremiumActivation{Type: v.Type, DurationSecond: v.DurationSecond}
	}
	return out
}

// Consume settles one stackable use durably. The decrement and its receipt
// commit in the same character transaction the pickup path uses, so a replayed
// or retried request returns the original receipt instead of spending a second
// unit — the native client sends this on a hotkey press, which is exactly the
// kind of input that repeats.
//
// The recovery effect is the client's own: the native success acknowledgement
// carries no restored amount, so nothing is invented here.
func (s *ItemService) Consume(ctx context.Context, role database.Character, r protocol.UseStackableRequest) (database.Character, inventory.ConsumeReceipt, bool, error) {
	return s.ConsumeChecked(ctx, role, r, nil, nil)
}

// Check runs only for a new committed use. A receipt replay must remain
// readable even when a run allowance has since reached zero.
func (s *ItemService) ConsumeChecked(ctx context.Context, role database.Character, r protocol.UseStackableRequest, check func() error, committed func()) (database.Character, inventory.ConsumeReceipt, bool, error) {
	var out inventory.ConsumeReceipt
	fail := func(e error) (database.Character, inventory.ConsumeReceipt, bool, error) {
		return role, out, false, e
	}
	key, e := s.Items.ConsumeKey(InventoryRole(role), r)
	if e != nil {
		return fail(e)
	}
	if _, known := s.Items.Catalog.Items[r.Template]; known {
		script, err := s.Items.Catalog.ItemScript(r.Template)
		if err != nil {
			return fail(err)
		}
		if amount, voucher, err := catalog.CeraVoucherAmount(script); err != nil {
			return fail(err)
		} else if voucher {
			return s.consumeCeraVoucher(ctx, role, r, key, amount, check, committed)
		}
	}
	seasonRules, e := adventure.CurrentSeason()
	if e != nil {
		return fail(e)
	}
	_, seasonCapsule := seasonRules.Capsules[r.Template]
	saved, applied, e := s.Store.CommitCharacterPremiumEvent(ctx, role.AccountID, role.ID,
		s.Items.Catalog.Source.SaveIdentity(), key, s.Items.Model,
		func(current database.Character) (json.RawMessage, json.RawMessage, []database.CashPremiumActivation, error) {
			if check != nil {
				if err := check(); err != nil {
					return nil, nil, nil, err
				}
			}
			state, receipt, premiums, err := s.Items.PrepareConsume(InventoryRole(current), r, seasonCapsule, adventure.ApplySeasonCapsule, resolveItemContract)
			return state, receipt, itemPremiumActivations(premiums), err
		})
	if e != nil {
		return fail(e)
	}
	// The item has committed here. Receipt retrieval or packet preparation may
	// fail later; those failures must not restore an allowance already spent.
	if applied && committed != nil {
		committed()
	}
	receipt, e := s.Store.CharacterEventReceipt(ctx, role.AccountID, role.ID, key)
	if e != nil {
		return fail(e)
	}
	if e = json.Unmarshal(receipt, &out); e != nil {
		return fail(e)
	}
	if out.Template != r.Template || out.Slot != r.Slot {
		return fail(fmt.Errorf("consume receipt conflict"))
	}
	out.EventKey = key
	saved.WireID = role.WireID
	return saved, out, applied, nil
}

// RedeemBoosterVoucher shares the atomic voucher settlement with CMD44, while
// letting CMD160 use its own request identity for durable replay handling.
func (s *ItemService) RedeemBoosterVoucher(ctx context.Context, role database.Character, slot uint16, template uint32, key string) (database.Character, inventory.ConsumeReceipt, bool, error) {
	var empty inventory.ConsumeReceipt

	script, err := s.Items.Catalog.ItemScript(template)
	if err != nil {
		return role, empty, false, err
	}
	amount, voucher, err := catalog.CeraVoucherAmount(script)
	if err != nil {
		return role, empty, false, err
	}
	if !voucher {
		return role, empty, false, fmt.Errorf("item %d has no Cera voucher value", template)
	}
	r := protocol.UseStackableRequest{Slot: slot, Template: template}
	return s.consumeCeraVoucher(ctx, role, r, key, amount, nil, nil)
}

func (s *ItemService) consumeCeraVoucher(ctx context.Context, role database.Character, r protocol.UseStackableRequest, key string, amount uint32, check func() error, committed func()) (database.Character, inventory.ConsumeReceipt, bool, error) {
	var out inventory.ConsumeReceipt
	if r.List != 0 {
		return role, out, false, fmt.Errorf("Cera voucher must be used from the ordinary bag")
	}
	saved, fresh, err := s.Store.CommitCharacterEventTx(ctx, role.AccountID, role.ID, s.Items.Catalog.Source.SaveIdentity(), key, s.Items.Model,
		func(tx *database.Tx, current database.Character) (json.RawMessage, json.RawMessage, error) {
			if check != nil {
				if err := check(); err != nil {
					return nil, nil, err
				}
			}
			bag, err := inventory.ReadBag(current.State)
			if err != nil {
				return nil, nil, err
			}
			bag, remaining, err := bag.Consume(s.Items.Catalog, r.Slot, r.Template)
			if err != nil {
				return nil, nil, err
			}
			balance, err := tx.CreditCera(ctx, amount)
			if err != nil {
				return nil, nil, err
			}
			state, err := inventory.SaveBag(current.State, bag)
			if err != nil {
				return nil, nil, err
			}
			out = inventory.ConsumeReceipt{Slot: r.Slot, Template: r.Template, Remaining: remaining, Source: s.Items.Catalog.Source.SaveIdentity(), CeraAdded: amount, CeraBalance: balance}
			receipt, err := json.Marshal(out)
			return state, receipt, err
		})
	if err != nil {
		return role, out, false, err
	}
	if fresh && committed != nil {
		committed()
	}
	receipt, err := s.Store.CharacterEventReceipt(ctx, role.AccountID, role.ID, key)
	if err == nil {
		err = json.Unmarshal(receipt, &out)
	}
	if err != nil {
		return role, out, false, err
	}
	if out.Template != r.Template || out.Slot != r.Slot {
		return role, out, false, fmt.Errorf("Cera voucher receipt conflict")
	}
	// A replay returns the committed grant but the current absolute balance:
	// purchases or another voucher may have changed the wallet since that use.
	balance, err := s.Store.AccountCera(ctx, role.AccountID)
	if err != nil {
		return role, out, false, err
	}
	out.CeraBalance, out.EventKey = uint32(balance), key
	saved.WireID = role.WireID
	return saved, out, fresh, nil
}

func (s *ItemService) OpenBoxes(ctx context.Context, role database.Character, box, count uint32) (database.Character, inventory.BoxOpenReceipt, bool, error) {
	var out inventory.BoxOpenReceipt
	fail := func(e error) (database.Character, inventory.BoxOpenReceipt, bool, error) {
		return role, out, false, e
	}
	plan, e := s.Items.PlanBoxOpen(InventoryRole(role), box, count)
	if e != nil {
		return fail(e)
	}
	key := fmt.Sprintf("boxopen:%d:%d:%d", box, count, plan.Opens)
	saved, applied, e := s.Store.CommitCharacterPremiumEvent(ctx, role.AccountID, role.ID,
		s.Items.Catalog.Source.SaveIdentity(), key, s.Items.Model,
		func(current database.Character) (json.RawMessage, json.RawMessage, []database.CashPremiumActivation, error) {
			state, receipt, premiums, err := s.Items.PrepareBoxOpen(InventoryRole(current), box, count, plan, resolveItemContract)
			return state, receipt, itemPremiumActivations(premiums), err
		})
	if e != nil {
		return fail(e)
	}
	receipt, e := s.Store.CharacterEventReceipt(ctx, role.AccountID, role.ID, key)
	if e != nil {
		return fail(e)
	}
	if e = json.Unmarshal(receipt, &out); e != nil {
		return fail(e)
	}
	if out.Box != box {
		return fail(fmt.Errorf("box open receipt conflict"))
	}
	saved.WireID = role.WireID
	return saved, out, applied, nil
}
