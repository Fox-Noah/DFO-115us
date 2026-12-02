package main

import (
	"bytes"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"slices"
	"testing"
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
	offers[1].Items[0].Amount++
	if _, err := inventory.ExchangeDirectTrade(initial, offers, c, rules, nil); err == nil {
		t.Fatal("accepted an offer exceeding the locked inventory amount")
	}
}

func TestDirectTradeInviteModeUsesSeparateNativeLayout(t *testing.T) {
	request := []byte{7, 0, 1, 0x34, 0x12, 0, 0, 0, 0, 0, 0}
	for _, p := range [][]byte{request, append(append([]byte(nil), request...), make([]byte, 5)...)} {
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
	actor, mode, data, err := protocol.DecodeDirectTradeAnswer(answer)
	if err != nil || actor != 7 || mode != 1 || data != 0x2a {
		t.Fatalf("C11 decode actor=%d mode=%d data=%d err=%v", actor, mode, data, err)
	}
	if _, _, _, err := protocol.DecodeDirectTradeAnswer(answer[:6]); err == nil {
		t.Fatal("short C11 accepted")
	}
	if _, mode, _, err := protocol.DecodeDirectTradeAnswer([]byte{1, 0, 0, 0, 0, 0, 0}); err != nil || mode != 0 {
		t.Fatalf("ordinary party mode0 must decode but not enter trade: mode=%d err=%v", mode, err)
	}

	cancel := protocol.DirectTradeCancelNotice(11, 22, 1)
	if len(cancel) != 7 || binary.LittleEndian.Uint16(cancel) != 11 ||
		binary.LittleEndian.Uint16(cancel[2:]) != 22 || cancel[4] != 1 ||
		binary.LittleEndian.Uint16(cancel[5:]) != 0 {
		t.Fatalf("N16 layout: %x", cancel)
	}
	finish := protocol.DirectTradeFinishNotice(11, 22)
	if want := []byte{1, 0, 11, 0, 22, 0}; !bytes.Equal(finish, want) {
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

func TestDirectTradeHubTracksBothSides(t *testing.T) {
	session := &directTradeSession{key: "direct-trade:hub-test", parties: [2]database.DirectTradeParty{
		{AccountID: 1, CharacterID: 11, ConfigVersion: "a"},
		{AccountID: 2, CharacterID: 22, ConfigVersion: "b"},
	}}
	hub := newDirectTradeHub()
	hub.register(session)
	if hub.session(11) != session || hub.session(22) != session || hub.session(33) != nil {
		t.Fatal("session must resolve under both character IDs only")
	}
	if rev, err := session.accept(22); err != nil || rev != 1 {
		t.Fatalf("accept: rev=%d err=%v", rev, err)
	}
	if !session.unconfirm(11) {
		t.Fatal("unconfirm while open must succeed")
	}
	hub.remove(session)
	if hub.session(11) != nil || hub.session(22) != nil {
		t.Fatal("closed session must be unregistered")
	}
}
