package database

import (
	"encoding/json"
	"errors"

	"testing"

	"dfolan/internal/database/sqlcgen"
)

func TestSQLiteAvatarOwnedContainersDoNotCreateOrOpenVaults(t *testing.T) {
	s, ctx, account, role := avatarOwnedStoreFixture(t)
	check := func(key string) {
		t.Helper()
		_, applied, err := s.CommitCharacterEventTx(ctx, account, role.ID, role.ConfigVersion, key, "avatar-owned-test-v1",
			func(tx *Tx, current Character) (json.RawMessage, json.RawMessage, error) {
				containers, err := tx.LoadAvatarOwnedContainers(ctx)
				if err != nil {
					return nil, nil, err
				}
				if len(containers) != 0 {
					t.Fatalf("unopened containers returned: %+v", containers)
				}
				return current.State, json.RawMessage(`{}`), nil
			})
		if err != nil || !applied {
			t.Fatalf("read missing vaults: applied=%v err=%v", applied, err)
		}
	}
	check("missing")
	for _, space := range []byte{2, 45} {
		if _, err := lockPersonalVault(ctx, s.queries, role.ID, space == 45); !isNoRows(err) {
			t.Fatalf("space %d was created: %v", space, err)
		}
	}
	if _, err := lockSharedVault(ctx, s.queries, account); !isNoRows(err) {
		t.Fatalf("account vault was created: %v", err)
	}
	if err := s.queries.EnsureAccountVault(ctx, account); err != nil {
		t.Fatal(err)
	}
	check("unopened")
	vault, err := lockSharedVault(ctx, s.queries, account)
	if err != nil || vault.Slots != 0 || vault.Gold != 0 || string(vault.Items) != "[]" {
		t.Fatalf("unopened account vault changed: %+v err=%v", vault, err)
	}
}

func TestSQLiteAvatarOwnedContainersSaveOnlyItemsAndReplayOnce(t *testing.T) {
	s, ctx, account, role := avatarOwnedStoreFixture(t)
	seedAvatarOwnedVaults(t, s, ctx, account, role)
	applyCalls := 0
	for attempt := 0; attempt < 2; attempt++ {
		saved, applied, err := s.CommitCharacterEventTx(ctx, account, role.ID, role.ConfigVersion,
			"normalize-owned", "avatar-owned-test-v1", func(tx *Tx, current Character) (json.RawMessage, json.RawMessage, error) {
				applyCalls++
				containers, err := tx.LoadAvatarOwnedContainers(ctx)
				if err != nil {
					return nil, nil, err
				}
				if len(containers) != 3 || containers[0].Space != 2 || containers[1].Space != 45 || containers[2].Space != 12 {
					t.Fatalf("containers = %+v; want 2,45,12", containers)
				}
				for _, container := range containers {
					container.Items = json.RawMessage(`[{"slot":0,"template":200,"amount":1}]`)
					container.Slots = 65535 // Save must not write capacity from this projection.
					if err := tx.SaveAvatarOwnedContainer(ctx, container); err != nil {
						return nil, nil, err
					}
				}
				return json.RawMessage(`{"unrelated":"keep","normalized":true}`), json.RawMessage(`{"done":true}`), nil
			})
		if err != nil || applied != (attempt == 0) {
			t.Fatalf("attempt %d: applied=%v err=%v", attempt, applied, err)
		}
		if !sameJSON(t, saved.State, json.RawMessage(`{"unrelated":"keep","normalized":true}`)) {
			t.Fatalf("state = %s", saved.State)
		}
	}
	if applyCalls != 1 {
		t.Fatalf("replayed migration %d times", applyCalls)
	}
	for _, space := range []byte{2, 45} {
		vault, err := lockPersonalVault(ctx, s.queries, role.ID, space == 45)
		if err != nil || vault.Slots != 24 || vault.ConfigVersion != role.ConfigVersion ||
			!sameJSON(t, vault.Items, json.RawMessage(`[{"slot":0,"template":200,"amount":1}]`)) {
			t.Fatalf("space %d changed envelope: %+v err=%v", space, vault, err)
		}
	}
	vault, err := lockSharedVault(ctx, s.queries, account)
	if err != nil || vault.Slots != 16 || vault.Gold != 34567 ||
		!sameJSON(t, vault.Items, json.RawMessage(`[{"slot":0,"template":200,"amount":1}]`)) {
		t.Fatalf("shared vault changed envelope: %+v err=%v", vault, err)
	}
}

func TestSQLiteAvatarOwnedMailAndVaultRollbackTogether(t *testing.T) {
	s, ctx, account, role := avatarOwnedStoreFixture(t)
	seedAvatarOwnedVaults(t, s, ctx, account, role)
	assets := []MailAsset{
		{Item: json.RawMessage(`{"space":1,"equipment":{"template":100,"avatar_options":"AQ=="}}`)},
		{Gold: 27, Claimed: true},
	}
	var mailIDs []int64
	for _, key := range []string{"live", "retained", "expired", "deleted", "claimed"} {
		id, _, err := s.CommitSystemMail(ctx, account, role.ID, role.ConfigVersion,
			"setup-"+key, "system-mail-v1", "Gift", key, assets)
		if err != nil {
			t.Fatal(err)
		}
		mailIDs = append(mailIDs, id)
	}
	db := s.engine.(*sqliteEngine).db
	if _, err := db.ExecContext(ctx, "UPDATE character_mail SET status=3,expires_at=0 WHERE id=?", mailIDs[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE character_mail SET expires_at=0 WHERE id=?", mailIDs[2]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE character_mail SET deleted_at=1 WHERE id=?", mailIDs[3]); err != nil {
		t.Fatal(err)
	}
	claimedAssets, err := json.Marshal([]MailAsset{{ID: 998, Gold: 5, Claimed: true}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.queries.UpdateMail(ctx, sqlcgen.UpdateMailParams{
		MailID: mailIDs[4], RecipientID: role.ID, Status: 2, Assets: claimedAssets,
	}); err != nil {
		t.Fatal(err)
	}
	otherRole, err := s.CreateCharacter(ctx, Character{
		AccountID: account, Name: "OtherAvatar", ConfigVersion: role.ConfigVersion,
		Request: []byte{2}, State: json.RawMessage(`{}`),
	}, 24)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CommitSystemMail(ctx, account, otherRole.ID, otherRole.ConfigVersion,
		"other-mail", "system-mail-v1", "Gift", "other", assets); err != nil {
		t.Fatal(err)
	}
	before, err := s.queries.LockMailbox(ctx, sqlcgen.LockMailboxParams{RecipientID: role.ID})
	if err != nil {
		t.Fatal(err)
	}
	forced := errors.New("abort after owned container writes")
	apply := func(fail bool) func(*Tx, Character) (json.RawMessage, json.RawMessage, error) {
		return func(tx *Tx, current Character) (json.RawMessage, json.RawMessage, error) {
			containers, err := tx.LoadAvatarOwnedContainers(ctx)
			if err != nil {
				return nil, nil, err
			}
			for _, container := range containers {
				container.Items = json.RawMessage(`[]`)
				if err := tx.SaveAvatarOwnedContainer(ctx, container); err != nil {
					return nil, nil, err
				}
			}
			mails, err := tx.LoadAvatarOwnedMails(ctx)
			if err != nil {
				return nil, nil, err
			}
			if len(mails) != 2 || mails[0].ID != mailIDs[0] || mails[1].ID != mailIDs[1] {
				t.Fatalf("owned live/unclaimed mails = %+v", mails)
			}
			for _, mail := range mails {
				var changed []MailAsset
				if err := json.Unmarshal(mail.Assets, &changed); err != nil {
					return nil, nil, err
				}
				changed[0].Item = json.RawMessage(`{"space":1,"equipment":{"template":100,"avatar_options":"Ag=="}}`)
				mail.Assets, err = json.Marshal(changed)
				if err != nil {
					return nil, nil, err
				}
				if err := tx.SaveAvatarOwnedMailAssets(ctx, mail); err != nil {
					return nil, nil, err
				}
			}
			if fail {
				return nil, nil, forced
			}
			return json.RawMessage(`{"unrelated":"keep","normalized":true}`), json.RawMessage(`{}`), nil
		}
	}
	_, applied, err := s.CommitCharacterEventTx(ctx, account, role.ID, role.ConfigVersion,
		"atomic-owned", "avatar-owned-test-v1", apply(true))
	if !errors.Is(err, forced) || applied {
		t.Fatalf("forced rollback: applied=%v err=%v", applied, err)
	}
	for _, space := range []byte{2, 45} {
		vault, err := lockPersonalVault(ctx, s.queries, role.ID, space == 45)
		if err != nil || !sameJSON(t, vault.Items, json.RawMessage(`[{"slot":0,"template":100,"amount":1}]`)) {
			t.Fatalf("space %d escaped rollback: %s err=%v", space, vault.Items, err)
		}
	}
	shared, err := lockSharedVault(ctx, s.queries, account)
	if err != nil || !sameJSON(t, shared.Items, json.RawMessage(`[{"slot":0,"template":100,"amount":1}]`)) {
		t.Fatalf("shared vault escaped rollback: %s err=%v", shared.Items, err)
	}
	after, err := s.queries.LockMailbox(ctx, sqlcgen.LockMailboxParams{RecipientID: role.ID})
	if err != nil || len(after) != len(before) {
		t.Fatalf("mail after rollback: %+v err=%v", after, err)
	}
	for i := range before {
		if !sameJSON(t, before[i].Assets, after[i].Assets) || before[i].Status != after[i].Status {
			t.Fatalf("mail escaped rollback: before=%+v after=%+v", before[i], after[i])
		}
	}
	_, applied, err = s.CommitCharacterEventTx(ctx, account, role.ID, role.ConfigVersion,
		"atomic-owned", "avatar-owned-test-v1", apply(false))
	if err != nil || !applied {
		t.Fatalf("retry after rollback: applied=%v err=%v", applied, err)
	}
	after, err = s.queries.LockMailbox(ctx, sqlcgen.LockMailboxParams{RecipientID: role.ID})
	if err != nil {
		t.Fatal(err)
	}
	for i := range after {
		if after[i].Status != before[i].Status || !after[i].ExpiresAt.Equal(before[i].ExpiresAt) {
			t.Fatalf("mail envelope changed: before=%+v after=%+v", before[i], after[i])
		}
		var oldAssets, newAssets []MailAsset
		if err := json.Unmarshal(before[i].Assets, &oldAssets); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(after[i].Assets, &newAssets); err != nil {
			t.Fatal(err)
		}
		for j := range oldAssets {
			if oldAssets[j].ID != newAssets[j].ID || oldAssets[j].Claimed != newAssets[j].Claimed || oldAssets[j].Gold != newAssets[j].Gold {
				t.Fatalf("attachment identity changed: before=%+v after=%+v", oldAssets[j], newAssets[j])
			}
		}
	}
	other, err := s.Mailbox(ctx, account, otherRole.ID)
	if err != nil || len(other) != 1 || !sameJSON(t, other[0].Assets[0].Item, assets[0].Item) {
		t.Fatalf("other character mail changed: %+v err=%v", other, err)
	}
}
