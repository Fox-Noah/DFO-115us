package inventory

import (
	"dfolan/internal/catalog"

	"fmt"
)

// SweepPetCreatures moves rewards formerly placed in the ordinary equipment
// bag into the same list-7 range used by purchases and hatching. Existing
// records, nicknames and progress keys remain attached to their instances.
// A full container returns the original bag so the upgrade tool can retry after space
// is freed, without losing items or committing only part of the relocation.
func SweepPetCreatures(b Bag, equipment *EquipmentCatalog) (Bag, bool, error) {
	if equipment == nil {
		return b, false, fmt.Errorf("pet equipment catalog unavailable")
	}
	next := b
	next.Equipment = append([]BagEquipment(nil), b.Equipment...)
	moved := false
	for i := 0; i < len(next.Equipment); {
		item := next.Equipment[i]
		kind, err := equipment.EquipmentKind(item.Template)
		if err != nil || !IsCreature(kind) {
			i++
			continue
		}
		placed, _, err := next.addPetCreature(item)
		if err != nil {
			return b, false, err
		}
		next = placed
		next.Equipment = append(next.Equipment[:i], next.Equipment[i+1:]...)
		moved = true
	}
	return next, moved, nil
}

// SweepPetGear relocates old rewards without changing any item instance.
func SweepPetGear(b Bag, equipment *EquipmentCatalog) (Bag, bool, error) {
	if equipment == nil {
		return b, false, fmt.Errorf("pet equipment catalog unavailable")
	}
	next := b
	next.Equipment = append([]BagEquipment(nil), b.Equipment...)
	moved := false
	for i := 0; i < len(next.Equipment); {
		item := next.Equipment[i]
		kind, err := equipment.EquipmentKind(item.Template)
		if err != nil || !IsPetGear(kind) {
			i++
			continue
		}
		placed, _, err := next.AddPetGear(item)
		if err != nil {
			return b, false, err
		}
		next = placed
		next.Equipment = append(next.Equipment[:i], next.Equipment[i+1:]...)
		moved = true
	}
	rows := append([]BagEquipment(nil), next.Special[7]...)
	for _, item := range rows {
		if item.Slot >= PetGearFirst && item.Slot <= PetGearLast {
			continue
		}
		kind, err := equipment.EquipmentKind(item.Template)
		if err != nil || !IsPetGear(kind) {
			continue
		}
		// Remove the old slot before finding a destination.
		kept := make([]BagEquipment, 0, len(next.Special[7])-1)
		for _, row := range next.Special[7] {
			if row.Slot != item.Slot {
				kept = append(kept, row)
			}
		}
		next.Special[7] = kept
		placed, _, err := next.AddPetGear(item)
		if err != nil {
			return b, false, err
		}
		next = placed
		moved = true
	}
	return next, moved, nil
}

// SweepPetConsumables preserves old character saves while relocating pet
// consumables that were formerly awarded into the ordinary bag.
func SweepPetConsumables(b Bag, c catalog.LootCatalog, r BagRules) (Bag, bool, error) {
	next := b
	next.Items = append([]BagItem(nil), b.Items...)
	moved := false
	for i := 0; i < len(next.Items); {
		row := next.Items[i]
		definition, ok := c.Items[row.Template]
		if !ok || definition.Kind != "stackable" || !IsPetConsumable(definition.StackableType) {
			i++
			continue
		}
		next.Items = append(next.Items[:i], next.Items[i+1:]...)
		placed, _, err := next.addPetStack(r, row.Template, row.Amount, row.ExpireTime, definition.StackLimit)
		if err != nil {
			return b, false, err
		}
		next = placed
		moved = true
	}
	return next, moved, nil
}
