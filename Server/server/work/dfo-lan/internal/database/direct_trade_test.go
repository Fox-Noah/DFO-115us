package database

import (
	"context"
	"encoding/json"
	"testing"
)

func TestDirectTradeCommitsBothInventoriesOnce(t *testing.T) {
	ctx := context.Background()
	f, err := OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var parties [2]DirectTradeParty
	initial := [2]json.RawMessage{json.RawMessage(`{"gold":50}`), json.RawMessage(`{"gold":25}`)}
	final := [2]json.RawMessage{json.RawMessage(`{"gold":30}`), json.RawMessage(`{"gold":45}`)}
	for i, name := range []string{"TraderOne", "TraderTwo"} {
		account, err := f.DevelopmentAccount(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		role, err := f.CreateCharacter(ctx, Character{
			Name: name, AccountID: account, ConfigVersion: "trade-fixture",
			Request: []byte{0}, State: initial[i],
		}, 24)
		if err != nil {
			t.Fatal(err)
		}
		parties[i] = DirectTradeParty{account, role.ID, role.ConfigVersion}
	}
	assertSaved := func(want [2]json.RawMessage) {
		t.Helper()
		for i, p := range parties {
			state, err := f.CharacterState(ctx, p.CharacterID)
			if err != nil || string(state) != string(want[i]) {
				t.Fatalf("participant %d state %s, want %s: %v", i, state, want[i], err)
			}
		}
	}
	const key = "direct-trade:fixture-1"
	_, applied, err := f.CommitDirectTrade(ctx, parties, key, func([2]Character) ([2]json.RawMessage, error) {
		return [2]json.RawMessage{final[0], json.RawMessage(`{`)}, nil
	})
	if err == nil || applied {
		t.Fatal("accepted invalid second inventory")
	}
	assertSaved(initial)
	_, applied, err = f.CommitDirectTrade(ctx, parties, key, func(roles [2]Character) ([2]json.RawMessage, error) {
		for i, role := range roles {
			if string(role.State) != string(initial[i]) {
				t.Fatalf("prepare received unexpected state %s", role.State)
			}
		}
		return final, nil
	})
	if err != nil || !applied {
		t.Fatalf("apply=%t: %v", applied, err)
	}
	_, applied, err = f.CommitDirectTrade(ctx, parties, key, func([2]Character) ([2]json.RawMessage, error) {
		t.Fatal("replay called the mutation")
		return final, nil
	})
	if err != nil || applied {
		t.Fatalf("replay applied=%t: %v", applied, err)
	}
	assertSaved(final)
}
