package adventurecollection

import (
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
)

// RegisterEquipment derives registration from the persisted ordinary bag slot.
// The client request identifies a slot, never a trusted item template.
func RegisterEquipment(raw json.RawMessage, c *Catalog, slot uint16, already map[uint32]bool) (json.RawMessage, uint32, bool, error) {
	bag, err := inventory.ReadBag(raw)
	if err != nil {
		return nil, 0, false, err
	}
	for i, e := range bag.Equipment {
		if e.Slot != slot {
			continue
		}
		id, ok := c.RegisteredID(e.Template)
		if !ok {
			return nil, 0, false, fmt.Errorf("equipment %d is absent from collection source", e.Template)
		}
		if already[id] {
			return raw, id, false, nil
		}
		if c.DeleteMaterial {
			bag.Equipment = append(bag.Equipment[:i], bag.Equipment[i+1:]...)
		}
		state, err := inventory.SaveBag(raw, bag)
		return state, id, true, err
	}
	return nil, 0, false, fmt.Errorf("adventure collection equipment slot %d is empty", slot)
}
