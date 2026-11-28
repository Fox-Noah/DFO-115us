package database_test

import (
	"bytes"
	"context"
	"database/sql"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/workflow"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the same three vault bootstraps used after CMD4, through the real
// SQLite store. A character without a purchased account vault is ordinary.
func TestCharacterEntryVaultsPreserveUnopenedAccountVault(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "entry.sqlite3")
	store, err := database.Open(ctx, database.Config{Driver: database.DriverSQLite, SQLitePath: path})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	account, err := store.DevelopmentAccount(ctx, "vault-entry")
	if err != nil {
		t.Fatal(err)
	}
	version := strings.Repeat("a", 64)
	state := json.RawMessage(`{"level":80,"source_path":"character/swordman.chr","advancement":1,"unchanged":"keep"}`)
	role, err := store.CreateCharacter(ctx, database.Character{AccountID: account, Name: "VaultEntry", ConfigVersion: version, Request: []byte{0}, State: state}, 24)
	if err != nil {
		t.Fatal(err)
	}
	service := workflow.VaultService{Store: store, VaultService: inventory.VaultService{Rules: inventory.VaultRules{
		SourceSHA256: version, InitialSlots: 8, InitialSecondarySlots: 24, VerifiedSlots: []uint16{8, 24},
		Account: &inventory.AccountVaultRules{RequiredLevel: 60, Upgrades: [][6]int64{{8, 100000000, 3262, 100, 0, -1}}},
	}}}
	for _, space := range []byte{2, 45} {
		if _, err := service.BootstrapSpace(ctx, role, space); err != nil {
			t.Fatal(space, err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for n := 0; n < 2; n++ {
		payload, err := service.BootstrapAccount(ctx, role)
		want, _ := protocol.AccountVaultRestore(0, 0, nil)
		if err != nil || !bytes.Equal(payload, want) {
			t.Fatalf("unopened account vault blocks entry: %v", err)
		}
		var rows int
		if err := db.QueryRow("SELECT count(*) FROM account_vaults WHERE account_id=?", account).Scan(&rows); err != nil || rows != 0 {
			t.Fatalf("entry created an unopened account vault: rows=%d err=%v", rows, err)
		}
	}

	// Already-purchased capacity, gold, stackables and equipment survive a
	// real migration transaction and a reconnect without another roll.
	items := `[{"slot":3,"template":14,"amount":7},{"slot":5,"template":101,"is_equip":true}]`
	if _, err := db.Exec("INSERT INTO account_vaults(account_id,slots,gold,items) VALUES(?,?,?,?)", account, 8, 77, []byte(items)); err != nil {
		t.Fatal(err)
	}
	rolls := 0
	inventory.SetCustomEquipmentSource(func(item inventory.BagEquipment, _ inventory.CustomOptionOwner) (inventory.BagEquipment, error) {
		if item.CustomOptionsVersion != 0 {
			return item, nil
		}
		rolls++
		raw := inventory.EquipmentRow(item)
		binary.LittleEndian.PutUint16(raw[inventory.CustomOptionOffset:], 56000)
		item.Record, item.CustomOptionsVersion, item.CustomOptionsTemplate = append([]byte(nil), raw[:]...), 1, item.Template
		return item, nil
	})
	defer inventory.SetCustomEquipmentSource(nil)
	first, err := service.BootstrapAccount(ctx, role)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.BootstrapAccount(ctx, role)
	if err != nil || !bytes.Equal(first, second) || rolls != 1 {
		t.Fatalf("reconnect changed equipment: rolls=%d err=%v", rolls, err)
	}
	saved, err := store.LoadAccountVault(ctx, account, role.ID)
	if err != nil || saved.Slots != 8 || saved.Gold != 77 {
		t.Fatal(saved, err)
	}
	vault, err := inventory.ReadAccountVault(saved)
	if err != nil || len(vault.Items) != 2 || vault.Items[0].Amount != 7 || vault.Items[1].Equipment == nil {
		t.Fatal(vault, err)
	}
	if got := binary.LittleEndian.Uint16(vault.Items[1].Equipment.Record[inventory.CustomOptionOffset:]); got != 56000 {
		t.Fatal("lost affix", got)
	}

	// Invalid content remains an error and the migration must roll back.
	inventory.SetCustomEquipmentSource(func(inventory.BagEquipment, inventory.CustomOptionOwner) (inventory.BagEquipment, error) {
		return inventory.BagEquipment{}, fmt.Errorf("migration failure")
	})
	if _, err := service.BootstrapAccount(ctx, role); err == nil {
		t.Fatal("failed migration accepted")
	}
	after, err := store.LoadAccountVault(ctx, account, role.ID)
	if err != nil || !bytes.Equal(after.Items, saved.Items) || after.Gold != saved.Gold || after.Slots != saved.Slots {
		t.Fatal("failed migration mutated vault", err)
	}
}
