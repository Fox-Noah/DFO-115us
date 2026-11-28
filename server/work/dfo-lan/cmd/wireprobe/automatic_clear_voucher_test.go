package main

import (
	"bytes"
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/database"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/loot"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func automaticVoucherWorld(t *testing.T) (*worldSession, *database.TestFixture, loot.CardPlan, loot.MoonRewardPlan) {
	t.Helper()
	ctx := context.Background()
	f, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	account, err := f.DevelopmentAccount(ctx, "auto-card-world")
	if err != nil {
		t.Fatal(err)
	}
	c := catalog.LootCatalog{Source: pvf.ArchiveSnapshot{Checksum: strings.Repeat("a", 64)}, Items: map[uint32]catalog.LootItem{
		199991500: {ID: 199991500, Kind: "stackable", StackableType: "[waste]", StackLimit: 10000, Script: catalog.ScriptRecord{Cells: []pvf.Token{{Type: 3, Text: "[auto use on drop]"}, {Type: 3, Text: "[local cera voucher]"}, {Type: 0, Value: 500}}}},
		17:        {ID: 17, Kind: "stackable", StackableType: "[etc]", StackLimit: 100},
	}}
	state, err := inventory.SaveBag(json.RawMessage(`{"keep":true}`), inventory.Bag{Version: "ordinary-bag-v1"})
	if err != nil {
		t.Fatal(err)
	}
	role, err := f.CreateCharacter(ctx, database.Character{AccountID: account, Name: "AutoCard", Request: []byte{0}, ConfigVersion: c.Source.SaveIdentity(), State: state}, 24)
	if err != nil {
		t.Fatal(err)
	}
	role.WireID = 7
	if err := f.SeedAccountCurrency(ctx, account, 25); err != nil {
		t.Fatal(err)
	}
	p := loot.CardPlan{Run: "0123456789abcdef0123456789abcdef", Source: role.ConfigVersion, Model: "reference90-free-gold-v1", Gold: 20, Items: [8]loot.Award{{Template: 17, Amount: 4}}, Voucher: loot.Award{Template: 199991500, Amount: 1}}
	mp := loot.MoonRewardPlan{Run: p.Run, Source: p.Source, Account: account, Character: role.ID, Grants: []loot.MoonRewardGrant{{Template: 17, Count: 4}, {Template: 199991500, Count: 1}}}
	for _, seed := range []struct {
		key, model string
		value      any
	}{{"cardplan:" + p.Run, p.Model, p}, {"moon-clear:" + p.Run, loot.MoonRewardModel, mp}} {
		_, _, err := f.CommitCharacterEvent(ctx, account, role.ID, p.Source, seed.key, seed.model, func(current database.Character) (json.RawMessage, json.RawMessage, error) {
			raw, err := json.Marshal(seed.value)
			return current.State, raw, err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	d := &dungeon.Session{RunID: p.Run}
	d.MarkSceneCompleted()
	w := &worldSession{store: f.Storage(), account: account, role: role, activeDungeon: d, cardPlan: &p, loot: &loot.Service{Catalog: c, BagRules: inventory.BagRules{Source: role.ConfigVersion, MissingStackLimit: 10000, Slots: map[string][2]uint16{"[etc]": {100, 100}, "[throw]": {65, 65}}}}, items: &inventory.ItemService{Catalog: c}}
	return w, f, p, mp
}

func requireAutomaticVoucherBalance(t *testing.T, packets []outboundPacket, want uint64) {
	t.Helper()
	body, err := protocol.CeraBalance(want)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range packets {
		if p.ID == 53 {
			if p.Kind != 0 || !bytes.Equal(p.Payload, body) {
				t.Fatalf("current balance mismatch %x want %x", p.Payload, body)
			}
			return
		}
	}
	t.Fatal("no NOTI53")
}

func TestAutomaticClearVoucherActualClaimPacketsAndSpentBalanceReplay(t *testing.T) {
	for _, kind := range []string{"ordinary", "moon", "azure"} {
		t.Run(kind, func(t *testing.T) {
			w, f, p, mp := automaticVoucherWorld(t)
			claim := func() ([]outboundPacket, error) { return w.grantFreeCard(0) }
			if kind == "moon" {
				w.moon.plan = &mp
				claim = func() ([]outboundPacket, error) { return w.moonClaim(0) }
			}
			if kind == "azure" {
				w.azure.flip.plan = &mp
				claim = func() ([]outboundPacket, error) { return w.azureClaim(0) }
			}
			packets, err := claim()
			if err != nil {
				t.Fatal(err)
			}
			requireAutomaticVoucherBalance(t, packets, 525)
			bag, err := inventory.ReadBag(w.role.State)
			if err != nil {
				t.Fatal(err)
			}
			if len(bag.Items) != 1 || bag.Items[0].Template != 17 || bag.Items[0].Amount != 4 {
				t.Fatal("automatic voucher remains in bag or materials lost", bag.Items)
			}
			ctx := context.Background()
			order := database.CashOrder{Key: "auto-clear-world-purchase", Account: w.account, Character: w.role.ID, Source: p.Source, Lines: []database.CashOrderLine{{Product: 3999901, Template: 17, Quantity: 1, Units: 1, UnitPrice: 500}}}
			if receipt, _, err := f.PurchaseCashToBag(ctx, order, func(state json.RawMessage) (json.RawMessage, error) { return state, nil }); err != nil || receipt.After != 25 {
				t.Fatal(receipt, err)
			}
			packets, err = claim()
			if err != nil {
				t.Fatal(err)
			}
			requireAutomaticVoucherBalance(t, packets, 25)
			if got, _ := f.AccountCera(ctx, w.account); got != 25 {
				t.Fatal("replay changed balance", got)
			}
		})
	}
}

func TestAutomaticClearVoucherConquestRecoveryPackets(t *testing.T) {
	for _, kind := range []string{"moon", "azure"} {
		t.Run(kind, func(t *testing.T) {
			w, _, _, _ := automaticVoucherWorld(t)
			var packets []outboundPacket
			var err error
			if kind == "moon" {
				w.moonConfig = &moonSoloConfig{}
				packets, err = w.moonTick(time.Now())
			} else {
				w.azureFlipCfg = &azureFlipConfig{}
				packets, err = w.azureRecoverPendingRewards()
			}
			if err != nil {
				t.Fatal(err)
			}
			requireAutomaticVoucherBalance(t, packets, 525)
			bag, _ := inventory.ReadBag(w.role.State)
			if len(bag.Items) != 1 || bag.Items[0].Template != 17 {
				t.Fatal("recovered voucher left in bag", bag.Items)
			}
		})
	}
}

func TestAutomaticClearVoucherBalanceRequiresFrozenAwardAndKeepsSpentZero(t *testing.T) {
	w, f, p, _ := automaticVoucherWorld(t)
	ctx := context.Background()
	for _, awards := range [][]loot.Award{nil, {{Template: 17, Amount: 4}}, {{Template: p.Voucher.Template, Amount: 0}}} {
		packets, err := w.clearVoucherAwardBalancePackets(ctx, awards...)
		if err != nil || len(packets) != 0 {
			t.Fatal("phase without automatic credit changed native packet sequence", packets, err)
		}
	}
	packets, err := w.clearVoucherAwardBalancePackets(ctx, p.Voucher)
	if err != nil {
		t.Fatal(err)
	}
	requireAutomaticVoucherBalance(t, packets, 25)
	if err := f.SeedAccountCurrency(ctx, w.account, 0); err != nil {
		t.Fatal(err)
	}
	packets, err = w.clearVoucherAwardBalancePackets(ctx, p.Voucher)
	if err != nil {
		t.Fatal(err)
	}
	requireAutomaticVoucherBalance(t, packets, 0)
}
