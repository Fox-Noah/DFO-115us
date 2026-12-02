package main

import (
	"bytes"
	"crypto/sha256"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func TestDirectTradeExchangeFreesBothOfferSlotsBeforePlacement(t *testing.T) {
	var initial [2]json.RawMessage
	c := catalog.LootCatalog{Items: map[uint32]catalog.LootItem{}}
	rules := inventory.BagRules{
		MissingStackLimit: 100,
		Slots:             map[string][2]uint16{"[waste]": {65, 65}},
	}
	offers := [2]inventory.DirectTradeOffer{{Gold: 30}, {Gold: 7}}
	for i := range initial {
		template := 7000000 + uint32(i)
		c.Items[template] = catalog.LootItem{ID: template, Kind: "stackable", StackableType: "[waste]", StackLimit: 100, Script: catalog.ScriptRecord{
			Cells: []pvf.Token{{Type: 3, Text: "[attach type]"}, {Type: 6, Text: "[free]"}},
		}}
		var err error
		initial[i], err = inventory.SaveBag(json.RawMessage(`{"marker":true}`), inventory.Bag{
			Gold:  100,
			Items: []inventory.BagItem{{Slot: 65, Template: template, Amount: 2}},
		})
		if err != nil {
			t.Fatal(err)
		}
		offers[i].Items = []protocol.MailSendItem{{Slot: 65, Template: template, Amount: 2}}
	}
	got, err := inventory.ExchangeDirectTrade(initial, offers, c, rules, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, gold := range []uint32{77, 123} {
		bag, err := inventory.ReadBag(got[i])
		if err != nil || bag.Gold != gold || len(bag.Items) != 1 {
			t.Fatalf("party %d: bag=%+v, err=%v", i, bag, err)
		}
		row := bag.Items[0]
		if row.Slot != 65 || row.Template != offers[1-i].Items[0].Template || row.Amount != 2 {
			t.Fatalf("party %d did not receive peer's item: %+v", i, row)
		}
	}
	item := offers[0].Items[0]
	quoted := inventory.BagItem{Slot: item.Slot, Template: item.Template, Amount: item.Amount, ExpireTime: 123}
	fingerprint, err := inventory.DirectTradeAssetFingerprint(inventory.MailItem{Stack: &quoted})
	if err != nil {
		t.Fatal(err)
	}
	offers[0].Fingerprints = map[protocol.MailSendItem][sha256.Size]byte{item: fingerprint}
	if _, err := inventory.ExchangeDirectTrade(initial, offers, c, rules, nil); err == nil {
		t.Fatal("accepted a replacement instance with the same slot, template and amount")
	}
	offers[0].Fingerprints = nil
	offers[1].Items[0].Amount++
	if _, err := inventory.ExchangeDirectTrade(initial, offers, c, rules, nil); err == nil {
		t.Fatal("accepted an offer exceeding the locked inventory amount")
	}
}

func TestDirectTradeInviteModeUsesSeparateNativeLayout(t *testing.T) {
	// 实机 115 C10 mode1 是 12 字节：u16 actor + u8 1 + u32 请求号 + u32 0 + u8 0。
	request := []byte{7, 0, 1, 0x34, 0x12, 0, 0, 0, 0, 0, 0, 0}
	for _, p := range [][]byte{request, request[:11], append(append([]byte(nil), request...), make([]byte, 4)...)} {
		v, err := protocol.DecodeDirectTradeInvite(p)
		if err != nil || v.Actor != 7 || v.RequestData != 0x1234 {
			t.Fatalf("trade invite %v, err=%v", v, err)
		}
	}
	request[2] = 0
	if _, err := protocol.DecodeDirectTradeInvite(request); err == nil {
		t.Fatal("accepted ordinary party invitation mode")
	}
	packet := protocol.DirectTradeInviteNotice(7, 11, 22, 33)
	if want := []byte{7, 0, 1, 11, 0, 0, 0, 22, 0, 0, 0, 33, 0, 0, 0}; !slices.Equal(packet, want) {
		t.Fatalf("unexpected N7 mode 1 fields: %v", packet)
	}
}

func TestDirectTradeAnswerAndNoticeWireForms(t *testing.T) {
	answer := append(binary.LittleEndian.AppendUint16(nil, 7), 1)
	answer = binary.LittleEndian.AppendUint32(answer, 0x2a)
	for _, p := range [][]byte{answer, append(append([]byte(nil), answer...), 0)} {
		actor, mode, data, err := protocol.DecodeDirectTradeAnswer(p)
		if err != nil || actor != 7 || mode != 1 || data != 0x2a {
			t.Fatalf("C11 decode actor=%d mode=%d data=%d err=%v", actor, mode, data, err)
		}
	}
	if _, _, _, err := protocol.DecodeDirectTradeAnswer(answer[:6]); err == nil {
		t.Fatal("short C11 accepted")
	}
	// 实机交易接受：mode=1、u32=0xc4f3 是客户端回传数据，不能当拒绝标志。
	if _, mode, data, err := protocol.DecodeDirectTradeAnswer([]byte{2, 0, 1, 0xf3, 0xc4, 0, 0, 0}); err != nil || mode != 1 || data != 0xc4f3 {
		t.Fatalf("native trade C11 answer: mode=%d data=%x err=%v", mode, data, err)
	}
	// 同格式的 mode0 是普通组队应答，必须由 dispatchDirectTrade 交回组队链。
	if _, mode, _, err := protocol.DecodeDirectTradeAnswer([]byte{2, 0, 0, 0, 0, 0, 0, 0}); err != nil || mode != 0 {
		t.Fatalf("party C11 answer: mode=%d err=%v", mode, err)
	}
	ack := protocol.DirectTradeAnswerAck(7, 1)
	if want := []byte{1, 7, 0, 1, 0, 0, 0, 0, 0}; !slices.Equal(ack, want) {
		t.Fatalf("C11 ACK layout: got %x want %x", ack, want)
	}

	cancel := protocol.DirectTradeCancelNotice(11, 22, 1)
	if len(cancel) != 7 || binary.LittleEndian.Uint16(cancel) != 11 ||
		binary.LittleEndian.Uint16(cancel[2:]) != 22 || cancel[4] != 1 ||
		binary.LittleEndian.Uint16(cancel[5:]) != 0 {
		t.Fatalf("N16 layout: %x", cancel)
	}
	finish := protocol.DirectTradeFinishNotice()
	if want := []byte{0, 0}; !bytes.Equal(finish, want) {
		t.Fatalf("N18 layout: got %x want %x", finish, want)
	}
}

func TestDirectTradeC24StateOnly(t *testing.T) {
	for _, state := range []byte{0, 1, 2, 3, 5} {
		got, err := protocol.DecodeDirectTradeState([]byte{state})
		if err != nil || got != state {
			t.Fatalf("state %d: got %d err=%v", state, got, err)
		}
	}
	if _, err := protocol.DecodeDirectTradeState([]byte{1, 1}); err == nil {
		t.Fatal("multi-byte C24 accepted")
	}
	if _, err := protocol.DecodeDirectTradeState([]byte{4}); err == nil {
		t.Fatal("unknown C24 state accepted")
	}
}

func TestDirectTradeInviteNoticeGoesToInviteeOnly(t *testing.T) {
	// N7 mode 1 shows the "someone invited you" answer window. Sending it to
	// the inviter makes the inviter pop that window too, which is wrong.
	var firstPackets, secondPackets [][]byte
	first := &lanPeer{roleID: 11, actorID: 1, send: func(kind byte, id uint16, payload []byte) error {
		firstPackets = append(firstPackets, append([]byte(nil), payload...))
		return nil
	}}
	second := &lanPeer{roleID: 22, actorID: 2, send: func(kind byte, id uint16, payload []byte) error {
		if kind != 0 || id != protocol.NotiDirectTradeInvite {
			t.Fatalf("invitee notice kind=%d id=%d", kind, id)
		}
		secondPackets = append(secondPackets, append([]byte(nil), payload...))
		return nil
	}}
	client := &gameConnection{}
	client.directTradeInviteNotices(first, second, 0x1234)
	if len(firstPackets) != 0 {
		t.Fatalf("inviter must not receive N7 mode1, got %d packet(s)", len(firstPackets))
	}
	if len(secondPackets) != 1 {
		t.Fatalf("invitee needs exactly one N7 invite notice, got %d", len(secondPackets))
	}
	if want := protocol.DirectTradeInviteNotice(1, 0x1234, 11, 0); !slices.Equal(secondPackets[0], want) {
		t.Fatalf("invitee peer actor: got %x want %x", secondPackets[0], want)
	}
}

func TestDirectTradeStateNoticesSetBothClientSlots(t *testing.T) {
	// 客户端 N17 reader 用 packet actor 与自身 actor 比较：相等写本地槽，
	// 不等写对方槽；两槽都为 1 才开窗。因此双方都要收到两包（各自 actor）。
	var firstPackets, secondPackets [][]byte
	first := &lanPeer{roleID: 11, actorID: 1, send: func(kind byte, id uint16, payload []byte) error {
		if kind != 0 || id != protocol.NotiDirectTradeState {
			t.Fatalf("origin notice kind=%d id=%d", kind, id)
		}
		firstPackets = append(firstPackets, append([]byte(nil), payload...))
		return nil
	}}
	second := &lanPeer{roleID: 22, actorID: 2, send: func(kind byte, id uint16, payload []byte) error {
		if kind != 0 || id != protocol.NotiDirectTradeState {
			t.Fatalf("peer notice kind=%d id=%d", kind, id)
		}
		secondPackets = append(secondPackets, append([]byte(nil), payload...))
		return nil
	}}
	client := &gameConnection{}
	client.directTradeStateNotices(first, second, 1)
	want := [][]byte{
		protocol.DirectTradeStateNotice(1, 1),
		protocol.DirectTradeStateNotice(2, 1),
	}
	if len(firstPackets) != 2 || len(secondPackets) != 2 ||
		!slices.Equal(firstPackets[0], want[0]) || !slices.Equal(firstPackets[1], want[1]) ||
		!slices.Equal(secondPackets[0], want[0]) || !slices.Equal(secondPackets[1], want[1]) {
		t.Fatalf("N17 must set local and remote slots on both sides: first=%x second=%x want=%x", firstPackets, secondPackets, want)
	}
}

func TestDirectTradeHubTracksBothSides(t *testing.T) {
	session := &directTradeSession{key: "direct-trade:hub-test", parties: [2]database.DirectTradeParty{
		{AccountID: 1, CharacterID: 11, ConfigVersion: "a"},
		{AccountID: 2, CharacterID: 22, ConfigVersion: "b"},
	}}
	hub := newDirectTradeHub()
	first := &lanPeer{roleID: 11, actorID: 1}
	second := &lanPeer{roleID: 22, actorID: 2}
	hub.invites[1] = &directTradeInvite{from: first, target: second, expires: time.Now().Add(time.Minute)}
	if got := hub.peekInviteByTarget(11); got != nil {
		t.Fatal("inviting role must not claim the pending trade invite")
	}
	if got := hub.peekInviteByTarget(22); got == nil {
		t.Fatal("invited role must keep its pending trade invite visible for C11 routing")
	}
	if len(hub.invites) != 1 {
		t.Fatal("peek must not consume the invite")
	}
	if got := hub.takeInviteByTarget(11); got != nil || hub.invites[1] == nil {
		t.Fatal("invite must not be taken by the inviting role")
	}
	if got := hub.takeInviteByTarget(22); got == nil || hub.invites[1] != nil {
		t.Fatal("invite must be taken by the invited role")
	}
	hub.register(session)
	if hub.session(11) != session || hub.session(22) != session || hub.session(33) != nil {
		t.Fatal("session must resolve under both character IDs only")
	}
	if rev, err := session.accept(22); err != nil || rev != 1 {
		t.Fatalf("accept: rev=%d err=%v", rev, err)
	}
	if !session.setLocked(11, true) || !session.setLocked(11, false) {
		t.Fatal("locking and unlocking while open must succeed")
	}
	hub.remove(session)
	if hub.session(11) != nil || hub.session(22) != nil {
		t.Fatal("closed session must be unregistered")
	}
}
