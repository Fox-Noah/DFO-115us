package inventory

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"
)

// PrepareOfflineInventory is an all-or-nothing relocation of existing items.
// It runs only in the separate worker; ordinary ReadBag never calls it.
func PrepareOfflineInventory(raw json.RawMessage, wear *WearService, items *ItemService) (json.RawMessage, bool, error) {
	return PrepareOfflineInventoryStep(raw, wear, items, "all")
}

// A failed category does not prevent another registered category from updating.
func PrepareOfflineInventoryStep(raw json.RawMessage, wear *WearService, items *ItemService, scope string) (json.RawMessage, bool, error) {
	wants := func(name string) bool { return scope == "all" || scope == name }
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, false, err
	}
	if len(root["inventory"]) == 0 {
		return raw, false, nil
	}
	var bag Bag
	if err := json.Unmarshal(root["inventory"], &bag); err != nil {
		return nil, false, err
	}
	if bag.Version != "ordinary-bag-v1" {
		return nil, false, fmt.Errorf("unsupported inventory version")
	}
	before, err := json.Marshal(bag)
	if err != nil {
		return nil, false, err
	}
	for i, row := range bag.Items {
		canonical := CanonicalMaterialTemplate(row.Template)
		if wants("material-aliases") && canonical != row.Template {
			bag.Items[i].Template = canonical
		}
		// Merging private stack metadata has no defined ownership. Keep it and
		// report for review rather than erase or duplicate it during relocation.
		if wants("stack-placement") && len(row.ExtraFields) > 0 {
			definition, known := items.Catalog.Items[canonical]
			if known && (IsPetConsumable(definition.StackableType) || row.Slot <= 8 || !stackSlotMatches(items.BagRules, definition.StackableType, row.Slot)) {
				return nil, false, fmt.Errorf("stack %d at %d has private metadata; unchanged", row.Template, row.Slot)
			}
		}
	}
	for i, row := range bag.Worn {
		if !wants("worn-identity") {
			break
		}
		def, err := wear.Catalog.Definition(row.Template)
		if err != nil {
			continue
		}
		if row.Group == 0 && def.IsAvatar() && !def.IsCloneAvatar() {
			bag.Worn[i].Group = 1
		}
		if row.Slot == 26 || row.Slot == 32 {
			if target := wear.EggHatchTarget(row.Template); target != 0 {
				bag.Worn[i].Template = target
				if len(row.Record) > 0 {
					if err := row.ValidateRecord(); err != nil {
						return nil, false, err
					}
					bag.Worn[i].Record = append([]byte(nil), row.Record...)
					binary.LittleEndian.PutUint32(bag.Worn[i].Record[2:6], target)
				}
			}
		}
	}
	if wants("clone-avatars") {
		if bag, _, err = wear.NormalizeCloneAvatars(bag); err != nil {
			return nil, false, err
		}
	}
	if wants("stack-placement") {
		if bag, _, err = SweepStackSlots(bag, items.Catalog, items.BagRules); err != nil {
			return nil, false, err
		}
	}
	if wants("pet-consumables") {
		if bag, _, err = SweepPetConsumables(bag, items.Catalog, items.BagRules); err != nil {
			return nil, false, err
		}
	}
	if wants("pet-equipment") {
		if bag, _, err = SweepPetGear(bag, items.Equipment); err != nil {
			return nil, false, err
		}
	}
	if wants("pet-creatures") {
		if bag, _, err = SweepPetCreatures(bag, items.Equipment); err != nil {
			return nil, false, err
		}
	}
	after, err := json.Marshal(bag)
	if err != nil {
		return nil, false, err
	}
	var a, b any
	_ = json.Unmarshal(before, &a)
	_ = json.Unmarshal(after, &b)
	if reflect.DeepEqual(a, b) {
		return raw, false, nil
	}
	next, err := SaveBag(raw, bag)
	if err != nil {
		return nil, false, err
	}
	if _, err = ReadBag(next); err != nil {
		return nil, false, err
	}
	return next, true, nil
}

func stackSlotMatches(r BagRules, kind string, slot uint16) bool {
	band, known := classifyStackableSlot(r, kind)
	return !known || slot >= band[0] && slot <= band[1]
}
