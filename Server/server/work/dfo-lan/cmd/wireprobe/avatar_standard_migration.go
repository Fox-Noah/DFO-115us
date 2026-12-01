package main

import (
	"dfolan/internal/inventory"
	"dfolan/internal/workflow"
	"encoding/json"
	"reflect"
)

// A closet backing row mirrors its physical bar item when that row exists.
// Otherwise the active ledger makes the backing the sole owned instance.
func normalizeAvatarClosetStandard(before, after json.RawMessage, standard *inventory.AvatarStandardizer) (json.RawMessage, []uint32, int, error) {
	ledger, err := readAvatarClosetLedger(before)
	if err != nil {
		return nil, nil, 0, err
	}
	backing, err := readAvatarClosetBacking(before)
	if err != nil {
		return nil, nil, 0, err
	}
	if len(backing.Items) == 0 {
		return after, nil, 0, nil
	}
	newBag, err := inventory.ReadBag(after)
	if err != nil {
		return nil, nil, 0, err
	}
	folded := foldAvatarClosetLedger(ledger)
	// Use the existing consumer's one-to-one physical mapping. Matching each
	// entry by template independently would mistake two owned copies for the
	// same bar row and erase the second copy's distinct emblem materials.
	live, _, err := avatarClosetSetPlan(before)
	if err != nil {
		return nil, nil, 0, err
	}
	physical := make(map[uint16]uint16, len(live))
	for _, entry := range live {
		physical[entry.Slot] = entry.LinkedSlot
	}
	var refunds []uint32
	count := 0
	for i, stored := range backing.Items {
		entry, active := folded[stored.ClosetSlot]
		if !active || entry.Item != stored.Row.Template {
			continue
		}
		if slot, found := physical[stored.ClosetSlot]; found {
			for _, row := range newBag.Special[1] {
				if row.Slot == slot && row.Template == entry.Item {
					if !reflect.DeepEqual(stored.Row, row) {
						backing.Items[i].Row = row
						count++
					}
					break
				}
			}
			continue
		}
		row, more, changed, err := standard.Normalize(stored.Row)
		if err != nil {
			return nil, nil, 0, err
		}
		if changed {
			backing.Items[i].Row = row
			refunds = append(refunds, more...)
			count++
		}
	}
	if count == 0 {
		return after, nil, 0, nil
	}
	next, err := writeAvatarClosetBacking(after, backing)
	return next, refunds, count, err
}

func (client *gameConnection) avatarStandardService() *workflow.AvatarStandardService {
	if client.wearService == nil || client.itemService == nil || client.characters == nil || client.characters.Equipment == nil {
		return nil
	}
	standard := &inventory.AvatarStandardizer{Equipment: client.characters.Equipment, Emblems: client.itemService.EmblemInlay}
	if rules := client.wearService.AvatarRecast; rules != nil {
		standard.AbilityCases = rules.AbilityCases
	}
	return &workflow.AvatarStandardService{Store: client.gameStore, Standard: standard, Awarder: &inventory.Awarder{Catalog: client.itemService.Catalog, Rules: client.itemService.BagRules, Equipment: client.characters.Equipment}, NormalizeBacking: normalizeAvatarClosetStandard}
}
