package main

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"encoding/json"
	"testing"
)

func TestDirectTradeSessionRequiresBothConfirmationsOfSameRevision(t *testing.T) {
	ctx := context.Background()
	f, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	s := directTradeSession{key: "direct-trade:confirmation-test"}
	state := json.RawMessage(`{"inventory":{"gold":100}}`)
	for i, name := range []string{"TradeOwner", "TradePeer"} {
		account, err := f.DevelopmentAccount(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		role, err := f.CreateCharacter(ctx, database.Character{
			AccountID: account, Name: name, ConfigVersion: "trade-fixture", State: state, Request: []byte{0},
		}, 24)
		if err != nil {
			t.Fatal(err)
		}
		s.parties[i] = database.DirectTradeParty{AccountID: account, CharacterID: role.ID, ConfigVersion: role.ConfigVersion}
	}
	a, b := s.parties[0].CharacterID, s.parties[1].CharacterID
	rev, err := s.accept(b)
	if err != nil {
		t.Fatal(err)
	}
	var appliedCount int
	exchange := func(states [2]json.RawMessage, offers [2]inventory.DirectTradeOffer) ([2]json.RawMessage, error) {
		appliedCount++
		if offers[1].Gold != 10 {
			t.Fatalf("wrong offer settled: %+v", offers)
		}
		return states, nil
	}
	confirm := func(actor int64, version uint64) (bool, error) {
		_, applied, err := s.confirm(ctx, actor, version, state, f.Storage(), exchange)
		return applied, err
	}
	if applied, err := confirm(a, rev); applied || err == nil {
		t.Fatalf("confirmation before lock applied=%t, err=%v", applied, err)
	}
	next, err := s.changeOffer(b, inventory.DirectTradeOffer{Gold: 10})
	if err != nil || next == rev {
		t.Fatalf("offer revision=%d, err=%v", next, err)
	}
	if !s.setLocked(a, true) || !s.setLocked(b, true) {
		t.Fatal("could not lock both offers")
	}
	next = s.currentRevision()
	if applied, err := confirm(b, rev); applied || err == nil {
		t.Fatal("accepted stale offer revision")
	}
	if applied, err := confirm(b, next); applied || err != nil {
		t.Fatalf("stale first confirmation counted: applied=%t, err=%v", applied, err)
	}
	if !s.setLocked(a, false) {
		t.Fatal("could not unlock")
	}
	if applied, err := confirm(b, s.currentRevision()); applied || err == nil {
		t.Fatal("accepted confirmation after a participant unlocked")
	}
	if !s.setLocked(a, true) {
		t.Fatal("could not lock again")
	}
	next = s.currentRevision()
	if applied, err := confirm(a, next); applied || err != nil {
		t.Fatalf("reused confirmation from before unlock: applied=%t, err=%v", applied, err)
	}
	if applied, err := confirm(b, next); !applied || err != nil {
		t.Fatalf("both current confirmations: applied=%t, err=%v", applied, err)
	}
	if applied, err := confirm(a, next); applied || err == nil || appliedCount != 1 {
		t.Fatalf("closed trade accepted replay: applied=%t, err=%v, calls=%d", applied, err, appliedCount)
	}
}
