package database

import (
	"dfolan/internal/database/sqlcgen"
	"dfolan/internal/inventory"
	"encoding/json"
	"strings"
	"testing"
)

func TestLoadVaultWithRulesPreservesLegacyState(t *testing.T) {
	for _, old := range []string{"", "legacy-vault", strings.Repeat("c", 64)} {
		for _, secondary := range []bool{false, true} {
			t.Run(old+map[bool]string{false: "/primary", true: "/secondary"}[secondary], func(t *testing.T) {
				s, ctx, account, role, version := vaultGrantFixture(t)
				rules := inventory.VaultRules{SourceSHA256: version, InitialSlots: 8, InitialSecondarySlots: 24, VerifiedSlots: []uint16{8, 24, 40, 264}}
				space := byte(2)
				if secondary {
					space = 45
				}
				if err := s.GrantVaultSlots(ctx, account, role.ID, version, 8, 264, secondary); err != nil {
					t.Fatal(err)
				}
				// Keep the original byte layout, unknown progress fields and purchased capacity.
				items := json.RawMessage(`[ {"slot":263,"template":123,"amount":7}, {"slot":0,"template":456,"is_equip":true,"durability":90} ]`)
				if err := savePersonalVaultItems(ctx, s.queries, role.ID, items, secondary); err != nil {
					t.Fatal(err)
				}
				var err error
				if secondary {
					err = s.queries.NormalizeSecondaryVaultIdentity(ctx, sqlcgen.NormalizeSecondaryVaultIdentityParams{CharacterID: role.ID, ConfigVersion: old})
				} else {
					err = s.queries.NormalizePrimaryVaultIdentity(ctx, sqlcgen.NormalizePrimaryVaultIdentityParams{CharacterID: role.ID, ConfigVersion: old})
				}
				if err != nil {
					t.Fatal(err)
				}
				for i := 0; i < 2; i++ {
					v, err := s.LoadVaultWithRules(ctx, account, role.ID, rules, space)
					if err != nil {
						t.Fatal(err)
					}
					if v.Slots != 264 || string(v.Items) != string(items) || v.ConfigVersion != version {
						t.Fatalf("restore %d: %+v", i, v)
					}
				}
				stored, err := lockPersonalVault(ctx, s.queries, role.ID, secondary)
				if err != nil || stored.ConfigVersion != version || string(stored.Items) != string(items) {
					t.Fatalf("persisted vault: %+v %v", stored, err)
				}
				got, err := s.AdminCharacter(ctx, role.ID)
				if err != nil || string(got.State) != string(role.State) || got.ConfigVersion != role.ConfigVersion {
					t.Fatalf("role changed: %+v %v", got, err)
				}
			})
		}
	}
}

func TestLoadVaultWithRulesRejectsInvalidDataWithoutRewriting(t *testing.T) {
	for _, tc := range []struct {
		name  string
		slots uint16
		items string
	}{
		{"capacity", 24, `[]`},
		{"out of range", 8, `[{"slot":8,"template":1,"amount":1}]`},
		{"duplicate", 8, `[{"slot":0,"template":1,"amount":1},{"slot":0,"template":2,"amount":1}]`},
		{"zero amount", 8, `[{"slot":0,"template":1,"amount":0}]`},
		{"unknown field", 8, `[{"slot":0,"template":1,"amount":1,"unknown":2}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, ctx, account, role, version := vaultGrantFixture(t)
			rules := inventory.VaultRules{SourceSHA256: version, InitialSlots: 8, VerifiedSlots: []uint16{8}}
			if _, err := s.LoadVault(ctx, account, role.ID, tc.slots, version); err != nil {
				t.Fatal(err)
			}
			if err := savePersonalVaultItems(ctx, s.queries, role.ID, json.RawMessage(tc.items), false); err != nil {
				t.Fatal(err)
			}
			if err := s.queries.NormalizePrimaryVaultIdentity(ctx, sqlcgen.NormalizePrimaryVaultIdentityParams{CharacterID: role.ID, ConfigVersion: ""}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.LoadVaultWithRules(ctx, account, role.ID, rules, 2); err == nil {
				t.Fatal("invalid current vault data accepted")
			}
			got, err := lockPersonalVault(ctx, s.queries, role.ID, false)
			if err != nil || got.Slots != tc.slots || got.ConfigVersion != "" || string(got.Items) != tc.items {
				t.Fatalf("invalid save was rewritten: %+v %v", got, err)
			}
		})
	}
}

func TestLoadVaultWithRulesOwnershipAndTransactionIdentity(t *testing.T) {
	s, ctx, account, role, version := vaultGrantFixture(t)
	rules := inventory.VaultRules{SourceSHA256: version, InitialSlots: 8, VerifiedSlots: []uint16{8}}
	if _, err := s.LoadVaultWithRules(ctx, account+100, role.ID, rules, 2); err == nil {
		t.Fatal("other account restored vault")
	}
	if _, err := s.LoadVault(ctx, account, role.ID, 8, version); err != nil {
		t.Fatal(err)
	}
	if err := s.queries.NormalizePrimaryVaultIdentity(ctx, sqlcgen.NormalizePrimaryVaultIdentityParams{CharacterID: role.ID, ConfigVersion: ""}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadVaultWithRules(ctx, account, role.ID, rules, 2); err != nil {
		t.Fatal(err)
	}
	apply := func(current Character, v VaultState) (json.RawMessage, json.RawMessage, error) {
		return current.State, v.Items, nil
	}
	if _, _, applied, err := s.CommitVaultTransfer(ctx, account, role.ID, role.ConfigVersion, version, "compatible-vault", []byte{1}, apply); err != nil || !applied {
		t.Fatalf("compatible write: %v %v", applied, err)
	}
	if _, _, _, err := s.CommitVaultTransfer(ctx, account, role.ID, role.ConfigVersion, strings.Repeat("c", 64), "other-version", []byte{1}, apply); err == nil {
		t.Fatal("stale transaction identity accepted")
	}
}
