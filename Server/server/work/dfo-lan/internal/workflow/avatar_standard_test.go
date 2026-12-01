package workflow

import (
	"context"

	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"

	"testing"
)

func ownedLegacyAvatar(slot uint16, emblem uint32) inventory.BagEquipment {
	opts := make([]byte, 30)
	binary.LittleEndian.PutUint16(opts, 65535)
	binary.LittleEndian.PutUint32(opts[2:], emblem)
	return inventory.BagEquipment{Slot: slot, Template: 201, Durability: 99, Period: 12345, AvatarOptions: opts, ExtraFields: map[string]json.RawMessage{"private_instance": json.RawMessage(`"keep"`)}}
}

func seedAvatarStandardVaultMail(t *testing.T, f *database.TestFixture, role database.Character, malformed bool) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.LoadVault(ctx, role.AccountID, role.ID, 24, role.ConfigVersion); err != nil {
		t.Fatal(err)
	}
	eq := ownedLegacyAvatar(0, 301)
	vault, err := json.Marshal([]inventory.VaultItem{{Slot: 0, Template: 201, Amount: 1, IsEquip: true, Equipment: &eq}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SeedVaultItems(ctx, role.ID, vault); err != nil {
		t.Fatal(err)
	}
	eq = ownedLegacyAvatar(0, 302)
	if malformed {
		eq.AvatarOptions = []byte{1}
	}
	mailItem, err := json.Marshal(inventory.MailItem{Space: 1, Equipment: &eq})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.CommitSystemMail(ctx, role.AccountID, role.ID, role.ConfigVersion, "avatar-setup", "system-mail-v1", "Avatar", "Gift", []database.MailAsset{{Item: mailItem}}); err != nil {
		t.Fatal(err)
	}
}
