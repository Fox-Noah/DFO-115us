package inventory

import (
	"bytes"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"encoding/json"
	"testing"
)

func customFixture(rarity int32) (*EquipmentCatalog, *CustomOptionCatalog) {
	cells := []pvf.Token{}
	for n := 0; n < CustomOptionCount(rarity); n++ {
		for _, v := range []int32{int32(n + 1), 1, -1} {
			cells = append(cells, pvf.Token{Type: 0, Value: v})
		}
	}
	d := EquipmentDefinition{ID: 100, Fields: map[string][]pvf.Token{
		"[rarity]": {{Type: 0, Value: rarity}}, "[equipment type]": {{Type: 6, Text: "[weapon]"}}, "[durability]": {{Type: 0, Value: 40}}, "[create random option]": cells,
	}}
	options := &CustomOptionCatalog{Groups: map[int32][]CustomOptionChoice{1: {{40001, 1000}, {40002, 1000}, {40003, 1000}, {40004, 1000}, {40005, 1000}, {40006, 1000}, {40007, 1000}, {40008, 1000}}}}
	return &EquipmentCatalog{index: map[uint32]EquipmentDefinition{100: d}}, options
}

func TestAdditionalCustomOptionsRollPersistAndMove(t *testing.T) {
	defer SetCustomEquipmentSource(nil)
	for _, rarity := range []int32{2, 3, 6, 4, 7, 8} {
		c, options := customFixture(rarity)
		SetCustomEquipmentSource(func(item BagEquipment, owner CustomOptionOwner) (BagEquipment, error) {
			return c.WithCustomOptions(options, item, owner)
		})
		bag, slots, err := (Bag{Version: "ordinary-bag-v1"}).AddEquipment(c, [2]uint16{9, 64}, 100, 2)
		if err != nil {
			t.Fatal(err)
		}
		first := EquipmentRow(bag.Equipment[0])
		seen := map[uint16]bool{}
		for n := 0; n < 6; n++ {
			id := binary.LittleEndian.Uint16(first[127+n*2:])
			if n < CustomOptionCount(rarity) {
				if id == 0 || seen[id] {
					t.Fatalf("rarity %d invalid IDs", rarity)
				}
				seen[id] = true
			} else if id != 0 {
				t.Fatal("extra affix")
			}
		}
		state, err := SaveBag(json.RawMessage(`{}`), bag)
		if err != nil {
			t.Fatal(err)
		}
		loaded, err := ReadBag(state)
		if err != nil {
			t.Fatal(err)
		}
		for n := 0; n < 8; n++ {
			state, err = SaveBag(state, loaded)
			if err != nil {
				t.Fatal(err)
			}
			loaded, err = ReadBag(state)
			if err != nil {
				t.Fatal(err)
			}
		}
		if EquipmentRow(loaded.Equipment[0]) != first {
			t.Fatal("save/relogin rerolled")
		}
		mail, err := loaded.MailEquipment(c, 100)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(mail)
		if err != nil {
			t.Fatal(err)
		}
		var restored MailItem
		if err = json.Unmarshal(raw, &restored); err != nil {
			t.Fatal(err)
		}
		mrow, err := mail.Row()
		if err != nil {
			t.Fatal(err)
		}
		mrow2, err := restored.Row()
		if err != nil || mrow != mrow2 {
			t.Fatal("mail lost instance")
		}
		worn := loaded.Equipment[0]
		worn.Slot = 12
		payload, err := EquipmentPayload(3, []BagEquipment{worn}, false)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(payload[3+127:3+139], first[127:139]) {
			t.Fatal("wear lost IDs")
		}
		party, err := protocol.TagEquipment([]protocol.DetailedWorn{{Slot: 12, Template: 100, Durability: 40, Record: worn.Record}})
		if err != nil || !bytes.Contains(party, first[127:139]) {
			t.Fatal("party lost IDs", err)
		}
		vault := Vault{Slots: 8, Items: []VaultItem{{Slot: 0, Template: 100, IsEquip: true, Equipment: &worn}}}
		saved, err := SaveVault(vault)
		if err != nil {
			t.Fatal(err)
		}
		vr, err := ReadExtendedVault(VaultState{Slots: 8, Items: saved})
		if err != nil {
			t.Fatal(err)
		}
		vaultRow := EquipmentRow(*vr.Items[0].Equipment)
		if !bytes.Equal(vaultRow[127:139], first[127:139]) {
			t.Fatal("vault lost IDs")
		}
		if len(slots) != 2 {
			t.Fatal("grant count")
		}
	}
}

func TestAdditionalCustomOptionsLegacyAndUnrelatedBytes(t *testing.T) {
	c, options := customFixture(4)
	d := c.index[100]
	d.Fields["[random option]"] = []pvf.Token{{Type: 0, Value: 1}}
	c.index[100] = d
	raw := protocol.OrdinaryItem(9, 100, 0)
	raw[10] = 11
	raw[61] = 9
	raw[177] = 8                                    // enhancement, magic seal, unrelated tail
	binary.LittleEndian.PutUint16(raw[127:], 481)   // the former intrinsic fixed slot
	binary.LittleEndian.PutUint16(raw[129:], 40005) // valid previous random roll
	item, err := c.WithCustomOptions(options, BagEquipment{Slot: 9, Template: 100, Durability: 40, Record: raw[:]})
	if err != nil {
		t.Fatal(err)
	}
	if item.Record[10] != 11 || item.Record[61] != 9 || item.Record[177] != 8 {
		t.Fatal("unrelated fields changed")
	}
	if binary.LittleEndian.Uint16(item.Record[127:]) == 481 || binary.LittleEndian.Uint16(item.Record[129:]) != 40005 {
		t.Fatal("legacy conversion")
	}
	d = c.index[100]
	d.Fields["[create random option]"] = d.Fields["[create random option]"][:9]
	c.index[100] = d
	if _, err = c.WithCustomOptions(options, BagEquipment{Template: 100}); err == nil {
		t.Fatal("incomplete epic rule accepted")
	}
}

func TestAdditionalCustomOptionsOwnerAndFamilySelection(t *testing.T) {
	c, options := customFixture(4)
	options.Policies = map[uint16]CustomOptionPolicy{
		40001: {Job: "all", Family: "white"}, 40002: {Job: "all", Family: "white"},
		40003: {Job: "gunner", Growtypes: 2, Family: "gunner_skill"},
		40004: {Job: "swordman", Growtypes: 2, Family: "swordman_skill"},
		40005: {Job: "swordman", Growtypes: 4, Family: "other_advancement"},
	}
	owner := CustomOwnerFromState(json.RawMessage(`{"source_path":"Character/Swordman/Swordman.chr","advancement":1}`))
	if owner.Job != "swordman" || owner.Advancement != 1 {
		t.Fatal(owner)
	}
	selected := map[uint16]bool{}
	for n := 0; n < 128; n++ {
		item, err := c.WithCustomOptions(options, BagEquipment{Template: 100}, owner)
		if err != nil {
			t.Fatal(err)
		}
		white := 0
		for slot := 0; slot < 4; slot++ {
			id := binary.LittleEndian.Uint16(item.Record[127+slot*2:])
			selected[id] = true
			if id == 40003 || id == 40005 {
				t.Fatal("wrong job or advancement option", id)
			}
			if id == 40001 || id == 40002 {
				white++
			}
		}
		if white > 1 {
			t.Fatal("same family rolled twice")
		}
		// Moving this physical instance to another character preserves it;
		// a change of recipient never rerolls an already committed item.
		other, err := c.WithCustomOptions(options, item, CustomOptionOwner{Job: "gunner", Advancement: 1})
		if err != nil || !bytes.Equal(other.Record, item.Record) {
			t.Fatal("transfer rerolled instance")
		}
	}
	if !selected[40004] {
		t.Fatal("eligible specialization was never selected")
	}
}

func TestAdditionalCustomOptionsRarityTransformAndIndependentExit(t *testing.T) {
	c, options := customFixture(6)
	epic, _ := customFixture(4)
	d := epic.index[100]
	d.ID = 101
	c.index[101] = d
	mythic, _ := customFixture(7)
	d = mythic.index[100]
	d.ID = 102
	c.index[102] = d
	item, err := c.WithCustomOptions(options, BagEquipment{Template: 100, Durability: 40})
	if err != nil {
		t.Fatal(err)
	}
	old := append([]byte(nil), item.Record[127:133]...)
	item.Template = 101
	binary.LittleEndian.PutUint32(item.Record[2:], 101)
	item, err = c.WithCustomOptions(options, item)
	if err != nil || !bytes.Equal(old, item.Record[127:133]) || binary.LittleEndian.Uint16(item.Record[133:]) == 0 {
		t.Fatal("legendary to epic lost or failed to extend options", err)
	}
	item.Template = 102
	binary.LittleEndian.PutUint32(item.Record[2:], 102)
	item, err = c.WithCustomOptions(options, item)
	if err != nil || item.CustomOptionsVersion != 0 || !bytes.Equal(item.Record[127:139], make([]byte, 12)) {
		t.Fatal("additional layer leaked into mythic", err)
	}
}
