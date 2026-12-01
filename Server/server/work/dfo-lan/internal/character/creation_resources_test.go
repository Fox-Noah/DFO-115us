package character_test

import (
	"context"
	"encoding/hex"
	"testing"

	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
)

func TestCreateKeepsAccountCurrencyAndHasNoExtraResources(t *testing.T) {
	ctx := context.Background()
	fixture, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fixture.Close() })
	account, err := fixture.DevelopmentAccount(ctx, "ordinary-creation")
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.SeedAccountCurrency(ctx, account, 12400); err != nil {
		t.Fatal(err)
	}
	const sum = "1111111111111111111111111111111111111111111111111111111111111111"
	service, err := character.New(fixture.Storage(), catalog.Characters{
		Source: pvf.ArchiveSnapshot{Checksum: sum},
		Professions: map[byte]catalog.Profession{0: {
			ID: 0, Job: "[swordman]", Path: "character/swordman/swordman.chr", RawSHA256: sum,
			InitialAttributes: map[string]float32{"[hp max]": 100, "[mp max]": 100},
		}},
	}, character.Rules{MaxCharacters: 24, InitialLevel: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first", "other"} {
		request, err := hex.DecodeString("000400000063657a7a000000000000ff0001000000000000")
		if err != nil {
			t.Fatal(err)
		}
		// The native name length is four bytes in this verified request.
		copy(request[5:9], name[:4])
		role, err := service.Create(ctx, account, request)
		if err != nil {
			t.Fatal(err)
		}
		retried, err := service.Create(ctx, account, request)
		if err != nil || retried.ID != role.ID {
			t.Fatalf("creation retry: role=%d retry=%d err=%v", role.ID, retried.ID, err)
		}
		for _, saved := range []character.Character{role, retried} {
			bag, err := inventory.ReadBag(saved.State)
			if err != nil {
				t.Fatal(err)
			}
			if bag.Gold != 0 || len(bag.Items) != 0 || len(bag.PetItems) != 0 || len(bag.Special) != 0 {
				t.Fatalf("new character received unrelated resources: gold=%d items=%v pets=%v special=%v", bag.Gold, bag.Items, bag.PetItems, bag.Special)
			}
		}
		cera, err := fixture.AccountCera(ctx, account)
		if err != nil || cera != 12400 {
			t.Fatalf("creation changed account currency: %d, %v", cera, err)
		}
	}
	roles, err := fixture.Characters(ctx, account)
	if err != nil || len(roles) != 2 {
		t.Fatalf("expected two ordinary characters: count=%d err=%v", len(roles), err)
	}
}
