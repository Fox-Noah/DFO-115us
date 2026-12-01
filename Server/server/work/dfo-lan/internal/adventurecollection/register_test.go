package adventurecollection

import (
	"bytes"
	"dfolan/internal/inventory"
	"encoding/json"
	"testing"
)

func TestEquipmentRegistrationUsesPersistedSlot(t *testing.T) {
	c, err := ParseCatalog(`[delete material item] 1
[equip item collection]
[open quest] 21651 0
[forced convert table]
123 100261068
[/forced convert table]
[group]
[need item index] 100261068 [/need item index]
[/group]
[/equip item collection]`)
	if err != nil {
		t.Fatal(err)
	}
	if c.OpenQuest != 21651 || c.OpenQuestState != 0 || !c.DeleteMaterial {
		t.Fatalf("unexpected source gate: %+v", c)
	}
	const shoe = uint32(100261068)
	if id, ok := c.RegisteredID(shoe); !ok || id != shoe {
		t.Fatal("guide shoe absent from source")
	}
	raw := json.RawMessage(`{"other":{"preserve":true},"inventory":{"version":"ordinary-bag-v1","gold":17,"equipment":[{"slot":9,"Template":100261068},{"slot":10,"Template":100261068}]}}`)
	state, id, applied, err := RegisterEquipment(raw, c, 9, nil)
	if err != nil {
		t.Fatal(err)
	}
	if id != shoe || !applied {
		t.Fatalf("registration result %d %v", id, applied)
	}
	bag, err := inventory.ReadBag(state)
	if err != nil {
		t.Fatal(err)
	}
	if len(bag.Equipment) != 1 || bag.Equipment[0].Slot != 10 || bag.Gold != 17 {
		t.Fatalf("wrong bag mutation: %+v", bag)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(state, &fields); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(fields["other"], []byte(`"preserve":true`)) {
		t.Fatal("unrelated state lost")
	}
	unchanged, _, applied, err := RegisterEquipment(state, c, 10, map[uint32]bool{shoe: true})
	if err != nil || applied || !bytes.Equal(unchanged, state) {
		t.Fatal("duplicate registration consumed material")
	}
	if _, _, _, err = RegisterEquipment(state, c, 9, nil); err == nil {
		t.Fatal("empty slot accepted")
	}
}

func TestEquipmentRegistrationRejectsOtherTemplatesAndUnsupportedGate(t *testing.T) {
	c := &Catalog{Model: Model, SourcePath: "source.cos", OpenQuest: 21651, Items: []uint32{100261068}, DeleteMaterial: true}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{"inventory":{"version":"ordinary-bag-v1","equipment":[{"slot":9,"Template":123}]}}`)
	if _, _, _, err := RegisterEquipment(raw, c, 9, nil); err == nil {
		t.Fatal("uncatalogued template accepted")
	}
	c.OpenQuestState = 3
	if err := c.Validate(); err == nil {
		t.Fatal("unconsumed opening state accepted")
	}
}
