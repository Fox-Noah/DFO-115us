package workflow

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"dfolan/internal/loot"
	"dfolan/internal/savecontract"
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

const independentVoucherID = 199991050

func independentVoucherCatalog(c *catalog.LootCatalog) {
	if c.Rules == nil {
		c.Rules = map[string]catalog.ScriptRecord{}
	}
	c.Rules["etc/itemdropinfo_clearreward.etc"] = catalog.ScriptRecord{Cells: []pvf.Token{{Type: 3, Text: "[local clear voucher rewards]"}, {Type: 0, Value: independentVoucherID}, {Type: 0, Value: 1}}}
	c.Items[independentVoucherID] = catalog.LootItem{ID: independentVoucherID, Kind: "stackable", StackableType: "[booster]", StackLimit: 10000, Script: catalog.ScriptRecord{Cells: []pvf.Token{{Type: 3, Text: "[local cera voucher]"}, {Type: 0, Value: 50}, {Type: 3, Text: "[auto use on drop]"}}}}
}
func independentVoucherCount(t *testing.T, role database.Character) uint32 {
	t.Helper()
	bag, err := inventory.ReadBag(role.State)
	if err != nil {
		t.Fatal(err)
	}
	var count uint32
	for _, item := range bag.Items {
		if item.Template == independentVoucherID {
			count += item.Amount
		}
	}
	return count
}
func independentVoucherSQLite(t *testing.T, original database.Character) (*database.Store, database.Character) {
	t.Helper()
	ctx := context.Background()
	f, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	account, err := f.DevelopmentAccount(ctx, "independent-voucher")
	if err != nil {
		t.Fatal(err)
	}
	original.AccountID, original.Name, original.Request = account, "VoucherClear", []byte{0}
	role, err := f.CreateCharacter(ctx, original, 24)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SeedAccountCurrency(ctx, account, 25); err != nil {
		t.Fatal(err)
	}
	return f.Storage(), role
}
func independentVoucherWallet(t *testing.T, store *database.Store, role database.Character, want uint64) {
	t.Helper()
	got, err := store.AccountCera(context.Background(), role.AccountID)
	if err != nil || got != want {
		t.Fatalf("wallet = %d want %d: %v", got, want, err)
	}
}
func independentVoucherBag(t *testing.T, store *database.Store, role database.Character, key string, items []inventory.BagItem) database.Character {
	t.Helper()
	saved, _, err := store.CommitCharacterEvent(context.Background(), role.AccountID, role.ID, role.ConfigVersion, key, "test-fixture-v1", func(current database.Character) (json.RawMessage, json.RawMessage, error) {
		bag, err := inventory.ReadBag(current.State)
		if err != nil {
			return nil, nil, err
		}
		bag.Items = items
		next, err := inventory.SaveBag(current.State, bag)
		return next, json.RawMessage(`{}`), err
	})
	if err != nil {
		t.Fatal(err)
	}
	return saved
}
func TestIndependentLegionVoucherFrozenAtomicAndReplay(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		t.Run(map[bool]string{false: "source", true: "forest-fixed"}[fixed], func(t *testing.T) {
			s, fake, rules := legionRewardFixture()
			store, role := independentVoucherSQLite(t, fake.role)
			s.Store = store
			independentVoucherCatalog(&s.Awarder.Catalog)
			freeze := func() (database.Character, LegionRewardPlan, error) {
				if fixed {
					return s.FreezeFixed(context.Background(), role, "forest", 400, "run", []loot.Award{{Template: 21, Amount: 8}}, []loot.Award{{Template: 22, Amount: 3}})
				}
				return s.Freeze(context.Background(), role, rules, "run", time.Now())
			}
			saved, plan, err := freeze()
			if err != nil || len(plan.Basic) != 2 || len(plan.Additional) != 1 || plan.Basic[0].Template != 21 || plan.Additional[0].Template != 22 || plan.Basic[1] != (loot.Award{Template: independentVoucherID, Amount: 1}) {
				t.Fatal("original displayed list or voucher lost", plan, err)
			}
			// The first material merges, then the voucher credits, then the additional material fails.
			saved = independentVoucherBag(t, store, saved, "full-materials", []inventory.BagItem{{Slot: 68, Template: 99, Amount: 1}, {Slot: 69, Template: 21, Amount: 92}})
			before := string(saved.State)
			if _, _, err = s.Claim(context.Background(), saved, "run"); err == nil {
				t.Fatal("full material page committed")
			}
			current, err := store.AdminCharacter(context.Background(), saved.ID)
			if err != nil || string(current.State) != before {
				t.Fatal("failed material grant changed state", err)
			}
			independentVoucherWallet(t, store, current, 25)
			if _, err := store.CharacterEventReceipt(context.Background(), current.AccountID, current.ID, "legion-phase-grant:run"); err == nil {
				t.Fatal("failed grant recorded paid receipt")
			}
			delete(s.Awarder.Catalog.Rules, "etc/itemdropinfo_clearreward.etc")
			_, replay, err := freeze()
			if err != nil || !reflect.DeepEqual(plan, replay) {
				t.Fatal("frozen clear rerolled", replay, err)
			}
			current = independentVoucherBag(t, store, current, "free-materials", nil)
			paid, err := s.Recover(context.Background(), current)
			if err != nil || independentVoucherCount(t, paid) != 0 {
				t.Fatal("recovery left automatic voucher in bag", err)
			}
			independentVoucherWallet(t, store, paid, 75)
			before = string(paid.State)
			paid, grants, err := s.Claim(context.Background(), paid, "run")
			if err != nil || len(grants) != 3 || string(paid.State) != before || grants[1].CeraAdded != 50 || grants[1].CeraBalance != 75 || len(grants[1].Slots) != 0 {
				t.Fatal("same run or automatic receipt changed", grants, err)
			}
			independentVoucherWallet(t, store, paid, 75)
			if fixed {
				if _, _, err := s.FreezeFixed(context.Background(), paid, "different-forest", 400, "run", nil, nil); err == nil {
					t.Fatal("foreign phase reused frozen run")
				}
			}
		})
	}
}
func TestIndependentBakalVoucherIsInFrozenCardAndGrant(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	s, _ := bakalTestService(t, database.Character{})
	store, role := independentVoucherSQLite(t, database.Character{ConfigVersion: savecontract.Identity(), State: json.RawMessage(`{}`)})
	s.Store = store
	independentVoucherCatalog(&s.Loot.Catalog)
	plan, saved, err := s.Freeze(ctx, role, "bakal-voucher", 3, now)
	if err != nil || !plan.Eligible || len(plan.Products) != 3 || len(plan.Cards["party_card"]) != 2 || plan.Products[2] != (loot.Award{Template: independentVoucherID, Amount: 1}) || plan.Cards["party_card"][1] != plan.Products[2] {
		t.Fatal("native card list and products differ", plan, err)
	}
	delete(s.Loot.Catalog.Rules, "etc/itemdropinfo_clearreward.etc")
	replayed, _, err := s.Freeze(ctx, saved, plan.Run, 3, now)
	if err != nil || !reflect.DeepEqual(plan, replayed) {
		t.Fatal("raid voucher rerolled", replayed, err)
	}
	paid, err := s.Recover(ctx, saved, now)
	if err != nil || independentVoucherCount(t, paid) != 0 {
		t.Fatal("raid voucher recovery failed", err)
	}
	independentVoucherWallet(t, store, paid, 75)
	before := string(paid.State)
	grants, paid, err := s.Claim(ctx, paid, plan.Run, now)
	if err != nil || string(paid.State) != before || len(grants) != 3 || grants[2].CeraAdded != 50 || len(grants[2].Slots) != 0 {
		t.Fatal("raid paid twice or currency receipt missing", grants, err)
	}
	independentVoucherWallet(t, store, paid, 75)
}
func TestIndependentLegionVoucherDoesNotConsumeOrBypassMaterialQuota(t *testing.T) {
	s, fake, rules := legionRewardFixture()
	store, role := independentVoucherSQLite(t, fake.role)
	s.Store = store
	independentVoucherCatalog(&s.Awarder.Catalog)
	ctx, now := context.Background(), time.Now()
	for _, run := range []string{"first-clear", "second-clear"} {
		saved, plan, err := s.Freeze(ctx, role, rules, run, now)
		if err != nil || !plan.Eligible {
			t.Fatal("no voucher list", plan, err)
		}
		if run == "second-clear" && (len(plan.Basic) != 1 || len(plan.Additional) != 0 || plan.Basic[0].Template != independentVoucherID) {
			t.Fatal("voucher bypassed material quota", plan)
		}
		role, _, err = s.Claim(ctx, saved, run)
		if err != nil {
			t.Fatal(err)
		}
	}
	if independentVoucherCount(t, role) != 0 {
		t.Fatal("automatic voucher entered bag")
	}
	independentVoucherWallet(t, store, role, 125)
	_, progress, err := readLegionRewards(role.State)
	if err != nil || progress.Counts["fixture:100"] != 1 {
		t.Fatal("voucher consumed material quota", progress, err)
	}
}
func TestIndependentLegionFullVoucherPageDoesNotBlockAutomaticCredit(t *testing.T) {
	s, fake, rules := legionRewardFixture()
	store, role := independentVoucherSQLite(t, fake.role)
	s.Store = store
	independentVoucherCatalog(&s.Awarder.Catalog)
	s.Awarder.Rules.Slots["[booster]"] = [2]uint16{80, 80}
	role = independentVoucherBag(t, store, role, "voucher-page-full", []inventory.BagItem{{Slot: 80, Template: independentVoucherID, Amount: 10000}})
	saved, _, err := s.Freeze(context.Background(), role, rules, "full-use", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	paid, _, err := s.Claim(context.Background(), saved, "full-use")
	if err != nil || independentVoucherCount(t, paid) != 10000 {
		t.Fatal("automatic voucher needed bag space or consumed owned coupons", err)
	}
	independentVoucherWallet(t, store, paid, 75)
}
func TestIndependentApocalypseVoucherReceiptAndAtomicRetry(t *testing.T) {
	s, fake, plan := apocalypseRewardFixture()
	store, role := independentVoucherSQLite(t, fake.role)
	s.Store = store
	independentVoucherCatalog(&s.Awarder.Catalog)
	role = independentVoucherBag(t, store, role, "full-materials", []inventory.BagItem{{Slot: 3, Template: 88, Amount: 1}, {Slot: 4, Template: 89, Amount: 1}})
	saved, frozen, err := s.Freeze(context.Background(), role, plan)
	if err != nil || frozen.Voucher != (loot.Award{Template: independentVoucherID, Amount: 1}) || len(frozen.AdditionalItems()) != 1 {
		t.Fatal(frozen, err)
	}
	before := string(saved.State)
	if _, _, err = s.Claim(context.Background(), saved, plan.Run); err == nil {
		t.Fatal("full material bag committed")
	}
	current, err := store.AdminCharacter(context.Background(), saved.ID)
	if err != nil || string(current.State) != before {
		t.Fatal("failed reward changed owner", err)
	}
	independentVoucherWallet(t, store, current, 25)
	current = independentVoucherBag(t, store, current, "free-materials", nil)
	paid, err := s.Recover(context.Background(), current)
	if err != nil || independentVoucherCount(t, paid) != 0 {
		t.Fatal("voucher recovery left bag item", err)
	}
	independentVoucherWallet(t, store, paid, 75)
	got, err := s.Granted(context.Background(), paid, plan.Run)
	if err != nil || !reflect.DeepEqual(got, frozen) {
		t.Fatal("currency receipt does not authorize displayed voucher", got, err)
	}
	before = string(paid.State)
	paid, receipt, err := s.Claim(context.Background(), paid, plan.Run)
	if err != nil || string(paid.State) != before || len(receipt.Additional) != 1 || receipt.Additional[0].CeraAdded != 50 || len(receipt.Additional[0].Slots) != 0 {
		t.Fatal("terminal replay paid twice or receipt missing", receipt, err)
	}
	independentVoucherWallet(t, store, paid, 75)
	broken := receipt
	broken.Additional = append([]inventory.AwardReceipt(nil), receipt.Additional...)
	broken.Additional[0].CeraAdded = 0
	if broken.Matches(frozen) {
		t.Fatal("empty slots and no committed Cera authorized voucher")
	}
	broken = receipt
	broken.Slots = nil
	broken.CeraAdded = 50
	if broken.Matches(frozen) {
		t.Fatal("ordinary primary reward accepted currency-only receipt")
	}
}
