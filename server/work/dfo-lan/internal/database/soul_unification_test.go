package database_test

import (
	"bytes"
	"context"
	"database/sql"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the exact login callback through its existing SQLite transaction.
// Two characters share one balance; replay and a failed merge must not mint,
// remove or partially save either the account or character side.
func TestSoulUnificationAtomicLoginMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "souls.sqlite3")
	store, err := database.Open(ctx, database.Config{Driver: database.DriverSQLite, SQLitePath: path})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	account, err := store.DevelopmentAccount(ctx, "soul-unification")
	if err != nil {
		t.Fatal(err)
	}
	version := strings.Repeat("a", 64)
	var roles []database.Character
	for _, name := range []string{"SoulOne", "SoulTwo"} {
		state := json.RawMessage(`{"unchanged":"keep","inventory":{"version":"ordinary-bag-v1","gold":53,"items":[{"slot":121,"Template":10361515,"Amount":5},{"slot":122,"Template":10158124,"Amount":7},{"slot":123,"Template":6001,"Amount":2}]}}`)
		role, err := store.CreateCharacter(ctx, database.Character{AccountID: account, Name: name, ConfigVersion: version, Request: []byte{0}, State: state}, 24)
		if err != nil {
			t.Fatal(err)
		}
		roles = append(roles, role)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	raw := []byte(`{"version":"account-materials-v1","counts":{"374":11,"378":13,"379":17,"0":19,"1":23}}`)
	if _, err := db.Exec("INSERT INTO account_material_storage(account_id,counts) VALUES(?,?)", account, raw); err != nil {
		t.Fatal(err)
	}
	apply := func(current database.Character, counts json.RawMessage) (json.RawMessage, json.RawMessage, error) {
		return inventory.MigrateAccountMaterialState(current.State, counts)
	}
	for i, role := range roles {
		var firstState, firstCounts json.RawMessage
		for pass := 0; pass < 2; pass++ {
			saved, counts, err := store.CommitAccountMaterialSweep(ctx, account, role.ID, version, apply)
			if err != nil {
				t.Fatal(err)
			}
			m, err := inventory.ReadAccountMaterials(counts)
			if err != nil || m.Count(10158124) != uint32(36+i*12) || m.Count(10361515) != m.Count(10158124) || m.Count(10361516) != 17 || m.Count(10415190) != 19 || m.Count(10415191) != 23 {
				t.Fatal(m, err)
			}
			if bytes.Contains(counts, []byte(`"378"`)) {
				t.Fatal("retired slot was not durably removed")
			}
			b, err := inventory.ReadBag(saved.State)
			if err != nil || b.Gold != 53 || len(b.Items) != 1 || b.Items[0].Template != 6001 || b.Items[0].Amount != 2 || !bytes.Contains(saved.State, []byte(`"unchanged":"keep"`)) {
				t.Fatal(b, string(saved.State), err)
			}
			if pass == 0 {
				firstState, firstCounts = saved.State, counts
			} else if !bytes.Equal(firstState, saved.State) || !bytes.Equal(firstCounts, counts) {
				t.Fatal("login replay changed stock")
			}
		}
	}
	// A new legacy bag plus overflowing shared balance rolls the whole pair back.
	full := []byte(`{"version":"account-materials-v1","counts":{"374":4294967295,"378":1}}`)
	if _, err := db.Exec("UPDATE account_material_storage SET counts=? WHERE account_id=?", full, account); err != nil {
		t.Fatal(err)
	}
	before, err := store.AdminCharacter(ctx, roles[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.CommitAccountMaterialSweep(ctx, account, roles[0].ID, version, apply); err == nil {
		t.Fatal("overflow commit succeeded")
	}
	after, err := store.AdminCharacter(ctx, roles[0].ID)
	if err != nil || !bytes.Equal(before.State, after.State) {
		t.Fatal("failed migration changed character", err)
	}
	counts, err := store.AccountMaterials(ctx, account)
	if err != nil || !bytes.Equal(full, counts) {
		t.Fatal("failed migration changed account", string(counts), err)
	}
}
