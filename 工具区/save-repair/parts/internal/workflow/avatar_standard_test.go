package workflow

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/database"
	"dfolan/internal/inventory"

	"encoding/json"
	"strings"
	"testing"
)

func avatarStandardFixture(t *testing.T) (*database.TestFixture, *AvatarStandardService, database.Character) {
	t.Helper()
	ctx := context.Background()
	f, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	account, err := f.DevelopmentAccount(ctx, "avatar-standard-owner")
	if err != nil {
		t.Fatal(err)
	}
	source := strings.Repeat("b", 64)
	equipment, err := inventory.NewEquipmentCatalog(inventory.EquipmentCatalog{Source: pvf.ArchiveSnapshot{Checksum: source}, Rows: []inventory.EquipmentDefinition{
		{ID: 201, Path: "equipment/avatar/201.equ", SHA256: source, Fields: map[string][]pvf.Token{
			"[equipment type]": {{Type: 6, Text: "[skin avatar]"}}, "[grade]": {{Type: 0, Value: 3}}, "[rarity]": {{Type: 0, Value: 2}},
		}},
	}}, source)
	if err != nil {
		t.Fatal(err)
	}
	items := catalog.LootCatalog{Source: pvf.ArchiveSnapshot{Checksum: source}, Items: map[uint32]catalog.LootItem{
		301:  {ID: 301, Kind: "stackable", StackableType: "[emblem]", StackLimit: 10},
		302:  {ID: 302, Kind: "stackable", StackableType: "[emblem]", StackLimit: 10},
		6000: {ID: 6000, Kind: "stackable", StackableType: "[emblem]", StackLimit: 1},
	}}
	rules := inventory.BagRules{Source: source, MissingStackLimit: 10, Slots: map[string][2]uint16{"[emblem]": {65, 65}}}
	bag := inventory.Bag{Version: "ordinary-bag-v1", Items: []inventory.BagItem{{Slot: 65, Template: 6000, Amount: 1}}, Special: map[byte][]inventory.BagEquipment{1: {ownedLegacyAvatar(2, 301)}}, Worn: []inventory.BagEquipment{ownedLegacyAvatar(11, 302)}}
	state, err := inventory.SaveBag(json.RawMessage(`{"unrelated":{"private":true}}`), bag)
	if err != nil {
		t.Fatal(err)
	}
	role, err := f.CreateCharacter(ctx, database.Character{AccountID: account, Name: "AvatarOwner", Request: []byte{0}, ConfigVersion: source, State: state}, 24)
	if err != nil {
		t.Fatal(err)
	}
	s := &AvatarStandardService{Store: f.Storage(), Standard: &inventory.AvatarStandardizer{Equipment: equipment}, Awarder: &inventory.Awarder{Catalog: items, Rules: rules, Equipment: equipment}}
	return f, s, role
}

func TestAvatarStandardSQLiteOwnedContainersAndDurableRefundEscrow(t *testing.T) {
	ctx := context.Background()
	f, s, role := avatarStandardFixture(t)
	seedAvatarStandardVaultMail(t, f, role, false)
	// The migration reads the current persisted snapshot, including mail setup.
	role, _ = f.AdminCharacter(ctx, role.ID)
	saved, fresh, err := s.Reconcile(ctx, role)
	if err != nil || !fresh {
		t.Fatal("migrate", fresh, err)
	}
	state, err := ReadAvatarStandardState(saved.State)
	if err != nil || state.Version != 1 || state.Pending[301] != 2 || state.Pending[302] != 2 {
		t.Fatal("lost full-bag escrow", state, err)
	}
	bag, _ := inventory.ReadBag(saved.State)
	for _, item := range []inventory.BagEquipment{bag.Special[1][0], bag.Worn[0]} {
		if item.Period != 0 || item.Durability != 0 || len(item.AvatarOptions) != 0 || item.AvatarStandardVersion != 1 || string(item.ExtraFields["private_instance"]) != `"keep"` {
			t.Fatal("held instance not normalized losslessly", item)
		}
	}
	vault, err := f.LoadVault(ctx, role.AccountID, role.ID, 24, role.ConfigVersion)
	var rows []inventory.VaultItem
	if err != nil || json.Unmarshal(vault.Items, &rows) != nil || rows[0].Equipment.AvatarStandardVersion != 1 {
		t.Fatal("vault not committed", err)
	}
	mails, err := f.Mailbox(ctx, role.AccountID, role.ID)
	var attached inventory.MailItem
	if err != nil || len(mails) != 1 || json.Unmarshal(mails[0].Assets[0].Item, &attached) != nil || attached.Equipment.AvatarStandardVersion != 1 || mails[0].Assets[0].Claimed {
		t.Fatal("mail not committed", err)
	}
	before := string(saved.State)
	if _, fresh, err := s.Reconcile(ctx, saved); err != nil || fresh {
		t.Fatal("full bag created duplicate event", fresh, err)
	}
	if current, _ := f.CharacterState(ctx, role.ID); string(current) != before {
		t.Fatal("full bag retry changed owned assets")
	}
	reopened, err := f.Reopen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	s.Store = reopened
	for _, want := range []uint32{301, 302} {
		bag, _ := inventory.ReadBag(saved.State)
		bag.Items = nil // player has made room between sessions
		saved.State, err = inventory.SaveBag(saved.State, bag)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SeedCharacterState(ctx, role.ID, saved.State); err != nil {
			t.Fatal(err)
		}
		saved, fresh, err = s.Reconcile(ctx, saved)
		if err != nil || !fresh {
			t.Fatal("escrow retry", want, fresh, err)
		}
		bag, _ = inventory.ReadBag(saved.State)
		if len(bag.Items) != 1 || bag.Items[0].Template != want || bag.Items[0].Amount != 2 {
			t.Fatal("original emblem not returned exactly", bag.Items)
		}
		state, _ = ReadAvatarStandardState(saved.State)
		if state.Pending[want] != 0 {
			t.Fatal("claimed escrow remained", state)
		}
	}
	if state.RefundSequence != 2 || len(state.Pending) != 0 {
		t.Fatal("escrow not fully drained", state)
	}
	if _, fresh, err := s.Reconcile(ctx, saved); err != nil || fresh {
		t.Fatal("cleared escrow replay", fresh, err)
	}
	if !strings.Contains(string(saved.State), `"unrelated":{"private":true}`) {
		t.Fatal("unrelated save lost")
	}
}

func TestAvatarStandardSQLiteMalformedAttachmentRollsBackAllOwnedAssets(t *testing.T) {
	ctx := context.Background()
	f, s, role := avatarStandardFixture(t)
	seedAvatarStandardVaultMail(t, f, role, true)
	role, _ = f.AdminCharacter(ctx, role.ID)
	beforeVault, _ := f.LoadVault(ctx, role.AccountID, role.ID, 24, role.ConfigVersion)
	beforeEvents, _ := f.EventCount(ctx, role.ID)
	if _, _, err := s.Reconcile(ctx, role); err == nil {
		t.Fatal("malformed emblem records silently erased")
	}
	after, _ := f.CharacterState(ctx, role.ID)
	afterVault, _ := f.LoadVault(ctx, role.AccountID, role.ID, 24, role.ConfigVersion)
	afterEvents, _ := f.EventCount(ctx, role.ID)
	if string(after) != string(role.State) || string(afterVault.Items) != string(beforeVault.Items) || afterEvents != beforeEvents {
		t.Fatal("failed cross-container migration partly committed")
	}
}
