package workflow

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"dfolan/internal/loot"
	"encoding/json"
	"math"
	"testing"
)

func automaticClearFixture(t *testing.T, balance int64) (*database.TestFixture, *LootService, database.Character, loot.CardPlan) {
	t.Helper()
	f, use, role, _ := voucherUseFixture(t, balance)
	cat := use.Items.Catalog
	item := cat.Items[199991500]
	item.Script.Cells = append(item.Script.Cells, pvf.Token{Type: 3, Text: "[auto use on drop]"})
	cat.Items[199991500] = item
	cat.Items[17] = catalog.LootItem{ID: 17, Kind: "stackable", StackableType: "[etc]", StackLimit: 100}
	bag := inventory.Bag{Version: "ordinary-bag-v1", Gold: 3, Items: []inventory.BagItem{{Slot: 65, Template: 199991500, Amount: 10000}}}
	var err error
	role.State, err = inventory.SaveBag(role.State, bag)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SeedCharacterState(context.Background(), role.ID, role.State); err != nil {
		t.Fatal(err)
	}
	s := &LootService{Store: f.Storage(), Loot: &loot.Service{Catalog: cat, BagRules: inventory.BagRules{Source: role.ConfigVersion, MissingStackLimit: 10000, Slots: map[string][2]uint16{"[throw]": {65, 65}, "[etc]": {100, 100}}}}}
	p := loot.CardPlan{Run: "0123456789abcdef0123456789abcdef", Source: role.ConfigVersion, Model: "reference90-free-gold-v1", Gold: 20, Items: [8]loot.Award{{Template: 17, Amount: 4}}, Voucher: loot.Award{Template: 199991500, Amount: 1}}
	_, _, err = f.CommitCharacterEvent(context.Background(), role.AccountID, role.ID, p.Source, "cardplan:"+p.Run, p.Model, func(current database.Character) (json.RawMessage, json.RawMessage, error) {
		raw, err := json.Marshal(p)
		return current.State, raw, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return f, s, role, p
}

func automaticCount(t *testing.T, raw json.RawMessage, id uint32) uint32 {
	t.Helper()
	b, err := inventory.ReadBag(raw)
	if err != nil {
		t.Fatal(err)
	}
	var count uint32
	for _, item := range b.Items {
		if item.Template == id {
			count += item.Amount
		}
	}
	return count
}

func TestAutomaticClearCardAtomicCeraNoBagAndCurrentReplayAfterPurchase(t *testing.T) {
	ctx := context.Background()
	f, s, role, p := automaticClearFixture(t, 25)
	saved, receipt, fresh, err := s.pickFrozenCard(ctx, role, p, 0)
	if err != nil || !fresh || receipt.Plan != p || receipt.Index != 0 {
		t.Fatal("claim", receipt, fresh, err)
	}
	bag, _ := inventory.ReadBag(saved.State)
	if bag.Gold != 23 || automaticCount(t, saved.State, 17) != 4 || automaticCount(t, saved.State, 199991500) != 10000 {
		t.Fatal("non-voucher rewards or legacy inventory changed", bag)
	}
	if got, err := f.AccountCera(ctx, role.AccountID); err != nil || got != 525 {
		t.Fatal("not credited", got, err)
	}
	raw, _ := f.CharacterEventReceipt(ctx, role.AccountID, role.ID, "cardpick:"+p.Run)
	var audit struct{ CeraAwards []inventory.AwardReceipt }
	if err := json.Unmarshal(raw, &audit); err != nil || len(audit.CeraAwards) != 1 || audit.CeraAwards[0].CeraAdded != 500 || len(audit.CeraAwards[0].Slots) != 0 {
		t.Fatal("false physical-item receipt", string(raw), err)
	}
	reopened, err := f.Reopen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	order := database.CashOrder{Key: "auto-voucher-buy-500", Account: role.AccountID, Character: role.ID, Source: role.ConfigVersion, Lines: []database.CashOrderLine{{Product: 3999901, Template: 199991500, Quantity: 1, Units: 1, UnitPrice: 500}}}
	if bought, fresh, err := reopened.PurchaseCashToBag(ctx, order, func(state json.RawMessage) (json.RawMessage, error) { return state, nil }); err != nil || !fresh || bought.After != 25 {
		t.Fatal("real shop payment", bought, fresh, err)
	}
	s.Store = reopened
	again, receipt, fresh, err := s.pickFrozenCard(ctx, saved, p, 1)
	if err != nil || fresh || receipt.Index != 0 || string(again.State) != string(saved.State) {
		t.Fatal("replay rerolled or regranted", receipt, fresh, err)
	}
	if got, err := reopened.AccountCera(ctx, role.AccountID); err != nil || got != 25 {
		t.Fatal("replay overwrote spent balance", got, err)
	}
}

func TestAutomaticClearCardFailedOtherRewardOrWalletRollsBackEverything(t *testing.T) {
	for _, failure := range []string{"material-full", "wallet-overflow"} {
		t.Run(failure, func(t *testing.T) {
			ctx := context.Background()
			balance := int64(25)
			if failure == "wallet-overflow" {
				balance = math.MaxInt32
			}
			f, s, role, p := automaticClearFixture(t, balance)
			if failure == "material-full" {
				bag, _ := inventory.ReadBag(role.State)
				bag.Items = append(bag.Items, inventory.BagItem{Slot: 100, Template: 17, Amount: 100})
				role.State, _ = inventory.SaveBag(role.State, bag)
				if err := f.SeedCharacterState(ctx, role.ID, role.State); err != nil {
					t.Fatal(err)
				}
			}
			before, _ := f.EventCount(ctx, role.ID)
			if _, _, _, err := s.pickFrozenCard(ctx, role, p, 0); err == nil {
				t.Fatal("failed reward claim succeeded")
			}
			if raw, _ := f.CharacterState(ctx, role.ID); string(raw) != string(role.State) {
				t.Fatal("earlier gold or items committed")
			}
			if after, _ := f.EventCount(ctx, role.ID); after != before {
				t.Fatal("failed claim kept receipt")
			}
			if after, _ := f.AccountCera(ctx, role.AccountID); after != uint64(balance) {
				t.Fatal("failed claim credited voucher", after)
			}
		})
	}
}

func TestAutomaticConquestVoucherKeepsFrozenWireRowsAndRecoversOnce(t *testing.T) {
	ctx := context.Background()
	f, s, role, card := automaticClearFixture(t, 25)
	p := loot.MoonRewardPlan{Run: card.Run, Source: role.ConfigVersion, Account: role.AccountID, Character: role.ID, Grants: []loot.MoonRewardGrant{{Template: 17, Count: 4}, {Template: 199991500, Count: 1}}}
	_, _, err := f.CommitCharacterEvent(ctx, role.AccountID, role.ID, p.Source, "moon-clear:"+p.Run, loot.MoonRewardModel, func(current database.Character) (json.RawMessage, json.RawMessage, error) {
		raw, err := json.Marshal(p)
		return current.State, raw, err
	})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.RecoverMoonRewards(ctx, role)
	if err != nil {
		t.Fatal(err)
	}
	if automaticCount(t, saved.State, 17) != 4 || automaticCount(t, saved.State, 199991500) != 10000 {
		t.Fatal("voucher left new bag row or materials lost")
	}
	if got, _ := f.AccountCera(ctx, role.AccountID); got != 525 {
		t.Fatal("recover wallet", got)
	}
	frozen, err := s.ReadMoonReward(ctx, saved, p.Run)
	if err != nil || len(frozen.WireRows()) != 2 || frozen.WireRows()[1].Template != 199991500 {
		t.Fatal("display voucher removed from frozen list", frozen, err)
	}
	if _, err := s.RecoverMoonRewards(ctx, saved); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.AccountCera(ctx, role.AccountID); got != 525 {
		t.Fatal("recover duplicated credit", got)
	}
}
