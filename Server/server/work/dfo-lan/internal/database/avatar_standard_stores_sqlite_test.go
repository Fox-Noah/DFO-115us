package database

import (
	"context"
	"encoding/json"

	"strings"
	"testing"

	"dfolan/internal/database/sqlcgen"
)

func avatarOwnedStoreFixture(t *testing.T) (*Store, context.Context, int64, Character) {
	t.Helper()
	store, ctx := sqlcTestStore(t)
	account, err := store.DevelopmentAccount(ctx, "avatar-owned")
	if err != nil {
		t.Fatal(err)
	}
	role, err := store.CreateCharacter(ctx, Character{
		AccountID: account, Name: "OwnedAvatar", ConfigVersion: strings.Repeat("a", 64),
		Request: []byte{1}, State: json.RawMessage(`{"unrelated":"keep"}`),
	}, 24)
	if err != nil {
		t.Fatal(err)
	}
	return store, ctx, account, role
}

func seedAvatarOwnedVaults(t *testing.T, s *Store, ctx context.Context, account int64, role Character) {
	t.Helper()
	for _, space := range []byte{2, 45} {
		if _, err := s.LoadVault(ctx, account, role.ID, 24, role.ConfigVersion, space); err != nil {
			t.Fatal(err)
		}
		if err := savePersonalVaultItems(ctx, s.queries, role.ID,
			json.RawMessage(`[{"slot":0,"template":100,"amount":1}]`), space == 45); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.queries.EnsureAccountVault(ctx, account); err != nil {
		t.Fatal(err)
	}
	if err := s.queries.SaveAccountVault(ctx, sqlcgen.SaveAccountVaultParams{
		AccountID: account, Slots: 16, Gold: 34567,
		Items: json.RawMessage(`[{"slot":0,"template":100,"amount":1}]`),
	}); err != nil {
		t.Fatal(err)
	}
}
