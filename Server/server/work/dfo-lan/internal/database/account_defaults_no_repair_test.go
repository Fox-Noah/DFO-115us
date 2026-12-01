package database

import (
	"context"
	"testing"
)

func TestAccountDefaultsApplyOnlyAtCreation(t *testing.T) {
	ctx := context.Background()
	fixture, err := OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer fixture.Close()
	store := fixture.Storage()
	old, err := store.DevelopmentAccount(ctx, "old-account")
	if err != nil {
		t.Fatal(err)
	}
	if err = store.ConfigureCharacterSlotDefaults(24, 76, 100); err != nil {
		t.Fatal(err)
	}
	again, err := store.DevelopmentAccount(ctx, "old-account")
	if err != nil || again != old {
		t.Fatal(again, err)
	}
	bonus, err := store.AccountSlotBonus(ctx, old)
	if err != nil || bonus != 0 {
		t.Fatal("ordinary account lookup backfilled old data", bonus, err)
	}
	fresh, err := store.DevelopmentAccount(ctx, "new-account")
	if err != nil {
		t.Fatal(err)
	}
	bonus, err = store.AccountSlotBonus(ctx, fresh)
	if err != nil || bonus != 76 {
		t.Fatal("new account missed its creation default", bonus, err)
	}
	if _, err = store.DevelopmentAccount(ctx, "new-account"); err != nil {
		t.Fatal(err)
	}
	bonus, err = store.AccountSlotBonus(ctx, fresh)
	if err != nil || bonus != 76 {
		t.Fatal("repeat creation changed saved defaults", bonus, err)
	}
}
