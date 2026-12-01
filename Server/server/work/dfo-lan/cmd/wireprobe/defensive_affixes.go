package main

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"time"
)

func (w *worldSession) wornAffixLevels(family string) ([]uint32, error) {
	if w.loot == nil || w.loot.Equipment == nil || w.loot.Equipment.Full == nil {
		return nil, nil
	}
	options, err := w.loot.Equipment.Full.CustomOptionCatalog()
	if err != nil {
		return nil, err
	}
	if options.Growth == nil {
		return nil, nil
	}
	ids := options.Growth.ByFamily[family]
	if len(ids) == 0 {
		return nil, nil
	}
	levels := make(map[uint16]uint32, len(ids))
	for i, id := range ids {
		levels[id] = uint32(i + 1)
	}
	bag, err := inventory.ReadBag(w.role.State)
	if err != nil {
		return nil, err
	}
	var found []uint32
	for _, item := range bag.WornBaseItems() {
		if len(item.Record) < inventory.CustomOptionOffset+12 {
			continue
		}
		for slot := 0; slot < 6; slot++ {
			id := binary.LittleEndian.Uint16(item.Record[inventory.CustomOptionOffset+2*slot:])
			if level := levels[id]; level > 0 {
				found = append(found, level)
			}
		}
	}
	return found, nil
}

func affixIntegerAtLevel(first, last, level uint32) uint32 {
	return first + ((last-first)*(level-1)+12)/24
}

func (w *worldSession) highestWornAffix(family string, first, last uint32) (uint32, error) {
	levels, err := w.wornAffixLevels(family)
	if err != nil || len(levels) == 0 {
		return 0, err
	}
	var highest uint32
	for _, level := range levels {
		highest = max(highest, level)
	}
	return affixIntegerAtLevel(first, last, highest), nil
}

func (w *worldSession) affixKillReward(entity uint16) ([]outboundPacket, error) {
	levels, err := w.wornAffixLevels("plunder")
	if err != nil || len(levels) == 0 {
		return nil, err
	}
	var gold, cubes uint32
	for _, level := range levels {
		gold += affixIntegerAtLevel(100, 500, level)
		cubes += affixIntegerAtLevel(1, 15, level)
	}
	before, err := inventory.ReadBag(w.role.State)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	key := fmt.Sprintf("affix-plunder:%s:%d:%d", w.activeDungeon.RunID, w.activeDungeon.Room.Map, entity)
	saved, counts, _, err := w.store.CommitAccountMaterialEvent(ctx, w.role.AccountID, w.role.ID, w.role.ConfigVersion, key, "affix-plunder-v1",
		func(current database.Character, raw json.RawMessage) (json.RawMessage, json.RawMessage, error) {
			bag, err := inventory.ReadBag(current.State)
			if err != nil {
				return nil, nil, err
			}
			bag, _, err = bag.Add(w.loot.Catalog, w.loot.BagRules, 0, gold)
			if err != nil {
				return nil, nil, err
			}
			materials, err := inventory.ReadAccountMaterials(raw)
			if err != nil {
				return nil, nil, err
			}
			materials, _, err = materials.Add(3037, cubes)
			if err != nil {
				return nil, nil, err
			}
			state, err := inventory.SaveBag(current.State, bag)
			if err != nil {
				return nil, nil, err
			}
			updated, err := materials.Save()
			return state, updated, err
		})
	if err != nil {
		return nil, err
	}
	saved.WireID = w.role.WireID
	w.role = saved
	materials, err := inventory.ReadAccountMaterials(counts)
	if err != nil {
		return nil, err
	}
	materialBody, err := accountMaterialSnapshot(materials)
	if err != nil {
		return nil, err
	}
	after, err := inventory.ReadBag(saved.State)
	if err != nil {
		return nil, err
	}
	update, err := protocol.InventoryUpdate(inventory.ChangedItemRows(before, after))
	if err != nil {
		return nil, err
	}
	return []outboundPacket{
		{"affix_plunder_account_materials", 0, 13, materialBody},
		{"affix_plunder_gold", 0, 14, update},
	}, nil
}
