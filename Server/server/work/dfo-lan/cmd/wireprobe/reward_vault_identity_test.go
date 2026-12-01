package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"dfolan/internal/workflow"

	"github.com/stretchr/testify/require"
)

// Reward-created rows use the vault contract; old rows carrying a character
// identity are restored by their capacity/items and normalized without a reset.
func TestVaultCapacityRowMustCarryTheVaultRulesIdentity(t *testing.T) {
	ctx := context.Background()
	fixture, err := database.OpenTestFixture(ctx)
	require.NoError(t, err)
	defer fixture.Close()
	store := fixture.Storage()
	account, err := store.DevelopmentAccount(ctx, "reward-vault-identity")
	require.NoError(t, err)

	rules := inventory.VaultRules{
		SourceSHA256:          strings.Repeat("a", 64),
		InitialSlots:          8,
		InitialSecondarySlots: 24,
		VerifiedSlots:         []uint16{8, 24, 40, 264},
	}
	svc := &workflow.VaultService{Store: store, VaultService: inventory.VaultService{Rules: rules}}

	newRole := func(name string, slot int) database.Character {
		t.Helper()
		role, err := store.CreateCharacter(ctx, database.Character{
			AccountID:     account,
			Name:          name,
			ConfigVersion: strings.Repeat("b", 64),
			Request:       []byte{1},
			State:         json.RawMessage(`{"unknown":"keep"}`),
		}, slot)
		require.NoError(t, err)
		return role
	}

	good := newRole("VaultGood", 24)
	// 夹具前提：两个身份必须真的不同 —— 否则这个用例什么也证明不了。
	require.NotEqual(t, rules.SourceSHA256, good.ConfigVersion)
	require.NoError(t, store.GrantVaultSlots(ctx, account, good.ID, rules.SourceSHA256, rules.InitialSlots, 264, false))
	if _, err := svc.BootstrapSpace(ctx, good, 2); err != nil {
		t.Fatalf("用金库规则身份建出来的行应当能过入场检查，实际被拒：%v", err)
	}

	legacy := newRole("VaultLegacy", 25)
	require.NoError(t, store.GrantVaultSlots(ctx, account, legacy.ID, legacy.ConfigVersion, rules.InitialSlots, 264, false))
	items := json.RawMessage(`[{"slot":263,"template":14,"amount":7}]`)
	require.NoError(t, fixture.SeedVaultItems(ctx, legacy.ID, items))
	for i := 0; i < 2; i++ {
		_, err := svc.BootstrapSpace(ctx, legacy, 2)
		require.NoError(t, err)
		v, err := store.LoadVault(ctx, account, legacy.ID, rules.InitialSlots, rules.SourceSHA256)
		require.NoError(t, err)
		require.Equal(t, uint16(264), v.Slots)
		require.Equal(t, string(items), string(v.Items))
		require.Equal(t, rules.SourceSHA256, v.ConfigVersion)
	}
}
