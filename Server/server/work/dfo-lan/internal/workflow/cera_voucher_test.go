package workflow

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func voucherUseFixture(t *testing.T, balance int64) (*database.TestFixture, *ItemService, database.Character, protocol.UseStackableRequest) {
	t.Helper()
	ctx := context.Background()
	f, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	account, err := f.DevelopmentAccount(ctx, "voucher-owner")
	if err != nil {
		t.Fatal(err)
	}
	c := catalog.LootCatalog{Source: pvf.ArchiveSnapshot{Checksum: strings.Repeat("a", 64)}, Items: map[uint32]catalog.LootItem{
		199991500: {ID: 199991500, Kind: "stackable", StackableType: "[waste]", StackLimit: 10000, Script: catalog.ScriptRecord{Path: "stackable/local_cera_voucher/199991500.stk", Cells: []pvf.Token{{Type: 3, Text: "[local cera voucher]"}, {Type: 0, Value: 500}}}},
	}}
	bag := inventory.Bag{Version: "ordinary-bag-v1", Items: []inventory.BagItem{{Slot: 65, Template: 199991500, Amount: 2}}}
	state, err := inventory.SaveBag(json.RawMessage(`{"level":18,"unrelated":{"keep":true}}`), bag)
	if err != nil {
		t.Fatal(err)
	}
	role, err := f.CreateCharacter(ctx, database.Character{AccountID: account, Name: "VoucherOwner", Request: []byte{0}, ConfigVersion: c.Source.SaveIdentity(), State: state}, 24)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SeedAccountCurrency(ctx, account, balance); err != nil {
		t.Fatal(err)
	}
	s := &ItemService{Store: f.Storage(), Items: &inventory.ItemService{Model: "voucher-test", Catalog: c}}
	return f, s, role, protocol.UseStackableRequest{Slot: 65, Template: 199991500, Instance: 1}
}

func TestCeraVoucherAtomicReplayPersistenceAndCashPurchase(t *testing.T) {
	ctx := context.Background()
	f, service, role, request := voucherUseFixture(t, 25)
	saved, receipt, fresh, err := service.Consume(ctx, role, request)
	if err != nil || !fresh || receipt.CeraAdded != 500 || receipt.CeraBalance != 525 || receipt.Remaining != 1 {
		t.Fatalf("use: %+v fresh=%v %v", receipt, fresh, err)
	}
	if !strings.Contains(string(saved.State), `"unrelated":{"keep":true}`) {
		t.Fatal("unrelated save overwritten")
	}
	_, replay, fresh, err := service.Consume(ctx, saved, request)
	if err != nil || fresh || replay.CeraBalance != 525 || replay.Remaining != 1 {
		t.Fatalf("replay: %+v fresh=%v %v", replay, fresh, err)
	}
	packet, err := protocol.CeraBalance(uint64(receipt.CeraBalance))
	if err != nil || len(packet) != 9 || binary.LittleEndian.Uint32(packet[1:]) != 525 {
		t.Fatal("balance projection", packet, err)
	}
	reopened, err := f.Reopen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if balance, err := reopened.AccountCera(ctx, role.AccountID); err != nil || balance != 525 {
		t.Fatal("wallet was not persisted", balance, err)
	}
	order := database.CashOrder{Key: "voucher-cash-purchase-0001", Account: role.AccountID, Character: role.ID, Source: role.ConfigVersion, Lines: []database.CashOrderLine{{Product: 3999901, Template: 199991500, Quantity: 1, Units: 1, UnitPrice: 500}}}
	bought, fresh, err := reopened.PurchaseCashToBag(ctx, order, func(state json.RawMessage) (json.RawMessage, error) { return state, nil })
	if err != nil || !fresh || bought.Charged != 500 || bought.After != 25 {
		t.Fatalf("earned currency cannot buy 500-point product: %+v %v %v", bought, fresh, err)
	}
	_, replay, fresh, err = service.Consume(ctx, saved, request)
	if err != nil || fresh || replay.CeraBalance != 25 {
		t.Fatal("replay reset a spent balance", replay, err)
	}
}

func TestCeraVoucherFailedCreditRetainsItemAndReceipt(t *testing.T) {
	ctx := context.Background()
	f, service, role, request := voucherUseFixture(t, math.MaxInt32)
	if _, _, _, err := service.Consume(ctx, role, request); err == nil {
		t.Fatal("overflowing credit succeeded")
	}
	state, err := f.CharacterState(ctx, role.ID)
	if err != nil || string(state) != string(role.State) {
		t.Fatal("failed exchange consumed voucher", err)
	}
	if count, err := f.EventCount(ctx, role.ID); err != nil || count != 0 {
		t.Fatal("failed exchange kept receipt", count, err)
	}
	if balance, err := f.AccountCera(ctx, role.AccountID); err != nil || balance != math.MaxInt32 {
		t.Fatal("failed exchange changed balance", balance, err)
	}
}

func TestCeraVoucherSourceAmountCanFundThreeThousandPointPackage(t *testing.T) {
	ctx := context.Background()
	f, service, role, request := voucherUseFixture(t, 2000)
	// A content edit changes the amount without changing the request or code.
	item := service.Items.Catalog.Items[request.Template]
	item.Script.Cells[1].Value = 1000
	service.Items.Catalog.Items[request.Template] = item
	_, receipt, fresh, err := service.Consume(ctx, role, request)
	if err != nil || !fresh || receipt.CeraAdded != 1000 || receipt.CeraBalance != 3000 {
		t.Fatal("voucher amount was not sourced from item content", receipt, err)
	}
	order := database.CashOrder{Key: "voucher-cash-package-0001", Account: role.AccountID, Character: role.ID, Source: role.ConfigVersion, Lines: []database.CashOrderLine{{Product: 3999902, Template: 199991500, Quantity: 1, Units: 1, UnitPrice: 3000}}}
	bought, fresh, err := f.PurchaseCashToBag(ctx, order, func(state json.RawMessage) (json.RawMessage, error) { return state, nil })
	if err != nil || !fresh || bought.Charged != 3000 || bought.After != 0 {
		t.Fatalf("3000-point package was not purchasable: %+v %v %v", bought, fresh, err)
	}
}
