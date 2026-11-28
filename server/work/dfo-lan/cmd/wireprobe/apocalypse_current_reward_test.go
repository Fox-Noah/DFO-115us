package main

import (
	"bytes"
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/database"
	"dfolan/internal/dungeon"
	"dfolan/internal/inventory"
	"dfolan/internal/legion"
	"dfolan/internal/loot"
	"dfolan/internal/savecontract"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestApocalypseCurrentEmptyGearPolicyRefusesBeforeCommit(t *testing.T) {
	w := apocalypseRewardSession(t, 0, 6)
	prepareApocalypseRewardFixture(t, w)
	old := apocalypseFlipGearPool
	apocalypseFlipGearPool = legion.ApocalypseFlipGearPool{Tiers: []legion.ApocalypseFlipGearTier{{Rarity: 2, Weight: 15}, {Rarity: 3, Weight: 35}, {Rarity: 4, Weight: 50}}}
	t.Cleanup(func() { apocalypseFlipGearPool = old })
	if _, err := w.apocalypseTerminalReward(legion.CmdRewardEnd, "fixture"); err == nil || !strings.Contains(err.Error(), "no current wearable candidates") {
		t.Fatalf("empty current gear policy must be explicit business refusal: %v", err)
	}
	if w.apocalypse.Rewarded || w.apocalypseGrant != nil {
		t.Fatal("empty current pool marked reward paid")
	}
}

func TestApocalypseCurrentRewardCommitsAndReplaysSavedPlan(t *testing.T) {
	ctx := context.Background()
	fixture, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fixture.Close() })
	store := fixture.Storage()
	if err = store.MigrateCharacterEvents(ctx); err != nil {
		t.Fatal(err)
	}
	account, err := store.DevelopmentAccount(ctx, "apocalypse-current-source")
	if err != nil {
		t.Fatal(err)
	}
	state, err := inventory.SaveBag(json.RawMessage(`{"level":100,"future":{"keep":true}}`), inventory.Bag{Version: "ordinary-bag-v1"})
	if err != nil {
		t.Fatal(err)
	}
	role, err := store.CreateCharacter(ctx, database.Character{AccountID: account, Name: "ApocalypseCurrent", ConfigVersion: savecontract.Identity(), State: state, Request: []byte{0}}, 24)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := inventory.LoadBagRules("../../configs/inventory.current37.json")
	if err != nil {
		t.Fatal(err)
	}
	w := apocalypseRewardSession(t, 0, 6)
	w.role, w.account, w.store = role, account, store
	terminal := legion.ApocalypseEndpoint(w.apocalypse.Choice)
	w.activeDungeon = &dungeon.Session{Definition: catalog.DungeonDefinition{ID: legion.ApocalypseStageDungeons[terminal]}, RunID: "terminal-room"}
	w.activeDungeon.MarkSceneCompleted()
	w.apocalypse.Cleared = terminal
	w.apocalypse.RunStartedAt = time.Now().Add(-time.Minute)
	index := int64(1)
	w.legion.catalog.Operations = []catalog.ApocalypseOperation{{Index: &index, Reward: &catalog.ApocalypseReward{Label: "local", Values: []float64{42, 3, 1000000, 1, 1}}}}
	w.legion.catalog.SHA256 = "1111111111111111111111111111111111111111111111111111111111111111"
	plan, err := legion.PlanForChoice(w.legion.catalog, w.legion.clock, 0)
	if err != nil {
		t.Fatal(err)
	}
	table, err := legion.ApocalypseRewardFromPlan(0, plan, "current")
	if err != nil {
		t.Fatal(err)
	}
	items := map[uint32]catalog.LootItem{}
	for _, item := range table.Grant {
		items[item.Template] = catalog.LootItem{ID: item.Template, Kind: "stackable", StackableType: "[etc]", StackLimit: 10000}
	}
	w.loot = &loot.Service{Catalog: catalog.LootCatalog{Source: pvf.ArchiveSnapshot{Checksum: savecontract.Identity()}, Items: items}, BagRules: rules}
	oldPool := apocalypseFlipGearPool
	apocalypseFlipGearPool = legion.ApocalypseFlipGearPool{}
	t.Cleanup(func() { apocalypseFlipGearPool = oldPool })
	first, err := w.apocalypseTerminalReward(legion.CmdRewardEnd, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Granted) != len(table.Grant) || first.Granted[0] != (legion.ApocalypseRewardItem{Template: 42, Amount: 3}) {
		t.Fatal("current reward did not reach persisted grant")
	}
	savedState := append([]byte(nil), w.role.State...)
	body, err := store.CharacterEventReceipt(ctx, account, role.ID, "apocalypse-terminal:"+w.apocalypse.ID)
	if err != nil {
		t.Fatal(err)
	}
	var receipt apocalypseRewardReceipt
	if err = json.Unmarshal(body, &receipt); err != nil || receipt.Table.Policy == "" || receipt.Items[0].Template != 42 {
		t.Fatalf("receipt lost current source/policy: %v", err)
	}
	for _, packet := range first.Plan {
		if packet.ID == legion.NotiClearRewardBasic && (binary.LittleEndian.Uint32(packet.Payload) != 42 || binary.LittleEndian.Uint32(packet.Payload[4:]) != 3) {
			t.Fatal("wire differs from committed template/count")
		}
	}
	// Simulate a retry after a rules change and a stale in-memory role. The event
	// must use its original receipt and persisted state without recomputing grants.
	w.apocalypse.Rewarded = false
	w.role.State = state
	w.legion.catalog.Operations[0].Reward.Values[0] = 43
	w.legion.catalog.Operations[0].Reward.Values[1] = 7
	again, err := w.apocalypseTerminalReward(legion.CmdRewardEnd, "replay")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(savedState, w.role.State) || again.Granted[0].Template != 42 || again.Granted[0].Amount != 3 {
		t.Fatal("replay lost saved state/reward")
	}
	for _, packet := range again.Plan {
		if packet.ID == legion.NotiClearRewardBasic && binary.LittleEndian.Uint32(packet.Payload) != 42 {
			t.Fatal("replay displayed newly changed PVF reward")
		}
	}
	// A new run with an unknown current template fails before any state change.
	w.apocalypse.ID = "new-unknown-run"
	w.apocalypse.Rewarded = false
	if _, err := w.apocalypseTerminalReward(legion.CmdRewardEnd, "unknown"); err == nil {
		t.Fatal("unknown current template was accepted")
	}
	saved, err := store.AdminCharacter(ctx, role.ID)
	if err != nil || !bytes.Equal(savedState, saved.State) || w.apocalypse.Rewarded {
		t.Fatalf("failed reward changed state: %v", err)
	}
	if _, err := store.CharacterEventReceipt(ctx, account, role.ID, "apocalypse-terminal:new-unknown-run"); err == nil {
		t.Fatal("failed reward committed an event")
	}
}
