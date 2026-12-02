package main

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/game/wire"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"
)

func TestMailboxSnapshotSkipsBadAssetsAndMessages(t *testing.T) {
	gold, err := json.Marshal(map[string]any{"stack": map[string]any{"Slot": 65, "Template": 1, "Amount": 250}})
	if err != nil {
		t.Fatal(err)
	}
	messages := []database.MailMessage{
		{ID: 1, SenderName: "GM", Text: "valid", Status: 1, ExpiresAt: time.Now().Add(time.Hour), Assets: []database.MailAsset{{ID: 2, Item: json.RawMessage(`{broken`)}, {ID: 3, Item: gold}}},
		{ID: 4, SenderName: "GM", Text: "\x00bad", Status: 1, ExpiresAt: time.Now().Add(time.Hour)},
	}
	packets, err := mailboxSnapshot(messages)
	if err != nil || len(packets) != 1 {
		t.Fatalf("snapshot = %+v, %v", packets, err)
	}
	body := packets[0].Payload
	if len(body) < 4 || body[0] != 1 {
		t.Fatalf("attachment count = %v", body)
	}
	// Locate the letter count through a single-asset encoding smoke check:
	// the invalid second message must not abort the first one.
	if binary.LittleEndian.Uint16(body[0:2]) == 0 {
		t.Fatal("valid attachment missing")
	}
}

func TestMailSendPreviewValidatesGoldAndItemAttachments(t *testing.T) {
	items := []database.MailAsset{
		{ID: 1, Gold: 250},
		{ID: 2, Item: json.RawMessage(`{"stack":{"Slot":65,"Template":3037,"Amount":2}}`)},
	}
	p, err := mailSendPreview("Sender", "测试邮件", items)
	if err != nil || len(p.Payload) < 4 || p.Payload[0] != 2 {
		t.Fatalf("preview rejected valid attachments: %v, %v", p.Payload, err)
	}
	items[1].Item = json.RawMessage(`{}`)
	if _, err = mailSendPreview("Sender", "测试邮件", items); err == nil {
		t.Fatal("invalid attachment would be lost on delivery")
	}
}

func TestMailSendCommitsGoldAndDeductsPostageOnce(t *testing.T) {
	ctx := context.Background()
	f, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	account, err := f.DevelopmentAccount(ctx, "mail-gold-sender")
	if err != nil {
		t.Fatal(err)
	}
	recipientAccount, err := f.DevelopmentAccount(ctx, "mail-gold-recipient")
	if err != nil {
		t.Fatal(err)
	}
	state, err := inventory.SaveBag(json.RawMessage(`{}`), inventory.Bag{Gold: 1000})
	if err != nil {
		t.Fatal(err)
	}
	sender, err := f.CreateCharacter(ctx, database.Character{
		AccountID: account, Name: "GoldSender", ConfigVersion: "mail-fixture", Request: []byte{0}, State: state,
	}, 24)
	if err != nil {
		t.Fatal(err)
	}
	recipient, err := f.CreateCharacter(ctx, database.Character{
		AccountID: recipientAccount, Name: "GoldReceiver", ConfigVersion: "mail-fixture", Request: []byte{0}, State: state,
	}, 24)
	if err != nil {
		t.Fatal(err)
	}
	w := worldSession{account: account, role: sender, store: f.Storage()}
	request := binary.LittleEndian.AppendUint32(nil, uint32(len(recipient.Name)))
	request = append(request, recipient.Name...)
	request = binary.LittleEndian.AppendUint32(request, 250)
	request = append(request, make([]byte, 11)...)
	request = binary.LittleEndian.AppendUint32(request, 4)
	request = append(request, "gold"...)
	request = append(request, make([]byte, 5)...)
	for range 2 {
		packets, target, err := w.sendMail(ctx, 94, request, make([]byte, wire.SessionKeyBytes), "gold-letter-test")
		if err != nil || len(packets) != 2 || target != recipient.ID {
			t.Fatalf("send: %d packets, target=%d, err=%v", len(packets), target, err)
		}
	}
	bag, err := inventory.ReadBag(w.role.State)
	if err != nil || bag.Gold != 638 {
		t.Fatalf("sender gold=%d, err=%v", bag.Gold, err)
	}
	messages, err := f.Mailbox(ctx, recipientAccount, recipient.ID)
	if err != nil || len(messages) != 1 || len(messages[0].Assets) != 1 || messages[0].Assets[0].Gold != 250 {
		t.Fatalf("delivery=%+v, err=%v", messages, err)
	}
}
